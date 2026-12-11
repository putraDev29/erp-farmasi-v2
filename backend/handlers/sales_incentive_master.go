package handlers

// Master insentif sales multi level: struktur Sales (level, atasan, wilayah, target, tarif),
// skema insentif per unit usaha, dan penanggung jawab pelanggan per sales.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// structureSince: riwayat pertama sebuah sales berlaku "sejak awal", agar struktur yang baru
// pertama kali diatur langsung dipakai untuk pembayaran bulan berjalan.
var structureSince = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// denyIncentiveAdmin: pengaturan & perhitungan insentif hanya untuk admin / keuangan (bukan sales, gudang, checker, pelanggan, sopir).
func denyIncentiveAdmin(c *gin.Context) bool {
	if isFulfillmentAdmin(c) {
		return false
	}
	utils.SendError(c, http.StatusForbidden, "Hanya admin / keuangan yang dapat mengatur insentif sales", nil)
	return true
}

func normSalesLevel(l string) string {
	switch strings.ToUpper(strings.TrimSpace(l)) {
	case models.SalesLevelManager, "MGR":
		return models.SalesLevelManager
	case models.SalesLevelSPV, "SUPERVISOR":
		return models.SalesLevelSPV
	default:
		return models.SalesLevelSales
	}
}

var salesLevelLabel = map[string]string{models.SalesLevelSales: "Sales", models.SalesLevelSPV: "SPV", models.SalesLevelManager: "Manager"}

// validateSalesStructure: atasan harus ada, satu unit usaha, dan berlevel lebih tinggi; bawahan yang sudah ada harus tetap lebih rendah.
func validateSalesStructure(tx *gorm.DB, companyID uuid.UUID, rep *models.SalesRepresentative) error {
	rep.Level = normSalesLevel(rep.Level)
	if rep.ParentID != nil && *rep.ParentID == uuid.Nil {
		rep.ParentID = nil
	}
	if rep.TerritoryID != nil && *rep.TerritoryID == uuid.Nil {
		rep.TerritoryID = nil
	}
	if rep.MonthlyTarget < 0 || rep.CommissionRate < 0 || rep.OverrideRate < 0 {
		return errors.New("target dan tarif tidak boleh negatif")
	}
	if rep.CommissionRate > 100 || rep.OverrideRate > 100 {
		return errors.New("tarif maksimal 100%")
	}
	rank := models.SalesLevelRank(rep.Level)
	if rep.ParentID != nil {
		if rep.ID != uuid.Nil && *rep.ParentID == rep.ID {
			return errors.New("atasan tidak boleh dirinya sendiri")
		}
		var parent models.SalesRepresentative
		if err := tx.Where("id = ? AND company_id = ?", *rep.ParentID, companyID).First(&parent).Error; err != nil {
			return errors.New("atasan tidak ditemukan")
		}
		if models.SalesLevelRank(parent.Level) <= rank {
			return fmt.Errorf("atasan %s berlevel %s; atasan harus berlevel lebih tinggi dari %s",
				parent.Name, salesLevelLabel[normSalesLevel(parent.Level)], salesLevelLabel[rep.Level])
		}
	}
	if rep.TerritoryID != nil {
		var n int64
		tx.Model(&models.Territory{}).Where("id = ? AND company_id = ?", *rep.TerritoryID, companyID).Count(&n)
		if n == 0 {
			return errors.New("wilayah tidak ditemukan")
		}
	}
	if rep.ID != uuid.Nil {
		var kids []models.SalesRepresentative
		tx.Select("name, level").Where("company_id = ? AND parent_id = ?", companyID, rep.ID).Find(&kids)
		for _, k := range kids {
			if models.SalesLevelRank(normSalesLevel(k.Level)) >= rank {
				return fmt.Errorf("%s (%s) masih menjadi bawahan; level %s harus lebih tinggi dari bawahannya. Pindahkan bawahannya dulu",
					k.Name, salesLevelLabel[normSalesLevel(k.Level)], salesLevelLabel[rep.Level])
			}
		}
	}
	return nil
}

