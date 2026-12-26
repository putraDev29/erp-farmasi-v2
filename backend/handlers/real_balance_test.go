package handlers

import (
	"math"
	"os"
	"strings"
	"testing"

	"farmasi/backend/models"
	"farmasi/backend/services"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Saldo yang dipakai untuk menolak pembayaran kas/bank harus sama dengan saldo akun yang tampil
// (jurnal + saldo awal). Dulu saldo awal diabaikan sehingga bank berisi Rp 25 juta terbaca Rp 0.
func TestRealBalanceIncludesInitialBalance(t *testing.T) {
	dsn := os.Getenv("TEST_DSN")
	if !strings.Contains(dsn, "uji") {
		t.Skip("butuh salinan database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Error)})
	if err != nil {
		t.Fatal(err)
	}
	var br models.Branch
	db.Order("created_at").First(&br)
	if err := services.SyncAllAccountBalances(db, br.CompanyID); err != nil {
		t.Fatal(err)
	}
	var accs []models.Account
	db.Where("company_id = ?", br.CompanyID).Find(&accs)
	withInitial := 0
	for _, a := range accs {
		got := services.GetAccountRealBalance(db, a.ID)
		if math.Abs(got-a.Balance) > 0.005 {
			t.Errorf("akun %s %s: saldo pembayaran %.2f != saldo akun %.2f", a.Code, a.Name, got, a.Balance)
		}
		var n int64
		db.Table("initial_balance_entries").Where("account_id = ? AND type = 'ACCOUNT' AND deleted_at IS NULL", a.ID).Count(&n)
		if n > 0 && a.Balance != 0 {
			withInitial++
		}
	}
	t.Logf("%d akun diperiksa, %d di antaranya bersaldo awal", len(accs), withInitial)
}
