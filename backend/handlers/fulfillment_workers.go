package handlers

// Pengaturan alur picking, status Ready picker/checker, jejak audit, dan peringatan waktu.

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ==========================================
// Pengaturan
// ==========================================

const (
	ffKeyPickSmall  = "fulfillment_pick_min_small"  // < 10 item
	ffKeyPickMedium = "fulfillment_pick_min_medium" // 10 - 20 item
	ffKeyPickLarge  = "fulfillment_pick_min_large"  // > 20 item
	ffKeyClaimWarn  = "fulfillment_claim_warn_min"  // nota belum diambil picker
	ffKeyFleet      = "fulfillment_fleet"           // daftar kurir / armada (JSON array)
)

var ffDefaults = map[string]int{ffKeyPickSmall: 5, ffKeyPickMedium: 10, ffKeyPickLarge: 15, ffKeyClaimWarn: 3}

func ffSettingRaw(companyID uuid.UUID, key string) string {
	var val string
	database.DB.Raw("SELECT value FROM settings WHERE company_id = ? AND key = ? AND deleted_at IS NULL ORDER BY updated_at DESC LIMIT 1", companyID, key).Scan(&val)
	return strings.TrimSpace(val)
}

func ffSettingInt(companyID uuid.UUID, key string) int {
	if n, err := strconv.Atoi(ffSettingRaw(companyID, key)); err == nil && n > 0 {
		return n
	}
	return ffDefaults[key]
}

func ffSaveSetting(companyID uuid.UUID, key, val, desc string) {
	var s models.Setting
	if database.DB.Where("company_id = ? AND key = ?", companyID, key).First(&s).Error == nil {
		database.DB.Model(&s).Update("value", val)
	} else {
		database.DB.Create(&models.Setting{CompanyID: companyID, Key: key, Value: val, Group: "SALES", Description: desc})
	}
}

func ffFleet(companyID uuid.UUID) []string {
	var out []string
	if raw := ffSettingRaw(companyID, ffKeyFleet); raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	if len(out) == 0 {
		out = []string{"Kurir Internal", "Ekspedisi (JNE / J&T / dll)", "Diambil Sendiri"}
	}
	return out
}

// ffPickLimitMinutes: batas waktu picking sesuai jumlah baris nota.
func ffPickLimitMinutes(companyID uuid.UUID, itemCount int) int {
	switch {
	case itemCount < 10:
		return ffSettingInt(companyID, ffKeyPickSmall)
	case itemCount <= 20:
		return ffSettingInt(companyID, ffKeyPickMedium)
	default:
		return ffSettingInt(companyID, ffKeyPickLarge)
	}
}

func ffSettingsPayload(companyID uuid.UUID) gin.H {
	var bt string
	database.DB.Raw("SELECT business_type FROM companies WHERE id = ?", companyID).Scan(&bt)
	return gin.H{
		"enabled":         fulfillmentEnabled(database.DB, companyID),
		"is_pbf":          strings.ToUpper(bt) == "PBF",
		"pick_min_small":  ffSettingInt(companyID, ffKeyPickSmall),
		"pick_min_medium": ffSettingInt(companyID, ffKeyPickMedium),
		"pick_min_large":  ffSettingInt(companyID, ffKeyPickLarge),
		"claim_warn_min":  ffSettingInt(companyID, ffKeyClaimWarn),
		"fleet":           ffFleet(companyID),
	}
}

// GET /fulfillment/settings
func (h *SalesHandler) GetFulfillmentSetting(c *gin.Context) {
	utils.SendSuccess(c, "Pengaturan alur picking", ffSettingsPayload(c.MustGet("company_id").(uuid.UUID)))
}

