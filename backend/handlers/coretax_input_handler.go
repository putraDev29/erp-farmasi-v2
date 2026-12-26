package handlers

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const maxCoretaxImportSize = 10 << 20

// ImportCoretaxInput POST /purchases/coretax/import (multipart "file"): simpan data Coretax sebagai pembanding.
func (h *PurchaseHandler) ImportCoretaxInput(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	fh, err := c.FormFile("file")
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Pilih file Excel Pajak Masukan dari Coretax", nil)
		return
	}
	if !strings.EqualFold(filepath.Ext(fh.Filename), ".xlsx") {
		utils.SendError(c, http.StatusBadRequest, "Gunakan file .xlsx unduhan Pajak Masukan dari Coretax", nil)
		return
	}
	if fh.Size > maxCoretaxImportSize {
		utils.SendError(c, http.StatusBadRequest, "Ukuran file maksimal 10 MB", nil)
		return
	}
	f, err := fh.Open()
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "File tidak dapat dibuka", nil)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxCoretaxImportSize+1))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "File tidak dapat dibaca", nil)
		return
	}
	docs, rowErrs, err := parseCoretaxXLSX(data)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if len(docs) == 0 {
		msg := "Tidak ada faktur yang dapat dibaca dari file ini"
		if len(rowErrs) > 0 {
			msg += ". " + rowErrs[0]
		}
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}

	// Penjualnya perusahaan ini sendiri → file milik unit usaha lain (pembelinya bukan unit aktif)
	var company models.Company
	if err := database.DB.Select("id", "name", "tax_number").First(&company, "id = ?", companyID).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Data perusahaan tidak ditemukan", nil)
		return
	}
	own, ownName := npwp16(company.TaxNumber), companyNameKey(company.Name)
	for _, d := range docs {
		if (len(own) == 16 && d.SellerNPWP == own) || (ownName != "" && companyNameKey(d.SellerName) == ownName) {
			utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("File ini berisi pembelian dari %s, jadi pembelinya unit usaha lain. Pindah dulu ke unit usaha yang membeli, lalu impor lagi.", company.Name), nil)
			return
		}
	}

	now := time.Now()
	nos := make([]string, len(docs))
	for i := range docs {
		docs[i].ID = uuid.New()
		docs[i].CompanyID, docs[i].ImportedAt, docs[i].ImportedBy = companyID, now, userID
		nos[i] = docs[i].TaxInvoiceNo
	}
	added, changed := 0, 0
	statusChanged := []string{}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		prev := map[string]models.CoretaxInputInvoice{}
		for i := 0; i < len(nos); i += 1000 {
			var part []models.CoretaxInputInvoice
			if err := tx.Where("company_id = ? AND tax_invoice_no IN ?", companyID, nos[i:min(i+1000, len(nos))]).Find(&part).Error; err != nil {
				return err
			}
			for _, o := range part {
				prev[o.TaxInvoiceNo] = o
			}
		}
		for _, d := range docs {
			o, ok := prev[d.TaxInvoiceNo]
			if !ok {
				added++
				continue
			}
			if o.Status != d.Status {
				statusChanged = append(statusChanged, fmt.Sprintf("%s (%s): %s → %s", d.TaxInvoiceNo, d.SellerName, o.Status, d.Status))
			}
			if o.Status != d.Status || o.SalePrice != d.SalePrice || o.VAT != d.VAT || o.CreditPeriod != d.CreditPeriod || o.Reference != d.Reference {
				changed++
			}
		}
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "company_id"}, {Name: "tax_invoice_no"}},
			DoUpdates: clause.AssignmentColumns([]string{"updated_at", "seller_npwp", "seller_name", "tax_date", "period_month", "period_year", "credit_period", "status",
				"sale_price", "other_tax_base", "vat", "total", "stlg", "recorder", "reference", "sp2d", "is_valid", "reported", "reported_by_seller", "imported_at", "imported_by"}),
		}).CreateInBatches(&docs, 300).Error
	})
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan data Coretax", err.Error())
		return
	}

	// Masa pajak terbanyak di file langsung dibuka setelah impor
	cnt := map[[2]int]int{}
	best := [2]int{docs[0].PeriodYear, docs[0].PeriodMonth}
	for _, d := range docs {
		k := [2]int{d.PeriodYear, d.PeriodMonth}
		cnt[k]++
		if cnt[k] > cnt[best] {
			best = k
		}
	}
	utils.SendSuccess(c, fmt.Sprintf("%d faktur Coretax dibaca", len(docs)), gin.H{
		"total": len(docs), "added": added, "changed": changed, "status_changed": statusChanged, "errors": rowErrs,
		"year": best[0], "month": best[1], "periods": len(cnt), "filled": fillCoretaxTaxNos(c, companyID, userID, nos, cnt),
	})
}

