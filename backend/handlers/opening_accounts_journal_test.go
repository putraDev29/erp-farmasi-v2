package handlers

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"farmasi/backend/models"
	"farmasi/backend/services"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Saldo awal akun: ditolak bila tidak seimbang, dan bila seimbang dibukukan sebagai satu jurnal INITIAL_BALANCE
// tanpa membuat saldo terhitung dua kali. Menyimpan ulang menggantikan jurnal lama.
func TestOpeningAccountsJournal(t *testing.T) {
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
	var user models.User
	db.Where("company_id = ? AND is_active", br.CompanyID).First(&user)
	sfx := uuid.NewString()[:5]
	mk := func(code, name, typ, norm string) models.Account {
		a := models.Account{CompanyID: br.CompanyID, Code: code + sfx, Name: name + sfx, Type: typ, NormalBalance: norm}
		if err := db.Create(&a).Error; err != nil {
			t.Fatal(err)
		}
		return a
	}
	kas := mk("1-9", "KAS UJI ", "ASSET", "DEBIT")
	modal := mk("3-9", "MODAL UJI ", "EQUITY", "CREDIT")
	// bersihkan saldo awal akun yang sudah ada di salinan agar total dua akun uji menentukan keseimbangan
	db.Exec("UPDATE initial_balance_entries SET deleted_at = now() WHERE company_id = ? AND type = 'ACCOUNT' AND deleted_at IS NULL", br.CompanyID)
	services.DeleteJournalByRef(db, br.CompanyID, "INITIAL_BALANCE", openingAccountsJournalRef)

	put := func(a models.Account, d, c float64) {
		e := models.InitialBalanceEntry{CompanyID: br.CompanyID, BranchID: br.ID, Type: "ACCOUNT", AccountID: &a.ID, Date: time.Now(), Debit: d, Credit: c, Amount: d + c}
		if err := db.Create(&e).Error; err != nil {
			t.Fatal(err)
		}
	}
	put(kas, 1000, 0)
	put(modal, 0, 900)
	err = rebuildOpeningAccountsJournal(db, br.CompanyID, br.ID, user.ID)
	if err == nil || !strings.Contains(err.Error(), "tidak seimbang") || !strings.Contains(err.Error(), "Rp 100") {
		t.Fatalf("saldo awal tidak seimbang harus ditolak dengan selisih, dapat %v", err)
	}
	var n int64
	db.Model(&models.Journal{}).Where("company_id = ? AND ref_type = 'INITIAL_BALANCE' AND ref_no = ?", br.CompanyID, openingAccountsJournalRef).Count(&n)
	if n != 0 {
		t.Fatalf("tidak seimbang tidak boleh membuat jurnal, ada %d", n)
	}

	put(modal, 0, 100) // kini 1000 = 1000
	if err := rebuildOpeningAccountsJournal(db, br.CompanyID, br.ID, user.ID); err != nil {
		t.Fatal(err)
	}
	if err := rebuildOpeningAccountsJournal(db, br.CompanyID, br.ID, user.ID); err != nil { // simpan ulang → menggantikan
		t.Fatal(err)
	}
	db.Model(&models.Journal{}).Where("company_id = ? AND ref_type = 'INITIAL_BALANCE' AND ref_no = ?", br.CompanyID, openingAccountsJournalRef).Count(&n)
	if n != 1 {
		t.Fatalf("harus tepat satu jurnal saldo awal, ada %d", n)
	}
	bal := func(a models.Account) (float64, float64) {
		var cur models.Account
		db.First(&cur, "id = ?", a.ID)
		return cur.Balance, services.GetAccountRealBalance(db, a.ID)
	}
	if b, r := bal(kas); math.Abs(b-1000) > 0.005 || math.Abs(r-1000) > 0.005 {
		t.Fatalf("kas harus 1000 satu kali (tidak ganda), saldo %.2f / pengecekan %.2f", b, r)
	}
	if b, r := bal(modal); math.Abs(b-1000) > 0.005 || math.Abs(r-1000) > 0.005 {
		t.Fatalf("modal harus 1000, saldo %.2f / pengecekan %.2f", b, r)
	}
	// jalur satu-per-satu membuang jurnal basi, saldo tetap dihitung dari catatan
	if err := dropOpeningAccountsJournal(db, br.CompanyID); err != nil {
		t.Fatal(err)
	}
	if b, r := bal(kas); math.Abs(b-1000) > 0.005 || math.Abs(r-1000) > 0.005 {
		t.Fatalf("setelah jurnal dibuang kas harus tetap 1000, saldo %.2f / pengecekan %.2f", b, r)
	}
}
