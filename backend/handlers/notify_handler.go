package handlers

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/config"
	"farmasi/backend/database"
	"farmasi/backend/middleware"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// HP tidak mengirim Origin; tab web hanya dari alamat yang terdaftar di CORS_ALLOWED_ORIGINS
	CheckOrigin: func(r *http.Request) bool { return middleware.OriginAllowed(r.Header.Get("Origin")) },
}

// GET /ws?token=<jwt>[&client=web] — WebSocket realtime (HP picker/checker, dan tab web ERP). Token lewat query karena
// klien WebSocket tidak selalu bisa mengirim header Authorization.
func RealtimeWS(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		tok := c.Query("token")
		if tok == "" {
			tok, _ = c.Cookie(middleware.SessionCookie) // web ERP: cookie HttpOnly ikut terkirim saat jabat tangan
		}
		claims, err := utils.ValidateToken(tok, cfg.JWTSecret)
		if err == nil && (claims.Purpose != "" || !sessionOK(claims.SessionID)) {
			err = fmt.Errorf("sesi tidak berlaku")
		}
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"success": false, "message": "Token tidak valid"})
			return
		}
		conn, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			return
		}
		services.Realtime.Serve(conn, claims.UserID, claims.CompanyID, c.Query("client") == "web", isSalesRoleNames(claims.Roles))
	}
}