// recordSalesHistory menyimpan posisi (atasan & level) yang berlaku mulai `from`.
func recordSalesHistory(tx *gorm.DB, rep *models.SalesRepresentative, userID uuid.UUID, from time.Time) error {
	var n int64
	tx.Model(&models.SalesRepHistory{}).Where("sales_rep_id = ?", rep.ID).Count(&n)
	if n == 0 {
		from = structureSince
	}
	// Perubahan berulang di tanggal yang sama: timpa posisi hari itu
	tx.Unscoped().Where("sales_rep_id = ? AND valid_from = ?", rep.ID, from).Delete(&models.SalesRepHistory{})
	h := models.SalesRepHistory{CompanyID: rep.CompanyID, SalesRepID: rep.ID, ParentID: rep.ParentID, Level: rep.Level, ValidFrom: from, ChangedBy: &userID}
	return tx.Create(&h).Error
}

// structureEffective: tanggal berlaku perubahan struktur (opsional, default hari ini). Tidak boleh di masa depan.
func structureEffective(s string) time.Time {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	if t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(s), time.Local); err == nil && !t.After(today) {
		return t
	}
	return today
}

type salesRepInput struct {
	models.SalesRepresentative
	EffectiveDate string `json:"effective_date"` // berlaku mulai (perubahan atasan / level)
}

func (h *MasterHandler) CreateSalesRep(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	var in salesRepInput
	if err := c.ShouldBindJSON(&in); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data sales tidak valid", err.Error())
		return
	}
	rep := in.SalesRepresentative
	rep.ID = uuid.Nil
	rep.CompanyID = companyID
	if isAutoCode(rep.Code) {
		rep.Code = nextAutoCode(&models.SalesRepresentative{}, companyID, "SLS-%03d")
	}
	rep.Code = strings.TrimSpace(rep.Code)
	if rejectDuplicateCode(c, &models.SalesRepresentative{}, companyID, rep.Code, uuid.Nil, "sales") {
		return
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := validateSalesStructure(tx, companyID, &rep); err != nil {
			return err
		}
		if err := tx.Omit(clause.Associations).Create(&rep).Error; err != nil {
			return err
		}
		return recordSalesHistory(tx, &rep, userID, structureSince)
	})
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Gagal membuat data sales: "+err.Error(), nil)
		return
	}
	utils.SendCreated(c, "Sales berhasil dibuat", rep)
}

func (h *MasterHandler) UpdateSalesRep(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	var old models.SalesRepresentative
	if err := database.DB.Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&old).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Sales tidak ditemukan", err.Error())
		return
	}
	in := salesRepInput{SalesRepresentative: old}
	if err := c.ShouldBindJSON(&in); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data sales tidak valid", err.Error())
		return
	}
	rep := in.SalesRepresentative
	rep.ID, rep.CompanyID, rep.CreatedAt = old.ID, companyID, old.CreatedAt
	rep.Code = strings.TrimSpace(rep.Code)
	if rep.Code == "" {
		rep.Code = old.Code
	}
	if rejectDuplicateCode(c, &models.SalesRepresentative{}, companyID, rep.Code, old.ID, "sales") {
		return
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := validateSalesStructure(tx, companyID, &rep); err != nil {
			return err
		}
		if err := tx.Omit(clause.Associations).Save(&rep).Error; err != nil {
			return err
		}
		var n int64
		tx.Model(&models.SalesRepHistory{}).Where("sales_rep_id = ?", rep.ID).Count(&n)
		if n == 0 || normSalesLevel(old.Level) != rep.Level || !sameUUID(old.ParentID, rep.ParentID) {
			return recordSalesHistory(tx, &rep, userID, structureEffective(in.EffectiveDate))
		}
		return nil
	})
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Gagal memperbarui sales: "+err.Error(), nil)
		return
	}
	utils.SendSuccess(c, "Sales berhasil diperbarui", rep)
}

func sameUUID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// ---------- Skema insentif ----------

var defaultIncentiveTiers = []models.IncentiveTier{{MinPct: 0, Rate: 1}, {MinPct: 80, Rate: 2}, {MinPct: 100, Rate: 2.5}, {MinPct: 120, Rate: 3}}

