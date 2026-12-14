package database

import (
	"fmt"
	"log"
	"strings"
	"time"

	"farmasi/backend/config"
	"farmasi/backend/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

func ConnectDB(cfg *config.Config) (*gorm.DB, error) {
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=Asia/Jakarta",
		cfg.DBHost,
		cfg.DBUser,
		cfg.DBPassword,
		cfg.DBName,
		cfg.DBPort,
		cfg.DBSSLMode,
	)

	gormLogger := logger.Default.LogMode(logger.Warn)
	if cfg.Env == "development" {
		gormLogger = logger.Default.LogMode(logger.Info)
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: gormLogger,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get sql.DB instance: %w", err)
	}

	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(50)
	sqlDB.SetConnMaxLifetime(time.Hour)

	DB = db
	log.Println("[Database] Connected successfully to PostgreSQL")
	return DB, nil
}

func MigrateDB(db *gorm.DB) error {
	log.Println("[Database] Running auto-migrations...")

	// Enable uuid-ossp or pgcrypto extension
	db.Exec("CREATE EXTENSION IF NOT EXISTS \"uuid-ossp\";")
	db.Exec("CREATE EXTENSION IF NOT EXISTS \"pgcrypto\";")
	db.Exec("ALTER TABLE role_module_permissions ALTER COLUMN module TYPE VARCHAR(255);")
	db.Exec("ALTER TABLE sales_orders ALTER COLUMN process_status TYPE VARCHAR(100);")
	db.Exec("ALTER TABLE sales_orders ALTER COLUMN status TYPE VARCHAR(50);")
	db.Exec("ALTER TABLE sales ALTER COLUMN status TYPE VARCHAR(50);")
	db.Exec("ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS category VARCHAR(50) DEFAULT 'TRANSAKSI';")
	db.Exec("ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS doc_no VARCHAR(100);")
	db.Exec("ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS description TEXT;")
	db.Exec("ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS status VARCHAR(20) DEFAULT 'Sukses';")
	db.Exec("ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS computer_name VARCHAR(100) DEFAULT 'Desktop (Windows)';")

	// Clean up and standardize SP Numbers
	db.Exec("UPDATE sales SET customer_sp_number = REPLACE(customer_sp_number, 'SP/INV/', 'SP/') WHERE customer_sp_number LIKE 'SP/INV/%';")
	db.Exec("UPDATE sales_orders SET customer_sp_number = REPLACE(customer_sp_number, 'SP/SO/', 'SP/') WHERE customer_sp_number LIKE 'SP/SO/%';")
	db.Exec("UPDATE sales SET customer_sp_number = 'SP/' || REPLACE(REPLACE(invoice_no, 'INV/', ''), 'POS/', '') WHERE (customer_sp_number IS NULL OR customer_sp_number = '') AND invoice_no IS NOT NULL;")
	db.Exec("UPDATE sales_orders SET customer_sp_number = 'SP/' || REPLACE(order_no, 'SO/', '') WHERE (customer_sp_number IS NULL OR customer_sp_number = '') AND order_no IS NOT NULL;")

	err := db.AutoMigrate(
		// Core & IAM
		&models.Company{},
		&models.Branch{},
		&models.Warehouse{},
		&models.Department{},
		&models.Permission{},
		&models.Role{},
		&models.RolePermission{},
		&models.RoleModulePermission{},
		&models.User{},
		&models.UserRole{},
		&models.BranchAccess{},
		&models.WarehouseAccess{},
		&models.AuditLog{},
		&models.UserSession{},
		&models.Setting{},
		&models.NumberingFormat{},

		// Master Data
		&models.Category{},
		&models.SubCategory{},
		&models.Brand{},
		&models.Unit{},
		&models.Variant{},
		&models.EMoney{},
		&models.SPType{},
		&models.ShippingFee{},
		&models.Product{},
		&models.UnitConversion{},
		&models.ProductPrice{},
		&models.ItemDiscount{},
		&models.ProductImage{},
		&models.CustomerGroup{},
		&models.Territory{},
		&models.SubTerritory{},
		&models.PeriodicDiscount{},
		&models.PeriodicPromotion{},
		&models.TebusMurahPromotion{},
		&models.CustomerPointSetting{},
		&models.CustomerPointAdjustment{},
		&models.Customer{},
		&models.Supplier{},
		&models.Bank{},
		&models.PaymentMethod{},
		&models.SalesRepresentative{},

		// Inventory
		&models.StockBalance{},
		&models.StockMovement{},
		&models.ProductBatch{},
		&models.StockOpname{},
		&models.StockOpnameItem{},
		&models.WarehouseTransfer{},
		&models.StockQuarantineLog{},
		&models.CostCorrection{},
		&models.WarehouseTransferItem{},
		&models.ItemEntry{},
		&models.ItemEntryItem{},
		&models.ItemExit{},
		&models.ItemExitItem{},
		&models.Prescription{},
		&models.PrescriptionItem{},
		&models.CashierShift{},
		&models.TemperatureLog{},
		&models.DrugDestruction{},
		&models.DrugDestructionItem{},
		&models.ItemTransferOrder{},
		&models.ItemTransferOrderItem{},
		&models.InitialStockEntry{},

		// Purchasing
		&models.PurchaseOrder{},
		&models.PurchaseOrderItem{},
		&models.Purchase{},
		&models.PurchaseItem{},
		&models.CoretaxInputInvoice{},
		&models.PurchaseReturn{},
		&models.PurchaseReturnItem{},
		&models.PurchaseReturnStatusLog{},
		&models.PurchaseReturnDebtCut{},
		&models.SupplierPayment{},
		&models.SupplierPaymentDetail{},

		// Sales & POS
		&models.SalesOrder{},
		&models.SalesOrderItem{},
		&models.Sale{},
		&models.SaleItem{},
		&models.SalePick{},
		&models.DeviceToken{},
		&models.FulfillmentWorker{},
		&models.FulfillmentLog{},
		&models.SaleItemCancel{},
		&models.FakturPrintJob{},
		&models.ShipGroup{},
		&models.SalePayment{},
		&models.SalesReturn{},
		&models.SalesReturnItem{},
		&models.SalesReturnStatusLog{},
		&models.SalesReturnDebtCut{},
		&models.CustomerPayment{},
		&models.CustomerPaymentDetail{},
		&models.SalesCommissionPayment{},
		&models.SalesRepHistory{},
		&models.IncentiveScheme{},
		&models.IncentivePeriod{},
		&models.IncentiveLine{},
		&models.IncentivePayout{},
		&models.SalesTarget{},
		&models.IncentiveDeduction{},
		&models.CustomerVisit{},
		&models.CustomerSalesLog{},
		// Persetujuan owner & WhatsApp
		&models.WaSetting{},
		&models.ApprovalRequest{},
		&models.WaMessage{},
		&models.SalesDelivery{},

		// Assembly
		&models.BillOfMaterial{},
		&models.BOMItem{},
		&models.AssemblyOrder{},
		&models.AssemblyOrderItem{},
		&models.AssemblyProcess{},
		&models.AssemblyFinished{},

		// Accounting
		&models.Account{},
		&models.Journal{},
		&models.JournalEntry{},
		&models.FixedAsset{},
		&models.AssetDepreciation{},
		&models.AccountingPeriod{},
		&models.CashTransaction{},
		&models.CashTransactionItem{},
		&models.DepositRecord{},
		&models.AssetGroup{},
		&models.AccountSetting{},
		&models.AuditNote{},
		&models.AuditNoteItem{},
		&models.InitialBalanceEntry{},

		// Documents & PBF Compliance Attachments
		&models.DocumentAttachment{},
	)

	if err != nil {
		return fmt.Errorf("migration failed: %w", err)
	}

	migrateCompanyScopedUniques(db)
	if err := models.FillMissingWeights(db); err != nil {
		log.Printf("[Database] gagal melengkapi berat transaksi: %v", err)
	}

	// Owner awal: bila belum ada Owner sama sekali, akun admin dijadikan Owner.
	db.Exec("UPDATE users SET is_owner = true WHERE username = 'admin' AND NOT EXISTS (SELECT 1 FROM users WHERE is_owner = true)")

	log.Println("[Database] All tables migrated successfully!")
	return nil
}

