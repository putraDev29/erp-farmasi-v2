package handlers

import (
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
)

type AccountingHandler struct{}

func NewAccountingHandler() *AccountingHandler {
	return &AccountingHandler{}
}

// Chart of Accounts
func (h *AccountingHandler) GetAccounts(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	category := c.Query("category")

	query := database.DB.Where("company_id = ?", companyID)
	if c.Query("exclude_headers") == "true" || c.Query("is_header") == "false" {
		query = query.Where("is_header = ?", false)
	}
	if category != "" && category != "Semua Akun" && category != "ALL" {
		switch category {
		case "Aktiva":
			query = query.Where("code LIKE '1-%'")
		case "Kewajiban":
			query = query.Where("code LIKE '2-%'")
		case "Modal":
			query = query.Where("code LIKE '3-%'")
		case "Pendapatan":
			query = query.Where("code LIKE '4-%'")
		case "HPP":
			query = query.Where("code LIKE '5-%'")
		case "Biaya":
			query = query.Where("code LIKE '6-%'")
		case "Pendapatan Lain":
			query = query.Where("code LIKE '7-%'")
		case "Biaya Lain":
			query = query.Where("code LIKE '8-%'")
		}
	}

	var accounts []models.Account
	query.Order("code ASC").Find(&accounts)
	utils.SendSuccess(c, "Bagan Akun Standar (COA)", accounts)
}

func (h *AccountingHandler) CreateAccount(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var acc models.Account
	if err := c.ShouldBindJSON(&acc); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data akun tidak valid", err.Error())
		return
	}

	acc.Code, acc.Name, acc.Type = strings.TrimSpace(acc.Code), strings.TrimSpace(acc.Name), strings.ToUpper(strings.TrimSpace(acc.Type))
	if msg := accountFieldError(acc.Code, acc.Name, acc.Type, acc.NormalBalance, true); msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	acc.CompanyID = companyID
	if acc.NormalBalance == "" {
		if len(acc.Code) > 0 && (acc.Code[0] == '1' || acc.Code[0] == '5' || acc.Code[0] == '6' || acc.Code[0] == '8') {
			acc.NormalBalance = "DEBIT"
		} else {
			acc.NormalBalance = "CREDIT"
		}
	}

	if err := database.DB.Create(&acc).Error; err != nil {
		utils.SendError(c, http.StatusBadRequest, "Gagal membuat akun atau kode akun sudah digunakan", err.Error())
		return
	}

	utils.SendCreated(c, "Akun COA berhasil dibuat", acc)
}

func (h *AccountingHandler) UpdateAccount(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID akun tidak valid", err.Error())
		return
	}

	var req models.Account
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data akun tidak valid", err.Error())
		return
	}

	var acc models.Account
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&acc).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Akun tidak ditemukan", err.Error())
		return
	}

	req.Name, req.Type = strings.TrimSpace(req.Name), strings.ToUpper(strings.TrimSpace(req.Type))
	if msg := accountFieldError(acc.Code, req.Name, req.Type, req.NormalBalance, false); msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	acc.Name = req.Name
	acc.Type = req.Type
	acc.Subtype = req.Subtype
	acc.IsHeader = req.IsHeader
	if req.NormalBalance != "" {
		acc.NormalBalance = req.NormalBalance
	}

	if err := database.DB.Save(&acc).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui akun", err.Error())
		return
	}

	utils.SendSuccess(c, "Akun berhasil diperbarui", acc)
}

func (h *AccountingHandler) DeleteAccount(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID akun tidak valid", err.Error())
		return
	}

	var count int64
	database.DB.Model(&models.JournalEntry{}).Where("account_id = ?", id).Count(&count)
	if count > 0 {
		utils.SendError(c, http.StatusBadRequest, "Akun tidak dapat dihapus karena sudah memiliki catatan jurnal transaksi.", nil)
		return
	}

	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).Delete(&models.Account{}).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus akun", err.Error())
		return
	}

	utils.SendSuccess(c, "Akun berhasil dihapus", nil)
}

// Journals (Jurnal Umum & Transaksi)
func (h *AccountingHandler) GetJournals(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	tab := strings.ToLower(c.Query("tab"))
	refType := c.Query("ref_type")
	keyword := c.Query("keyword")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")

	query := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID).
		Preload("Entries.Account").Preload("User").
		Order("date DESC, created_at DESC")

	if tab != "" && tab != "semua" && tab != "all" {
		switch tab {
		case "pembelian":
			query = query.Where("ref_type IN ('PURCHASE', 'PURCHASE_ORDER', 'PURCHASE_RETURN', 'PAYMENT_OUT')")
		case "penjualan":
			query = query.Where("ref_type IN ('SALE', 'SALES_RETURN', 'PAYMENT_IN', 'KASIR')")
		case "perakitan":
			query = query.Where("ref_type IN ('ASSEMBLY', 'ASSEMBLY_PROCESS', 'ASSEMBLY_FINISHED')")
		case "persediaan":
			query = query.Where("ref_type IN ('ITEM_IN', 'ITEM_OUT', 'OPNAME', 'TRANSFER', 'TRANSFER_LOSS', 'COST_CORRECTION')")
		case "kas":
			query = query.Where("ref_type IN ('CASH_IN', 'CASH_OUT', 'CASH_TRANSFER', 'CASH_TRX')")
		case "aset":
			query = query.Where("ref_type IN ('DEPRECIATION', 'FIXED_ASSET')")
		case "manual":
			query = query.Where("ref_type = 'MANUAL'")
		}
	} else if refType != "" && refType != "ALL" {
		query = query.Where("ref_type = ?", refType)
	}

	if startDate != "" {
		query = query.Where("date >= ?", startDate)
	}
	if endDate != "" {
		query = query.Where("date <= ?", endDate+" 23:59:59")
	}
	if keyword != "" {
		q := "%" + keyword + "%"
		query = query.Where("doc_no ILIKE ? OR ref_no ILIKE ? OR description ILIKE ?", q, q, q)
	}

	var journals []models.Journal
	query.Find(&journals)

	utils.SendSuccess(c, "Daftar jurnal pembukuan", journals)
}

