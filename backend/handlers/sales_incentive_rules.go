package handlers

// Pelengkap aturan komisi: target bulanan, penggantian faktur macet, check-in kunjungan, dan anti rebutan pelanggan.

import (
	"fmt"
	"log"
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

// periodLocked: bulan ini atau bulan sesudahnya sudah dikunci (DISETUJUI / DIBAYAR).
func periodLocked(db *gorm.DB, companyID uuid.UUID, period string) bool {
	var n int64
	db.Model(&models.IncentivePeriod{}).Where("company_id = ? AND period >= ? AND status <> ?", companyID, period, models.IncentiveDraft).Count(&n)
	return n > 0
}

// ---------- Target bulanan ----------

type targetRow struct {
	SalesRepID   uuid.UUID `json:"sales_rep_id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	Level        string    `json:"level"`
	ParentName   string    `json:"parent_name"`
	TargetOmzet  float64   `json:"target_omzet"`
	TargetOutlet int       `json:"target_outlet"`
	TeamTarget   float64   `json:"team_target"`
	Custom       bool      `json:"custom"` // sudah diisi khusus bulan ini
}

// GET /sales-incentive/targets?period=
func (h *SalesHandler) IncentiveTargets(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	period := defaultPeriod(c)
	f, err := loadPeriodFigures(companyID, period)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	rows := []targetRow{}
	for id, r := range f.ctx.reps {
		_, custom := f.ctx.targets[id]
		if r.DeletedAt.Valid || (!r.IsActive && !custom) {
			continue
		}
		parent, level := f.ctx.positionIn(r)
		omzet, outlet := f.ctx.targetOf(r)
		row := targetRow{SalesRepID: id, Code: r.Code, Name: r.Name, Level: level, TargetOmzet: omzet, TargetOutlet: outlet, Custom: custom}
		if parent != nil && f.ctx.reps[*parent] != nil {
			row.ParentName = f.ctx.reps[*parent].Name
		}
		if p := f.Payouts[id]; p != nil {
			row.TeamTarget = p.TeamTarget
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if a, b := models.SalesLevelRank(rows[i].Level), models.SalesLevelRank(rows[j].Level); a != b {
			return a > b
		}
		return rows[i].Name < rows[j].Name
	})
	utils.SendSuccess(c, "Target sales", gin.H{"period": period, "locked": periodLocked(database.DB, companyID, period), "rows": rows})
}

// PUT /sales-incentive/targets {period, rows: [{sales_rep_id, target_omzet, target_outlet}]}
func (h *SalesHandler) SaveIncentiveTargets(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	var req struct {
		Period string      `json:"period"`
		Rows   []targetRow `json:"rows"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Rows) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Isi target terlebih dulu", nil)
		return
	}
	start, _, err := parsePeriod(req.Period)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	req.Period = start.Format("2006-01")
	if periodLocked(database.DB, companyID, req.Period) {
		utils.SendError(c, http.StatusBadRequest, "Insentif "+req.Period+" sudah dikunci, targetnya tidak bisa diubah", nil)
		return
	}
	var valid []uuid.UUID
	database.DB.Model(&models.SalesRepresentative{}).Where("company_id = ?", companyID).Pluck("id", &valid)
	known := map[uuid.UUID]bool{}
	for _, id := range valid {
		known[id] = true
	}
	list := make([]models.SalesTarget, 0, len(req.Rows))
	for _, r := range req.Rows {
		if !known[r.SalesRepID] || r.TargetOmzet < 0 || r.TargetOutlet < 0 {
			utils.SendError(c, http.StatusBadRequest, "Target tidak valid: sales tidak ditemukan atau angkanya negatif", nil)
			return
		}
		known[r.SalesRepID] = false // satu baris per sales
		list = append(list, models.SalesTarget{CompanyID: companyID, SalesRepID: r.SalesRepID, Period: req.Period, TargetOmzet: round2(r.TargetOmzet), TargetOutlet: r.TargetOutlet, UpdatedBy: &userID})
	}
	err = database.DB.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "sales_rep_id"}, {Name: "period"}},
		DoUpdates: clause.AssignmentColumns([]string{"target_omzet", "target_outlet", "updated_by", "updated_at"})}).Create(&list).Error
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan target", err.Error())
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("Target %s untuk %d sales disimpan", req.Period, len(list)), nil)
}

