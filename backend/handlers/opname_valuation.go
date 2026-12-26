package handlers

import (
	"fmt"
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
)

// Kunci Pengaturan Akun (grup Stok → "Selisih Opname"). Satu akun menampung selisih lebih (kredit) dan kurang (debit).
const opnameAccountKey = "item_opname"

// lastPurchaseCostBase: harga beli terakhir per SATUAN TERKECIL (dasar). Diambil dari faktur pembelian
// berstatus POSTED yang terbaru; bila dibeli dalam dus/box, harganya dibagi isi satuannya.
func lastPurchaseCostBase(tx *gorm.DB, productID uuid.UUID) (float64, bool) {
	var r struct {
		UnitID    uuid.UUID
		UnitPrice float64
	}
	res := tx.Raw(`SELECT pi.unit_id, pi.unit_price FROM purchase_items pi JOIN purchases p ON p.id = pi.purchase_id
		WHERE pi.product_id = ? AND pi.deleted_at IS NULL AND p.deleted_at IS NULL AND p.status = 'POSTED' AND pi.unit_price > 0
		ORDER BY p.date DESC, p.created_at DESC, pi.created_at DESC LIMIT 1`, productID).Scan(&r)
	if res.Error != nil || res.RowsAffected == 0 || r.UnitPrice <= 0 {
		return 0, false
	}
	mult := services.UnitMultiplier(tx, productID, r.UnitID)
	if mult <= 0 {
		mult = 1
	}
	return r.UnitPrice / mult, true
}

// opnameAccount: akun selisih yang dipakai lembar ini. Urutan: pilihan di lembar → Pengaturan Akun "Selisih Opname" → akun lama
// (selisih lebih = Pendapatan Lain-lain, selisih kurang = Beban Item Keluar). net > 0 berarti selisih lebih.
func opnameAccountCode(tx *gorm.DB, op *models.StockOpname, net float64) (code string, id *uuid.UUID) {
	var acc models.Account
	if op.DiffAccountID != nil {
		if err := tx.Where("id = ? AND company_id = ?", *op.DiffAccountID, op.CompanyID).First(&acc).Error; err == nil && acc.Code != "" {
			return acc.Code, &acc.ID
		}
	}
	var st models.AccountSetting
	if err := tx.Where("company_id = ? AND key = ?", op.CompanyID, opnameAccountKey).Preload("Account").First(&st).Error; err == nil && st.Account != nil && st.Account.Code != "" {
		return st.Account.Code, &st.Account.ID
	}
	if net >= 0 {
		return services.OtherIncomeAccountCode(tx, op.CompanyID), nil
	}
	return services.ResolveSettingAccountCode(tx, op.CompanyID, "item_out_expense", "6-4000", "Beban Item Keluar / Pemusnahan / Selisih Stok", "EXPENSE", "OPERATING_EXPENSE", "DEBIT"), nil
}

// postOpnameDiffJournal: selisih lebih dan kurang dinetto ke satu akun. Bersih lebih: Dr Persediaan, Cr akun selisih.
// Bersih kurang: Dr akun selisih, Cr Persediaan.
func postOpnameDiffJournal(tx *gorm.DB, op *models.StockOpname, userID uuid.UUID, gain, loss float64) (*uuid.UUID, error) {
	net := round2(gain - loss)
	code, accID := opnameAccountCode(tx, op, net)
	if net == 0 {
		return accID, nil
	}
	var wname string
	tx.Raw("SELECT COALESCE(name, '') FROM warehouses WHERE id = ?", op.WarehouseID).Scan(&wname)
	arah := "LEBIH"
	if net < 0 {
		arah = "KURANG"
	}
	// keterangan otomatis: dari opname mana, gudang mana, dan arah selisihnya
	desc := fmt.Sprintf("Selisih %s Stock Opname %s gudang %s (lebih %s, kurang %s)", arah, op.OpnameNo, wname, fmtRp(gain), fmtRp(loss))
	inv := services.InventoryAccountCode(tx, op.CompanyID)
	var entries []services.JournalEntryParam
	if net > 0 {
		entries = []services.JournalEntryParam{{AccountCode: inv, Debit: net, Description: desc}, {AccountCode: code, Credit: net, Description: desc}}
	} else {
		entries = []services.JournalEntryParam{{AccountCode: code, Debit: -net, Description: desc}, {AccountCode: inv, Credit: -net, Description: desc}}
	}
	_, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{CompanyID: op.CompanyID, BranchID: op.BranchID, Date: time.Now(), RefType: "OPNAME",
		RefNo: op.OpnameNo, Description: desc, CreatedBy: userID, Entries: entries})
	return accID, err
}

func fmtRp(v float64) string { return fmt.Sprintf("Rp %.0f", v) }