func (h *AccountingHandler) CreateManualJournal(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	var req struct {
		Description string    `json:"description" binding:"required"`
		Date        time.Time `json:"date"`
		Entries     []struct {
			AccountCode string  `json:"account_code" binding:"required"`
			Debit       float64 `json:"debit"`
			Credit      float64 `json:"credit"`
			Description string  `json:"description"`
		} `json:"entries" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data entri jurnal manual tidak valid", err.Error())
		return
	}

	journalDate := req.Date
	if journalDate.IsZero() {
		journalDate = time.Now()
	}

	var entryParams []services.JournalEntryParam
	for _, e := range req.Entries {
		entryParams = append(entryParams, services.JournalEntryParam{
			AccountCode: e.AccountCode,
			Debit:       e.Debit,
			Credit:      e.Credit,
			Description: e.Description,
		})
	}

	tx := database.DB.Begin()
	journal, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
		CompanyID:   companyID,
		BranchID:    branchID,
		Date:        journalDate,
		RefType:     "MANUAL",
		RefNo:       "MANUAL",
		Description: req.Description,
		CreatedBy:   userID,
		Entries:     entryParams,
	})
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendCreated(c, "Jurnal manual berhasil diposting", journal)
}

// General Ledger (Buku Besar)
func (h *AccountingHandler) GetGeneralLedger(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	accountID := c.Query("account_id")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")

	if accountID == "" {
		// Default to first active account
		var firstAcc models.Account
		if err := database.DB.Where("company_id = ? AND is_header = false", companyID).Order("code ASC").First(&firstAcc).Error; err == nil {
			accountID = firstAcc.ID.String()
		} else {
			utils.SendError(c, http.StatusBadRequest, "ID akun perkiraan harus dipilih", nil)
			return
		}
	}

	var account models.Account
	if err := database.DB.Where("id = ? AND company_id = ?", accountID, companyID).First(&account).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Akun perkiraan tidak ditemukan", err.Error())
		return
	}

	// Calculate opening balance before start_date (and include INITIAL_BALANCE journals)
	var openingBalance float64 = 0
	var preDebit, preCredit float64
	if startDate != "" {
		database.DB.Model(&models.JournalEntry{}).
			Joins("JOIN journals ON journals.id = journal_entries.journal_id").
			Scopes(branchScope(c, "journals.branch_id")).
			Where("journal_entries.account_id = ? AND (journals.date < ? OR journals.ref_type = 'INITIAL_BALANCE')", accountID, startDate).
			Select("COALESCE(SUM(journal_entries.debit), 0)").Scan(&preDebit)

		database.DB.Model(&models.JournalEntry{}).
			Joins("JOIN journals ON journals.id = journal_entries.journal_id").
			Scopes(branchScope(c, "journals.branch_id")).
			Where("journal_entries.account_id = ? AND (journals.date < ? OR journals.ref_type = 'INITIAL_BALANCE')", accountID, startDate).
			Select("COALESCE(SUM(journal_entries.credit), 0)").Scan(&preCredit)
	} else {
		database.DB.Model(&models.JournalEntry{}).
			Joins("JOIN journals ON journals.id = journal_entries.journal_id").
			Scopes(branchScope(c, "journals.branch_id")).
			Where("journal_entries.account_id = ? AND journals.ref_type = 'INITIAL_BALANCE'", accountID).
			Select("COALESCE(SUM(journal_entries.debit), 0)").Scan(&preDebit)

		database.DB.Model(&models.JournalEntry{}).
			Joins("JOIN journals ON journals.id = journal_entries.journal_id").
			Scopes(branchScope(c, "journals.branch_id")).
			Where("journal_entries.account_id = ? AND journals.ref_type = 'INITIAL_BALANCE'", accountID).
			Select("COALESCE(SUM(journal_entries.credit), 0)").Scan(&preCredit)
	}

	if account.NormalBalance == "CREDIT" {
		openingBalance = preCredit - preDebit
	} else {
		openingBalance = preDebit - preCredit
	}

	// Also check InitialBalanceEntry if journals didn't yield an initial balance
	if openingBalance == 0 {
		var ibEntry models.InitialBalanceEntry
		if err := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ? AND account_id = ? AND type = 'ACCOUNT'", companyID, accountID).First(&ibEntry).Error; err == nil {
			if account.NormalBalance == "CREDIT" {
				openingBalance = ibEntry.Credit - ibEntry.Debit
			} else {
				openingBalance = ibEntry.Debit - ibEntry.Credit
			}
		}
	}

	query := database.DB.Model(&models.JournalEntry{}).
		Joins("JOIN journals ON journals.id = journal_entries.journal_id").
		Scopes(branchScope(c, "journals.branch_id")).
		Where("journal_entries.account_id = ? AND journals.ref_type != 'INITIAL_BALANCE'", accountID).
		Preload("Account").Preload("Journal")

	if startDate != "" {
		query = query.Where("journals.date >= ?", startDate)
	}
	if endDate != "" {
		query = query.Where("journals.date <= ?", endDate+" 23:59:59")
	}

	var rawEntries []models.JournalEntry
	query.Order("journals.date ASC, journals.created_at ASC").Find(&rawEntries)

	type GLLine struct {
		ID          uuid.UUID `json:"id"`
		DocNo       string    `json:"doc_no"`
		Date        time.Time `json:"date"`
		Description string    `json:"description"`
		Debit       float64   `json:"debit"`
		Credit      float64   `json:"credit"`
		Saldo       float64   `json:"saldo"`
	}

	var lines []GLLine
	// Sesuai format Ketoko: Baris pertama adalah "Saldo Awal" tanpa No Transaksi, Debet 0.00, Kredit 0.00, langsung isi Saldo
	lines = append(lines, GLLine{
		ID:          uuid.Nil,
		DocNo:       "",
		Date:        time.Time{},
		Description: "Saldo Awal",
		Debit:       0,
		Credit:      0,
		Saldo:       openingBalance,
	})

	running := openingBalance
	var totalDebit, totalCredit float64

	for _, e := range rawEntries {
		totalDebit += e.Debit
		totalCredit += e.Credit
		if account.NormalBalance == "CREDIT" {
			running += (e.Credit - e.Debit)
		} else {
			running += (e.Debit - e.Credit)
		}

		docNo := ""
		date := e.CreatedAt
		desc := e.Description
		if e.Journal != nil {
			if e.Journal.RefNo != "" {
				docNo = e.Journal.RefNo
			} else {
				docNo = e.Journal.DocNo
			}
			date = e.Journal.Date
			if desc == "" {
				desc = e.Journal.Description
			}
		}

		lines = append(lines, GLLine{
			ID:          e.ID,
			DocNo:       docNo,
			Date:        date,
			Description: desc,
			Debit:       e.Debit,
			Credit:      e.Credit,
			Saldo:       running,
		})
	}

	utils.SendSuccess(c, "Buku Besar (General Ledger)", gin.H{
		"account":         account,
		"opening_balance": openingBalance,
		"entries":         lines,
		"total_debit":     totalDebit,
		"total_credit":    totalCredit,
		"ending_balance":  running,
	})
}

// Trial Balance (Neraca Saldo)
func (h *AccountingHandler) GetTrialBalance(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	// Termasuk akun header: transaksi yang terlanjur diposting ke akun header tetap dihitung
	// (akun header tanpa mutasi otomatis terlewati karena saldonya 0).
	var accounts []models.Account
	database.DB.Where("company_id = ?", companyID).Order("code ASC").Find(&accounts)

	type TBRow struct {
		Code          string  `json:"code"`
		Name          string  `json:"name"`
		Type          string  `json:"type"`
		NormalBalance string  `json:"normal_balance"`
		Debit         float64 `json:"debit"`
		Credit        float64 `json:"credit"`
	}

	movMap, initDiff := loadAccountMovements(companyID, viewBranchIDs(c))

	var rows []TBRow
	var totalDebit, totalCredit float64

	addRow := func(code, name, accType, normal string, net float64) {
		// net = debit - kredit; tampilkan di kolom debit bila positif, kredit bila negatif
		var debit, credit float64
		if net >= 0 {
			debit = net
		} else {
			credit = -net
		}
		if math.Abs(debit) < 0.005 && math.Abs(credit) < 0.005 {
			return // Lewati akun tanpa saldo
		}
		rows = append(rows, TBRow{
			Code:          code,
			Name:          name,
			Type:          accType,
			NormalBalance: normal,
			Debit:         debit,
			Credit:        credit,
		})
		totalDebit += debit
		totalCredit += credit
	}

	for _, a := range accounts {
		mov := movMap[a.ID]
		addRow(a.Code, a.Name, a.Type, a.NormalBalance, mov.TotalDebit-mov.TotalCredit)
	}

	// Selisih input saldo awal satu sisi diimbangi ke ekuitas (sama seperti Neraca)
	if math.Abs(initDiff) > 0.005 {
		addRow(initBalanceEquityCode, initBalanceEquityName, "EQUITY", "CREDIT", -initDiff)
	}

	utils.SendSuccess(c, "Neraca Saldo (Trial Balance)", gin.H{
		"rows":         rows,
		"total_debit":  totalDebit,
		"total_credit": totalCredit,
		"difference":   totalDebit - totalCredit,
		"is_balanced":  math.Abs(totalDebit-totalCredit) < 0.01,
	})
}

const (
	initBalanceEquityCode = "3-9999"
	initBalanceEquityName = "Ekuitas Saldo Awal (Selisih Input Saldo Awal)"
)

type accountMovement struct {
	AccountID   uuid.UUID
	TotalDebit  float64
	TotalCredit float64
}

// loadAccountMovements menjumlahkan mutasi debit/kredit per akun dari jurnal POSTED
// ditambah saldo awal (initial_balance_entries). Saldo awal sebuah akun yang sudah
// tercatat lewat jurnal INITIAL_BALANCE tidak ditambahkan lagi agar tidak dihitung
// dua kali (sama seperti Buku Besar). initDiff = total debit - kredit saldo awal yang
// dipakai; bila ≠ 0 berarti input saldo awal tidak seimbang dan harus diimbangi ke ekuitas.
// Dipakai bersama oleh Neraca Saldo dan Neraca agar hasilnya selalu konsisten.
func loadAccountMovements(companyID uuid.UUID, branchIDs []uuid.UUID) (map[uuid.UUID]accountMovement, float64) {
	var movements []accountMovement
	database.DB.Table("journal_entries").
		Select("journal_entries.account_id, COALESCE(SUM(journal_entries.debit), 0) as total_debit, COALESCE(SUM(journal_entries.credit), 0) as total_credit").
		Joins("JOIN journals ON journals.id = journal_entries.journal_id").
		Where("journals.branch_id IN ?", branchIDs).
		Where("journals.company_id = ? AND journals.status = 'POSTED' AND journal_entries.deleted_at IS NULL AND journals.deleted_at IS NULL", companyID).
		Group("journal_entries.account_id").
		Scan(&movements)

	movMap := make(map[uuid.UUID]accountMovement, len(movements))
	for _, m := range movements {
		movMap[m.AccountID] = m
	}

	type initBal struct {
		AccountID uuid.UUID
		Debit     float64
		Credit    float64
	}
	var initBals []initBal
	database.DB.Table("initial_balance_entries").
		Select("account_id, COALESCE(SUM(debit), 0) as debit, COALESCE(SUM(credit), 0) as credit").
		Where("company_id = ? AND type = 'ACCOUNT' AND account_id IS NOT NULL AND deleted_at IS NULL", companyID).
		Where("branch_id IN ?", branchIDs).
		Group("account_id").
		Scan(&initBals)

	var saJournalAccIDs []uuid.UUID
	database.DB.Table("journal_entries").
		Joins("JOIN journals ON journals.id = journal_entries.journal_id").
		Where("journals.branch_id IN ?", branchIDs).
		Where("journals.company_id = ? AND journals.ref_type = 'INITIAL_BALANCE' AND journals.status = 'POSTED' AND journals.deleted_at IS NULL AND journal_entries.deleted_at IS NULL", companyID).
		Distinct("journal_entries.account_id").
		Pluck("journal_entries.account_id", &saJournalAccIDs)
	hasSAJournal := make(map[uuid.UUID]bool, len(saJournalAccIDs))
	for _, id := range saJournalAccIDs {
		hasSAJournal[id] = true
	}

	var initDiff float64
	for _, ib := range initBals {
		if hasSAJournal[ib.AccountID] {
			continue
		}
		m := movMap[ib.AccountID]
		m.AccountID = ib.AccountID
		m.TotalDebit += ib.Debit
		m.TotalCredit += ib.Credit
		movMap[ib.AccountID] = m
		initDiff += ib.Debit - ib.Credit
	}
	return movMap, initDiff
}

// SyncAccountBalances recalculates all account balances from journal entries
func (h *AccountingHandler) SyncAccountBalances(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	tx := database.DB.Begin()
	if err := services.SyncAllAccountBalances(tx, companyID); err != nil {
		tx.Rollback()
		utils.SendError(c, 500, "Gagal sinkronisasi saldo akun", err.Error())
		return
	}
	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Saldo semua akun berhasil disinkronisasi dari jurnal", nil)
}

// Financial Statements: Profit & Loss (Laba Rugi)
func (h *AccountingHandler) GetProfitAndLoss(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")

	// Akun judul ikut diambil: transaksi yang terlanjur diposting ke sana tetap dihitung, sama seperti Neraca
	var accounts []models.Account
	if err := database.DB.Where("company_id = ? AND type IN ('REVENUE', 'EXPENSE')", companyID).
		Order("code ASC").Find(&accounts).Error; err != nil {
		utils.SendError(c, 500, "Gagal mengambil daftar akun", err.Error())
		return
	}

	// Query journal entry movements
	type AccMovement struct {
		AccountID   uuid.UUID
		TotalDebit  float64
		TotalCredit float64
	}
	var movements []AccMovement

	tx := database.DB.Table("journal_entries").
		Select("journal_entries.account_id, COALESCE(SUM(journal_entries.debit), 0) as total_debit, COALESCE(SUM(journal_entries.credit), 0) as total_credit").
		Joins("JOIN journals ON journals.id = journal_entries.journal_id").
		Scopes(branchScope(c, "journals.branch_id")).Where(notClosingJournal("journals")+" AND journals.deleted_at IS NULL AND journal_entries.deleted_at IS NULL").
		Where("journals.company_id = ? AND journals.status = 'POSTED'", companyID)

	if startDate != "" {
		tx = tx.Where("journals.date >= ?", startDate)
	}
	if endDate != "" {
		tx = tx.Where("journals.date <= ?", endDate+" 23:59:59")
	}

	tx.Group("journal_entries.account_id").Scan(&movements)

	movementMap := make(map[uuid.UUID]AccMovement)
	for _, m := range movements {
		movementMap[m.AccountID] = m
	}

	type PnLAccountItem struct {
		ID            uuid.UUID `json:"id"`
		Code          string    `json:"code"`
		Name          string    `json:"name"`
		Type          string    `json:"type"`
		Subtype       string    `json:"subtype"`
		NormalBalance string    `json:"normal_balance"`
		Debit         float64   `json:"debit"`
		Credit        float64   `json:"credit"`
		Balance       float64   `json:"balance"`    // Net balance according to normal balance
		NetImpact     float64   `json:"net_impact"` // Impact on the section
	}

	var revenueAccounts []PnLAccountItem
	var cogsAccounts []PnLAccountItem
	var operatingExpenseAccounts []PnLAccountItem
	var otherIncomeAccounts []PnLAccountItem
	var otherExpenseAccounts []PnLAccountItem

	var totalRevenue float64
	var totalCOGS float64
	var totalOperatingExpense float64
	var totalOtherIncome float64
	var totalOtherExpense float64

	for _, a := range accounts {
		mv, moved := movementMap[a.ID]
		if a.IsHeader && !moved {
			continue
		}
		debit := mv.TotalDebit
		credit := mv.TotalCredit

		// If no journals in period and no date filter, fall back to account.Balance
		if len(movements) == 0 && startDate == "" && endDate == "" {
			if a.NormalBalance == "CREDIT" {
				credit = a.Balance
			} else {
				debit = a.Balance
			}
		}

		var balance float64
		if a.NormalBalance == "CREDIT" {
			balance = credit - debit
		} else {
			balance = debit - credit
		}

		item := PnLAccountItem{
			ID:            a.ID,
			Code:          a.Code,
			Name:          a.Name,
			Type:          a.Type,
			Subtype:       a.Subtype,
			NormalBalance: a.NormalBalance,
			Debit:         debit,
			Credit:        credit,
			Balance:       balance,
		}

		// Categorize by Code & Subtype
		if a.Type == "REVENUE" {
			if a.Subtype == "OTHER_INCOME" || strings.HasPrefix(a.Code, "7-") {
				// Other Income (Kepala 7)
				impact := credit - debit
				item.NetImpact = impact
				totalOtherIncome += impact
				otherIncomeAccounts = append(otherIncomeAccounts, item)
			} else {
				// Operating Revenue (Kepala 4)
				impact := credit - debit
				item.NetImpact = impact
				totalRevenue += impact
				revenueAccounts = append(revenueAccounts, item)
			}
		} else if a.Type == "EXPENSE" {
			if a.Subtype == "OTHER_EXPENSE" || strings.HasPrefix(a.Code, "8-") {
				// Other Expense (Kepala 8)
				impact := debit - credit
				item.NetImpact = impact
				totalOtherExpense += impact
				otherExpenseAccounts = append(otherExpenseAccounts, item)
			} else if a.Subtype == "COGS" || strings.HasPrefix(a.Code, "5-") {
				// COGS (Kepala 5)
				impact := debit - credit
				item.NetImpact = impact
				totalCOGS += impact
				cogsAccounts = append(cogsAccounts, item)
			} else {
				// Operating Expense (Kepala 6)
				impact := debit - credit
				item.NetImpact = impact
				totalOperatingExpense += impact
				operatingExpenseAccounts = append(operatingExpenseAccounts, item)
			}
		}
	}

	// Calculations
	grossProfit := totalRevenue - totalCOGS
	operatingProfit := grossProfit - totalOperatingExpense
	netOther := totalOtherIncome - totalOtherExpense
	ebt := operatingProfit + netOther // Laba Sebelum Pajak
	taxExpense := 0.0                 // Pajak (0 jika belum ada)
	netProfit := ebt - taxExpense

	// Margins (%)
	grossProfitMargin := 0.0
	netProfitMargin := 0.0
	opexRatio := 0.0
	if totalRevenue > 0 {
		grossProfitMargin = (grossProfit / totalRevenue) * 100
		netProfitMargin = (netProfit / totalRevenue) * 100
		opexRatio = (totalOperatingExpense / totalRevenue) * 100
	}

	// Trends (Monthly & Daily)
	type TrendRow struct {
		Period      string  `json:"period"`
		Label       string  `json:"label"`
		Revenue     float64 `json:"revenue"`
		COGS        float64 `json:"cogs"`
		Expense     float64 `json:"expense"`
		GrossProfit float64 `json:"gross_profit"`
		NetProfit   float64 `json:"net_profit"`
	}

	var monthlyTrends []TrendRow
	database.DB.Table("journal_entries").
		Select(`to_char(journals.date, 'YYYY-MM') as period,
				to_char(journals.date, 'Mon YYYY') as label,
				ROUND(COALESCE(SUM(CASE WHEN accounts.type = 'REVENUE' AND (accounts.subtype != 'OTHER_INCOME' AND accounts.code NOT LIKE '7-%') THEN (CASE WHEN accounts.normal_balance = 'CREDIT' THEN journal_entries.credit - journal_entries.debit ELSE -(journal_entries.debit - journal_entries.credit) END) ELSE 0 END), 0)::numeric, 2) as revenue,
				ROUND(COALESCE(SUM(CASE WHEN accounts.type = 'EXPENSE' AND (accounts.subtype = 'COGS' OR accounts.code LIKE '5-%') THEN (CASE WHEN accounts.normal_balance = 'DEBIT' THEN journal_entries.debit - journal_entries.credit ELSE -(journal_entries.credit - journal_entries.debit) END) ELSE 0 END), 0)::numeric, 2) as cogs,
				ROUND(COALESCE(SUM(CASE WHEN accounts.type = 'EXPENSE' AND (accounts.subtype != 'COGS' AND accounts.code NOT LIKE '5-%' AND accounts.code NOT LIKE '8-%') THEN (CASE WHEN accounts.normal_balance = 'DEBIT' THEN journal_entries.debit - journal_entries.credit ELSE -(journal_entries.credit - journal_entries.debit) END) ELSE 0 END), 0)::numeric, 2) as expense,
				ROUND(COALESCE(SUM(CASE WHEN accounts.type = 'REVENUE' THEN (journal_entries.credit - journal_entries.debit) WHEN accounts.type = 'EXPENSE' THEN -(journal_entries.debit - journal_entries.credit) ELSE 0 END), 0)::numeric, 2) as net_profit`).
		Joins("JOIN journals ON journals.id = journal_entries.journal_id AND journals.status = 'POSTED'").
		Joins("JOIN accounts ON accounts.id = journal_entries.account_id").
		Scopes(branchScope(c, "journals.branch_id")).Where(notClosingJournal("journals")+" AND journals.deleted_at IS NULL AND journal_entries.deleted_at IS NULL").
		Where("journals.company_id = ?", companyID).
		Group("to_char(journals.date, 'YYYY-MM'), to_char(journals.date, 'Mon YYYY')").
		Having("COALESCE(SUM(CASE WHEN accounts.type IN ('REVENUE', 'EXPENSE') THEN ABS(journal_entries.debit) + ABS(journal_entries.credit) ELSE 0 END), 0) > 0").
		Order("period ASC").
		Scan(&monthlyTrends)

	for i := range monthlyTrends {
		monthlyTrends[i].GrossProfit = monthlyTrends[i].Revenue - monthlyTrends[i].COGS
	}

	var dailyTrends []TrendRow
	dailyTx := database.DB.Table("journal_entries").
		Select(`to_char(journals.date, 'YYYY-MM-DD') as period,
				to_char(journals.date, 'DD/MM') as label,
				ROUND(COALESCE(SUM(CASE WHEN accounts.type = 'REVENUE' AND (accounts.subtype != 'OTHER_INCOME' AND accounts.code NOT LIKE '7-%') THEN (CASE WHEN accounts.normal_balance = 'CREDIT' THEN journal_entries.credit - journal_entries.debit ELSE -(journal_entries.debit - journal_entries.credit) END) ELSE 0 END), 0)::numeric, 2) as revenue,
				ROUND(COALESCE(SUM(CASE WHEN accounts.type = 'EXPENSE' AND (accounts.subtype = 'COGS' OR accounts.code LIKE '5-%') THEN (CASE WHEN accounts.normal_balance = 'DEBIT' THEN journal_entries.debit - journal_entries.credit ELSE -(journal_entries.credit - journal_entries.debit) END) ELSE 0 END), 0)::numeric, 2) as cogs,
				ROUND(COALESCE(SUM(CASE WHEN accounts.type = 'EXPENSE' AND (accounts.subtype != 'COGS' AND accounts.code NOT LIKE '5-%' AND accounts.code NOT LIKE '8-%') THEN (CASE WHEN accounts.normal_balance = 'DEBIT' THEN journal_entries.debit - journal_entries.credit ELSE -(journal_entries.credit - journal_entries.debit) END) ELSE 0 END), 0)::numeric, 2) as expense,
				ROUND(COALESCE(SUM(CASE WHEN accounts.type = 'REVENUE' THEN (journal_entries.credit - journal_entries.debit) WHEN accounts.type = 'EXPENSE' THEN -(journal_entries.debit - journal_entries.credit) ELSE 0 END), 0)::numeric, 2) as net_profit`).
		Joins("JOIN journals ON journals.id = journal_entries.journal_id AND journals.status = 'POSTED'").
		Joins("JOIN accounts ON accounts.id = journal_entries.account_id").
		Scopes(branchScope(c, "journals.branch_id")).Where(notClosingJournal("journals")+" AND journals.deleted_at IS NULL AND journal_entries.deleted_at IS NULL").
		Where("journals.company_id = ?", companyID)

	if startDate != "" {
		dailyTx = dailyTx.Where("journals.date >= ?", startDate)
	}
	if endDate != "" {
		dailyTx = dailyTx.Where("journals.date <= ?", endDate+" 23:59:59")
	}

	dailyTx.Group("to_char(journals.date, 'YYYY-MM-DD'), to_char(journals.date, 'DD/MM')").
		Having("COALESCE(SUM(CASE WHEN accounts.type IN ('REVENUE', 'EXPENSE') THEN ABS(journal_entries.debit) + ABS(journal_entries.credit) ELSE 0 END), 0) > 0").
		Order("period ASC").
		Scan(&dailyTrends)

	for i := range dailyTrends {
		dailyTrends[i].GrossProfit = dailyTrends[i].Revenue - dailyTrends[i].COGS
	}

	// Expense accounts list for legacy backward-compatibility
	var allExpenseAccounts []PnLAccountItem
	allExpenseAccounts = append(allExpenseAccounts, operatingExpenseAccounts...)
	allExpenseAccounts = append(allExpenseAccounts, otherExpenseAccounts...)

	utils.SendSuccess(c, "Laporan Laba Rugi", gin.H{
		"start_date":                 startDate,
		"end_date":                   endDate,
		"revenue_accounts":           revenueAccounts,
		"total_revenue":              totalRevenue,
		"cogs_accounts":              cogsAccounts,
		"total_cogs":                 totalCOGS,
		"gross_profit":               grossProfit,
		"gross_profit_margin":        grossProfitMargin,
		"operating_expense_accounts": operatingExpenseAccounts,
		"total_operating_expense":    totalOperatingExpense,
		"opex_ratio":                 opexRatio,
		"operating_profit":           operatingProfit,
		"other_income_accounts":      otherIncomeAccounts,
		"total_other_income":         totalOtherIncome,
		"other_expense_accounts":     otherExpenseAccounts,
		"total_other_expense":        totalOtherExpense,
		"net_other":                  netOther,
		"earnings_before_tax":        ebt,
		"tax_expense":                taxExpense,
		"net_profit":                 netProfit,
		"net_profit_margin":          netProfitMargin,
		// Legacy compatibility
		"expense_accounts": allExpenseAccounts,
		"total_expense":    totalOperatingExpense + totalOtherExpense,
		// Trends
		"monthly_trends": monthlyTrends,
		"daily_trends":   dailyTrends,
	})
}

// Financial Statements: Balance Sheet (Neraca)
func (h *AccountingHandler) GetBalanceSheet(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	// Termasuk akun header: bila ada transaksi yang terlanjur diposting ke akun header,
	// saldonya tetap harus ikut dihitung agar Aktiva = Pasiva.
	var allAccounts []models.Account
	database.DB.Where("company_id = ?", companyID).Order("code ASC").Find(&allAccounts)

	// Mutasi per akun (jurnal + saldo awal tanpa dobel) — helper yang sama dengan Neraca Saldo
	movMap, initDiff := loadAccountMovements(companyID, viewBranchIDs(c))

	// Saldo per sisi neraca (bukan per saldo normal akun), supaya akun kontra
	// (mis. akumulasi penyusutan, potongan penjualan, prive) mengurangi kelompoknya.
	debitSide := func(acc models.Account) float64 {
		mov := movMap[acc.ID]
		return mov.TotalDebit - mov.TotalCredit
	}
	creditSide := func(acc models.Account) float64 {
		mov := movMap[acc.ID]
		return mov.TotalCredit - mov.TotalDebit
	}
	hasMovement := func(acc models.Account) bool {
		mov := movMap[acc.ID]
		return math.Abs(mov.TotalDebit) > 0.005 || math.Abs(mov.TotalCredit) > 0.005
	}

	type BSAccount struct {
		ID            uuid.UUID `json:"id"`
		Code          string    `json:"code"`
		Name          string    `json:"name"`
		Type          string    `json:"type"`
		NormalBalance string    `json:"normal_balance"`
		Balance       float64   `json:"balance"` // computed balance (bukan cached)
	}

	var assetAccounts, liabilityAccounts, equityAccounts []BSAccount
	var totalAssets, totalLiabilities, totalEquity float64
	var currentYearPL float64 // Laba/Rugi tahun berjalan dari akun REVENUE & EXPENSE

	for _, acc := range allAccounts {
		// Akun header tanpa transaksi langsung cukup dilewati (saldonya ada di akun detail)
		if acc.IsHeader && !hasMovement(acc) {
			continue
		}
		bsAcc := BSAccount{
			ID:            acc.ID,
			Code:          acc.Code,
			Name:          acc.Name,
			Type:          acc.Type,
			NormalBalance: acc.NormalBalance,
		}
		switch acc.Type {
		case "ASSET":
			bsAcc.Balance = debitSide(acc)
			assetAccounts = append(assetAccounts, bsAcc)
			totalAssets += bsAcc.Balance
		case "LIABILITY":
			bsAcc.Balance = creditSide(acc)
			liabilityAccounts = append(liabilityAccounts, bsAcc)
			totalLiabilities += bsAcc.Balance
		case "EQUITY":
			bsAcc.Balance = creditSide(acc)
			equityAccounts = append(equityAccounts, bsAcc)
			totalEquity += bsAcc.Balance
		default:
			// REVENUE, EXPENSE (dan tipe lain di luar neraca) masuk Laba/Rugi Tahun Berjalan
			currentYearPL += creditSide(acc)
		}
	}

	// Saldo awal yang diinput tidak seimbang (debit ≠ kredit) diimbangi ke ekuitas
	// "Ekuitas Saldo Awal" agar neraca tetap seimbang dan selisihnya terlihat.
	if math.Abs(initDiff) > 0.005 {
		equityAccounts = append(equityAccounts, BSAccount{
			Code:          initBalanceEquityCode,
			Name:          initBalanceEquityName,
			Type:          "EQUITY",
			NormalBalance: "CREDIT",
			Balance:       initDiff,
		})
		totalEquity += initDiff
	}

	// Laba Tahun Berjalan ditambahkan ke total ekuitas untuk balance sheet
	totalEquityWithPL := totalEquity + currentYearPL
	totalLiabEquity := totalLiabilities + totalEquityWithPL
	difference := totalAssets - totalLiabEquity

	utils.SendSuccess(c, "Laporan Neraca Keuangan", gin.H{
		"asset_accounts":     assetAccounts,
		"total_assets":       totalAssets,
		"liability_accounts": liabilityAccounts,
		"total_liabilities":  totalLiabilities,
		"equity_accounts":    equityAccounts,
		"total_equity":       totalEquityWithPL,
		"current_year_pl":    currentYearPL,
		"total_liab_equity":  totalLiabEquity,
		"difference":         difference,
		"is_balanced":        math.Abs(difference) < 1.0,
	})
}

// Cash Transactions (Kas Masuk, Kas Keluar, Kas Transfer)
func (h *AccountingHandler) GetCashTransactions(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	trxType := c.Query("type")
	search := c.Query("search")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")

	query := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID)
	if trxType != "" {
		query = query.Where("type = ?", trxType)
	}
	if search != "" {
		s := "%" + search + "%"
		query = query.Where("trx_no ILIKE ? OR description ILIKE ? OR payee_recipient ILIKE ?", s, s, s)
	}
	if startDate != "" {
		query = query.Where("date >= ?", startDate)
	}
	if endDate != "" {
		query = query.Where("date <= ?", endDate+" 23:59:59")
	}

	var trxs []models.CashTransaction
	query.Preload("Account").Preload("OppositeAcc").Preload("TargetAccount").Preload("Items.Account").
		Order("date desc, created_at desc").Find(&trxs)

	utils.SendSuccess(c, "Daftar transaksi kas", trxs)
}

func (h *AccountingHandler) CreateCashTransaction(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	type CashItemReq struct {
		AccountID uuid.UUID `json:"account_id"`
		Notes     string    `json:"notes"`
		Amount    float64   `json:"amount"`
	}

	var req struct {
		TrxNo           string        `json:"trx_no"`
		Type            string        `json:"type" binding:"required"` // IN, OUT, TRANSFER
		Date            time.Time     `json:"date"`
		AccountID       uuid.UUID     `json:"account_id" binding:"required"`
		OppositeAccID   *uuid.UUID    `json:"opposite_acc_id"`
		TargetAccountID *uuid.UUID    `json:"target_account_id"`
		Amount          float64       `json:"amount"`
		PayeeRecipient  string        `json:"payee_recipient"`
		Description     string        `json:"description"`
		Items           []CashItemReq `json:"items"`
		ReplaceID       string        `json:"replace_id"` // ubah transaksi: transaksi lama dibalik dan dicatat ulang atomik
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data transaksi kas tidak valid", err.Error())
		return
	}

	if req.Date.IsZero() {
		req.Date = time.Now()
	}

	// Calculate total amount from items if items exist
	totalAmount := req.Amount
	if len(req.Items) > 0 {
		var sum float64
		for _, it := range req.Items {
			sum += it.Amount
		}
		if sum > 0 {
			totalAmount = sum
		}
	}
	if totalAmount <= 0 {
		utils.SendError(c, http.StatusBadRequest, "Jumlah transaksi harus lebih besar dari 0", nil)
		return
	}

	tx := database.DB.Begin()

	var replaced *models.CashTransaction
	if req.ReplaceID != "" {
		old, status, msg := revertCashTransaction(tx, companyID, req.ReplaceID, true)
		if status != 0 {
			tx.Rollback()
			utils.SendError(c, status, msg, nil)
			return
		}
		replaced = old
		if old.Type != req.Type {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Jenis transaksi kas tidak boleh diubah saat edit", nil)
			return
		}
		if req.TrxNo == "" || req.TrxNo == "Auto" {
			req.TrxNo = old.TrxNo
		}
	}

	// Akun lawan harus sesuai jenis transaksi (pemasukan tidak boleh ke akun beban, pengeluaran tidak boleh ke akun pendapatan).
	if req.Type == "IN" || req.Type == "OUT" {
		var counterIDs []uuid.UUID
		for _, it := range req.Items {
			counterIDs = append(counterIDs, it.AccountID)
		}
		if len(req.Items) == 0 && req.OppositeAccID != nil {
			counterIDs = append(counterIDs, *req.OppositeAccID)
		}
		if msg := validateCashCounterAccounts(tx, companyID, req.Type, counterIDs); msg != "" {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, msg, nil)
			return
		}
	}

	// Validasi Saldo Kas (Standar Akuntansi Indonesia: Saldo Kas/Bank tidak boleh negatif)
	if req.Type == "OUT" || req.Type == "TRANSFER" {
		var srcAcc models.Account
		if err := tx.Where("id = ? AND company_id = ?", req.AccountID, companyID).First(&srcAcc).Error; err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Akun sumber kas/bank tidak ditemukan", err.Error())
			return
		}

		currentBalance := services.GetAccountRealBalance(tx, srcAcc.ID)

		if currentBalance < totalAmount {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Transaksi kas ditolak: Saldo akun %s (%s) tidak mencukupi untuk pengeluaran sebesar Rp %.2f. Saldo saat ini hanya Rp %.2f. Sesuai aturan akuntansi Indonesia, saldo kas tidak boleh negatif/minus.", srcAcc.Name, srcAcc.Code, totalAmount, currentBalance), nil)
			return
		}
	}

	// Generate doc number if Auto or empty
	docNo := req.TrxNo
	tag := "KASI"
	if req.Type == "OUT" {
		tag = "KASO"
	} else if req.Type == "TRANSFER" {
		tag = "KASTR"
	}

	if docNo == "" || docNo == "Auto" {
		docNo = services.GenerateCashTransactionNumber(tx, companyID, tag, req.Date)
	}

	// Nomor jurnal unik per perusahaan (termasuk yang sudah dihapus): saat ubah, jurnal lama tetap tersimpan sebagai riwayat
	journalNo := "JRN-" + docNo
	if req.ReplaceID != "" {
		for rev := 2; ; rev++ {
			var used int64
			tx.Unscoped().Model(&models.Journal{}).Where("company_id = ? AND doc_no = ?", companyID, journalNo).Count(&used)
			if used == 0 {
				break
			}
			journalNo = fmt.Sprintf("JRN-%s-R%d", docNo, rev)
		}
	}

	// Create Journal
	journal := models.Journal{
		CompanyID:   companyID,
		BranchID:    branchID,
		DocNo:       journalNo,
		Date:        req.Date,
		RefType:     "CASH_" + req.Type,
		RefNo:       docNo,
		Description: req.Description,
		Status:      "POSTED",
		TotalDebit:  totalAmount,
		TotalCredit: totalAmount,
		CreatedBy:   userID,
	}
	if err := tx.Create(&journal).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal transaksi kas", err.Error())
		return
	}

	// Create Journal Entries & Mutate Account Balances
	if req.Type == "IN" {
		// Debit Kas/Bank
		tx.Create(&models.JournalEntry{
			JournalID:   journal.ID,
			AccountID:   req.AccountID,
			Debit:       totalAmount,
			Description: req.Description,
		})
		tx.Model(&models.Account{}).Where("id = ?", req.AccountID).Update("balance", gorm.Expr("balance + ?", totalAmount))

		// Credit Items or OppositeAcc
		if len(req.Items) > 0 {
			for _, it := range req.Items {
				desc := it.Notes
				if desc == "" {
					desc = req.Description
				}
				tx.Create(&models.JournalEntry{
					JournalID:   journal.ID,
					AccountID:   it.AccountID,
					Credit:      it.Amount,
					Description: desc,
				})
				tx.Model(&models.Account{}).Where("id = ?", it.AccountID).Update("balance", gorm.Expr("balance + ?", it.Amount))
			}
		} else if req.OppositeAccID != nil {
			tx.Create(&models.JournalEntry{
				JournalID:   journal.ID,
				AccountID:   *req.OppositeAccID,
				Credit:      totalAmount,
				Description: req.Description,
			})
			tx.Model(&models.Account{}).Where("id = ?", *req.OppositeAccID).Update("balance", gorm.Expr("balance + ?", totalAmount))
		}
	} else if req.Type == "OUT" {
		// Debit Items (Beban/Biaya) or OppositeAcc
		if len(req.Items) > 0 {
			for _, it := range req.Items {
				desc := it.Notes
				if desc == "" {
					desc = req.Description
				}
				tx.Create(&models.JournalEntry{
					JournalID:   journal.ID,
					AccountID:   it.AccountID,
					Debit:       it.Amount,
					Description: desc,
				})
				tx.Model(&models.Account{}).Where("id = ?", it.AccountID).Update("balance", gorm.Expr("balance + ?", it.Amount))
			}
		} else if req.OppositeAccID != nil {
			tx.Create(&models.JournalEntry{
				JournalID:   journal.ID,
				AccountID:   *req.OppositeAccID,
				Debit:       totalAmount,
				Description: req.Description,
			})
			tx.Model(&models.Account{}).Where("id = ?", *req.OppositeAccID).Update("balance", gorm.Expr("balance + ?", totalAmount))
		}

		// Credit Kas/Bank
		tx.Create(&models.JournalEntry{
			JournalID:   journal.ID,
			AccountID:   req.AccountID,
			Credit:      totalAmount,
			Description: req.Description,
		})
		tx.Model(&models.Account{}).Where("id = ?", req.AccountID).Update("balance", gorm.Expr("balance - ?", totalAmount))
	} else if req.Type == "TRANSFER" {
		// Debit Kas Tujuan
		if req.TargetAccountID != nil {
			tx.Create(&models.JournalEntry{
				JournalID:   journal.ID,
				AccountID:   *req.TargetAccountID,
				Debit:       totalAmount,
				Description: req.Description,
			})
			tx.Model(&models.Account{}).Where("id = ?", *req.TargetAccountID).Update("balance", gorm.Expr("balance + ?", totalAmount))
		}

		// Credit Kas Sumber
		tx.Create(&models.JournalEntry{
			JournalID:   journal.ID,
			AccountID:   req.AccountID,
			Credit:      totalAmount,
			Description: req.Description,
		})
		tx.Model(&models.Account{}).Where("id = ?", req.AccountID).Update("balance", gorm.Expr("balance - ?", totalAmount))
	}

	cashTrx := models.CashTransaction{
		CompanyID:       companyID,
		BranchID:        branchID,
		TrxNo:           docNo,
		Date:            req.Date,
		Type:            req.Type,
		AccountID:       req.AccountID,
		OppositeAccID:   req.OppositeAccID,
		TargetAccountID: req.TargetAccountID,
		Amount:          totalAmount,
		PayeeRecipient:  req.PayeeRecipient,
		Description:     req.Description,
		JournalID:       &journal.ID,
		CreatedBy:       userID,
	}

	var saveErr error
	if replaced != nil {
		cashTrx.ID = replaced.ID
		cashTrx.CreatedAt = replaced.CreatedAt
		cashTrx.CreatedBy = replaced.CreatedBy
		saveErr = tx.Save(&cashTrx).Error
	} else {
		saveErr = tx.Create(&cashTrx).Error
	}
	if saveErr != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan transaksi kas", saveErr.Error())
		return
	}

	// Save items if any
	if len(req.Items) > 0 {
		for _, it := range req.Items {
			itemRec := models.CashTransactionItem{
				TransactionID: cashTrx.ID,
				AccountID:     it.AccountID,
				Amount:        it.Amount,
				Notes:         it.Notes,
			}
			tx.Create(&itemRec)
		}
	}

	if !commitTx(c, tx) {
		return
	}

	// Reload with relations
	database.DB.Preload("Account").Preload("OppositeAcc").Preload("TargetAccount").Preload("Items.Account").First(&cashTrx, "id = ?", cashTrx.ID)
	utils.SendCreated(c, "Transaksi kas berhasil disimpan", cashTrx)
}

func (h *AccountingHandler) DeleteCashTransaction(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	tx := database.DB.Begin()
	if _, status, msg := revertCashTransaction(tx, companyID, c.Param("id"), false); status != 0 {
		tx.Rollback()
		utils.SendError(c, status, msg, nil)
		return
	}
	if !commitTx(c, tx) {
		return
	}

	utils.SendSuccess(c, "Transaksi kas berhasil dihapus", nil)
}

// revertCashTransaction membalik saldo akun, lalu menghapus transaksi kas beserta jurnal dan rinciannya.
// Dipakai oleh hapus dan ubah (ubah = balik transaksi lama, lalu catat ulang di transaksi database yang sama).
// Hasil status 0 = berhasil. Pemanggil yang me-rollback bila status != 0.
func revertCashTransaction(tx *gorm.DB, companyID uuid.UUID, id string, keepRow bool) (*models.CashTransaction, int, string) {
	var trx models.CashTransaction
	if err := tx.Raw("SELECT * FROM cash_transactions WHERE id = ? AND company_id = ? AND deleted_at IS NULL FOR UPDATE", id, companyID).Scan(&trx).Error; err != nil || trx.ID == uuid.Nil {
		return nil, http.StatusNotFound, "Transaksi kas tidak ditemukan"
	}
	tx.Where("transaction_id = ?", trx.ID).Find(&trx.Items)

	if trx.JournalID != nil {
		var n int64
		tx.Model(&models.FixedAsset{}).Where("acquisition_journal_id = ?", *trx.JournalID).Count(&n)
		if n > 0 {
			return nil, http.StatusBadRequest, "Transaksi ini berasal dari pembelian aset. Ubah atau hapus lewat Daftar Aset"
		}
		var jRef string
		tx.Raw("SELECT COALESCE(ref_type, '') FROM journals WHERE id = ? AND deleted_at IS NULL", *trx.JournalID).Scan(&jRef)
		if jRef != "" && jRef != "CASH_IN" && jRef != "CASH_OUT" && jRef != "CASH_TRANSFER" && jRef != "CASH_TRX" {
			return nil, http.StatusBadRequest, fmt.Sprintf("Transaksi kas ini terhubung ke dokumen lain (%s). Ubah atau hapus lewat menu dokumen asalnya.", jRef)
		}
	}

	// Revert balance (setelah kunci baris & cek RowsAffected di bawah)
	if trx.Type == "IN" {
		tx.Model(&models.Account{}).Where("id = ?", trx.AccountID).Update("balance", gorm.Expr("balance - ?", trx.Amount))
		if len(trx.Items) > 0 {
			for _, it := range trx.Items {
				tx.Model(&models.Account{}).Where("id = ?", it.AccountID).Update("balance", gorm.Expr("balance - ?", it.Amount))
			}
		} else if trx.OppositeAccID != nil {
			tx.Model(&models.Account{}).Where("id = ?", *trx.OppositeAccID).Update("balance", gorm.Expr("balance - ?", trx.Amount))
		}
	} else if trx.Type == "OUT" {
		tx.Model(&models.Account{}).Where("id = ?", trx.AccountID).Update("balance", gorm.Expr("balance + ?", trx.Amount))
		if len(trx.Items) > 0 {
			for _, it := range trx.Items {
				tx.Model(&models.Account{}).Where("id = ?", it.AccountID).Update("balance", gorm.Expr("balance - ?", it.Amount))
			}
		} else if trx.OppositeAccID != nil {
			tx.Model(&models.Account{}).Where("id = ?", *trx.OppositeAccID).Update("balance", gorm.Expr("balance - ?", trx.Amount))
		}
	} else if trx.Type == "TRANSFER" {
		tx.Model(&models.Account{}).Where("id = ?", trx.AccountID).Update("balance", gorm.Expr("balance + ?", trx.Amount))
		if trx.TargetAccountID != nil {
			tx.Model(&models.Account{}).Where("id = ?", *trx.TargetAccountID).Update("balance", gorm.Expr("balance - ?", trx.Amount))
		}
	}

	// Delete items
	tx.Where("transaction_id = ?", trx.ID).Delete(&models.CashTransactionItem{})

	if trx.JournalID != nil {
		tx.Where("journal_id = ?", *trx.JournalID).Delete(&models.JournalEntry{})
		tx.Where("id = ?", *trx.JournalID).Delete(&models.Journal{})
	}
	if keepRow {
		return &trx, 0, ""
	}
	delRes := tx.Delete(&trx)
	if delRes.Error != nil || delRes.RowsAffected == 0 {
		return nil, http.StatusNotFound, "Transaksi kas sudah dihapus sebelumnya"
	}
	return &trx, 0, ""
}

// Deposit Handlers
func (h *AccountingHandler) GetDeposits(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	partyType := c.Query("party_type")
	search := c.Query("search")

	query := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID)
	if partyType != "" {
		query = query.Where("party_type = ?", partyType)
	}
	if search != "" {
		s := "%" + search + "%"
		query = query.Where("doc_no ILIKE ? OR notes ILIKE ?", s, s)
	}

	var deposits []models.DepositRecord
	query.Preload("Supplier").Preload("Customer").Preload("CashAccount").Preload("DepositAcc").Preload("Creator").Preload("Updater").
		Order("date desc, created_at desc").Find(&deposits)

	utils.SendSuccess(c, "Daftar deposit", deposits)
}

func (h *AccountingHandler) CreateDeposit(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	var req models.DepositRecord
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data deposit tidak valid", err.Error())
		return
	}

	if req.Amount <= 0 {
		utils.SendError(c, http.StatusBadRequest, "Nominal deposit harus lebih dari 0", nil)
		return
	}
	req.PartyType = strings.ToUpper(strings.TrimSpace(req.PartyType))
	if req.PartyType != "CUSTOMER" && req.PartyType != "SUPPLIER" {
		utils.SendError(c, http.StatusBadRequest, "Jenis pihak deposit harus CUSTOMER atau SUPPLIER", nil)
		return
	}

	if req.PartyType == "CUSTOMER" && (req.CustomerID == nil || *req.CustomerID == uuid.Nil) {
		utils.SendError(c, http.StatusBadRequest, "Pelanggan wajib dipilih", nil)
		return
	}
	if req.PartyType == "SUPPLIER" && (req.SupplierID == nil || *req.SupplierID == uuid.Nil) {
		utils.SendError(c, http.StatusBadRequest, "Supplier wajib dipilih", nil)
		return
	}
	if req.CashAccountID == req.DepositAccID {
		utils.SendError(c, http.StatusBadRequest, "Akun kas dan akun deposit tidak boleh sama", nil)
		return
	}
	var cashAcc, depAcc models.Account
	if err := database.DB.Where("id = ? AND company_id = ?", req.CashAccountID, companyID).First(&cashAcc).Error; err != nil {
		utils.SendError(c, http.StatusBadRequest, "Akun kas/bank tidak ditemukan", nil)
		return
	}
	if err := database.DB.Where("id = ? AND company_id = ?", req.DepositAccID, companyID).First(&depAcc).Error; err != nil {
		utils.SendError(c, http.StatusBadRequest, "Akun deposit tidak ditemukan", nil)
		return
	}
	if req.PartyType == "SUPPLIER" {
		if bal := services.GetAccountRealBalance(database.DB, cashAcc.ID); bal < req.Amount {
			utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Saldo akun %s (%s) tidak mencukupi untuk deposit sebesar Rp %.2f. Saldo saat ini Rp %.2f.", cashAcc.Name, cashAcc.Code, req.Amount, bal), nil)
			return
		}
	}

	req.CompanyID = companyID
	req.BranchID = branchID
	req.CreatedBy = &userID
	req.UpdatedBy = &userID
	if req.Currency == "" {
		req.Currency = "IDR"
	}
	if req.Date.IsZero() {
		req.Date = time.Now()
	}

	tag := "DPIN"
	if req.PartyType == "SUPPLIER" {
		tag = "DOUT"
	}
	req.DepositType = tag

	tx := database.DB.Begin()
	if req.DocNo == "" || req.DocNo == "Auto" {
		genNo, errNo := services.GenerateDocNumber(tx, companyID, tag)
		if errNo != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor deposit", errNo.Error())
			return
		}
		req.DocNo = genNo
	}

	// Double-entry Journal
	journal := models.Journal{
		CompanyID:   companyID,
		BranchID:    branchID,
		DocNo:       "JRN-" + req.DocNo,
		Date:        req.Date,
		RefType:     "DEPOSIT_" + tag,
		RefNo:       req.DocNo,
		Description: req.Notes,
		Status:      "POSTED",
		TotalDebit:  req.Amount,
		TotalCredit: req.Amount,
		CreatedBy:   userID,
	}
	if err := tx.Create(&journal).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal deposit", err.Error())
		return
	}
	req.JournalID = &journal.ID

	if req.PartyType == "CUSTOMER" {
		// DPIN: Kas bertambah (Debit), Akun Deposit/Titipan bertambah (Credit)
		tx.Create(&models.JournalEntry{
			JournalID:   journal.ID,
			AccountID:   req.CashAccountID,
			Debit:       req.Amount,
			Description: req.Notes,
		})
		tx.Create(&models.JournalEntry{
			JournalID:   journal.ID,
			AccountID:   req.DepositAccID,
			Credit:      req.Amount,
			Description: req.Notes,
		})
		tx.Model(&models.Account{}).Where("id = ?", req.CashAccountID).Update("balance", gorm.Expr("balance + ?", req.Amount))
		tx.Model(&models.Account{}).Where("id = ?", req.DepositAccID).Update("balance", gorm.Expr("balance + ?", req.Amount))
	} else {
		// DOUT: Deposit/Uang Muka Supplier bertambah (Debit), Kas berkurang (Credit)
		tx.Create(&models.JournalEntry{
			JournalID:   journal.ID,
			AccountID:   req.DepositAccID,
			Debit:       req.Amount,
			Description: req.Notes,
		})
		tx.Create(&models.JournalEntry{
			JournalID:   journal.ID,
			AccountID:   req.CashAccountID,
			Credit:      req.Amount,
			Description: req.Notes,
		})
		tx.Model(&models.Account{}).Where("id = ?", req.DepositAccID).Update("balance", gorm.Expr("balance + ?", req.Amount))
		tx.Model(&models.Account{}).Where("id = ?", req.CashAccountID).Update("balance", gorm.Expr("balance - ?", req.Amount))
	}

	if err := tx.Create(&req).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal mencatat deposit", err.Error())
		return
	}

	if !commitTx(c, tx) {
		return
	}

	database.DB.Preload("Supplier").Preload("Customer").Preload("CashAccount").Preload("DepositAcc").Preload("Creator").Preload("Updater").First(&req, "id = ?", req.ID)
	utils.SendCreated(c, "Deposit berhasil dicatat", req)
}

func (h *AccountingHandler) DeleteDeposit(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id := c.Param("id")
	tx := database.DB.Begin()
	var dep models.DepositRecord
	if err := tx.Raw("SELECT * FROM deposit_records WHERE id = ? AND company_id = ? AND deleted_at IS NULL FOR UPDATE", id, companyID).Scan(&dep).Error; err != nil || dep.ID == uuid.Nil {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Deposit tidak ditemukan", nil)
		return
	}

	if dep.PartyType == "CUSTOMER" {
		tx.Model(&models.Account{}).Where("id = ?", dep.CashAccountID).Update("balance", gorm.Expr("balance - ?", dep.Amount))
		tx.Model(&models.Account{}).Where("id = ?", dep.DepositAccID).Update("balance", gorm.Expr("balance - ?", dep.Amount))
	} else {
		tx.Model(&models.Account{}).Where("id = ?", dep.DepositAccID).Update("balance", gorm.Expr("balance - ?", dep.Amount))
		tx.Model(&models.Account{}).Where("id = ?", dep.CashAccountID).Update("balance", gorm.Expr("balance + ?", dep.Amount))
	}

	if dep.JournalID != nil {
		tx.Where("journal_id = ?", *dep.JournalID).Delete(&models.JournalEntry{})
		tx.Where("id = ?", *dep.JournalID).Delete(&models.Journal{})
	}
	delRes := tx.Delete(&dep)
	if delRes.Error != nil || delRes.RowsAffected == 0 {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Deposit sudah dihapus sebelumnya", nil)
		return
	}
	if !commitTx(c, tx) {
		return
	}

	utils.SendSuccess(c, "Deposit berhasil dihapus", nil)
}

// Account Settings
func (h *AccountingHandler) GetAccountSettings(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var settings []models.AccountSetting
	database.DB.Where("company_id = ?", companyID).Preload("Account").Find(&settings)
	utils.SendSuccess(c, "Pengaturan perkiraan akun", settings)
}

func (h *AccountingHandler) UpdateAccountSetting(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req models.AccountSetting
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data setting tidak valid", err.Error())
		return
	}
	req.CompanyID = companyID
	database.DB.Where("company_id = ? AND key = ?", companyID, req.Key).Assign(req).FirstOrCreate(&req)
	utils.SendSuccess(c, "Setting perkiraan akun berhasil disimpan", req)
}

func (h *AccountingHandler) BatchUpdateAccountSettings(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	type SettingReq struct {
		Key         string `json:"key"`
		AccountID   string `json:"account_id"`
		Description string `json:"description"`
	}
	var req []SettingReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data setting tidak valid", err.Error())
		return
	}

	tx := database.DB.Begin()
	for _, item := range req {
		if item.Key == "" || item.AccountID == "" {
			continue
		}
		accID, err := uuid.Parse(item.AccountID)
		if err != nil {
			continue
		}

		var setting models.AccountSetting
		if err := tx.Where("company_id = ? AND key = ?", companyID, item.Key).First(&setting).Error; err != nil {
			setting = models.AccountSetting{
				CompanyID:   companyID,
				Key:         item.Key,
				AccountID:   accID,
				Description: item.Description,
			}
			tx.Create(&setting)
		} else {
			setting.AccountID = accID
			if item.Description != "" {
				setting.Description = item.Description
			}
			tx.Save(&setting)
		}
	}
	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Semua setting perkiraan akun berhasil disimpan", nil)
}

// Audit Notes (Catatan Transaksi)
func (h *AccountingHandler) GetAuditNotes(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")

	var count int64
	database.DB.Model(&models.AuditNote{}).Where("company_id = ?", companyID).Count(&count)
	if count == 0 {
		defaultPresets := []struct {
			Code string
			Name string
		}{
			{"1027", "Biaya Promosi"},
			{"1026", "Pemindahan dari Bank ke Kas Kecil"},
			{"1025", "Pembelian Barang Dagangan + PPN"},
			{"1024", "Saldo Awal"},
			{"1023", "Pendapatan Jasa"},
			{"1022", "Biaya Gaji Pegawai"},
			{"1021", "Biaya Iklan"},
			{"1020", "Biaya Sewa Kendaraan Kredit"},
			{"1019", "Biaya Sewa Kendaraan Tunai"},
			{"1018", "Biaya Gaji Harian"},
			{"1017", "Biaya Listrik, Air, Telp"},
			{"1016", "Retur Penjualan Kredit"},
			{"1015", "Retur Pembelian Tunai"},
			{"1014", "Pembayaran Piutang"},
			{"1013", "Penjualan Barang Dagangan Kredit"},
			{"1012", "Penjualan Barang Dagangan Tunai"},
			{"1011", "Pembelian Barang Dagangan Kredit"},
			{"1010", "Pembelian Barang Dagangan Tunai"},
			{"1009", "Penyusutan Kendaraan"},
			{"1008", "Penyusutan Peralatan Kantor"},
			{"1007", "Pembelian Kendaraan dengan DP"},
			{"1006", "Pembelian Kendaraan Tunai"},
			{"1005", "Pembelian Gedung Tunai"},
			{"1004", "Pembelian Tanah Tunai"},
			{"1003", "Pembayaran Hutang Pembelian"},
			{"1002", "Pembelian Peralatan Kantor Kredit"},
			{"1001", "Pembelian Peralatan Kantor Tunai"},
			{"1000", "Setoran Modal"},
		}
		var uID *uuid.UUID
		if val, exists := c.Get("user_id"); exists {
			if id, ok := val.(uuid.UUID); ok {
				uID = &id
			}
		}
		for _, p := range defaultPresets {
			an := models.AuditNote{
				CompanyID: companyID,
				UserID:    uID,
				Code:      p.Code,
				Name:      p.Name,
				Date:      time.Now(),
			}
			database.DB.Create(&an)
		}
	}

	query := database.DB.Where("company_id = ?", companyID)
	if search != "" {
		s := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ?", s, s)
	}

	var notes []models.AuditNote
	query.Preload("Items.Account").Order("code desc").Find(&notes)
	utils.SendSuccess(c, "Daftar catatan audit transaksi", notes)
}

func (h *AccountingHandler) CreateAuditNote(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	type CreateReq struct {
		Code  string                 `json:"code"`
		Name  string                 `json:"name"`
		Items []models.AuditNoteItem `json:"items"`
	}
	var req CreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data catatan tidak valid", err.Error())
		return
	}

	tx := database.DB.Begin()
	if req.Code == "" {
		var count int64
		tx.Model(&models.AuditNote{}).Where("company_id = ?", companyID).Count(&count)
		req.Code = fmt.Sprintf("%d", 1000+count)
	}

	note := models.AuditNote{
		CompanyID: companyID,
		UserID:    &userID,
		Code:      req.Code,
		Name:      req.Name,
		Date:      time.Now(),
	}
	if err := tx.Create(&note).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat catatan transaksi", err.Error())
		return
	}

	for _, it := range req.Items {
		if it.AccountID != uuid.Nil {
			it.AuditNoteID = note.ID
			tx.Create(&it)
		}
	}
	if !commitTx(c, tx) {
		return
	}

	database.DB.Preload("Items.Account").First(&note, note.ID)
	utils.SendCreated(c, "Catatan transaksi berhasil dibuat", note)
}

func (h *AccountingHandler) UpdateAuditNote(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID catatan tidak valid", err.Error())
		return
	}

	var existing models.AuditNote
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&existing).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Catatan transaksi tidak ditemukan", err.Error())
		return
	}

	type NoteReq struct {
		Name  string                 `json:"name"`
		Code  string                 `json:"code"`
		Items []models.AuditNoteItem `json:"items"`
	}
	var req NoteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}

	tx := database.DB.Begin()
	if req.Name != "" {
		existing.Name = req.Name
	}
	if req.Code != "" {
		existing.Code = req.Code
	}
	tx.Save(&existing)

	tx.Where("audit_note_id = ?", existing.ID).Delete(&models.AuditNoteItem{})
	for _, it := range req.Items {
		if it.AccountID != uuid.Nil {
			it.AuditNoteID = existing.ID
			tx.Create(&it)
		}
	}
	if !commitTx(c, tx) {
		return
	}

	database.DB.Preload("Items.Account").First(&existing, existing.ID)
	utils.SendSuccess(c, "Catatan transaksi berhasil diperbarui", existing)
}

func (h *AccountingHandler) DeleteAuditNote(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).Delete(&models.AuditNote{}).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus catatan transaksi", err.Error())
		return
	}
	utils.SendSuccess(c, "Catatan transaksi berhasil dihapus", nil)
}

// GetDepositBalances
func (h *AccountingHandler) GetDepositBalances(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	partyType := c.Query("party_type")

	type DepositSummary struct {
		PartyType    string    `json:"party_type"`
		PartyID      uuid.UUID `json:"party_id"`
		PartyCode    string    `json:"party_code"`
		PartyName    string    `json:"party_name"`
		TotalDeposit float64   `json:"total_deposit"`
		TotalUsed    float64   `json:"total_used"`
		Balance      float64   `json:"balance"`
	}

	var summaries []DepositSummary

	if partyType == "" || partyType == "SUPPLIER" {
		var suppliers []models.Supplier
		database.DB.Where("company_id = ?", companyID).Find(&suppliers)
		for _, s := range suppliers {
			var totalDep float64
			database.DB.Model(&models.DepositRecord{}).
				Where("company_id = ? AND supplier_id = ?", companyID, s.ID).
				Select("COALESCE(SUM(amount), 0)").Scan(&totalDep)
			if totalDep > 0 {
				summaries = append(summaries, DepositSummary{
					PartyType:    "SUPPLIER",
					PartyID:      s.ID,
					PartyCode:    s.Code,
					PartyName:    s.Name,
					TotalDeposit: totalDep,
					TotalUsed:    0,
					Balance:      totalDep,
				})
			}
		}
	}

	if partyType == "" || partyType == "CUSTOMER" {
		var customers []models.Customer
		database.DB.Where("company_id = ?", companyID).Find(&customers)
		for _, cust := range customers {
			var totalDep float64
			database.DB.Model(&models.DepositRecord{}).
				Where("company_id = ? AND customer_id = ?", companyID, cust.ID).
				Select("COALESCE(SUM(amount), 0)").Scan(&totalDep)
			if totalDep > 0 {
				summaries = append(summaries, DepositSummary{
					PartyType:    "CUSTOMER",
					PartyID:      cust.ID,
					PartyCode:    cust.Code,
					PartyName:    cust.Name,
					TotalDeposit: totalDep,
					TotalUsed:    0,
					Balance:      totalDep,
				})
			}
		}
	}

	utils.SendSuccess(c, "Ringkasan saldo deposit", summaries)
}

// Initial Balance Handlers (Saldo Awal Perkiraan, Saldo Awal Hutang, Saldo Awal Piutang)
func (h *AccountingHandler) GetInitialBalances(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	entryType := c.Query("type")

	query := database.DB.Where("company_id = ?", companyID)
	if entryType != "" {
		query = query.Where("type = ?", entryType)
	}

	var entries []models.InitialBalanceEntry
	query.Preload("Account").Preload("Supplier").Preload("Customer").Order("created_at desc").Find(&entries)
	fillOpeningPaid(entries)
	utils.SendSuccess(c, "Daftar saldo awal", entries)
}

func (h *AccountingHandler) CreateInitialBalance(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)

	var entry models.InitialBalanceEntry
	if err := c.ShouldBindJSON(&entry); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data saldo awal tidak valid", err.Error())
		return
	}

	entry.CompanyID = companyID
	entry.BranchID = branchID
	if entry.Type == openingPayable || entry.Type == openingReceivable {
		tx := database.DB.Begin()
		if err := createOpeningDebt(tx, &entry, c.MustGet("user_id").(uuid.UUID)); err != nil {
			tx.Rollback()
			sendAssetErr(c, "Gagal menyimpan saldo awal", err)
			return
		}
		if !commitTx(c, tx) {
			return
		}
		utils.SendCreated(c, "Saldo awal berhasil disimpan", entry)
		return
	}
	if entry.Date.IsZero() {
		entry.Date = time.Now()
	}

	if err := database.DB.Create(&entry).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan saldo awal", err.Error())
		return
	}

	if entry.Type == "ACCOUNT" && entry.AccountID != nil {
		netBal := entry.Debit - entry.Credit
		database.DB.Model(&models.Account{}).Where("id = ?", *entry.AccountID).Update("balance", netBal)
		_ = dropOpeningAccountsJournal(database.DB, companyID)
	}

	utils.SendCreated(c, "Saldo awal berhasil disimpan", entry)
}

func (h *AccountingHandler) BatchSaveAccountInitialBalances(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)

	type AccountBalItem struct {
		AccountID string  `json:"account_id"`
		Debit     float64 `json:"debit"`
		Credit    float64 `json:"credit"`
	}

	var req []AccountBalItem
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data akun saldo awal tidak valid", err.Error())
		return
	}

	tx := database.DB.Begin()
	for _, item := range req {
		accID, err := uuid.Parse(item.AccountID)
		if err != nil {
			continue
		}

		var acc models.Account
		if err := tx.Where("id = ? AND company_id = ?", accID, companyID).First(&acc).Error; err != nil {
			continue
		}

		netBal := item.Debit - item.Credit
		if acc.NormalBalance == "CREDIT" {
			netBal = item.Credit - item.Debit
		}
		tx.Model(&acc).Update("balance", netBal)

		var existing models.InitialBalanceEntry
		if err := tx.Where("company_id = ? AND account_id = ? AND type = 'ACCOUNT'", companyID, accID).First(&existing).Error; err == nil {
			tx.Model(&existing).Updates(map[string]interface{}{
				"debit":  item.Debit,
				"credit": item.Credit,
				"amount": item.Debit + item.Credit,
			})
		} else {
			tx.Create(&models.InitialBalanceEntry{
				CompanyID: companyID,
				BranchID:  branchID,
				Type:      "ACCOUNT",
				AccountID: &accID,
				Date:      time.Now(),
				Debit:     item.Debit,
				Credit:    item.Credit,
				Amount:    item.Debit + item.Credit,
				Notes:     "Saldo Awal Akun Perkiraan",
			})
		}
	}
	// Bukukan sebagai satu jurnal pembuka; ditolak bila total debit tidak sama dengan total kredit
	if err := rebuildOpeningAccountsJournal(tx, companyID, branchID, c.MustGet("user_id").(uuid.UUID)); err != nil {
		tx.Rollback()
		if de, ok := err.(docErr); ok {
			utils.SendError(c, http.StatusBadRequest, string(de), nil)
		} else {
			utils.SendError(c, http.StatusInternalServerError, "Gagal membukukan jurnal saldo awal", err.Error())
		}
		return
	}
	if !commitTx(c, tx) {
		return
	}

	utils.SendSuccess(c, "Seluruh saldo awal akun berhasil diperbarui", nil)
}

func (h *AccountingHandler) DeleteInitialBalance(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var entry models.InitialBalanceEntry
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&entry).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Saldo awal tidak ditemukan", nil)
		return
	}
	if entry.Type == openingPayable || entry.Type == openingReceivable {
		tx := database.DB.Begin()
		if err := deleteOpeningDebt(tx, &entry); err != nil {
			tx.Rollback()
			sendAssetErr(c, "Gagal menghapus saldo awal", err)
			return
		}
		if !commitTx(c, tx) {
			return
		}
	} else if err := database.DB.Delete(&entry).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus saldo awal", err.Error())
		return
	}
	if entry.Type == "ACCOUNT" {
		_ = dropOpeningAccountsJournal(database.DB, companyID)
	}
	utils.SendSuccess(c, "Saldo awal berhasil dihapus", nil)
}

// accountFieldError memeriksa isian akun COA: kode, nama, tipe, dan saldo normal.
func accountFieldError(code, name, typ, normal string, needCode bool) string {
	if needCode && code == "" {
		return "Kode akun wajib diisi"
	}
	if name == "" {
		return "Nama akun wajib diisi"
	}
	switch typ {
	case "ASSET", "LIABILITY", "EQUITY", "REVENUE", "EXPENSE":
	default:
		return "Tipe akun harus ASSET, LIABILITY, EQUITY, REVENUE, atau EXPENSE"
	}
	if normal != "" && normal != "DEBIT" && normal != "CREDIT" {
		return "Saldo normal harus DEBIT atau CREDIT"
	}
	return ""
}