// ---------- Faktur macet yang diganti sales ----------

// openDeductions: jumlah penggantian yang masih berlaku per faktur.
func openDeductions(db *gorm.DB, companyID uuid.UUID) map[uuid.UUID]float64 {
	var rows []struct {
		SaleID uuid.UUID
		Amount float64
	}
	db.Raw("SELECT sale_id, SUM(amount) AS amount FROM incentive_deductions WHERE company_id = ? AND deleted_at IS NULL AND cancelled_at IS NULL GROUP BY sale_id", companyID).Scan(&rows)
	out := map[uuid.UUID]float64{}
	for _, r := range rows {
		out[r.SaleID] = round2(r.Amount)
	}
	return out
}

// GET /sales-incentive/deductions
func (h *SalesHandler) IncentiveDeductions(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	type row struct {
		models.IncentiveDeduction
		SalesName string  `json:"sales_name"`
		UserName  string  `json:"user_name"`
		Remaining float64 `json:"remaining"` // sisa tagihan faktur sekarang
		Refunded  bool    `json:"refunded"`
	}
	rows := []row{}
	database.DB.Raw(`SELECT d.*, COALESCE(r.name, '') AS sales_name, COALESCE(u.full_name, '') AS user_name, COALESCE(s.remaining_amount, 0) AS remaining,
			EXISTS (SELECT 1 FROM incentive_deductions x WHERE x.refund_of_id = d.id AND x.deleted_at IS NULL AND x.cancelled_at IS NULL) AS refunded
		FROM incentive_deductions d LEFT JOIN sales_representatives r ON r.id = d.sales_rep_id LEFT JOIN users u ON u.id = d.created_by LEFT JOIN sales s ON s.id = d.sale_id
		WHERE d.company_id = ? AND d.deleted_at IS NULL ORDER BY d.created_at DESC LIMIT 500`, companyID).Scan(&rows)
	utils.SendSuccess(c, "Penggantian faktur", rows)
}

// POST /sales-incentive/deductions {sale_id, amount, period, note}
func (h *SalesHandler) CreateIncentiveDeduction(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	var req struct {
		SaleID uuid.UUID `json:"sale_id"`
		Amount float64   `json:"amount"`
		Period string    `json:"period"`
		Note   string    `json:"note"`
	}
	_ = c.ShouldBindJSON(&req)
	start, _, err := parsePeriod(req.Period)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	period := start.Format("2006-01")
	ctx, _ := newIncCtx(database.DB, companyID, period)
	var inv *recvInvoice
	for _, i := range openInvoices(ctx) {
		if i.SaleID == req.SaleID {
			v := i
			inv = &v
			break
		}
	}
	switch {
	case inv == nil:
		err = fmt.Errorf("faktur tidak ditemukan atau sudah lunas")
	case !ctx.scheme.OverdueEnabled:
		err = fmt.Errorf("aturan penggantian faktur sedang dimatikan di Aturan Insentif")
	case !inv.Overdue:
		err = fmt.Errorf("faktur %s belum lewat %d bulan", inv.InvoiceNo, ctx.scheme.OverdueMonths)
	case inv.SellerID == nil:
		err = fmt.Errorf("faktur %s belum punya sales", inv.InvoiceNo)
	case req.Amount <= 0:
		err = fmt.Errorf("jumlah penggantian harus lebih dari 0")
	}
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	d := models.IncentiveDeduction{CompanyID: companyID, SalesRepID: *inv.SellerID, SaleID: inv.SaleID, InvoiceNo: inv.InvoiceNo, Customer: inv.Customer,
		Period: period, Amount: round2(req.Amount), Note: clip(strings.TrimSpace(req.Note), 200), CreatedBy: userID}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var locked string // dua kali klik tidak boleh memotong dua kali
		tx.Raw("SELECT invoice_no FROM sales WHERE id = ? FOR UPDATE", inv.SaleID).Scan(&locked)
		if periodLocked(tx, companyID, period) {
			return fmt.Errorf("insentif %s sudah dikunci. Pilih bulan yang belum dikunci", period)
		}
		if already := openDeductions(tx, companyID)[inv.SaleID]; already+d.Amount > inv.Remaining+0.5 {
			return fmt.Errorf("jumlah penggantian melebihi sisa tagihan %s (sudah diganti %s)", formatRp(inv.Remaining), formatRp(already))
		}
		return tx.Create(&d).Error
	})
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	utils.SendCreated(c, fmt.Sprintf("Penggantian faktur %s sebesar %s dipotong dari insentif %s bulan %s", d.InvoiceNo, formatRp(d.Amount), ctx.reps[d.SalesRepID].Name, period), d)
}

