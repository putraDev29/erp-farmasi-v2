package handlers

// Alur Picking & Pengecekan PBF (dipakai picker & checker lewat HP).
//
//   Admin buat nota / setujui SO  → MENUNGGU_PICKING (stok DITAHAN, stok & jurnal BELUM dibukukan)
//   Picker (role Gudang) klaim    → PICKING      : scan barcode obat + barcode ED per baris
//     stok kurang                 → PERLU_REVISI : Admin merevisi qty, lalu kembali ke picker
//   Picker selesai                → MENUNGGU_CEK
//   Checker (role Checker) klaim  → CEK          : scan ulang barcode obat + ED, harus sama dengan hasil picking
//     tidak sesuai                → kembali PICKING ke picker yang sama
//   Checker lulus                 → SIAP_KIRIM   : stok keluar per batch hasil scan + jurnal SALE dibukukan
//   Admin kirim (kurir / resi)    → DIKIRIM      : lewat tombol Kirim faktur seperti biasa (tanpa posting ulang)
//
// Klaim memakai UPDATE bersyarat: yang menerima duluan yang mengambil, yang lain mendapat 409.

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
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

const (
	ffWaitPick = "MENUNGGU_PICKING"
	ffPicking  = "PICKING"
	ffRevise   = "PERLU_REVISI"
	ffWaitChk  = "MENUNGGU_CEK"
	ffChecking = "CEK"
	ffReady    = "SIAP_KIRIM"
	// Lulus cek (stok & jurnal sudah dibukukan) tapi faktur fisik belum dicetak / belum discan checker.
	// Belum boleh masuk menu Pengiriman.
	ffWaitPrint = "MENUNGGU_CETAK"
	ffCancelled = "BATAL" // seluruh item dibatalkan pelanggan

	ffSettingKey = "fulfillment_flow"
	qtyEps       = 0.0001
)

func isUserChecker(c *gin.Context) bool {
	for _, r := range getUserRoles(c) {
		if strings.Contains(strings.ToUpper(r), "CHECKER") {
			return true
		}
	}
	return false
}

func isUserPelanggan(c *gin.Context) bool {
	for _, r := range getUserRoles(c) {
		u := strings.ToUpper(r)
		if strings.Contains(u, "PELANGGAN") || strings.Contains(u, "CUSTOMER") {
			return true
		}
	}
	return false
}

// isUserSales: akun aplikasi HP sales lapangan (role "Sales").
func isUserSales(c *gin.Context) bool {
	for _, r := range getUserRoles(c) {
		u := strings.ToUpper(strings.TrimSpace(r))
		if u == "SALES" || (strings.Contains(u, "SALES") && !strings.Contains(u, "ADMIN")) {
			return true
		}
	}
	return false
}

// Admin = bukan gudang, checker, pelanggan, sales, atau sopir (boleh menggantikan picker/checker bila perlu).
func isFulfillmentAdmin(c *gin.Context) bool {
	return !isUserGudang(c) && !isUserChecker(c) && !isUserPelanggan(c) && !isUserSales(c) && !isDriverOnly(c)
}

// fulfillmentEnabled: alur picking aktif untuk unit PBF (bisa dimatikan lewat pengaturan).
func fulfillmentEnabled(tx *gorm.DB, companyID uuid.UUID) bool {
	var bt string
	tx.Raw("SELECT business_type FROM companies WHERE id = ?", companyID).Scan(&bt)
	if strings.ToUpper(bt) != "PBF" {
		return false
	}
	var val string
	tx.Raw("SELECT value FROM settings WHERE company_id = ? AND key = ? AND deleted_at IS NULL ORDER BY updated_at DESC LIMIT 1", companyID, ffSettingKey).Scan(&val)
	return val != "false"
}

func ffUserName(userID uuid.UUID) string {
	var name string
	database.DB.Raw("SELECT COALESCE(NULLIF(full_name, ''), username) FROM users WHERE id = ?", userID).Scan(&name)
	return name
}

// resolveSaleCashAccountCode: akun kas/bank pembayaran awal (logika sama dengan postSaleLinesTx).
func resolveSaleCashAccountCode(tx *gorm.DB, req CheckoutRequest, saleType string) string {
	code := "1-1110"
	if req.CashAccountID != nil {
		var acc models.Account
		if err := tx.First(&acc, *req.CashAccountID).Error; err == nil && acc.Code != "" {
			code = acc.Code
		}
	} else if len(req.Payments) > 0 {
		p := req.Payments[0]
		if p.Method == "TRANSFER" || p.Method == "BANK" || p.Method == "CARD" || p.Method == "EMONEY" || p.Method == "QRIS" || p.BankID != nil || p.EMoneyID != nil {
			code = "1-1120"
		} else if p.Method == "CASH" && saleType != "POS" {
			code = "1-1121"
		}
	}
	return code
}

// saveUnpostedSaleLinesTx menyimpan baris nota & pembayaran awal TANPA mengurangi stok / jurnal.
// Stok & jurnal dibukukan saat checker lulus (postFulfilledSaleTx). Stok ditahan
// untuk nota ini; ditolak bila stok yang bisa dijual kurang.
func saveUnpostedSaleLinesTx(tx *gorm.DB, sale *models.Sale, req CheckoutRequest) (int, string) {
	for _, it := range req.Items {
		if it.Qty <= 0 {
			return http.StatusBadRequest, "Qty barang harus lebih dari 0"
		}
		if it.UnitPrice < 0 || it.Discount < 0 {
			return http.StatusBadRequest, "Harga jual dan diskon item tidak boleh negatif"
		}
		si := models.SaleItem{
			SaleID:       sale.ID,
			ProductID:    it.ProductID,
			UnitID:       it.UnitID,
			Qty:          it.Qty,
			UnitPrice:    it.UnitPrice,
			Discount:     it.Discount,
			TotalAmount:  (it.Qty * it.UnitPrice) - it.Discount,
			TebusMurahID: it.TebusMurahID,
		}
		if err := tx.Create(&si).Error; err != nil {
			return http.StatusInternalServerError, "Gagal menyimpan item penjualan"
		}
	}
	if msg, err := checkStockHoldTx(tx, sale, nil); err != nil {
		return http.StatusInternalServerError, "Gagal memeriksa stok: " + err.Error()
	} else if msg != "" {
		return http.StatusBadRequest, msg
	}
	for _, pay := range req.Payments {
		tx.Create(&models.SalePayment{SaleID: sale.ID, Method: pay.Method, BankID: pay.BankID, EMoneyID: pay.EMoneyID, Amount: pay.Amount, ReferenceNo: pay.ReferenceNo})
	}
	return 0, ""
}

// ffUnitMultiplier: isi satuan dasar per 1 satuan transaksi (Box = 10 Strip, dst).
func ffUnitMultiplier(tx *gorm.DB, productID, unitID uuid.UUID) float64 {
	var m float64
	tx.Raw(`SELECT CASE WHEN p.base_unit_id IS NULL OR p.base_unit_id = ? THEN 1
			ELSE COALESCE((SELECT uc.multiplier FROM unit_conversions uc
				WHERE uc.product_id = p.id AND uc.from_unit_id = ? AND uc.deleted_at IS NULL AND uc.multiplier > 0 LIMIT 1), 1) END
		FROM products p WHERE p.id = ?`, unitID, unitID, productID).Scan(&m)
	if m <= 0 {
		m = 1
	}
	return m
}

// ==========================================
// Detail nota untuk HP
// ==========================================

type ffBatchHint struct {
	BatchNumber   string    `json:"batch_number"`
	ExpiredDate   time.Time `json:"expired_date"`
	AvailableQty  float64   `json:"available_qty"` // dalam satuan baris nota
	ExpiryBarcode string    `json:"expiry_barcode"`
}

type ffLine struct {
	SaleItemID  uuid.UUID         `json:"sale_item_id"`
	ProductID   uuid.UUID         `json:"product_id"`
	ProductCode string            `json:"product_code"`
	ProductName string            `json:"product_name"`
	Rack        string            `json:"rack"`
	UnitName    string            `json:"unit_name"`
	Multiplier  float64           `json:"multiplier"`
	UnitID      uuid.UUID         `json:"unit_id"`
	Qty         float64           `json:"qty"`
	PickedQty   float64           `json:"picked_qty"`
	CheckedQty  float64           `json:"checked_qty"`
	CheckStatus string            `json:"check_status"` // DITOLAK (picker wajib perbaiki), REVISI (sudah diperbaiki, cek ulang)
	CheckNote   string            `json:"check_note"`
	UnitWeight  float64           `json:"unit_weight"` // gram per satuan nota, 0 = belum diisi
	Picks       []models.SalePick `gorm:"-" json:"picks"`
	Checks      []models.SalePick `gorm:"-" json:"checks"`
	Suggestions []ffBatchHint     `gorm:"-" json:"suggestions,omitempty"`
}

type ffDetail struct {
	ID                uuid.UUID  `json:"id"`
	InvoiceNo         string     `json:"invoice_no"`
	Date              time.Time  `json:"date"`
	CustomerName      string     `json:"customer_name"`
	CustomerAddress   string     `json:"customer_address"`
	WarehouseName     string     `json:"warehouse_name"`
	Notes             string     `json:"notes"`
	Status            string     `json:"status"`
	FulfillmentStatus string     `json:"fulfillment_status"`
	FulfillmentNote   string     `json:"fulfillment_note"`
	PickerID          *uuid.UUID `json:"picker_id"`
	PickerName        string     `json:"picker_name"`
	CheckerID         *uuid.UUID `json:"checker_id"`
	CheckerName       string     `json:"checker_name"`
	PickStartedAt     *time.Time `json:"pick_started_at"`
	PickedAt          *time.Time `json:"picked_at"`
	CheckStartedAt    *time.Time `json:"check_started_at"`
	CheckedAt         *time.Time `json:"checked_at"`
	Lines             []ffLine   `json:"lines"`
	models.DocWeight
	// Batas waktu picking (menit) sesuai jumlah item & pengaturan
	PickLimitMin int `json:"pick_limit_min"`
	// Grup Kirim (invoice pelanggan sama yang dikirim bareng)
	ShipGroupID  *uuid.UUID    `json:"ship_group_id"`
	ShipGroupNo  string        `json:"ship_group_no"`
	GroupSales   []ffGroupSale `json:"group_sales"`
	DeliveryType string        `json:"delivery_type"`
	// Item yang dibatalkan Admin dan belum selesai ditangani picker
	Cancellations []models.SaleItemCancel `json:"cancellations"`
	// Cetak faktur oleh checker (wajib sebelum Pengiriman)
	IsPrinted     bool                   `json:"is_printed"`
	PrintedAt     *time.Time             `json:"printed_at"`
	PrintCount    int                    `json:"print_count"`
	PrintJob      *models.FakturPrintJob `json:"print_job"` // job ASLI terakhir
	StationOnline bool                   `json:"station_online"`
}

