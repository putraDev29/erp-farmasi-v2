package main

import (
	"fmt"
	"log"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	dsn := "host=127.0.0.1 user=postgres password=1sampai9 dbname=erp-frmasi port=5432 sslmode=disable"
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		log.Fatal("Gagal connect DB:", err)
	}

	var period struct {
		ID     string
		Period string
		Status string
	}
	db.Raw("SELECT id, period, status FROM incentive_periods WHERE period = '2026-11' AND deleted_at IS NULL LIMIT 1").Scan(&period)
	if period.ID == "" {
		log.Fatal("Periode November 2026 tidak ditemukan")
	}
	fmt.Printf("Periode ditemukan: %s | Status: %s\n", period.Period, period.Status)

	if period.Status == "DRAFT" {
		fmt.Println("Periode sudah DRAFT, tidak perlu dibuka kuncinya.")
		return
	}

	res := db.Exec("UPDATE incentive_periods SET status = 'DRAFT', approved_at = NULL, approved_by = NULL, paid_at = NULL, paid_by = NULL WHERE id = ?", period.ID)
	if res.Error != nil {
		log.Fatal("Gagal unlock:", res.Error)
	}
	fmt.Println("✓ Periode November 2026 berhasil dibuka kuncinya (kembali ke DRAFT)")
	fmt.Println("Silakan klik 'Hitung Ulang' di halaman Insentif Bulanan → November 2026.")
}
