package handlers

// Tugas Rak (HP gudang): isi ulang rak eceran dari rak dus bila sisanya <= batas (default 3).
// Tugas dibuat otomatis oleh services.CreateReplenishTasks sesudah transaksi stok. Di sini: daftar, ambil,
// lepas, selesaikan (scan label), dan riwayat perpindahan.

import (
	"fmt"
	"log"
	"math"
	"net/http"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func init() {
	services.RackTaskNotify = pushRackTasks
	services.RackTaskCancelNotify = pushRackCancelled
	services.RackAlertNotify = pushRackAlerts
}

type rackCandidate struct {
	BatchNumber string    `json:"batch_number"`
	ExpiredDate time.Time `json:"expired_date"`
	FreeQty     float64   `json:"free_qty"` // satuan dasar, di luar karantina
}

type rackTaskView struct {
	ID               uuid.UUID       `json:"id"`
	ProductID        uuid.UUID       `json:"product_id"`
	WarehouseID      uuid.UUID       `json:"warehouse_id"`
	ProductCode      string          `json:"product_code"`
	ProductName      string          `json:"product_name"`
	WarehouseName    string          `json:"warehouse_name"`
	FromUnitID       uuid.UUID       `json:"from_unit_id"`
	ToUnitID         uuid.UUID       `json:"to_unit_id"`
	FromUnit         string          `json:"from_unit"`
	ToUnit           string          `json:"to_unit"`
	FromQty          float64         `json:"from_qty"`
	ToQty            float64         `json:"to_qty"`
	Status           string          `json:"status"`
	ClaimedBy        *uuid.UUID      `json:"claimed_by"`
	ClaimedByName    string          `json:"claimed_by_name"`
	ClaimedAt        *time.Time      `json:"claimed_at"`
	InstructedBatch  string          `json:"instructed_batch"`
	InstructedExpiry *time.Time      `json:"instructed_expiry"`
	CreatedAt        time.Time       `json:"created_at"`
	Mine             bool            `json:"mine"`
	FromRack         string          `json:"from_rack"`
	ToRack           string          `json:"to_rack"`
	RackQty          float64         `json:"rack_qty"` // sisa rak tujuan sekarang (satuan tujuan)
	Candidates       []rackCandidate `json:"candidates" gorm:"-"`
	Type             string          `json:"type"`
	MaxFromQty       float64         `json:"max_from_qty" gorm:"-"` // dus utuh yang tersedia (di luar sisa dus terbuka)
	OpenQty          float64         `json:"open_qty" gorm:"-"`     // sisa item dari dus terbuka, siap dipindah
	Started          bool            `json:"started"`
	TargetQty        float64         `json:"target_qty"`
	ScannedCount     int             `json:"scanned_count"`
}

func rackCandidates(db *gorm.DB, warehouseID, productID uuid.UUID, needBase float64, limit int) []rackCandidate {
	var out []rackCandidate
	y, m, d := time.Now().In(time.FixedZone("WIB", 7*3600)).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	db.Raw(`SELECT batch_number, expired_date, current_qty - quarantine_qty AS free_qty FROM product_batches
		WHERE warehouse_id = ? AND product_id = ? AND deleted_at IS NULL AND current_qty - quarantine_qty >= ? AND expired_date >= ?
		ORDER BY expired_date ASC, created_at ASC LIMIT ?`, warehouseID, productID, needBase-0.0001, today, limit).Scan(&out)
	return out
}

// GET /rack-tasks — tugas yang masih terbuka (BARU & DIAMBIL) di gudang yang boleh dilihat.
func ListRackTasks(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	// Tutup dulu tugas yang sudah tidak berlaku (dus sumber habis, rak sudah terisi) supaya tidak tampil di HP
	var pairs []struct{ WarehouseID, ProductID uuid.UUID }
	database.DB.Raw(`SELECT DISTINCT warehouse_id, product_id FROM rack_tasks WHERE company_id = ? AND deleted_at IS NULL AND status IN ('BARU','DIAMBIL')`, companyID).Scan(&pairs)
	var closed []uuid.UUID
	for _, p := range pairs {
		if ids, err := services.CloseStaleRackTasks(database.DB, p.WarehouseID, p.ProductID); err != nil {
			log.Printf("[RackTask] gagal menutup tugas kedaluwarsa: %v", err)
		} else {
			closed = append(closed, ids...)
		}
	}
	services.ScheduleRackOutcome(services.RackOutcome{Cancelled: closed})
	var rows []rackTaskView
	err := database.DB.Raw(`SELECT t.id, t.product_id, t.warehouse_id, p.code AS product_code, p.name AS product_name, w.name AS warehouse_name,
			t.from_unit_id, t.to_unit_id, COALESCE(fu.name, '') AS from_unit, COALESCE(tu.name, '') AS to_unit, t.from_qty, t.to_qty, t.status,
			t.claimed_by, t.claimed_by_name, t.claimed_at, t.instructed_batch, t.instructed_expiry, t.created_at, t.type,
			(t.started_at IS NOT NULL) AS started, t.target_qty, (SELECT COUNT(*) FROM rack_task_scans s WHERE s.task_id = t.id AND s.voided = false AND s.deleted_at IS NULL) AS scanned_count
		FROM rack_tasks t
		JOIN products p ON p.id = t.product_id
		JOIN warehouses w ON w.id = t.warehouse_id
		LEFT JOIN units fu ON fu.id = t.from_unit_id
		LEFT JOIN units tu ON tu.id = t.to_unit_id
		WHERE t.company_id = ? AND t.deleted_at IS NULL AND t.status IN ('BARU', 'DIAMBIL') AND t.warehouse_id IN (?)
		ORDER BY t.created_at ASC`, companyID, viewWarehouseIDs(c)).Scan(&rows).Error
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca tugas rak", err.Error())
		return
	}
	for i := range rows {
		r := &rows[i]
		r.Mine = r.ClaimedBy != nil && *r.ClaimedBy == userID
		lay, err := services.LoadRackLayout(database.DB, r.WarehouseID, r.ProductID)
		if err != nil {
			continue
		}
		var fromMult, fromQty float64
		for _, u := range lay.Units {
			switch u.UnitID {
			case r.FromUnitID:
				r.FromRack = u.Rack
				fromMult, fromQty = u.Mult, u.Qty
				r.Candidates = rackCandidates(database.DB, r.WarehouseID, r.ProductID, u.Mult*r.FromQty, 5)
			case r.ToUnitID:
				r.ToRack = u.Rack
				r.RackQty = u.Qty / u.Mult
				r.OpenQty = u.Open
			}
		}
		if fromMult > 0 {
			for _, u := range lay.Units {
				if u.UnitID == r.ToUnitID {
					r.MaxFromQty = math.Max(math.Floor((fromQty+lay.Unplaced-u.Open*u.Mult)/fromMult+1e-6), 0)
				}
			}
		}
	}
	utils.SendSuccess(c, "Tugas rak", rows)
}

