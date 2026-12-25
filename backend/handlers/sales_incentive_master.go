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
	rep.Name = strings.TrimSpace(rep.Name)
	if rep.Name == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama sales wajib diisi", nil)
		return
	}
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
	// JSON menimpa isi pointer yang sama dengan `old`; salin dulu agar atasan lama tetap bisa dibandingkan
	in.ParentID, in.TerritoryID, in.UserID = copyUUID(old.ParentID), copyUUID(old.TerritoryID), copyUUID(old.UserID)
	if err := c.ShouldBindJSON(&in); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data sales tidak valid", err.Error())
		return
	}
	rep := in.SalesRepresentative
	rep.ID, rep.CompanyID, rep.CreatedAt = old.ID, companyID, old.CreatedAt
	rep.Name = strings.TrimSpace(rep.Name)
	if rep.Name == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama sales wajib diisi", nil)
		return
	}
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

func copyUUID(id *uuid.UUID) *uuid.UUID {
	if id == nil {
		return nil
	}
	v := *id
	return &v
}

func sameUUID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// ---------- Skema insentif ----------

// Tingkat awal sesuai aturan komisi; semua angkanya bisa diubah di Aturan Insentif.
var (
	defaultIncentiveTiers = []models.IncentiveTier{{MinPct: 0}, {MinPct: 60, Rate: 1}, {MinPct: 80, Rate: 2, Bonus: 0.1}, {MinPct: 85, Rate: 2, Bonus: 0.2}, {MinPct: 100, Rate: 2.5, Bonus: 0.35}, {MinPct: 120, Rate: 3, Bonus: 0.35}}
	defaultOutletBonus    = []models.IncentiveOutletBonus{{Count: 3, Amount: 300000}, {Count: 4, Amount: 500000}, {Count: 5, Amount: 750000}}
	bonusSales            = [3]float64{0.1, 0.2, 0.35} // lebih dari 80%, 85%, 100%
	bonusSpv              = [3]float64{0.05, 0.1, 0.15}
	bonusManager          = [3]float64{0.03, 0.05, 0.08}
)

func teamTiers(rate float64, bonus [3]float64) []models.IncentiveTier {
	return []models.IncentiveTier{{MinPct: 0}, {MinPct: 60, Rate: rate}, {MinPct: 80, Rate: rate, Bonus: bonus[0]}, {MinPct: 85, Rate: rate, Bonus: bonus[1]}, {MinPct: 100, Rate: rate, Bonus: bonus[2]}}
}

// upgradeSalesTiers: tingkat lama (satu tarif) → insentif sistem + bonus omzet. Tarif lama tetap dipakai sebagai insentif sistem.
func upgradeSalesTiers(old []models.IncentiveTier) []models.IncentiveTier {
	if len(old) == 0 {
		return defaultIncentiveTiers
	}
	points := []float64{60, 80, 85, 100}
	for _, t := range old {
		if t.MinPct > 60 && t.MinPct != 80 && t.MinPct != 85 && t.MinPct != 100 {
			points = append(points, t.MinPct)
		}
	}
	sort.Float64s(points)
	out := []models.IncentiveTier{{MinPct: 0}}
	for _, m := range points {
		n := models.IncentiveTier{MinPct: m}
		for _, t := range old {
			if m >= t.MinPct {
				n.Rate = t.Rate
			}
		}
		for i, min := range []float64{80, 85, 100} {
			if m >= min {
				n.Bonus = bonusSales[i]
			}
		}
		out = append(out, n)
	}
	return out
}

func tiersJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func parseTiers(raw string) []models.IncentiveTier {
	out := []models.IncentiveTier{}
	_ = json.Unmarshal([]byte(raw), &out)
	sort.Slice(out, func(i, j int) bool { return out[i].MinPct < out[j].MinPct })
	return out
}

