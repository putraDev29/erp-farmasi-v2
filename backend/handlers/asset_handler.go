package handlers

import (
	"errors"
	"fmt"
	"math"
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

// Aset tetap dan grup aset. Penyusutan ada di asset_depreciation.go.

const assetPeriodLayout = "2006-01"

// sendAssetErr: pesan aturan (docErr) apa adanya, sisanya kesalahan sistem / jurnal.
func sendAssetErr(c *gin.Context, what string, err error) {
	var rule docErr
	if errors.As(err, &rule) {
		utils.SendError(c, http.StatusBadRequest, string(rule), nil)
		return
	}
	utils.SendError(c, http.StatusInternalServerError, what+": "+err.Error(), nil)
}

func assetDate(v, label string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(v))
	if err != nil {
		return t, docErr(label + " wajib diisi")
	}
	return t, nil
}

func todayWIB() time.Time {
	t, _ := time.Parse("2006-01-02", time.Now().In(wibZone).Format("2006-01-02"))
	return t
}

// assetAccount: akun harus milik unit usaha ini, aktif, bukan akun judul, dan jenisnya sesuai.
func assetAccount(tx *gorm.DB, companyID uuid.UUID, id *uuid.UUID, label string, types ...string) (*models.Account, error) {
	if id == nil || *id == uuid.Nil {
		return nil, docErr("Akun " + label + " wajib dipilih")
	}
	var a models.Account
	if tx.Where("id = ? AND company_id = ?", *id, companyID).Limit(1).Find(&a).RowsAffected == 0 {
		return nil, docErr("Akun " + label + " tidak ditemukan")
	}
	if a.IsHeader || !a.IsActive {
		return nil, docErr("Akun " + label + " (" + a.Code + ") adalah akun judul atau tidak aktif")
	}
	if !contains(types, a.Type) {
		return nil, docErr("Jenis akun " + label + " tidak sesuai: " + a.Code + " " + a.Name)
	}
	return &a, nil
}

// checkAssetAccounts: susunan akun aset / grup. Akun yang kosong dilewati bila partial.
func checkAssetAccounts(tx *gorm.DB, companyID uuid.UUID, asset, expense, accum *uuid.UUID, partial, depreciable bool) error {
	if asset != nil || !partial {
		a, err := assetAccount(tx, companyID, asset, "Aset", "ASSET")
		if err != nil {
			return err
		}
		if contains([]string{"CASH_BANK", "INVENTORY", "RECEIVABLE", "TAX", "DEPOSIT"}, a.Subtype) || a.NormalBalance == "CREDIT" {
			return docErr("Akun Aset harus akun aset tetap, bukan kas, persediaan, piutang, atau akumulasi: " + a.Code + " " + a.Name)
		}
	}
	if !depreciable {
		return nil
	}
	if expense != nil || !partial {
		if _, err := assetAccount(tx, companyID, expense, "Beban Penyusutan", "EXPENSE"); err != nil {
			return err
		}
	}
	if accum != nil || !partial {
		a, err := assetAccount(tx, companyID, accum, "Akumulasi Penyusutan", "ASSET")
		if err != nil {
			return err
		}
		if a.NormalBalance != "CREDIT" {
			return docErr("Akun Akumulasi Penyusutan harus bersaldo normal kredit: " + a.Code + " " + a.Name)
		}
	}
	return nil
}

type assetReq struct {
	AssetCode        string     `json:"asset_code"`
	Name             string     `json:"name"`
	AcquisitionDate  string     `json:"acquisition_date"`
	Qty              float64    `json:"qty"`
	UnitCost         float64    `json:"unit_cost"` // nilai per unit
	SalvageValue     float64    `json:"salvage_value"`
	UsefulLifeMonths int        `json:"useful_life_months"` // 0 = tidak disusutkan
	OpeningAccum     float64    `json:"opening_accum"`
	DeprecStart      string     `json:"deprec_start"` // YYYY-MM
	AssetGroupID     *uuid.UUID `json:"asset_group_id"`
	AssetAccountID   *uuid.UUID `json:"asset_account_id"`
	DeprecAccountID  *uuid.UUID `json:"deprec_account_id"`
	AccumDeprecAccID *uuid.UUID `json:"accum_deprec_acc_id"`
	NonJournal       bool       `json:"non_journal"`
	CreditAccountID  *uuid.UUID `json:"credit_account_id"`
}