func rackTaskID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tugas tidak valid", nil)
		return uuid.Nil, false
	}
	return id, true
}

// POST /rack-tasks/:id/claim — siapa cepat dia dapat; HP lain langsung diberi tahu.
func ClaimRackTask(c *gin.Context) {
	id, ok := rackTaskID(c)
	if !ok {
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	name := ffUserName(userID)
	now := time.Now()
	res := database.DB.Model(&models.RackTask{}).
		Where("id = ? AND company_id = ? AND status = ? AND warehouse_id IN (?)", id, companyID, models.RackTaskNew, viewWarehouseIDs(c)).
		Updates(map[string]interface{}{"status": models.RackTaskClaimed, "claimed_by": userID, "claimed_by_name": name, "claimed_at": now})
	if res.Error != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil tugas", res.Error.Error())
		return
	}
	if res.RowsAffected == 0 {
		var t models.RackTask
		if database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&t).Error != nil {
			utils.SendError(c, http.StatusNotFound, "Tugas tidak ditemukan", nil)
		} else if t.ClaimedBy != nil && *t.ClaimedBy == userID && t.Status == models.RackTaskClaimed {
			utils.SendSuccess(c, "Tugas sudah Anda ambil", nil)
		} else if t.Status == models.RackTaskDone {
			utils.SendError(c, http.StatusConflict, "Tugas ini sudah selesai", nil)
		} else if t.Status == models.RackTaskCancel {
			utils.SendError(c, http.StatusConflict, "Tugas dibatalkan sistem: "+t.CancelNote, nil)
		} else {
			utils.SendError(c, http.StatusConflict, "Tugas sudah diambil "+t.ClaimedByName, nil)
		}
		return
	}
	pushRackEvent(companyID, id, "rack_claimed", userID)
	utils.SendSuccess(c, "Tugas diambil", nil)
}