// loadIncentiveScheme: skema unit usaha; dibuat dengan nilai awal bila belum ada.
func loadIncentiveScheme(db *gorm.DB, companyID uuid.UUID) models.IncentiveScheme {
	var s models.IncentiveScheme
	if err := db.Where("company_id = ?", companyID).First(&s).Error; err != nil {
		s = models.IncentiveScheme{CompanyID: companyID, SalesRate: 2, SpvRate: 1, ManagerRate: 0.5, TiersJSON: tiersJSON(defaultIncentiveTiers),
			SpvTiersJSON: tiersJSON(teamTiers(1, bonusSpv)), ManagerTiersJSON: tiersJSON(teamTiers(0.5, bonusManager)), OutletBonusJSON: tiersJSON(defaultOutletBonus),
			OutletTarget: 3, OutletSpvRate: 50000, OutletManagerRate: 25000, LockMonths: 3, ReleaseDays: 30, OverdueEnabled: true, OverdueMonths: 6}
		db.Create(&s)
	} else if s.SpvTiersJSON == "" { // aturan sebelum ada tingkat per jabatan: sesuaikan sekali
		s.TiersJSON = tiersJSON(upgradeSalesTiers(parseTiers(s.TiersJSON)))
		s.SpvTiersJSON, s.ManagerTiersJSON, s.OutletBonusJSON = tiersJSON(teamTiers(s.SpvRate, bonusSpv)), tiersJSON(teamTiers(s.ManagerRate, bonusManager)), tiersJSON(defaultOutletBonus)
		db.Model(&models.IncentiveScheme{}).Where("id = ?", s.ID).Updates(map[string]interface{}{"tiers_json": s.TiersJSON, "spv_tiers_json": s.SpvTiersJSON,
			"manager_tiers_json": s.ManagerTiersJSON, "outlet_bonus_json": s.OutletBonusJSON})
	}
	s.Tiers, s.SpvTiers, s.ManagerTiers = parseTiers(s.TiersJSON), parseTiers(s.SpvTiersJSON), parseTiers(s.ManagerTiersJSON)
	s.OutletBonus = []models.IncentiveOutletBonus{}
	_ = json.Unmarshal([]byte(s.OutletBonusJSON), &s.OutletBonus)
	sort.Slice(s.OutletBonus, func(i, j int) bool { return s.OutletBonus[i].Count < s.OutletBonus[j].Count })
	if s.OverdueMonths <= 0 {
		s.OverdueMonths = 6
	}
	return s
}