// fillCoretaxTaxNos menyimpan No. Faktur Pajak hasil impor ke pembelian yang nomornya masih kosong,
// hanya bila penjual, No. Invoice dan nilainya sudah sama. Nomor yang sudah terisi & nilai transaksi tidak pernah diubah.
func fillCoretaxTaxNos(c *gin.Context, companyID, userID uuid.UUID, nos []string, periods map[[2]int]int) []string {
	filled := []string{}
	if !isSuperOrOwner(c) && !allowed(permsForRoles(ctxRoles(c)), m("Faktur Pajak Masukan"), "edit") {
		return filled
	}
	inFile := make(map[string]bool, len(nos))
	for _, n := range nos {
		inFile[n] = true
	}
	for k := range periods {
		rows, err := loadCoretaxRows(companyID, viewBranchIDs(c), k[0], k[1])
		if err != nil {
			continue
		}
		for _, r := range rows {
			if r.Status != ctFillNo || !inFile[r.Doc.TaxInvoiceNo] || !r.Purchase.CanOpen {
				continue
			}
			if _, taken := purchaseTaxInvoiceTaken(companyID, r.Purchase.ID, r.Doc.TaxInvoiceNo); taken {
				continue
			}
			res := database.DB.Model(&models.Purchase{}).Where("id = ? AND company_id = ? AND TRIM(COALESCE(tax_invoice_no,'')) = ''", r.Purchase.ID, companyID).
				Updates(map[string]any{"tax_invoice_no": r.Doc.TaxInvoiceNo, "updated_by": userID})
			if res.Error == nil && res.RowsAffected > 0 {
				filled = append(filled, r.Purchase.InvoiceNo)
			}
		}
	}
	sort.Strings(filled)
	return filled
}

// GetCoretaxCompare GET /purchases/coretax?year=&month=
func (h *PurchaseHandler) GetCoretaxCompare(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	periods := coretaxPeriods(companyID)
	year, _ := strconv.Atoi(c.Query("year"))
	month, _ := strconv.Atoi(c.Query("month"))
	if year < 2000 || year > 2100 || month < 1 || month > 12 {
		year, month = time.Now().Year(), int(time.Now().Month())
		if len(periods) > 0 {
			year, month = periods[0].Year, periods[0].Month
		}
	}
	rows, err := loadCoretaxRows(companyID, viewBranchIDs(c), year, month)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mencocokkan data Coretax", err.Error())
		return
	}
	utils.SendSuccess(c, "Pencocokan Pajak Masukan", gin.H{"year": year, "month": month, "periods": periods, "tolerance": coretaxTolerance, "rows": rows})
}

// GetCoretaxStatus GET /purchases/coretax/status?start_date=&end_date=: hasil cek Coretax per pembelian, untuk kolom di Daftar Pajak Masukan.
func (h *PurchaseHandler) GetCoretaxStatus(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	from, err1 := time.ParseInLocation("2006-01-02", c.Query("start_date"), time.Local)
	to, err2 := time.ParseInLocation("2006-01-02", c.Query("end_date"), time.Local)
	if err1 != nil || err2 != nil || to.Before(from) || to.Sub(from) > 3*366*24*time.Hour {
		utils.SendError(c, http.StatusBadRequest, "Pilih rentang tanggal maksimal 3 tahun", nil)
		return
	}
	start := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.Local)
	end := time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, 1, 0)
	rows, ps, used, err := matchCoretaxRange(companyID, viewBranchIDs(c), start, end)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mencocokkan data Coretax", err.Error())
		return
	}
	type item struct {
		Status   string   `json:"status"`
		Reviewed bool     `json:"reviewed"`
		Issues   []string `json:"issues"`
		Year     int      `json:"year"`
		Month    int      `json:"month"`
	}
	out := map[string]item{}
	for _, r := range rows {
		if r.Purchase != nil && r.Purchase.CanOpen {
			out[r.Purchase.ID.String()] = item{r.Status, r.Reviewed, r.Issues, r.Doc.PeriodYear, r.Doc.PeriodMonth}
		}
	}
	imported := map[[2]int]bool{}
	for _, p := range coretaxPeriods(companyID) {
		imported[[2]int{p.Year, p.Month}] = true
	}
	for _, p := range ps {
		y, mo := p.Date.Year(), int(p.Date.Month())
		if !used[p.ID] && p.CanOpen && p.shouldBeInCoretax() && imported[[2]int{y, mo}] {
			out[p.ID.String()] = item{ctNoTax, false, []string{"No. Faktur Pajak sudah diinput, tetapi tidak ada di data Coretax"}, y, mo}
		}
	}
	utils.SendSuccess(c, "Hasil cek Coretax", out)
}

