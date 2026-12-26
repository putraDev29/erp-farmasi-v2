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

// Perubahan rak dari master item (simpan rak, buka kemasan) tercatat di log perpindahan rak.
func TestRackEditsAreLogged(t *testing.T) {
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
	var user models.User
	db.Where("company_id = ? AND NOT is_owner AND is_active", br.CompanyID).First(&user)

	sfx := uuid.NewString()[:6]
	strip := models.Unit{CompanyID: br.CompanyID, Code: "S" + sfx, Name: "STRIP-" + sfx}
	dus := models.Unit{CompanyID: br.CompanyID, Code: "D" + sfx, Name: "DUS-" + sfx}
	db.Create(&strip)
	db.Create(&dus)
	p := models.Product{CompanyID: br.CompanyID, Code: "UJA-" + sfx, Name: "OBAT AUDIT " + sfx, BaseUnitID: &strip.ID, Type: "BARANG", Barcode: "UJA" + sfx}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&models.UnitConversion{ProductID: p.ID, FromUnitID: dus.ID, ToUnitID: strip.ID, Multiplier: 10})
	exp := time.Now().AddDate(0, 0, 300)
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, err := services.MutateStock(tx, services.StockMutationParams{CompanyID: br.CompanyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: p.ID,
			CreatedBy: user.ID, UnitID: &dus.ID, DocType: "PURCHASE", DocNo: "UJA-IN", MovementType: "IN", Qty: 3, UnitCost: 100,
			BatchNumber: "A0", ExpiredDate: &exp, ExactBatch: true})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	h := &MasterHandler{}
	call := func(fn gin.HandlerFunc, body interface{}) (int, string) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		b, _ := json.Marshal(body)
		c.Request = httptest.NewRequest("PUT", "/x", bytes.NewReader(b))
		c.Params = gin.Params{{Key: "id", Value: p.ID.String()}}
		c.Set("company_id", br.CompanyID)
		c.Set("branch_id", br.ID)
		c.Set("user_id", user.ID)
		c.Set("username", "uji")
		c.Set("roles", []string{"Admin"})
		fn(c)
		var out map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &out)
		msg, _ := out["message"].(string)
		return w.Code, msg
	}
	count := func(typ string) (n int64) {
		db.Model(&models.RackMovementLog{}).Where("product_id = ? AND type = ?", p.ID, typ).Count(&n)
		return
	}
	save := map[string]interface{}{"warehouse_id": wh.ID, "units": []map[string]interface{}{
		{"unit_id": strip.ID, "rack": "E-9", "storage_location": "Suhu kamar", "qty": 10},
		{"unit_id": dus.ID, "rack": "D-9", "qty": 2},
	}}
	if code, msg := call(h.SaveProductRacks, save); code != 200 {
		t.Fatalf("simpan rak: %d %s", code, msg)
	}
	if n := count("UBAH_RAK"); n != 2 {
		t.Fatalf("harus 2 baris log (strip & dus), dapat %d", n)
	}
	var lg models.RackMovementLog
	db.Where("product_id = ? AND type = 'UBAH_RAK' AND rack_name = 'E-9'", p.ID).First(&lg)
	if !strings.Contains(lg.Note, "\"\" → \"E-9\"") || !strings.Contains(lg.Note, "isi rak 0 → 10") || lg.UserID != user.ID {
		t.Fatalf("catatan perubahan salah: %+v", lg)
	}
	t.Logf("catatan: %s", lg.Note)
	// simpan ulang tanpa perubahan → tidak menambah log
	if code, msg := call(h.SaveProductRacks, save); code != 200 {
		t.Fatalf("simpan ulang: %d %s", code, msg)
	}
	if n := count("UBAH_RAK"); n != 2 {
		t.Fatalf("simpan tanpa perubahan tidak boleh menambah log, dapat %d", n)
	}
	// ubah satu rak → satu baris baru
	save["units"] = []map[string]interface{}{
		{"unit_id": strip.ID, "rack": "E-9", "storage_location": "Suhu kamar", "qty": 10},
		{"unit_id": dus.ID, "rack": "D-10", "qty": 2},
	}
	call(h.SaveProductRacks, save)
	if n := count("UBAH_RAK"); n != 3 {
		t.Fatalf("harus 3 baris log, dapat %d", n)
	}
	// buka kemasan dari web
	if code, msg := call(h.OpenProductPack, map[string]interface{}{"warehouse_id": wh.ID, "unit_id": dus.ID}); code != 200 {
		t.Fatalf("buka kemasan: %d %s", code, msg)
	}
	if n := count("BUKA_DUS"); n != 1 {
		t.Fatalf("buka kemasan harus tercatat, dapat %d", n)
	}
	// barang keluar tanpa rak asal: saldo turun di bawah isi rak → rak dikecilkan otomatis dan tercatat
	if n := count("SESUAIKAN"); n != 0 {
		t.Fatalf("belum boleh ada penyesuaian otomatis, dapat %d", n)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, err := services.MutateStock(tx, services.StockMutationParams{CompanyID: br.CompanyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: p.ID,
			CreatedBy: user.ID, DocType: "ITEM_OUT", DocNo: "UJA-OUT", MovementType: "OUT", Qty: 15, BatchNumber: "A0", StrictBatch: true})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var adj models.RackMovementLog
	if err := db.Where("product_id = ? AND type = 'SESUAIKAN'", p.ID).First(&adj).Error; err != nil || adj.FromQty != 20 || adj.ToQty != 5 {
		t.Fatalf("penyesuaian strip 20 → 5 harus tercatat: %+v err=%v", adj, err)
	}
	t.Logf("catatan penyesuaian: %s", adj.Note)
	// penjualan dibukukan dari rak strip: isi rak cukup → tidak ada catatan; isi rak kurang → KURANG_RAK
	sell := func(qty float64, no string) {
		if err := db.Transaction(func(tx *gorm.DB) error {
			_, err := services.MutateStock(tx, services.StockMutationParams{CompanyID: br.CompanyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: p.ID,
				CreatedBy: user.ID, DocType: "SALE_INVOICE", DocNo: no, MovementType: "OUT", Qty: qty, BatchNumber: "A0", StrictBatch: true, RackUnitID: &strip.ID})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	sell(2, "UJA-SALE-1")
	if n := count("KURANG_RAK"); n != 0 {
		t.Fatalf("rak cukup (5 ≥ 2), tidak boleh ada catatan kurang, dapat %d", n)
	}
	sell(8, "UJA-SALE-2")
	var short models.RackMovementLog
	if err := db.Where("product_id = ? AND type = 'KURANG_RAK'", p.ID).First(&short).Error; err != nil || short.FromQty != 3 || short.ToQty != 8 {
		t.Fatalf("rak 3 vs keluar 8 harus tercatat: %+v err=%v", short, err)
	}
	t.Logf("catatan kurang rak: %s", short.Note)
}
