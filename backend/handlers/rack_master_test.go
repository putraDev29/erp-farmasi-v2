package handlers

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSuggestRackRules(t *testing.T) {
	cases := []struct{ name, cls, form, want string }{
		{"Paracetamol 500 mg", "OBAT_BEBAS", "", "P"},
		{"amoxicillin", "OBAT_KERAS", "TABLET_KAPSUL", "A"},
		{"Actifed Sirup", "PREKURSOR", "SIRUP", "PREKURSOR"},
		{"Tramadol", "OOT", "", "OOT"},
		{"Ceftriaxone 1 g Injeksi", "OBAT_KERAS", "INJEKSI", "INJEKSI"},
		{"Gentamicin Salep", "OBAT_KERAS", "SALEP", "SALEP"},
		{"3 Vitamin", "OBAT_BEBAS", "", "0-9"},
		{"Ephedrine Injeksi", "PREKURSOR", "INJEKSI", "PREKURSOR"}, // golongan hukum diutamakan
	}
	for _, c := range cases {
		if got, _ := services.SuggestRack(c.name, c.cls, c.form); got != c.want {
			t.Errorf("%s (%s/%s): saran %q, harus %q", c.name, c.cls, c.form, got, c.want)
		}
	}
	guess := map[string]string{
		"CEFTRIAXONE 1 G INJEKSI": "INJEKSI", "Gentamicin Krim 15 g": "SALEP", "Actifed Sirup 60 ml": "SIRUP",
		"Paracetamol Tablet 500 mg": "TABLET_KAPSUL", "Cendo Tetes Mata": "TETES", "Plester": "",
	}
	for n, w := range guess {
		if got := services.GuessDosageForm(n); got != w {
			t.Errorf("tebakan %q = %q, harus %q", n, got, w)
		}
	}
}

