package handlers

import (
	"errors"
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
	"gorm.io/gorm/clause"
)

// =====================================================================
// Saldo awal hutang & piutang: sisa tagihan dari sebelum sistem ini dipakai.
//
// Setiap saldo awal punya satu faktur tanpa barang (purchases / sales, is_opening = true, ID sama dengan
// saldo awalnya) supaya bisa dibayar, jatuh tempo, dan masuk umur hutang / piutang seperti faktur biasa.
// Faktur ini BUKAN transaksi baru: tidak dihitung omzet, pembelian, insentif, poin, atau pajak.
// Nilainya juga tidak dijurnal, karena total hutang / piutang sudah masuk lewat Saldo Awal Perkiraan;
// yang dijurnal hanya pembayarannya.
// =====================================================================

const (
	openingPayable    = "PAYABLE"
	openingReceivable = "RECEIVABLE"
	openingPrefix     = "SA/" // nomor internal pembelian; nomor faktur supplier disimpan di pbf_invoice_no
)

func lockOpeningDebt(tx *gorm.DB, companyID uuid.UUID) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "opening-debt:"+companyID.String()).Error
}

// createOpeningDebt memeriksa lalu menyimpan saldo awal beserta fakturnya.
func createOpeningDebt(tx *gorm.DB, e *models.InitialBalanceEntry, userID uuid.UUID) error {
	e.InvoiceNo = strings.TrimSpace(e.InvoiceNo)
	e.Amount = round2(e.Amount)
	if e.Date.IsZero() {
		return docErr("Tanggal faktur wajib diisi")
	}
	if e.DueDate == nil || e.DueDate.IsZero() {
		d := e.Date
		e.DueDate = &d
	}
	day := func(t time.Time) string { return t.In(wibZone).Format("2006-01-02") }
	switch {
	case e.InvoiceNo == "":
		return docErr("No. faktur wajib diisi")
	case len([]rune(e.InvoiceNo)) > 40:
		return docErr("No. faktur maksimal 40 huruf")
	case e.Amount <= 0 || e.Amount > importMoneyMax:
		return docErr("Jumlah harus lebih dari 0")
	case day(e.Date) > day(time.Now()):
		return docErr("Tanggal faktur tidak boleh melebihi hari ini")
	case day(*e.DueDate) < day(e.Date):
		return docErr("Jatuh tempo tidak boleh sebelum tanggal faktur")
	}
	if err := lockOpeningDebt(tx, e.CompanyID); err != nil {
		return err
	}
	var wh []uuid.UUID
	if err := tx.Raw(`SELECT w.id FROM warehouses w JOIN branches b ON b.id = w.branch_id WHERE b.company_id = ? AND w.deleted_at IS NULL AND b.deleted_at IS NULL
		ORDER BY (w.branch_id = ?) DESC, w.is_active DESC, w.created_at LIMIT 1`, e.CompanyID, e.BranchID).Scan(&wh).Error; err != nil {
		return err
	}
	if len(wh) == 0 {
		return docErr("Belum ada gudang di unit usaha ini. Buat gudang dulu")
	}
	e.ID, e.AccountID, e.Account, e.Supplier, e.Customer = uuid.New(), nil, nil, nil, nil

	if e.Type == openingPayable {
		var sup models.Supplier
		if e.SupplierID == nil || tx.Select("id, name").Where("id = ? AND company_id = ?", *e.SupplierID, e.CompanyID).First(&sup).Error != nil {
			return docErr("Supplier tidak ditemukan")
		}
		var dup []string
		tx.Raw(`SELECT invoice_no FROM purchases WHERE company_id = ? AND supplier_id = ? AND deleted_at IS NULL AND status <> 'CANCELLED'
			AND LOWER(TRIM(pbf_invoice_no)) = LOWER(?) LIMIT 1`, e.CompanyID, sup.ID, e.InvoiceNo).Scan(&dup)
		if len(dup) > 0 {
			return docErr(fmt.Sprintf("Faktur %s dari %s sudah tercatat (%s)", e.InvoiceNo, sup.Name, dup[0]))
		}
		// Dua supplier boleh punya nomor faktur yang sama; nomor internalnya tetap harus unik
		no := openingPrefix + e.InvoiceNo
		for i := 2; ; i++ {
			var n int64
			if err := tx.Raw("SELECT COUNT(*) FROM purchases WHERE company_id = ? AND LOWER(invoice_no) = LOWER(?)", e.CompanyID, no).Scan(&n).Error; err != nil {
				return err
			}
			if n == 0 {
				break
			}
			no = fmt.Sprintf("%s%s-%d", openingPrefix, e.InvoiceNo, i)
		}
		e.CustomerID, e.Credit, e.Debit = nil, e.Amount, 0
		if err := tx.Omit(clause.Associations).Create(e).Error; err != nil {
			return err
		}
		p := models.Purchase{CompanyID: e.CompanyID, BranchID: e.BranchID, WarehouseID: wh[0], SupplierID: sup.ID, InvoiceNo: no, PBFInvoiceNo: e.InvoiceNo,
			Date: e.Date, DueDate: *e.DueDate, Status: "POSTED", PaymentStatus: "UNPAID", VerificationStatus: "APPROVED", IsVerified: true,
			Subtotal: e.Amount, TotalAmount: e.Amount, RemainingAmount: e.Amount, Notes: "Saldo awal hutang", CreatedBy: userID, IsOpening: true}
		p.ID = e.ID
		return tx.Omit(clause.Associations).Create(&p).Error
	}

	var cu models.Customer
	if e.CustomerID == nil || tx.Select("id, name, sales_rep_id").Where("id = ? AND company_id = ?", *e.CustomerID, e.CompanyID).First(&cu).Error != nil {
		return docErr("Pelanggan tidak ditemukan")
	}
	var dup []string
	tx.Raw(`SELECT COALESCE(c.name, '-') FROM sales s LEFT JOIN customers c ON c.id = s.customer_id WHERE s.company_id = ? AND LOWER(s.invoice_no) = LOWER(?) LIMIT 1`,
		e.CompanyID, e.InvoiceNo).Scan(&dup)
	if len(dup) > 0 {
		return docErr(fmt.Sprintf("No. faktur %s sudah dipakai (%s)", e.InvoiceNo, dup[0]))
	}
	e.SupplierID, e.Debit, e.Credit = nil, e.Amount, 0
	if err := tx.Omit(clause.Associations).Create(e).Error; err != nil {
		return err
	}
	s := models.Sale{CompanyID: e.CompanyID, BranchID: e.BranchID, WarehouseID: wh[0], CustomerID: cu.ID, SalesRepID: cu.SalesRepID, InvoiceNo: e.InvoiceNo,
		Date: e.Date, DueDate: *e.DueDate, Type: "BACKOFFICE", Status: "SELESAI", PaymentStatus: "UNPAID",
		Subtotal: e.Amount, TotalAmount: e.Amount, RemainingAmount: e.Amount, Notes: "Saldo awal piutang", CreatedBy: userID, IsOpening: true}
	s.ID = e.ID
	return tx.Omit(clause.Associations).Create(&s).Error
}

