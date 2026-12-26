package main

import (
	"fmt"
	"log"
	"os"

	"farmasi/backend/config"
	"farmasi/backend/database"
	"farmasi/backend/handlers"
	"farmasi/backend/routes"
)

func main() {
	log.Println("[Server] Initializing Farmasi ERP Application...")

	cfg := config.LoadConfig()

	// Connect Database
	db, err := database.ConnectDB(cfg)
	if err != nil {
		log.Fatalf("[Server] Database connection error: %v", err)
	}

	// Perintah darurat (dijalankan di server, tanpa migrasi): reset authenticator bila HP Superadmin hilang & tidak ada Superadmin lain.
	//   go run main.go reset-2fa <username>      atau      backend.exe reset-2fa <username>
	if len(os.Args) >= 3 && os.Args[1] == "reset-2fa" {
		fmt.Printf("Database: %s\n", cfg.DBName)
		if err := handlers.EmergencyResetTOTP(os.Args[2]); err != nil {
			log.Fatalf("[reset-2fa] %v", err)
		}
		return
	}

	// Auto-Migrate Schemas
	if err := database.MigrateDB(db); err != nil {
		log.Fatalf("[Server] Database migration error: %v", err)
	}

	// Rahasia authenticator lama → kunci enkripsi baru
	handlers.MigrateTOTPSecrets(cfg)
	handlers.ApplyAccessPresets()

	// Seed Initial Master & Accounting Data
	if err := database.SeedInitialData(db); err != nil {
		log.Printf("[Server] Seeding notice: %v", err)
	}

	// Role Checker untuk alur picking & pengecekan PBF
	database.EnsureCheckerRole(db)
	database.EnsureSalesRole(db)
	database.EnsureDriverRole(db)
	handlers.StartFulfillmentWatcher()
	handlers.StartCustomerReleaseWatcher()
	handlers.StartWhatsApp(cfg)

	// Initialize Gin Router
	r := routes.SetupRouter(cfg)
	handlers.AuditModuleRules(r)

	addr := fmt.Sprintf(":%s", cfg.Port)
	log.Printf("[Server] Farmasi ERP API running on http://localhost%s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("[Server] Failed to start server: %v", err)
	}
}