// PUT /fulfillment/settings {enabled?, pick_min_small?, pick_min_medium?, pick_min_large?, claim_warn_min?, fleet?}
func (h *SalesHandler) UpdateFulfillmentSetting(c *gin.Context) {
	if !isFulfillmentAdmin(c) {
		utils.SendError(c, http.StatusForbidden, "Hanya Admin", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req struct {
		Enabled       *bool    `json:"enabled"`
		PickMinSmall  *int     `json:"pick_min_small"`
		PickMinMedium *int     `json:"pick_min_medium"`
		PickMinLarge  *int     `json:"pick_min_large"`
		ClaimWarnMin  *int     `json:"claim_warn_min"`
		Fleet         []string `json:"fleet"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", nil)
		return
	}
	if req.Enabled != nil {
		ffSaveSetting(companyID, ffSettingKey, strconv.FormatBool(*req.Enabled), "Faktur penjualan PBF lewat alur picking & pengecekan (HP)")
	}
	for key, v := range map[string]*int{ffKeyPickSmall: req.PickMinSmall, ffKeyPickMedium: req.PickMinMedium, ffKeyPickLarge: req.PickMinLarge, ffKeyClaimWarn: req.ClaimWarnMin} {
		if v == nil {
			continue
		}
		if *v < 1 || *v > 240 {
			utils.SendError(c, http.StatusBadRequest, "Batas waktu harus 1 - 240 menit", nil)
			return
		}
		ffSaveSetting(companyID, key, strconv.Itoa(*v), "Batas waktu alur picking (menit)")
	}
	if req.Fleet != nil {
		var clean []string
		for _, f := range req.Fleet {
			if f = strings.TrimSpace(f); f != "" {
				clean = append(clean, f)
			}
		}
		raw, _ := json.Marshal(clean)
		ffSaveSetting(companyID, ffKeyFleet, string(raw), "Daftar kurir / armada pengiriman")
	}
	utils.SendSuccess(c, "Pengaturan disimpan", ffSettingsPayload(companyID))
}

// ==========================================
// Status Ready picker / checker
// ==========================================

// ffWorkerRole: PICKER (role Gudang / Akses Mobile Gudang) atau CHECKER. Kosong = bukan petugas HP.
func ffWorkerRole(c *gin.Context) string {
	if isUserChecker(c) {
		return "CHECKER"
	}
	if isUserGudang(c) {
		return "PICKER"
	}
	if database.DB != nil {
		perms := permsForRoles(ctxRoles(c))
		if p, ok := perms[ModMobileChecker]; ok && p.CanOpen {
			return "CHECKER"
		}
		if p, ok := perms[ModMobileGudang]; ok && p.CanOpen {
			return "PICKER"
		}
	}
	return ""
}

func ffIsReady(userID uuid.UUID) bool {
	var ready bool
	database.DB.Raw("SELECT is_ready FROM fulfillment_workers WHERE user_id = ? AND deleted_at IS NULL", userID).Scan(&ready)
	return ready
}

func ffSetReady(userID, companyID uuid.UUID, role string, ready bool) {
	now := time.Now()
	var w models.FulfillmentWorker
	if database.DB.Unscoped().Where("user_id = ?", userID).First(&w).Error == nil {
		upd := map[string]interface{}{"company_id": companyID, "role": role, "is_ready": ready, "last_seen_at": now, "deleted_at": nil, "user_name": ffUserName(userID)}
		if ready {
			upd["ready_at"] = now
		}
		database.DB.Unscoped().Model(&w).Updates(upd)
		return
	}
	w = models.FulfillmentWorker{UserID: userID, CompanyID: companyID, Role: role, IsReady: ready, LastSeenAt: &now, UserName: ffUserName(userID)}
	if ready {
		w.ReadyAt = &now
	}
	database.DB.Create(&w)
}

// ffActiveTask: nota yang sedang dipegang user (1 orang 1 tugas, grup kirim dihitung 1 tugas).
// Nota yang dikembalikan ke picker (revisi checker) ikut dihitung: selesaikan dulu sebelum ambil tugas baru.
func ffActiveTask(companyID, userID uuid.UUID, role string) (id uuid.UUID, invoiceNo string) {
	var row struct {
		ID        uuid.UUID
		InvoiceNo string
	}
	if role == "CHECKER" {
		database.DB.Raw(`SELECT id, invoice_no FROM sales WHERE company_id = ? AND deleted_at IS NULL AND checker_id = ? AND fulfillment_status = ?
			ORDER BY check_started_at LIMIT 1`, companyID, userID, ffChecking).Scan(&row)
	} else {
		database.DB.Raw(`SELECT id, invoice_no FROM sales WHERE company_id = ? AND deleted_at IS NULL AND picker_id = ? AND fulfillment_status = ?
			ORDER BY pick_started_at LIMIT 1`, companyID, userID, ffPicking).Scan(&row)
	}
	return row.ID, row.InvoiceNo
}

// GET /fulfillment/me — status Ready, tugas aktif, dan pembatalan item yang menunggu konfirmasi.
func (h *SalesHandler) GetFulfillmentMe(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	role := ffWorkerRole(c)
	taskID, taskNo := ffActiveTask(companyID, userID, role)
	var pending int64
	database.DB.Model(&models.SaleItemCancel{}).Where("company_id = ? AND picker_id = ? AND status <> 'SELESAI'", companyID, userID).Count(&pending)
	out := gin.H{"role": role, "ready": ffIsReady(userID), "pending_cancels": pending, "active_task_id": nil, "active_task_no": ""}
	if taskID != uuid.Nil {
		out["active_task_id"], out["active_task_no"] = taskID, taskNo
	}
	utils.SendSuccess(c, "Status petugas", out)
}

// PUT /fulfillment/me/ready {ready} — tombol Ready / Tidak Ready di HP. Logout otomatis Tidak Ready.
func (h *SalesHandler) SetFulfillmentReady(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	role := ffWorkerRole(c)
	if role == "" {
		utils.SendError(c, http.StatusForbidden, "Status Ready hanya untuk petugas Gudang / Checker", nil)
		return
	}
	var req struct {
		Ready bool `json:"ready"`
	}
	_ = c.ShouldBindJSON(&req)
	ffSetReady(userID, companyID, role, req.Ready)
	msg := "Anda TIDAK READY. Tugas baru tidak akan masuk."
	if req.Ready {
		msg = "Anda READY. Tugas baru akan masuk ke HP ini."
	}
	utils.SendSuccess(c, msg, gin.H{"ready": req.Ready, "role": role})
}

// GET /fulfillment/workers — daftar picker & checker beserta status Ready dan tugasnya (monitor Admin).
func (h *SalesHandler) GetFulfillmentWorkers(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	type row struct {
		UserID     uuid.UUID  `json:"user_id"`
		Name       string     `json:"name"`
		Role       string     `json:"role"`
		IsReady    bool       `json:"is_ready"`
		LastSeenAt *time.Time `json:"last_seen_at"`
		TaskNo     string     `json:"task_no"`
	}
	var rows []row
	database.DB.Raw(`SELECT u.id AS user_id, COALESCE(NULLIF(u.full_name, ''), u.username) AS name,
			CASE WHEN BOOL_OR(UPPER(r.name) LIKE '%CHECKER%') THEN 'CHECKER' ELSE 'PICKER' END AS role,
			COALESCE(MAX(w.is_ready::int), 0) = 1 AS is_ready, MAX(w.last_seen_at) AS last_seen_at,
			COALESCE((SELECT string_agg(s.invoice_no, ', ') FROM sales s WHERE s.deleted_at IS NULL AND s.company_id = u.company_id
				AND ((s.picker_id = u.id AND s.fulfillment_status = 'PICKING') OR (s.checker_id = u.id AND s.fulfillment_status = 'CEK'))), '') AS task_no
		FROM users u
		LEFT JOIN user_roles ur ON ur.user_id = u.id
		LEFT JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
		LEFT JOIN fulfillment_workers w ON w.user_id = u.id AND w.deleted_at IS NULL
		WHERE u.company_id = ? AND u.deleted_at IS NULL AND u.is_active = true
			AND (UPPER(r.name) LIKE '%GUDANG%' OR UPPER(r.name) LIKE '%CHECKER%' OR LOWER(u.username) = 'gudang')
		GROUP BY u.id ORDER BY role, name`, companyID).Scan(&rows)
	if rows == nil {
		rows = []row{}
	}
	utils.SendSuccess(c, "Petugas picking & cek", rows)
}

// ==========================================
// Jejak audit
// ==========================================

func ffLog(tx *gorm.DB, companyID, saleID uuid.UUID, saleItemID *uuid.UUID, stage, action, product, batch string, qty float64, note string, userID uuid.UUID) {
	uid := userID
	l := models.FulfillmentLog{CompanyID: companyID, SaleID: saleID, SaleItemID: saleItemID, Stage: stage, Action: action,
		ProductName: product, BatchNumber: batch, Qty: qty, Note: note, UserName: ffUserName(userID)}
	if userID != uuid.Nil {
		l.UserID = &uid
	} else {
		l.UserName = "Sistem"
	}
	if err := tx.Create(&l).Error; err != nil {
		log.Printf("[Fulfillment] log gagal: %v", err)
	}
}

// GET /fulfillment/:id/logs — riwayat alur nota (untuk Admin / audit / recall batch).
func (h *SalesHandler) GetFulfillmentLogs(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var logs []models.FulfillmentLog
	database.DB.Where("company_id = ? AND sale_id = ?", companyID, id).Order("created_at DESC").Find(&logs)
	utils.SendSuccess(c, "Riwayat alur nota", logs)
}

// POST /fulfillment/:id/problem {stage, sale_item_id?, note} — "Catatan Masalah" dari picker / checker.
// Tidak mengubah status nota; Admin mendapat notifikasi di web.
func (h *SalesHandler) ReportFulfillmentProblem(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		Stage      string     `json:"stage"`
		SaleItemID *uuid.UUID `json:"sale_item_id"`
		Note       string     `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Note) == "" {
		utils.SendError(c, http.StatusBadRequest, "Tulis catatan masalah", nil)
		return
	}
	var sale models.Sale
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&sale).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Nota tidak ditemukan", nil)
		return
	}
	product := ""
	if req.SaleItemID != nil {
		database.DB.Raw("SELECT p.name FROM sale_items si JOIN products p ON p.id = si.product_id WHERE si.id = ?", *req.SaleItemID).Scan(&product)
	}
	note := strings.TrimSpace(req.Note)
	ffLog(database.DB, companyID, id, req.SaleItemID, strings.ToUpper(req.Stage), "PROBLEM", product, "", 0, note, userID)
	msg := note
	if product != "" {
		msg = product + ": " + note
	}
	pushFulfillmentWeb(id, "problem", fmt.Sprintf("%s (oleh %s)", msg, ffUserName(userID)))
	utils.SendSuccess(c, "Catatan masalah terkirim ke Admin", nil)
}