// POST /sales-incentive/deductions/:id/cancel — bulan belum dikunci: dibatalkan; sudah dikunci: dikembalikan di bulan berjalan.
func (h *SalesHandler) CancelIncentiveDeduction(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	msg := ""
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var d models.IncentiveDeduction
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ? AND cancelled_at IS NULL", c.Param("id"), companyID).First(&d).Error != nil {
			return fmt.Errorf("penggantian tidak ditemukan atau sudah dibatalkan")
		}
		var refunds int64
		tx.Model(&models.IncentiveDeduction{}).Where("refund_of_id = ? AND cancelled_at IS NULL", d.ID).Count(&refunds)
		locked := periodLocked(tx, companyID, d.Period)
		if refunds > 0 || (d.Amount < 0 && locked) {
			return fmt.Errorf("penggantian ini sudah dikembalikan")
		}
		if !locked {
			msg = "Penggantian faktur " + d.InvoiceNo + " dibatalkan"
			return tx.Model(&d).Updates(map[string]interface{}{"cancelled_at": time.Now(), "cancelled_by": userID}).Error
		}
		period := time.Now().Format("2006-01")
		if periodLocked(tx, companyID, period) {
			return fmt.Errorf("insentif bulan berjalan sudah dikunci")
		}
		msg = fmt.Sprintf("%s dikembalikan ke sales di insentif %s", formatRp(d.Amount), period)
		return tx.Create(&models.IncentiveDeduction{CompanyID: companyID, SalesRepID: d.SalesRepID, SaleID: d.SaleID, InvoiceNo: d.InvoiceNo, Customer: d.Customer,
			Period: period, Amount: -d.Amount, Note: "Potongan bulan " + d.Period, CreatedBy: userID, RefundOfID: &d.ID}).Error
	})
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	utils.SendSuccess(c, msg, nil)
}

// ---------- Kunjungan & anti rebutan pelanggan ----------

// CustomerCare: kapan terakhir dikunjungi, sampai kapan dikunci, dan berapa hari lagi dilepas otomatis.
type CustomerCare struct {
	SalesAssignedAt *time.Time `json:"sales_assigned_at"`
	SalesReleasedAt *time.Time `json:"sales_released_at"`
	LastVisitAt     *time.Time `json:"last_visit_at"`
	LastVisitPlace  string     `json:"last_visit_place"` // alamat / koordinat check-in terakhir, kosong = tanpa lokasi
	RepLogin        bool       `json:"-"`
	LockedUntil     *time.Time `gorm:"-" json:"locked_until"`
	ReleaseInDays   *int       `gorm:"-" json:"release_in_days"` // nil = tidak berlaku
}

