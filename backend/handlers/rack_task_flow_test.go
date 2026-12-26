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

// Alur lengkap tugas rak di salinan database (TEST_DSN berisi "uji"):
// barang masuk dalam dus → tugas isi ulang → ambil → scan → rak berpindah → jual → tugas berikutnya.
func TestRackTaskFlow(t *testing.T) {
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
	if err := db.Order("created_at").First(&wh).Error; err != nil {
		t.Fatal(err)
	}
	var br models.Branch
	db.First(&br, "id = ?", wh.BranchID)
	var users []models.User
	db.Where("company_id = ? AND NOT is_owner AND is_active", br.CompanyID).Limit(2).Find(&users)
	if len(users) < 2 {
		t.Skip("butuh dua user")
	}
	userA, userB := users[0], users[1]

	// Fixture: obat 1 DUS = 10 STRIP, rak eceran E-01 (satuan dasar), rak dus D-01
	sfx := uuid.NewString()[:6]
	strip := models.Unit{CompanyID: br.CompanyID, Code: "S" + sfx, Name: "STRIP-" + sfx}
	dus := models.Unit{CompanyID: br.CompanyID, Code: "D" + sfx, Name: "DUS-" + sfx}
	db.Create(&strip)
	db.Create(&dus)
	p := models.Product{CompanyID: br.CompanyID, Code: "UJR-" + sfx, Name: "OBAT RAK UJI " + sfx, BaseUnitID: &strip.ID, Type: "BARANG", Rack: "E-01", Barcode: "UJR" + sfx}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&models.UnitConversion{ProductID: p.ID, FromUnitID: dus.ID, ToUnitID: strip.ID, Multiplier: 10})
	db.Create(&models.UnitRack{CompanyID: br.CompanyID, ProductID: p.ID, UnitID: dus.ID, Rack: "D-01"})

	notified := make(chan []uuid.UUID, 8)
	services.RackTaskNotify = func(ids []uuid.UUID) { notified <- ids }

	exp0, exp1 := time.Now().AddDate(0, 0, 100), time.Now().AddDate(0, 0, 400)
	mutate := func(m services.StockMutationParams) {
		t.Helper()
		m.CompanyID, m.BranchID, m.WarehouseID, m.ProductID, m.CreatedBy = br.CompanyID, wh.BranchID, wh.ID, p.ID, userA.ID
		if err := db.Transaction(func(tx *gorm.DB) error {
			_, err := services.MutateStock(tx, m)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	receive := func(batch string, exp time.Time, nDus float64) {
		t.Helper()
		e := exp
		mutate(services.StockMutationParams{UnitID: &dus.ID, DocType: "PURCHASE", DocNo: "UJR-IN", MovementType: "IN", Qty: nDus, UnitCost: 1000,
			BatchNumber: batch, ExpiredDate: &e, ExactBatch: true})
		services.AssignExpiryBarcode(db, wh.ID, p.ID, batch, &e)
	}
	label := func(batch string, exp time.Time) string { return services.BuildExpiryBarcode(batch, exp) }
	openTasks := func() []models.RackTask {
		var ts []models.RackTask
		db.Where("product_id = ? AND status IN ('BARU','DIAMBIL')", p.ID).Find(&ts)
		return ts
	}

	gin.SetMode(gin.TestMode)
	call := func(fn gin.HandlerFunc, user models.User, id string, body interface{}) (int, map[string]interface{}) {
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
	rackScanMinGap = 0 // tes menembak scan beruntun
	stateOf := func(o map[string]interface{}) map[string]interface{} {
		t.Helper()
		d, ok := o["data"].(map[string]interface{})
		if !ok {
			t.Fatalf("respons tanpa keadaan tugas: %v", o)
		}
		return d
	}
	remainders := func() int64 {
		var n int64
		db.Model(&models.OpenBoxRemainder{}).Where("product_id = ? AND qty > 0", p.ID).Count(&n)
		return n
	}
	scanMany := func(id string, user models.User, lbl string, n int) {
		t.Helper()
		for i := 0; i < n; i++ {
			code, o := call(ScanRackTask, user, id, gin.H{"code": lbl})
			expect("scan item", code, 200, o)
		}
	}
	layout := func() *services.RackLayout {
		t.Helper()
		l, err := services.LoadRackLayout(db, wh.ID, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}

	// 1. Barang masuk dalam dus (batch ED dekat lebih dulu) → tugas isi ulang eceran muncul otomatis
	receive("B0", exp0, 3)
	ts := openTasks()
	if len(ts) != 1 || ts[0].Status != "BARU" || ts[0].InstructedBatch != "B0" || ts[0].ToQty != 10 || ts[0].FromQty != 1 {
		t.Fatalf("tugas awal salah: %+v", ts)
	}
	task := ts[0]
	select {
	case ids := <-notified:
		if len(ids) != 1 || ids[0] != task.ID {
			t.Fatalf("notifikasi untuk tugas lain: %v", ids)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("notifikasi tidak dijadwalkan")
	}
	// batch ED lebih jauh masuk: tidak membuat tugas ganda, petunjuk tetap batch terdekat
	receive("B1", exp1, 2)
	if ts := openTasks(); len(ts) != 1 || ts[0].ID != task.ID || ts[0].InstructedBatch != "B0" {
		t.Fatalf("tugas ganda atau petunjuk berubah: %+v", ts)
	}
	if l := layout(); l.Total != 50 || l.Units[1].Qty != 50 {
		t.Fatalf("rak dus setelah masuk salah: %+v", l)
	}

	// 2. Daftar tugas untuk HP
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/rack-tasks", nil)
	c.Set("company_id", br.CompanyID)
	c.Set("branch_id", br.ID)
	c.Set("user_id", userA.ID)
	ListRackTasks(c)
	var list struct {
		Data []rackTaskView `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &list)
	var view *rackTaskView
	for i := range list.Data {
		if list.Data[i].ID == task.ID {
			view = &list.Data[i]
		}
	}
	if view == nil || view.ToRack != "E-01" || view.FromRack != "D-01" || view.RackQty != 0 || len(view.Candidates) != 2 || view.Candidates[0].BatchNumber != "B0" {
		t.Fatalf("tampilan tugas salah: %+v", view)
	}

	// 3. Ambil: yang pertama menang, yang kedua ditolak; yang bukan pemilik tidak bisa mengerjakan
	code, o := call(ClaimRackTask, userA, task.ID.String(), gin.H{})
	expect("ambil A", code, 200, o)
	code, o = call(ClaimRackTask, userB, task.ID.String(), gin.H{})
	expect("ambil B", code, 409, o, "sudah diambil")
	code, o = call(ReleaseRackTask, userB, task.ID.String(), gin.H{})
	expect("lepas oleh B", code, 409, o)
	code, o = call(StartRackTask, userB, task.ID.String(), gin.H{"product_barcode": p.Barcode, "boxes": 1})
	expect("mulai oleh B", code, 400, o, "belum anda ambil")
	code, o = call(CompleteRackTask, userB, task.ID.String(), gin.H{})
	expect("selesai oleh B", code, 400, o, "belum anda ambil")

	// 4. Sebelum mulai: scan dan selesai ditolak; mulai dengan data salah ditolak
	code, o = call(ScanRackTask, userA, task.ID.String(), gin.H{"code": label("B0", exp0)})
	expect("scan sebelum mulai", code, 400, o, "dulu")
	code, o = call(StartRackTask, userA, task.ID.String(), gin.H{"product_barcode": "SALAH123", "boxes": 1})
	expect("barcode obat salah", code, 400, o, "tidak sesuai")
	code, o = call(StartRackTask, userA, task.ID.String(), gin.H{"product_barcode": p.Barcode, "boxes": 0})
	expect("dus 0 tanpa sisa", code, 400, o, "minimal 1")
	code, o = call(StartRackTask, userA, task.ID.String(), gin.H{"product_barcode": p.Barcode, "boxes": 0.5})
	expect("dus pecahan", code, 400, o, "bilangan bulat")
	code, o = call(StartRackTask, userA, task.ID.String(), gin.H{"product_barcode": p.Barcode, "boxes": 9})
	expect("dus melebihi stok", code, 400, o, "hanya 5")
	code, o = call(StartRackTask, userA, task.ID.String(), gin.H{"product_barcode": p.Barcode, "boxes": 1})
	expect("mulai 1 dus", code, 200, o)
	if st := stateOf(o); st["target"].(float64) != 10 || st["per_box"].(float64) != 10 || st["required_batch"] != "B0" {
		t.Fatalf("keadaan setelah mulai salah: %+v", st)
	}
	code, o = call(CompleteRackTask, userA, task.ID.String(), gin.H{})
	expect("selesai tanpa scan", code, 400, o, "belum ada item")

	// 5. Validasi tiap scan
	code, o = call(ScanRackTask, userA, task.ID.String(), gin.H{"code": "991231NOBATCH"})
	expect("label tidak dikenal", code, 400, o, "tidak dikenal")
	code, o = call(ScanRackTask, userA, task.ID.String(), gin.H{"code": label("B1", exp1)})
	expect("batch ED lebih jauh tanpa laporan", code, 400, o, "B0")
	code, o = call(SkipRackBatch, userA, task.ID.String(), gin.H{"batch": "B0", "reason": "  "})
	expect("laporan tanpa alasan membatalkan", code, 200, o)
	code, o = call(ScanRackTask, userA, task.ID.String(), gin.H{"code": label("B1", exp1)})
	expect("masih ditolak", code, 400, o, "B0")
	if l := layout(); l.Units[0].Qty != 0 || l.Units[1].Qty != 50 {
		t.Fatalf("rak berubah padahal baru scan: %+v", l.Units)
	}
	// 10 scan batch terdekat: 3 pertama diketik, sisanya kamera; scan ke-11 ditolak; batalkan terakhir lalu scan lagi
	for i := 0; i < 10; i++ {
		src := "SCAN"
		if i < 3 {
			src = "KETIK"
		}
		code, o = call(ScanRackTask, userA, task.ID.String(), gin.H{"code": label("B0", exp0), "source": src})
		expect("scan item", code, 200, o)
	}
	code, o = call(ScanRackTask, userA, task.ID.String(), gin.H{"code": label("B0", exp0)})
	expect("scan melebihi target", code, 400, o, "sudah cukup")
	code, o = call(UndoRackScan, userA, task.ID.String(), gin.H{})
	expect("batalkan scan terakhir", code, 200, o)
	if st := stateOf(o); st["scanned"].(float64) != 9 {
		t.Fatalf("setelah undo harus 9: %+v", st)
	}
	code, o = call(ScanRackTask, userA, task.ID.String(), gin.H{"code": label("B0", exp0)})
	expect("scan lagi", code, 200, o)

	// 6. Selesai penuh: 10 strip pindah, tidak ada sisa dus terbuka
	code, o = call(CompleteRackTask, userA, task.ID.String(), gin.H{})
	expect("selesai", code, 200, o)
	if l := layout(); l.Total != 50 || l.Units[0].Qty != 10 || l.Units[1].Qty != 40 || l.Unplaced != 0 {
		t.Fatalf("rak sesudah isi ulang salah (saldo harus tetap 50): %+v", l)
	}
	var done models.RackTask
	db.First(&done, "id = ?", task.ID)
	if done.Status != "SELESAI" || done.DoneBy == nil || *done.DoneBy != userA.ID {
		t.Fatalf("status tugas salah: %+v", done)
	}
	var lg models.RackMovementLog
	db.Where("task_id = ?", task.ID).First(&lg)
	if lg.BatchNumber != "B0" || lg.Scanned != 10 || lg.Typed != 3 || lg.Partial || lg.Override || lg.ToQty != 10 || lg.FromQty != 1 || lg.UserID != userA.ID {
		t.Fatalf("log perpindahan salah: %+v", lg)
	}
	if n := remainders(); n != 0 {
		t.Fatalf("tidak boleh ada sisa dus terbuka: %v", n)
	}
	if len(openTasks()) != 0 {
		t.Fatalf("tugas baru muncul padahal rak eceran sudah terisi: %+v", openTasks())
	}
	code, o = call(CompleteRackTask, userA, task.ID.String(), gin.H{})
	expect("selesai dua kali", code, 400, o)

	// 7. Penjualan 8 strip → sisa eceran 2 (<= 3) → tugas berikutnya
	mutate(services.StockMutationParams{UnitID: &strip.ID, DocType: "SALE_INVOICE", DocNo: "UJR-OUT", MovementType: "OUT", Qty: 8, BatchNumber: "B0"})
	ts = openTasks()
	if len(ts) != 1 || ts[0].ID == task.ID || ts[0].RackQty != 2 {
		t.Fatalf("tugas sesudah penjualan salah: %+v", ts)
	}
	if l := layout(); l.Units[0].Qty != 2 || l.Total != 42 {
		t.Fatalf("rak sesudah penjualan salah: %+v", l)
	}
	mutate(services.StockMutationParams{UnitID: &strip.ID, DocType: "SALE_INVOICE", DocNo: "UJR-OUT2", MovementType: "OUT", Qty: 1, BatchNumber: "B0"})
	if got := openTasks(); len(got) != 1 || got[0].ID != ts[0].ID {
		t.Fatalf("tugas ganda: %+v", got)
	}
	select {
	case <-notified:
	case <-time.After(6 * time.Second):
		t.Fatal("tugas kedua tidak diberitahukan")
	}

	// 8. Lepas membuang progres scan dan diberitahukan lagi; lewati batch lebih dekat dengan alasan → override
	next := ts[0]
	code, o = call(ClaimRackTask, userB, next.ID.String(), gin.H{})
	expect("ambil B", code, 200, o)
	code, o = call(StartRackTask, userB, next.ID.String(), gin.H{"product_barcode": p.Barcode, "boxes": 1})
	expect("mulai B", code, 200, o)
	code, o = call(ScanRackTask, userB, next.ID.String(), gin.H{"code": label("B0", exp0)})
	expect("scan B", code, 200, o)
	code, o = call(ReleaseRackTask, userB, next.ID.String(), gin.H{})
	expect("lepas B", code, 200, o)
	var draft int64
	db.Model(&models.RackTaskScan{}).Where("task_id = ?", next.ID).Count(&draft)
	var rel models.RackTask
	db.First(&rel, "id = ?", next.ID)
	if draft != 0 || rel.StartedAt != nil || rel.Status != "BARU" {
		t.Fatalf("lepas harus membuang progres: scan %d, %+v", draft, rel)
	}
	select {
	case <-notified:
	case <-time.After(6 * time.Second):
		t.Fatal("tugas yang dilepas tidak diberitahukan ulang")
	}
	code, o = call(ClaimRackTask, userA, next.ID.String(), gin.H{})
	expect("ambil A (2)", code, 200, o)
	code, o = call(StartRackTask, userA, next.ID.String(), gin.H{"product_barcode": p.Barcode, "boxes": 1})
	expect("mulai A (2)", code, 200, o)
	code, o = call(ScanRackTask, userA, next.ID.String(), gin.H{"code": label("B1", exp1)})
	expect("batch jauh ditolak", code, 400, o, "B0")
	code, o = call(SkipRackBatch, userA, next.ID.String(), gin.H{"batch": "B0", "reason": "dus B0 sudah habis dibuka"})
	expect("lapor tidak ada", code, 200, o)
	for i := 0; i < 10; i++ {
		code, o = call(ScanRackTask, userA, next.ID.String(), gin.H{"code": label("B1", exp1)})
		expect("scan B1", code, 200, o)
	}
	code, o = call(CompleteRackTask, userA, next.ID.String(), gin.H{})
	expect("selesai dengan lewati", code, 200, o)
	var lg2 models.RackMovementLog
	db.Where("task_id = ?", next.ID).First(&lg2)
	if !lg2.Override || !strings.Contains(lg2.OverrideNote, "B0") || !strings.Contains(lg2.OverrideNote, "sudah habis") || lg2.BatchNumber != "B1" {
		t.Fatalf("override tidak tercatat: %+v", lg2)
	}
	if l := layout(); l.Units[0].Qty != 11 || l.Units[1].Qty != 30 || l.Total != 41 {
		t.Fatalf("rak sesudah isi ulang kedua salah: %+v", l)
	}

	// 9. Riwayat: 2 baris, 1 di antaranya override
	for _, tc := range []struct {
		q    string
		want int
	}{{"", 2}, {"override=1", 1}} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/rack-tasks/movements?product_id="+p.ID.String()+"&"+tc.q, nil)
		c.Set("company_id", br.CompanyID)
		c.Set("branch_id", br.ID)
		c.Set("user_id", userA.ID)
		RackMovements(c)
		var out struct {
			Data []map[string]interface{} `json:"data"`
		}
		json.Unmarshal(w.Body.Bytes(), &out)
		if len(out.Data) != tc.want {
			t.Fatalf("riwayat %q: %d baris, harus %d: %s", tc.q, len(out.Data), tc.want, w.Body.String())
		}
	}

	// 10. Selesai SEBAGIAN: buka 2 dus (target 20), scan 12 → hanya 12 pindah, sisa 8 tetap di dus terbuka batch B0
	mutate(services.StockMutationParams{UnitID: &strip.ID, DocType: "SALE_INVOICE", DocNo: "UJR-OUT3", MovementType: "OUT", Qty: 9, BatchNumber: "B1"})
	ts = openTasks()
	if len(ts) != 1 || ts[0].RackQty != 2 {
		t.Fatalf("tugas ke-3 salah: %+v", ts)
	}
	t3 := ts[0]
	code, o = call(ClaimRackTask, userA, t3.ID.String(), gin.H{})
	expect("ambil ke-3", code, 200, o)
	code, o = call(StartRackTask, userA, t3.ID.String(), gin.H{"product_barcode": p.Barcode, "boxes": 2})
	expect("mulai 2 dus", code, 200, o)
	if st := stateOf(o); st["target"].(float64) != 20 {
		t.Fatalf("target 2 dus harus 20: %+v", st)
	}
	scanMany(t3.ID.String(), userA, label("B0", exp0), 12)
	code, o = call(CompleteRackTask, userA, t3.ID.String(), gin.H{})
	expect("selesai sebagian", code, 200, o, "sisa dus terbuka")
	var lg3 models.RackMovementLog
	db.Where("task_id = ?", t3.ID).First(&lg3)
	if lg3.FromQty != 2 || lg3.ToQty != 12 || lg3.Scanned != 12 || !lg3.Partial {
		t.Fatalf("log sebagian salah: %+v", lg3)
	}
	if l := layout(); l.Units[0].Qty != 14 || l.Units[1].Qty != 18 || l.Total != 32 {
		t.Fatalf("rak sesudah selesai sebagian salah: %+v", l)
	}
	var rem models.OpenBoxRemainder
	db.Where("product_id = ? AND batch_number = ?", p.ID, "B0").First(&rem)
	if rem.Qty != 8 {
		t.Fatalf("sisa dus terbuka harus 8: %+v", rem)
	}

	// 11. Lanjut: sisa 8 muncul otomatis sebagai target; batch lain harus menunggu sisa habis; selesai sebagian lagi
	mutate(services.StockMutationParams{UnitID: &strip.ID, DocType: "SALE_INVOICE", DocNo: "UJR-OUT4", MovementType: "OUT", Qty: 12, BatchNumber: "B0"})
	ts = openTasks()
	if len(ts) != 1 || ts[0].InstructedBatch != "B0" {
		t.Fatalf("tugas ke-4 harus menunjuk sisa dus terbuka B0: %+v", ts)
	}
	t4 := ts[0]
	code, o = call(ClaimRackTask, userA, t4.ID.String(), gin.H{})
	expect("ambil ke-4", code, 200, o)
	code, o = call(StartRackTask, userA, t4.ID.String(), gin.H{"product_barcode": p.Barcode, "boxes": 0})
	expect("mulai hanya sisa", code, 200, o)
	if st := stateOf(o); st["target"].(float64) != 8 || st["remainder_total"].(float64) != 8 {
		t.Fatalf("target harus sisa 8: %+v", st)
	}
	code, o = call(ScanRackTask, userA, t4.ID.String(), gin.H{"code": label("B1", exp1)})
	expect("batch lain sebelum sisa habis", code, 400, o, "sisa dus terbuka")
	scanMany(t4.ID.String(), userA, label("B0", exp0), 3)
	code, o = call(CompleteRackTask, userA, t4.ID.String(), gin.H{})
	expect("selesai sebagian ke-2", code, 200, o)
	db.Where("product_id = ? AND batch_number = ?", p.ID, "B0").First(&rem)
	if rem.Qty != 5 {
		t.Fatalf("sisa harus 5: %+v", rem)
	}

	// 12. Sisa 5 dihabiskan + 1 dus baru (target 15) → semua habis, baris sisa dihapus
	receive("B0", exp0, 2)
	mutate(services.StockMutationParams{UnitID: &strip.ID, DocType: "SALE_INVOICE", DocNo: "UJR-OUT5", MovementType: "OUT", Qty: 3, BatchNumber: "B0"})
	ts = openTasks()
	if len(ts) != 1 {
		t.Fatalf("tugas ke-5 tidak terbentuk: %+v", ts)
	}
	t5 := ts[0]
	code, o = call(ClaimRackTask, userA, t5.ID.String(), gin.H{})
	expect("ambil ke-5", code, 200, o)
	code, o = call(StartRackTask, userA, t5.ID.String(), gin.H{"product_barcode": p.Barcode, "boxes": 1})
	expect("mulai sisa + 1 dus", code, 200, o)
	if st := stateOf(o); st["target"].(float64) != 15 {
		t.Fatalf("target harus 15: %+v", st)
	}
	scanMany(t5.ID.String(), userA, label("B0", exp0), 15)
	code, o = call(ScanRackTask, userA, t5.ID.String(), gin.H{"code": label("B0", exp0)})
	expect("scan ke-16", code, 400, o, "sudah cukup")
	code, o = call(CompleteRackTask, userA, t5.ID.String(), gin.H{})
	expect("selesai penuh", code, 200, o)
	if n := remainders(); n != 0 {
		t.Fatalf("sisa dus terbuka harus habis: %v", n)
	}
	var lg5 models.RackMovementLog
	db.Where("task_id = ?", t5.ID).First(&lg5)
	if lg5.FromQty != 1 || lg5.ToQty != 15 || lg5.Partial {
		t.Fatalf("log ke-5 salah: %+v", lg5)
	}
}
