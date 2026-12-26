package handlers

// Master rak: daftar rak yang sah. Nama rak di obat tetap teks (dicocokkan tanpa memandang huruf besar/kecil),
// tetapi bila perusahaan sudah punya master rak, rak baru di obat harus berasal dari daftar ini.

import (
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var standardSpecialRacks = []struct{ code, name string }{
	{"PREKURSOR", "Rak Prekursor"},
	{"OOT", "Rak Obat-Obat Tertentu (OOT)"},
	{"INJEKSI", "Rak Injeksi"},
	{"SALEP", "Rak Salep / Krim"},
}

func normRackCode(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func defaultRackKind(code string) string {
	r := []rune(code)
	if len(r) == 1 && unicode.IsLetter(r[0]) {
		return "ABJAD"
	}
	return "KHUSUS"
}

// checkRackMaster: bila perusahaan sudah memakai master rak, nama rak baru harus ada di sana dan aktif.
// Perusahaan tanpa master rak tetap boleh mengetik bebas (perilaku lama).
func checkRackMaster(db *gorm.DB, companyID uuid.UUID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	var total int64
	if err := db.Model(&models.RackLocation{}).Where("company_id = ?", companyID).Count(&total).Error; err != nil || total == 0 {
		return err
	}
	var rl models.RackLocation
	res := db.Where("company_id = ? AND code = ?", companyID, normRackCode(name)).Limit(1).Find(&rl)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return docErr(fmt.Sprintf("Rak %q belum ada di Master Rak. Tambahkan dulu di Master → Master Rak", name))
	}
	if !rl.IsActive {
		return docErr(fmt.Sprintf("Rak %q sudah dinonaktifkan di Master Rak", name))
	}
	return nil
}

type rackLocView struct {
	models.RackLocation
	Used int `json:"used"` // jumlah obat yang memakai rak ini
}

// rackUsage: nama rak (huruf besar) → jumlah obat yang memakainya (di rak satuan dasar maupun satuan lain).
func rackUsage(db *gorm.DB, companyID uuid.UUID) (map[string]int, error) {
	var rows []struct {
		Code string
		N    int
	}
	err := db.Raw(`SELECT UPPER(TRIM(r)) AS code, COUNT(DISTINCT pid) AS n FROM (
			SELECT rack AS r, id AS pid FROM products WHERE company_id = @c AND deleted_at IS NULL AND TRIM(COALESCE(rack, '')) <> ''
			UNION ALL
			SELECT rack, product_id FROM unit_racks WHERE company_id = @c AND deleted_at IS NULL AND TRIM(COALESCE(rack, '')) <> ''
		) x GROUP BY 1`, map[string]interface{}{"c": companyID}).Scan(&rows).Error
	m := map[string]int{}
	for _, r := range rows {
		m[r.Code] = r.N
	}
	return m, err
}

// GET /rack-locations
func ListRackLocations(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	q := database.DB.Where("company_id = ?", companyID)
	if c.Query("active") == "1" {
		q = q.Where("is_active = true")
	}
	var rows []models.RackLocation
	if err := q.Order("kind ASC, code ASC").Find(&rows).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca master rak", err.Error())
		return
	}
	use, err := rackUsage(database.DB, companyID)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca pemakaian rak", err.Error())
		return
	}
	out := make([]rackLocView, 0, len(rows))
	for _, r := range rows {
		out = append(out, rackLocView{RackLocation: r, Used: use[r.Code]})
	}
	utils.SendSuccess(c, "Master rak", out)
}

type rackLocReq struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Notes    string `json:"notes"`
	IsActive *bool  `json:"is_active"`
}

// POST /rack-locations
func CreateRackLocation(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req rackLocReq
	if c.ShouldBindJSON(&req) != nil || normRackCode(req.Code) == "" {
		utils.SendError(c, http.StatusBadRequest, "Kode rak wajib diisi", nil)
		return
	}
	code := normRackCode(req.Code)
	if len(code) > 100 {
		utils.SendError(c, http.StatusBadRequest, "Kode rak terlalu panjang", nil)
		return
	}
	var n int64
	database.DB.Model(&models.RackLocation{}).Where("company_id = ? AND code = ?", companyID, code).Count(&n)
	if n > 0 {
		utils.SendError(c, http.StatusConflict, fmt.Sprintf("Rak %s sudah ada", code), nil)
		return
	}
	kind := strings.ToUpper(strings.TrimSpace(req.Kind))
	if kind != "ABJAD" && kind != "KHUSUS" {
		kind = defaultRackKind(code)
	}
	rl := models.RackLocation{CompanyID: companyID, Code: code, Name: strings.TrimSpace(req.Name), Kind: kind, IsActive: true, Notes: strings.TrimSpace(req.Notes)}
	if err := database.DB.Create(&rl).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan rak", err.Error())
		return
	}
	utils.SendCreated(c, "Rak ditambahkan", rl)
}