type ffGroupSale struct {
	ID                uuid.UUID  `json:"id"`
	InvoiceNo         string     `json:"invoice_no"`
	FulfillmentStatus string     `json:"fulfillment_status"`
	PickerID          *uuid.UUID `json:"picker_id"`
	PickerName        string     `json:"picker_name"`
	CheckerID         *uuid.UUID `json:"checker_id"`
	CheckerName       string     `json:"checker_name"`
	PickStartedAt     *time.Time `json:"pick_started_at"`
	ItemCount         int        `json:"item_count"`
}

func loadFulfillmentDetail(tx *gorm.DB, companyID, saleID uuid.UUID, withHints bool) (*ffDetail, *models.Sale, error) {
	var sale models.Sale
	if err := tx.Where("id = ? AND company_id = ?", saleID, companyID).First(&sale).Error; err != nil {
		return nil, nil, err
	}
	d := &ffDetail{
		ID: sale.ID, InvoiceNo: sale.InvoiceNo, Date: sale.Date, Notes: sale.Notes, Status: sale.Status,
		FulfillmentStatus: sale.FulfillmentStatus, FulfillmentNote: sale.FulfillmentNote,
		PickerID: sale.PickerID, PickerName: sale.PickerName, CheckerID: sale.CheckerID, CheckerName: sale.CheckerName,
		PickStartedAt: sale.PickStartedAt, PickedAt: sale.PickedAt, CheckStartedAt: sale.CheckStartedAt, CheckedAt: sale.CheckedAt,
		ShipGroupID: sale.ShipGroupID, DeliveryType: sale.DeliveryType, GroupSales: []ffGroupSale{}, Cancellations: []models.SaleItemCancel{},
	}
	if sale.ShipGroupID != nil {
		tx.Raw("SELECT group_no FROM ship_groups WHERE id = ?", *sale.ShipGroupID).Scan(&d.ShipGroupNo)
		tx.Raw(`SELECT s.id, s.invoice_no, s.fulfillment_status, s.picker_id, COALESCE(s.picker_name, '') AS picker_name,
				s.checker_id, COALESCE(s.checker_name, '') AS checker_name, s.pick_started_at,
				(SELECT COUNT(*) FROM sale_items si WHERE si.sale_id = s.id AND si.deleted_at IS NULL) AS item_count
			FROM sales s WHERE s.ship_group_id = ? AND s.deleted_at IS NULL ORDER BY s.created_at`, *sale.ShipGroupID).Scan(&d.GroupSales)
	}
	tx.Where("sale_id = ? AND (status <> 'SELESAI' OR (need_checker_ack = true AND checker_ack_at IS NULL))", sale.ID).Order("created_at").Find(&d.Cancellations)
	d.IsPrinted, d.PrintedAt, d.PrintCount = sale.IsPrinted, sale.PrintedAt, sale.PrintCount
	if sale.FulfillmentStatus == ffWaitPrint || sale.IsPrinted {
		var job models.FakturPrintJob
		var since time.Time
		if sale.ReactivatedAt != nil {
			since = *sale.ReactivatedAt
		}
		if tx.Where("sale_id = ? AND kind = 'ASLI' AND created_at > ?", sale.ID, since).Order("created_at DESC").Limit(1).Find(&job).RowsAffected > 0 {
			d.PrintJob = &job
		}
		d.StationOnline = printStations.online(companyID)
	}
	var head struct {
		CustomerName    string
		CustomerAddress string
		WarehouseName   string
	}
	tx.Raw(`SELECT COALESCE(cu.name, '') AS customer_name, COALESCE(cu.address, '') AS customer_address, COALESCE(w.name, '') AS warehouse_name
		FROM sales s LEFT JOIN customers cu ON cu.id = s.customer_id LEFT JOIN warehouses w ON w.id = s.warehouse_id
		WHERE s.id = ?`, sale.ID).Scan(&head)
	d.CustomerName, d.CustomerAddress, d.WarehouseName = head.CustomerName, head.CustomerAddress, head.WarehouseName

	if err := tx.Raw(`SELECT si.id AS sale_item_id, si.product_id, p.code AS product_code, p.name AS product_name,
			COALESCE(NULLIF((SELECT ur.rack FROM unit_racks ur WHERE ur.product_id = si.product_id AND ur.unit_id = si.unit_id AND ur.deleted_at IS NULL LIMIT 1), ''), p.rack, '') AS rack, COALESCE(u.name, '') AS unit_name, si.unit_id, si.qty, si.unit_weight,
			COALESCE(si.check_status, '') AS check_status, COALESCE(si.check_note, '') AS check_note,
			CASE WHEN p.base_unit_id IS NULL OR p.base_unit_id = si.unit_id THEN 1
				ELSE COALESCE((SELECT uc.multiplier FROM unit_conversions uc WHERE uc.product_id = si.product_id
					AND uc.from_unit_id = si.unit_id AND uc.deleted_at IS NULL AND uc.multiplier > 0 LIMIT 1), 1) END AS multiplier
		FROM sale_items si JOIN products p ON p.id = si.product_id LEFT JOIN units u ON u.id = si.unit_id
		WHERE si.sale_id = ? AND si.deleted_at IS NULL
		ORDER BY rack, p.name, si.created_at`, sale.ID).Scan(&d.Lines).Error; err != nil {
		return nil, nil, err
	}
	var picks []models.SalePick
	tx.Where("sale_id = ?", sale.ID).Order("created_at").Find(&picks)
	for i := range d.Lines {
		ln := &d.Lines[i]
		d.TotalWeight += ln.Qty * ln.UnitWeight
		if ln.UnitWeight <= 0 {
			d.WeightMissing++
		}
		ln.Picks, ln.Checks = []models.SalePick{}, []models.SalePick{}
		for _, p := range picks {
			if p.SaleItemID != ln.SaleItemID {
				continue
			}
			if p.Stage == "PICK" {
				ln.Picks = append(ln.Picks, p)
				ln.PickedQty += p.Qty
			} else {
				ln.Checks = append(ln.Checks, p)
				ln.CheckedQty += p.Qty
			}
		}
		if withHints {
			var bs []models.ProductBatch
			tx.Where("warehouse_id = ? AND product_id = ? AND current_qty > 0 AND expired_date >= CURRENT_DATE", sale.WarehouseID, ln.ProductID).
				Order("expired_date ASC, created_at ASC").Limit(3).Find(&bs)
			for _, b := range bs {
				ln.Suggestions = append(ln.Suggestions, ffBatchHint{
					BatchNumber: b.BatchNumber, ExpiredDate: b.ExpiredDate, ExpiryBarcode: services.BuildExpiryBarcode(b.BatchNumber, b.ExpiredDate),
					AvailableQty: math.Round((b.CurrentQty-ffReservedBase(tx, sale.WarehouseID, ln.ProductID, b.BatchNumber, b.ExpiredDate))/ln.Multiplier*100) / 100,
				})
			}
		}
	}
	d.PickLimitMin = ffPickLimitMinutes(companyID, len(d.Lines))
	return d, &sale, nil
}

// ffReservedBase: qty (satuan dasar) batch yang sudah diambil picker di nota lain/sendiri tapi belum dibukukan.
func ffReservedBase(tx *gorm.DB, warehouseID, productID uuid.UUID, batch string, expiredDate time.Time) float64 {
	var q float64
	if expiredDate.IsZero() {
		tx.Raw(`SELECT COALESCE(SUM(sp.base_qty), 0) FROM sale_picks sp JOIN sales s ON s.id = sp.sale_id
			WHERE sp.deleted_at IS NULL AND s.deleted_at IS NULL AND sp.stage = 'PICK'
			AND s.warehouse_id = ? AND sp.product_id = ? AND sp.batch_number = ?
			AND s.fulfillment_status IN ('PICKING', 'PERLU_REVISI', 'MENUNGGU_CEK', 'CEK')`, warehouseID, productID, batch).Scan(&q)
		return q
	}
	tx.Raw(`SELECT COALESCE(SUM(sp.base_qty), 0) FROM sale_picks sp JOIN sales s ON s.id = sp.sale_id
		WHERE sp.deleted_at IS NULL AND s.deleted_at IS NULL AND sp.stage = 'PICK'
		AND s.warehouse_id = ? AND sp.product_id = ? AND sp.batch_number = ?
		AND (sp.expired_date IS NULL OR (sp.expired_date AT TIME ZONE 'Asia/Jakarta')::date = (? AT TIME ZONE 'Asia/Jakarta')::date)
		AND s.fulfillment_status IN ('PICKING', 'PERLU_REVISI', 'MENUNGGU_CEK', 'CEK')`, warehouseID, productID, batch, expiredDate).Scan(&q)
	return q
}

// ==========================================
// Endpoint
// ==========================================

// saleWeightSQL: total berat nota (gram) & jumlah baris yang beratnya belum diisi (alias s = sales).
const saleWeightSQL = `(SELECT COALESCE(SUM(si.qty * si.unit_weight), 0) FROM sale_items si WHERE si.sale_id = s.id AND si.deleted_at IS NULL) AS total_weight,
			(SELECT COUNT(*) FROM sale_items si WHERE si.sale_id = s.id AND si.deleted_at IS NULL AND si.unit_weight <= 0) AS weight_missing`

