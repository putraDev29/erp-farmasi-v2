package handlers

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/middleware"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Unit usaha = perusahaan dengan jenis PBF atau APOTEK. Data tiap unit terpisah lewat company_id.
//
//   - Owner      : boleh pindah unit (PBF <-> Apotek) & cabang, serta melihat "Semua Cabang".
//   - User biasa : terkunci di unit & cabang miliknya (company_id / branch_id di data user).

type UnitBranch struct {
	ID           uuid.UUID `json:"id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	IsHeadOffice bool      `json:"is_head_office"`
}

type UnitContext struct {
	ID           uuid.UUID    `json:"id"`
	Code         string       `json:"code"`
	Name         string       `json:"name"`
	BusinessType string       `json:"business_type"`
	Branches     []UnitBranch `json:"branches"`
}

// accessibleUnits: owner = semua unit & cabang aktif; user biasa = unit & cabang miliknya saja.
func accessibleUnits(user *models.User) []UnitContext {
	var companies []models.Company
	q := database.DB.Where("is_active = ?", true)
	if !user.IsOwner {
		q = q.Where("id = ?", user.CompanyID)
	}
	q.Order("business_type DESC, name ASC").Find(&companies)

	var out []UnitContext
	for _, comp := range companies {
		var branches []models.Branch
		bq := database.DB.Where("company_id = ? AND is_active = ?", comp.ID, true)
		if !user.IsOwner {
			bq = bq.Where("id = ?", user.BranchID)
		}
		bq.Order("is_head_office DESC, name ASC").Find(&branches)
		u := UnitContext{ID: comp.ID, Code: comp.Code, Name: comp.Name, BusinessType: comp.BusinessType}
		for _, b := range branches {
			u.Branches = append(u.Branches, UnitBranch{ID: b.ID, Code: b.Code, Name: b.Name, IsHeadOffice: b.IsHeadOffice})
		}
		if len(u.Branches) > 0 {
			out = append(out, u)
		}
	}
	return out
}

func currentUser(c *gin.Context) (*models.User, bool) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var user models.User
	if err := database.DB.Preload("Roles").First(&user, "id = ?", userID).Error; err != nil {
		utils.SendError(c, http.StatusUnauthorized, "Pengguna tidak ditemukan", nil)
		return nil, false
	}
	return &user, true
}

func requireOwner(c *gin.Context) bool {
	if !isOwnerCtx(c) {
		utils.SendError(c, http.StatusForbidden, "Hanya Owner yang dapat melakukan aksi ini", nil)
		return false
	}
	return true
}

// GetUnits: daftar unit & cabang yang boleh dibuka user.
func (h *AuthHandler) GetUnits(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	utils.SendSuccess(c, "Daftar unit usaha", gin.H{
		"units":             accessibleUnits(user),
		"active_company_id": c.MustGet("company_id"),
		"active_branch_id":  c.MustGet("branch_id"),
		"is_owner":          user.IsOwner,
	})
}

// SwitchUnit: Owner pindah unit / cabang aktif. Mengembalikan token baru.
func (h *AuthHandler) SwitchUnit(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	if !user.IsOwner {
		utils.SendError(c, http.StatusForbidden, "Hanya Owner yang dapat berpindah unit / cabang", nil)
		return
	}
	var req struct {
		CompanyID uuid.UUID `json:"company_id" binding:"required"`
		BranchID  uuid.UUID `json:"branch_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Pilih unit usaha", err.Error())
		return
	}
	var company models.Company
	if err := database.DB.First(&company, "id = ? AND is_active = ?", req.CompanyID, true).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Unit usaha tidak ditemukan", nil)
		return
	}
	var branch models.Branch
	bq := database.DB.Where("company_id = ? AND is_active = ?", company.ID, true)
	if req.BranchID != uuid.Nil {
		bq = bq.Where("id = ?", req.BranchID)
	}
	if err := bq.Order("is_head_office DESC, name ASC").First(&branch).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Cabang tidak ditemukan di unit ini", nil)
		return
	}

	var roleNames []string
	for _, r := range user.Roles {
		roleNames = append(roleNames, r.Name)
	}
	// Sesi login tetap sama (bisa dicabut Superadmin); hanya unit aktif yang berganti
	sid, _ := c.Get("session_id")
	sidVal, _ := sid.(uuid.UUID)
	database.DB.Model(&models.UserSession{}).Where("id = ?", sidVal).Update("company_id", company.ID)
	token, err := utils.GenerateToken(user.ID, company.ID, branch.ID, user.Username, user.Email, roleNames, h.cfg.JWTSecret, h.cfg.JWTExpirationHours, sidVal.String(), c.GetString("client"))
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat sesi", err.Error())
		return
	}
	if c.GetString("client") != "mobile" {
		middleware.SetSessionCookie(c, token, time.Now().Add(time.Duration(h.cfg.JWTExpirationHours)*time.Hour))
		token = ""
	}
	utils.SendSuccess(c, "Unit aktif: "+company.Name+" — "+branch.Name, gin.H{
		"token": token,
		"user": gin.H{
			"id":         user.ID,
			"username":   user.Username,
			"full_name":  user.FullName,
			"email":      user.Email,
			"phone":      user.Phone,
			"roles":      roleNames,
			"company_id": company.ID,
			"branch_id":  branch.ID,
			"company":    company,
			"branch":     branch,
			"is_owner":   user.IsOwner,
		},
	})
}