// companyUnique: nomor dokumen / kode yang harus unik PER UNIT USAHA (bukan seluruh database),
// supaya tiap unit (PBF, Apotek, ...) punya penomoran & bagan akun sendiri.
var companyUniques = []struct {
	Table, OldIndex string
	Cols            []string
}{
	{"accounts", "idx_comp_acc_code", []string{"code"}},
	{"account_settings", "idx_account_settings_key", []string{"key"}},
	{"accounting_periods", "idx_comp_year_month", []string{"year", "month"}},
	{"asset_groups", "idx_asset_groups_code", []string{"code"}},
	{"fixed_assets", "idx_fixed_assets_asset_code", []string{"asset_code"}},
	{"journals", "idx_journals_doc_no", []string{"doc_no"}},
	{"cash_transactions", "idx_cash_transactions_trx_no", []string{"trx_no"}},
	{"deposit_records", "idx_deposit_records_doc_no", []string{"doc_no"}},
	{"bill_of_materials", "idx_bill_of_materials_code", []string{"code"}},
	{"assembly_orders", "idx_assembly_orders_order_no", []string{"order_no"}},
	{"assembly_processes", "idx_assembly_processes_process_no", []string{"process_no"}},
	{"assembly_finisheds", "idx_assembly_finisheds_finished_no", []string{"finished_no"}},
	{"stock_opnames", "idx_stock_opnames_opname_no", []string{"opname_no"}},
	{"item_entries", "idx_item_entries_doc_no", []string{"doc_no"}},
	{"item_exits", "idx_item_exits_doc_no", []string{"doc_no"}},
	{"item_transfer_orders", "idx_item_transfer_orders_order_no", []string{"order_no"}},
	{"warehouse_transfers", "idx_warehouse_transfers_transfer_no", []string{"transfer_no"}},
	{"purchase_orders", "idx_purchase_orders_order_no", []string{"order_no"}},
	{"purchases", "idx_purchases_invoice_no", []string{"invoice_no"}},
	{"purchase_returns", "idx_purchase_returns_return_no", []string{"return_no"}},
	{"supplier_payments", "idx_supplier_payments_payment_no", []string{"payment_no"}},
	{"sales_orders", "idx_sales_orders_order_no", []string{"order_no"}},
	{"sales", "idx_sales_invoice_no", []string{"invoice_no"}},
	{"sales_returns", "idx_sales_returns_return_no", []string{"return_no"}},
	{"customer_payments", "idx_customer_payments_payment_no", []string{"payment_no"}},
	{"sales_commission_payments", "idx_sales_commission_payments_payment_no", []string{"payment_no"}},
	{"sales_deliveries", "idx_sales_deliveries_delivery_no", []string{"delivery_no"}},
}

func migrateCompanyScopedUniques(db *gorm.DB) {
	for _, u := range companyUniques {
		if !db.Migrator().HasTable(u.Table) {
			continue
		}
		cols := strings.Join(u.Cols, ", ")
		newName := "uq_" + u.Table + "_company_" + strings.Join(u.Cols, "_")
		var isUnique bool
		db.Raw("SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = 'public' AND indexname = ? AND indexdef ILIKE 'CREATE UNIQUE%')", u.OldIndex).Scan(&isUnique)
		if isUnique {
			if err := db.Exec("DROP INDEX IF EXISTS " + u.OldIndex).Error; err != nil {
				log.Printf("[Database] gagal hapus indeks %s: %v", u.OldIndex, err)
				continue
			}
		}
		db.Exec("CREATE INDEX IF NOT EXISTS idx_" + u.Table + "_" + strings.Join(u.Cols, "_") + " ON " + u.Table + " (" + cols + ")")
		if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS " + newName + " ON " + u.Table + " (company_id, " + cols + ")").Error; err != nil {
			log.Printf("[Database] gagal buat indeks unik %s: %v", newName, err)
		}
	}
}