// ==========================================
// Peringatan waktu (berjalan di latar belakang)
// ==========================================

// StartFulfillmentWatcher memeriksa tiap 30 detik:
//   - nota menunggu picker lebih dari batas "belum diambil" → peringatan ke Admin (sekali)
//   - picking melewati batas waktu sesuai jumlah item → peringatan ke Admin (sekali)
func StartFulfillmentWatcher() {
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for range t.C {
			ffWatchOnce()
		}
	}()
}

func ffWatchOnce() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[Fulfillment] watcher panic: %v", r)
		}
	}()
	type row struct {
		ID            uuid.UUID
		CompanyID     uuid.UUID
		InvoiceNo     string
		PickerName    string
		CreatedAt     time.Time
		PickStartedAt *time.Time
		ItemCount     int
	}
	now := time.Now()

	// Penugasan Admin tidak diambil dalam batas menit → kembali ke antrian umum (siapa cepat dia dapat)
	var assigned []struct {
		ID, CompanyID      uuid.UUID
		InvoiceNo          string
		AssignedPickerID   uuid.UUID
		AssignedPickerName string
		AssignedAt         time.Time
	}
	database.DB.Raw(`SELECT id, company_id, invoice_no, assigned_picker_id, COALESCE(assigned_picker_name, '') AS assigned_picker_name, assigned_at FROM sales
		WHERE deleted_at IS NULL AND fulfillment_status = ? AND assigned_picker_id IS NOT NULL AND assigned_at IS NOT NULL`, ffWaitPick).Scan(&assigned)
	for _, s := range assigned {
		limit := ffSettingInt(s.CompanyID, ffKeyClaimWarn)
		if now.Sub(s.AssignedAt) < time.Duration(limit)*time.Minute {
			continue
		}
		res := database.DB.Model(&models.Sale{}).Where("id = ? AND fulfillment_status = ? AND assigned_picker_id = ?", s.ID, ffWaitPick, s.AssignedPickerID).
			Updates(map[string]interface{}{"assigned_picker_id": nil, "assigned_picker_name": "", "assigned_at": nil, "claim_warn_notified_at": now})
		if res.RowsAffected == 0 {
			continue
		}
		note := fmt.Sprintf("Tidak diambil %s dalam %d menit, kembali ke antrian umum", s.AssignedPickerName, limit)
		ffLog(database.DB, s.CompanyID, s.ID, nil, "PICK", "ASSIGN_EXPIRED", "", "", 0, note, uuid.Nil)
		pushFulfillmentWeb(s.ID, "assign_expired", note+".")
		pushFulfillment(s.ID, "unassigned", uuid.Nil, fmt.Sprintf("Tidak diambil dalam %d menit, tugas dialihkan ke antrian umum", limit), s.AssignedPickerID)
		pushFulfillment(s.ID, "new_pick", uuid.Nil, "")
	}

	var waiting []row
	database.DB.Raw(`SELECT id, company_id, invoice_no, created_at FROM sales
		WHERE deleted_at IS NULL AND fulfillment_status = ? AND claim_warn_notified_at IS NULL AND assigned_picker_id IS NULL
		AND created_at > NOW() - INTERVAL '1 day'`, ffWaitPick).Scan(&waiting)
	for _, s := range waiting {
		limit := ffSettingInt(s.CompanyID, ffKeyClaimWarn)
		if now.Sub(s.CreatedAt) < time.Duration(limit)*time.Minute {
			continue
		}
		database.DB.Model(&models.Sale{}).Where("id = ?", s.ID).Update("claim_warn_notified_at", now)
		ffLog(database.DB, s.CompanyID, s.ID, nil, "PICK", "CLAIM_LATE", "", "", 0, fmt.Sprintf("Belum diambil picker lebih dari %d menit", limit), uuid.Nil)
		pushFulfillmentWeb(s.ID, "claim_late", fmt.Sprintf("Belum diambil picker lebih dari %d menit. Pastikan ada picker yang Ready.", limit))
	}

	var picking []row
	database.DB.Raw(`SELECT s.id, s.company_id, s.invoice_no, COALESCE(s.picker_name, '') AS picker_name, s.pick_started_at,
			(SELECT COUNT(*) FROM sale_items si WHERE si.sale_id = s.id AND si.deleted_at IS NULL) AS item_count
		FROM sales s WHERE s.deleted_at IS NULL AND s.fulfillment_status = ? AND s.pick_started_at IS NOT NULL
		AND s.pick_overdue_notified_at IS NULL`, ffPicking).Scan(&picking)
	for _, s := range picking {
		limit := ffPickLimitMinutes(s.CompanyID, s.ItemCount)
		if now.Sub(*s.PickStartedAt) < time.Duration(limit)*time.Minute {
			continue
		}
		database.DB.Model(&models.Sale{}).Where("id = ?", s.ID).Update("pick_overdue_notified_at", now)
		ffLog(database.DB, s.CompanyID, s.ID, nil, "PICK", "OVERDUE", "", "", 0, fmt.Sprintf("Picking melewati batas %d menit (%d item)", limit, s.ItemCount), uuid.Nil)
		pushFulfillmentWeb(s.ID, "pick_overdue", fmt.Sprintf("Picking oleh %s melewati batas %d menit (%d item).", s.PickerName, limit, s.ItemCount))
	}
	ffPrintWatch(now)
}