func openingTables(typ string) (doc, detail, fk string) {
	if typ == openingPayable {
		return "purchases", "supplier_payment_details", "purchase_id"
	}
	return "sales", "customer_payment_details", "sale_id"
}

// deleteOpeningDebt menghapus saldo awal yang belum dibayar. Nomornya dibebaskan supaya bisa dipakai lagi.
func deleteOpeningDebt(tx *gorm.DB, e *models.InitialBalanceEntry) error {
	doc, detail, fk := openingTables(e.Type)
	var row struct{ TotalAmount, RemainingAmount float64 }
	res := tx.Raw("SELECT total_amount, remaining_amount FROM "+doc+" WHERE id = ? AND is_opening AND deleted_at IS NULL FOR UPDATE", e.ID).Scan(&row)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		var n int64
		if err := tx.Raw("SELECT COUNT(*) FROM "+detail+" WHERE "+fk+" = ? AND deleted_at IS NULL", e.ID).Scan(&n).Error; err != nil {
			return err
		}
		if n > 0 || row.RemainingAmount != row.TotalAmount {
			return docErr("Saldo awal ini sudah dibayar atau dipotong retur. Hapus pembayarannya dulu")
		}
		if err := tx.Exec("UPDATE "+doc+" SET deleted_at = NOW(), invoice_no = LEFT(invoice_no, 40) || '~' || LEFT(id::text, 8) WHERE id = ?", e.ID).Error; err != nil {
			return err
		}
	}
	return tx.Delete(e).Error
}

// fillOpeningPaid mengisi sisa tagihan saat ini pada daftar saldo awal.
func fillOpeningPaid(entries []models.InitialBalanceEntry) {
	for _, typ := range []string{openingPayable, openingReceivable} {
		ids := []uuid.UUID{}
		for _, e := range entries {
			if e.Type == typ {
				ids = append(ids, e.ID)
			}
		}
		if len(ids) == 0 {
			continue
		}
		doc, _, _ := openingTables(typ)
		var rows []struct {
			ID              uuid.UUID
			RemainingAmount float64
		}
		database.DB.Raw("SELECT id, remaining_amount FROM "+doc+" WHERE id IN ?", ids).Scan(&rows)
		left := map[uuid.UUID]float64{}
		for _, r := range rows {
			left[r.ID] = r.RemainingAmount
		}
		for i := range entries {
			if entries[i].Type == typ {
				v := left[entries[i].ID]
				entries[i].Remaining = &v
			}
		}
	}
}

