package handlers

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Gabung pengiriman dipilih saat input Pesanan Penjualan. Pilihan disimpan di SalesOrder.MergeOrderIDs dan
// baru dijalankan ketika SO diproses (fakturnya masuk ke Grup Kirim). Nomor faktur tetap terpisah.

const saleSentOrCancelled = "('DIKIRIM', 'SELESAI', 'DITERIMA', 'CANCELLED', 'BATAL')"

func isCancelledStatus(s string) bool {
	s = strings.ToUpper(strings.TrimSpace(s))
	return s == "CANCELLED" || s == "BATAL"
}

func parseMergeOrderIDs(csv string) []uuid.UUID {
	var ids []uuid.UUID
	for _, p := range strings.Split(csv, ",") {
		if id, err := uuid.Parse(strings.TrimSpace(p)); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// mergeOrderIDsValue memeriksa pilihan gabung (harus SO lain milik pelanggan yang sama) dan mengubahnya ke bentuk tersimpan.
func mergeOrderIDsValue(tx *gorm.DB, companyID, customerID, selfID uuid.UUID, ids []uuid.UUID) (string, error) {
	seen := map[uuid.UUID]bool{}
	var out []string
	for _, id := range ids {
		if id == uuid.Nil || id == selfID || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id.String())
	}
	if len(out) == 0 {
		return "", nil
	}
	var n int64
	if err := tx.Model(&models.SalesOrder{}).Where("company_id = ? AND customer_id = ? AND id IN ?", companyID, customerID, out).Count(&n).Error; err != nil {
		return "", err
	}
	if int(n) != len(out) {
		return "", errors.New("Gabung pengiriman hanya untuk pesanan lain dari pelanggan yang sama")
	}
	return strings.Join(out, ","), nil
}

type soMergeCandidate struct {
	ID                uuid.UUID `json:"id"` // ID pesanan penjualan
	OrderNo           string    `json:"order_no"`
	Date              time.Time `json:"date"`
	InvoiceNo         string    `json:"invoice_no"`
	FulfillmentStatus string    `json:"fulfillment_status"`
	PickerName        string    `json:"picker_name"`
	TotalAmount       float64   `json:"total_amount"`
	ItemCount         int       `json:"item_count"`
	GroupNo           string    `json:"group_no"`
	LinkedBack        bool      `json:"linked_back"` // pesanan itu sudah memilih digabung dengan pesanan yang sedang dibuka
}

// GET /sales/orders/merge-candidates?customer_id=&exclude= — pesanan / invoice pelanggan ini yang belum dikirim.
func (h *SalesHandler) GetOrderMergeCandidates(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	customerID, err := uuid.Parse(c.Query("customer_id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Pelanggan tidak valid", nil)
		return
	}
	if denyCustomerScope(c, customerID) {
		return
	}
	self, _ := uuid.Parse(c.Query("exclude"))
	rows := []soMergeCandidate{}
	if fulfillmentEnabled(database.DB, companyID) {
		if err := database.DB.Raw(`SELECT so.id, so.order_no, so.date, COALESCE(s.invoice_no, '') AS invoice_no,
				COALESCE(s.fulfillment_status, '') AS fulfillment_status, COALESCE(s.picker_name, '') AS picker_name,
				COALESCE(s.total_amount, so.total_amount) AS total_amount,
				(SELECT COUNT(*) FROM sales_order_items i WHERE i.sales_order_id = so.id AND i.deleted_at IS NULL) AS item_count,
				COALESCE(g.group_no, '') AS group_no, POSITION(? IN COALESCE(so.merge_order_ids, '')) > 0 AS linked_back
			FROM sales_orders so
			LEFT JOIN sales s ON s.id = so.sale_invoice_id AND s.deleted_at IS NULL
			LEFT JOIN ship_groups g ON g.id = s.ship_group_id
			WHERE so.company_id = ? AND so.customer_id = ? AND so.id <> ? AND so.deleted_at IS NULL
				AND ((s.id IS NULL AND so.status IN ('PENDING', 'DRAFT'))
					OR (COALESCE(s.fulfillment_status, '') <> '' AND s.status NOT IN `+saleSentOrCancelled+`))
			ORDER BY so.created_at`, self.String(), companyID, customerID, self).Scan(&rows).Error; err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal memuat pesanan yang bisa digabung", err.Error())
			return
		}
	}
	utils.SendSuccess(c, "Pesanan yang bisa digabung", rows)
}

