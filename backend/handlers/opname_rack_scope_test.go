package handlers

import (
	"os"
	"strings"
	"testing"

	"farmasi/backend/database"
	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Cakupan lembar opname per rak: obat ikut bila rak itu rak satuan dasar ATAU rak satuan lain (dus).
func TestOpnameRackScope(t *testing.T) {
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
	if err := db.First(&br).Error; err != nil {
		t.Fatal(err)
	}
	sfx := uuid.NewString()[:6]
	strip := models.Unit{CompanyID: br.CompanyID, Code: "S" + sfx, Name: "STRIP-" + sfx}
	dus := models.Unit{CompanyID: br.CompanyID, Code: "D" + sfx, Name: "DUS-" + sfx}
	db.Create(&strip)
	db.Create(&dus)
	mk := func(code, rack string) models.Product {
		p := models.Product{CompanyID: br.CompanyID, Code: code + sfx, Name: "OPN " + code + sfx, BaseUnitID: &strip.ID, Type: "BARANG", Rack: rack}
		if err := db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		return p
	}
	a := mk("A", "E-"+sfx) // rak eceran saja
	b := mk("B", "E-"+sfx) // rak eceran + rak dus
	c := mk("C", "")       // hanya rak dus
	d := mk("D", "")       // tanpa rak sama sekali
	dusRack := "D-" + sfx
	db.Create(&models.UnitRack{CompanyID: br.CompanyID, ProductID: b.ID, UnitID: dus.ID, Rack: dusRack})
	db.Create(&models.UnitRack{CompanyID: br.CompanyID, ProductID: c.ID, UnitID: dus.ID, Rack: dusRack})

	ids := func(cond string, args []interface{}) map[uuid.UUID]bool {
		var out []uuid.UUID
		q := db.Table("products p").Select("p.id").Where("p.id IN ?", []uuid.UUID{a.ID, b.ID, c.ID, d.ID}).Where("1=1"+cond, args...)
		if err := q.Scan(&out).Error; err != nil {
			t.Fatal(err)
		}
		m := map[uuid.UUID]bool{}
		for _, id := range out {
			m[id] = true
		}
		return m
	}
	rc, ra := opnameRackCond("E-" + sfx)
	if m := ids(rc, ra); len(m) != 2 || !m[a.ID] || !m[b.ID] {
		t.Fatalf("rak eceran harus memuat A dan B, dapat %v", m)
	}
	rc, ra = opnameRackCond(strings.ToLower(dusRack)) // tidak peka huruf besar/kecil
	if m := ids(rc, ra); len(m) != 2 || !m[b.ID] || !m[c.ID] {
		t.Fatalf("rak dus harus memuat B dan C, dapat %v", m)
	}
	if m := ids(opnameNoRackCond, nil); len(m) != 1 || !m[d.ID] {
		t.Fatalf("tanpa rak harus hanya D, dapat %v", m)
	}
}