// GET /accounting/initial-balances/summary?type= — total rincian dibanding Saldo Awal Perkiraan.
func (h *AccountingHandler) GetOpeningDebtSummary(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	typ := c.Query("type")
	key, code, name, accType, sub, normal := "purch_credit_payable", "2-1100", "HUTANG USAHA", "LIABILITY", "PAYABLE", "CREDIT"
	if typ == openingReceivable {
		key, code, name, accType, sub, normal = "sales_credit_receivable", "1-1201", "Piutang Usaha Pelanggan", "ASSET", "RECEIVABLE", "DEBIT"
	} else if typ != openingPayable {
		utils.SendError(c, http.StatusBadRequest, "Jenis saldo awal tidak dikenal", nil)
		return
	}
	code = services.ResolveSettingAccountCode(database.DB, companyID, key, code, name, accType, sub, normal)
	var out struct {
		Total       float64 `json:"total"`
		AccountCode string  `json:"account_code"`
		AccountName string  `json:"account_name"`
		AccountOpen float64 `json:"account_open"`
	}
	database.DB.Raw(`SELECT COALESCE((SELECT SUM(amount) FROM initial_balance_entries WHERE company_id = @co AND type = @typ AND deleted_at IS NULL), 0) AS total, a.code AS account_code, a.name AS account_name,
			GREATEST(
				COALESCE((SELECT SUM(i.debit - i.credit) FROM initial_balance_entries i WHERE i.account_id = a.id AND i.type = 'ACCOUNT' AND i.deleted_at IS NULL), 0) * @sign,
				COALESCE((SELECT SUM(e.debit - e.credit) FROM journal_entries e JOIN journals j ON j.id = e.journal_id
					WHERE e.account_id = a.id AND j.ref_type = 'INITIAL_BALANCE' AND j.status = 'POSTED' AND j.deleted_at IS NULL AND e.deleted_at IS NULL), 0) * @sign) AS account_open
		FROM accounts a WHERE a.company_id = @co AND a.code = @code AND a.deleted_at IS NULL LIMIT 1`,
		map[string]interface{}{"co": companyID, "typ": typ, "code": code, "sign": map[bool]int{true: 1, false: -1}[typ == openingReceivable]}).Scan(&out)
	utils.SendSuccess(c, "Ringkasan saldo awal", out)
}