// customerCareCols: kolom CustomerCare untuk tabel customers beralias c.
const customerCareCols = `c.sales_assigned_at, c.sales_released_at,
	(SELECT MAX(v.visited_at) FROM customer_visits v WHERE v.customer_id = c.id AND v.deleted_at IS NULL) AS last_visit_at,
	COALESCE((SELECT COALESCE(NULLIF(v.address, ''), v.latitude || ', ' || v.longitude) FROM customer_visits v
		WHERE v.customer_id = c.id AND v.deleted_at IS NULL ORDER BY v.visited_at DESC LIMIT 1), '') AS last_visit_place,
	EXISTS (SELECT 1 FROM sales_representatives rl WHERE rl.id = c.sales_rep_id AND rl.user_id IS NOT NULL) AS rep_login`

func (cc *CustomerCare) fill(s models.IncentiveScheme, owned bool) {
	if !owned || cc.SalesAssignedAt == nil {
		return
	}
	now := time.Now()
	if until := cc.SalesAssignedAt.AddDate(0, s.LockMonths, 0); s.LockMonths > 0 && until.After(now) {
		cc.LockedUntil = &until
	}
	if s.ReleaseDays > 0 && cc.RepLogin {
		last := *cc.SalesAssignedAt
		if cc.LastVisitAt != nil && cc.LastVisitAt.After(last) {
			last = *cc.LastVisitAt
		}
		left := s.ReleaseDays - int(now.Sub(last).Hours()/24)
		if left < 0 {
			left = 0
		}
		cc.ReleaseInDays = &left
	}
}

// customerLocked: alasan pelanggan belum boleh dipindah ke sales lain ("" = boleh).
// Dikecualikan: sales lama sudah nonaktif / resign, atau baru ditetapkan kurang dari 24 jam (membetulkan salah pilih).
func customerLocked(db *gorm.DB, s models.IncentiveScheme, cu *models.Customer, to *uuid.UUID) string {
	if cu.SalesRepID == nil || sameUUID(cu.SalesRepID, to) || s.LockMonths <= 0 || cu.SalesAssignedAt == nil {
		return ""
	}
	until := cu.SalesAssignedAt.AddDate(0, s.LockMonths, 0)
	if !until.After(time.Now()) || time.Since(*cu.SalesAssignedAt) < 24*time.Hour {
		return ""
	}
	var rep models.SalesRepresentative
	if db.Where("id = ?", *cu.SalesRepID).First(&rep).Error != nil || !rep.IsActive {
		return ""
	}
	if rep.UserID != nil {
		var active int64
		db.Model(&models.User{}).Where("id = ? AND is_active = true", *rep.UserID).Count(&active)
		if active == 0 {
			return ""
		}
	}
	return fmt.Sprintf("%s masih dikunci untuk %s sampai %s", cu.Name, rep.Name, until.Format("02/01/2006"))
}

// moveCustomerSales: ganti sales penanggung jawab di struct pelanggan & catat riwayatnya (pemanggil yang menyimpan pelanggannya).
func moveCustomerSales(tx *gorm.DB, cu *models.Customer, to, userID *uuid.UUID, note string) error {
	if sameUUID(cu.SalesRepID, to) {
		return nil
	}
	from := copyUUID(cu.SalesRepID)
	now := time.Now()
	// Pesanan / faktur lama yang belum bernama sales selama ini dihitung ke sales lama: tulis namanya sebelum pelanggan pindah,
	// supaya omzetnya tidak ikut pindah. Yang baru ditetapkan < 24 jam dianggap salah pilih.
	if from != nil && cu.SalesAssignedAt != nil && now.Sub(*cu.SalesAssignedAt) >= 24*time.Hour {
		for _, t := range []string{"sales", "sales_orders"} {
			if err := tx.Exec("UPDATE "+t+" SET sales_rep_id = ? WHERE customer_id = ? AND sales_rep_id IS NULL", *from, cu.ID).Error; err != nil {
				return err
			}
		}
	}
	cu.SalesRepID, cu.SalesAssignedAt, cu.SalesReleasedAt = copyUUID(to), nil, nil
	if to != nil {
		cu.SalesAssignedAt = &now
	}
	return tx.Create(&models.CustomerSalesLog{CompanyID: cu.CompanyID, CustomerID: cu.ID, FromRepID: from, ToRepID: copyUUID(to), UserID: userID, Note: note}).Error
}