// DeleteCoretaxPeriod DELETE /purchases/coretax?year=&month=: buang data impor Coretax satu masa pajak (mis. salah file).
// Yang dihapus hanya data pembanding; pembelian tidak disentuh dan filenya bisa diimpor lagi.
func (h *PurchaseHandler) DeleteCoretaxPeriod(c *gin.Context) {
	year, _ := strconv.Atoi(c.Query("year"))
	month, _ := strconv.Atoi(c.Query("month"))
	if year < 2000 || month < 1 || month > 12 {
		utils.SendError(c, http.StatusBadRequest, "Masa pajak tidak valid", nil)
		return
	}
	res := database.DB.Unscoped().Where("company_id = ? AND period_year = ? AND period_month = ?", c.MustGet("company_id").(uuid.UUID), year, month).Delete(&models.CoretaxInputInvoice{})
	if res.Error != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus data impor", res.Error.Error())
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("%d data impor Coretax dihapus. Data pembelian tidak berubah", res.RowsAffected), nil)
}

func (h *PurchaseHandler) coretaxDoc(c *gin.Context) (*models.CoretaxInputInvoice, bool) {
	if id, err := uuid.Parse(c.Param("id")); err == nil {
		var d models.CoretaxInputInvoice
		if database.DB.First(&d, "id = ? AND company_id = ?", id, c.MustGet("company_id").(uuid.UUID)).Error == nil {
			return &d, true
		}
	}
	utils.SendError(c, http.StatusNotFound, "Faktur Coretax tidak ditemukan", nil)
	return nil, false
}

// coretaxRowOf: hasil pencocokan terbaru untuk satu faktur Coretax.
func coretaxRowOf(c *gin.Context, d *models.CoretaxInputInvoice) (*ctRow, error) {
	rows, err := loadCoretaxRows(d.CompanyID, viewBranchIDs(c), d.PeriodYear, d.PeriodMonth)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.Doc != nil && r.Doc.ID == d.ID {
			return r, nil
		}
	}
	return nil, fmt.Errorf("faktur tidak ditemukan")
}

