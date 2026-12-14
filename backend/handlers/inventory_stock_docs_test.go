package handlers

import (
	"bytes"
	"encoding/json"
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

func TestPersediaanCopy(t *testing.T) {
	dsn := os.Getenv("TEST_DSN")
	if !strings.Contains(dsn, "uji") {
		t.Skip("butuh salinan database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Error)})
	if err != nil {
		t.Fatal(err)
	}
	database.DB = db
	if err := db.AutoMigrate(&models.ItemExit{}, &models.ItemExitItem{}, &models.WarehouseTransfer{}, &models.WarehouseTransferItem{}, &models.InitialStockEntry{}); err != nil {
		t.Fatal(err)
	}
	var from, to models.Warehouse
	db.First(&from, "name = 'Gudang Utama'")
	db.First(&to, "name = 'Gudang Apotek' AND branch_id = ?", from.BranchID)
	var br models.Branch
	db.First(&br, "id = ?", from.BranchID)
	var u models.User
	db.First(&u)
	gin.SetMode(gin.TestMode)
	h := NewInventoryHandler()
	call := func(fn gin.HandlerFunc, id, query string, body interface{}) (int, map[string]interface{}) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		b, _ := json.Marshal(body)
		c.Request = httptest.NewRequest("POST", "/x?"+query, bytes.NewReader(b))
		c.Params = gin.Params{{Key: "id", Value: id}}
		c.Set("company_id", br.CompanyID)
		c.Set("branch_id", br.ID)
		c.Set("user_id", u.ID)
		c.Set("username", "uji")
		fn(c)
		var out map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	want := func(name string, code, exp int, out map[string]interface{}) {
		t.Helper()
		t.Logf("%s → %d %v", name, code, out["message"])
		if code != exp {
			t.Fatalf("%s: %d, harus %d: %v", name, code, exp, out)
		}
	}
	idOf := func(o map[string]interface{}) string { return o["data"].(map[string]interface{})["id"].(string) }
	var tpl models.Product
	db.First(&tpl, "company_id = ? AND base_unit_id IS NOT NULL", br.CompanyID)
	p := models.Product{CompanyID: br.CompanyID, Code: "UJI-" + uuid.NewString()[:6], Name: "OBAT UJI", BaseUnitID: tpl.BaseUnitID, Type: "BARANG"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	state := func(wh uuid.UUID) (bal float64, batches map[string]float64, cost float64) {
		var b models.StockBalance
		db.Where("warehouse_id = ? AND product_id = ?", wh, p.ID).Limit(1).Find(&b)
		var bs []models.ProductBatch
		db.Where("warehouse_id = ? AND product_id = ?", wh, p.ID).Find(&bs)
		batches = map[string]float64{}
		for _, x := range bs {
			batches[x.BatchNumber] = x.CurrentQty
		}
		var card float64
		db.Raw("SELECT COALESCE(SUM(CASE WHEN movement_type='IN' THEN qty ELSE -qty END),0) FROM stock_movements WHERE warehouse_id=? AND product_id=?", wh, p.ID).Scan(&card)
		if card != b.Qty {
			t.Fatalf("kartu stok %v != saldo %v", card, b.Qty)
		}
		return b.Qty, batches, b.AvgCost
	}
	day := func(n int) string { return time.Now().AddDate(0, 0, n).Format("2006-01-02") }
	open := func(batch, ed string, q, price float64) string {
		code, o := call(h.CreateInitialStock, "", "", gin.H{"warehouse_id": from.ID, "product_id": p.ID, "qty": q, "unit_price": price, "batch_number": batch, "expired_date": ed})
		want("saldo awal "+batch, code, 201, o)
		return idOf(o)
	}
	code, o := call(h.CreateInitialStock, "", "", gin.H{"warehouse_id": from.ID, "product_id": p.ID, "qty": 5, "unit_price": 10})
	want("saldo awal tanpa batch", code, 400, o)
	a := open("EXP", day(-1), 10, 100)
	today := open("TODAY", day(0), 5, 100)
	open("GOOD", day(200), 20, 200)
	code, o = call(h.CreateInitialStock, "", "", gin.H{"warehouse_id": from.ID, "product_id": p.ID, "qty": 5, "unit_price": 10, "batch_number": "GOOD", "expired_date": day(300)})
	want("batch sama ED beda", code, 400, o)

	sell := func(q float64, batch string) ([]services.DeductedBatchResult, error) {
		tx := db.Begin()
		defer tx.Rollback()
		_, b, e := services.MutateStockWithBatches(tx, services.StockMutationParams{CompanyID: br.CompanyID, BranchID: br.ID, WarehouseID: from.ID, ProductID: p.ID, DocType: "SALE_INVOICE", DocNo: "UJI", MovementType: "OUT", Qty: q, BatchNumber: batch, CreatedBy: u.ID, RespectHold: true})
		return b, e
	}
	if b, e := sell(7, ""); e != nil || b[0].BatchNumber != "TODAY" || b[1].BatchNumber != "GOOD" {
		t.Fatal("FEFO harus lewati EXP", b, e)
	}
	for _, x := range []struct {
		q float64
		b string
	}{{26, ""}, {1, "EXP"}} {
		_, e := sell(x.q, x.b)
		t.Log("jual ditolak:", e)
		if e == nil {
			t.Fatal("harus ditolak")
		}
	}
	var pp models.Product
	db.First(&pp, "id = ?", p.ID)
	attachStock(&pp, from.ID, uuid.Nil)
	if pp.AvailableStock != 25 || pp.ExpiredStock != 10 {
		t.Fatal("stok bisa dijual", pp.AvailableStock, pp.ExpiredStock)
	}

	// Transfer FEFO lintas batch, termasuk stok tanpa batch
	db.Exec("UPDATE stock_balances SET qty=qty+3, available_qty=available_qty+3 WHERE warehouse_id=? AND product_id=?", from.ID, p.ID)
	db.Create(&models.StockMovement{CompanyID: br.CompanyID, BranchID: br.ID, WarehouseID: from.ID, ProductID: p.ID, DocType: "OPENING", DocNo: "X", MovementType: "IN", Qty: 3, CreatedBy: u.ID, CreatedAt: time.Now()})
	b0, m0, c0 := state(from.ID)
	code, o = call(h.CreateTransfer, "", "", gin.H{"from_warehouse_id": from.ID, "to_warehouse_id": to.ID, "items": []gin.H{{"product_id": p.ID, "qty": 4, "batch_number": "GOOD"}, {"product_id": p.ID, "qty": 2, "batch_number": ""}, {"product_id": p.ID, "qty": 12}}})
	want("transfer", code, 201, o)
	tr := idOf(o)
	bt, mt, ct := state(to.ID)
	t.Log("tujuan", bt, mt, ct)
	if bt != 18 || mt["GOOD"] != 4 || mt["EXP"] != 10 || mt["TODAY"] != 2 {
		t.Fatal("batch tujuan salah")
	}
	code, o = call(h.CreateTransfer, "", "", gin.H{"from_warehouse_id": from.ID, "to_warehouse_id": to.ID, "items": []gin.H{{"product_id": p.ID, "qty": 40, "batch_number": "GOOD"}}})
	want("transfer batch kurang", code, 400, o)
	code, o = call(h.DeleteTransfer, tr, "", nil)
	want("batal tanpa alasan", code, 400, o)
	code, o = call(h.DeleteTransfer, tr, "reason=salah+gudang", nil)
	want("batal transfer", code, 200, o)
	b1, m1, c1 := state(from.ID)
	bt, mt, _ = state(to.ID)
	t.Log("asal", b0, m0, c0, "→", b1, m1, c1, "tujuan", bt, mt)
	if b1 != b0 || bt != 0 || m1["GOOD"] != m0["GOOD"] || m1["EXP"] != m0["EXP"] || m1["TODAY"] != m0["TODAY"] {
		t.Fatal("pembatalan transfer tidak kembali")
	}
	code, o = call(h.DeleteTransfer, tr, "reason=salah+gudang", nil)
	want("batal dua kali", code, 400, o)

	// Item keluar + jurnal
	code, o = call(h.CreateItemExit, "", "", gin.H{"warehouse_id": from.ID, "reason": "Rusak", "items": []gin.H{{"product_id": p.ID, "qty": 3, "batch_number": "EXP"}}})
	want("item keluar", code, 201, o)
	ex := idOf(o)
	no := o["data"].(map[string]interface{})["doc_no"]
	code, o = call(h.DeleteItemExit, ex, "reason=salah+input", nil)
	want("batal item keluar", code, 200, o)
	var js []struct {
		RefType string
		D, C    float64
	}
	db.Raw("SELECT ref_type, total_debit d, total_credit c FROM journals WHERE ref_no = ?", no).Scan(&js)
	t.Log("jurnal", js)
	if b, m, _ := state(from.ID); b != b0 || m["EXP"] != 10 || len(js) != 2 {
		t.Fatal("batal item keluar", b, m)
	}

	// Saldo awal: ubah & batal
	code, o = call(h.UpdateInitialStock, a, "", gin.H{"qty": 12, "unit_price": 100, "batch_number": "EXP", "expired_date": day(-1)})
	want("ubah jumlah", code, 200, o)
	code, o = call(h.UpdateInitialStock, a, "", gin.H{"qty": 8, "unit_price": 120, "batch_number": "EXP2", "expired_date": day(50)})
	want("ubah batch", code, 200, o)
	code, o = call(h.DeleteInitialStock, today, "reason=salah+input", nil)
	want("batal saldo awal", code, 200, o)
	b2, m2, _ := state(from.ID)
	t.Log("akhir", b2, m2)
	if b2 != 31 || m2["EXP"] != 0 || m2["EXP2"] != 8 || m2["TODAY"] != 0 {
		t.Fatal("saldo awal salah")
	}

	// Monitoring ED
	code, o = call(h.GetExpiredDrugs, "", "stock_only=true&search=OBAT+UJI", nil)
	want("monitor ED", code, 200, o)
	items := o["data"].(map[string]interface{})["items"].([]interface{})
	if len(items) != 3 {
		t.Fatal("baris ED", len(items), items)
	}
	first := items[0].(map[string]interface{})
	if first["no_batch"] != true || first["current_stock"].(float64) != 3 {
		t.Fatal(first)
	}
	code, o = call(h.UpdateDrugExpiry, first["id"].(string), "", gin.H{"batch_number": "LAMA", "expired_date": day(90)})
	want("lengkapi batch", code, 200, o)
	code, o = call(h.UpdateDrugExpiry, items[1].(map[string]interface{})["id"].(string), "", gin.H{"batch_number": "EXP2", "expired_date": day(60)})
	want("koreksi ED", code, 200, o)
	code, o = call(h.GetExpiredDrugs, "", "stock_only=true", nil)
	t.Log(o["data"].(map[string]interface{})["metrics"])
	_, o = call(h.GetExpiredDrugs, "", "stock_only=true&search=OBAT+UJI", nil)
	for _, i := range o["data"].(map[string]interface{})["items"].([]interface{}) {
		r := i.(map[string]interface{})
		t.Log(r["batch_number"], r["expired_date_str"], r["days_remaining"], r["current_stock"])
	}
	// Dua obat / daftar
	code, o = call(h.GetItemExits, "", "", nil)
	want("daftar item keluar", code, 200, o)
	code, o = call(NewDashboardHandler().GetSummary, "", "", nil)
	want("dashboard", code, 200, o)
	t.Log("dashboard ED:", o["data"].(map[string]interface{})["expiring_critical_count"])
}