// POST /fulfillment/:id/assign {user_id | null} — Admin menunjuk picker READY untuk nota yang menunggu picking.
// Kosong (null) = batalkan penunjukan → siapa cepat dia dapat. Bila tidak diambil dalam batas menit
// (pengaturan "batas ambil tugas"), nota otomatis kembali ke antrian umum.
func (h *SalesHandler) AssignFulfillmentPicker(c *gin.Context) {
	if !isFulfillmentAdmin(c) {
		utils.SendError(c, http.StatusForbidden, "Penugasan picker hanya oleh Admin", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		UserID *uuid.UUID `json:"user_id"`
	}
	_ = c.ShouldBindJSON(&req)

	var sale models.Sale
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&sale).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Nota tidak ditemukan", nil)
		return
	}
	if sale.FulfillmentStatus != ffWaitPick {
		utils.SendError(c, http.StatusBadRequest, "Penugasan hanya untuk nota yang masih Menunggu Picker", nil)
		return
	}
	// invoice lain di grup kirim yang juga menunggu ikut ditugaskan ke picker yang sama
	ids := []uuid.UUID{sale.ID}
	if sale.ShipGroupID != nil {
		var others []uuid.UUID
		database.DB.Raw("SELECT id FROM sales WHERE ship_group_id = ? AND id <> ? AND deleted_at IS NULL AND fulfillment_status = ?", *sale.ShipGroupID, sale.ID, ffWaitPick).Scan(&others)
		ids = append(ids, others...)
	}
	prev := sale.AssignedPickerID
	limit := ffSettingInt(companyID, ffKeyClaimWarn)

	if req.UserID == nil || *req.UserID == uuid.Nil {
		database.DB.Model(&models.Sale{}).Where("id IN ? AND fulfillment_status = ?", ids, ffWaitPick).
			Updates(map[string]interface{}{"assigned_picker_id": nil, "assigned_picker_name": "", "assigned_at": nil})
		ffLog(database.DB, companyID, sale.ID, nil, "PICK", "UNASSIGN", "", "", 0, "Penunjukan picker dibatalkan Admin", userID)
		if prev != nil {
			pushFulfillment(sale.ID, "unassigned", userID, "Penunjukan dibatalkan Admin", *prev)
		}
		pushFulfillment(sale.ID, "new_pick", userID, "")
		utils.SendSuccess(c, "Penunjukan dibatalkan. Nota terbuka untuk semua picker Ready.", nil)
		return
	}

	pid := *req.UserID
	var picker struct {
		Name     string
		IsGudang bool
	}
	database.DB.Raw(`SELECT COALESCE(NULLIF(u.full_name, ''), u.username) AS name,
			EXISTS(SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id AND UPPER(r.name) LIKE '%GUDANG%')
				OR LOWER(u.username) = 'gudang' AS is_gudang
		FROM users u WHERE u.id = ? AND u.company_id = ? AND u.deleted_at IS NULL AND u.is_active = true`, pid, companyID).Scan(&picker)
	if picker.Name == "" || !picker.IsGudang {
		utils.SendError(c, http.StatusBadRequest, "User bukan picker (role Gudang)", nil)
		return
	}
	if !ffIsReady(pid) {
		utils.SendError(c, http.StatusConflict, picker.Name+" sedang tidak READY", nil)
		return
	}
	if activeID, activeNo := ffActiveTask(companyID, pid, "PICKER"); activeID != uuid.Nil {
		utils.SendError(c, http.StatusConflict, fmt.Sprintf("%s masih mengerjakan nota %s", picker.Name, activeNo), nil)
		return
	}
	now := time.Now()
	res := database.DB.Model(&models.Sale{}).Where("id IN ? AND fulfillment_status = ?", ids, ffWaitPick).
		Updates(map[string]interface{}{"assigned_picker_id": pid, "assigned_picker_name": picker.Name, "assigned_at": now, "claim_warn_notified_at": now})
	if res.RowsAffected == 0 {
		utils.SendError(c, http.StatusConflict, "Nota sudah diambil picker lain", nil)
		return
	}
	ffLog(database.DB, companyID, sale.ID, nil, "PICK", "ASSIGN", "", "", 0,
		fmt.Sprintf("Ditugaskan ke %s oleh %s (batas ambil %d menit)", picker.Name, ffUserName(userID), limit), userID)
	if prev != nil && *prev != pid {
		pushFulfillment(sale.ID, "unassigned", userID, "Tugas dialihkan Admin ke picker lain", *prev)
	}
	pushFulfillment(sale.ID, "assign_hide", userID, "", pid)
	pushFulfillment(sale.ID, "assigned", userID, fmt.Sprintf("ambil dalam %d menit, lewat dari itu kembali ke antrian umum", limit), pid)
	utils.SendSuccess(c, fmt.Sprintf("Nota ditugaskan ke %s. Bila tidak diambil dalam %d menit, kembali ke antrian umum.", picker.Name, limit), nil)
}