type ffQueueRow struct {
	ID                 uuid.UUID  `json:"id"`
	InvoiceNo          string     `json:"invoice_no"`
	Date               time.Time  `json:"date"`
	CustomerName       string     `json:"customer_name"`
	Status             string     `json:"status"`
	FulfillmentStatus  string     `json:"fulfillment_status"`
	FulfillmentNote    string     `json:"fulfillment_note"`
	PickerName         string     `json:"picker_name"`
	CheckerName        string     `json:"checker_name"`
	ItemCount          int        `json:"item_count"`
	TotalAmount        float64    `json:"total_amount"`
	CreatedAt          time.Time  `json:"created_at"`
	PickedAt           *time.Time `json:"picked_at"`
	CheckedAt          *time.Time `json:"checked_at"`
	Mine               bool       `json:"mine"`
	IsPrinted          bool       `json:"is_printed"`
	PrintRequested     bool       `json:"print_requested"`
	CustomerID         *uuid.UUID `json:"customer_id"`
	ShipGroupID        *uuid.UUID `json:"ship_group_id"`
	ShipGroupNo        string     `json:"ship_group_no"`
	PickStartedAt      *time.Time `json:"pick_started_at"`
	PickLimitMin       int        `json:"pick_limit_min"`
	Overdue            bool       `json:"overdue"`
	RejectedCount      int        `json:"rejected_count"`
	PendingCancels     int        `json:"pending_cancels"`
	FirstRack          string     `json:"first_rack"`
	AssignedPickerID   *uuid.UUID `json:"assigned_picker_id"`
	AssignedPickerName string     `json:"assigned_picker_name"`
	AssignedAt         *time.Time `json:"assigned_at"`
	AssignedToMe       bool       `json:"assigned_to_me"`
	AssignLeftSec      int        `json:"assign_left_sec"` // sisa waktu picker yang ditunjuk untuk mengambil
	TotalWeight        float64    `json:"total_weight"`    // gram
	WeightMissing      int        `json:"weight_missing"`
}

// GET /fulfillment/queue?stage=PICK|CHECK|ALL
// PICK: nota menunggu picker + nota yang sedang saya pick. CHECK: menunggu checker + yang sedang saya cek.
// ALL (Admin): seluruh nota yang masih dalam alur / siap kirim.
func (h *SalesHandler) GetFulfillmentQueue(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	stage := strings.ToUpper(c.DefaultQuery("stage", "ALL"))

	q := database.DB.Table("sales s").Scopes(branchScope(c, "s.branch_id")).
		Joins("LEFT JOIN customers cu ON cu.id = s.customer_id").
		Joins("LEFT JOIN ship_groups g ON g.id = s.ship_group_id AND g.deleted_at IS NULL").
		Where("s.company_id = ? AND s.deleted_at IS NULL AND s.status <> 'CANCELLED'", companyID)
	if sc := salesScopeOf(c); sc != nil {
		q = q.Where(sc.sale("s"))
	}
	switch stage {
	case "PICK":
		q = q.Where("(s.fulfillment_status = ? AND (s.assigned_picker_id IS NULL OR s.assigned_picker_id = ?)) OR (s.fulfillment_status IN ? AND s.picker_id = ?)", ffWaitPick, userID, []string{ffPicking, ffRevise}, userID)
	case "CHECK":
		q = q.Where("(s.fulfillment_status = ? AND (s.picker_id IS NULL OR s.picker_id <> ?)) OR (s.fulfillment_status IN ? AND s.checker_id = ?)", ffWaitChk, userID, []string{ffChecking, ffWaitPrint}, userID)
	default:
		q = q.Where("s.fulfillment_status IN ? AND s.status NOT IN ('DIKIRIM', 'SELESAI', 'DITERIMA')",
			[]string{ffWaitPick, ffPicking, ffRevise, ffWaitChk, ffChecking, ffWaitPrint, ffReady})
	}
	var rows []ffQueueRow
	err := q.Select(`s.id, s.invoice_no, s.date, COALESCE(cu.name, '') AS customer_name, s.status, s.fulfillment_status,
			COALESCE(s.fulfillment_note, '') AS fulfillment_note, COALESCE(s.picker_name, '') AS picker_name, COALESCE(s.checker_name, '') AS checker_name,
			(SELECT COUNT(*) FROM sale_items si WHERE si.sale_id = s.id AND si.deleted_at IS NULL) AS item_count,
			`+saleWeightSQL+`,
			s.total_amount, s.created_at, s.picked_at, s.checked_at,
			(s.picker_id = ? AND s.fulfillment_status IN ('PICKING', 'PERLU_REVISI')) OR (s.checker_id = ? AND s.fulfillment_status IN ('CEK', 'MENUNGGU_CETAK')) AS mine,
			COALESCE(s.is_printed, false) AS is_printed,
			(COALESCE(s.is_printed, false) OR EXISTS (SELECT 1 FROM faktur_print_jobs j WHERE j.sale_id = s.id AND j.deleted_at IS NULL AND j.status IN ('ANTRI', 'PROSES'))) AS print_requested,
			s.customer_id, s.ship_group_id, COALESCE(g.group_no, '') AS ship_group_no, s.pick_started_at,
			s.assigned_picker_id, COALESCE(s.assigned_picker_name, '') AS assigned_picker_name, s.assigned_at,
			(SELECT COUNT(*) FROM sale_items si WHERE si.sale_id = s.id AND si.deleted_at IS NULL AND si.check_status = 'DITOLAK') AS rejected_count,
			(SELECT COUNT(*) FROM sale_item_cancels sc WHERE sc.sale_id = s.id AND sc.deleted_at IS NULL AND sc.status <> 'SELESAI') AS pending_cancels,
			COALESCE((SELECT MIN(NULLIF(p.rack, '')) FROM sale_items si JOIN products p ON p.id = si.product_id WHERE si.sale_id = s.id AND si.deleted_at IS NULL), '') AS first_rack`, userID, userID).
		Order("mine DESC, s.created_at ASC").Scan(&rows).Error
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil antrian nota", err.Error())
		return
	}
	now := time.Now()
	for i := range rows {
		r := &rows[i]
		r.PickLimitMin = ffPickLimitMinutes(companyID, r.ItemCount)
		if r.FulfillmentStatus == ffWaitPick && r.AssignedPickerID != nil && r.AssignedAt != nil {
			r.AssignedToMe = *r.AssignedPickerID == userID
			left := time.Duration(ffSettingInt(companyID, ffKeyClaimWarn))*time.Minute - now.Sub(*r.AssignedAt)
			r.AssignLeftSec = int(math.Max(0, left.Seconds()))
		}
		if r.FulfillmentStatus == ffPicking && r.PickStartedAt != nil && now.Sub(*r.PickStartedAt) > time.Duration(r.PickLimitMin)*time.Minute {
			r.Overdue = true
		}
	}
	if rows == nil {
		rows = []ffQueueRow{}
	}
	utils.SendSuccess(c, "Antrian nota", rows)
}

// GET /fulfillment/:id
func (h *SalesHandler) GetFulfillmentDetail(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	d, sale, err := loadFulfillmentDetail(database.DB, companyID, id, true)
	if err != nil {
		utils.SendError(c, http.StatusNotFound, "Nota tidak ditemukan", nil)
		return
	}
	if sale.FulfillmentStatus == "" {
		utils.SendError(c, http.StatusBadRequest, "Nota ini tidak melalui alur picking & pengecekan", nil)
		return
	}
	utils.SendSuccess(c, "Detail nota", d)
}

func ffStageFromBody(c *gin.Context) (string, map[string]interface{}) {
	var body map[string]interface{}
	_ = c.ShouldBindJSON(&body)
	stage, _ := body["stage"].(string)
	return strings.ToUpper(stage), body
}

func ffCanStage(c *gin.Context, stage string) bool {
	switch stage {
	case "PICK":
		return isUserGudang(c) || isFulfillmentAdmin(c)
	case "CHECK":
		return isUserChecker(c) || isFulfillmentAdmin(c)
	}
	return false
}