// OpeningDocGuard: faktur saldo awal hanya diubah lewat menu Saldo Awal, bukan lewat aksi faktur biasa.
func OpeningDocGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodGet {
			c.Next()
			return
		}
		path, table := strings.TrimPrefix(c.FullPath(), "/api/v1"), ""
		for _, t := range []string{"sales", "purchases"} {
			if path == "/"+t+"/:id" || strings.HasPrefix(path, "/"+t+"/:id/") {
				table = t
			}
		}
		if id, err := uuid.Parse(c.Param("id")); table != "" && err == nil {
			var open bool
			database.DB.Raw("SELECT is_opening FROM "+table+" WHERE id = ?", id).Scan(&open)
			if open {
				utils.SendError(c, http.StatusBadRequest, "Ini faktur saldo awal. Ubah atau hapus lewat Akuntansi > Saldo Awal.", nil)
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

// ---------- Impor ----------

func importOpeningDebts(typ string) func(*importRun, []importLine) error {
	ref := "supplier"
	if typ == openingReceivable {
		ref = "customer"
	}
	return func(r *importRun, lines []importLine) error {
		if err := lockOpeningDebt(r.tx, r.companyID); err != nil {
			return err
		}
		branchID := r.c.MustGet("branch_id").(uuid.UUID)
		key := func(party uuid.UUID, no string) string { return party.String() + "|" + importKey(no) }
		var old []models.InitialBalanceEntry
		if err := r.tx.Where("company_id = ? AND type = ?", r.companyID, typ).Find(&old).Error; err != nil {
			return err
		}
		have := map[string]float64{}
		for _, e := range old {
			if p := e.SupplierID; p != nil {
				have[key(*p, e.InvoiceNo)] = e.Amount
			} else if p := e.CustomerID; p != nil {
				have[key(*p, e.InvoiceNo)] = e.Amount
			}
		}
		seen := map[string]int{}
		for _, l := range lines {
			res := importResult{Line: l.n, Code: l.text("Code"), Name: l.text("Name")}
			r.inRecord(&res, func() error {
				if l.err != nil {
					return l.err
				}
				date, hasDate := l.vals["date"].(time.Time)
				amount, _ := l.vals["amount"].(float64)
				switch {
				case res.Name == "":
					return fmt.Errorf("%s wajib diisi", r.kind.nameHeader())
				case res.Code == "":
					return errors.New("no. faktur wajib diisi")
				case !hasDate:
					return errors.New("tanggal faktur wajib diisi")
				case amount <= 0:
					return fmt.Errorf("sisa %s wajib diisi dan lebih dari 0", map[bool]string{true: "piutang", false: "hutang"}[typ == openingReceivable])
				}
				party, err := r.ref(ref, res.Name)
				if err != nil {
					return err
				}
				res.Name = r.refName(ref, party)
				k := key(*party, res.Code)
				if first, dup := seen[k]; dup {
					return fmt.Errorf("sama dengan baris %d di file ini", first)
				}
				seen[k] = l.n
				if was, ok := have[k]; ok {
					res.Status, res.Message = impSkip, "Sudah ada, tidak diubah"
					if round2(was-amount) != 0 {
						res.Notes = append(res.Notes, fmt.Sprintf("Jumlah di sistem %s, di file %s. Bila salah, hapus saldo awal yang lama lalu impor lagi", importNum(was), importNum(amount)))
					}
					return nil
				}
				e := models.InitialBalanceEntry{CompanyID: r.companyID, BranchID: branchID, Type: typ, InvoiceNo: res.Code, Date: wibMidnight(date), Amount: amount, Notes: l.text("notes")}
				if due, ok := l.vals["due"].(time.Time); ok {
					due = wibMidnight(due)
					e.DueDate = &due
				} else {
					res.Notes = append(res.Notes, "Jatuh tempo kosong, disamakan dengan tanggal faktur")
				}
				if typ == openingPayable {
					e.SupplierID = party
				} else {
					e.CustomerID = party
				}
				if err := createOpeningDebt(r.tx, &e, r.userID); err != nil {
					return err
				}
				r.total += e.Amount
				res.Status, res.Message = impNew, "Rp "+importNum(e.Amount)
				return nil
			})
			r.results = append(r.results, res)
		}
		return nil
	}
}

func wibMidnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, wibZone)
}

func openingImportKind(slug, title, party, word, typ string, sample map[string]interface{}) *importKind {
	return &importKind{slug: slug, title: title, opening: true, run: importOpeningDebts(typ),
		notes: []string{
			"Maksimal 1000 faktur sekali impor; selebihnya bagi ke beberapa sheet.",
			"Satu baris untuk satu faktur yang belum lunas. Isi sisa tagihannya, bukan nilai faktur semula.",
			party + " harus sudah ada di master; isi dengan kode atau namanya.",
			"Faktur yang sudah pernah diimpor dilewati, jadi file yang sama aman diimpor ulang.",
			"Saldo awal tidak dihitung sebagai " + map[bool]string{true: "pembelian", false: "penjualan atau insentif"}[typ == openingPayable] + ". Total " + word + " di neraca tetap diisi lewat Saldo Awal Perkiraan.",
		},
		cols: []importCol{
			txt("Name", party, 150, "Nama atau kode", "Nama "+party, "Kode "+party, "Nama").must(),
			txt("Code", "No. Faktur", 40, "", "No Faktur", "Nomor Faktur", "No Transaksi", "Invoice").must(),
			func() importCol { c := date("date", "Tanggal Faktur", "Tanggal", "Tgl Faktur").must(); return c }(),
			date("due", "Jatuh Tempo", "Tanggal Jatuh Tempo", "Tgl Jatuh Tempo"),
			num("amount", "Sisa "+strings.ToUpper(word[:1])+word[1:], importMoneyMax, "Rupiah yang belum dibayar", "Jumlah", "Sisa", "Saldo", "Jumlah "+word, "Sisa Tagihan").must(),
			txt("notes", "Catatan", 0, "", "Keterangan"),
		},
		samples: []map[string]interface{}{sample}}
}

func init() {
	for _, k := range []*importKind{
		openingImportKind("payables", "Saldo Awal Hutang", "Supplier", "hutang", openingPayable,
			map[string]interface{}{"Name": "PT Contoh Farma", "Code": "INV-00123", "date": "15/10/2026", "due": "14/11/2026", "amount": 2500000}),
		openingImportKind("receivables", "Saldo Awal Piutang", "Pelanggan", "piutang", openingReceivable,
			map[string]interface{}{"Name": "Apotek Contoh", "Code": "FJ-00456", "date": "20/10/2026", "due": "19/11/2026", "amount": 1750000}),
	} {
		openingImportKinds[k.slug] = k
	}
}