// apply: periksa isian lalu salin ke aset (nilai buku dihitung dari akumulasi awal).
func (q *assetReq) apply(tx *gorm.DB, companyID uuid.UUID, a *models.FixedAsset) error {
	for _, v := range []float64{q.Qty, q.UnitCost, q.SalvageValue, q.OpeningAccum, q.Qty * q.UnitCost} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v >= 1e12 {
			return docErr("Jumlah dan nilai tidak boleh minus atau terlalu besar")
		}
	}
	q.Name = strings.TrimSpace(q.Name)
	if q.Name == "" || len([]rune(q.Name)) > 150 {
		return docErr("Nama aset wajib diisi (maksimal 150 huruf)")
	}
	date, err := assetDate(q.AcquisitionDate, "Tanggal perolehan")
	if err != nil {
		return err
	}
	if date.After(todayWIB()) {
		return docErr("Tanggal perolehan tidak boleh melewati hari ini")
	}
	q.Qty = round2(q.Qty)
	cost := round2(q.Qty * q.UnitCost)
	if q.Qty <= 0 || cost <= 0 {
		return docErr("Jumlah dan nilai aset harus lebih dari 0")
	}
	if q.UsefulLifeMonths < 0 || q.UsefulLifeMonths > 1200 {
		return docErr("Umur ekonomis tidak valid")
	}
	if q.AssetGroupID != nil {
		var n int64
		if err := tx.Model(&models.AssetGroup{}).Where("id = ? AND company_id = ?", *q.AssetGroupID, companyID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return docErr("Grup aset tidak ditemukan")
		}
	}
	depreciable, start := q.UsefulLifeMonths > 0, ""
	if depreciable {
		start = date.Format(assetPeriodLayout)
		if q.DeprecStart != "" {
			if _, err := time.Parse(assetPeriodLayout, q.DeprecStart); err != nil {
				return docErr("Bulan mulai disusutkan tidak valid")
			}
			if q.DeprecStart < start {
				return docErr("Bulan mulai disusutkan tidak boleh sebelum tanggal perolehan")
			}
			start = q.DeprecStart
		}
		if round2(q.SalvageValue) >= cost {
			return docErr("Nilai sisa harus lebih kecil dari nilai aset")
		}
		if round2(q.OpeningAccum+q.SalvageValue) > cost {
			return docErr("Akumulasi penyusutan awal melebihi nilai yang bisa disusutkan")
		}
	} else {
		q.SalvageValue, q.OpeningAccum, q.DeprecAccountID, q.AccumDeprecAccID = 0, 0, nil, nil
	}
	if err := checkAssetAccounts(tx, companyID, q.AssetAccountID, q.DeprecAccountID, q.AccumDeprecAccID, false, depreciable); err != nil {
		return err
	}
	a.Name, a.AcquisitionDate, a.Qty, a.AcquisitionCost, a.SalvageValue, a.UsefulLifeMonths = q.Name, date, q.Qty, cost, round2(q.SalvageValue), q.UsefulLifeMonths
	a.OpeningAccum, a.DeprecStart, a.AssetGroupID = round2(q.OpeningAccum), start, q.AssetGroupID
	a.AssetAccountID, a.DeprecAccountID, a.AccumDeprecAccID = *q.AssetAccountID, q.DeprecAccountID, q.AccumDeprecAccID
	a.AccumulatedDeprec, a.BookValue = a.OpeningAccum, round2(cost-a.OpeningAccum)
	a.MonthlyDeprecRate = monthlyDeprec(a)
	return nil
}

// assetCode: kode dari user bila diisi, selain itu AST-<tahun>-0001 dan seterusnya. Kode aset terhapus tidak dipakai ulang.
func assetCode(tx *gorm.DB, companyID uuid.UUID, code string) (string, error) {
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "asset-code"+companyID.String()).Error; err != nil {
		return "", err
	}
	code = strings.TrimSpace(code)
	if code != "" && !strings.EqualFold(code, "Auto") {
		if len([]rune(code)) > 50 {
			return "", docErr("Kode aset maksimal 50 huruf")
		}
		var n int64
		if err := tx.Unscoped().Model(&models.FixedAsset{}).Where("company_id = ? AND asset_code = ?", companyID, code).Count(&n).Error; err != nil {
			return "", err
		}
		if n > 0 {
			return "", docErr("Kode aset " + code + " sudah dipakai")
		}
		return code, nil
	}
	prefix := "AST-" + todayWIB().Format("2006") + "-"
	var last int64
	if err := tx.Raw("SELECT COALESCE(MAX(SUBSTRING(asset_code FROM '[0-9]+$')::bigint), 0) FROM fixed_assets WHERE company_id = ? AND asset_code ~ ?",
		companyID, "^"+prefix+"[0-9]{1,9}$").Scan(&last).Error; err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%04d", prefix, last+1), nil
}

