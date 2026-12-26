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

// Isi ulang rak dengan scan dus + jumlah item diinput (tanpa scan tiap item), dan campuran scan + input.
func TestRackBoxInputFlow(t *testing.T) {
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
	db.Where("company_id = ? AND NOT is_owner AND is_active", br.CompanyID).First(&user)

	sfx := uuid.NewString()[:6]
	strip := models.Unit{CompanyID: br.CompanyID, Code: "S" + sfx, Name: "STRIP-" + sfx}
	dus := models.Unit{CompanyID: br.CompanyID, Code: "D" + sfx, Name: "DUS-" + sfx}
	db.Create(&strip)
	db.Create(&dus)
	p := models.Product{CompanyID: br.CompanyID, Code: "UJB-" + sfx, Name: "OBAT BOX UJI " + sfx, BaseUnitID: &strip.ID, Type: "BARANG", Rack: "E-09", Barcode: "UJB" + sfx}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&models.UnitConversion{ProductID: p.ID, FromUnitID: dus.ID, ToUnitID: strip.ID, Multiplier: 10})
	services.RackTaskNotify = func(ids []uuid.UUID) {}
	rackScanMinGap = 0

	exp0 := time.Now().AddDate(0, 0, 100)
	if err := db.Transaction(func(tx *gorm.DB) error {
		e := exp0
		_, err := services.MutateStock(tx, services.StockMutationParams{CompanyID: br.CompanyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: p.ID, CreatedBy: user.ID,
			UnitID: &dus.ID, DocType: "PURCHASE", DocNo: "UJB-IN", MovementType: "IN", Qty: 3, UnitCost: 1000, BatchNumber: "B0", ExpiredDate: &e, ExactBatch: true})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e0 := exp0
	services.AssignExpiryBarcode(db, wh.ID, p.ID, "B0", &e0)
	label := services.BuildExpiryBarcode("B0", exp0)

	gin.SetMode(gin.TestMode)
	call := func(fn gin.HandlerFunc, id string, body interface{}) (int, map[string]interface{}) {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		b, _ := json.Marshal(body)
		c.Request = httptest.NewRequest("POST", "/x", bytes.NewReader(b))
		c.Params = gin.Params{{Key: "id", Value: id}}
		c.Set("company_id", br.CompanyID)
		c.Set("branch_id", br.ID)
		c.Set("user_id", user.ID)
		c.Set("username", "uji")
		c.Set("roles", []string{"Gudang"})
		fn(c)
		var out map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	expect := func(name string, code, want int, out map[string]interface{}, contains ...string) {
		t.Helper()
		t.Logf("%s → %d %v", name, code, out["message"])
		if code != want {
			t.Fatalf("%s: %d, harus %d: %v", name, code, want, out)
		}
		for _, s := range contains {
			if !strings.Contains(strings.ToLower(out["message"].(string)), strings.ToLower(s)) {
				t.Fatalf("%s: pesan %q harus memuat %q", name, out["message"], s)
			}
		}
	}
	var task models.RackTask
	if err := db.Where("product_id = ? AND status IN ('BARU','DIAMBIL')", p.ID).First(&task).Error; err != nil {
		t.Fatalf("tugas tidak terbentuk: %v", err)
	}
	id := task.ID.String()
	code, o := call(ClaimRackTask, id, gin.H{})
	expect("ambil", code, 200, o)
	code, o = call(StartRackTask, id, gin.H{"product_barcode": p.Barcode, "boxes": 2})
	expect("mulai 2 dus", code, 200, o)

	// jumlah diinput sebelum scan dus ditolak
	code, o = call(InputRackQty, id, gin.H{"batch": "B0", "qty": 5})
	expect("input tanpa scan dus", code, 400, o, "scan label dus")
	// scan dus: maksimal sebanyak dus yang dibuka
	code, o = call(ScanRackTask, id, gin.H{"code": label, "kind": "BOX"})
	expect("scan dus 1", code, 200, o)
	code, o = call(ScanRackTask, id, gin.H{"code": "991231NOBATCH", "kind": "BOX"})
	expect("scan dus label asing", code, 400, o, "tidak dikenal")
	// 1 dus = 10 strip: 15 melebihi isi dus yang sudah di-scan
	code, o = call(InputRackQty, id, gin.H{"batch": "B0", "qty": 15})
	expect("input melebihi isi dus", code, 400, o, "melebihi isi dus")
	// campuran: 3 item di-scan + 7 diinput
	for i := 0; i < 3; i++ {
		code, o = call(ScanRackTask, id, gin.H{"code": label})
		expect("scan item", code, 200, o)
	}
	code, o = call(InputRackQty, id, gin.H{"batch": "B0", "qty": 8})
	expect("input 3+8 melebihi 10", code, 400, o, "melebihi isi dus")
	code, o = call(InputRackQty, id, gin.H{"batch": "B0", "qty": 7})
	expect("input 7", code, 200, o)
	d := o["data"].(map[string]interface{})
	if d["scanned"].(float64) != 10 || d["input_total"].(float64) != 7 || d["boxes_scanned"].(float64) != 1 {
		t.Fatalf("keadaan salah: %v", d)
	}
	// mengganti isian batch yang sama (bukan menambah)
	code, o = call(InputRackQty, id, gin.H{"batch": "B0", "qty": 5})
	expect("ganti input jadi 5", code, 200, o)
	if o["data"].(map[string]interface{})["scanned"].(float64) != 8 {
		t.Fatalf("isian harus diganti, bukan ditambah: %v", o["data"])
	}
	code, o = call(InputRackQty, id, gin.H{"batch": "B0", "qty": 7})
	expect("input 7 lagi", code, 200, o)

	code, o = call(CompleteRackTask, id, gin.H{})
	expect("selesai", code, 200, o, "tidak di-scan satu per satu", "kemungkinan terjadi kesalahan")

	var lg models.RackMovementLog
	if err := db.Where("task_id = ? AND type = 'REPLENISH'", task.ID).First(&lg).Error; err != nil || lg.Scanned != 3 || lg.Input != 7 || lg.ToQty != 10 {
		t.Fatalf("log harus scan 3 + input 7 = 10: %+v err=%v", lg, err)
	}
	l, err := services.LoadRackLayout(db, wh.ID, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("rak setelah selesai: %+v", l.Units)

	// jual 9 strip dari rak → sisa rak 1 → tugas isi ulang berikutnya
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, err := services.MutateStock(tx, services.StockMutationParams{CompanyID: br.CompanyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: p.ID, CreatedBy: user.ID,
			UnitID: &strip.ID, DocType: "SALE_INVOICE", DocNo: "UJB-SALE", MovementType: "OUT", Qty: 9, BatchNumber: "B0", StrictBatch: true})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// tugas berikutnya: input tanpa scan item sama sekali (barcode ikut dus), 2 dus
	var next models.RackTask
	if err := db.Where("product_id = ? AND status IN ('BARU','DIAMBIL')", p.ID).First(&next).Error; err != nil {
		t.Skipf("tidak ada tugas lanjutan (rak masih di atas batas): %v", err)
	}
	nid := next.ID.String()
	call(ClaimRackTask, nid, gin.H{})
	code, o = call(StartRackTask, nid, gin.H{"product_barcode": p.Barcode, "boxes": 2})
	expect("mulai lanjutan", code, 200, o)
	code, o = call(ScanRackTask, nid, gin.H{"code": label, "kind": "BOX"})
	expect("scan dus 1", code, 200, o)
	code, o = call(InputRackQty, nid, gin.H{"batch": "B0", "qty": 20})
	expect("input 20 baru 1 dus", code, 400, o, "melebihi isi dus")
	code, o = call(ScanRackTask, nid, gin.H{"code": label, "kind": "BOX"})
	expect("scan dus 2", code, 200, o)
	code, o = call(ScanRackTask, nid, gin.H{"code": label, "kind": "BOX"})
	expect("scan dus 3 melebihi", code, 400, o, "sudah sebanyak")
	code, o = call(InputRackQty, nid, gin.H{"batch": "B0", "qty": 20})
	expect("input 20", code, 200, o)
	code, o = call(CompleteRackTask, nid, gin.H{})
	expect("selesai tanpa scan item", code, 200, o, "20 item tidak di-scan")
}