// LinkCoretaxInput POST /purchases/coretax/:id/link {purchase_id}: pasangkan manual. purchase_id kosong = lepas.
func (h *PurchaseHandler) LinkCoretaxInput(c *gin.Context) {
	d, ok := h.coretaxDoc(c)
	if !ok {
		return
	}
	var req struct {
		PurchaseID *uuid.UUID `json:"purchase_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", nil)
		return
	}
	if req.PurchaseID != nil {
		if !coretaxActive(d.Status) {
			utils.SendError(c, http.StatusBadRequest, "Faktur ini sudah dibatalkan/diganti di Coretax, tidak bisa dipasangkan", nil)
			return
		}
		var p models.Purchase
		if err := database.DB.Select("id").First(&p, "id = ? AND company_id = ? AND branch_id IN ? AND status <> 'CANCELLED' AND "+ctListed, *req.PurchaseID, d.CompanyID, viewBranchIDs(c)).Error; err != nil {
			utils.SendError(c, http.StatusBadRequest, "Pembelian tidak ada di Daftar Faktur Pajak Masukan (belum diverifikasi atau tanpa PPN)", nil)
			return
		}
		if usedBy, taken := purchaseTaxInvoiceTaken(d.CompanyID, p.ID, d.TaxInvoiceNo); taken {
			utils.SendError(c, http.StatusBadRequest, "No. Faktur Pajak ini sudah tercatat di pembelian "+usedBy+", jadi tidak bisa dipasangkan ke pembelian lain", nil)
			return
		}
		var other models.CoretaxInputInvoice
		if database.DB.Where("company_id = ? AND purchase_id = ? AND id <> ?", d.CompanyID, p.ID, d.ID).Limit(1).Find(&other); other.ID != uuid.Nil {
			utils.SendError(c, http.StatusBadRequest, "Pembelian ini sudah dipasangkan dengan faktur pajak "+other.TaxInvoiceNo, nil)
			return
		}
	}
	if err := database.DB.Model(d).Updates(map[string]any{"purchase_id": req.PurchaseID}).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan pasangan", err.Error())
		return
	}
	msg := "Faktur sudah dipasangkan"
	if req.PurchaseID == nil {
		msg = "Pasangan dilepas"
	}
	utils.SendSuccess(c, msg, nil)
}

// ApplyCoretaxTaxNo POST /purchases/coretax/:id/apply-tax-no: salin No. Faktur Pajak Coretax ke pembelian pasangannya.
// Hanya nomor faktur pajak yang berubah; nilai transaksi tidak disentuh.
func (h *PurchaseHandler) ApplyCoretaxTaxNo(c *gin.Context) {
	d, ok := h.coretaxDoc(c)
	if !ok {
		return
	}
	row, err := coretaxRowOf(c, d)
	if err != nil || row.Purchase == nil || row.Status == ctConfirm || !coretaxActive(d.Status) {
		utils.SendError(c, http.StatusBadRequest, "Pasangkan dulu faktur ini dengan pembelian yang benar", nil)
		return
	}
	p := row.Purchase
	if !p.CanOpen {
		utils.SendError(c, http.StatusForbidden, "Pembelian ini milik cabang "+p.BranchName+". Pindah ke cabang itu untuk mengubahnya", nil)
		return
	}
	// Ada selisih (penjual / nilai berbeda): nomor faktur pajak baru boleh disalin setelah selisihnya ditandai sudah dicek (wajib catatan)
	if row.Status == ctDiff && !row.Reviewed {
		utils.SendError(c, http.StatusBadRequest, "Faktur ini berbeda dengan pembelian (penjual atau nilainya). Periksa dulu lalu klik \"Tandai sudah dicek\" dengan catatan alasannya sebelum mengisi No. Faktur Pajak", nil)
		return
	}
	if usedBy, taken := purchaseTaxInvoiceTaken(d.CompanyID, p.ID, d.TaxInvoiceNo); taken {
		utils.SendError(c, http.StatusBadRequest, taxInvoiceDupMsg(d.TaxInvoiceNo, usedBy), nil)
		return
	}
	if err := database.DB.Model(&models.Purchase{}).Where("id = ? AND company_id = ?", p.ID, d.CompanyID).
		Updates(map[string]any{"tax_invoice_no": d.TaxInvoiceNo, "updated_by": c.MustGet("user_id").(uuid.UUID)}).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan No. Faktur Pajak", err.Error())
		return
	}
	utils.SendSuccess(c, "No. Faktur Pajak disimpan ke "+p.InvoiceNo, nil)
}

// ReviewCoretaxInput POST /purchases/coretax/:id/review {note, undo}: selisih sudah dicek & diterima.
func (h *PurchaseHandler) ReviewCoretaxInput(c *gin.Context) {
	d, ok := h.coretaxDoc(c)
	if !ok {
		return
	}
	var req struct {
		Note string `json:"note"`
		Undo bool   `json:"undo"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", nil)
		return
	}
	upd := map[string]any{"review_note": "", "review_sign": "", "reviewed_at": nil, "reviewed_by": nil}
	if !req.Undo {
		note := strings.TrimSpace(req.Note)
		if note == "" {
			utils.SendError(c, http.StatusBadRequest, "Isi catatan alasannya", nil)
			return
		}
		row, err := coretaxRowOf(c, d)
		if err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal membaca hasil pencocokan", err.Error())
			return
		}
		upd = map[string]any{"review_note": cutRunes(note, 500), "review_sign": ctSign(d, row.Purchase), "reviewed_at": time.Now(), "reviewed_by": c.MustGet("user_id").(uuid.UUID)}
	}
	if err := database.DB.Model(d).Updates(upd).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan", err.Error())
		return
	}
	utils.SendSuccess(c, "Tersimpan", nil)
}

// coretaxAlert: ringkasan untuk lonceng notifikasi, dari 3 masa pajak terakhir yang sudah diimpor.
func coretaxAlert(c *gin.Context, companyID uuid.UUID) (total int, samples []string, link string) {
	if !isSuperOrOwner(c) && !allowed(permsForRoles(ctxRoles(c)), m("Faktur Pajak Masukan"), "open") {
		return
	}
	for i, pr := range coretaxPeriods(companyID) {
		if i >= 3 {
			break
		}
		rows, err := loadCoretaxRows(companyID, viewBranchIDs(c), pr.Year, pr.Month)
		if err != nil {
			continue
		}
		cnt := map[string]int{}
		n := 0
		for _, r := range rows {
			if r.needsAction() {
				cnt[r.Status]++
				n++
			}
		}
		if n == 0 {
			continue
		}
		total += n
		if link == "" {
			link = fmt.Sprintf("/purchasing/tax-invoices/compare?year=%d&month=%d", pr.Year, pr.Month)
		}
		var parts []string
		for _, s := range []struct{ k, l string }{{ctDiff, "tidak sesuai"}, {ctConfirm, "perlu konfirmasi"}, {ctFillNo, "nomor belum diisi"}, {ctNoTax, "belum di Coretax"}, {ctNoERP, "belum di ERP"}} {
			if cnt[s.k] > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", cnt[s.k], s.l))
			}
		}
		samples = append(samples, fmt.Sprintf("%02d/%d: %s", pr.Month, pr.Year, strings.Join(parts, ", ")))
	}
	return
}