type assetView struct {
	models.FixedAsset
	DeprecCount int    `json:"deprec_count"` // jumlah bulan yang sudah disusutkan lewat aplikasi ini
	LastPeriod  string `json:"last_period"`
}

func (h *AccountingHandler) GetFixedAssets(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var assets []models.FixedAsset
	if err := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID).
		Preload("AssetAccount").Preload("DeprecAccount").Preload("AccumDeprecAcc").Preload("AssetGroup").Order("asset_code").Find(&assets).Error; err != nil {
		sendAssetErr(c, "Gagal membaca aset", err)
		return
	}
	type depSum struct {
		FixedAssetID uuid.UUID
		N            int
		Last         string
	}
	var deps []depSum
	if err := database.DB.Raw(`SELECT d.fixed_asset_id, COUNT(*) AS n, MAX(d.period) AS last FROM asset_depreciations d JOIN fixed_assets a ON a.id = d.fixed_asset_id
		WHERE d.deleted_at IS NULL AND a.company_id = ? GROUP BY d.fixed_asset_id`, companyID).Scan(&deps).Error; err != nil {
		sendAssetErr(c, "Gagal membaca penyusutan", err)
		return
	}
	byID := map[uuid.UUID]depSum{}
	for _, d := range deps {
		byID[d.FixedAssetID] = d
	}
	out := make([]assetView, 0, len(assets))
	for _, a := range assets {
		out = append(out, assetView{FixedAsset: a, DeprecCount: byID[a.ID].N, LastPeriod: byID[a.ID].Last})
	}
	utils.SendSuccess(c, "Daftar aset tetap", out)
}

func (h *AccountingHandler) CreateFixedAsset(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req assetReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data aset tetap tidak valid", err.Error())
		return
	}
	asset := models.FixedAsset{CompanyID: companyID, BranchID: c.MustGet("branch_id").(uuid.UUID), Status: "ACTIVE"}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := req.apply(tx, companyID, &asset); err != nil {
			return err
		}
		if asset.OpeningAccum > 0 && !req.NonJournal {
			return docErr("Akumulasi penyusutan awal hanya untuk aset lama yang sudah tercatat di jurnal. Centang Aset Non Jurnal")
		}
		var err error
		if asset.AssetCode, err = assetCode(tx, companyID, req.AssetCode); err != nil {
			return err
		}
		if !req.NonJournal {
			if err := postAcquisition(tx, &asset, req.CreditAccountID, userID); err != nil {
				return err
			}
		}
		return tx.Create(&asset).Error
	})
	if err != nil {
		sendAssetErr(c, "Gagal menambahkan aset tetap", err)
		return
	}
	utils.SendCreated(c, "Aset tetap berhasil didaftarkan", asset)
}

// postAcquisition: jurnal pembelian aset (debit aset, kredit kas/bank, hutang, atau modal). Bila dari kas/bank, ikut tercatat di Kas Keluar.
func postAcquisition(tx *gorm.DB, a *models.FixedAsset, creditID *uuid.UUID, userID uuid.UUID) error {
	closed, err := loadClosedPeriods(tx, a.CompanyID)
	if err != nil {
		return err
	}
	if closed[a.AcquisitionDate.Format(assetPeriodLayout)] {
		return docErr("Tahun buku " + a.AcquisitionDate.Format("2006") + " sudah ditutup. Bila aset sudah tercatat di jurnal, centang Aset Non Jurnal")
	}
	credit, err := assetAccount(tx, a.CompanyID, creditID, "Kredit", "ASSET", "LIABILITY", "EQUITY")
	if err != nil {
		return err
	}
	if credit.Type == "ASSET" && credit.Subtype != "CASH_BANK" {
		return docErr("Akun Kredit harus kas/bank, hutang, atau modal")
	}
	debit, err := assetAccount(tx, a.CompanyID, &a.AssetAccountID, "Aset", "ASSET")
	if err != nil {
		return err
	}
	desc := truncRunes("Perolehan aset "+a.Name+" ("+a.AssetCode+")", 250)
	j, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{CompanyID: a.CompanyID, BranchID: a.BranchID, Date: a.AcquisitionDate, RefType: "ASSET_PURCHASE", RefNo: a.AssetCode,
		Description: desc, CreatedBy: userID, Entries: []services.JournalEntryParam{
			{AccountCode: debit.Code, Debit: a.AcquisitionCost, Description: desc},
			{AccountCode: credit.Code, Credit: a.AcquisitionCost, Description: desc},
		}})
	if err != nil {
		return docErr(err.Error()) // mis. saldo kas tidak cukup
	}
	a.AcquisitionJournalID, a.CreditAccountID = &j.ID, &credit.ID
	if credit.Subtype == "CASH_BANK" {
		return assetCash(tx, a, "OUT", "KASO", desc, j.ID, userID)
	}
	return nil
}