// validPosition: koordinat masuk akal. 0,0 = HP belum mendapat lokasi.
func validPosition(lat, lng *float64) bool {
	return lat != nil && lng != nil && *lat >= -90 && *lat <= 90 && *lng >= -180 && *lng <= 180 && (*lat != 0 || *lng != 0)
}

// POST /sales-incentive/me/visits {customer_id, note, latitude, longitude, accuracy, address} — check-in di pelanggan.
// Jamnya memakai jam server. Tanpa lokasi (GPS mati / izin ditolak / aplikasi lama) tetap dicatat.
func (h *SalesHandler) CheckInCustomer(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	rep := myRep(c)
	if rep == nil {
		return
	}
	var req struct {
		CustomerID uuid.UUID `json:"customer_id"`
		Note       string    `json:"note"`
		Latitude   *float64  `json:"latitude"`
		Longitude  *float64  `json:"longitude"`
		Accuracy   float64   `json:"accuracy"`
		Address    string    `json:"address"`
	}
	_ = c.ShouldBindJSON(&req)
	located := validPosition(req.Latitude, req.Longitude)
	if !located {
		req.Latitude, req.Longitude, req.Accuracy, req.Address = nil, nil, 0, ""
	}
	req.Address = clip(strings.TrimSpace(req.Address), 500)
	var cu models.Customer
	if database.DB.Where("id = ? AND company_id = ?", req.CustomerID, companyID).First(&cu).Error != nil {
		utils.SendError(c, http.StatusNotFound, "Pelanggan tidak ditemukan", nil)
		return
	}
	if denyCustomerScope(c, cu.ID) {
		return
	}
	now := time.Now()
	var v models.CustomerVisit
	if database.DB.Where("customer_id = ? AND user_id = ? AND visited_at > ?", cu.ID, userID, now.Add(-10*time.Minute)).Limit(1).Find(&v).RowsAffected > 0 {
		msg := "Kunjungan ke " + cu.Name + " sudah tercatat jam " + v.VisitedAt.In(time.Local).Format("15:04")
		if located && v.Latitude == nil { // check-in pertama tanpa lokasi: lengkapi, yang sudah ada lokasinya tidak diganti
			v.Latitude, v.Longitude, v.Accuracy, v.Address = req.Latitude, req.Longitude, req.Accuracy, req.Address
			if err := database.DB.Model(&v).Select("Latitude", "Longitude", "Accuracy", "Address").Updates(&v).Error; err != nil {
				utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan lokasi kunjungan", err.Error())
				return
			}
			msg += ", lokasinya sudah dilengkapi"
		}
		utils.SendSuccess(c, msg, v)
		return
	}
	v = models.CustomerVisit{CompanyID: companyID, CustomerID: cu.ID, SalesRepID: rep, UserID: userID, VisitedAt: now, Note: clip(strings.TrimSpace(req.Note), 500),
		Latitude: req.Latitude, Longitude: req.Longitude, Accuracy: req.Accuracy, Address: req.Address}
	if err := database.DB.Create(&v).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mencatat kunjungan", err.Error())
		return
	}
	utils.SendCreated(c, "Kunjungan ke "+cu.Name+" tercatat jam "+now.Format("15:04"), v)
}

// GET /sales-incentive/me/visits?customer_id= — 20 kunjungan terakhir (akun sales, sesuai batas datanya).
func (h *SalesHandler) CustomerVisits(c *gin.Context) {
	if myRep(c) != nil {
		sendCustomerVisits(c)
	}
}