// GetAllCompanies: semua unit usaha beserta cabangnya (khusus Owner).
func (h *CompanyHandler) GetAllCompanies(c *gin.Context) {
	if !requireOwner(c) {
		return
	}
	var companies []models.Company
	database.DB.Preload("Branches", func(db *gorm.DB) *gorm.DB { return db.Order("is_head_office DESC, name ASC") }).
		Order("business_type DESC, name ASC").Find(&companies)
	markTransactions(companies)
	utils.SendSuccess(c, "Daftar unit usaha", companies)
}

// CreateCompany: unit usaha baru (PBF / APOTEK) + cabang pusat + gudang utama + bagan akun standar.
func (h *CompanyHandler) CreateCompany(c *gin.Context) {
	if !requireOwner(c) {
		return
	}
	var req struct {
		Code         string `json:"code"`
		Name         string `json:"name"`
		BusinessType string `json:"business_type"`
		TaxNumber    string `json:"tax_number"`
		Address      string `json:"address"`
		Phone        string `json:"phone"`
		Email        string `json:"email"`
		BranchCode   string `json:"branch_code"`
		BranchName   string `json:"branch_name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data unit usaha tidak valid", err.Error())
		return
	}
	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	req.Name = strings.TrimSpace(req.Name)
	req.BusinessType = normalizeBusinessType(req.BusinessType)
	if req.Code == "" || req.Name == "" {
		utils.SendError(c, http.StatusBadRequest, "Kode dan nama unit usaha wajib diisi", nil)
		return
	}
	var n int64
	database.DB.Model(&models.Company{}).Where("UPPER(code) = ?", req.Code).Count(&n)
	if n > 0 {
		utils.SendError(c, http.StatusConflict, "Kode unit usaha \""+req.Code+"\" sudah dipakai", nil)
		return
	}
	if strings.TrimSpace(req.BranchName) == "" {
		req.BranchName = "Pusat"
	}
	if strings.TrimSpace(req.BranchCode) == "" {
		req.BranchCode = req.Code + "-01"
	}

	tx := database.DB.Begin()
	company := models.Company{
		Code: req.Code, Name: req.Name, BusinessType: req.BusinessType, TaxNumber: req.TaxNumber,
		Address: req.Address, Phone: req.Phone, Email: req.Email, Currency: "IDR", IsActive: true,
	}
	if err := tx.Create(&company).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat unit usaha", err.Error())
		return
	}
	branch := models.Branch{CompanyID: company.ID, Code: strings.ToUpper(strings.TrimSpace(req.BranchCode)), Name: req.BranchName,
		Address: req.Address, Phone: req.Phone, IsHeadOffice: true, IsActive: true}
	if err := tx.Create(&branch).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat cabang pusat", err.Error())
		return
	}
	if err := tx.Create(defaultWarehouse(branch, company.BusinessType)).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat gudang utama", err.Error())
		return
	}
	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan unit usaha", err.Error())
		return
	}
	database.SeedChartOfAccounts(database.DB, company.ID)

	database.DB.Preload("Branches").First(&company, "id = ?", company.ID)
	utils.SendCreated(c, "Unit usaha berhasil dibuat", company)
}

func normalizeBusinessType(s string) string {
	if strings.ToUpper(strings.TrimSpace(s)) == "APOTEK" {
		return "APOTEK"
	}
	return "PBF"
}

// defaultWarehouse: gudang utama untuk cabang baru.
func defaultWarehouse(branch models.Branch, businessType string) *models.Warehouse {
	wh := &models.Warehouse{BranchID: branch.ID, Code: branch.Code + "-GU", Name: "Gudang " + branch.Name,
		Function: "Utama", Address: branch.Address, Phone: branch.Phone, IsActive: true}
	if businessType == "APOTEK" {
		wh.Type = "PHARMACY"
	}
	return wh
}

// Tabel transaksi: unit / cabang yang sudah punya baris di sini tidak boleh dihapus,
// dan kode serta jenis unitnya dikunci (data lain seperti nama, alamat, izin tetap bisa diubah).
var transactionTables = []struct{ Table, Label string }{
	{"sales", "penjualan"}, {"sales_orders", "pesanan penjualan"}, {"sales_returns", "retur penjualan"},
	{"sales_deliveries", "pengiriman"}, {"customer_payments", "pembayaran piutang"},
	{"sales_commission_payments", "pembayaran insentif sales"}, {"purchases", "pembelian"},
	{"purchase_orders", "pesanan pembelian"}, {"purchase_returns", "retur pembelian"},
	{"supplier_payments", "pembayaran hutang"}, {"journals", "jurnal"}, {"cash_transactions", "kas & bank"},
	{"deposit_records", "deposit"}, {"stock_movements", "mutasi stok"}, {"stock_opnames", "stok opname"},
	{"item_entries", "barang masuk"}, {"item_exits", "barang keluar"}, {"item_transfer_orders", "permintaan transfer"},
	{"warehouse_transfers", "transfer gudang"}, {"initial_stock_entries", "saldo awal stok"},
	{"initial_balance_entries", "saldo awal"}, {"assembly_orders", "perakitan"}, {"fixed_assets", "aset tetap"},
}

var (
	txColsOnce sync.Once
	txHasCol   map[string]bool // "tabel.kolom" yang ada di database
)

func txTableHas(table, column string) bool {
	txColsOnce.Do(func() {
		txHasCol = map[string]bool{}
		var rows []struct{ TableName, ColumnName string }
		database.DB.Raw("SELECT table_name, column_name FROM information_schema.columns WHERE table_schema = 'public' AND column_name IN ('company_id', 'branch_id')").Scan(&rows)
		for _, r := range rows {
			txHasCol[r.TableName+"."+r.ColumnName] = true
		}
	})
	return txHasCol[table+"."+column]
}

// transactionsOf: jenis transaksi yang sudah tercatat untuk company_id / branch_id tertentu.
func transactionsOf(column string, id uuid.UUID) []string {
	var found []string
	for _, t := range transactionTables {
		if !txTableHas(t.Table, column) {
			continue
		}
		var exists bool
		database.DB.Raw("SELECT EXISTS (SELECT 1 FROM "+t.Table+" WHERE "+column+" = ?)", id).Scan(&exists)
		if exists {
			found = append(found, t.Label)
		}
	}
	return found
}

// markTransactions: isi penanda has_transactions untuk tampilan (kunci kode / tombol hapus).
func markTransactions(companies []models.Company) {
	for i := range companies {
		companies[i].HasTransactions = len(transactionsOf("company_id", companies[i].ID)) > 0
		for j := range companies[i].Branches {
			companies[i].Branches[j].HasTransactions = len(transactionsOf("branch_id", companies[i].Branches[j].ID)) > 0
		}
	}
}

// DeleteBranch: cabang tanpa transaksi boleh dihapus (beserta gudangnya).
func (h *CompanyHandler) DeleteBranch(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var branch models.Branch
	bq := database.DB.Where("id = ?", id)
	if !isOwnerCtx(c) {
		bq = bq.Where("company_id = ?", c.MustGet("company_id"))
	}
	if err := bq.First(&branch).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Cabang tidak ditemukan", nil)
		return
	}
	if id == c.MustGet("branch_id").(uuid.UUID) {
		utils.SendError(c, http.StatusBadRequest, "Cabang yang sedang dibuka tidak dapat dihapus", nil)
		return
	}
	var siblings int64
	database.DB.Model(&models.Branch{}).Where("company_id = ? AND id <> ?", branch.CompanyID, id).Count(&siblings)
	if siblings == 0 {
		utils.SendError(c, http.StatusBadRequest, "Unit usaha minimal harus memiliki satu cabang", nil)
		return
	}
	if tx := transactionsOf("branch_id", id); len(tx) > 0 {
		utils.SendError(c, http.StatusConflict, "Cabang sudah memiliki transaksi ("+strings.Join(tx, ", ")+") sehingga tidak dapat dihapus. Nonaktifkan saja bila tidak dipakai lagi.", nil)
		return
	}
	var whIDs []uuid.UUID
	database.DB.Model(&models.Warehouse{}).Where("branch_id = ?", id).Pluck("id", &whIDs)
	if len(whIDs) > 0 {
		var moves int64
		database.DB.Model(&models.StockMovement{}).Where("warehouse_id IN ?", whIDs).Count(&moves)
		if moves > 0 {
			utils.SendError(c, http.StatusConflict, "Gudang cabang sudah memiliki mutasi stok sehingga cabang tidak dapat dihapus. Nonaktifkan saja.", nil)
			return
		}
	}
	var users []string
	database.DB.Model(&models.User{}).Where("branch_id = ?", id).Pluck("username", &users)
	if len(users) > 0 {
		utils.SendError(c, http.StatusConflict, "Cabang masih menjadi cabang utama user: "+strings.Join(users, ", ")+". Pindahkan user tersebut ke cabang lain dulu.", nil)
		return
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if len(whIDs) > 0 {
			for _, q := range []string{
				"DELETE FROM warehouse_accesses WHERE warehouse_id IN ?",
				"DELETE FROM stock_balances WHERE warehouse_id IN ?",
				"DELETE FROM product_batches WHERE warehouse_id IN ?",
				"DELETE FROM warehouses WHERE id IN ?",
			} {
				if err := tx.Exec(q, whIDs).Error; err != nil {
					return err
				}
			}
		}
		if err := tx.Exec("DELETE FROM branch_accesses WHERE branch_id = ?", id).Error; err != nil {
			return err
		}
		return tx.Exec("DELETE FROM branches WHERE id = ?", id).Error
	})
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus cabang", err.Error())
		return
	}
	utils.SendSuccess(c, "Cabang "+branch.Name+" berhasil dihapus", nil)
}

// DeleteCompany: unit tanpa transaksi boleh dihapus beserta seluruh data masternya
// (item, pelanggan, supplier, akun, cabang, gudang, user unit tersebut).
func (h *CompanyHandler) DeleteCompany(c *gin.Context) {
	if !requireOwner(c) {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	if id == c.MustGet("company_id").(uuid.UUID) {
		utils.SendError(c, http.StatusBadRequest, "Unit yang sedang dibuka tidak dapat dihapus. Pindah ke unit lain dulu.", nil)
		return
	}
	var company models.Company
	if err := database.DB.First(&company, "id = ?", id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Unit usaha tidak ditemukan", nil)
		return
	}
	if tx := transactionsOf("company_id", id); len(tx) > 0 {
		utils.SendError(c, http.StatusConflict, "Unit sudah memiliki transaksi ("+strings.Join(tx, ", ")+") sehingga tidak dapat dihapus. Nonaktifkan saja bila tidak dipakai lagi.", nil)
		return
	}
	var owners []string
	database.DB.Model(&models.User{}).Where("company_id = ? AND is_owner = ?", id, true).Pluck("username", &owners)
	if len(owners) > 0 {
		utils.SendError(c, http.StatusConflict, "Unit ini adalah unit asal Owner: "+strings.Join(owners, ", ")+". Pindahkan user tersebut dulu.", nil)
		return
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		branches := "(SELECT id FROM branches WHERE company_id = @id)"
		warehouses := "(SELECT id FROM warehouses WHERE branch_id IN " + branches + ")"
		products := "(SELECT id FROM products WHERE company_id = @id)"
		users := "(SELECT id FROM users WHERE company_id = @id)"
		stmts := []string{
			"DELETE FROM unit_conversions WHERE product_id IN " + products,
			"DELETE FROM product_prices WHERE product_id IN " + products,
			"DELETE FROM product_images WHERE product_id IN " + products,
			"DELETE FROM item_discounts WHERE product_id IN " + products,
			"DELETE FROM stock_balances WHERE warehouse_id IN " + warehouses + " OR product_id IN " + products,
			"DELETE FROM warehouse_accesses WHERE warehouse_id IN " + warehouses + " OR user_id IN " + users,
			"DELETE FROM branch_accesses WHERE branch_id IN " + branches + " OR user_id IN " + users,
			"DELETE FROM user_roles WHERE user_id IN " + users,
			"DELETE FROM warehouses WHERE branch_id IN " + branches,
		}
		for _, q := range stmts {
			if err := tx.Exec(q, map[string]interface{}{"id": id}).Error; err != nil {
				return err
			}
		}
		var tables []string
		tx.Raw("SELECT c.table_name FROM information_schema.columns c JOIN information_schema.tables t ON t.table_name = c.table_name AND t.table_schema = c.table_schema WHERE c.table_schema = 'public' AND c.column_name = 'company_id' AND t.table_type = 'BASE TABLE' AND c.table_name NOT IN ('companies', 'branches', 'users')").Scan(&tables)
		// Urutan hapus mengikuti foreign key: ulangi tabel yang masih direferensikan tabel lain.
		pending := tables
		for pass := 0; len(pending) > 0; pass++ {
			var retry []string
			var lastErr error
			for _, t := range pending {
				tx.SavePoint("del_" + t)
				if err := tx.Exec("DELETE FROM "+t+" WHERE company_id = ?", id).Error; err != nil {
					tx.RollbackTo("del_" + t)
					retry = append(retry, t)
					lastErr = err
				}
			}
			if len(retry) == len(pending) || pass > len(tables) {
				return lastErr
			}
			pending = retry
		}
		for _, q := range []string{"DELETE FROM users WHERE company_id = ?", "DELETE FROM branches WHERE company_id = ?", "DELETE FROM companies WHERE id = ?"} {
			if err := tx.Exec(q, id).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus unit usaha", err.Error())
		return
	}
	utils.SendSuccess(c, "Unit usaha "+company.Name+" beserta data masternya berhasil dihapus", nil)
}

// SeedDrugMaster: isi master obat contoh (golongan, satuan kemasan, harga) ke satu unit usaha.
// Owner untuk unit mana pun; user biasa hanya untuk unit aktifnya. Item yang kodenya sudah ada dilewati.
func (h *CompanyHandler) SeedDrugMaster(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	if id != c.MustGet("company_id").(uuid.UUID) && !requireOwner(c) {
		return
	}
	var company models.Company
	if err := database.DB.First(&company, "id = ?", id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Unit usaha tidak ditemukan", nil)
		return
	}
	n, err := database.SeedDrugMaster(database.DB, id)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengisi master obat", err.Error())
		return
	}
	msg := "Master obat contoh ditambahkan ke " + company.Name
	if n == 0 {
		msg = "Semua item contoh sudah ada di " + company.Name
	}
	utils.SendSuccess(c, msg, gin.H{"created": n})
}