func assetCash(tx *gorm.DB, a *models.FixedAsset, kind, tag, desc string, journalID, userID uuid.UUID) error {
	opp := a.AssetAccountID
	return tx.Create(&models.CashTransaction{CompanyID: a.CompanyID, BranchID: a.BranchID, TrxNo: services.GenerateCashTransactionNumber(tx, a.CompanyID, tag, a.AcquisitionDate),
		Date: a.AcquisitionDate, Type: kind, AccountID: *a.CreditAccountID, OppositeAccID: &opp, Amount: a.AcquisitionCost, PayeeRecipient: "-", Description: desc,
		JournalID: &journalID, CreatedBy: userID}).Error
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// lockAsset: kunci baris aset dan beri tahu apakah sudah pernah disusutkan.
func lockAsset(tx *gorm.DB, c *gin.Context, companyID, id uuid.UUID, a *models.FixedAsset) (bool, error) {
	if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ? AND branch_id IN ?", id, companyID, viewBranchIDs(c)).Limit(1).Find(a).RowsAffected == 0 {
		return false, docErr("Aset tidak ditemukan")
	}
	var n int64
	err := tx.Model(&models.AssetDepreciation{}).Where("fixed_asset_id = ?", id).Count(&n).Error
	return n > 0, err
}

// UpdateFixedAsset: nama, jumlah, dan grup selalu bisa diubah. Nilai yang sudah masuk jurnal terkunci.
func (h *AccountingHandler) UpdateFixedAsset(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID aset tidak valid", nil)
		return
	}
	var req assetReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data aset tidak valid", err.Error())
		return
	}
	var asset models.FixedAsset
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		used, err := lockAsset(tx, c, companyID, id, &asset)
		if err != nil {
			return err
		}
		old := asset
		if err := req.apply(tx, companyID, &asset); err != nil {
			return err
		}
		baseChanged := asset.AcquisitionCost != old.AcquisitionCost || !sameDay(asset.AcquisitionDate, old.AcquisitionDate) ||
			asset.AssetAccountID != old.AssetAccountID || asset.OpeningAccum != old.OpeningAccum
		if old.AcquisitionJournalID != nil && baseChanged {
			return docErr("Nilai, tanggal perolehan, dan akun aset sudah masuk jurnal dan tidak bisa diubah. Hapus asetnya lalu daftarkan ulang")
		}
		if used {
			if baseChanged || asset.SalvageValue != old.SalvageValue || asset.UsefulLifeMonths != old.UsefulLifeMonths || asset.DeprecStart != old.DeprecStart ||
				!sameID(asset.DeprecAccountID, old.DeprecAccountID) || !sameID(asset.AccumDeprecAccID, old.AccumDeprecAccID) {
				return docErr("Aset sudah disusutkan, hanya nama, jumlah, dan grup yang bisa diubah. Batalkan penyusutannya dulu bila nilai, umur, atau akun salah")
			}
			asset.AccumulatedDeprec, asset.BookValue = old.AccumulatedDeprec, old.BookValue
		}
		return tx.Save(&asset).Error
	})
	if err != nil {
		sendAssetErr(c, "Gagal menyimpan aset", err)
		return
	}
	utils.SendSuccess(c, "Aset berhasil diperbarui", asset)
}