// loadIncentiveScheme: skema unit usaha; dibuat dengan nilai awal bila belum ada.
func loadIncentiveScheme(db *gorm.DB, companyID uuid.UUID) models.IncentiveScheme {
	var s models.IncentiveScheme
	if err := db.Where("company_id = ?", companyID).First(&s).Error; err != nil {
		tiers, _ := json.Marshal(defaultIncentiveTiers)
		s = models.IncentiveScheme{CompanyID: companyID, SalesRate: 2, SpvRate: 1, ManagerRate: 0.5, TiersJSON: string(tiers), OverdueEnabled: true, OverdueMonths: 6}
		db.Create(&s)
	}
	_ = json.Unmarshal([]byte(s.TiersJSON), &s.Tiers)
	if s.Tiers == nil {
		s.Tiers = []models.IncentiveTier{}
	}
	sort.Slice(s.Tiers, func(i, j int) bool { return s.Tiers[i].MinPct < s.Tiers[j].MinPct })
	if s.OverdueMonths <= 0 {
		s.OverdueMonths = 6
	}
	return s
}

// tierRate: tarif sales menurut % pencapaian; tanpa target atau tanpa tingkat → tarif dasar sales.
func tierRate(s models.IncentiveScheme, target, achieved float64) (rate, pct float64) {
	if target <= 0 || len(s.Tiers) == 0 {
		return s.SalesRate, 0
	}
	pct = achieved / target * 100
	rate = 0
	for _, t := range s.Tiers {
		if pct >= t.MinPct {
			rate = t.Rate
		}
	}
	return rate, pct
}

// GET /sales-incentive/scheme
func (h *SalesHandler) GetIncentiveScheme(c *gin.Context) {
	if denyIncentiveAdmin(c) {
		return
	}
	utils.SendSuccess(c, "Skema insentif", loadIncentiveScheme(database.DB, c.MustGet("company_id").(uuid.UUID)))
}

