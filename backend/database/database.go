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

	firstRxColumn := db.Migrator().HasTable(&models.Product{}) && !db.Migrator().HasColumn(&models.Product{}, "requires_prescription")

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
		&models.StockOpnameCount{},
		&models.BarcodeClaim{},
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
		&models.UnitRack{},
		&models.RackStock{},
		&models.RackTask{},
		&models.RackMovementLog{},
		&models.RackStockAlert{},
		&models.RackLocation{},
		&models.RackTaskScan{},
		&models.OpenBoxRemainder{},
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
		&models.AssemblyFinishedItem{},

		// Accounting
		&models.Account{},
		&models.Journal{},
		&models.JournalEntry{},
		&models.FixedAsset{},
		&models.AssetDepreciation{},
		&models.AssetDepreciationRun{},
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
	// Sekali saja saat kolom wajib resep dibuat: tandai antibiotik, psikotropika & narkotika dari kategori / golongannya
	if err == nil && firstRxColumn {
		err = db.Exec(`UPDATE products p SET requires_prescription = true WHERE UPPER(COALESCE(p.drug_classification, '')) IN ('NARKOTIKA', 'PSIKOTROPIKA')
			OR EXISTS (SELECT 1 FROM categories c WHERE c.id = p.category_id AND c.name ~* 'antibiotik|psikotropi|narkoti')`).Error
	}
	if err != nil {
		return fmt.Errorf("migration failed: %w", err)
	}

	migrateCompanyScopedUniques(db)
	migrateAssets(db)
	migrateClosedYearLock(db)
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
	{"asset_depreciation_runs", "idx_asset_depreciation_runs_doc_no", []string{"doc_no"}},
}

// migrateAssets: aset tanpa penyusutan tidak perlu akun beban/akumulasi, dan satu aset hanya boleh disusutkan sekali per bulan.
func migrateAssets(db *gorm.DB) {
	for _, q := range []string{
		"ALTER TABLE fixed_assets ALTER COLUMN deprec_account_id DROP NOT NULL",
		"ALTER TABLE fixed_assets ALTER COLUMN accum_deprec_acc_id DROP NOT NULL",
		"UPDATE fixed_assets SET deprec_start = to_char(acquisition_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM') WHERE deprec_start = '' AND useful_life_months > 0",
		"UPDATE asset_depreciations SET period = to_char(period_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM') WHERE period = ''",
		"CREATE UNIQUE INDEX IF NOT EXISTS uq_asset_depreciations_asset_period ON asset_depreciations (fixed_asset_id, period) WHERE deleted_at IS NULL",
	} {
		if err := db.Exec(q).Error; err != nil {
			log.Printf("[Database] aset tetap: %v", err)
		}
	}
}

// migrateClosedYearLock: jurnal di tahun buku yang sudah ditutup tidak bisa ditambah, diubah, atau dihapus lewat jalur mana pun.
func migrateClosedYearLock(db *gorm.DB) {
	for _, q := range []string{
		`CREATE OR REPLACE FUNCTION assert_period_open(co uuid, d timestamptz) RETURNS void LANGUAGE plpgsql AS $f$
		BEGIN
			IF EXISTS (SELECT 1 FROM accounting_periods WHERE company_id = co AND is_closed AND deleted_at IS NULL
				AND year = EXTRACT(YEAR FROM d AT TIME ZONE 'Asia/Jakarta') AND (month = 12 OR month = EXTRACT(MONTH FROM d AT TIME ZONE 'Asia/Jakarta'))) THEN
				RAISE EXCEPTION 'Tahun buku % sudah ditutup, jurnalnya tidak bisa diubah', EXTRACT(YEAR FROM d AT TIME ZONE 'Asia/Jakarta');
			END IF;
		END $f$`,
		`CREATE OR REPLACE FUNCTION trg_journal_closed() RETURNS trigger LANGUAGE plpgsql AS $f$
		BEGIN
			IF TG_OP <> 'INSERT' THEN PERFORM assert_period_open(OLD.company_id, OLD.date); END IF;
			IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
			PERFORM assert_period_open(NEW.company_id, NEW.date);
			RETURN NEW;
		END $f$`,
		`CREATE OR REPLACE FUNCTION trg_journal_entry_closed() RETURNS trigger LANGUAGE plpgsql AS $f$
		BEGIN
			IF TG_OP <> 'INSERT' THEN PERFORM assert_period_open(j.company_id, j.date) FROM journals j WHERE j.id = OLD.journal_id; END IF;
			IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
			PERFORM assert_period_open(j.company_id, j.date) FROM journals j WHERE j.id = NEW.journal_id;
			RETURN NEW;
		END $f$`,
		"CREATE OR REPLACE TRIGGER journal_closed_lock BEFORE INSERT OR UPDATE OR DELETE ON journals FOR EACH ROW EXECUTE FUNCTION trg_journal_closed()",
		"CREATE OR REPLACE TRIGGER journal_entry_closed_lock BEFORE INSERT OR UPDATE OR DELETE ON journal_entries FOR EACH ROW EXECUTE FUNCTION trg_journal_entry_closed()",
	} {
		if err := db.Exec(q).Error; err != nil {
			log.Printf("[Database] kunci tahun buku: %v", err)
		}
	}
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
