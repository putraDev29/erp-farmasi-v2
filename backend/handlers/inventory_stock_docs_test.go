package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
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
	"github.com/xuri/excelize/v2"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type uploadBody struct {
	data  []byte
	ctype string
}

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
	if err := database.MigrateDB(db); err != nil {
		t.Fatal(err)
	}
	var from, to models.Warehouse
	db.First(&from, "name = 'Gudang Utama'")
	db.First(&to, "name = 'Gudang Apotek' AND branch_id = ?", from.BranchID)
	var br models.Branch
	db.First(&br, "id = ?", from.BranchID)
	var u models.User
	db.First(&u, "NOT is_owner")
	roles := []string{"Gudang"}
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
		c.Set("roles", roles)
		if f, ok := body.(uploadBody); ok {
			c.Request = httptest.NewRequest("POST", "/x", bytes.NewReader(f.data))
			c.Request.Header.Set("Content-Type", f.ctype)
		}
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
	code, o = call(h.CreateTransfer, "", "", gin.H{"from_warehouse_id": from.ID, "to_warehouse_id": to.ID, "receive_now": true, "items": []gin.H{{"product_id": p.ID, "qty": 4, "batch_number": "GOOD"}, {"product_id": p.ID, "qty": 2, "batch_number": ""}, {"product_id": p.ID, "qty": 12}}})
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
	code, o = call(h.GetExpiredDrugs, "", "stock_only=true&search="+p.Code, nil)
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
	_, o = call(h.GetExpiredDrugs, "", "stock_only=true&search="+p.Code, nil)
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

	// ===== Karantina =====
	batchID := func(wh uuid.UUID, b string) string {
		var x models.ProductBatch
		db.First(&x, "warehouse_id = ? AND product_id = ? AND batch_number = ?", wh, p.ID, b)
		return x.ID.String()
	}
	quar := func(wh uuid.UUID, b string) float64 {
		var x models.ProductBatch
		db.First(&x, "warehouse_id = ? AND product_id = ? AND batch_number = ?", wh, p.ID, b)
		return x.QuarantineQty
	}
	good := batchID(from.ID, "GOOD")
	code, o = call(h.HoldQuarantine, "", "", gin.H{"items": []gin.H{{"batch_id": good, "qty": 21}}, "reason": "RUSAK"})
	want("karantina lebih", code, 400, o)
	code, o = call(h.HoldQuarantine, "", "", gin.H{"items": []gin.H{{"batch_id": good, "qty": 15}}, "reason": "RUSAK"})
	want("karantina", code, 200, o)
	attachStock(&pp, from.ID, uuid.Nil)
	if pp.AvailableStock != 16 || pp.ExpiredStock != 15 {
		t.Fatal("stok jual setelah karantina", pp.AvailableStock, pp.ExpiredStock)
	}
	if b, e := sell(16, ""); e != nil || len(b) != 3 {
		t.Fatal("jual sisa di luar karantina", b, e)
	}
	for _, x := range []struct {
		q float64
		b string
	}{{17, ""}, {6, "GOOD"}} {
		_, e := sell(x.q, x.b)
		t.Log("jual ditolak:", e)
		if e == nil {
			t.Fatal("karantina harus menolak")
		}
	}
	for _, it := range []gin.H{{"product_id": p.ID, "qty": 6, "batch_number": "GOOD"}, {"product_id": p.ID, "qty": 17}} {
		code, o = call(h.CreateTransfer, "", "", gin.H{"from_warehouse_id": from.ID, "to_warehouse_id": to.ID, "items": []gin.H{it}})
		want("transfer karantina", code, 400, o)
	}
	code, o = call(h.ReleaseQuarantine, "", "", gin.H{"items": []gin.H{{"batch_id": good, "qty": 10}}})
	want("lepas tanpa keterangan", code, 400, o)
	code, o = call(h.ReleaseQuarantine, "", "", gin.H{"items": []gin.H{{"batch_id": good, "qty": 10}}, "notes": "lolos periksa"})
	want("lepas", code, 200, o)
	ph := NewPharmacyHandler()
	code, o = call(ph.CreateDestruction, "", "", gin.H{"warehouse_id": from.ID, "pharmacist": "A", "witness1": "B", "items": []gin.H{{"product_id": p.ID, "batch_number": "GOOD", "qty": 2}}})
	want("pemusnahan ambil karantina", code, 201, o)
	if quar(from.ID, "GOOD") != 3 {
		t.Fatal("karantina setelah musnah", quar(from.ID, "GOOD"))
	}
	code, o = call(h.CreateItemExit, "", "", gin.H{"warehouse_id": from.ID, "reason": "Sampel", "items": []gin.H{{"product_id": p.ID, "qty": 1, "batch_number": "GOOD"}}})
	want("item keluar bukan karantina", code, 201, o)
	if quar(from.ID, "GOOD") != 3 {
		t.Fatal("item keluar mengurangi karantina")
	}
	for _, f := range []gin.HandlerFunc{h.GetQuarantine, h.GetQuarantineLogs, h.GetBatches, h.GetMinimumStock, h.CheckBalances, h.GetStockBalances, h.GetCostCorrections} {
		code, o = call(f, "", "warehouse_id="+from.ID.String(), nil)
		want("daftar", code, 200, o)
	}
	// saldo: GOOD 17 (karantina 3), EXP2 8, LAMA 3 = 28

	// ===== Transfer: kirim, terima, selisih =====
	send := func(q float64) (string, string) {
		code, o := call(h.CreateTransfer, "", "", gin.H{"from_warehouse_id": from.ID, "to_warehouse_id": to.ID, "items": []gin.H{{"product_id": p.ID, "qty": q, "batch_number": "GOOD"}}})
		want("kirim", code, 201, o)
		id := idOf(o)
		var it models.WarehouseTransferItem
		db.First(&it, "transfer_id = ?", id)
		return id, it.ID.String()
	}
	check := func(name string, a, b float64) {
		t.Helper()
		x, _, _ := state(from.ID)
		y, _, _ := state(to.ID)
		if x != a || y != b {
			t.Fatalf("%s: asal %v (harus %v), tujuan %v (harus %v)", name, x, a, y, b)
		}
	}
	id, item := send(6)
	check("terkirim", 22, 0)
	code, o = call(h.ReceiveTransfer, id, "", gin.H{"items": []gin.H{{"id": item, "received_qty": 7}}})
	want("terima lebih", code, 400, o)
	code, o = call(h.ReceiveTransfer, id, "", gin.H{"items": []gin.H{{"id": item, "received_qty": 4}}})
	want("selisih tanpa pilihan", code, 400, o)
	check("belum diterima", 22, 0)
	code, o = call(h.ReceiveTransfer, id, "", gin.H{"items": []gin.H{{"id": item, "received_qty": 4}}, "shortage_action": "RETURN", "notes": "tidak termuat"})
	want("terima, selisih kembali", code, 200, o)
	check("selisih kembali", 24, 4)
	code, o = call(h.ReceiveTransfer, id, "", gin.H{"items": []gin.H{{"id": item, "received_qty": 4}}})
	want("terima dua kali", code, 400, o)
	code, o = call(h.DeleteTransfer, id, "reason=salah+gudang", nil)
	want("batal setelah selisih kembali", code, 200, o)
	check("batal RETURN", 28, 0)
	id, item = send(5)
	code, o = call(h.ReceiveTransfer, id, "", gin.H{"items": []gin.H{{"id": item, "received_qty": 3}}, "shortage_action": "LOSS", "notes": "pecah di jalan"})
	want("terima, selisih hilang", code, 200, o)
	check("hilang", 23, 3)
	var lossJ int64
	db.Raw("SELECT COUNT(*) FROM journals j JOIN warehouse_transfers t ON t.transfer_no = j.ref_no WHERE t.id = ? AND j.total_debit = j.total_credit AND j.total_debit > 0", id).Scan(&lossJ)
	code, o = call(h.DeleteTransfer, id, "reason=salah+gudang", nil)
	want("batal setelah hilang", code, 200, o)
	check("batal LOSS", 28, 0)
	var lossJ2 int64
	db.Raw("SELECT COUNT(*) FROM journals j JOIN warehouse_transfers t ON t.transfer_no = j.ref_no WHERE t.id = ? AND j.total_debit = j.total_credit", id).Scan(&lossJ2)
	if lossJ != 1 || lossJ2 != 2 {
		t.Fatal("jurnal selisih transfer", lossJ, lossJ2)
	}
	id, _ = send(2)
	code, o = call(h.DeleteTransfer, id, "reason=tidak+jadi", nil)
	want("batal sebelum diterima", code, 200, o)
	check("batal SENT", 28, 0)

	// ===== Stock Opname =====
	mk := func(exp int) string {
		code, o := call(h.CreateStockOpname, "", "", gin.H{"warehouse_id": from.ID, "product_ids": []uuid.UUID{p.ID}})
		want("buat lembar", code, exp, o)
		if exp != 201 {
			return ""
		}
		return idOf(o)
	}
	sheet := func(id string) map[string]map[string]interface{} {
		_, o := call(h.GetStockOpname, id, "", nil)
		out := map[string]map[string]interface{}{}
		for _, r := range o["data"].(map[string]interface{})["rows"].([]interface{}) {
			m := r.(map[string]interface{})
			out[m["batch_number"].(string)] = m
		}
		return out
	}
	opn := mk(201)
	mk(400) // obat sama masih di lembar terbuka
	rows := sheet(opn)
	if len(rows) != 3 || rows["GOOD"]["system_qty"].(float64) != 17 {
		t.Fatal("lembar", rows)
	}
	code, o = call(h.SubmitStockOpname, opn, "", nil)
	want("ajukan kosong", code, 400, o)
	code, o = call(h.SaveOpnameItems, opn, "", gin.H{"items": []gin.H{{"id": rows["GOOD"]["id"], "physical_qty": 15}, {"product_id": p.ID, "batch_number": "BARU", "expired_date": day(400), "physical_qty": 4}}})
	want("hitung", code, 200, o)
	// barang keluar setelah dihitung: selisih tetap -2
	code, o = call(h.CreateItemExit, "", "", gin.H{"warehouse_id": from.ID, "reason": "Sampel", "items": []gin.H{{"product_id": p.ID, "qty": 1, "batch_number": "GOOD"}}})
	want("keluar saat opname", code, 201, o)

	// Excel: unduh, isi EXP2 = 8 (cocok), tambah satu baris batch salah, lalu benar
	w := httptest.NewRecorder()
	cx, _ := gin.CreateTestContext(w)
	cx.Request = httptest.NewRequest("GET", "/x", nil)
	cx.Params = gin.Params{{Key: "id", Value: opn}}
	cx.Set("company_id", br.CompanyID)
	cx.Set("branch_id", br.ID)
	cx.Set("user_id", u.ID)
	h.ExportStockOpname(cx)
	up := func(edit func(f *excelize.File)) uploadBody {
		f, err := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		edit(f)
		buf, _ := f.WriteToBuffer()
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		fw, _ := mw.CreateFormFile("file", "x.xlsx")
		fw.Write(buf.Bytes())
		mw.Close()
		return uploadBody{b.Bytes(), mw.FormDataContentType()}
	}
	fill := func(f *excelize.File, batch string, v interface{}) {
		rs, _ := f.GetRows("Opname")
		for i, r := range rs {
			if len(r) > 4 && r[4] == batch {
				f.SetCellValue("Opname", fmt.Sprintf("I%d", i+1), v)
				return
			}
		}
		t.Fatal("batch tidak ada di Excel", batch)
	}
	code, o = call(h.ImportStockOpname, opn, "", up(func(f *excelize.File) { fill(f, "EXP2", "delapan") }))
	want("impor salah", code, 400, o)
	code, o = call(h.ImportStockOpname, opn, "", up(func(f *excelize.File) {
		fill(f, "EXP2", 8)
		fill(f, "GOOD", 14)
		f.SetCellStr("Opname", "B10", p.Code)
		f.SetCellStr("Opname", "E10", "XLS")
		f.SetCellStr("Opname", "F10", "31/12/2028")
		f.SetCellValue("Opname", "I10", 1.5)
	}))
	want("impor", code, 200, o)
	rows = sheet(opn)
	t.Log("GOOD", rows["GOOD"]["difference_qty"], rows["GOOD"]["needs_recount"], "EXP2", rows["EXP2"]["difference_qty"], "XLS", rows["XLS"]["physical_qty"], rows["XLS"]["expired_date"])
	if rows["GOOD"]["needs_recount"] != true {
		t.Fatal("GOOD bergerak sejak lembar dibuat, harus dihitung ulang")
	}
	code, o = call(h.SubmitStockOpname, opn, "", nil)
	want("ajukan perlu hitung ulang", code, 400, o)
	code, o = call(h.SaveOpnameItems, opn, "", gin.H{"items": []gin.H{{"id": rows["GOOD"]["id"], "physical_qty": 14}}})
	want("hitung ulang", code, 200, o)
	code, o = call(h.ApproveStockOpname, opn, "", nil)
	want("setujui draft", code, 400, o)
	code, o = call(h.SubmitStockOpname, opn, "", nil)
	want("ajukan", code, 200, o)
	code, o = call(h.ApproveStockOpname, opn, "", nil)
	want("setujui sendiri", code, 400, o)
	code, o = call(h.RejectStockOpname, opn, "", gin.H{"note": "periksa lagi"})
	want("kembalikan", code, 200, o)
	code, o = call(h.SubmitStockOpname, opn, "", nil)
	want("ajukan lagi", code, 200, o)
	roles = []string{"SuperAdmin"}
	code, o = call(h.ApproveStockOpname, opn, "", nil)
	want("setujui", code, 200, o)
	b3, m3, _ := state(from.ID)
	t.Log("setelah opname", b3, m3)
	// GOOD 17-1-2=14, EXP2 8, LAMA 3 (tidak dihitung), BARU 4, XLS 1.5
	if b3 != 30.5 || m3["GOOD"] != 14 || m3["LAMA"] != 3 || m3["BARU"] != 4 || m3["XLS"] != 1.5 {
		t.Fatal("hasil opname salah")
	}
	code, o = call(h.ApproveStockOpname, opn, "", nil)
	want("setujui dua kali", code, 400, o)
	code, o = call(h.CancelStockOpname, opn, "reason=salah+hitung", nil)
	want("batal setelah selesai", code, 400, o)
	var oj struct{ N, D, C float64 }
	db.Raw("SELECT COUNT(*) n, SUM(total_debit) d, SUM(total_credit) c FROM journals j JOIN stock_opnames s ON s.opname_no = j.ref_no WHERE s.id = ?", opn).Scan(&oj)
	if oj.N != 1 || oj.D != oj.C || oj.D <= 0 {
		t.Fatal("jurnal opname", oj)
	}
	op2 := mk(201)
	code, o = call(h.CancelStockOpname, op2, "reason=tidak+jadi", nil)
	want("batal lembar", code, 200, o)
	code, o = call(h.GetStockOpnames, "", "", nil)
	want("daftar opname", code, 200, o)

	// ===== Koreksi HPP =====
	_, _, cost := state(from.ID)
	code, o = call(h.CreateCostCorrection, "", "", gin.H{"warehouse_id": from.ID, "product_id": p.ID, "old_cost": cost + 5, "new_cost": 500, "reason": "salah harga"})
	want("HPP kedaluwarsa", code, 400, o)
	code, o = call(h.CreateCostCorrection, "", "", gin.H{"warehouse_id": from.ID, "product_id": p.ID, "old_cost": cost, "new_cost": 500, "reason": "salah harga"})
	want("koreksi HPP", code, 201, o)
	if _, _, c := state(from.ID); c != 500 {
		t.Fatal("HPP", c)
	}
	t.Log("selisih nilai", o["data"].(map[string]interface{})["diff_value"])

	// ===== Perbaikan kartu stok: saldo tidak berubah =====
	var diffs []balanceDiff
	diffs, err = balanceDiffs(db, " AND sb.warehouse_id = ?", from.ID)
	if err != nil || len(diffs) == 0 {
		t.Fatal("data asli punya 4 selisih kartu", err)
	}
	ids := []uuid.UUID{}
	for _, d := range diffs {
		ids = append(ids, d.ID)
		t.Log(d.ProductName, d.Balance, d.Card, d.Batched)
	}
	code, o = call(h.FixStockBalances, "", "", gin.H{"ids": ids, "reason": "data awal tanpa kartu"})
	want("lengkapi kartu", code, 200, o)
	after, _ := balanceDiffs(db, " AND sb.warehouse_id = ?", from.ID)
	if len(after) != 0 {
		t.Fatal("masih selisih", after)
	}
	for _, d := range diffs {
		var q float64
		db.Raw("SELECT qty FROM stock_balances WHERE id = ?", d.ID).Scan(&q)
		if q != d.Balance {
			t.Fatal("saldo berubah", d, q)
		}
	}
	stockOpnameQuarantineV4()
	var perms []struct {
		Name, Module                string
		CanOpen, CanCreate, CanEdit bool
	}
	db.Raw("SELECT r.name, m.module, m.can_open, m.can_create, m.can_edit FROM role_module_permissions m JOIN roles r ON r.id = m.role_id WHERE m.module IN ('Karantina Stok', 'Persetujuan Stok Opname', 'Stok Opname') AND m.can_open ORDER BY 1, 2").Scan(&perms)
	t.Log(perms)
}