// PUT /rack-locations/:id — nama, jenis, keterangan, aktif. Kode tidak bisa diganti (dipakai sebagai nama rak di obat).
func UpdateRackLocation(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var rl models.RackLocation
	if err := database.DB.Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&rl).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Rak tidak ditemukan", nil)
		return
	}
	var req rackLocReq
	if c.ShouldBindJSON(&req) != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", nil)
		return
	}
	if code := normRackCode(req.Code); code != "" && code != rl.Code {
		utils.SendError(c, http.StatusBadRequest, "Kode rak tidak bisa diganti karena dipakai sebagai nama rak di obat. Buat rak baru lalu nonaktifkan yang lama", nil)
		return
	}
	upd := map[string]interface{}{"name": strings.TrimSpace(req.Name), "notes": strings.TrimSpace(req.Notes)}
	if k := strings.ToUpper(strings.TrimSpace(req.Kind)); k == "ABJAD" || k == "KHUSUS" {
		upd["kind"] = k
	}
	if req.IsActive != nil {
		upd["is_active"] = *req.IsActive
	}
	if err := database.DB.Model(&rl).Updates(upd).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan rak", err.Error())
		return
	}
	utils.SendSuccess(c, "Rak disimpan", rl)
}

// DELETE /rack-locations/:id — hanya rak yang belum dipakai obat; yang sudah dipakai cukup dinonaktifkan.
func DeleteRackLocation(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var rl models.RackLocation
	if err := database.DB.Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&rl).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Rak tidak ditemukan", nil)
		return
	}
	use, err := rackUsage(database.DB, companyID)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa pemakaian rak", err.Error())
		return
	}
	if n := use[rl.Code]; n > 0 {
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Rak %s dipakai %d obat. Nonaktifkan saja, atau pindahkan obatnya dulu", rl.Code, n), nil)
		return
	}
	if err := database.DB.Delete(&rl).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus rak", err.Error())
		return
	}
	utils.SendSuccess(c, "Rak dihapus", nil)
}

func createRacks(tx *gorm.DB, companyID uuid.UUID, items []models.RackLocation) (int, error) {
	made := 0
	for _, it := range items {
		var n int64
		tx.Model(&models.RackLocation{}).Where("company_id = ? AND code = ?", companyID, it.Code).Count(&n)
		if n > 0 {
			continue
		}
		it.CompanyID, it.IsActive = companyID, true
		if err := tx.Create(&it).Error; err != nil {
			return made, err
		}
		made++
	}
	return made, nil
}

// POST /rack-locations/seed — rak standar: PREKURSOR, OOT, INJEKSI, SALEP, dan A–Z. Yang sudah ada dilewati.
func SeedRackLocations(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var items []models.RackLocation
	for _, s := range standardSpecialRacks {
		items = append(items, models.RackLocation{Code: s.code, Name: s.name, Kind: "KHUSUS"})
	}
	for r := 'A'; r <= 'Z'; r++ {
		items = append(items, models.RackLocation{Code: string(r), Name: "Rak " + string(r), Kind: "ABJAD"})
	}
	made, err := createRacks(database.DB, companyID, items)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat rak standar", err.Error())
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("%d rak standar dibuat", made), gin.H{"created": made})
}

type usedRack struct {
	Name     string `json:"name"`
	Products int    `json:"products"`
}

func unlistedRacks(db *gorm.DB, companyID uuid.UUID) ([]usedRack, error) {
	use, err := rackUsage(db, companyID)
	if err != nil {
		return nil, err
	}
	var have []models.RackLocation
	db.Where("company_id = ?", companyID).Find(&have)
	known := map[string]bool{}
	for _, h := range have {
		known[h.Code] = true
	}
	out := []usedRack{}
	for code, n := range use {
		if !known[code] {
			out = append(out, usedRack{Name: code, Products: n})
		}
	}
	// urut dari yang paling banyak dipakai
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].Products > out[i].Products || (out[j].Products == out[i].Products && out[j].Name < out[i].Name) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out, nil
}

