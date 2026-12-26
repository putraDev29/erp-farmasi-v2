package handlers

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Opname: harga beli terakhir per satuan terkecil, akun selisih tunggal (lebih = kredit, kurang = debit), dan "stok pas".
func TestOpnameValuationAndAccount(t *testing.T) {
	dsn := os.Getenv("TEST_DSN")
	if !strings.Contains(dsn, "uji") {
		t.Skip("butuh salinan database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Error)})
	if err != nil {
		t.Fatal(err)
	}
	database.DB = db
	if err := database.MigrateDB(db); err != nil {
		t.Fatal(err)
	}
	var wh models.Warehouse
	db.Order("created_at").First(&wh)
	var br models.Branch
	db.First(&br, "id = ?", wh.BranchID)
	var maker, approver models.User
	db.Where("company_id = ? AND NOT is_owner AND is_active", br.CompanyID).Order("created_at").First(&maker)
	db.Where("company_id = ? AND NOT is_owner AND is_active AND id <> ?", br.CompanyID, maker.ID).Order("created_at").First(&approver)

	gin.SetMode(gin.TestMode)
	h := &InventoryHandler{}
	call := func(fn gin.HandlerFunc, u models.User, method, id string, body interface{}) (int, map[string]interface{}) {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		b, _ := json.Marshal(body)
		c.Request = httptest.NewRequest(method, "/x", bytes.NewReader(b))
		c.Params = gin.Params{{Key: "id", Value: id}}
		c.Set("company_id", br.CompanyID)
		c.Set("branch_id", br.ID)
		c.Set("user_id", u.ID)
		c.Set("username", u.Username)
		c.Set("roles", []string{"Admin"})
		fn(c)
		var out map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}

	sfx := uuid.NewString()[:6]
	strip := models.Unit{CompanyID: br.CompanyID, Code: "S" + sfx, Name: "STRIP-" + sfx}
	box := models.Unit{CompanyID: br.CompanyID, Code: "B" + sfx, Name: "BOX-" + sfx}
	db.Create(&strip)
	db.Create(&box)
	p := models.Product{CompanyID: br.CompanyID, Code: "UJV-" + sfx, Name: "Opname Nilai " + sfx, BaseUnitID: &strip.ID, Type: "BARANG", Barcode: "UJV" + sfx, PurchasePrice: 100}
	db.Create(&p)
	db.Create(&models.UnitConversion{ProductID: p.ID, FromUnitID: box.ID, ToUnitID: strip.ID, Multiplier: 10})
	// stok awal 20 Strip lewat batch, HPP rata-rata 120
	exp := time.Now().AddDate(1, 0, 0)
	db.Create(&models.StockBalance{WarehouseID: wh.ID, ProductID: p.ID, Qty: 20, AvailableQty: 20, AvgCost: 120})
	db.Create(&models.ProductBatch{CompanyID: br.CompanyID, BranchID: br.ID, WarehouseID: wh.ID, ProductID: p.ID, BatchNumber: "B1", ExpiredDate: exp, InitialQty: 20, CurrentQty: 20, CostPrice: 120})
	// faktur pembelian terakhir: 1 BOX @ Rp 1.000 = Rp 100 per strip (dibeli dalam satuan lebih besar)
	sup := models.Supplier{CompanyID: br.CompanyID, Code: "SUP-" + sfx, Name: "Pemasok Uji " + sfx}
	db.Create(&sup)
	pur := models.Purchase{CompanyID: br.CompanyID, BranchID: br.ID, WarehouseID: wh.ID, SupplierID: sup.ID, Date: time.Now(), DueDate: time.Now(), Status: "POSTED", CreatedBy: maker.ID}
	pur.InvoiceNo = "UJV-" + sfx
	db.Create(&pur)
	db.Create(&models.PurchaseItem{PurchaseID: pur.ID, ProductID: p.ID, UnitID: box.ID, Qty: 1, UnitPrice: 1000, TotalAmount: 1000})

	cost, ok := lastPurchaseCostBase(db, p.ID)
	if !ok || math.Abs(cost-100) > 1e-6 {
		t.Fatalf("harga beli terakhir per satuan terkecil harus 100 (1000 / 10), dapat %v ok=%v", cost, ok)
	}
	// faktur yang lebih baru tetapi belum diposting tidak dipakai
	draft := models.Purchase{CompanyID: br.CompanyID, BranchID: br.ID, WarehouseID: wh.ID, SupplierID: sup.ID, Date: time.Now().Add(time.Hour), DueDate: time.Now(), Status: "DRAFT", CreatedBy: maker.ID}
	draft.InvoiceNo = "UJV-D-" + sfx
	db.Create(&draft)
	db.Create(&models.PurchaseItem{PurchaseID: draft.ID, ProductID: p.ID, UnitID: strip.ID, Qty: 1, UnitPrice: 999, TotalAmount: 999})
	if c2, _ := lastPurchaseCostBase(db, p.ID); math.Abs(c2-100) > 1e-6 {
		t.Fatalf("faktur draft tidak boleh dipakai, dapat %v", c2)
	}

	// lembar opname untuk obat ini
	code, o := call(h.CreateStockOpname, maker, "POST", "", gin.H{"warehouse_id": wh.ID, "product_ids": []uuid.UUID{p.ID}, "freeze_stock": false})
	if code != 201 && code != 200 {
		t.Fatalf("buat lembar: %d %v", code, o)
	}
	opID := o["data"].(map[string]interface{})["id"].(string)
	var op models.StockOpname
	db.First(&op, "id = ?", opID)
	var items []models.StockOpnameItem
	db.Where("opname_id = ?", op.ID).Find(&items)
	if len(items) != 1 {
		t.Fatalf("lembar harus berisi 1 baris, dapat %d", len(items))
	}
	it := items[0]

	// stok pas: baris belum dihitung → fisik = sistem, selisih 0
	if code, o = call(h.MarkOpnameStockPas, maker, "POST", opID, gin.H{"ids": []uuid.UUID{it.ID}}); code != 200 {
		t.Fatalf("stok pas: %d %v", code, o)
	}
	db.First(&it, "id = ?", it.ID)
	if it.Uncounted || it.PhysicalQty != 20 || it.DifferenceQty != 0 {
		t.Fatalf("stok pas harus fisik 20 selisih 0, dapat uncounted=%v fisik=%v selisih=%v", it.Uncounted, it.PhysicalQty, it.DifferenceQty)
	}
	if it.CostPerUnit != 100 {
		t.Fatalf("nilai baris harus memakai harga beli terakhir 100, dapat %v", it.CostPerUnit)
	}
	// baris yang sudah dihitung tidak ditimpa oleh "stok pas"
	f := 18.0
	if code, _ = call(h.SaveOpnameItems, maker, "PUT", opID, gin.H{"items": []opnameInput{{ID: it.ID, PhysicalQty: &f}}}); code != 200 {
		t.Fatalf("simpan hitungan 18: %d", code)
	}
	call(h.MarkOpnameStockPas, maker, "POST", opID, gin.H{"ids": []uuid.UUID{it.ID}})
	db.First(&it, "id = ?", it.ID)
	if it.PhysicalQty != 18 || it.DifferenceQty != -2 {
		t.Fatalf("stok pas tidak boleh menimpa baris yang sudah dihitung: fisik=%v selisih=%v", it.PhysicalQty, it.DifferenceQty)
	}

	// akun selisih: pilih akun beban, akun persediaan ditolak
	var inv, loss models.Account
	db.Where("company_id = ? AND code = ?", br.CompanyID, services.InventoryAccountCode(db, br.CompanyID)).First(&inv)
	db.Where("company_id = ? AND type = 'EXPENSE' AND NOT is_header AND is_active", br.CompanyID).Order("code").First(&loss)
	if code, _ = call(h.SetOpnameAccount, maker, "PUT", opID, gin.H{"account_id": inv.ID}); code != 400 {
		t.Fatalf("akun persediaan harus ditolak, dapat %d", code)
	}
	if code, o = call(h.SetOpnameAccount, maker, "PUT", opID, gin.H{"account_id": loss.ID}); code != 200 {
		t.Fatalf("pilih akun selisih: %d %v", code, o)
	}
	if code, _ = call(h.SubmitStockOpname, maker, "POST", opID, gin.H{}); code != 200 {
		t.Fatalf("ajukan: %d", code)
	}
	if code, o = call(h.ApproveStockOpname, approver, "POST", opID, gin.H{}); code != 200 {
		t.Fatalf("setujui: %d %v", code, o)
	}

	// jurnal: kurang 2 strip × 100 = 200 → Dr akun selisih pilihan, Cr persediaan
	var j models.Journal
	if err := db.Where("company_id = ? AND ref_type = 'OPNAME' AND ref_no = ?", br.CompanyID, op.OpnameNo).Preload("Entries.Account").First(&j).Error; err != nil {
		t.Fatalf("jurnal opname tidak ada: %v", err)
	}
	if !strings.Contains(j.Description, "Selisih KURANG Stock Opname "+op.OpnameNo) {
		t.Fatalf("keterangan jurnal harus menyebut arah dan nomor opname: %q", j.Description)
	}
	var dr, cr float64
	for _, e := range j.Entries {
		if e.Account == nil {
			continue
		}
		if e.Debit > 0 && e.Account.ID == loss.ID {
			dr += e.Debit
		}
		if e.Credit > 0 && e.Account.ID == inv.ID {
			cr += e.Credit
		}
	}
	if math.Abs(dr-200) > 0.01 || math.Abs(cr-200) > 0.01 {
		t.Fatalf("jurnal harus Dr akun pilihan 200 / Cr persediaan 200, dapat Dr %v Cr %v", dr, cr)
	}
	db.First(&op, "id = ?", opID)
	if op.Status != opnameDone || op.DiffAccountID == nil || *op.DiffAccountID != loss.ID || op.LossValue != 200 {
		t.Fatalf("lembar harus selesai dengan akun terpilih & nilai kurang 200: %+v", op)
	}
	var bal models.StockBalance
	db.Where("warehouse_id = ? AND product_id = ?", wh.ID, p.ID).First(&bal)
	if bal.Qty != 18 {
		t.Fatalf("stok harus 18, dapat %v", bal.Qty)
	}
	t.Logf("catatan: harga beli terakhir %v/strip, selisih kurang 200, akun %s %s, stok akhir %v, avg %v", cost, loss.Code, loss.Name, bal.Qty, bal.AvgCost)
}

// HP: "stok pas" mencatat fisik = stok sistem tanpa membocorkan angkanya ke penghitung (hitung buta).
func TestAppOpnamePas(t *testing.T) {
	dsn := os.Getenv("TEST_DSN")
	if !strings.Contains(dsn, "uji") {
		t.Skip("butuh salinan database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Error)})
	if err != nil {
		t.Fatal(err)
	}
	database.DB = db
	if err := database.MigrateDB(db); err != nil {
		t.Fatal(err)
	}
	var wh models.Warehouse
	db.Order("created_at").First(&wh)
	var br models.Branch
	db.First(&br, "id = ?", wh.BranchID)
	var user models.User
	db.Where("company_id = ? AND NOT is_owner AND is_active", br.CompanyID).Order("created_at").First(&user)

	gin.SetMode(gin.TestMode)
	h := &InventoryHandler{}
	call := func(fn gin.HandlerFunc, method, id string, body interface{}) (int, map[string]interface{}) {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		b, _ := json.Marshal(body)
		c.Request = httptest.NewRequest(method, "/x?limit=50", bytes.NewReader(b))
		c.Params = gin.Params{{Key: "id", Value: id}}
		c.Set("company_id", br.CompanyID)
		c.Set("branch_id", br.ID)
		c.Set("user_id", user.ID)
		c.Set("username", user.Username)
		c.Set("roles", []string{"Admin"})
		fn(c)
		var out map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	sfx := uuid.NewString()[:6]
	unit := models.Unit{CompanyID: br.CompanyID, Code: "S" + sfx, Name: "STRIP-" + sfx}
	db.Create(&unit)
	p := models.Product{CompanyID: br.CompanyID, Code: "UJP-" + sfx, Name: "Opname Pas " + sfx, BaseUnitID: &unit.ID, Type: "BARANG", Barcode: "UJP" + sfx}
	db.Create(&p)
	db.Create(&models.StockBalance{WarehouseID: wh.ID, ProductID: p.ID, Qty: 37, AvailableQty: 37, AvgCost: 50})
	db.Create(&models.ProductBatch{CompanyID: br.CompanyID, BranchID: br.ID, WarehouseID: wh.ID, ProductID: p.ID, BatchNumber: "P1", ExpiredDate: time.Now().AddDate(1, 0, 0), InitialQty: 37, CurrentQty: 37, CostPrice: 50})

	code, o := call(h.CreateStockOpname, "POST", "", gin.H{"warehouse_id": wh.ID, "product_ids": []uuid.UUID{p.ID}, "freeze_stock": false})
	if code != 201 && code != 200 {
		t.Fatalf("buat lembar: %d %v", code, o)
	}
	opID := o["data"].(map[string]interface{})["id"].(string)
	var it models.StockOpnameItem
	db.Where("opname_id = ?", opID).First(&it)

	code, o = call(h.AppOpnamePas, "POST", opID, gin.H{"item_id": it.ID})
	if code != 200 {
		t.Fatalf("stok pas HP: %d %v", code, o)
	}
	if d, _ := o["data"].(map[string]interface{}); len(d) != 1 || d["item_id"] == nil {
		t.Fatalf("respons hanya boleh berisi item_id, tanpa stok sistem: %v", o)
	}
	db.First(&it, "id = ?", it.ID)
	if it.Uncounted || it.PhysicalQty != 37 || it.DifferenceQty != 0 {
		t.Fatalf("fisik harus = stok sistem 37, selisih 0: uncounted=%v fisik=%v selisih=%v", it.Uncounted, it.PhysicalQty, it.DifferenceQty)
	}
	// daftar baris di HP: ditandai pas, angka hitungan disembunyikan
	code, o = call(h.AppOpnameItems, "GET", opID, nil)
	rows := o["data"].(map[string]interface{})["rows"].([]interface{})
	r0 := rows[0].(map[string]interface{})
	if code != 200 || r0["pas"] != true || r0["counted_total"].(float64) != 0 || r0["uncounted"] != false {
		t.Fatalf("baris harus pas=true dengan angka tersembunyi: %v", r0)
	}
	// baris yang sudah dihitung tidak bisa ditandai pas lagi
	if code, _ = call(h.AppOpnamePas, "POST", opID, gin.H{"item_id": it.ID}); code != 400 {
		t.Fatalf("pas kedua kali harus ditolak, dapat %d", code)
	}
	// hitungan saya tidak menampilkan jumlah hitungan pas
	code, o = call(h.AppOpnameMyCounts, "GET", opID, nil)
	mine := o["data"].([]interface{})
	if code != 200 || len(mine) != 1 || mine[0].(map[string]interface{})["qty"].(float64) != 0 || mine[0].(map[string]interface{})["source"] != "PAS" {
		t.Fatalf("hitungan saya harus menyembunyikan angka PAS: %v", mine)
	}
}

// Pengaturan Akun "Selisih Opname" menjadi akun bawaan untuk selisih lebih maupun kurang; pilihan di lembar mengalahkannya.
func TestOpnameDefaultAccountFromSetting(t *testing.T) {
	dsn := os.Getenv("TEST_DSN")
	if !strings.Contains(dsn, "uji") {
		t.Skip("butuh salinan database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Error)})
	if err != nil {
		t.Fatal(err)
	}
	var wh models.Warehouse
	db.Order("created_at").First(&wh)
	var br models.Branch
	db.First(&br, "id = ?", wh.BranchID)

	tx := db.Begin()
	defer tx.Rollback()
	sfx := uuid.NewString()[:5]
	def := models.Account{CompanyID: br.CompanyID, Code: "T-" + sfx + "1", Name: "PENGATURAN STOK UJI", Type: "EXPENSE", NormalBalance: "DEBIT", IsActive: true}
	other := models.Account{CompanyID: br.CompanyID, Code: "T-" + sfx + "2", Name: "AKUN LAIN UJI", Type: "EXPENSE", NormalBalance: "DEBIT", IsActive: true}
	tx.Create(&def)
	tx.Create(&other)
	tx.Unscoped().Where("company_id = ? AND key = ?", br.CompanyID, opnameAccountKey).Delete(&models.AccountSetting{})
	tx.Create(&models.AccountSetting{CompanyID: br.CompanyID, Key: opnameAccountKey, AccountID: def.ID})

	op := &models.StockOpname{CompanyID: br.CompanyID}
	for _, net := range []float64{150, -150} {
		if code, _ := opnameAccountCode(tx, op, net); code != def.Code {
			t.Fatalf("selisih %v harus ke akun pengaturan %s, dapat %s", net, def.Code, code)
		}
	}
	op.DiffAccountID = &other.ID
	if code, _ := opnameAccountCode(tx, op, -150); code != other.Code {
		t.Fatalf("akun pilihan lembar harus mengalahkan pengaturan, dapat %s", code)
	}
}