func TestRackMasterFlow(t *testing.T) {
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
	// master rak milik tes ini saja: dibersihkan agar tes lain (rak teks bebas) tidak terganggu
	clean := func() { db.Unscoped().Where("company_id = ?", br.CompanyID).Delete(&models.RackLocation{}) }
	clean()
	t.Cleanup(clean)

	gin.SetMode(gin.TestMode)
	call := func(fn gin.HandlerFunc, method, id string, body interface{}) (int, map[string]interface{}) {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		b, _ := json.Marshal(body)
		c.Request = httptest.NewRequest(method, "/x", bytes.NewReader(b))
		c.Params = gin.Params{{Key: "id", Value: id}}
		c.Set("company_id", br.CompanyID)
		c.Set("branch_id", br.ID)
		c.Set("user_id", user.ID)
		c.Set("username", "uji")
		c.Set("roles", []string{"Admin"})
		fn(c)
		var out map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}

	// master kosong: nama rak bebas (perilaku lama)
	if err := checkRackMaster(db, br.CompanyID, "RAK-APA-SAJA"); err != nil {
		t.Fatalf("tanpa master rak harus bebas: %v", err)
	}
	code, o := call(CreateRackLocation, "POST", "", gin.H{"code": " p "})
	if code != 201 && code != 200 {
		t.Fatalf("buat rak P: %d %v", code, o)
	}
	rl := o["data"].(map[string]interface{})
	if rl["code"] != "P" || rl["kind"] != "ABJAD" {
		t.Fatalf("kode harus huruf besar & jenis ABJAD: %v", rl)
	}
	if code, _ = call(CreateRackLocation, "POST", "", gin.H{"code": "p"}); code != 409 {
		t.Fatalf("rak ganda harus 409, dapat %d", code)
	}
	if code, o = call(CreateRackLocation, "POST", "", gin.H{"code": "Prekursor"}); code != 201 && code != 200 {
		t.Fatalf("buat rak khusus: %d %v", code, o)
	}
	if k := o["data"].(map[string]interface{})["kind"]; k != "KHUSUS" {
		t.Fatalf("rak bernama panjang harus KHUSUS, dapat %v", k)
	}
	if err := checkRackMaster(db, br.CompanyID, "p"); err != nil {
		t.Fatalf("rak p (huruf kecil) harus cocok: %v", err)
	}
	if err := checkRackMaster(db, br.CompanyID, "ZZ-9"); err == nil || !strings.Contains(err.Error(), "belum ada di Master Rak") {
		t.Fatalf("rak tidak terdaftar harus ditolak: %v", err)
	}

	// rak standar: 4 khusus + 26 huruf, yang sudah ada dilewati (P dan PREKURSOR)
	code, o = call(SeedRackLocations, "POST", "", gin.H{})
	if code != 200 || o["data"].(map[string]interface{})["created"].(float64) != 28 {
		t.Fatalf("seed harus membuat 28 (30 - 2 yang sudah ada): %d %v", code, o)
	}
	code, o = call(SeedRackLocations, "POST", "", gin.H{})
	if o["data"].(map[string]interface{})["created"].(float64) != 0 {
		t.Fatalf("seed kedua tidak boleh membuat lagi: %v", o)
	}

	// simpan rak obat: harus dari master; rak yang tidak berubah tidak diperiksa ulang
	sfx := uuid.NewString()[:6]
	strip := models.Unit{CompanyID: br.CompanyID, Code: "S" + sfx, Name: "STRIP-" + sfx}
	db.Create(&strip)
	p := models.Product{CompanyID: br.CompanyID, Code: "UJM-" + sfx, Name: "Paracetamol Uji " + sfx, BaseUnitID: &strip.ID, Type: "BARANG", Barcode: "UJM" + sfx}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	h := &MasterHandler{}
	save := func(rack string) (int, string) {
		code, o := call(h.SaveProductRacks, "PUT", p.ID.String(), gin.H{"warehouse_id": wh.ID, "units": []gin.H{{"unit_id": strip.ID, "rack": rack, "qty": 0}}})
		msg, _ := o["message"].(string)
		return code, msg
	}
	if code, msg := save("ZZ-9"); code != 400 || !strings.Contains(msg, "belum ada di Master Rak") {
		t.Fatalf("rak di luar master harus ditolak: %d %s", code, msg)
	}
	if code, msg := save("p"); code != 200 {
		t.Fatalf("rak P harus diterima: %d %s", code, msg)
	}
	// nonaktifkan P: rak yang sudah terpasang tetap, tetapi tidak bisa dipakai obat lain
	var pRack models.RackLocation
	db.Where("company_id = ? AND code = 'P'", br.CompanyID).First(&pRack)
	if code, _ = call(UpdateRackLocation, "PUT", pRack.ID.String(), gin.H{"is_active": false, "name": "Rak P"}); code != 200 {
		t.Fatalf("nonaktifkan rak: %d", code)
	}
	if err := checkRackMaster(db, br.CompanyID, "P"); err == nil || !strings.Contains(err.Error(), "dinonaktifkan") {
		t.Fatalf("rak nonaktif harus ditolak: %v", err)
	}
	// rak yang dipakai tidak bisa dihapus, dan kode tidak bisa diganti
	if code, _ = call(DeleteRackLocation, "DELETE", pRack.ID.String(), gin.H{}); code != 400 {
		t.Fatalf("hapus rak terpakai harus 400, dapat %d", code)
	}
	if code, _ = call(UpdateRackLocation, "PUT", pRack.ID.String(), gin.H{"code": "Q"}); code != 400 {
		t.Fatalf("ganti kode harus 400, dapat %d", code)
	}

	// rak lama yang belum ada di master terdeteksi dan bisa diimpor
	db.Model(&models.Product{}).Where("id = ?", p.ID).Update("rack", "LEMARI-LAMA")
	code, o = call(ListUnlistedRacks, "GET", "", gin.H{})
	found := false
	for _, r := range o["data"].([]interface{}) {
		if r.(map[string]interface{})["name"] == "LEMARI-LAMA" {
			found = true
		}
	}
	if code != 200 || !found {
		t.Fatalf("rak lama harus terdeteksi: %d %v", code, o)
	}
	code, o = call(ImportUnlistedRacks, "POST", "", gin.H{})
	if code != 200 || o["data"].(map[string]interface{})["created"].(float64) < 1 {
		t.Fatalf("impor rak lama: %d %v", code, o)
	}

	// bentuk sediaan: tebakan lalu terapkan
	db.Model(&models.Product{}).Where("id = ?", p.ID).Update("name", "Gentamicin Krim "+sfx)
	code, o = call(DosagePreview, "GET", "", gin.H{})
	var row map[string]interface{}
	for _, r := range o["data"].([]interface{}) {
		if r.(map[string]interface{})["id"] == p.ID.String() {
			row = r.(map[string]interface{})
		}
	}
	if code != 200 || row == nil || row["guess"] != "SALEP" || row["suggested_rack"] != "SALEP" {
		t.Fatalf("tebakan salep & rak saran SALEP: %d %v", code, row)
	}
	if code, _ = call(DosageApply, "POST", "", gin.H{"items": []gin.H{{"product_id": p.ID, "dosage_form": "ngawur"}}}); code != 400 {
		t.Fatalf("bentuk tidak dikenal harus 400, dapat %d", code)
	}
	if code, _ = call(DosageApply, "POST", "", gin.H{"items": []gin.H{{"product_id": p.ID, "dosage_form": "salep"}}}); code != 200 {
		t.Fatalf("terapkan bentuk sediaan: %d", code)
	}
	var after models.Product
	db.First(&after, "id = ?", p.ID)
	if after.DosageForm != "SALEP" {
		t.Fatalf("bentuk sediaan tersimpan %q", after.DosageForm)
	}
	code, o = call(SuggestRackLocation, "GET", "", gin.H{})
	_ = code
}