// GET /sales-incentive/visits?customer_id= — sama, untuk Admin / Keuangan di Pelanggan Sales.
func (h *SalesHandler) IncentiveCustomerVisits(c *gin.Context) {
	if !denyIncentiveAdmin(c) {
		sendCustomerVisits(c)
	}
}

func sendCustomerVisits(c *gin.Context) {
	id, err := uuid.Parse(c.Query("customer_id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Pelanggan tidak valid", nil)
		return
	}
	if denyCustomerScope(c, id) {
		return
	}
	type row struct {
		VisitedAt time.Time `json:"visited_at"`
		SalesName string    `json:"sales_name"`
		Note      string    `json:"note"`
		Latitude  *float64  `json:"latitude"`
		Longitude *float64  `json:"longitude"`
		Accuracy  float64   `json:"accuracy"`
		Address   string    `json:"address"`
	}
	rows := []row{}
	database.DB.Raw(`SELECT v.visited_at, COALESCE(r.name, u.full_name, '') AS sales_name, v.note, v.latitude, v.longitude, v.accuracy, v.address FROM customer_visits v
		LEFT JOIN sales_representatives r ON r.id = v.sales_rep_id LEFT JOIN users u ON u.id = v.user_id
		WHERE v.company_id = ? AND v.customer_id = ? AND v.deleted_at IS NULL ORDER BY v.visited_at DESC LIMIT 20`, c.MustGet("company_id").(uuid.UUID), id).Scan(&rows)
	utils.SendSuccess(c, "Kunjungan", rows)
}

// StartCustomerReleaseWatcher: tiap jam melepas pelanggan yang tidak dikunjungi lewat batas hari di Aturan Insentif.
func StartCustomerReleaseWatcher() {
	// Pelanggan yang sudah punya sales sebelum aturan ini ada: hitungannya mulai hari ini
	database.DB.Exec("UPDATE customers SET sales_assigned_at = now() WHERE sales_rep_id IS NOT NULL AND sales_assigned_at IS NULL AND deleted_at IS NULL")
	go func() {
		for {
			releaseIdleCustomers()
			time.Sleep(time.Hour)
		}
	}()
}

func releaseIdleCustomers() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[Insentif] lepas pelanggan panic: %v", r)
		}
	}()
	var schemes []models.IncentiveScheme
	database.DB.Where("release_days > 0").Find(&schemes)
	for _, s := range schemes {
		// hanya sales yang punya akun HP: yang tidak punya akun tidak mungkin check-in
		var list []models.Customer
		database.DB.Raw(`SELECT c.* FROM customers c JOIN sales_representatives r ON r.id = c.sales_rep_id AND r.user_id IS NOT NULL
			WHERE c.company_id = ? AND c.deleted_at IS NULL AND c.sales_assigned_at IS NOT NULL
				AND GREATEST(c.sales_assigned_at, (SELECT MAX(v.visited_at) FROM customer_visits v WHERE v.customer_id = c.id AND v.deleted_at IS NULL)) < ?`,
			s.CompanyID, time.Now().AddDate(0, 0, -s.ReleaseDays)).Scan(&list)
		for i := range list {
			cu := &list[i]
			from := *cu.SalesRepID
			err := database.DB.Transaction(func(tx *gorm.DB) error {
				if err := moveCustomerSales(tx, cu, nil, nil, fmt.Sprintf("Lepas otomatis: tidak ada kunjungan %d hari", s.ReleaseDays)); err != nil {
					return err
				}
				return tx.Model(&models.Customer{}).Where("id = ? AND sales_rep_id = ?", cu.ID, from).
					Updates(map[string]interface{}{"sales_rep_id": nil, "sales_assigned_at": nil, "sales_released_at": time.Now()}).Error
			})
			if err != nil {
				log.Printf("[Insentif] gagal melepas pelanggan %s: %v", cu.Code, err)
			}
		}
	}
}