// DeleteFixedAsset: hanya aset yang belum disusutkan. Jurnal perolehannya dibalik, tidak dihapus.
func (h *AccountingHandler) DeleteFixedAsset(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID aset tidak valid", nil)
		return
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var a models.FixedAsset
		used, err := lockAsset(tx, c, companyID, id, &a)
		if err != nil {
			return err
		}
		if used {
			return docErr("Aset " + a.AssetCode + " sudah disusutkan dan tidak bisa dihapus. Batalkan penyusutannya dulu")
		}
		if a.AcquisitionJournalID != nil {
			closed, err := loadClosedPeriods(tx, companyID)
			if err != nil {
				return err
			}
			if closed[a.AcquisitionDate.Format(assetPeriodLayout)] {
				return docErr("Tahun buku " + a.AcquisitionDate.Format("2006") + " sudah ditutup, aset tidak bisa dihapus")
			}
			desc := truncRunes("Hapus aset "+a.Name+" ("+a.AssetCode+")", 250)
			j, err := reverseJournalID(tx, *a.AcquisitionJournalID, userID, "ASSET_PURCHASE_VOID", a.AssetCode, desc, a.AcquisitionDate)
			if err != nil {
				return err
			}
			var cash int64
			if err := tx.Model(&models.Account{}).Where("id = ? AND subtype = 'CASH_BANK'", a.CreditAccountID).Count(&cash).Error; err != nil {
				return err
			}
			if cash > 0 {
				if err := assetCash(tx, &a, "IN", "KASI", desc, j.ID, userID); err != nil {
					return err
				}
			}
		}
		return tx.Delete(&a).Error
	})
	if err != nil {
		sendAssetErr(c, "Gagal menghapus aset", err)
		return
	}
	utils.SendSuccess(c, "Aset berhasil dihapus", nil)
}

// ===== Grup aset =====

func (h *AccountingHandler) GetAssetGroups(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var groups []models.AssetGroup
	if err := database.DB.Where("company_id = ?", companyID).Preload("AssetAcc").Preload("DeprecAcc").Preload("AccumAcc").Order("code").Find(&groups).Error; err != nil {
		sendAssetErr(c, "Gagal membaca grup aset", err)
		return
	}
	utils.SendSuccess(c, "Daftar grup aset", groups)
}

// SaveAssetGroup: POST (baru) dan PUT /:id (ubah). Akun di grup hanya isian awal untuk aset baru.
func (h *AccountingHandler) SaveAssetGroup(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req struct {
		Code           string     `json:"code"`
		Name           string     `json:"name"`
		UsefulLifeYear int        `json:"useful_life_year"`
		AssetAccID     *uuid.UUID `json:"asset_acc_id"`
		DeprecAccID    *uuid.UUID `json:"deprec_acc_id"`
		AccumAccID     *uuid.UUID `json:"accum_acc_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data grup aset tidak valid", err.Error())
		return
	}
	req.Code, req.Name = strings.TrimSpace(req.Code), strings.TrimSpace(req.Name)
	group := models.AssetGroup{CompanyID: companyID}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if c.Param("id") != "" {
			id, err := uuid.Parse(c.Param("id"))
			if err != nil || tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ?", id, companyID).Limit(1).Find(&group).RowsAffected == 0 {
				return docErr("Grup aset tidak ditemukan")
			}
		}
		if req.Code == "" || req.Name == "" || len([]rune(req.Code)) > 50 || len([]rune(req.Name)) > 150 {
			return docErr("Kode (maksimal 50 huruf) dan nama grup (maksimal 150 huruf) wajib diisi")
		}
		if req.UsefulLifeYear < 1 || req.UsefulLifeYear > 100 {
			return docErr("Umur ekonomis grup harus 1 sampai 100 tahun")
		}
		var n int64
		if err := tx.Unscoped().Model(&models.AssetGroup{}).Where("company_id = ? AND code = ? AND id <> ?", companyID, req.Code, group.ID).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return docErr("Kode grup " + req.Code + " sudah pernah dipakai")
		}
		if err := checkAssetAccounts(tx, companyID, req.AssetAccID, req.DeprecAccID, req.AccumAccID, true, true); err != nil {
			return err
		}
		group.Code, group.Name, group.UsefulLifeYear, group.Method = req.Code, req.Name, req.UsefulLifeYear, "GARIS_LURUS"
		group.DeprecRate = round2(100 / float64(req.UsefulLifeYear))
		group.AssetAccID, group.DeprecAccID, group.AccumAccID = req.AssetAccID, req.DeprecAccID, req.AccumAccID
		return tx.Save(&group).Error
	})
	if err != nil {
		sendAssetErr(c, "Gagal menyimpan grup aset", err)
		return
	}
	utils.SendSuccess(c, "Grup aset berhasil disimpan", group)
}

func (h *AccountingHandler) DeleteAssetGroup(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID grup tidak valid", nil)
		return
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&models.FixedAsset{}).Where("asset_group_id = ? AND company_id = ?", id, companyID).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return docErr(fmt.Sprintf("Grup masih dipakai %d aset", n))
		}
		return tx.Where("id = ? AND company_id = ?", id, companyID).Delete(&models.AssetGroup{}).Error
	})
	if err != nil {
		sendAssetErr(c, "Gagal menghapus grup aset", err)
		return
	}
	utils.SendSuccess(c, "Grup aset berhasil dihapus", nil)
}