// tierRate: tingkat tertinggi yang syaratnya sudah DILEWATI (lebih dari, bukan sama dengan).
// Dibandingkan dalam rupiah agar pembulatan persen tidak menggeser tingkat.
func tierRate(tiers []models.IncentiveTier, target, achieved float64) (rate, bonus float64) {
	if target <= 0 {
		return 0, 0
	}
	for _, t := range tiers {
		if achieved > target*t.MinPct/100+0.005 {
			rate, bonus = t.Rate, t.Bonus
		}
	}
	return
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
	s := loadIncentiveScheme(database.DB, companyID)
	req := s // yang tidak dikirim tetap memakai nilai lama
	req.Tiers, req.SpvTiers, req.ManagerTiers, req.OutletBonus = nil, nil, nil, nil
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data skema tidak valid", err.Error())
		return
	}
	fail := func(msg string) { utils.SendError(c, http.StatusBadRequest, msg, nil) }
	if req.SalesRate < 0 || req.SalesRate > 100 {
		fail("Tarif harus 0 - 100%")
		return
	}
	for name, list := range map[string][]models.IncentiveTier{"Sales": req.Tiers, "SPV": req.SpvTiers, "Manager": req.ManagerTiers} {
		if len(list) == 0 {
			fail("Tingkat pencapaian " + name + " belum diisi")
			return
		}
		seen := map[float64]bool{}
		for _, t := range list {
			if t.MinPct < 0 || t.Rate < 0 || t.Bonus < 0 || t.Rate+t.Bonus > 100 {
				fail("Tingkat " + name + ": % pencapaian, insentif, dan bonus tidak boleh negatif (jumlah tarif maksimal 100%)")
				return
			}
			if seen[t.MinPct] {
				fail(fmt.Sprintf("Tingkat %s: pencapaian %v%% ditulis dua kali", name, t.MinPct))
				return
			}
			seen[t.MinPct] = true
		}
	}
	seenCount := map[int]bool{}
	for _, b := range req.OutletBonus {
		if b.Count < 1 || b.Amount < 0 || seenCount[b.Count] {
			fail("Bonus outlet baru: jumlah outlet minimal 1 dan tidak boleh ditulis dua kali")
			return
		}
		seenCount[b.Count] = true
	}
	if req.OutletTarget < 0 || req.OutletWindow < 0 || req.OutletWindow > 12 || req.OutletSpvRate < 0 || req.OutletManagerRate < 0 {
		fail("Aturan outlet baru tidak valid")
		return
	}
	if req.LockMonths < 0 || req.LockMonths > 60 || req.ReleaseDays < 0 || req.ReleaseDays > 365 {
		fail("Kunci pelanggan 0 - 60 bulan, lepas otomatis 0 - 365 hari")
		return
	}
	if req.OverdueMonths < 1 || req.OverdueMonths > 60 {
		fail("Batas faktur belum lunas harus 1 - 60 bulan")
		return
	}
	if req.OutletBonus == nil {
		req.OutletBonus = []models.IncentiveOutletBonus{}
	}
	s.SalesRate, s.OverdueEnabled, s.OverdueMonths, s.UpdatedBy = req.SalesRate, req.OverdueEnabled, req.OverdueMonths, &userID
	s.OutletTarget, s.OutletWindow, s.OutletSpvRate, s.OutletManagerRate = req.OutletTarget, req.OutletWindow, req.OutletSpvRate, req.OutletManagerRate
	s.LockMonths, s.ReleaseDays = req.LockMonths, req.ReleaseDays
	s.TiersJSON, s.SpvTiersJSON, s.ManagerTiersJSON, s.OutletBonusJSON = tiersJSON(req.Tiers), tiersJSON(req.SpvTiers), tiersJSON(req.ManagerTiers), tiersJSON(req.OutletBonus)
	if err := database.DB.Save(&s).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan skema", err.Error())
		return
	}
	utils.SendSuccess(c, "Aturan insentif disimpan. Berlaku untuk perhitungan berikutnya (periode yang sudah dikunci tidak berubah).", loadIncentiveScheme(database.DB, companyID))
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
		CustomerCare
	}
	q := `SELECT c.id, c.code, c.name, COALESCE(c.city, '') AS city, c.territory_id, COALESCE(t.name, '') AS territory_name,
			c.sales_rep_id, COALESCE(r.name, '') AS sales_rep_name,
			COALESCE((SELECT SUM(s.remaining_amount) FROM sales s WHERE s.customer_id = c.id AND s.deleted_at IS NULL AND s.status <> 'CANCELLED'), 0) AS outstanding, ` + customerCareCols + `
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
	scheme := loadIncentiveScheme(database.DB, companyID)
	for i := range rows {
		rows[i].fill(scheme, rows[i].SalesRepID != nil)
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
	var rep *models.SalesRepresentative
	if req.SalesRepID != nil && *req.SalesRepID != uuid.Nil {
		rep = &models.SalesRepresentative{}
		if err := database.DB.Where("id = ? AND company_id = ?", *req.SalesRepID, companyID).First(rep).Error; err != nil {
			utils.SendError(c, http.StatusBadRequest, "Sales tidak ditemukan", nil)
			return
		}
	}
	userID := c.MustGet("user_id").(uuid.UUID)
	scheme := loadIncentiveScheme(database.DB, companyID)
	var custs []models.Customer
	database.DB.Where("company_id = ? AND id IN ?", companyID, req.CustomerIDs).Find(&custs)
	changed, locked := 0, []string{}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		for i := range custs {
			cu := &custs[i]
			var to *uuid.UUID
			if rep != nil {
				to = &rep.ID
			}
			if msg := customerLocked(tx, scheme, cu, to); msg != "" {
				locked = append(locked, msg)
				continue
			}
			if err := moveCustomerSales(tx, cu, to, &userID, ""); err != nil {
				return err
			}
			upd := map[string]interface{}{"sales_rep_id": cu.SalesRepID, "sales_assigned_at": cu.SalesAssignedAt, "sales_released_at": cu.SalesReleasedAt}
			if rep != nil && req.SetTerritory && rep.TerritoryID != nil {
				upd["territory_id"] = *rep.TerritoryID
			}
			if err := tx.Model(&models.Customer{}).Where("id = ?", cu.ID).Updates(upd).Error; err != nil {
				return err
			}
			changed++
		}
		return nil
	})
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan", err.Error())
		return
	}
	if changed == 0 && len(locked) > 0 {
		utils.SendError(c, http.StatusConflict, strings.Join(locked, "\n"), nil)
		return
	}
	msg := fmt.Sprintf("%d pelanggan diperbarui", changed)
	if len(locked) > 0 {
		msg += fmt.Sprintf(". %d tidak dipindahkan:\n%s", len(locked), strings.Join(locked, "\n"))
	}
	utils.SendSuccess(c, msg, nil)
}

func cleanUUIDPtr(id *uuid.UUID) *uuid.UUID {
	if id == nil || *id == uuid.Nil {
		return nil
	}
	return id
}