// GET /fulfillment/history?days=1|7|30&q= — riwayat invoice yang SUDAH diselesaikan user ini
// (picker: selesai picking; checker: lulus cek), terbaru di atas, beserta posisi nota sekarang.
func (h *SalesHandler) GetFulfillmentHistory(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	role := ffWorkerRole(c)
	if role == "" {
		utils.SendError(c, http.StatusForbidden, "Riwayat hanya untuk petugas gudang / checker", nil)
		return
	}
	days, _ := strconv.Atoi(c.DefaultQuery("days", "7"))
	if days < 1 || days > 90 {
		days = 7
	}
	loc := time.Now().Location()
	now := time.Now()
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -(days - 1))

	who, startCol, doneCol := "s.picker_id", "s.pick_started_at", "s.picked_at"
	if role == "CHECKER" {
		who, startCol, doneCol = "s.checker_id", "s.check_started_at", "s.checked_at"
	}
	type row struct {
		ID                string     `json:"id"`
		InvoiceNo         string     `json:"invoice_no"`
		CustomerName      string     `json:"customer_name"`
		ItemCount         int        `json:"item_count"`
		TotalQty          float64    `json:"total_qty"`
		StartedAt         *time.Time `json:"started_at"`
		DoneAt            *time.Time `json:"done_at"`
		DurationSec       int        `json:"duration_sec"`
		FulfillmentStatus string     `json:"fulfillment_status"`
		Status            string     `json:"status"`
		PickerName        string     `json:"picker_name"`
		CheckerName       string     `json:"checker_name"`
		ShipGroupNo       string     `json:"ship_group_no"`
		Rejected          int        `json:"rejected"`
		Cancelled         int        `json:"cancelled"`
		NeedPrint         bool       `json:"need_print"`      // lulus cek, belum dikirim, faktur belum dicetak
		PrintRequested    bool       `json:"print_requested"` // sudah di antrean Stasiun Cetak
	}
	needPrint := `(COALESCE(s.is_printed, false) = false AND s.fulfillment_status IN ('MENUNGGU_CETAK', 'SIAP_KIRIM')
			AND s.status NOT IN ('DIKIRIM', 'SELESAI', 'DITERIMA', 'CANCELLED'))`
	period := doneCol + ` >= ?`
	if role == "CHECKER" {
		period = `(` + period + ` OR ` + needPrint + `)` // yang belum dicetak selalu tampil, berapa pun umurnya
	}
	q := `SELECT s.id, s.invoice_no, COALESCE(cu.name, '') AS customer_name,
			(SELECT COUNT(*) FROM sale_items si WHERE si.sale_id = s.id AND si.deleted_at IS NULL) AS item_count,
			(SELECT COALESCE(SUM(si.qty), 0) FROM sale_items si WHERE si.sale_id = s.id AND si.deleted_at IS NULL) AS total_qty,
			` + startCol + ` AS started_at, ` + doneCol + ` AS done_at,
			COALESCE(EXTRACT(EPOCH FROM (` + doneCol + ` - ` + startCol + `))::int, 0) AS duration_sec,
			s.fulfillment_status, s.status, COALESCE(s.picker_name, '') AS picker_name, COALESCE(s.checker_name, '') AS checker_name,
			COALESCE(g.group_no, '') AS ship_group_no,
			(SELECT COUNT(*) FROM fulfillment_logs l WHERE l.sale_id = s.id AND l.action = 'REJECT_ITEM' AND l.deleted_at IS NULL) AS rejected,
			(SELECT COUNT(*) FROM sale_item_cancels x WHERE x.sale_id = s.id AND x.deleted_at IS NULL) AS cancelled,
			` + needPrint + ` AS need_print,
			EXISTS (SELECT 1 FROM faktur_print_jobs j WHERE j.sale_id = s.id AND j.deleted_at IS NULL AND j.status IN ('ANTRI', 'PROSES')) AS print_requested
		FROM sales s
		LEFT JOIN customers cu ON cu.id = s.customer_id
		LEFT JOIN ship_groups g ON g.id = s.ship_group_id
		WHERE s.company_id = ? AND s.deleted_at IS NULL AND ` + who + ` = ? AND ` + doneCol + ` IS NOT NULL AND ` + period
	args := []interface{}{companyID, userID, from}
	if kw := strings.TrimSpace(c.Query("q")); kw != "" {
		q += ` AND (s.invoice_no ILIKE ? OR cu.name ILIKE ?)`
		args = append(args, "%"+kw+"%", "%"+kw+"%")
	}
	q += ` ORDER BY ` + doneCol + ` DESC LIMIT 300`
	var rows []row
	if err := database.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat riwayat", err.Error())
		return
	}
	if rows == nil {
		rows = []row{}
	}
	items, totalSec, timed := 0, 0, 0
	for _, r := range rows {
		items += r.ItemCount
		if r.DurationSec > 0 {
			totalSec += r.DurationSec
			timed++
		}
	}
	avg := 0
	if timed > 0 {
		avg = totalSec / timed
	}
	utils.SendSuccess(c, "OK", gin.H{
		"role": role, "days": days, "rows": rows,
		"summary": gin.H{"invoices": len(rows), "items": items, "avg_sec": avg},
	})
}
