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

// Tugas kedaluwarsa ditutup otomatis, dan peringatan stok (rak menipis tanpa dus) dibuka / ditutup sendiri.
func TestRackStaleTasksAndAlerts(t *testing.T) {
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
	p := models.Product{CompanyID: br.CompanyID, Code: "UJS-" + sfx, Name: "OBAT STALE " + sfx, BaseUnitID: &strip.ID, Type: "BARANG", Rack: "E-02", Barcode: "UJS" + sfx}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&models.UnitConversion{ProductID: p.ID, FromUnitID: dus.ID, ToUnitID: strip.ID, Multiplier: 10})
	db.Create(&models.UnitRack{CompanyID: br.CompanyID, ProductID: p.ID, UnitID: dus.ID, Rack: "D-02"})

	// Notifikasi dicatat (jalan di goroutine, 2 detik sesudah commit)
	cancelled := make(chan []uuid.UUID, 8)
	alerted := make(chan []uuid.UUID, 8)
	services.RackTaskNotify = func([]uuid.UUID) {}
	services.RackTaskCancelNotify = func(ids []uuid.UUID) { cancelled <- ids }
	services.RackAlertNotify = func(ids []uuid.UUID) { alerted <- ids }

	exp := time.Now().AddDate(0, 0, 200)
	mutate := func(unit uuid.UUID, mv, doc string, qty float64) {
		t.Helper()
		e := exp
		if err := db.Transaction(func(tx *gorm.DB) error {
			_, err := services.MutateStock(tx, services.StockMutationParams{CompanyID: br.CompanyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: p.ID,
				CreatedBy: user.ID, UnitID: &unit, DocType: doc, DocNo: "UJS", MovementType: mv, Qty: qty, UnitCost: 1000, BatchNumber: "S0", ExpiredDate: &e, ExactBatch: true})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	openTasks := func() []models.RackTask {
		var ts []models.RackTask
		db.Where("product_id = ? AND status IN ('BARU','DIAMBIL')", p.ID).Find(&ts)
		return ts
	}
	openAlerts := func() []models.RackStockAlert {
		var as []models.RackStockAlert
		db.Where("product_id = ? AND status = 'BUKA'", p.ID).Find(&as)
		return as
	}
	last := func() models.RackTask {
		var tk models.RackTask
		db.Where("product_id = ?", p.ID).Order("created_at DESC").First(&tk)
		return tk
	}
	waitIDs := func(ch chan []uuid.UUID, what string) []uuid.UUID {
		t.Helper()
		select {
		case ids := <-ch:
			return ids
		case <-time.After(6 * time.Second):
			t.Fatalf("notifikasi %s tidak dijadwalkan", what)
			return nil
		}
	}

	// 1. Satu dus masuk → tugas isi ulang, belum ada peringatan (masih ada dus untuk dibuka)
	mutate(dus.ID, "IN", "PURCHASE", 1)
	if len(openTasks()) != 1 || len(openAlerts()) != 0 {
		t.Fatalf("awal salah: tugas %d, peringatan %d", len(openTasks()), len(openAlerts()))
	}
	first := openTasks()[0]

	// 2. Seluruh stok terjual → dus sumber habis: tugas ditutup otomatis + peringatan stok untuk Purchasing & Admin
	mutate(strip.ID, "OUT", "SALE_INVOICE", 10)
	if len(openTasks()) != 0 {
		t.Fatalf("tugas harus ditutup, masih terbuka: %+v", openTasks())
	}
	var closed models.RackTask
	db.First(&closed, "id = ?", first.ID)
	if closed.Status != models.RackTaskCancel || !strings.Contains(closed.CancelNote, "habis") || closed.CancelledAt == nil {
		t.Fatalf("tugas tidak ditutup dengan benar: %+v", closed)
	}
	if ids := waitIDs(cancelled, "tugas batal"); len(ids) != 1 || ids[0] != first.ID {
		t.Fatalf("notifikasi batal untuk tugas lain: %v", ids)
	}
	al := openAlerts()
	if len(al) != 1 || al[0].UnitID != strip.ID || al[0].RackQty != 0 {
		t.Fatalf("peringatan stok harus terbuka sekali: %+v", al)
	}
	if ids := waitIDs(alerted, "peringatan"); len(ids) != 1 || ids[0] != al[0].ID {
		t.Fatalf("notifikasi peringatan salah: %v", ids)
	}
	t.Logf("tugas ditutup: %q; peringatan: rak %g, total %g", closed.CancelNote, al[0].RackQty, al[0].TotalQty)

	// 3. Transaksi lain saat kondisi sama tidak menggandakan peringatan
	mutate(strip.ID, "IN", "ITEM_IN", 1)
	mutate(strip.ID, "OUT", "SALE_INVOICE", 1)
	if len(openAlerts()) != 1 {
		t.Fatalf("peringatan ganda: %+v", openAlerts())
	}

	// 4. Dus masuk lagi → peringatan tertutup sendiri, tugas isi ulang baru dibuat
	mutate(dus.ID, "IN", "PURCHASE", 2)
	if len(openAlerts()) != 0 {
		t.Fatalf("peringatan harus tertutup: %+v", openAlerts())
	}
	var resolved models.RackStockAlert
	db.Where("product_id = ? AND status = 'SELESAI'", p.ID).First(&resolved)
	if resolved.ResolvedAt == nil {
		t.Fatalf("peringatan selesai tanpa waktu: %+v", resolved)
	}
	second := last()
	if second.Status != models.RackTaskNew || second.ID == first.ID {
		t.Fatalf("tugas baru tidak terbentuk: %+v", second)
	}

	// 5. Tugas sedang dikerjakan petugas, lalu semua dus terjual → tetap ditutup, dan menyelesaikannya ditolak
	db.Model(&models.RackTask{}).Where("id = ?", second.ID).Updates(map[string]interface{}{"status": models.RackTaskClaimed, "claimed_by": user.ID, "claimed_by_name": "Uji"})
	mutate(strip.ID, "OUT", "SALE_INVOICE", 20)
	var c2 models.RackTask
	db.First(&c2, "id = ?", second.ID)
	if c2.Status != models.RackTaskCancel {
		t.Fatalf("tugas yang sedang dikerjakan harus ditutup karena dus habis: %+v", c2)
	}
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	b, _ := json.Marshal(gin.H{"product_barcode": p.Barcode})
	c.Request = httptest.NewRequest("POST", "/x", bytes.NewReader(b))
	c.Params = gin.Params{{Key: "id", Value: second.ID.String()}}
	c.Set("company_id", br.CompanyID)
	c.Set("branch_id", br.ID)
	c.Set("user_id", user.ID)
	c.Set("username", "uji")
	c.Set("roles", []string{"Gudang"})
	CompleteRackTask(c)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "dibatalkan sistem") {
		t.Fatalf("selesaikan tugas batal harus ditolak: %d %s", w.Code, w.Body.String())
	}

	// 6. Rak eceran terisi dari jalur lain (barang masuk langsung dalam satuan eceran) → tugas BARU ditutup
	mutate(dus.ID, "IN", "PURCHASE", 1)
	third := last()
	if third.Status != models.RackTaskNew {
		t.Fatalf("tugas ke-3 tidak terbentuk: %+v", third)
	}
	mutate(strip.ID, "IN", "ITEM_IN", 20)
	var c3 models.RackTask
	db.First(&c3, "id = ?", third.ID)
	if c3.Status != models.RackTaskCancel || !strings.Contains(c3.CancelNote, "sudah terisi") {
		t.Fatalf("tugas harus ditutup karena rak terisi: %+v", c3)
	}
}