// POST /rack-tasks/:id/release — kembalikan ke antrian (hanya yang mengambilnya).
func ReleaseRackTask(c *gin.Context) {
	id, ok := rackTaskID(c)
	if !ok {
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	res := database.DB.Model(&models.RackTask{}).
		Where("id = ? AND company_id = ? AND status = ? AND claimed_by = ?", id, companyID, models.RackTaskClaimed, userID).
		Updates(map[string]interface{}{"status": models.RackTaskNew, "claimed_by": nil, "claimed_by_name": "", "claimed_at": nil, "notified_at": nil,
			"boxes": 0, "target_qty": 0, "started_at": nil, "skips": ""})
	if res.Error != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal melepas tugas", res.Error.Error())
		return
	}
	if res.RowsAffected == 0 {
		utils.SendError(c, http.StatusConflict, "Hanya petugas yang mengambil tugas ini yang bisa melepasnya", nil)
		return
	}
	// Scan yang belum diselesaikan dibuang: stok belum berpindah, jadi tidak ada yang salah di rak
	database.DB.Where("task_id = ?", id).Delete(&models.RackTaskScan{})
	services.ScheduleRackNotify([]uuid.UUID{id})
	utils.SendSuccess(c, "Tugas dikembalikan ke antrian", nil)
}

// GET /rack-tasks/movements?product_id=&limit= — riwayat perpindahan rak (audit).
func RackMovements(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	limit := 100
	if v := c.Query("limit"); v != "" {
		fmt.Sscanf(v, "%d", &limit)
	}
	if limit < 1 || limit > 500 {
		limit = 100
	}
	q := `SELECT l.id, l.created_at, l.type, p.code AS product_code, p.name AS product_name, COALESCE(fu.name, '') AS from_unit, COALESCE(tu.name, '') AS to_unit,
			l.from_qty, l.to_qty, l.batch_number, l.expired_date, l.scanned, l.typed, l.input, l.partial, l.override, l.override_note, l.rack_name, l.note, l.user_name, COALESCE(w.name, 'Semua gudang') AS warehouse_name
		FROM rack_movement_logs l
		JOIN products p ON p.id = l.product_id
		LEFT JOIN warehouses w ON w.id = l.warehouse_id
		LEFT JOIN units fu ON fu.id = l.from_unit_id
		LEFT JOIN units tu ON tu.id = l.to_unit_id
		WHERE l.company_id = ? AND l.deleted_at IS NULL AND (l.warehouse_id IN (?) OR l.warehouse_id = '00000000-0000-0000-0000-000000000000')`
	args := []interface{}{companyID, viewWarehouseIDs(c)}
	if pid := c.Query("product_id"); pid != "" {
		q += " AND l.product_id = ?"
		args = append(args, pid)
	}
	if c.Query("override") == "1" {
		q += " AND l.override = true"
	}
	if c.Query("manual") == "1" {
		q += " AND (l.typed > 0 OR l.input > 0 OR l.partial = true)"
	}
	if t := c.Query("type"); t == "REPLENISH" || t == "UBAH_RAK" || t == "BUKA_DUS" || t == "SESUAIKAN" || t == "KURANG_RAK" {
		q += " AND l.type = ?"
		args = append(args, t)
	}
	if v := c.Query("from"); v != "" {
		q += " AND l.created_at >= ?::date"
		args = append(args, v)
	}
	if v := c.Query("to"); v != "" {
		q += " AND l.created_at < (?::date + 1)"
		args = append(args, v)
	}
	q += " ORDER BY l.created_at DESC LIMIT ?"
	args = append(args, limit)
	var rows []map[string]interface{}
	if err := database.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca riwayat", err.Error())
		return
	}
	utils.SendSuccess(c, "Riwayat perpindahan rak", rows)
}

