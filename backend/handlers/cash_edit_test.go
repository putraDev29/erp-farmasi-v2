package handlers

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"farmasi/backend/database"
	"farmasi/backend/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Ubah kas masuk (tambah rincian baru) harus membalik transaksi lama dan mencatat ulang dengan nomor sama.
func TestCashTransactionEdit(t *testing.T) {
	dsn := os.Getenv("TEST_DSN")
	if !strings.Contains(dsn, "uji") {
		t.Skip("butuh salinan database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Error)})
	if err != nil {
		t.Fatal(err)
	}
	database.DB = db
	var br models.Branch
	db.Order("created_at").First(&br)
	var user models.User
	db.Where("company_id = ? AND NOT is_owner AND is_active", br.CompanyID).First(&user)
	sfx := uuid.NewString()[:5]
	mk := func(code, name, typ string) models.Account {
		a := models.Account{CompanyID: br.CompanyID, Code: code + sfx, Name: name + sfx, Type: typ}
		if err := db.Create(&a).Error; err != nil {
			t.Fatal(err)
		}
		return a
	}
	kas := mk("1-9", "KAS UJI ", "ASSET")
	inc1 := mk("4-9", "PENDAPATAN A ", "REVENUE")
	inc2 := mk("4-8", "PENDAPATAN B ", "REVENUE")

	gin.SetMode(gin.TestMode)
	h := &AccountingHandler{}
	call := func(body interface{}) (int, map[string]interface{}) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		b, _ := json.Marshal(body)
		c.Request = httptest.NewRequest("POST", "/x", bytes.NewReader(b))
		c.Set("company_id", br.CompanyID)
		c.Set("branch_id", br.ID)
		c.Set("user_id", user.ID)
		c.Set("username", "uji")
		c.Set("roles", []string{"Admin"})
		h.CreateCashTransaction(c)
		var out map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	bal := func(id uuid.UUID) float64 {
		var a models.Account
		db.First(&a, "id = ?", id)
		return a.Balance
	}
	code, out := call(map[string]interface{}{"type": "IN", "account_id": kas.ID, "description": "uji", "items": []map[string]interface{}{
		{"account_id": inc1.ID, "amount": 100},
	}})
	if code != 201 && code != 200 {
		t.Fatalf("buat kas masuk: %d %v", code, out)
	}
	data := out["data"].(map[string]interface{})
	id, no := data["id"].(string), data["trx_no"].(string)
	if bal(kas.ID) != 100 {
		t.Fatalf("kas harus 100, dapat %v", bal(kas.ID))
	}
	// ubah: jumlah rincian pertama jadi 150 dan tambah rincian baru 50
	code, out = call(map[string]interface{}{"type": "IN", "account_id": kas.ID, "description": "uji ubah", "replace_id": id, "trx_no": no, "items": []map[string]interface{}{
		{"account_id": inc1.ID, "amount": 150}, {"account_id": inc2.ID, "amount": 50},
	}})
	if code != 201 && code != 200 {
		t.Fatalf("ubah kas masuk: %d %v", code, out)
	}
	if bal(kas.ID) != 200 {
		t.Fatalf("kas harus 200 setelah ubah, dapat %v", bal(kas.ID))
	}
	var n int64
	db.Model(&models.CashTransaction{}).Where("company_id = ? AND trx_no = ?", br.CompanyID, no).Count(&n)
	if n != 1 {
		t.Fatalf("harus 1 transaksi aktif bernomor %s, dapat %d", no, n)
	}
	var items int64
	newID := out["data"].(map[string]interface{})["id"].(string)
	db.Model(&models.CashTransactionItem{}).Where("transaction_id = ?", newID).Count(&items)
	if newID != id {
		t.Fatalf("baris transaksi harus tetap (id sama): %s vs %s", newID, id)
	}
	if items != 2 {
		t.Fatalf("harus 2 rincian, dapat %d", items)
	}
	// baris transaksi dipertahankan (id sama); id yang tidak ada ditolak
	if code, _ = call(map[string]interface{}{"type": "IN", "account_id": kas.ID, "replace_id": uuid.NewString(), "items": []map[string]interface{}{{"account_id": inc1.ID, "amount": 10}}}); code != 404 {
		t.Fatalf("ubah id tidak ada harus 404, dapat %d", code)
	}
	if bal(kas.ID) != 200 {
		t.Fatalf("kas tidak boleh berubah oleh ubah yang gagal, dapat %v", bal(kas.ID))
	}
	// jenis tidak boleh berganti
	if code, _ = call(map[string]interface{}{"type": "OUT", "account_id": kas.ID, "replace_id": newID, "items": []map[string]interface{}{{"account_id": inc1.ID, "amount": 10}}}); code != 400 {
		t.Fatalf("ganti jenis harus 400, dapat %d", code)
	}
	if bal(kas.ID) != 200 {
		t.Fatalf("kas tidak boleh berubah, dapat %v", bal(kas.ID))
	}
}

// Ubah kas transfer: saldo sumber dan tujuan mengikuti jumlah baru, nomor dan id tetap.
func TestCashTransferEdit(t *testing.T) {
	dsn := os.Getenv("TEST_DSN")
	if !strings.Contains(dsn, "uji") {
		t.Skip("butuh salinan database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Error)})
	if err != nil {
		t.Fatal(err)
	}
	database.DB = db
	var br models.Branch
	db.Order("created_at").First(&br)
	var user models.User
	db.Where("company_id = ? AND NOT is_owner AND is_active", br.CompanyID).First(&user)
	sfx := uuid.NewString()[:5]
	mk := func(code, name, typ string, balance float64) models.Account {
		a := models.Account{CompanyID: br.CompanyID, Code: code + sfx, Name: name + sfx, Type: typ, Balance: balance}
		if err := db.Create(&a).Error; err != nil {
			t.Fatal(err)
		}
		return a
	}
	src := mk("1-7", "KAS SUMBER ", "ASSET", 0)
	dst := mk("1-6", "KAS TUJUAN ", "ASSET", 0)
	inc := mk("4-7", "PENDAPATAN ", "REVENUE", 0)
	gin.SetMode(gin.TestMode)
	h := &AccountingHandler{}
	call := func(body interface{}) (int, map[string]interface{}) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		b, _ := json.Marshal(body)
		c.Request = httptest.NewRequest("POST", "/x", bytes.NewReader(b))
		c.Set("company_id", br.CompanyID)
		c.Set("branch_id", br.ID)
		c.Set("user_id", user.ID)
		c.Set("username", "uji")
		c.Set("roles", []string{"Admin"})
		h.CreateCashTransaction(c)
		var out map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	bal := func(id uuid.UUID) float64 {
		var a models.Account
		db.First(&a, "id = ?", id)
		return a.Balance
	}
	if code, out := call(map[string]interface{}{"type": "IN", "account_id": src.ID, "items": []map[string]interface{}{{"account_id": inc.ID, "amount": 100}}}); code != 201 && code != 200 {
		t.Fatalf("isi kas sumber: %d %v", code, out)
	}
	code, out := call(map[string]interface{}{"type": "TRANSFER", "account_id": src.ID, "target_account_id": dst.ID, "amount": 30, "description": "uji"})
	if code != 201 && code != 200 {
		t.Fatalf("buat transfer: %d %v", code, out)
	}
	data := out["data"].(map[string]interface{})
	id, no := data["id"].(string), data["trx_no"].(string)
	if bal(src.ID) != 70 || bal(dst.ID) != 30 {
		t.Fatalf("setelah transfer 30: sumber 70 / tujuan 30, dapat %v / %v", bal(src.ID), bal(dst.ID))
	}
	code, out = call(map[string]interface{}{"type": "TRANSFER", "account_id": src.ID, "target_account_id": dst.ID, "amount": 50, "description": "uji ubah", "replace_id": id, "trx_no": no})
	if code != 201 && code != 200 {
		t.Fatalf("ubah transfer: %d %v", code, out)
	}
	if bal(src.ID) != 50 || bal(dst.ID) != 50 {
		t.Fatalf("setelah ubah ke 50: sumber 50 / tujuan 50, dapat %v / %v", bal(src.ID), bal(dst.ID))
	}
	if out["data"].(map[string]interface{})["id"].(string) != id {
		t.Fatal("id transaksi harus tetap")
	}
	// ubah melebihi saldo sumber ditolak, saldo tidak berubah
	if code, _ = call(map[string]interface{}{"type": "TRANSFER", "account_id": src.ID, "target_account_id": dst.ID, "amount": 500, "replace_id": id, "trx_no": no}); code != 400 {
		t.Fatalf("transfer melebihi saldo harus 400, dapat %d", code)
	}
	if bal(src.ID) != 50 || bal(dst.ID) != 50 {
		t.Fatalf("ubah yang ditolak tidak boleh mengubah saldo, dapat %v / %v", bal(src.ID), bal(dst.ID))
	}
}