// POST /fulfillment/:id/claim {stage} — "Mulai Tugas" / "Mulai Verifikasi". Siapa cepat dia dapat.
// Petugas HP wajib Ready dan hanya boleh memegang 1 tugas. Nota dalam Grup Kirim diambil sekaligus.
func (h *SalesHandler) ClaimFulfillment(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	stage, _ := ffStageFromBody(c)
	if !ffCanStage(c, stage) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: PICK hanya untuk petugas Gudang, CHECK hanya untuk Checker", nil)
		return
	}
	var target models.Sale
	if err := database.DB.Select("id, ship_group_id").Where("id = ? AND company_id = ?", id, companyID).First(&target).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Nota tidak ditemukan", nil)
		return
	}
	if role := ffWorkerRole(c); role != "" {
		if !ffIsReady(userID) {
			utils.SendError(c, http.StatusConflict, "Anda belum READY. Aktifkan tombol Ready dulu untuk mengambil tugas.", nil)
			return
		}
		if role == "CHECKER" {
			if pid, pno := ffUnprintedTask(companyID, userID); pid != uuid.Nil && pid != id {
				utils.SendError(c, http.StatusConflict, "Faktur "+pno+" belum dicetak. Tekan Cetak Faktur dulu sebelum mengambil nota baru.", nil)
				return
			}
		}
		if activeID, activeNo := ffActiveTask(companyID, userID, role); activeID != uuid.Nil && activeID != id {
			var sameGroup bool
			if target.ShipGroupID != nil {
				database.DB.Raw("SELECT EXISTS(SELECT 1 FROM sales WHERE id = ? AND ship_group_id = ?)", activeID, *target.ShipGroupID).Scan(&sameGroup)
			}
			if !sameGroup {
				utils.SendError(c, http.StatusConflict, "Anda masih memegang nota "+activeNo+". Selesaikan atau Serahkan Tugas itu dulu.", nil)
				return
			}
		}
	}
	name := ffUserName(userID)
	now := time.Now()
	claim := func(saleID uuid.UUID) *gorm.DB {
		if stage == "PICK" {
			// Nota yang ditugaskan Admin hanya boleh diambil picker yang ditunjuk (sampai batas waktu habis)
			return database.DB.Model(&models.Sale{}).
				Where("id = ? AND company_id = ? AND fulfillment_status = ? AND (assigned_picker_id IS NULL OR assigned_picker_id = ?)", saleID, companyID, ffWaitPick, userID).
				Updates(map[string]interface{}{"fulfillment_status": ffPicking, "picker_id": userID, "picker_name": name, "pick_started_at": now,
					"pick_overdue_notified_at": nil, "assigned_picker_id": nil, "assigned_at": nil})
		}
		return database.DB.Model(&models.Sale{}).
			Where("id = ? AND company_id = ? AND fulfillment_status = ? AND (picker_id IS NULL OR picker_id <> ?)", saleID, companyID, ffWaitChk, userID).
			Updates(map[string]interface{}{"fulfillment_status": ffChecking, "checker_id": userID, "checker_name": name, "check_started_at": now})
	}
	res := claim(id)
	if res.Error != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil nota", res.Error.Error())
		return
	}
	if res.RowsAffected == 0 {
		var s models.Sale
		database.DB.Select("id, fulfillment_status, picker_id, picker_name, checker_name, assigned_picker_id, assigned_picker_name").Where("id = ? AND company_id = ?", id, companyID).First(&s)
		msg := "Nota sudah tidak tersedia untuk diambil"
		switch {
		case stage == "PICK" && s.FulfillmentStatus == ffWaitPick && s.AssignedPickerID != nil && *s.AssignedPickerID != userID:
			msg = "Nota ini ditugaskan Admin ke " + s.AssignedPickerName
		case stage == "CHECK" && s.FulfillmentStatus == ffWaitChk && s.PickerID != nil && *s.PickerID == userID:
			msg = "Nota yang Anda pick sendiri harus dicek oleh checker lain"
		case s.FulfillmentStatus == ffPicking && s.PickerName != "":
			msg = "Nota sudah diambil " + s.PickerName
		case s.FulfillmentStatus == ffChecking && s.CheckerName != "":
			msg = "Nota sudah diambil " + s.CheckerName
		}
		utils.SendError(c, http.StatusConflict, msg, nil)
		return
	}
	claimed := []uuid.UUID{id}
	// Grup Kirim: invoice lain di grup yang sama ikut diambil (1 tugas gabungan)
	if target.ShipGroupID != nil {
		var others []uuid.UUID
		waitStatus := ffWaitPick
		if stage == "CHECK" {
			waitStatus = ffWaitChk
		}
		database.DB.Raw("SELECT id FROM sales WHERE ship_group_id = ? AND id <> ? AND deleted_at IS NULL AND fulfillment_status = ?", *target.ShipGroupID, id, waitStatus).Scan(&others)
		for _, oid := range others {
			if r := claim(oid); r.Error == nil && r.RowsAffected > 0 {
				claimed = append(claimed, oid)
			}
		}
	}
	for _, sid := range claimed {
		pushFulfillment(sid, "claimed", userID, "")
		if stage == "PICK" {
			pushFulfillmentWeb(sid, "pick_started", "")
		} else {
			pushFulfillmentWeb(sid, "check_started", "")
		}
	}
	d, _, _ := loadFulfillmentDetail(database.DB, companyID, id, true)
	utils.SendSuccess(c, "Nota berhasil diambil", d)
}

// lockOwnSale mengunci baris nota dan memastikan user adalah pemegang tahap tersebut.
func lockOwnSale(tx *gorm.DB, c *gin.Context, id uuid.UUID, stage string, adminOverride ...bool) (*models.Sale, int, string) {
	override := len(adminOverride) > 0 && adminOverride[0] && isFulfillmentAdmin(c)
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var s models.Sale
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ?", id, companyID).First(&s).Error; err != nil {
		return nil, http.StatusNotFound, "Nota tidak ditemukan"
	}
	if stage == "PICK" {
		if s.FulfillmentStatus != ffPicking {
			return nil, http.StatusBadRequest, "Nota tidak sedang dalam tahap picking (status: " + s.FulfillmentStatus + ")"
		}
		if !override && (s.PickerID == nil || *s.PickerID != userID) {
			return nil, http.StatusForbidden, "Nota ini sedang dipegang " + s.PickerName
		}
	} else {
		if s.FulfillmentStatus != ffChecking {
			return nil, http.StatusBadRequest, "Nota tidak sedang dalam tahap pengecekan (status: " + s.FulfillmentStatus + ")"
		}
		if !override && (s.CheckerID == nil || *s.CheckerID != userID) {
			return nil, http.StatusForbidden, "Nota ini sedang dipegang " + s.CheckerName
		}
	}
	return &s, 0, ""
}

// resolveProductBarcode: barcode kemasan → produk. Kode obat hanya diterima bila obat belum punya barcode sama sekali.
func resolveProductBarcode(tx *gorm.DB, companyID uuid.UUID, code string) []uuid.UUID {
	var ids []uuid.UUID
	tx.Raw(`SELECT id FROM products WHERE company_id = ? AND deleted_at IS NULL AND UPPER(TRIM(barcode)) = UPPER(?)
		UNION SELECT uc.product_id FROM unit_conversions uc JOIN products p ON p.id = uc.product_id
		WHERE p.company_id = ? AND p.deleted_at IS NULL AND uc.deleted_at IS NULL AND UPPER(TRIM(uc.barcode)) = UPPER(?)`,
		companyID, code, companyID, code).Scan(&ids)
	if len(ids) > 0 {
		return ids
	}
	tx.Raw(`SELECT p.id FROM products p WHERE p.company_id = ? AND p.deleted_at IS NULL AND UPPER(p.code) = UPPER(?)
		AND COALESCE(p.barcode, '') = '' AND NOT EXISTS (SELECT 1 FROM unit_conversions uc
			WHERE uc.product_id = p.id AND uc.deleted_at IS NULL AND COALESCE(uc.barcode, '') <> '')`, companyID, code).Scan(&ids)
	return ids
}

// Label ED ditempel di setiap barang: satu scan label = satu barang. Qty tidak bisa diketik
// (qty & product_barcode dari aplikasi versi lama diabaikan).
type ffScanReq struct {
	Stage         string     `json:"stage"`
	SaleItemID    *uuid.UUID `json:"sale_item_id"`
	ExpiryBarcode string     `json:"expiry_barcode"`
}

// ffQty: 10 → "10", 2.5 → "2.5"
func ffQty(q float64) string {
	return strconv.FormatFloat(math.Round(q*10000)/10000, 'f', -1, 64)
}

// ffBatchOpen: sisa yang masih boleh di-scan di baris ini untuk batch tersebut.
// PICK = sisa qty nota (batch bebas), CHECK = hasil picking batch itu yang belum dicek.
func ffBatchOpen(ln *ffLine, stage, batch string) float64 {
	if stage != "CHECK" {
		return ln.Qty - ln.PickedQty
	}
	open := 0.0
	for _, p := range ln.Picks {
		if p.BatchNumber == batch {
			open += p.Qty
		}
	}
	for _, p := range ln.Checks {
		if p.BatchNumber == batch {
			open -= p.Qty
		}
	}
	return open
}

// ffMatchLabel mencari baris nota & batch dari label ED. Baris yang masih kurang diutamakan; bila semua sudah
// lengkap, baris pertama yang cocok dikembalikan (open=false) supaya pesannya jelas.
func ffMatchLabel(tx *gorm.DB, warehouseID uuid.UUID, lines []ffLine, stage string, only *uuid.UUID, label string) (line *ffLine, batch *models.ProductBatch, open bool) {
	for i := range lines {
		ln := &lines[i]
		if only != nil && ln.SaleItemID != *only {
			continue
		}
		var batches []models.ProductBatch
		tx.Where("warehouse_id = ? AND product_id = ?", warehouseID, ln.ProductID).
			Order("(CASE WHEN current_qty > 0 THEN 0 ELSE 1 END) ASC, expired_date ASC, created_at ASC").
			Find(&batches)
		for j := range batches {
			b := &batches[j]
			if !services.MatchExpiryBarcode(label, b.ExpiryBarcode, ln.ProductCode, b.BatchNumber, b.ExpiredDate) {
				continue
			}
			if ffBatchOpen(ln, stage, b.BatchNumber) > qtyEps {
				return ln, b, true
			}
			if line == nil {
				line, batch = ln, b
			}
			break
		}
	}
	return line, batch, false
}

// ffSameLabelProducts: nama obat berbeda di nota yang cocok dengan label yang sama. Label hanya berisi batch & ED,
// jadi dua obat dengan batch dan ED sama tidak bisa dibedakan dari scan saja.
func ffSameLabelProducts(tx *gorm.DB, warehouseID uuid.UUID, lines []ffLine, stage, label string) []string {
	seen := map[uuid.UUID]bool{}
	var names []string
	for i := range lines {
		ln := lines[i]
		if seen[ln.ProductID] {
			continue
		}
		_, b, _ := ffMatchLabel(tx, warehouseID, lines[i:i+1], stage, nil, label)
		if b == nil {
			continue
		}
		if stage == "CHECK" { // checker hanya memeriksa batch yang memang diambil picker
			picked := false
			for _, p := range ln.Picks {
				picked = picked || p.BatchNumber == b.BatchNumber
			}
			if !picked {
				continue
			}
		}
		seen[ln.ProductID] = true
		names = append(names, ln.ProductName)
	}
	return names
}