// pushRackEvent: kabar ringan ke HP gudang lain (tugas diambil / selesai) supaya daftar tugas ikut diperbarui.
func pushRackEvent(companyID, taskID uuid.UUID, event string, actor uuid.UUID) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[RackTask] panic: %v", r)
			}
		}()
		var to []uuid.UUID
		for _, u := range usersWithRole(companyID, "GUDANG") {
			if u != actor {
				to = append(to, u)
			}
		}
		if len(to) == 0 {
			return
		}
		services.Realtime.SendToUsers(to, map[string]string{
			"type": "fulfillment", "event": event, "stage": "RACK", "sale_id": taskID.String(), "silent": "1",
		})
	}()
}

// pushRackTasks: notifikasi tugas isi ulang baru ke HP petugas gudang (WebSocket + FCM). Setiap tugas hanya
// diberitahukan sekali (notified_at); tugas yang sudah diambil atau selesai dilewati.
func pushRackTasks(ids []uuid.UUID) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[RackTask] panic notifikasi: %v", r)
		}
	}()
	var fresh []struct {
		ID        uuid.UUID
		CompanyID uuid.UUID
		ProductID uuid.UUID
		FromUnit  uuid.UUID
		ToUnit    uuid.UUID
		ToQty     float64
		RackQty   float64
		Type      string
	}
	database.DB.Raw(`UPDATE rack_tasks SET notified_at = NOW()
		WHERE id IN ? AND notified_at IS NULL AND status = 'BARU' AND deleted_at IS NULL
		RETURNING id, company_id, product_id, from_unit_id AS from_unit, to_unit_id AS to_unit, to_qty, rack_qty, type`, ids).Scan(&fresh)
	for _, t := range fresh {
		var info struct{ Product, FromUnit, ToUnit string }
		database.DB.Raw(`SELECT p.name AS product, COALESCE((SELECT name FROM units WHERE id = ?), '') AS from_unit,
			COALESCE((SELECT name FROM units WHERE id = ?), '') AS to_unit FROM products p WHERE p.id = ?`, t.FromUnit, t.ToUnit, t.ProductID).Scan(&info)
		recipients := usersWithRole(t.CompanyID, "GUDANG")
		if len(recipients) == 0 {
			continue
		}
		title := "Isi ulang rak: " + info.Product
		body := fmt.Sprintf("Sisa %g %s di rak eceran • buka %s dan scan item untuk mengisi ulang", t.RackQty, info.ToUnit, info.FromUnit)
		data := map[string]string{
			"type": "fulfillment", "event": "rack_task", "stage": "RACK", "sale_id": t.ID.String(),
			"invoice_no": info.Product, "status": "BARU", "title": title, "body": body, "by": "",
		}
		services.Realtime.SendToUsers(recipients, data)
		var tokens []string
		database.DB.Model(&models.DeviceToken{}).Where("user_id IN ?", recipients).Pluck("token", &tokens)
		if len(tokens) == 0 {
			continue
		}
		if invalid := services.FCM.Send(tokens, services.PushMessage{Title: title, Body: body, Tag: t.ID.String(), Data: data}); len(invalid) > 0 {
			database.DB.Unscoped().Where("token IN ?", invalid).Delete(&models.DeviceToken{})
		}
	}
}
