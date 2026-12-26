package handlers

import (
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

// Endpoint stok-bisa-dijual mengembalikan semua satuan (dasar + konversi) lengkap dengan isi dan harga jualnya,
// supaya form penjualan bisa memilih satuan.
func TestSellableStockUnitOptions(t *testing.T) {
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
	tab := models.Unit{CompanyID: br.CompanyID, Code: "T" + sfx, Name: "TAB-" + sfx}
	strip := models.Unit{CompanyID: br.CompanyID, Code: "S" + sfx, Name: "STRIP-" + sfx}
	box := models.Unit{CompanyID: br.CompanyID, Code: "B" + sfx, Name: "BOX-" + sfx}
	db.Create(&tab)
	db.Create(&strip)
	db.Create(&box)
	p := models.Product{CompanyID: br.CompanyID, Code: "UJU-" + sfx, Name: "OBAT SATUAN " + sfx, BaseUnitID: &tab.ID, Type: "BARANG", Barcode: "UJU" + sfx, SellingPrice: 500}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&models.UnitConversion{ProductID: p.ID, FromUnitID: strip.ID, ToUnitID: tab.ID, Multiplier: 10, SellingPrice: 4800})
	db.Create(&models.UnitConversion{ProductID: p.ID, FromUnitID: box.ID, ToUnitID: tab.ID, Multiplier: 100, SellingPrice: 45000})
	exp := time.Now().AddDate(0, 0, 300)
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, err := services.MutateStock(tx, services.StockMutationParams{CompanyID: br.CompanyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: p.ID,
			CreatedBy: user.ID, DocType: "ITEM_IN", DocNo: "UJU-IN", MovementType: "IN", Qty: 500, UnitCost: 350, BatchNumber: "A0", ExpiredDate: &exp, ExactBatch: true})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/sales/sellable-stock?warehouse_id="+wh.ID.String()+"&product_ids="+p.ID.String(), nil)
	c.Set("company_id", br.CompanyID)
	c.Set("branch_id", br.ID)
	(&SalesHandler{}).GetSellableStock(c)
	var resp struct {
		Data []struct {
			Available   float64 `json:"available"`
			UnitOptions []struct {
				UnitID       string  `json:"unit_id"`
				Name         string  `json:"name"`
				Multiplier   float64 `json:"multiplier"`
				SellingPrice float64 `json:"selling_price"`
			} `json:"unit_options"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || len(resp.Data) != 1 {
		t.Fatalf("respon tidak sesuai: %s", w.Body.String())
	}
	o := resp.Data[0].UnitOptions
	if len(o) != 3 || o[0].UnitID != tab.ID.String() || o[0].Multiplier != 1 || o[0].SellingPrice != 500 ||
		o[1].UnitID != strip.ID.String() || o[1].Multiplier != 10 || o[1].SellingPrice != 4800 ||
		o[2].UnitID != box.ID.String() || o[2].Multiplier != 100 || o[2].SellingPrice != 45000 {
		t.Fatalf("pilihan satuan salah: %+v", o)
	}
	if resp.Data[0].Available != 500 {
		t.Fatalf("stok harus 500 satuan dasar, dapat %v", resp.Data[0].Available)
	}
}

// Pilihan satuan untuk form pembelian: sama seperti penjualan, ditambah harga beli per satuan.
func TestProductUnitOptionsForPurchase(t *testing.T) {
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
	var br models.Branch
	db.First(&br)
	sfx := uuid.NewString()[:6]
	tab := models.Unit{CompanyID: br.CompanyID, Code: "T" + sfx, Name: "TAB-" + sfx}
	box := models.Unit{CompanyID: br.CompanyID, Code: "B" + sfx, Name: "BOX-" + sfx}
	db.Create(&tab)
	db.Create(&box)
	p := models.Product{CompanyID: br.CompanyID, Code: "UJP-" + sfx, Name: "OBAT BELI " + sfx, BaseUnitID: &tab.ID, Type: "BARANG", Barcode: "UJP" + sfx, PurchasePrice: 350, SellingPrice: 500}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&models.UnitConversion{ProductID: p.ID, FromUnitID: box.ID, ToUnitID: tab.ID, Multiplier: 100, PurchasePrice: 33000, SellingPrice: 45000})

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/products/unit-options?product_ids="+p.ID.String(), nil)
	c.Set("company_id", br.CompanyID)
	(&MasterHandler{}).GetProductUnitOptions(c)
	var resp struct {
		Data []struct {
			UnitOptions []struct {
				UnitID        string  `json:"unit_id"`
				Multiplier    float64 `json:"multiplier"`
				PurchasePrice float64 `json:"purchase_price"`
				SellingPrice  float64 `json:"selling_price"`
			} `json:"unit_options"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || len(resp.Data) != 1 {
		t.Fatalf("respon tidak sesuai: %s", w.Body.String())
	}
	o := resp.Data[0].UnitOptions
	if len(o) != 2 || o[0].UnitID != tab.ID.String() || o[0].Multiplier != 1 || o[0].PurchasePrice != 350 ||
		o[1].UnitID != box.ID.String() || o[1].Multiplier != 100 || o[1].PurchasePrice != 33000 || o[1].SellingPrice != 45000 {
		t.Fatalf("pilihan satuan salah: %+v", o)
	}
}