// PUT /inventory/opname/:id/account {account_id|null} — pilih akun selisih untuk lembar ini (sebelum disetujui).
func (h *InventoryHandler) SetOpnameAccount(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req struct {
		AccountID *uuid.UUID `json:"account_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data akun tidak valid", err.Error())
		return
	}
	ok := stockTx(c, func(tx *gorm.DB) error {
		var op models.StockOpname
		if err := lockOpname(tx, c, &op, opnameDraft, opnameWaiting); err != nil {
			return err
		}
		if req.AccountID != nil {
			var acc models.Account
			if err := tx.Where("id = ? AND company_id = ?", *req.AccountID, companyID).First(&acc).Error; err != nil {
				return docErr("Akun tidak ditemukan")
			}
			if acc.IsHeader || !acc.IsActive {
				return docErr("Pilih akun detail yang aktif")
			}
			if acc.Subtype == "INVENTORY" || acc.Code == services.InventoryAccountCode(tx, companyID) {
				return docErr("Akun persediaan tidak boleh dipakai sebagai akun selisih")
			}
		}
		return tx.Model(&op).Update("diff_account_id", req.AccountID).Error
	})
	if ok {
		utils.SendSuccess(c, "Akun selisih disimpan", nil)
	}
}

// GET /inventory/opname/:id/account — akun yang terpilih dan akun bawaan dari Pengaturan Akun.
func (h *InventoryHandler) GetOpnameAccount(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var op models.StockOpname
	if err := database.DB.Scopes(branchScope(c, "branch_id")).Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&op).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Stock opname tidak ditemukan", nil)
		return
	}
	type accView struct {
		ID   uuid.UUID `json:"id"`
		Code string    `json:"code"`
		Name string    `json:"name"`
	}
	var chosen, def *accView
	if op.DiffAccountID != nil {
		var a models.Account
		if database.DB.Where("id = ? AND company_id = ?", *op.DiffAccountID, companyID).First(&a).Error == nil {
			chosen = &accView{a.ID, a.Code, a.Name}
		}
	}
	var st models.AccountSetting
	if database.DB.Where("company_id = ? AND key = ?", companyID, opnameAccountKey).Preload("Account").First(&st).Error == nil && st.Account != nil {
		def = &accView{st.Account.ID, st.Account.Code, st.Account.Name}
	}
	utils.SendSuccess(c, "Akun selisih opname", gin.H{"chosen": chosen, "default": def, "editable": op.Status == opnameDraft || op.Status == opnameWaiting})
}

// POST /inventory/opname/:id/pas {ids:[...]} — "stok pas": fisik = stok sistem saat ini untuk baris yang belum dihitung.
func (h *InventoryHandler) MarkOpnameStockPas(c *gin.Context) {
	var req struct {
		IDs []uuid.UUID `json:"ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Pilih minimal 1 baris", nil)
		return
	}
	if len(req.IDs) > 2000 {
		utils.SendError(c, http.StatusBadRequest, "Maksimal 2000 baris sekali tandai", nil)
		return
	}
	n := 0
	ok := stockTx(c, func(tx *gorm.DB) error {
		var op models.StockOpname
		if err := lockOpname(tx, c, &op, opnameDraft); err != nil {
			return err
		}
		for _, id := range req.IDs {
			var it models.StockOpnameItem
			if err := tx.Where("id = ? AND opname_id = ?", id, op.ID).First(&it).Error; err != nil {
				return docErr("Baris tidak ada di lembar opname ini")
			}
			if !it.Uncounted {
				continue // sudah dihitung: jangan ditimpa
			}
			current, _, err := opnameStock(tx, op.WarehouseID, it.ProductID, it.BatchNumber)
			if err != nil {
				return err
			}
			note := strings.TrimSpace(it.Notes)
			if note == "" {
				note = "Stok pas"
			}
			if err := saveOpnameItem(tx, c, &op, opnameInput{ID: it.ID, PhysicalQty: &current, Notes: note}, false); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if ok {
		utils.SendSuccess(c, fmt.Sprintf("%d baris ditandai stok pas", n), gin.H{"marked": n})
	}
}

// POST /stock-app/opname/:id/pas {item_id} — HP: "stok pas" untuk satu baris yang belum dihitung. Fisik dicatat = stok sistem,
// tetapi angkanya tidak dikirim balik dan tidak ditampilkan ke penghitung (hitung buta tetap terjaga).
func (h *InventoryHandler) AppOpnamePas(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		ItemID uuid.UUID `json:"item_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Pilih baris yang stoknya pas", err.Error())
		return
	}
	var op models.StockOpname
	var name string
	ok := stockTx(c, func(tx *gorm.DB) error {
		if err := lockOpname(tx, c, &op, opnameDraft); err != nil {
			return err
		}
		var it models.StockOpnameItem
		if err := tx.Preload("Product").Where("id = ? AND opname_id = ?", req.ItemID, op.ID).First(&it).Error; err != nil {
			return docErr("Baris tidak ada di lembar opname ini")
		}
		if it.Product != nil {
			name = it.Product.Name
		}
		if !it.Uncounted {
			return docErr(name + " sudah dihitung. Ubah jumlahnya lewat hitungan, bukan stok pas.")
		}
		current, _, err := opnameStock(tx, op.WarehouseID, it.ProductID, it.BatchNumber)
		if err != nil {
			return err
		}
		if err := tx.Create(&models.StockOpnameCount{OpnameID: op.ID, ItemID: it.ID, CounterID: userID, CounterName: c.GetString("username"),
			Qty: round4(current), InputQty: round4(current), Source: "PAS"}).Error; err != nil {
			return err
		}
		if err := recomputeOpnameItem(tx, &op, it.ID, c.GetString("username")); err != nil {
			return err
		}
		c.Set("audit_doc_no", op.OpnameNo)
		c.Set("audit_note", fmt.Sprintf("%s batch %s ditandai stok pas dari HP (fisik = stok sistem)", name, it.BatchNumber))
		return nil
	})
	if ok {
		utils.SendSuccess(c, name+": dicatat stok pas", gin.H{"item_id": req.ItemID})
	}
}