// PUT /sales-incentive/scheme
func (h *SalesHandler) UpdateIncentiveScheme(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	var req struct {
		SalesRate      float64                `json:"sales_rate"`
		SpvRate        float64                `json:"spv_rate"`
		ManagerRate    float64                `json:"manager_rate"`
		Tiers          []models.IncentiveTier `json:"tiers"`
		OverdueEnabled bool                   `json:"overdue_enabled"`
		OverdueMonths  int                    `json:"overdue_months"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data skema tidak valid", err.Error())
		return
	}
	for _, r := range []float64{req.SalesRate, req.SpvRate, req.ManagerRate} {
		if r < 0 || r > 100 {
			utils.SendError(c, http.StatusBadRequest, "Tarif harus 0 - 100%", nil)
			return
		}
	}
	seen := map[float64]bool{}
	for _, t := range req.Tiers {
		if t.MinPct < 0 || t.Rate < 0 || t.Rate > 100 {
			utils.SendError(c, http.StatusBadRequest, "Tingkat target: % pencapaian dan tarif tidak boleh negatif (tarif maks 100%)", nil)
			return
		}
		if seen[t.MinPct] {
			utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Tingkat pencapaian %.0f%% ditulis dua kali", t.MinPct), nil)
			return
		}
		seen[t.MinPct] = true
	}
	if req.OverdueMonths < 1 || req.OverdueMonths > 60 {
		utils.SendError(c, http.StatusBadRequest, "Batas tagihan macet harus 1 - 60 bulan", nil)
		return
	}
	s := loadIncentiveScheme(database.DB, companyID)
	sort.Slice(req.Tiers, func(i, j int) bool { return req.Tiers[i].MinPct < req.Tiers[j].MinPct })
	tiers, _ := json.Marshal(req.Tiers)
	s.SalesRate, s.SpvRate, s.ManagerRate = req.SalesRate, req.SpvRate, req.ManagerRate
	s.TiersJSON, s.Tiers = string(tiers), req.Tiers
	s.OverdueEnabled, s.OverdueMonths, s.UpdatedBy = req.OverdueEnabled, req.OverdueMonths, &userID
	if err := database.DB.Save(&s).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan skema", err.Error())
		return
	}
	if s.Tiers == nil {
		s.Tiers = []models.IncentiveTier{}
	}
	utils.SendSuccess(c, "Skema insentif disimpan. Berlaku untuk perhitungan berikutnya (periode yang sudah disetujui tidak berubah).", s)
}

// ---------- Pelanggan per sales ----------

// defaultSalesForTerritory: sales level SALES satu-satunya yang aktif di wilayah tsb (bila tepat satu).
func defaultSalesForTerritory(db *gorm.DB, companyID uuid.UUID, territoryID *uuid.UUID) *uuid.UUID {
	if territoryID == nil {
		return nil
	}
	var reps []models.SalesRepresentative
	db.Select("id").Where("company_id = ? AND territory_id = ? AND is_active = true AND COALESCE(level, 'SALES') = 'SALES'", companyID, *territoryID).Limit(2).Find(&reps)
	if len(reps) != 1 {
		return nil
	}
	return &reps[0].ID
}

// GET /sales-incentive/customers?territory_id=&sales_rep_id=&unassigned=1&search=
func (h *SalesHandler) IncentiveCustomers(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	type row struct {
		ID            uuid.UUID  `json:"id"`
		Code          string     `json:"code"`
		Name          string     `json:"name"`
		City          string     `json:"city"`
		TerritoryID   *uuid.UUID `json:"territory_id"`
		TerritoryName string     `json:"territory_name"`
		SalesRepID    *uuid.UUID `json:"sales_rep_id"`
		SalesRepName  string     `json:"sales_rep_name"`
		Outstanding   float64    `json:"outstanding"`
	}
	q := `SELECT c.id, c.code, c.name, COALESCE(c.city, '') AS city, c.territory_id, COALESCE(t.name, '') AS territory_name,
			c.sales_rep_id, COALESCE(r.name, '') AS sales_rep_name,
			COALESCE((SELECT SUM(s.remaining_amount) FROM sales s WHERE s.customer_id = c.id AND s.deleted_at IS NULL AND s.status <> 'CANCELLED'), 0) AS outstanding
		FROM customers c
		LEFT JOIN territories t ON t.id = c.territory_id
		LEFT JOIN sales_representatives r ON r.id = c.sales_rep_id
		WHERE c.company_id = ? AND c.deleted_at IS NULL`
	args := []interface{}{companyID}
	if v := c.Query("territory_id"); v != "" {
		if v == "none" {
			q += " AND c.territory_id IS NULL"
		} else {
			q += " AND c.territory_id = ?"
			args = append(args, v)
		}
	}
	if v := c.Query("sales_rep_id"); v != "" {
		q += " AND c.sales_rep_id = ?"
		args = append(args, v)
	}
	if c.Query("unassigned") == "1" {
		q += " AND c.sales_rep_id IS NULL"
	}
	if v := strings.TrimSpace(c.Query("search")); v != "" {
		q += " AND (c.name ILIKE ? OR c.code ILIKE ? OR c.city ILIKE ?)"
		args = append(args, "%"+v+"%", "%"+v+"%", "%"+v+"%")
	}
	q += " ORDER BY c.name LIMIT 1000"
	var rows []row
	database.DB.Raw(q, args...).Scan(&rows)
	if rows == nil {
		rows = []row{}
	}
	utils.SendSuccess(c, "Pelanggan per sales", rows)
}

// POST /sales-incentive/customers/assign {customer_ids, sales_rep_id (kosong = lepas), territory_id (opsional)}
func (h *SalesHandler) AssignIncentiveCustomers(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	var req struct {
		CustomerIDs  []uuid.UUID `json:"customer_ids" binding:"required"`
		SalesRepID   *uuid.UUID  `json:"sales_rep_id"`
		SetTerritory bool        `json:"set_territory"` // ikut pindahkan wilayah pelanggan ke wilayah sales
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.CustomerIDs) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Pilih pelanggan terlebih dulu", nil)
		return
	}
	upd := map[string]interface{}{"sales_rep_id": nil}
	if req.SalesRepID != nil && *req.SalesRepID != uuid.Nil {
		var rep models.SalesRepresentative
		if err := database.DB.Where("id = ? AND company_id = ?", *req.SalesRepID, companyID).First(&rep).Error; err != nil {
			utils.SendError(c, http.StatusBadRequest, "Sales tidak ditemukan", nil)
			return
		}
		upd["sales_rep_id"] = rep.ID
		if req.SetTerritory && rep.TerritoryID != nil {
			upd["territory_id"] = *rep.TerritoryID
		}
	}
	res := database.DB.Model(&models.Customer{}).Where("company_id = ? AND id IN ?", companyID, req.CustomerIDs).Updates(upd)
	if res.Error != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan", res.Error.Error())
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("%d pelanggan diperbarui", res.RowsAffected), nil)
}

func cleanUUIDPtr(id *uuid.UUID) *uuid.UUID {
	if id == nil || *id == uuid.Nil {
		return nil
	}
	return id
}