// POST /devices/register {token, platform} — simpan token FCM HP user yang login.
func RegisterDevice(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req struct {
		Token    string `json:"token"`
		Platform string `json:"platform"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		utils.SendError(c, http.StatusBadRequest, "Token perangkat wajib diisi", nil)
		return
	}
	now := time.Now()
	var dt models.DeviceToken
	// Token yang sama pindah user (HP dipakai bergantian) → ikut user terakhir yang login
	if database.DB.Unscoped().Where("token = ?", req.Token).First(&dt).Error == nil {
		database.DB.Unscoped().Model(&dt).Updates(map[string]interface{}{
			"user_id": userID, "company_id": companyID, "platform": req.Platform, "last_seen_at": now, "deleted_at": nil,
		})
	} else {
		database.DB.Create(&models.DeviceToken{UserID: userID, CompanyID: companyID, Token: req.Token, Platform: req.Platform, LastSeenAt: &now})
	}
	utils.SendSuccess(c, "Perangkat terdaftar untuk notifikasi", gin.H{"fcm_enabled": services.FCM.Enabled()})
}

// POST /devices/unregister {token} — dipanggil saat logout supaya HP tidak menerima notifikasi user lama.
func UnregisterDevice(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		Token string `json:"token"`
	}
	_ = c.ShouldBindJSON(&req)
	q := database.DB.Where("user_id = ?", userID)
	if strings.TrimSpace(req.Token) != "" {
		q = q.Where("token = ?", req.Token)
	}
	q.Delete(&models.DeviceToken{})
	utils.SendSuccess(c, "Perangkat dilepas", nil)
}

// usersWithRole: user aktif di unit yang punya role mengandung kata kunci (GUDANG / PICKER / CHECKER)
// atau diberi hak di Akses User Mobile.
// readyOnly: hanya petugas yang sedang READY (tugas baru hanya masuk ke mereka).
func usersWithRole(companyID uuid.UUID, keyword string, readyOnly ...bool) []uuid.UUID {
	var ids []uuid.UUID
	var cond string
	var args []interface{}
	args = append(args, companyID)
	switch keyword {
	case "GUDANG":
		cond = `(UPPER(r.name) LIKE '%GUDANG%' OR UPPER(r.name) LIKE '%PICKER%' OR LOWER(u.username) = 'gudang'
			OR EXISTS (SELECT 1 FROM role_module_permissions p WHERE p.role_id = r.id AND p.deleted_at IS NULL AND p.can_open = true AND p.module IN (?, ?)))`
		args = append(args, ModMobileGudang, ModMobilePicking)
	case "CHECKER":
		cond = `(UPPER(r.name) LIKE '%CHECKER%'
			OR EXISTS (SELECT 1 FROM role_module_permissions p WHERE p.role_id = r.id AND p.deleted_at IS NULL AND p.can_open = true AND p.module = ?))`
		args = append(args, ModMobileChecker)
	default:
		cond = `UPPER(r.name) LIKE ?`
		args = append(args, "%"+keyword+"%")
	}
	q := `SELECT DISTINCT u.id FROM users u
		LEFT JOIN user_roles ur ON ur.user_id = u.id
		LEFT JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
		WHERE u.deleted_at IS NULL AND u.is_active = true AND u.company_id = ?
		AND ` + cond
	if len(readyOnly) > 0 && readyOnly[0] {
		q += ` AND EXISTS (SELECT 1 FROM fulfillment_workers w WHERE w.user_id = u.id AND w.is_ready = true AND w.deleted_at IS NULL)`
	}
	database.DB.Raw(q, args...).Scan(&ids)
	return ids
}

// pushFulfillment mengirim kabar alur picking ke HP (WebSocket + FCM). Dipanggil SETELAH commit,
// berjalan di goroutine sehingga tidak memperlambat respon.
//
// event: new_pick (nota masuk antrian picker), new_check (masuk antrian checker),
// claimed (sudah diambil → hilangkan dari HP lain), returned (kembali ke picker: ditolak checker / direvisi Admin).
// to (opsional): penerima tertentu untuk event assigned / unassigned / assign_hide.
func pushFulfillment(saleID uuid.UUID, event string, actorID uuid.UUID, note string, to ...uuid.UUID) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[Notif] panic: %v", r)
			}
		}()
		var s struct {
			CompanyID         uuid.UUID
			InvoiceNo         string
			CustomerName      string
			FulfillmentStatus string
			PickerID          *uuid.UUID
			CheckerID         *uuid.UUID
			PickerName        string
			CheckerName       string
			ItemCount         int
		}
		database.DB.Raw(`SELECT s.company_id, s.invoice_no, COALESCE(cu.name, '') AS customer_name, s.fulfillment_status,
				s.picker_id, s.checker_id, COALESCE(s.picker_name, '') AS picker_name, COALESCE(s.checker_name, '') AS checker_name,
				(SELECT COUNT(*) FROM sale_items si WHERE si.sale_id = s.id AND si.deleted_at IS NULL) AS item_count
			FROM sales s LEFT JOIN customers cu ON cu.id = s.customer_id WHERE s.id = ?`, saleID).Scan(&s)
		if s.InvoiceNo == "" {
			return
		}

		var recipients []uuid.UUID
		var title, body, stage string
		switch event {
		case "new_pick":
			stage, recipients = "PICK", usersWithRole(s.CompanyID, "GUDANG", true)
			title = "Nota baru siap di-picking"
			body = fmt.Sprintf("%s • %s • %d baris obat", s.InvoiceNo, s.CustomerName, s.ItemCount)
		case "assigned":
			// Admin menunjuk picker tertentu
			stage, recipients = "PICK", to
			title = "Tugas untuk Anda: " + s.InvoiceNo
			body = fmt.Sprintf("%s • %d baris • %s", s.CustomerName, s.ItemCount, note)
		case "assign_hide":
			// nota ditugaskan ke orang lain → hapus notifikasi "nota baru" di HP picker lain (data saja)
			stage = "PICK"
			for _, uid := range usersWithRole(s.CompanyID, "GUDANG") {
				if len(to) == 0 || uid != to[0] {
					recipients = append(recipients, uid)
				}
			}
		case "unassigned":
			stage, recipients = "PICK", to
			title = "Tugas " + s.InvoiceNo + " dialihkan"
			body = note
		case "new_check":
			stage, recipients = "CHECK", usersWithRole(s.CompanyID, "CHECKER", true)
			title = "Nota siap dicek"
			body = fmt.Sprintf("%s • %s • picker %s", s.InvoiceNo, s.CustomerName, s.PickerName)
		case "claimed":
			if s.FulfillmentStatus == "CEK" {
				stage, recipients = "CHECK", usersWithRole(s.CompanyID, "CHECKER")
			} else {
				stage, recipients = "PICK", usersWithRole(s.CompanyID, "GUDANG")
			}
		case "returned":
			stage = "PICK"
			if s.PickerID != nil {
				recipients = []uuid.UUID{*s.PickerID}
			}
			title = "Nota dikembalikan ke Anda"
			body = fmt.Sprintf("%s • %s", s.InvoiceNo, note)
		case "group_added":
			// Grup Kirim: invoice tambahan masuk ke picker yang sedang mengerjakan invoice lain di grup
			stage = "PICK"
			if s.PickerID != nil {
				recipients = []uuid.UUID{*s.PickerID}
			}
			title = "Ada tambahan invoice " + s.InvoiceNo
			body = fmt.Sprintf("%s • %d baris • ambil setelah invoice yang sedang dikerjakan selesai (dikirim bareng)", s.CustomerName, s.ItemCount)
		case "back_to_checker":
			stage = "CHECK"
			if s.CheckerID != nil {
				recipients = []uuid.UUID{*s.CheckerID}
			}
			title = "Revisi picker selesai — cek lagi"
			body = fmt.Sprintf("%s • %s • picker %s", s.InvoiceNo, s.CustomerName, s.PickerName)
		case "items_cancelled":
			// Pelanggan mengubah pesanan: picker (dan checker yang sedang cek) wajib baca
			stage = "PICK"
			if s.PickerID != nil {
				recipients = append(recipients, *s.PickerID)
			}
			if s.CheckerID != nil && (s.FulfillmentStatus == "CEK" || s.FulfillmentStatus == "BATAL") {
				recipients = append(recipients, *s.CheckerID)
			}
			if len(recipients) == 0 {
				recipients = usersWithRole(s.CompanyID, "GUDANG", true)
			}
			// Teks sesuai SOP: belum diambil → "Jangan Diambil"; sudah terlanjur diambil → "Harap Kembalikan ke Rak"
			var cnt struct{ Total, Picked int }
			database.DB.Raw(`SELECT COUNT(*) AS total, COUNT(*) FILTER (WHERE picked_qty > 0) AS picked FROM sale_item_cancels
				WHERE sale_id = ? AND status = 'MENUNGGU_BACA' AND deleted_at IS NULL`, saleID).Scan(&cnt)
			if cnt.Total == 0 {
				cnt.Total = 1
			}
			if cnt.Picked > 0 {
				title = fmt.Sprintf("⚠ Invoice %s - %d Item Sudah Diambil, Harap Kembalikan ke Rak", s.InvoiceNo, cnt.Picked)
			} else {
				title = fmt.Sprintf("⚠ Invoice %s - %d Item Dibatalkan, Jangan Diambil", s.InvoiceNo, cnt.Total)
			}
			body = note
		case "items_cancelled_info", "items_cancelled_check", "printed", "print_failed", "print_reminder", "delivery":
			// note = "judul\nisi"; penerima ditentukan pemanggil (to) — info: + semua gudang READY
			stage = map[bool]string{true: "PICK", false: "CHECK"}[event == "items_cancelled_info"]
			recipients = append(recipients, to...)
			if event == "items_cancelled_info" {
				recipients = append(recipients, usersWithRole(s.CompanyID, "GUDANG", true)...)
			}
			title, body = note, ""
			if i := strings.Index(note, "\n"); i >= 0 {
				title, body = note[:i], note[i+1:]
			}
		default:
			return
		}
		// pelaku tidak perlu diberi tahu tentang aksinya sendiri
		out := recipients[:0]
		seen := map[uuid.UUID]bool{}
		for _, id := range recipients {
			if id != actorID && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
		recipients = out
		if len(recipients) == 0 {
			return
		}

		by := ""
		if event == "claimed" {
			by = s.PickerName
			if stage == "CHECK" {
				by = s.CheckerName
			}
		}
		data := map[string]string{
			"type": "fulfillment", "event": event, "stage": stage, "sale_id": saleID.String(),
			"invoice_no": s.InvoiceNo, "status": s.FulfillmentStatus, "title": title, "body": body, "by": by,
		}
		services.Realtime.SendToUsers(recipients, data)

		var tokens []string
		database.DB.Model(&models.DeviceToken{}).Where("user_id IN ?", recipients).Pluck("token", &tokens)
		if len(tokens) == 0 {
			return
		}
		msg := services.PushMessage{Title: title, Body: body, Tag: saleID.String(), Data: data}
		if event == "items_cancelled" || event == "items_cancelled_check" || event == "print_reminder" {
			msg.Channel, msg.Tag = "nota_batal", "batal-"+saleID.String()
		}
		if event == "claimed" || event == "assign_hide" {
			msg.Title, msg.Body = "", "" // data saja: HP lain menghapus notifikasi nota ini
		}
		if invalid := services.FCM.Send(tokens, msg); len(invalid) > 0 {
			database.DB.Unscoped().Where("token IN ?", invalid).Delete(&models.DeviceToken{})
		}
	}()
}

// pushFulfillmentWeb memberi tahu tab web ERP (Admin) tentang progres nota di HP:
// pick_started, pick_done, check_started, check_done, short (kurang stok), check_rejected.
func pushFulfillmentWeb(saleID uuid.UUID, event string, note string) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[Notif web] panic: %v", r)
			}
		}()
		var s struct {
			CompanyID    uuid.UUID
			InvoiceNo    string
			CustomerName string
			PickerName   string
			CheckerName  string
		}
		database.DB.Raw(`SELECT s.company_id, s.invoice_no, COALESCE(cu.name, '') AS customer_name,
				COALESCE(s.picker_name, '') AS picker_name, COALESCE(s.checker_name, '') AS checker_name
			FROM sales s LEFT JOIN customers cu ON cu.id = s.customer_id WHERE s.id = ?`, saleID).Scan(&s)
		if s.InvoiceNo == "" {
			return
		}
		var title, body, level string
		switch event {
		case "pick_started":
			level, title = "info", "Nota diambil picker"
			body = fmt.Sprintf("%s • %s sedang di-picking oleh %s", s.InvoiceNo, s.CustomerName, s.PickerName)
		case "pick_done":
			level, title = "info", "Picking selesai"
			body = fmt.Sprintf("%s • selesai di-picking oleh %s, menunggu checker", s.InvoiceNo, s.PickerName)
		case "check_started":
			level, title = "info", "Nota mulai dicek"
			body = fmt.Sprintf("%s • sedang dicek oleh %s", s.InvoiceNo, s.CheckerName)
		case "check_done":
			level, title = "success", "Lulus pengecekan — menunggu cetak faktur"
			body = fmt.Sprintf("%s • %s lulus cek oleh %s. Stok & jurnal sudah dibukukan. Masuk Pengiriman setelah checker mencetak faktur.", s.InvoiceNo, s.CustomerName, s.CheckerName)
		case "short":
			level, title = "warning", "Stok kurang — perlu revisi"
			body = fmt.Sprintf("%s • %s", s.InvoiceNo, note)
		case "check_rejected":
			level, title = "warning", "Revisi dari checker"
			body = fmt.Sprintf("%s • kembali ke picker %s. %s", s.InvoiceNo, s.PickerName, note)
		case "problem":
			level, title = "warning", "Catatan masalah dari gudang"
			body = fmt.Sprintf("%s • %s", s.InvoiceNo, note)
		case "assign_expired":
			level, title = "warning", "Tugas tidak diambil — kembali ke antrian"
			body = fmt.Sprintf("%s • %s • %s", s.InvoiceNo, s.CustomerName, note)
		case "claim_late":
			level, title = "warning", "Nota belum diambil picker"
			body = fmt.Sprintf("%s • %s • %s", s.InvoiceNo, s.CustomerName, note)
		case "pick_overdue":
			level, title = "warning", "Picking melewati batas waktu"
			body = fmt.Sprintf("%s • %s", s.InvoiceNo, note)
		case "cancel_ack":
			level, title = "info", "Pembatalan item dibaca picker"
			body = fmt.Sprintf("%s • %s", s.InvoiceNo, note)
		case "printed":
			level, title = "success", "Faktur dicetak checker"
			body = fmt.Sprintf("%s • %s", s.InvoiceNo, note)
		case "ready_to_ship":
			level, title = "success", "Masuk Pengiriman"
			body = fmt.Sprintf("%s • %s • %s", s.InvoiceNo, s.CustomerName, note)
		case "print_pending":
			level, title = "warning", "Sudah dicek tapi faktur belum dicetak"
			body = fmt.Sprintf("%s • %s • %s", s.InvoiceNo, s.CustomerName, note)
		case "station_offline":
			level, title = "warning", "Stasiun Cetak tidak aktif"
			body = fmt.Sprintf("%s • %s", s.InvoiceNo, note)
		case "delivery_pickup":
			level, title = "info", "Barang diambil sopir, Dalam Pengiriman"
			body = fmt.Sprintf("%s • %s • %s", s.InvoiceNo, s.CustomerName, note)
		case "delivery_done":
			level, title = "success", "Barang sudah sampai"
			body = fmt.Sprintf("%s • %s • %s", s.InvoiceNo, s.CustomerName, note)
		case "delivery_failed":
			level, title = "warning", "Gagal antar, kembali ke Siap Kirim"
			body = fmt.Sprintf("%s • %s • %s", s.InvoiceNo, s.CustomerName, note)
		case "return_rack":
			level, title = "success", "Barang batal sudah kembali ke rak"
			body = fmt.Sprintf("%s • %s", s.InvoiceNo, note)
		default:
			return
		}
		data := map[string]string{
			"type": "fulfillment_web", "event": event, "level": level, "sale_id": saleID.String(),
			"invoice_no": s.InvoiceNo, "title": title, "body": body, "at": time.Now().Format(time.RFC3339),
		}
		if strings.HasPrefix(event, "delivery_") {
			data["href"] = "/sales/shipping"
		}
		services.Realtime.SendToCompanyWeb(s.CompanyID, data)
	}()
}