// ffShortLabelError: label batch + ED (tanpa kode barang) yang tidak cocok dengan nota (atau dengan item yang dipilih).
func ffShortLabelError(tx *gorm.DB, companyID, warehouseID uuid.UUID, lines []ffLine, stage string, only *uuid.UUID, label, batch, ed string) string {
	if only != nil {
		if ln, _, _ := ffMatchLabel(tx, warehouseID, lines, stage, nil, label); ln != nil {
			return fmt.Sprintf("Label ini milik %s, bukan item yang dipilih. Lepas pilihan item atau scan barang yang benar.", ln.ProductName)
		}
	}
	exp, _ := time.Parse("060102", ed)
	owners := productsByLabel(tx, companyID, batch, ed)
	info := fmt.Sprintf("batch %s ED %s", batch, exp.Format("02/01/2006"))
	if len(owners) == 0 {
		return "SALAH BATCH: " + info + " tidak terdaftar"
	}
	for _, o := range owners {
		for _, ln := range lines {
			if ln.ProductID == o.ID && (only == nil || ln.SaleItemID == *only) {
				return fmt.Sprintf("SALAH BATCH: %s tidak ditemukan untuk %s di gudang ini", info, o.Name)
			}
		}
	}
	if len(owners) == 1 {
		return fmt.Sprintf("SALAH BARANG: %s milik %s, tidak ada di nota ini", info, owners[0].Name)
	}
	return "SALAH BARANG: " + info + " tidak ada di nota ini"
}

// ffLabelError: penjelasan kenapa label tidak cocok dengan barang mana pun di nota.
func ffLabelError(tx *gorm.DB, companyID, warehouseID uuid.UUID, lines []ffLine, stage string, only *uuid.UUID, label string) string {
	if len(resolveProductBarcode(tx, companyID, label)) > 0 {
		return "Itu barcode pabrik. Scan LABEL ED yang ditempel di barang."
	}
	code, batch, ed, ok := services.ParseExpiryBarcode(label)
	if ok && code == "" {
		return ffShortLabelError(tx, companyID, warehouseID, lines, stage, only, label, batch, ed)
	}
	if !ok {
		return "Barcode tidak dikenali. Scan LABEL ED yang ditempel di barang."
	}
	var p struct {
		ID   uuid.UUID
		Name string
	}
	tx.Raw(`SELECT id, name FROM products WHERE company_id = ? AND deleted_at IS NULL
		AND REGEXP_REPLACE(UPPER(code), '[^A-Z0-9.-]', '', 'g') = ? LIMIT 1`, companyID, code).Scan(&p)
	if p.Name == "" {
		return "SALAH BARANG: kode " + code + " pada label tidak terdaftar"
	}
	inSale := false
	for _, ln := range lines {
		if ln.ProductID != p.ID {
			continue
		}
		inSale = true
		if only == nil || ln.SaleItemID == *only {
			return fmt.Sprintf("SALAH BATCH: batch %s tidak ditemukan untuk %s di gudang ini", batch, p.Name)
		}
	}
	if inSale {
		return fmt.Sprintf("Label ini milik %s, bukan item yang dipilih. Lepas pilihan item atau scan barang yang benar.", p.Name)
	}
	return fmt.Sprintf("SALAH BARANG: %s tidak ada di nota ini", p.Name)
}

// POST /fulfillment/:id/scan — scan label ED pada satu barang; hitungan baris naik 1.
func (h *SalesHandler) ScanFulfillment(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req ffScanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data scan tidak valid", err.Error())
		return
	}
	req.Stage = strings.ToUpper(req.Stage)
	req.ExpiryBarcode = strings.ToUpper(strings.TrimSpace(req.ExpiryBarcode))
	if !ffCanStage(c, req.Stage) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak untuk tahap ini", nil)
		return
	}
	if req.ExpiryBarcode == "" {
		utils.SendError(c, http.StatusBadRequest, "Scan label ED pada barang", nil)
		return
	}
	// Grup Kirim: hanya prosesnya yang digabung. Scan selalu masuk ke invoice yang sedang dibuka; bila obatnya
	// milik invoice lain di grup, petugas diminta membuka invoice itu dulu.
	if other := ffGroupScanTarget(companyID, userID, id, req); other != id {
		var cur, oth string
		database.DB.Raw("SELECT invoice_no FROM sales WHERE id = ?", id).Scan(&cur)
		database.DB.Raw("SELECT invoice_no FROM sales WHERE id = ?", other).Scan(&oth)
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Obat ini tidak ada / sudah lengkap di %s. Obat ini untuk %s, buka invoice itu dulu.", cur, oth), nil)
		return
	}

	tx := database.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()
	sale, st, msg := lockOwnSale(tx, c, id, req.Stage)
	if st != 0 {
		tx.Rollback()
		utils.SendError(c, st, msg, nil)
		return
	}
	d, _, err := loadFulfillmentDetail(tx, companyID, id, false)
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca nota", err.Error())
		return
	}

	line, batch, open := ffMatchLabel(tx, sale.WarehouseID, d.Lines, req.Stage, req.SaleItemID, req.ExpiryBarcode)
	if line == nil {
		msg := ffLabelError(tx, companyID, sale.WarehouseID, d.Lines, req.Stage, req.SaleItemID, req.ExpiryBarcode)
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	if req.SaleItemID == nil {
		if names := ffSameLabelProducts(tx, sale.WarehouseID, d.Lines, req.Stage, req.ExpiryBarcode); len(names) > 1 {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Batch & ED ini sama untuk "+strings.Join(names, " dan ")+". Pilih dulu obatnya di daftar, lalu scan lagi.", nil)
			return
		}
	}
	if services.IsExpired(batch.ExpiredDate) {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Batch %s sudah KEDALUWARSA (%s). Jangan dikirim.", batch.BatchNumber, batch.ExpiredDate.Format("02/01/2006")), nil)
		return
	}

	if req.Stage == "CHECK" && batch.QuarantineQty > qtyEps && batch.CurrentQty-batch.QuarantineQty+qtyEps < ffReservedBase(tx, sale.WarehouseID, line.ProductID, batch.BatchNumber, batch.ExpiredDate) {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Batch %s sedang DIKARANTINA. Jangan dikirim, tolak item ini supaya diambil batch lain.", batch.BatchNumber), nil)
		return
	}

	userName := ffUserName(userID)
	warning := ""
	done, target := line.PickedQty, line.Qty
	if req.Stage == "CHECK" {
		done, target = line.CheckedQty, line.PickedQty
	}
	if !open {
		tx.Rollback()
		msg := fmt.Sprintf("Sudah lengkap %s/%s: %s. Barang ini kelebihan, jangan dimasukkan.", ffQty(done), ffQty(target), line.ProductName)
		if req.Stage == "CHECK" && target-done > qtyEps {
			pickedBatch := 0.0
			for _, p := range line.Picks {
				if p.BatchNumber == batch.BatchNumber {
					pickedBatch += p.Qty
				}
			}
			if pickedBatch > qtyEps {
				msg = fmt.Sprintf("Batch %s sudah lengkap %s/%s: %s. Sisanya harus batch lain.", batch.BatchNumber, ffQty(pickedBatch), ffQty(pickedBatch), line.ProductName)
			} else {
				msg = fmt.Sprintf("SALAH BATCH: %s tidak diambil picker untuk %s. Tolak item bila barangnya tidak sesuai.", batch.BatchNumber, line.ProductName)
			}
		}
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	// Satu scan = satu barang (sisa pecahan di bawah 1 dihitung sebagai satu scan)
	addQty := math.Min(1, ffBatchOpen(line, req.Stage, batch.BatchNumber))

	if req.Stage == "PICK" {
		availBase := batch.CurrentQty - batch.QuarantineQty - ffReservedBase(tx, sale.WarehouseID, line.ProductID, batch.BatchNumber, batch.ExpiredDate)
		avail := math.Floor(availBase/line.Multiplier*10000+qtyEps) / 10000
		if avail+qtyEps < addQty {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Stok batch %s sudah habis, dikarantina, atau sudah diambil nota lain. Ambil batch lain.", batch.BatchNumber), nil)
			return
		}
		if left := target - done - addQty; left > qtyEps && avail-addQty <= qtyEps {
			warning = fmt.Sprintf("Batch %s habis. Ambil batch lain untuk sisa %s %s.", batch.BatchNumber, ffQty(left), line.UnitName)
		}
		// FEFO hanya peringatan, cukup sekali saat batch ini mulai diambil
		started := false
		for _, p := range line.Picks {
			started = started || p.BatchNumber == batch.BatchNumber
		}
		if !started {
			var batches []models.ProductBatch
			tx.Where("warehouse_id = ? AND product_id = ? AND expired_date < ?", sale.WarehouseID, line.ProductID, batch.ExpiredDate).
				Order("expired_date ASC, created_at ASC").Find(&batches)
			for _, b := range batches {
				if services.IsExpired(b.ExpiredDate) {
					continue
				}
				if b.CurrentQty-b.QuarantineQty-ffReservedBase(tx, sale.WarehouseID, line.ProductID, b.BatchNumber, b.ExpiredDate) > qtyEps {
					w := fmt.Sprintf("FEFO: ada batch %s dengan ED lebih dekat (%s).", b.BatchNumber, b.ExpiredDate.Format("02/01/2006"))
					warning = strings.TrimSpace(w + " " + warning)
					break
				}
			}
		}
	}

	// Gabungkan dengan scan batch yang sama di baris yang sama
	var existing models.SalePick
	exp := batch.ExpiredDate
	if tx.Where("sale_id = ? AND sale_item_id = ? AND stage = ? AND batch_number = ?", sale.ID, line.SaleItemID, req.Stage, batch.BatchNumber).First(&existing).Error == nil {
		existing.Qty += addQty
		existing.BaseQty = existing.Qty * line.Multiplier
		existing.UserID, existing.UserName = userID, userName
		if err := tx.Save(&existing).Error; err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan scan", err.Error())
			return
		}
	} else {
		pk := models.SalePick{
			SaleID: sale.ID, SaleItemID: line.SaleItemID, ProductID: line.ProductID, Stage: req.Stage,
			BatchNumber: batch.BatchNumber, ExpiredDate: &exp, Qty: addQty, BaseQty: addQty * line.Multiplier,
			ExpiryBarcode: req.ExpiryBarcode, UserID: userID, UserName: userName,
		}
		if err := tx.Create(&pk).Error; err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan scan", err.Error())
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan scan", err.Error())
		return
	}

	out, _, _ := loadFulfillmentDetail(database.DB, companyID, id, req.Stage == "PICK")
	utils.SendSuccess(c, fmt.Sprintf("%s/%s %s batch %s", ffQty(done+addQty), ffQty(target), line.ProductName, batch.BatchNumber),
		gin.H{"detail": out, "warning": warning, "sale_item_id": line.SaleItemID})
}

