package routes

import (
	"farmasi/backend/config"
	"farmasi/backend/database"
	"farmasi/backend/handlers"
	"farmasi/backend/middleware"
	"farmasi/backend/utils"
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

func SetupRouter(cfg *config.Config) *gin.Engine {
	if cfg.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	// Hanya proxy yang terdaftar yang boleh menentukan IP asli client
	if err := r.SetTrustedProxies(utils.TrustedProxies()); err != nil {
		log.Fatalf("[Config] TRUSTED_PROXIES tidak valid: %v", err)
	}
	r.Use(gin.Recovery())
	r.Use(middleware.StructuredLogger())
	r.Use(middleware.CORSMiddleware())
	r.Use(middleware.CleanJSONMiddleware())
	r.Use(middleware.ActivityLoggerMiddleware())

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status":  "healthy",
			"service": "Farmasi ERP API",
			"env":     cfg.Env,
		})
	})

	// Serve static uploaded files (both root and api prefix for maximum client compatibility)
	// Berkas unggahan: header pengaman supaya isi berkas tidak dijalankan browser sebagai halaman/skrip
	r.Group("/uploads", middleware.UploadHeaders(), middleware.UploadAuth(cfg)).Static("/", "./uploads")
	r.Group("/api/v1/uploads", middleware.UploadHeaders(), middleware.UploadAuth(cfg)).Static("/", "./uploads")

	authHandler := handlers.NewAuthHandler(cfg)
	companyHandler := handlers.NewCompanyHandler()
	userHandler := handlers.NewUserHandler()
	masterHandler := handlers.NewMasterHandler()
	inventoryHandler := handlers.NewInventoryHandler()
	purchaseHandler := handlers.NewPurchaseHandler()
	salesHandler := handlers.NewSalesHandler()
	assemblyHandler := handlers.NewAssemblyHandler()
	accountingHandler := handlers.NewAccountingHandler()
	dashboardHandler := handlers.NewDashboardHandler()
	reportHandler := handlers.NewReportHandler()
	regulatoryReportHandler := handlers.NewRegulatoryReportHandler()
	pharmacyHandler := handlers.NewPharmacyHandler()
	controlHandler := handlers.NewControlHandler()
	settingHandler := handlers.NewSettingHandler()
	documentHandler := handlers.NewDocumentHandler()

	api := r.Group("/api/v1")
	{
		// Public Auth routes
		auth := api.Group("/auth", middleware.IPRateLimit(30, 5*time.Minute))
		{
			auth.POST("/login", authHandler.Login)
			auth.POST("/register-customer", authHandler.RegisterCustomer)
			// Langkah kedua login: aplikasi authenticator (token verifikasi dari /auth/login)
			auth.POST("/2fa/setup", authHandler.TOTPSetup)
			auth.POST("/2fa/enable", authHandler.TOTPEnable)
			auth.POST("/2fa/verify", authHandler.TOTPVerify)
		}

		// Protected routes
		// WebSocket realtime HP (token JWT lewat query ?token=)
		api.GET("/ws", handlers.RealtimeWS(cfg))

		protected := api.Group("")
		protected.Use(middleware.AuthMiddleware(cfg))
		// Pemisahan data PBF / Apotek: record ber-:id harus milik unit usaha aktif
		protected.Use(middleware.CompanyGuard(database.DB))
		// Akun pelanggan hanya boleh memakai endpoint aplikasi pelanggan
		protected.Use(handlers.CustomerOnlyRoutes())
		// Hak per modul (Pengaturan > Kelompok Akses User) juga dicek di server, bukan hanya di menu web
		protected.Use(handlers.ModuleAccess())
		// Sales / SPV / Manager hanya melihat pelanggan & penjualan sendiri dan bawahannya
		protected.Use(handlers.SalesDataGuard())
		// Ubah / hapus / batal transaksi memerlukan kode dari owner (menu Persetujuan & WhatsApp)
		protected.Use(handlers.ClosedYearGuard())
		protected.Use(handlers.OpeningDocGuard())
		protected.Use(handlers.RequireApproval())
		{
			// Auth Profile
			protected.GET("/auth/me", authHandler.Me)
			protected.POST("/auth/change-password", authHandler.ChangePassword)
			protected.GET("/auth/units", authHandler.GetUnits)
			protected.POST("/auth/switch", authHandler.SwitchUnit)
			protected.POST("/auth/logout", authHandler.Logout)
			protected.GET("/auth/2fa/status", authHandler.TOTPStatus)
			protected.POST("/auth/2fa/backup-codes", authHandler.RegenerateBackupCodes)

			// Pantau Aktivitas Login (khusus Superadmin)
			securityHandler := handlers.NewSecurityHandler()
			sec := protected.Group("/security")
			sec.Use(middleware.RequireRole("SuperAdmin"))
			{
				sec.GET("/login-activity", securityHandler.LoginActivity)
				sec.GET("/sessions", securityHandler.ActiveSessions)
				sec.POST("/sessions/:id/revoke", securityHandler.RevokeSession)
				sec.GET("/users", securityHandler.UsersTwoFA)
				sec.POST("/users/:id/reset-2fa", securityHandler.ResetUserTOTP)
				sec.POST("/users/:id/revoke-sessions", securityHandler.RevokeUserSessions)
				sec.GET("/settings", securityHandler.GetSettings)
				sec.PUT("/settings", securityHandler.UpdateSettings)
			}

			// Persetujuan owner & WhatsApp (khusus Owner / SuperAdmin)
			own := protected.Group("", handlers.RequireOwner())
			{
				own.GET("/approvals", handlers.ListApprovals)
				own.POST("/approvals/:id/reject", handlers.RejectApproval)
				own.GET("/whatsapp/status", handlers.WaStatusHandler)
				own.POST("/whatsapp/pair", handlers.WaPair)
				own.POST("/whatsapp/unlink", handlers.WaUnlink)
				own.GET("/whatsapp/settings", handlers.GetWaSettings)
				own.PUT("/whatsapp/settings", handlers.UpdateWaSettings)
				own.POST("/whatsapp/test", handlers.WaTest)
				own.GET("/whatsapp/messages", handlers.WaMessages)
			}
			// Kirim dokumen lewat WhatsApp (hak mengikuti modul Penjualan / Pembelian / Pesanan Pembelian)
			for path, kind := range map[string]string{"/sales/:id": "FAKTUR_JUAL", "/purchases/:id": "FAKTUR_BELI", "/purchases/orders/:id": "SP"} {
				protected.GET(path+"/whatsapp", handlers.WaDocInfo(kind))
				protected.GET(path+"/whatsapp/pdf", handlers.WaDocPDF(kind))
				protected.POST(path+"/whatsapp", handlers.WaDocSend(kind))
			}

			// Dashboard
			protected.GET("/dashboard/summary", handlers.FilterDashboard(), dashboardHandler.GetSummary)

			// Company, Branch, Warehouse
			protected.GET("/companies", companyHandler.GetCompanies)
			protected.GET("/companies/all", companyHandler.GetAllCompanies)
			protected.POST("/companies", handlers.RequireSystemAdmin(), companyHandler.CreateCompany)
			protected.DELETE("/companies/:id", handlers.RequireSystemAdmin(), companyHandler.DeleteCompany)
			protected.POST("/companies/:id/seed-drugs", handlers.RequireSystemAdmin(), companyHandler.SeedDrugMaster)
			protected.DELETE("/branches/:id", handlers.RequireSystemAdmin(), companyHandler.DeleteBranch)
			protected.PUT("/companies/:id", handlers.RequireSystemAdmin(), companyHandler.UpdateCompany)
			protected.POST("/companies/upload", handlers.RequireSystemAdmin(), companyHandler.UploadAsset)
			protected.GET("/branches", companyHandler.GetBranches)
			protected.POST("/branches", handlers.RequireSystemAdmin(), companyHandler.CreateBranch)
			protected.PUT("/branches/:id", handlers.RequireSystemAdmin(), companyHandler.UpdateBranch)
			protected.GET("/warehouses", companyHandler.GetWarehouses)
			protected.POST("/warehouses", companyHandler.CreateWarehouse)
			protected.PUT("/warehouses/:id", companyHandler.UpdateWarehouse)
			protected.DELETE("/warehouses/:id", companyHandler.DeleteWarehouse)

			// Users & IAM
			protected.GET("/users", handlers.HideUserContacts(), userHandler.GetUsers)
			protected.POST("/users", handlers.RequireSystemAdmin(), userHandler.CreateUser)
			protected.PUT("/users/:id", handlers.RequireSystemAdmin(), userHandler.UpdateUser)
			protected.PUT("/users/:id/active", middleware.RequireRole("SuperAdmin"), userHandler.SetUserActive)
			protected.DELETE("/users/:id", handlers.RequireSystemAdmin(), userHandler.DeleteUser)
			protected.GET("/roles", userHandler.GetRoles)
			protected.POST("/roles", handlers.RequireSystemAdmin(), userHandler.CreateRole)
			protected.PUT("/roles/:id", handlers.RequireSystemAdmin(), userHandler.UpdateRole)
			protected.DELETE("/roles/:id", handlers.RequireSystemAdmin(), userHandler.DeleteRole)
			protected.GET("/roles/:id/permissions", userHandler.GetRolePermissions)
			protected.PUT("/roles/:id/permissions", handlers.RequireSystemAdmin(), userHandler.UpdateRolePermissions)
			protected.GET("/permissions", userHandler.GetPermissions)

			// Master Data
			protected.GET("/products", handlers.HideCostFields(), masterHandler.GetProducts)
			protected.GET("/products/weights", masterHandler.GetProductWeights)
			protected.GET("/products/unit-weights", masterHandler.GetUnitWeights)
			protected.PUT("/products/weights", masterHandler.SaveProductWeights)
			protected.GET("/products/export", masterHandler.ExportProducts)
			protected.GET("/products/barcode-sheet", masterHandler.GetProductBarcodeSheet)
			protected.POST("/products/barcode-import", masterHandler.ImportProductBarcodes)
			protected.GET("/products/:id", handlers.HideCostFields(), masterHandler.GetProductByID)
			protected.GET("/products/:id/racks", masterHandler.GetProductRacks)
			protected.PUT("/products/:id/racks", masterHandler.SaveProductRacks)
			protected.POST("/products/:id/racks/open", masterHandler.OpenProductPack)
			protected.POST("/products", masterHandler.CreateProduct)
			protected.POST("/products/upload", masterHandler.UploadProductImage)
			protected.PUT("/products/:id", masterHandler.UpdateProduct)
			protected.DELETE("/products/:id", masterHandler.DeleteProduct)

			protected.GET("/categories", masterHandler.GetCategories)
			protected.POST("/categories", masterHandler.CreateCategory)
			protected.PUT("/categories/:id", masterHandler.UpdateCategory)
			protected.DELETE("/categories/:id", masterHandler.DeleteCategory)

			protected.GET("/brands", masterHandler.GetBrands)
			protected.POST("/brands", masterHandler.CreateBrand)
			protected.PUT("/brands/:id", masterHandler.UpdateBrand)
			protected.DELETE("/brands/:id", masterHandler.DeleteBrand)

			protected.GET("/units", masterHandler.GetUnits)
			protected.POST("/units", masterHandler.CreateUnit)
			protected.PUT("/units/:id", masterHandler.UpdateUnit)
			protected.DELETE("/units/:id", masterHandler.DeleteUnit)

			protected.GET("/suppliers", handlers.HideSupplierSensitive(), masterHandler.GetSuppliers)
			protected.POST("/suppliers", masterHandler.CreateSupplier)
			protected.PUT("/suppliers/:id", masterHandler.UpdateSupplier)
			protected.DELETE("/suppliers/:id", masterHandler.DeleteSupplier)

			protected.GET("/customers", handlers.HideCustomerSensitive(), masterHandler.GetCustomers)
			protected.GET("/customers/:id", handlers.HideCustomerSensitive(), masterHandler.GetCustomerByID)
			protected.POST("/customers", masterHandler.CreateCustomer)
			protected.PUT("/customers/:id", masterHandler.UpdateCustomer)
			protected.DELETE("/customers/:id", masterHandler.DeleteCustomer)
			protected.POST("/customers/:id/verify", masterHandler.VerifyCustomer)

			protected.GET("/sales-reps", masterHandler.GetSalesReps)
			protected.POST("/sales-reps", masterHandler.CreateSalesRep)
			protected.PUT("/sales-reps/:id", masterHandler.UpdateSalesRep)
			protected.DELETE("/sales-reps/:id", masterHandler.DeleteSalesRep)

			protected.GET("/customer-groups", masterHandler.GetCustomerGroups)
			protected.POST("/customer-groups", masterHandler.CreateCustomerGroup)
			protected.PUT("/customer-groups/:id", masterHandler.UpdateCustomerGroup)
			protected.DELETE("/customer-groups/:id", masterHandler.DeleteCustomerGroup)

			protected.GET("/territories", masterHandler.GetTerritories)
			protected.POST("/territories", masterHandler.CreateTerritory)
			protected.PUT("/territories/:id", masterHandler.UpdateTerritory)
			protected.DELETE("/territories/:id", masterHandler.DeleteTerritory)

			protected.GET("/sub-territories", masterHandler.GetSubTerritories)
			protected.POST("/sub-territories", masterHandler.CreateSubTerritory)
			protected.PUT("/sub-territories/:id", masterHandler.UpdateSubTerritory)
			protected.DELETE("/sub-territories/:id", masterHandler.DeleteSubTerritory)

			protected.GET("/periodic-discounts", masterHandler.GetPeriodicDiscounts)
			protected.POST("/periodic-discounts", masterHandler.CreatePeriodicDiscount)
			protected.PUT("/periodic-discounts/:id", masterHandler.UpdatePeriodicDiscount)
			protected.DELETE("/periodic-discounts/:id", masterHandler.DeletePeriodicDiscount)
			protected.GET("/discounts/periodic", masterHandler.GetPeriodicDiscounts)
			protected.POST("/discounts/periodic", masterHandler.CreatePeriodicDiscount)
			protected.PUT("/discounts/periodic/:id", masterHandler.UpdatePeriodicDiscount)
			protected.DELETE("/discounts/periodic/:id", masterHandler.DeletePeriodicDiscount)

			protected.GET("/periodic-promotions", masterHandler.GetPeriodicPromotions)
			protected.POST("/periodic-promotions", masterHandler.CreatePeriodicPromotion)
			protected.PUT("/periodic-promotions/:id", masterHandler.UpdatePeriodicPromotion)
			protected.DELETE("/periodic-promotions/:id", masterHandler.DeletePeriodicPromotion)
			protected.GET("/promotions/periodic", masterHandler.GetPeriodicPromotions)
			protected.POST("/promotions/periodic", masterHandler.CreatePeriodicPromotion)
			protected.PUT("/promotions/periodic/:id", masterHandler.UpdatePeriodicPromotion)
			protected.DELETE("/promotions/periodic/:id", masterHandler.DeletePeriodicPromotion)

			protected.GET("/tebus-murah-promotions", masterHandler.GetTebusMurahPromotions)
			protected.POST("/tebus-murah-promotions", masterHandler.CreateTebusMurahPromotion)
			protected.PUT("/tebus-murah-promotions/:id", masterHandler.UpdateTebusMurahPromotion)
			protected.DELETE("/tebus-murah-promotions/:id", masterHandler.DeleteTebusMurahPromotion)
			protected.GET("/promotions/tebus-murah", masterHandler.GetTebusMurahPromotions)
			protected.POST("/promotions/tebus-murah", masterHandler.CreateTebusMurahPromotion)
			protected.PUT("/promotions/tebus-murah/:id", masterHandler.UpdateTebusMurahPromotion)
			protected.DELETE("/promotions/tebus-murah/:id", masterHandler.DeleteTebusMurahPromotion)

			protected.GET("/customer-point-settings", masterHandler.GetCustomerPointSettings)
			protected.PUT("/customer-point-settings", masterHandler.UpdateCustomerPointSettings)

			protected.GET("/banks", masterHandler.GetBanks)
			protected.POST("/banks", masterHandler.CreateBank)
			protected.PUT("/banks/:id", masterHandler.UpdateBank)
			protected.DELETE("/banks/:id", masterHandler.DeleteBank)

			protected.GET("/variants", masterHandler.GetVariants)
			protected.POST("/variants", masterHandler.CreateVariant)
			protected.PUT("/variants/:id", masterHandler.UpdateVariant)
			protected.DELETE("/variants/:id", masterHandler.DeleteVariant)

			protected.GET("/e-moneys", masterHandler.GetEMoneys)
			protected.POST("/e-moneys", masterHandler.CreateEMoney)
			protected.PUT("/e-moneys/:id", masterHandler.UpdateEMoney)
			protected.DELETE("/e-moneys/:id", masterHandler.DeleteEMoney)
			protected.GET("/sp-types", masterHandler.GetSPTypes)
			protected.POST("/sp-types", masterHandler.CreateSPType)
			protected.PUT("/sp-types/:id", masterHandler.UpdateSPType)
			protected.DELETE("/sp-types/:id", masterHandler.DeleteSPType)

			protected.GET("/shipping-fees", masterHandler.GetShippingFees)
			protected.POST("/shipping-fees", masterHandler.CreateShippingFee)
			protected.PUT("/shipping-fees/:id", masterHandler.UpdateShippingFee)
			protected.DELETE("/shipping-fees/:id", masterHandler.DeleteShippingFee)

			protected.GET("/sub-categories", masterHandler.GetSubCategories)
			protected.POST("/sub-categories", masterHandler.CreateSubCategory)
			protected.PUT("/sub-categories/:id", masterHandler.UpdateSubCategory)
			protected.DELETE("/sub-categories/:id", masterHandler.DeleteSubCategory)

			protected.GET("/payment-methods", masterHandler.GetPaymentMethods)

			// Inventory
			protected.GET("/inventory/balances", handlers.HideCostFields(), inventoryHandler.GetStockBalances)
			protected.GET("/inventory/stock-card", inventoryHandler.GetStockCard)
			protected.GET("/inventory/stock-card/by-label", inventoryHandler.GetProductsByLabel)
			protected.GET("/inventory/opname", inventoryHandler.GetStockOpnames)
			protected.POST("/inventory/opname", inventoryHandler.CreateStockOpname)
			protected.GET("/inventory/opname/:id", inventoryHandler.GetStockOpname)
			protected.GET("/inventory/opname/:id/excel", inventoryHandler.ExportStockOpname)
			protected.PUT("/inventory/opname/:id/items", inventoryHandler.SaveOpnameItems)
			protected.GET("/inventory/opname/:id/items/:itemId/counts", inventoryHandler.OpnameItemCounts)
			protected.POST("/inventory/opname/:id/items/:itemId/recount", inventoryHandler.RecountOpnameItem)
			// HP gudang: opname scan (hitung buta) & pendaftaran barcode
			protected.GET("/stock-app/opname-sheets", inventoryHandler.AppOpnameSheets)
			protected.GET("/stock-app/products", inventoryHandler.AppProductSearch)
			protected.GET("/stock-app/opname/:id/items", inventoryHandler.AppOpnameItems)
			protected.GET("/stock-app/opname/:id/racks", inventoryHandler.AppOpnameRacks)
			protected.POST("/stock-app/opname/:id/resolve", inventoryHandler.AppOpnameResolve)
			protected.POST("/stock-app/opname/:id/count", inventoryHandler.AppOpnameCount)
			protected.GET("/stock-app/opname/:id/my-counts", inventoryHandler.AppOpnameMyCounts)
			protected.POST("/stock-app/opname/:id/counts/:cid/void", inventoryHandler.AppOpnameVoid)
			protected.GET("/stock-app/barcode/lookup", masterHandler.BarcodeLookup)
			protected.GET("/stock-app/barcode/missing", masterHandler.BarcodeMissing)
			protected.GET("/stock-app/barcode/claims", masterHandler.BarcodeClaims)
			protected.GET("/stock-app/barcode/progress", masterHandler.BarcodeProgress)
			protected.POST("/stock-app/barcode/assign", masterHandler.BarcodeAssign)
			protected.POST("/stock-app/barcode/claims/:id/verify", masterHandler.BarcodeVerify)
			protected.POST("/inventory/opname/:id/import", inventoryHandler.ImportStockOpname)
			protected.POST("/inventory/opname/:id/submit", inventoryHandler.SubmitStockOpname)
			protected.POST("/inventory/opname/:id/approve", inventoryHandler.ApproveStockOpname)
			protected.POST("/inventory/opname/:id/reject", inventoryHandler.RejectStockOpname)
			protected.DELETE("/inventory/opname/:id", inventoryHandler.CancelStockOpname)
			protected.GET("/inventory/quarantine", inventoryHandler.GetQuarantine)
			protected.GET("/inventory/quarantine/logs", inventoryHandler.GetQuarantineLogs)
			protected.POST("/inventory/quarantine", inventoryHandler.HoldQuarantine)
			protected.POST("/inventory/quarantine/release", inventoryHandler.ReleaseQuarantine)
			protected.GET("/inventory/minimum-stock", inventoryHandler.GetMinimumStock)
			protected.GET("/inventory/batches", inventoryHandler.GetBatches)
			protected.GET("/inventory/cost-corrections", inventoryHandler.GetCostCorrections)
			protected.POST("/inventory/cost-corrections", inventoryHandler.CreateCostCorrection)
			protected.GET("/inventory/balance-check", inventoryHandler.CheckBalances)
			protected.GET("/inventory/expired-drugs", inventoryHandler.GetExpiredDrugs)
			protected.PUT("/inventory/expired-drugs/:id", inventoryHandler.UpdateDrugExpiry)

			// Item Masuk
			protected.GET("/inventory/item-entries", inventoryHandler.GetItemEntries)
			protected.GET("/inventory/item-entries/:id", inventoryHandler.GetItemEntryByID)
			protected.POST("/inventory/item-entries", inventoryHandler.CreateItemEntry)
			protected.PUT("/inventory/item-entries/:id", inventoryHandler.UpdateItemEntry)
			protected.POST("/inventory/item-entries/:id/verify", inventoryHandler.VerifyItemEntry)
			protected.GET("/inventory/expiry-labels", inventoryHandler.GetExpiryLabels)
			protected.DELETE("/inventory/item-entries/:id", inventoryHandler.DeleteItemEntry)

			// Item Keluar
			protected.GET("/inventory/item-exits", inventoryHandler.GetItemExits)
			protected.GET("/inventory/item-exits/:id", inventoryHandler.GetItemExitByID)
			protected.POST("/inventory/item-exits", inventoryHandler.CreateItemExit)
			protected.PUT("/inventory/item-exits/:id", inventoryHandler.UpdateItemExit)
			protected.DELETE("/inventory/item-exits/:id", inventoryHandler.DeleteItemExit)

			// Pesanan Item Transfer
			protected.GET("/inventory/transfer-orders", inventoryHandler.GetTransferOrders)
			protected.GET("/inventory/transfer-orders/:id", inventoryHandler.GetTransferOrderByID)
			protected.POST("/inventory/transfer-orders", inventoryHandler.CreateTransferOrder)
			protected.PUT("/inventory/transfer-orders/:id", inventoryHandler.UpdateTransferOrder)
			protected.DELETE("/inventory/transfer-orders/:id", inventoryHandler.DeleteTransferOrder)

			// Item Transfer
			protected.GET("/inventory/transfers", inventoryHandler.GetTransfers)
			protected.GET("/inventory/transfers/:id", inventoryHandler.GetTransferByID)
			protected.POST("/inventory/transfers", inventoryHandler.CreateTransfer)
			protected.POST("/inventory/transfers/:id/receive", inventoryHandler.ReceiveTransfer)
			protected.PUT("/inventory/transfers/:id", inventoryHandler.UpdateTransfer)
			protected.DELETE("/inventory/transfers/:id", inventoryHandler.DeleteTransfer)

			// Saldo Awal
			protected.GET("/inventory/initial-stock", inventoryHandler.GetInitialStock)
			protected.POST("/inventory/initial-stock", inventoryHandler.CreateInitialStock)
			protected.PUT("/inventory/initial-stock/:id", inventoryHandler.UpdateInitialStock)
			protected.DELETE("/inventory/initial-stock/:id", inventoryHandler.DeleteInitialStock)

			// Perbaikan Saldo
			protected.POST("/inventory/fix-balances", inventoryHandler.FixStockBalances)

			// Purchasing
			protected.GET("/purchases/orders", purchaseHandler.GetPurchaseOrders)
			protected.GET("/purchases/orders/:id", purchaseHandler.GetPurchaseOrder)
			protected.POST("/purchases/orders", purchaseHandler.CreatePurchaseOrder)
			protected.PUT("/purchases/orders/:id", purchaseHandler.UpdatePurchaseOrder)
			protected.DELETE("/purchases/orders/:id", purchaseHandler.DeletePurchaseOrder)
			protected.POST("/purchases/orders/:id/send", purchaseHandler.SendPOToSupplier)
			protected.POST("/purchases/orders/:id/reallocate", purchaseHandler.ReallocateRemainingPO)
			protected.POST("/purchases/orders/:id/cancel-remaining", purchaseHandler.CancelRemainingPO)
			protected.POST("/purchases/orders/:id/receive", purchaseHandler.ReceiveAndVerifyPO)
			protected.POST("/purchases/orders/:id/fulfill-items", purchaseHandler.FulfillPurchaseOrderItems)
			protected.GET("/purchases/orders/:id/payment-history", purchaseHandler.GetPurchaseOrderPaymentHistory)

			protected.GET("/purchases", purchaseHandler.GetPurchases)
			protected.GET("/purchases/check-tax-invoice", purchaseHandler.CheckPurchaseTaxInvoice)
			// Cocokkan Pajak Masukan dengan data Coretax
			protected.GET("/purchases/coretax", purchaseHandler.GetCoretaxCompare)
			protected.DELETE("/purchases/coretax", purchaseHandler.DeleteCoretaxPeriod)
			protected.GET("/purchases/coretax/status", purchaseHandler.GetCoretaxStatus)
			protected.GET("/purchases/coretax/items", purchaseHandler.GetCoretaxItems)
			protected.POST("/purchases/coretax/import", purchaseHandler.ImportCoretaxInput)
			protected.POST("/purchases/coretax/:id/link", purchaseHandler.LinkCoretaxInput)
			protected.POST("/purchases/coretax/:id/apply-tax-no", purchaseHandler.ApplyCoretaxTaxNo)
			protected.POST("/purchases/coretax/:id/review", purchaseHandler.ReviewCoretaxInput)
			protected.GET("/purchases/:id", purchaseHandler.GetPurchase)
			protected.GET("/purchases/:id/payment-history", purchaseHandler.GetPurchasePaymentHistory)
			protected.POST("/purchases", purchaseHandler.CreatePurchase)
			protected.PUT("/purchases/:id", purchaseHandler.UpdatePurchase)
			protected.POST("/purchases/:id/receive", purchaseHandler.ReceivePurchaseInvoice)
			protected.PUT("/purchases/:id/verify", purchaseHandler.VerifyPurchase)
			protected.PUT("/purchases/:id/admin-approve", purchaseHandler.AdminApprovePurchase)
			protected.PUT("/purchases/:id/admin-reject", purchaseHandler.AdminRejectPurchase)
			protected.DELETE("/purchases/:id", purchaseHandler.DeletePurchase)

			// Purchase Returns
			protected.GET("/purchases/returns", purchaseHandler.GetPurchaseReturns)
			protected.GET("/purchases/returns/:id", purchaseHandler.GetPurchaseReturnByID)
			protected.POST("/purchases/returns", purchaseHandler.CreatePurchaseReturn)
			protected.POST("/purchases/returns/:id/warehouse-verify", purchaseHandler.WarehouseVerifyPurchaseReturn)
			protected.POST("/purchases/returns/:id/admin-approve", purchaseHandler.AdminApprovePurchaseReturn)
			protected.POST("/purchases/returns/:id/reject", purchaseHandler.RejectPurchaseReturn)
			protected.POST("/purchases/returns/:id/ship", purchaseHandler.ShipPurchaseReturn)
			protected.POST("/purchases/returns/:id/pbf-confirm", purchaseHandler.PbfConfirmPurchaseReturn)
			protected.POST("/purchases/returns/:id/finalize", purchaseHandler.FinalizePurchaseReturn)
			protected.POST("/purchases/returns/:id/settle", purchaseHandler.SettlePurchaseReturn)
			protected.DELETE("/purchases/returns/:id", purchaseHandler.DeletePurchaseReturn)
			protected.GET("/purchases/returnable-items", purchaseHandler.GetReturnablePurchaseItems)
			protected.GET("/purchases/product-batches", purchaseHandler.GetProductBatchesForReturn)

			// Price History
			protected.GET("/purchases/price-history", purchaseHandler.GetPriceHistory)
			protected.GET("/purchases/cheapest-price", purchaseHandler.GetCheapestPrice)

			// Supplier Payments & BG/Cek
			protected.GET("/purchases/payments", purchaseHandler.GetSupplierPayments)
			protected.GET("/purchases/payments/:id", purchaseHandler.GetSupplierPaymentByID)
			protected.POST("/purchases/payments", purchaseHandler.CreateSupplierPayment)
			protected.POST("/purchases/payments/import/parse", purchaseHandler.ParseSupplierPaymentImport)
			protected.DELETE("/purchases/payments/:id", purchaseHandler.DeleteSupplierPayment)
			protected.GET("/purchases/bg-checks", purchaseHandler.GetBGChecks)
			protected.PUT("/purchases/bg-checks/:id", purchaseHandler.UpdateBGCheckStatus)

			// Sales & POS
			protected.GET("/sales/orders", salesHandler.GetSalesOrders)
			protected.GET("/sales/orders/merge-candidates", salesHandler.GetOrderMergeCandidates)
			protected.GET("/sales/orders/:id", salesHandler.GetSalesOrder)
			protected.POST("/sales/orders", salesHandler.CreateSalesOrder)
			protected.PUT("/sales/orders/:id", salesHandler.UpdateSalesOrder)
			protected.DELETE("/sales/orders/:id", salesHandler.DeleteSalesOrder)
			protected.POST("/sales/orders/:id/approve", salesHandler.ApproveSalesOrder)
			protected.PUT("/sales/orders/:id/approve", salesHandler.ApproveSalesOrder)
			protected.POST("/sales/orders/:id/reject", salesHandler.RejectSalesOrder)
			protected.POST("/sales/orders/:id/process", salesHandler.ProcessSalesOrder)
			protected.POST("/sales/orders/:id/ship", salesHandler.ShipSalesOrder)
			protected.POST("/sales/orders/:id/receive", salesHandler.ReceiveSalesOrder)
			protected.POST("/sales/orders/:id/convert-to-invoice", salesHandler.ConvertSalesOrderToInvoice)
			protected.GET("/sales/orders/:id/print-data", salesHandler.GetSalesOrderPrintData)
			protected.POST("/sales/orders/:id/print", salesHandler.PrintSalesOrder)
			protected.GET("/sales/orders/:id/payment-history", salesHandler.GetSalesOrderPaymentHistory)

			// Alur picking & pengecekan PBF (HP picker & checker)
			protected.POST("/devices/register", handlers.RegisterDevice)
			protected.POST("/devices/unregister", handlers.UnregisterDevice)
			protected.GET("/fulfillment/queue", salesHandler.GetFulfillmentQueue)
			protected.GET("/fulfillment/settings", salesHandler.GetFulfillmentSetting)
			protected.PUT("/fulfillment/settings", salesHandler.UpdateFulfillmentSetting)
			// Aplikasi HP Sales lapangan
			protected.GET("/customer-app/branches", salesHandler.CustomerAppBranches)
			protected.GET("/customer-app/products", salesHandler.CustomerAppProducts)
			protected.GET("/customer-app/orders", salesHandler.CustomerAppOrders)
			protected.POST("/customer-app/orders", salesHandler.CustomerAppCreateOrder)
			protected.GET("/customer-app/orders/:id", salesHandler.CustomerAppOrderDetail)
			protected.POST("/customer-app/orders/:id/receive", salesHandler.CustomerAppReceiveOrder)
			protected.GET("/sales-app/form", salesHandler.SalesAppForm)
			protected.GET("/sales-app/customers", salesHandler.SalesAppCustomers)
			protected.GET("/sales-app/products", salesHandler.SalesAppProducts)
			protected.GET("/sales-app/orders", salesHandler.SalesAppOrders)
			protected.GET("/sales-app/orders/:id", salesHandler.SalesAppOrderDetail)
			protected.GET("/fulfillment/me", salesHandler.GetFulfillmentMe)
			protected.GET("/fulfillment/history", salesHandler.GetFulfillmentHistory)
			protected.GET("/fulfillment/print-jobs", salesHandler.ListPrintJobs)
			protected.POST("/fulfillment/print-jobs/:jid/claim", salesHandler.ClaimPrintJob)
			protected.POST("/fulfillment/print-jobs/:jid/done", salesHandler.FinishPrintJob)
			protected.PUT("/fulfillment/me/ready", salesHandler.SetFulfillmentReady)
			protected.GET("/fulfillment/workers", salesHandler.GetFulfillmentWorkers)
			protected.GET("/fulfillment/cancellations", salesHandler.GetFulfillmentCancellations)
			protected.POST("/fulfillment/cancellations/ack", salesHandler.AckFulfillmentCancellations)
			protected.POST("/fulfillment/:id/cancellations/checker-ack", salesHandler.CheckerAckCancellations)
			protected.POST("/fulfillment/cancellations/:cid/return", salesHandler.ReturnCancelledToRack)
			protected.DELETE("/fulfillment/ship-groups/:gid/sales/:saleId", salesHandler.RemoveFromShipGroup)
			protected.GET("/fulfillment/shipping", salesHandler.GetShippingList)
			protected.GET("/fulfillment/shipping/label", salesHandler.GetShippingLabel)
			protected.GET("/fulfillment/drivers", salesHandler.GetDeliveryDrivers)
			protected.GET("/fulfillment/my-deliveries", salesHandler.GetMyDeliveries)
			protected.POST("/fulfillment/ship", salesHandler.ShipFulfillment)
			protected.POST("/fulfillment/ship/proof", salesHandler.UploadDeliveryProof)
			protected.POST("/fulfillment/ship/pickup", salesHandler.PickupDelivery)
			protected.POST("/fulfillment/ship/cancel", salesHandler.CancelDelivery)
			protected.POST("/fulfillment/ship/reassign", salesHandler.ReassignDelivery)
			protected.POST("/fulfillment/ship/location", salesHandler.SetDeliveryLocation)
			protected.GET("/fulfillment/:id", salesHandler.GetFulfillmentDetail)
			protected.GET("/fulfillment/:id/logs", salesHandler.GetFulfillmentLogs)
			protected.POST("/fulfillment/:id/problem", salesHandler.ReportFulfillmentProblem)
			protected.POST("/fulfillment/:id/reject-item", salesHandler.RejectFulfillmentItem)
			protected.DELETE("/fulfillment/:id/reject-item/:itemId", salesHandler.UnrejectFulfillmentItem)
			protected.POST("/fulfillment/:id/cancel-items", salesHandler.CancelFulfillmentItems)
			protected.POST("/fulfillment/:id/claim", salesHandler.ClaimFulfillment)
			protected.POST("/fulfillment/:id/print", salesHandler.RequestFakturPrint)
			protected.POST("/fulfillment/:id/handover", salesHandler.HandoverFulfillment)
			protected.POST("/fulfillment/:id/assign", salesHandler.AssignFulfillmentPicker)
			protected.POST("/fulfillment/:id/scan", salesHandler.ScanFulfillment)
			protected.DELETE("/fulfillment/:id/picks/:pickId", salesHandler.UndoFulfillmentScan)
			protected.POST("/fulfillment/:id/release", salesHandler.ReleaseFulfillment)
			protected.POST("/fulfillment/:id/finish", salesHandler.FinishFulfillment)
			protected.POST("/fulfillment/:id/short", salesHandler.ShortFulfillment)
			protected.POST("/fulfillment/:id/reject", salesHandler.RejectFulfillment)
			protected.PUT("/fulfillment/:id/revise", salesHandler.ReviseFulfillment)

			protected.GET("/sales", salesHandler.GetSales)
			protected.GET("/sales/kasir-customer", salesHandler.GetKasirCustomer)
			protected.GET("/sales/:id", salesHandler.GetSale)
			protected.GET("/sales/:id/print-data", salesHandler.GetSalePrintData)
			protected.POST("/sales/:id/print", salesHandler.PrintSaleInvoice)
			protected.GET("/sales/:id/payment-history", salesHandler.GetSalePaymentHistory)
			protected.POST("/sales", salesHandler.CreateSale)
			protected.PATCH("/sales/:id/tax-invoice", salesHandler.UpdateSaleTaxInvoice)
			protected.PUT("/sales/:id", salesHandler.UpdateSale)
			protected.DELETE("/sales/:id", salesHandler.DeleteSale)
			protected.POST("/sales/:id/receive", salesHandler.ReceiveSale)
			protected.PUT("/sales/:id/receive", salesHandler.ReceiveSale)
			protected.POST("/sales/:id/ship", salesHandler.ShipSale)
			protected.PUT("/sales/:id/ship", salesHandler.ShipSale)

			// Sales Returns
			protected.GET("/warehouse/returns", salesHandler.GetGudangReturns)
			protected.GET("/sales/returns", salesHandler.GetSalesReturns)
			protected.GET("/sales/returns/:id", salesHandler.GetSalesReturn)
			protected.POST("/sales/returns", salesHandler.CreateSalesReturn)
			protected.POST("/sales/returns/:id/verify-warehouse", salesHandler.VerifyWarehouseSalesReturn)
			protected.POST("/sales/returns/:id/admin-approve", salesHandler.AdminApproveSalesReturn)
			protected.POST("/sales/returns/:id/admin-reject", salesHandler.AdminRejectSalesReturn)
			protected.POST("/sales/returns/:id/restock", salesHandler.RestockSalesReturn)
			protected.POST("/sales/returns/:id/finalize", salesHandler.FinalizeSalesReturn)
			protected.POST("/sales/returns/:id/settle", salesHandler.SettleSalesReturn)
			protected.DELETE("/sales/returns/:id", salesHandler.DeleteSalesReturn)
			protected.GET("/sales/returnable-items", salesHandler.GetReturnableSalesItems)
			protected.GET("/sales/product-batches", purchaseHandler.GetProductBatchesForReturn)
			protected.GET("/sales/sellable-stock", salesHandler.GetSellableStock)

			// Sales Price History
			protected.GET("/sales/price-history", salesHandler.GetSalesPriceHistory)

			// Customer Payments & BG/Cek
			protected.GET("/sales/payments", salesHandler.GetCustomerPayments)
			protected.GET("/sales/payments/:id", salesHandler.GetCustomerPaymentByID)
			protected.POST("/sales/payments", salesHandler.CreateCustomerPayment)
			protected.POST("/sales/payments/import/parse", salesHandler.ParseCustomerPaymentImport)
			protected.GET("/sales/cash-drawer", salesHandler.GetCashDrawer)
			protected.DELETE("/sales/payments/:id", salesHandler.DeleteCustomerPayment)
			protected.GET("/sales/bg-checks", salesHandler.GetCustomerBGChecks)
			protected.PUT("/sales/bg-checks/:id", salesHandler.UpdateCustomerBGCheckStatus)

			// Sales Commissions
			// Insentif sales multi level
			protected.GET("/sales-incentive/scheme", salesHandler.GetIncentiveScheme)
			protected.PUT("/sales-incentive/scheme", salesHandler.UpdateIncentiveScheme)
			protected.GET("/sales-incentive/customers", salesHandler.IncentiveCustomers)
			protected.GET("/sales-incentive/visits", salesHandler.IncentiveCustomerVisits)
			protected.GET("/sales-incentive/visit-recap", salesHandler.IncentiveVisitRecap)
			protected.POST("/sales-incentive/customers/assign", salesHandler.AssignIncentiveCustomers)
			protected.GET("/sales-incentive/structure", salesHandler.IncentiveStructure)
			protected.GET("/sales-incentive/achievement", salesHandler.IncentiveAchievement)
			protected.GET("/sales-incentive/lines", salesHandler.IncentiveLines)
			protected.GET("/sales-incentive/receivables", salesHandler.IncentiveReceivables)
			protected.GET("/sales-incentive/periods", salesHandler.IncentivePeriods)
			protected.POST("/sales-incentive/periods/calculate", salesHandler.CalculateIncentivePeriod)
			protected.GET("/sales-incentive/periods/:id", salesHandler.IncentivePeriodDetail)
			protected.GET("/sales-incentive/periods/:id/slip/:rep_id", salesHandler.IncentiveSlip)
			protected.POST("/sales-incentive/periods/:id/approve", salesHandler.ApproveIncentivePeriod)
			protected.GET("/sales-incentive/periods/:id/export", salesHandler.ExportIncentivePeriod)
			protected.GET("/sales-incentive/targets", salesHandler.IncentiveTargets)
			protected.PUT("/sales-incentive/targets", salesHandler.SaveIncentiveTargets)
			protected.GET("/sales-incentive/deductions", salesHandler.IncentiveDeductions)
			protected.POST("/sales-incentive/deductions", salesHandler.CreateIncentiveDeduction)
			protected.POST("/sales-incentive/deductions/:id/cancel", salesHandler.CancelIncentiveDeduction)
			protected.POST("/sales-incentive/periods/:id/pay", salesHandler.PayIncentivePeriod)
			protected.GET("/sales-incentive/me", salesHandler.MyIncentive)
			protected.GET("/sales-incentive/me/customers", salesHandler.MyIncentiveCustomers)
			protected.GET("/sales-incentive/me/receivables", salesHandler.MyIncentiveReceivables)
			protected.GET("/sales-incentive/me/visits", salesHandler.CustomerVisits)
			protected.POST("/sales-incentive/me/visits", salesHandler.CheckInCustomer)
			protected.GET("/sales-incentive/me/slips", salesHandler.MyIncentiveSlips)
			protected.GET("/sales-incentive/me/slips/:id", salesHandler.MyIncentiveSlip)

			protected.GET("/sales/commissions", salesHandler.GetSalesCommissions)
			protected.DELETE("/sales/commissions/:id", salesHandler.DeleteSalesCommission)
			protected.GET("/sales/commissions/bg-checks", salesHandler.GetSalesCommissionBGChecks)
			protected.PUT("/sales/commissions/bg-checks/:id", salesHandler.UpdateSalesCommissionBGCheckStatus)

			// Deliveries
			protected.GET("/sales/deliveries", salesHandler.GetDeliveries)
			protected.POST("/sales/deliveries", salesHandler.CreateDelivery)
			protected.PUT("/sales/deliveries/:id", salesHandler.UpdateDelivery)

			// Customer Points
			protected.GET("/sales/points", salesHandler.GetCustomerPoints)
			protected.GET("/sales/promotions/active", salesHandler.GetActiveSalesPromotions)
			protected.POST("/sales/points/fix", salesHandler.ProcessCustomerPointsFix)
			protected.GET("/customer-points/opening", salesHandler.GetPointOpeningBalances)
			protected.POST("/customer-points/opening", salesHandler.SavePointOpeningBalance)
			protected.DELETE("/customer-points/opening/:id", salesHandler.DeletePointOpeningBalance)
			protected.GET("/customer-points/close/preview", salesHandler.PreviewPointClosing)
			protected.POST("/customer-points/close", salesHandler.ProcessPointClosing)
			protected.GET("/customer-points/close/history", salesHandler.GetPointClosingHistory)
			protected.DELETE("/customer-points/close/:batch", salesHandler.CancelPointClosing)

			// Assembly / Production
			protected.GET("/assembly/boms", assemblyHandler.GetBOMs)
			protected.POST("/assembly/boms", assemblyHandler.CreateBOM)
			protected.GET("/assembly/orders", assemblyHandler.GetAssemblyOrders)
			protected.POST("/assembly/orders", assemblyHandler.CreateAssemblyOrder)
			protected.PUT("/assembly/orders/:id", assemblyHandler.UpdateAssemblyOrder)
			protected.DELETE("/assembly/orders/:id", assemblyHandler.DeleteAssemblyOrder)
			protected.GET("/assembly/processes", assemblyHandler.GetAssemblyProcesses)
			protected.POST("/assembly/processes", assemblyHandler.CreateAssemblyProcess)
			protected.PUT("/assembly/processes/:id", assemblyHandler.UpdateAssemblyProcess)
			protected.DELETE("/assembly/processes/:id", assemblyHandler.DeleteAssemblyProcess)
			protected.GET("/assembly/finished", assemblyHandler.GetAssemblyFinished)
			protected.POST("/assembly/finished", assemblyHandler.CreateAssemblyFinished)
			protected.PUT("/assembly/finished/:id", assemblyHandler.UpdateAssemblyFinished)
			protected.DELETE("/assembly/finished/:id", assemblyHandler.DeleteAssemblyFinished)

			// Accounting
			protected.GET("/accounting/accounts", handlers.HideAccountBalances(), accountingHandler.GetAccounts)
			protected.POST("/accounting/accounts", accountingHandler.CreateAccount)
			protected.PUT("/accounting/accounts/:id", accountingHandler.UpdateAccount)
			protected.DELETE("/accounting/accounts/:id", accountingHandler.DeleteAccount)
			protected.GET("/accounting/journals", accountingHandler.GetJournals)
			protected.POST("/accounting/journals/manual", accountingHandler.CreateManualJournal)
			protected.GET("/accounting/ledger", accountingHandler.GetGeneralLedger)
			protected.GET("/accounting/trial-balance", accountingHandler.GetTrialBalance)
			protected.POST("/accounting/sync-balances", accountingHandler.SyncAccountBalances)
			protected.GET("/accounting/profit-and-loss", accountingHandler.GetProfitAndLoss)
			protected.GET("/accounting/balance-sheet", accountingHandler.GetBalanceSheet)
			protected.GET("/accounting/fixed-assets", accountingHandler.GetFixedAssets)
			protected.POST("/accounting/fixed-assets", accountingHandler.CreateFixedAsset)
			protected.PUT("/accounting/fixed-assets/:id", accountingHandler.UpdateFixedAsset)
			protected.DELETE("/accounting/fixed-assets/:id", accountingHandler.DeleteFixedAsset)

			// Cash Transactions (Kas Masuk, Kas Keluar, Kas Transfer)
			protected.GET("/accounting/cash-transactions", accountingHandler.GetCashTransactions)
			protected.POST("/accounting/cash-transactions", accountingHandler.CreateCashTransaction)
			protected.DELETE("/accounting/cash-transactions/:id", accountingHandler.DeleteCashTransaction)

			// Deposits (Deposit Supplier, Deposit Pelanggan, Deposit Saldo)
			protected.GET("/accounting/deposits", accountingHandler.GetDeposits)
			protected.POST("/accounting/deposits", accountingHandler.CreateDeposit)
			protected.DELETE("/accounting/deposits/:id", accountingHandler.DeleteDeposit)
			protected.GET("/accounting/deposits/balance", accountingHandler.GetDepositBalances)

			// Assets Groups & Depreciation
			protected.GET("/accounting/assets/groups", accountingHandler.GetAssetGroups)
			protected.POST("/accounting/assets/groups", accountingHandler.SaveAssetGroup)
			protected.PUT("/accounting/assets/groups/:id", accountingHandler.SaveAssetGroup)
			protected.DELETE("/accounting/assets/groups/:id", accountingHandler.DeleteAssetGroup)
			protected.GET("/accounting/assets/depreciate", accountingHandler.GetDepreciationPreview)
			protected.POST("/accounting/assets/depreciate", accountingHandler.ProcessAssetDepreciation)
			protected.GET("/accounting/assets/depreciate/runs", accountingHandler.GetDepreciationRuns)
			protected.POST("/accounting/assets/depreciate/runs/:id/cancel", accountingHandler.CancelDepreciationRun)

			// Yearly Closing
			protected.GET("/accounting/yearly-closing", accountingHandler.GetYearlyClosing)
			protected.POST("/accounting/yearly-closing", accountingHandler.YearlyClosing)
			protected.POST("/accounting/yearly-closing/reopen", accountingHandler.ReopenYear)

			// Account Settings & Audit Notes
			protected.GET("/accounting/account-settings", accountingHandler.GetAccountSettings)
			protected.POST("/accounting/account-settings", accountingHandler.UpdateAccountSetting)
			protected.POST("/accounting/account-settings/batch", accountingHandler.BatchUpdateAccountSettings)
			protected.GET("/accounting/audit-notes", accountingHandler.GetAuditNotes)
			protected.POST("/accounting/audit-notes", accountingHandler.CreateAuditNote)
			protected.PUT("/accounting/audit-notes/:id", accountingHandler.UpdateAuditNote)
			protected.DELETE("/accounting/audit-notes/:id", accountingHandler.DeleteAuditNote)

			// Initial Balances (Saldo Awal Perkiraan, Saldo Awal Hutang, Saldo Awal Piutang)
			protected.GET("/accounting/initial-balances", accountingHandler.GetInitialBalances)
			protected.POST("/accounting/initial-balances", accountingHandler.CreateInitialBalance)
			protected.POST("/accounting/initial-balances/batch-accounts", accountingHandler.BatchSaveAccountInitialBalances)
			protected.DELETE("/accounting/initial-balances/:id", accountingHandler.DeleteInitialBalance)
			protected.GET("/accounting/initial-balances/summary", accountingHandler.GetOpeningDebtSummary)
			protected.GET("/accounting/initial-balances/import/:kind", masterHandler.GetImportInfo)
			protected.GET("/accounting/initial-balances/import/:kind/template", masterHandler.GetImportTemplate)
			protected.POST("/accounting/initial-balances/import/:kind/parse", masterHandler.PreviewImport)
			protected.POST("/accounting/initial-balances/import/:kind", masterHandler.ApplyImport)

			// Reports & Exports
			protected.GET("/reports/menu", reportHandler.GetReportMenu)
			protected.GET("/reports/menu/:id", reportHandler.GetReportMenuData)
			protected.GET("/reports/sales/excel", reportHandler.ExportSalesReportExcel)
			protected.GET("/reports/inventory/excel", reportHandler.ExportInventoryReportExcel)
			// Laporan regulasi: e-Report PBF, e-WAS BPOM, SIPNAP, NPP/OOT, mutasi, per golongan, per cabang
			protected.GET("/reports/regulatory", regulatoryReportHandler.GetRegulatoryReport)
			protected.GET("/reports/regulatory/xlsx", regulatoryReportHandler.ExportRegulatoryXLSX)
			protected.GET("/reports/invoices/:id/pdf", reportHandler.ExportInvoicePDF)
			protected.GET("/reports/aging", controlHandler.Aging)
			protected.GET("/reports/consolidated", controlHandler.Consolidated)

			// Apotek: Resep
			protected.GET("/prescriptions", pharmacyHandler.GetPrescriptions)
			protected.GET("/prescriptions/doctors", pharmacyHandler.GetDoctors)
			protected.GET("/prescriptions/:id", pharmacyHandler.GetPrescription)
			protected.POST("/prescriptions", pharmacyHandler.CreatePrescription)
			protected.POST("/prescriptions/:id/cancel", pharmacyHandler.CancelPrescription)

			// Shift kasir
			protected.GET("/cashier-shifts", pharmacyHandler.GetShifts)
			protected.GET("/cashier-shifts/current", pharmacyHandler.GetCurrentShift)
			protected.POST("/cashier-shifts/open", pharmacyHandler.OpenShift)
			protected.POST("/cashier-shifts/:id/close", pharmacyHandler.CloseShift)

			// CDOB: log suhu, pemusnahan, recall (telusur batch)
			protected.GET("/inventory/temperature-logs", pharmacyHandler.GetTemperatureLogs)
			protected.POST("/inventory/temperature-logs", pharmacyHandler.CreateTemperatureLog)
			protected.DELETE("/inventory/temperature-logs/:id", pharmacyHandler.DeleteTemperatureLog)
			protected.GET("/inventory/destructions", pharmacyHandler.GetDestructions)
			protected.GET("/inventory/destructions/:id", pharmacyHandler.GetDestruction)
			protected.POST("/inventory/destructions", pharmacyHandler.CreateDestruction)
			protected.GET("/inventory/batch-trace", controlHandler.BatchTrace)

			// Peringatan, usulan pembelian, status kredit pelanggan
			protected.GET("/dashboard/alerts", controlHandler.Alerts)
			protected.GET("/purchases/suggestions", controlHandler.PurchaseSuggestions)
			protected.GET("/customers/:id/credit-status", controlHandler.GetCustomerCreditStatus)

			// Settings, Numbering, Audit Logs, Integrations & System
			protected.GET("/settings/numbering", settingHandler.GetNumberingFormats)
			protected.PUT("/settings/numbering/:id", handlers.RequireSystemAdmin(), settingHandler.UpdateNumberingFormat)
			protected.GET("/settings/audit-logs", settingHandler.GetAuditLogs)
			protected.GET("/settings/audit-logs/users", settingHandler.GetAuditLogUsers)
			protected.GET("/settings/groups/:group", settingHandler.GetGroupSettings)
			protected.PUT("/settings/groups/:group", handlers.RequireSystemAdmin(), settingHandler.UpdateGroupSettings)
			protected.POST("/settings/apply-margin-profit", handlers.RequireSystemAdmin(), settingHandler.ApplyMarginProfitToAllProducts)
			protected.POST("/products/apply-margin-profit", settingHandler.ApplyMarginProfitToAllProducts)
			protected.GET("/settings/open-modules", settingHandler.GetOpenModules)
			protected.DELETE("/settings/open-modules/:id", handlers.RequireSystemAdmin(), settingHandler.CloseOpenModule)
			protected.GET("/settings/database/stats", settingHandler.GetDatabaseStats)
			protected.POST("/settings/database/vacuum", handlers.RequireSystemAdmin(), settingHandler.VacuumDatabase)
			protected.GET("/settings/system-info", settingHandler.GetSystemInfo)
			protected.GET("/settings/import/:kind", masterHandler.GetImportInfo)
			protected.GET("/settings/import/:kind/template", masterHandler.GetImportTemplate)
			protected.POST("/settings/import/:kind/parse", masterHandler.PreviewImport)
			protected.POST("/settings/import/:kind", masterHandler.ApplyImport)

			// Document & PBF Compliance Attachments (Dual Mode Upload, Approval Workflow & Edit)
			protected.POST("/documents/upload", documentHandler.UploadDocument)
			protected.GET("/documents", documentHandler.GetDocuments)
			protected.PUT("/documents/:id", documentHandler.UpdateDocument)
			protected.PUT("/documents/:id/approval", documentHandler.ApproveDocument)
			protected.DELETE("/documents/:id", documentHandler.DeleteDocument)
			protected.GET("/documents/requirements", documentHandler.GetPbfRequirements)
		}
	}

	return r
}
