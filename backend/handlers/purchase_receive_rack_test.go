package handlers

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Rak, penyimpanan, dan buka kemasan pilihan gudang saat penerimaan barang (1 dus = 10 strip).
func TestReceiveRackAndOpen(t *testing.T) {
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
	db.Where("company_id = ? AND is_active", br.CompanyID).First(&user)

	sfx := uuid.NewString()[:6]
	strip := models.Unit{CompanyID: br.CompanyID, Code: "S" + sfx, Name: "STRIP-" + sfx}
	dus := models.Unit{CompanyID: br.CompanyID, Code: "D" + sfx, Name: "DUS-" + sfx}
	db.Create(&strip)
	db.Create(&dus)
	p := models.Product{CompanyID: br.CompanyID, Code: "UJR-" + sfx, Name: "OBAT RCV " + sfx, BaseUnitID: &strip.ID, Type: "BARANG", Barcode: "UJR" + sfx}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&models.UnitConversion{ProductID: p.ID, FromUnitID: dus.ID, ToUnitID: strip.ID, Multiplier: 10})

	labelOf := func(unit uuid.UUID) (string, string) {
		if unit == strip.ID {
			var cur models.Product
			db.First(&cur, "id = ?", p.ID)
			return cur.Rack, cur.StorageLocation
		}
		var ur models.UnitRack
		if db.Where("product_id = ? AND unit_id = ?", p.ID, unit).Limit(1).Find(&ur).RowsAffected == 0 {
			return "", ""
		}
		return ur.Rack, ur.StorageLocation
	}
	rackQty := func(unit uuid.UUID) float64 {
		var rs models.RackStock
		if db.Where("warehouse_id = ? AND product_id = ? AND unit_id = ?", wh.ID, p.ID, unit).Limit(1).Find(&rs).RowsAffected == 0 {
			return 0
		}
		return rs.Qty
	}
	item := models.PurchaseItem{ProductID: p.ID, UnitID: dus.ID, Qty: 3, ReceiveRack: " p-uji ", ReceiveStorage: "Suhu ruang", ReceiveOpenQty: 1, ReceiveOpenRack: "e-uji"}
	item.ID = uuid.New()

	// 1. rak & penyimpanan satuan yang dibeli terpasang sebelum stok masuk (kode huruf besar)
	if err := db.Transaction(func(tx *gorm.DB) error { applyReceiveRack(tx, br.CompanyID, item); return nil }); err != nil {
		t.Fatal(err)
	}
	if r, s := labelOf(dus.ID); r != "P-UJI" || s != "Suhu ruang" {
		t.Fatalf("dus harus di rak P-UJI / Suhu ruang, dapat %q / %q", r, s)
	}
	// 2. stok masuk 3 dus → rak dus terisi; lalu 1 dus dibuka ke rak eceran
	exp := time.Now().AddDate(0, 0, 300)
	if err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := services.MutateStock(tx, services.StockMutationParams{CompanyID: br.CompanyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: p.ID,
			CreatedBy: user.ID, UnitID: &dus.ID, DocType: "PURCHASE", DocNo: "UJR-IN-" + sfx, MovementType: "IN", Qty: 3, UnitCost: 100,
			BatchNumber: "R0", ExpiredDate: &exp, ExactBatch: true}); err != nil {
			return err
		}
		applyReceiveOpen(tx, br.CompanyID, wh.ID, user.ID, item, "UJR-IN-"+sfx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if q := rackQty(dus.ID); math.Abs(q-20) > 1e-6 { // rak menyimpan satuan dasar: 2 dus × 10 strip
		t.Fatalf("rak dus harus 20 strip (2 dus), dapat %v", q)
	}
	if q := rackQty(strip.ID); math.Abs(q-10) > 1e-6 {
		t.Fatalf("rak strip harus 10 strip (1 dus dibuka), dapat %v", q)
	}
	if r, _ := labelOf(strip.ID); r != "E-UJI" {
		t.Fatalf("rak eceran harus E-UJI, dapat %q", r)
	}
	var lg models.RackMovementLog
	if db.Where("product_id = ? AND type = 'BUKA_DUS'", p.ID).Limit(1).Find(&lg).RowsAffected == 0 || lg.FromQty != 1 || math.Abs(lg.ToQty-10) > 1e-6 {
		t.Fatalf("log BUKA_DUS harus mencatat 1 dus → 10 strip, dapat %+v", lg)
	}
	// 3. tanpa pilihan → tidak ada yang berubah
	empty := models.PurchaseItem{ProductID: p.ID, UnitID: dus.ID, Qty: 1}
	empty.ID = uuid.New()
	db.Transaction(func(tx *gorm.DB) error {
		applyReceiveRack(tx, br.CompanyID, empty)
		applyReceiveOpen(tx, br.CompanyID, wh.ID, user.ID, empty, "X")
		return nil
	})
	if r, s := labelOf(dus.ID); r != "P-UJI" || s != "Suhu ruang" {
		t.Fatalf("tanpa pilihan tidak boleh mengubah rak, dapat %q / %q", r, s)
	}
	if q := rackQty(strip.ID); math.Abs(q-10) > 1e-6 {
		t.Fatalf("rak strip tidak boleh berubah, dapat %v", q)
	}
	// 4. rak sebelumnya muncul sebagai saran untuk penerimaan berikutnya
	pu := models.Purchase{WarehouseID: wh.ID, Items: []models.PurchaseItem{{ProductID: p.ID, UnitID: dus.ID, Qty: 1}}}
	fillReceiveRackHints(db, &pu)
	h := pu.Items[0].RackHint
	if h == nil || len(h.Units) != 2 {
		t.Fatalf("saran harus berisi 2 satuan, dapat %+v", h)
	}
	if h.Units[0].UnitID != strip.ID || h.Units[0].Rack != "E-UJI" || h.Units[1].UnitID != dus.ID || h.Units[1].Rack != "P-UJI" || h.Units[1].StorageLocation != "Suhu ruang" {
		t.Fatalf("saran rak sebelumnya salah: %+v", h.Units)
	}
}