// DELETE /fulfillment/:id/picks/:pickId — batalkan hasil scan satu batch. ?qty=1 hanya mengurangi satu barang.
func (h *SalesHandler) UndoFulfillmentScan(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err1 := uuid.Parse(c.Param("id"))
	pickID, err2 := uuid.Parse(c.Param("pickId"))
	if err1 != nil || err2 != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var pk models.SalePick
	if err := database.DB.Where("id = ? AND sale_id = ?", pickID, id).First(&pk).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Hasil scan tidak ditemukan", nil)
		return
	}
	if !ffCanStage(c, pk.Stage) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak", nil)
		return
	}
	minus := 0.0
	if v := c.Query("qty"); v != "" {
		if minus, err1 = strconv.ParseFloat(v, 64); err1 != nil || !(minus > 0) {
			utils.SendError(c, http.StatusBadRequest, "Jumlah yang dikurangi tidak valid", nil)
			return
		}
	}
	tx := database.DB.Begin()
	if _, st, msg := lockOwnSale(tx, c, id, pk.Stage); st != 0 {
		tx.Rollback()
		utils.SendError(c, st, msg, nil)
		return
	}
	// Baca ulang setelah nota terkunci: scan lain bisa baru saja menambah hitungan
	if err := tx.Where("id = ? AND sale_id = ?", pickID, id).First(&pk).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Hasil scan tidak ditemukan", nil)
		return
	}
	var err error
	if minus > 0 && pk.Qty-minus > qtyEps {
		per := pk.BaseQty / pk.Qty
		pk.Qty -= minus
		pk.BaseQty = pk.Qty * per
		err = tx.Save(&pk).Error
	} else {
		err = tx.Delete(&pk).Error
	}
	if err == nil {
		err = tx.Commit().Error
	}
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membatalkan scan", err.Error())
		return
	}
	d, _, _ := loadFulfillmentDetail(database.DB, companyID, id, pk.Stage == "PICK")
	utils.SendSuccess(c, "Scan dibatalkan", d)
}

// POST /fulfillment/:id/release {stage} — kembalikan nota ke antrian (hasil scan tahap ini dihapus).
func (h *SalesHandler) ReleaseFulfillment(c *gin.Context) {
	h.ffTransition(c, "release")
}

// POST /fulfillment/:id/finish {stage} — PICK: semua baris lengkap → MENUNGGU_CEK.
// CHECK: semua hasil picking cocok → stok & jurnal dibukukan, SIAP_KIRIM.
func (h *SalesHandler) FinishFulfillment(c *gin.Context) {
	h.ffTransition(c, "finish")
}

// POST /fulfillment/:id/short {stage:"PICK", note} — stok fisik kurang, nota dikembalikan ke Admin untuk revisi qty.
func (h *SalesHandler) ShortFulfillment(c *gin.Context) {
	h.ffTransition(c, "short")
}

// POST /fulfillment/:id/reject {stage:"CHECK", note} — barang tidak sesuai, kembali ke picker yang sama.
func (h *SalesHandler) RejectFulfillment(c *gin.Context) {
	h.ffTransition(c, "reject")
}

func (h *SalesHandler) ffTransition(c *gin.Context, action string) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	stage, body := ffStageFromBody(c)
	note, _ := body["note"].(string)
	note = strings.TrimSpace(note)
	if (action == "short" && stage != "PICK") || (action == "reject" && stage != "CHECK") {
		utils.SendError(c, http.StatusBadRequest, "Tahap tidak sesuai untuk aksi ini", nil)
		return
	}
	if !ffCanStage(c, stage) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak untuk tahap ini", nil)
		return
	}
	if action == "short" && note == "" {
		utils.SendError(c, http.StatusBadRequest, "Isi alasan / keterangan", nil)
		return
	}

	tx := database.DB.Begin()
	sale, st, msg := lockOwnSale(tx, c, id, stage, action == "release")
	if st != 0 {
		tx.Rollback()
		utils.SendError(c, st, msg, nil)
		return
	}
	if stage == "CHECK" && action == "finish" && ffCheckerAckPending(sale.ID) > 0 {
		tx.Rollback()
		utils.SendError(c, http.StatusConflict, "Ada item yang DIBATALKAN. Keluarkan dari paket lalu tekan KONFIRMASI dulu.", nil)
		return
	}
	d, _, err := loadFulfillmentDetail(tx, companyID, id, false)
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca nota", err.Error())
		return
	}
	now := time.Now()
	who := ffUserName(userID)
	upd := map[string]interface{}{}
	resultMsg := ""

	switch action {
	case "release":
		// "Serahkan Tugas": nota kembali ke antrian, hasil scan tahap ini dihapus
		if stage == "PICK" {
			tx.Where("sale_id = ?", sale.ID).Delete(&models.SalePick{})
			upd = map[string]interface{}{"fulfillment_status": ffWaitPick, "picker_id": nil, "picker_name": "", "pick_started_at": nil,
				"checker_id": nil, "checker_name": "", "check_started_at": nil, "pick_overdue_notified_at": nil, "claim_warn_notified_at": nil}
		} else {
			tx.Where("sale_id = ? AND stage = 'CHECK'", sale.ID).Delete(&models.SalePick{})
			upd = map[string]interface{}{"fulfillment_status": ffWaitChk, "checker_id": nil, "checker_name": "", "check_started_at": nil}
		}
		tx.Model(&models.SaleItem{}).Where("sale_id = ?", sale.ID).Updates(map[string]interface{}{"check_status": "", "check_note": ""})
		ffLog(tx, companyID, sale.ID, nil, stage, "RELEASE", "", "", 0, note, userID)
		resultMsg = "Tugas diserahkan, nota kembali ke antrian"

	case "short":
		var parts []string
		for _, ln := range d.Lines {
			if ln.Qty-ln.PickedQty > qtyEps {
				parts = append(parts, fmt.Sprintf("%s: nota %.2f, ada %.2f %s", ln.ProductName, ln.Qty, ln.PickedQty, ln.UnitName))
			}
		}
		if len(parts) == 0 {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Semua baris sudah lengkap, gunakan Selesai Picking", nil)
			return
		}
		upd = map[string]interface{}{"fulfillment_status": ffRevise,
			"fulfillment_note": fmt.Sprintf("[%s] Stok kurang (picker %s): %s. Keterangan: %s", now.Format("02/01 15:04"), who, strings.Join(parts, "; "), note)}
		resultMsg = "Nota dikirim ke Admin untuk revisi qty"

	case "reject":
		// "Kirim Revisi": hanya item yang ditolak checker yang dikembalikan ke picker yang sama.
		// Item lain tetap (hasil picking & cek tidak diulang). Tanpa item ditandai = semua item ditolak.
		var rejected []models.SaleItem
		tx.Where("sale_id = ? AND check_status = 'DITOLAK'", sale.ID).Find(&rejected)
		if len(rejected) == 0 {
			if note == "" {
				tx.Rollback()
				utils.SendError(c, http.StatusBadRequest, "Tandai item yang salah dengan Tolak Item, atau isi alasan untuk menolak semua", nil)
				return
			}
			tx.Model(&models.SaleItem{}).Where("sale_id = ?", sale.ID).Updates(map[string]interface{}{"check_status": "DITOLAK", "check_note": note})
			tx.Where("sale_id = ?", sale.ID).Find(&rejected)
		}
		var names []string
		for _, it := range rejected {
			tx.Where("sale_item_id = ?", it.ID).Delete(&models.SalePick{})
			for _, ln := range d.Lines {
				if ln.SaleItemID == it.ID {
					names = append(names, fmt.Sprintf("%s (%s)", ln.ProductName, strings.TrimSpace(it.CheckNote)))
				}
			}
		}
		summary := strings.Join(names, "; ")
		if note != "" {
			summary += ". " + note
		}
		// checker tetap tercatat: setelah picker selesai, nota langsung kembali ke checker yang sama
		upd = map[string]interface{}{"fulfillment_status": ffPicking, "picked_at": nil, "pick_started_at": now, "pick_overdue_notified_at": nil,
			"fulfillment_note": fmt.Sprintf("[%s] Ditolak checker %s: %s", now.Format("02/01 15:04"), who, summary)}
		ffLog(tx, companyID, sale.ID, nil, "CHECK", "SEND_REVISION", "", "", 0, summary, userID)
		note = summary
		resultMsg = fmt.Sprintf("%d item dikembalikan ke picker %s untuk diperbaiki", len(rejected), sale.PickerName)

	case "finish":
		if stage == "PICK" {
			var short []string
			for _, ln := range d.Lines {
				if math.Abs(ln.Qty-ln.PickedQty) > qtyEps {
					short = append(short, fmt.Sprintf("%s (%.2f/%.2f %s)", ln.ProductName, ln.PickedQty, ln.Qty, ln.UnitName))
				}
			}
			if len(short) > 0 {
				tx.Rollback()
				utils.SendError(c, http.StatusBadRequest, "Belum lengkap: "+strings.Join(short, ", ")+". Bila stok fisik kurang, pilih Lapor Stok Kurang.", nil)
				return
			}
			upd = map[string]interface{}{"fulfillment_status": ffWaitChk, "picked_at": now, "fulfillment_note": ""}
			resultMsg = "Picking selesai, nota masuk antrian Checker"
			// Hasil revisi (item ditolak checker) kembali ke checker yang sama
			if sale.CheckerID != nil {
				upd["fulfillment_status"] = ffChecking
				tx.Model(&models.SaleItem{}).Where("sale_id = ? AND check_status = 'DITOLAK'", sale.ID).Update("check_status", "REVISI")
				resultMsg = "Revisi selesai, nota kembali ke checker " + sale.CheckerName
			} else if sale.ShipGroupID != nil {
				// Grup Kirim: bila invoice lain di grup sedang dicek, ikut ke checker yang sama
				var grp struct {
					CheckerID   *uuid.UUID
					CheckerName string
				}
				tx.Raw("SELECT checker_id, checker_name FROM sales WHERE ship_group_id = ? AND id <> ? AND fulfillment_status = ? AND deleted_at IS NULL LIMIT 1",
					*sale.ShipGroupID, sale.ID, ffChecking).Scan(&grp)
				if grp.CheckerID != nil {
					upd["fulfillment_status"], upd["checker_id"], upd["checker_name"], upd["check_started_at"] = ffChecking, *grp.CheckerID, grp.CheckerName, now
					resultMsg = "Picking selesai, langsung masuk ke checker " + grp.CheckerName + " (grup kirim)"
				}
			}
		} else {
			var bad []string
			for _, ln := range d.Lines {
				pk, ck := map[string]float64{}, map[string]float64{}
				for _, p := range ln.Picks {
					pk[p.BatchNumber] += p.Qty
				}
				for _, p := range ln.Checks {
					ck[p.BatchNumber] += p.Qty
				}
				for b, q := range pk {
					if math.Abs(q-ck[b]) > qtyEps {
						bad = append(bad, fmt.Sprintf("%s batch %s (%.2f/%.2f)", ln.ProductName, b, ck[b], q))
					}
				}
			}
			if len(bad) > 0 {
				tx.Rollback()
				utils.SendError(c, http.StatusBadRequest, "Belum dicek: "+strings.Join(bad, ", "), nil)
				return
			}
			if st, msg := postFulfilledSaleTx(tx, sale, d, companyID, branchID, userID); st != 0 {
				tx.Rollback()
				utils.SendError(c, st, msg, nil)
				return
			}
			upd = map[string]interface{}{"fulfillment_status": ffWaitPrint, "checked_at": now, "status": "POSTED", "fulfillment_note": "", "print_warn_notified_at": nil}
			tx.Model(&models.SaleItem{}).Where("sale_id = ?", sale.ID).Updates(map[string]interface{}{"check_status": "", "check_note": ""})
			resultMsg = "Pengecekan lulus. Sekarang CETAK FAKTUR, lalu scan barcode faktur untuk masuk Pengiriman."
		}
	}

	if err := tx.Model(&models.Sale{}).Where("id = ?", sale.ID).Updates(upd).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui status nota", err.Error())
		return
	}
	tx.Create(&models.AuditLog{
		CompanyID: companyID, UserID: userID, Category: "TRANSAKSI", Action: strings.ToUpper(stage + " " + action),
		Entity: "PENJUALAN", EntityID: sale.ID.String(), DocNo: sale.InvoiceNo, Status: "Sukses",
		Description: fmt.Sprintf("%s nota %s oleh %s", resultMsg, sale.InvoiceNo, who), IPAddress: c.ClientIP(), CreatedAt: now,
	})
	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan", err.Error())
		return
	}
	switch {
	case action == "release" && stage == "PICK":
		pushFulfillment(id, "new_pick", userID, "")
	case action == "finish" && stage == "PICK" && upd["fulfillment_status"] == ffChecking:
		pushFulfillment(id, "back_to_checker", userID, "")
	case action == "release" && stage == "CHECK", action == "finish" && stage == "PICK":
		pushFulfillment(id, "new_check", userID, "")
	case action == "reject":
		pushFulfillment(id, "returned", userID, "Revisi checker: "+note)
	}
	// Kabar ke web ERP (Admin)
	switch {
	case action == "finish" && stage == "PICK":
		pushFulfillmentWeb(id, "pick_done", "")
	case action == "finish" && stage == "CHECK":
		pushFulfillmentWeb(id, "check_done", "")
	case action == "short":
		pushFulfillmentWeb(id, "short", note)
	case action == "reject":
		pushFulfillmentWeb(id, "check_rejected", note)
	}
	out, _, _ := loadFulfillmentDetail(database.DB, companyID, id, false)
	utils.SendSuccess(c, resultMsg, out)
}