// mergeProcessedOrderTx dipanggil saat SO diproses: faktur barunya digabung dengan faktur SO yang dipilih
// (termasuk SO lain yang memilih SO ini). SO yang belum diproses menyusul saat gilirannya diproses.
// added = faktur yang langsung jadi tugas tambahan picker yang sedang bekerja.
func mergeProcessedOrderTx(tx *gorm.DB, so *models.SalesOrder, sale *models.Sale, userID uuid.UUID) (note string, added []uuid.UUID, err error) {
	refs := parseMergeOrderIDs(so.MergeOrderIDs)
	if len(refs) == 0 {
		refs = []uuid.UUID{uuid.Nil}
	}
	var linked []struct {
		OrderNo   string
		Status    string
		SaleID    *uuid.UUID
		Mergeable bool
	}
	if err = tx.Raw(`SELECT so.order_no, so.status, s.id AS sale_id,
			(s.id IS NOT NULL AND COALESCE(s.fulfillment_status, '') <> '' AND s.status NOT IN `+saleSentOrCancelled+`) AS mergeable
		FROM sales_orders so LEFT JOIN sales s ON s.id = so.sale_invoice_id AND s.deleted_at IS NULL
		WHERE so.company_id = ? AND so.customer_id = ? AND so.id <> ? AND so.deleted_at IS NULL
			AND (so.id IN ? OR POSITION(? IN COALESCE(so.merge_order_ids, '')) > 0)
		ORDER BY so.created_at`, so.CompanyID, so.CustomerID, so.ID, refs, so.ID.String()).Scan(&linked).Error; err != nil {
		return
	}
	ids := []uuid.UUID{sale.ID}
	var merged, waiting, skipped []string
	for _, l := range linked {
		switch {
		case l.Mergeable:
			ids = append(ids, *l.SaleID)
			merged = append(merged, l.OrderNo)
		case l.SaleID == nil && (l.Status == "PENDING" || l.Status == "DRAFT"):
			waiting = append(waiting, l.OrderNo)
		default:
			skipped = append(skipped, l.OrderNo)
		}
	}
	var notes []string
	if len(ids) > 1 {
		var group *models.ShipGroup
		if group, added, err = shipGroupTx(tx, so.CompanyID, ids, userID); err != nil {
			return
		}
		notes = append(notes, "Digabung ke "+group.GroupNo+" bersama "+strings.Join(merged, ", ")+".")
	}
	if len(waiting) > 0 {
		notes = append(notes, strings.Join(waiting, ", ")+" belum diproses, otomatis digabung saat diproses.")
	}
	if len(skipped) > 0 {
		notes = append(notes, strings.Join(skipped, ", ")+" sudah dikirim/dibatalkan, tidak digabung.")
	}
	return strings.Join(notes, " "), added, nil
}

// shipGroupTx memasukkan faktur-faktur ke satu Grup Kirim.
//   - picker belum mulai  → diambil sekaligus jadi 1 tugas gabungan (item diurutkan rak A-Z di HP)
//   - picker sudah mulai  → faktur baru jadi tugas tambahan picker yang sama
//   - sudah di checker    → faktur baru di-picking, lalu otomatis masuk ke checker yang sama
//
// Bila faktur-faktur itu berasal dari beberapa grup, semua anggotanya disatukan ke grup pertama.
func shipGroupTx(tx *gorm.DB, companyID uuid.UUID, saleIDs []uuid.UUID, userID uuid.UUID) (*models.ShipGroup, []uuid.UUID, error) {
	var sales []models.Sale
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("company_id = ? AND status NOT IN "+saleSentOrCancelled, companyID).
		Where("id IN ? OR ship_group_id IN (SELECT ship_group_id FROM sales WHERE id IN ? AND ship_group_id IS NOT NULL)", saleIDs, saleIDs).
		Order("created_at").Find(&sales).Error; err != nil {
		return nil, nil, err
	}
	if len(sales) < 2 {
		return nil, nil, errors.New("Invoice yang akan digabung baru saja dikirim atau dibatalkan. Coba proses lagi.")
	}
	var groupID *uuid.UUID
	oldGroups := map[uuid.UUID]bool{}
	for _, s := range sales {
		if s.ShipGroupID == nil {
			continue
		}
		if groupID == nil {
			groupID = s.ShipGroupID
		} else if *s.ShipGroupID != *groupID {
			oldGroups[*s.ShipGroupID] = true
		}
	}
	var group models.ShipGroup
	if groupID != nil {
		if err := tx.First(&group, "id = ?", *groupID).Error; err != nil {
			return nil, nil, err
		}
	} else {
		no, err := services.GenerateDocNumber(tx, companyID, "GK")
		if err != nil {
			return nil, nil, err
		}
		group = models.ShipGroup{CompanyID: companyID, GroupNo: no, CustomerID: sales[0].CustomerID, Status: "AKTIF", CreatedBy: userID}
		if err := tx.Create(&group).Error; err != nil {
			return nil, nil, err
		}
	}
	// Picker yang sedang mengerjakan salah satu faktur di grup → faktur lain jadi tugas tambahannya
	var activePicker *models.Sale
	for i := range sales {
		if sales[i].FulfillmentStatus == ffPicking && sales[i].PickerID != nil {
			activePicker = &sales[i]
			break
		}
	}
	now := time.Now()
	var added []uuid.UUID
	for _, s := range sales {
		upd := map[string]interface{}{"ship_group_id": group.ID}
		if activePicker != nil && s.ID != activePicker.ID && s.FulfillmentStatus == ffWaitPick {
			upd["fulfillment_status"], upd["picker_id"], upd["picker_name"], upd["pick_started_at"] = ffPicking, *activePicker.PickerID, activePicker.PickerName, now
			added = append(added, s.ID)
		}
		if err := tx.Model(&models.Sale{}).Where("id = ?", s.ID).Updates(upd).Error; err != nil {
			return nil, nil, err
		}
		if s.ShipGroupID == nil || *s.ShipGroupID != group.ID {
			ffLog(tx, companyID, s.ID, nil, "", "SHIP_GROUP", "", "", 0, "Digabung ke "+group.GroupNo, userID)
		}
	}
	for gid := range oldGroups {
		if err := tx.Model(&models.ShipGroup{}).Where("id = ?", gid).Update("status", "BATAL").Error; err != nil {
			return nil, nil, err
		}
	}
	return &group, added, nil
}