// GET /rack-locations/unlisted — nama rak yang sudah dipakai obat tetapi belum ada di master.
func ListUnlistedRacks(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	out, err := unlistedRacks(database.DB, companyID)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca rak yang dipakai", err.Error())
		return
	}
	utils.SendSuccess(c, "Rak yang belum ada di master", out)
}

// POST /rack-locations/import-unlisted — masukkan semua rak yang sudah dipakai obat ke master.
func ImportUnlistedRacks(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	list, err := unlistedRacks(database.DB, companyID)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca rak yang dipakai", err.Error())
		return
	}
	var items []models.RackLocation
	for _, u := range list {
		items = append(items, models.RackLocation{Code: u.Name, Name: u.Name, Kind: defaultRackKind(u.Name), Notes: "Diimpor dari rak yang sudah dipakai"})
	}
	made, err := createRacks(database.DB, companyID, items)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengimpor rak", err.Error())
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("%d rak diimpor", made), gin.H{"created": made})
}

// GET /rack-locations/suggest?name=&drug_classification=&dosage_form= (atau product_id=) — rak yang seharusnya.
func SuggestRackLocation(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	name, cls, form := c.Query("name"), c.Query("drug_classification"), c.Query("dosage_form")
	if pid := c.Query("product_id"); pid != "" {
		var p models.Product
		if err := database.DB.Where("id = ? AND company_id = ?", pid, companyID).First(&p).Error; err == nil {
			name, cls, form = p.Name, p.DrugClassification, p.DosageForm
		}
	}
	code, reason := services.SuggestRack(name, cls, form)
	var rl models.RackLocation
	res := database.DB.Where("company_id = ? AND code = ?", companyID, code).Limit(1).Find(&rl)
	utils.SendSuccess(c, "Saran rak", gin.H{"code": code, "reason": reason, "exists": res.RowsAffected > 0, "active": res.RowsAffected > 0 && rl.IsActive})
}

type dosagePreviewRow struct {
	ID             uuid.UUID `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Classification string    `json:"drug_classification"`
	DosageForm     string    `json:"dosage_form"`
	Guess          string    `json:"guess"`
	SuggestedRack  string    `json:"suggested_rack"`
}

// GET /rack-locations/dosage-preview — obat beserta bentuk sediaan sekarang dan tebakan dari nama (belum mengubah apa pun).
func DosagePreview(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var ps []models.Product
	q := database.DB.Where("company_id = ?", companyID)
	if c.Query("empty") == "1" {
		q = q.Where("COALESCE(dosage_form, '') = ''")
	}
	if err := q.Order("name ASC").Limit(3000).Find(&ps).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca obat", err.Error())
		return
	}
	out := make([]dosagePreviewRow, 0, len(ps))
	for _, p := range ps {
		guess := services.GuessDosageForm(p.Name)
		form := p.DosageForm
		if form == "" {
			form = guess
		}
		sug, _ := services.SuggestRack(p.Name, p.DrugClassification, form)
		out = append(out, dosagePreviewRow{ID: p.ID, Code: p.Code, Name: p.Name, Classification: p.DrugClassification, DosageForm: p.DosageForm, Guess: guess, SuggestedRack: sug})
	}
	utils.SendSuccess(c, "Bentuk sediaan", out)
}

// POST /rack-locations/dosage-apply {items:[{product_id, dosage_form}]} — simpan bentuk sediaan yang sudah dikoreksi Admin.
func DosageApply(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req struct {
		Items []struct {
			ProductID  uuid.UUID `json:"product_id"`
			DosageForm string    `json:"dosage_form"`
		} `json:"items"`
	}
	if c.ShouldBindJSON(&req) != nil || len(req.Items) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Tidak ada data", nil)
		return
	}
	for _, it := range req.Items {
		if !services.ValidDosageForm(strings.ToUpper(it.DosageForm)) {
			utils.SendError(c, http.StatusBadRequest, "Bentuk sediaan tidak dikenal: "+it.DosageForm, nil)
			return
		}
	}
	done := 0
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		for _, it := range req.Items {
			res := tx.Model(&models.Product{}).Where("id = ? AND company_id = ?", it.ProductID, companyID).Update("dosage_form", strings.ToUpper(it.DosageForm))
			if res.Error != nil {
				return res.Error
			}
			done += int(res.RowsAffected)
		}
		return nil
	})
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan bentuk sediaan", err.Error())
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("%d obat diperbarui", done), gin.H{"updated": done})
}