// postFulfilledSaleTx: stok keluar per batch hasil scan + pecah baris faktur per batch + jurnal SALE.
// Jurnal memakai RefType SALE & stok DocType SALE_INVOICE dengan No. faktur, sehingga tombol Kirim
// (ShipSale) hanya membuat Surat Jalan tanpa membukukan ulang.
func postFulfilledSaleTx(tx *gorm.DB, sale *models.Sale, d *ffDetail, companyID, branchID, userID uuid.UUID) (int, string) {
	var items []models.SaleItem
	tx.Where("sale_id = ?", sale.ID).Find(&items)
	byID := map[uuid.UUID]models.SaleItem{}
	for _, it := range items {
		byID[it.ID] = it
	}

	var totalCOGS, itemDiscounts float64
	for _, ln := range d.Lines {
		it, ok := byID[ln.SaleItemID]
		if !ok {
			return http.StatusBadRequest, "Baris nota berubah, muat ulang"
		}
		itemDiscounts += it.Discount
		// Satukan scan per batch
		type grp struct {
			batch string
			exp   *time.Time
			qty   float64
		}
		var groups []grp
		idx := map[string]int{}
		for _, p := range ln.Picks {
			if i, ok := idx[p.BatchNumber]; ok {
				groups[i].qty += p.Qty
				continue
			}
			idx[p.BatchNumber] = len(groups)
			groups = append(groups, grp{p.BatchNumber, p.ExpiredDate, p.Qty})
		}
		sort.SliceStable(groups, func(i, j int) bool {
			return groups[i].exp != nil && groups[j].exp != nil && groups[i].exp.Before(*groups[j].exp)
		})

		for gi, g := range groups {
			baseQty := g.qty * ln.Multiplier
			var b models.ProductBatch
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("warehouse_id = ? AND product_id = ? AND batch_number = ?", sale.WarehouseID, ln.ProductID, g.batch).
				Order("expired_date ASC").First(&b).Error; err != nil || b.CurrentQty+qtyEps < baseQty {
				return http.StatusBadRequest, fmt.Sprintf("Stok batch %s %s tidak cukup lagi (tersisa %.2f). Tolak ke picker untuk ambil batch lain.", g.batch, ln.ProductName, b.CurrentQty)
			}
			_, deducted, err := services.MutateStockWithBatches(tx, services.StockMutationParams{
				CompanyID: companyID, BranchID: branchID, WarehouseID: sale.WarehouseID, ProductID: ln.ProductID,
				DocType: "SALE_INVOICE", DocNo: sale.InvoiceNo, MovementType: "OUT", Qty: baseQty,
				BatchNumber: g.batch, ExpiredDate: g.exp, RackUnitID: &ln.UnitID,
				Notes:     fmt.Sprintf("Penjualan Faktur: %s (picking %s, cek %s)", sale.InvoiceNo, sale.PickerName, sale.CheckerName),
				CreatedBy: userID,
			})
			if err != nil {
				return http.StatusBadRequest, fmt.Sprintf("%s: %s", ln.ProductName, err.Error())
			}
			costBase := 0.0
			for _, db := range deducted {
				costBase = db.CostPrice
			}
			totalCOGS += math.Round(costBase*baseQty*100) / 100

			prop := 1.0
			if it.Qty > 0 {
				prop = g.qty / it.Qty
			}
			disc := it.Discount * prop
			fields := map[string]interface{}{
				"qty": g.qty, "discount": disc, "total_amount": g.qty*it.UnitPrice - disc,
				"batch_number": g.batch, "expired_date": g.exp, "cost_price": costBase * ln.Multiplier,
			}
			if gi == 0 {
				if err := tx.Model(&models.SaleItem{}).Where("id = ?", it.ID).Updates(fields).Error; err != nil {
					return http.StatusInternalServerError, "Gagal memperbarui item penjualan"
				}
			} else {
				extra := models.SaleItem{UnitWeight: it.UnitWeight, SaleID: sale.ID, ProductID: it.ProductID, UnitID: it.UnitID, Qty: g.qty, UnitPrice: it.UnitPrice,
					CostPrice: costBase * ln.Multiplier, Discount: disc, TotalAmount: g.qty*it.UnitPrice - disc,
					BatchNumber: g.batch, ExpiredDate: g.exp, TebusMurahID: it.TebusMurahID}
				if err := tx.Create(&extra).Error; err != nil {
					return http.StatusInternalServerError, "Gagal menyimpan item penjualan"
				}
			}
		}
		if sale.SalesOrderID != nil {
			tx.Model(&models.SalesOrderItem{}).Where("sales_order_id = ? AND product_id = ?", *sale.SalesOrderID, ln.ProductID).
				Update("delivered_qty", gorm.Expr("LEAST(qty, ?)", ln.Qty))
		}
	}

	// Jurnal (logika sama dengan postSaleLinesTx; DP dari SO memakai Uang Muka Penjualan)
	r2 := func(v float64) float64 { return math.Round(v*100) / 100 }
	cashCode := sale.FulfillmentCashAccount
	if cashCode == "" {
		cashCode = "1-1121"
	}
	fromSODP := sale.SalesOrderID != nil && !ffIsBackingSO(tx, sale.SalesOrderID) // DP dibayar di SO
	if fromSODP {
		cashCode = "2-1200"
	}
	discAcc := services.ResolveSettingAccountCodeWithFallback(tx, companyID, "sales_price_discount", "sales_discount", "4-1200", "POTONGAN PENJUALAN", "REVENUE", "SALES", "DEBIT")
	incomeAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_income", "4-1000", "Pendapatan Penjualan Obat", "REVENUE", "SALES", "CREDIT")
	recvAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_credit_receivable", "1-1201", "Piutang Usaha Pelanggan", "ASSET", "RECEIVABLE", "DEBIT")
	taxAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_tax", "2-4110", "Utang PPN Keluaran", "LIABILITY", "TAX_PAYABLE", "CREDIT")
	hppAcc := services.ResolveSettingAccountCode(tx, companyID, "cogs", "5-1000", "HPP Penjualan", "EXPENSE", "COGS", "DEBIT")
	invAcc := services.InventoryAccountCode(tx, companyID)

	paid := r2(math.Max(0, math.Min(sale.PaidAmount, sale.TotalAmount)))
	remaining := r2(math.Max(0, sale.TotalAmount-paid))
	totalDiscount := r2(math.Max(0, itemDiscounts+sale.Discount))
	taxCredit := r2(math.Max(0, sale.TaxAmount))
	if taxCredit > paid+remaining+totalDiscount {
		taxCredit = r2(paid + remaining + totalDiscount)
	}
	var e []services.JournalEntryParam
	if paid > 0 {
		e = append(e, services.JournalEntryParam{AccountCode: cashCode, Debit: paid, Description: fmt.Sprintf("Pembayaran Faktur %s", sale.InvoiceNo)})
	}
	if remaining > 0 {
		e = append(e, services.JournalEntryParam{AccountCode: recvAcc, Debit: remaining, Description: fmt.Sprintf("Piutang Penjualan Faktur %s", sale.InvoiceNo)})
	}
	if totalDiscount > 0 {
		e = append(e, services.JournalEntryParam{AccountCode: discAcc, Debit: totalDiscount, Description: fmt.Sprintf("Potongan Penjualan Faktur %s", sale.InvoiceNo)})
	}
	e = append(e, services.JournalEntryParam{AccountCode: incomeAcc, Credit: r2(math.Max(0, paid+remaining+totalDiscount-taxCredit)), Description: fmt.Sprintf("Pendapatan Penjualan Faktur %s", sale.InvoiceNo)})
	if taxCredit > 0 {
		e = append(e, services.JournalEntryParam{AccountCode: taxAcc, Credit: taxCredit, Description: fmt.Sprintf("PPN Keluaran Faktur %s", sale.InvoiceNo)})
	}
	if totalCOGS > 0 {
		e = append(e,
			services.JournalEntryParam{AccountCode: hppAcc, Debit: r2(totalCOGS), Description: fmt.Sprintf("HPP Faktur %s", sale.InvoiceNo)},
			services.JournalEntryParam{AccountCode: invAcc, Credit: r2(totalCOGS), Description: fmt.Sprintf("Pengurangan Persediaan Faktur %s", sale.InvoiceNo)},
		)
	}
	if _, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
		CompanyID: companyID, BranchID: sale.BranchID, Date: time.Now(), RefType: "SALE", RefNo: sale.InvoiceNo,
		Description: fmt.Sprintf("Jurnal Penjualan Faktur %s", sale.InvoiceNo), CreatedBy: userID, Entries: e,
	}); err != nil {
		return http.StatusInternalServerError, "Gagal membuat jurnal penjualan: " + err.Error()
	}
	if paid > 0 && !fromSODP {
		syncSaleCashTransaction(tx, sale, companyID, sale.BranchID, userID, cashCode, paid)
	}
	return 0, ""
}

// PUT /fulfillment/:id/revise {items:[{sale_item_id, qty}], note} — Admin merevisi qty setelah picker lapor stok kurang.
// Qty 0 = baris dihapus. Total faktur dihitung ulang; nota kembali ke picker yang sama.
func (h *SalesHandler) ReviseFulfillment(c *gin.Context) {
	if !isFulfillmentAdmin(c) {
		utils.SendError(c, http.StatusForbidden, "Revisi nota hanya untuk Admin", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		Items []struct {
			SaleItemID uuid.UUID `json:"sale_item_id"`
			Qty        float64   `json:"qty"`
		} `json:"items"`
		Note string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Items) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Data revisi tidak valid", nil)
		return
	}
	tx := database.DB.Begin()
	var sale models.Sale
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ?", id, companyID).First(&sale).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Nota tidak ditemukan", nil)
		return
	}
	if sale.FulfillmentStatus != ffRevise && sale.FulfillmentStatus != ffWaitPick {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Qty hanya bisa direvisi saat nota menunggu picking atau diminta revisi picker", nil)
		return
	}
	before, errHold := services.SaleBaseQty(tx, sale.ID)
	if errHold != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa stok", errHold.Error())
		return
	}
	var items []models.SaleItem
	tx.Where("sale_id = ?", sale.ID).Find(&items)
	newQty := map[uuid.UUID]float64{}
	for _, r := range req.Items {
		if r.Qty < 0 {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Qty tidak boleh negatif", nil)
			return
		}
		newQty[r.SaleItemID] = r.Qty
	}
	oldSubtotal := sale.Subtotal
	var subtotal float64
	kept := 0
	for _, it := range items {
		q, ok := newQty[it.ID]
		if !ok {
			q = it.Qty
		}
		if q <= qtyEps || math.Abs(q-it.Qty) > qtyEps {
			var pname string
			tx.Raw("SELECT name FROM products WHERE id = ?", it.ProductID).Scan(&pname)
			itemID := it.ID
			ffLog(tx, companyID, sale.ID, &itemID, "ADMIN", "REVISE_QTY", pname, "", q, fmt.Sprintf("qty %g → %g", it.Qty, q), userID)
		}
		if q <= qtyEps {
			tx.Where("sale_item_id = ?", it.ID).Delete(&models.SalePick{})
			tx.Delete(&it)
			continue
		}
		kept++
		if math.Abs(q-it.Qty) > qtyEps {
			disc := 0.0
			if it.Qty > 0 {
				disc = it.Discount * q / it.Qty
			}
			tx.Model(&models.SaleItem{}).Where("id = ?", it.ID).Updates(map[string]interface{}{"qty": q, "discount": disc, "total_amount": q*it.UnitPrice - disc})
			// Hasil picking yang melebihi qty baru dihapus, picker scan ulang baris itu
			var picked float64
			tx.Raw("SELECT COALESCE(SUM(qty),0) FROM sale_picks WHERE sale_item_id = ? AND stage = 'PICK' AND deleted_at IS NULL", it.ID).Scan(&picked)
			if picked > q+qtyEps {
				tx.Where("sale_item_id = ?", it.ID).Delete(&models.SalePick{})
			}
			subtotal += q*it.UnitPrice - disc
		} else {
			subtotal += it.TotalAmount
		}
	}
	if kept == 0 {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Semua baris bernilai 0. Batalkan / hapus faktur bila tidak jadi dikirim.", nil)
		return
	}
	if msg, err := checkStockHoldTx(tx, &sale, before); err != nil || msg != "" {
		tx.Rollback()
		if err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa stok", err.Error())
		} else {
			utils.SendError(c, http.StatusBadRequest, msg, nil)
		}
		return
	}
	r2 := func(v float64) float64 { return math.Round(v*100) / 100 }
	discount := sale.Discount
	if oldSubtotal > 0 {
		discount = sale.Discount * subtotal / oldSubtotal
	}
	tax, taxAddOn := salesTax(subtotal-discount, sale.TaxPercent, sale.TaxInclude)
	total := subtotal - discount + taxAddOn + sale.ShippingFee
	remaining := math.Max(0, total-sale.PaidAmount)
	payStatus := "UNPAID"
	if remaining <= 0.005 {
		payStatus = "PAID"
	} else if sale.PaidAmount > 0 {
		payStatus = "PARTIAL"
	}
	nextStatus := ffWaitPick
	if sale.PickerID != nil {
		nextStatus = ffPicking
	}
	who := ffUserName(userID)
	note := fmt.Sprintf("[%s] Direvisi Admin %s", time.Now().Format("02/01 15:04"), who)
	if strings.TrimSpace(req.Note) != "" {
		note += ": " + strings.TrimSpace(req.Note)
	}
	if err := tx.Model(&models.Sale{}).Where("id = ?", sale.ID).Updates(map[string]interface{}{
		"subtotal": r2(subtotal), "discount": r2(discount), "tax_amount": r2(tax), "total_amount": r2(total),
		"remaining_amount": r2(remaining), "payment_status": payStatus, "fulfillment_status": nextStatus,
		"fulfillment_note": note, "updated_by": userID,
	}).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan revisi", err.Error())
		return
	}
	if !commitTx(c, tx) {
		return
	}
	if nextStatus == ffPicking {
		pushFulfillment(id, "returned", userID, "Qty direvisi Admin")
	} else {
		pushFulfillment(id, "new_pick", userID, "")
	}
	d, _, _ := loadFulfillmentDetail(database.DB, companyID, id, false)
	utils.SendSuccess(c, "Qty nota direvisi, dikembalikan ke picker", d)
}

// ffGroupScanTarget: untuk nota dalam Grup Kirim, cari invoice (yang dipegang user di tahap ini) yang
// punya baris sesuai label ED dan masih kurang. Baris yang dipilih (sale_item_id) selalu diutamakan.
func ffGroupScanTarget(companyID, userID, saleID uuid.UUID, req ffScanReq) uuid.UUID {
	var groupID *uuid.UUID
	database.DB.Raw("SELECT ship_group_id FROM sales WHERE id = ?", saleID).Row().Scan(&groupID) // Row(): Scan langsung ke uuid.UUID gagal
	if groupID == nil {
		return saleID
	}
	holder, status := "picker_id", ffPicking
	if req.Stage == "CHECK" {
		holder, status = "checker_id", ffChecking
	}
	if req.SaleItemID != nil {
		var sid uuid.UUID
		database.DB.Raw("SELECT s.id FROM sale_items si JOIN sales s ON s.id = si.sale_id WHERE si.id = ? AND s.ship_group_id = ?", *req.SaleItemID, *groupID).Row().Scan(&sid)
		if sid != uuid.Nil {
			return sid
		}
		return saleID
	}
	var sales []uuid.UUID
	database.DB.Raw("SELECT id FROM sales WHERE ship_group_id = ? AND deleted_at IS NULL AND fulfillment_status = ? AND "+holder+" = ? ORDER BY (id = ?) DESC, created_at",
		*groupID, status, userID, saleID).Scan(&sales)
	for _, sid := range sales {
		d, s, err := loadFulfillmentDetail(database.DB, companyID, sid, false)
		if err != nil {
			continue
		}
		if _, _, open := ffMatchLabel(database.DB, s.WarehouseID, d.Lines, req.Stage, nil, req.ExpiryBarcode); open {
			return sid
		}
	}
	return saleID
}
