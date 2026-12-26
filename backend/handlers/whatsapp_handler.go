package handlers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/config"
	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/skip2/go-qrcode"
)

// Kiriman dokumen diberi jeda dan batas harian: pengiriman beruntun mudah dianggap spam oleh WhatsApp.
const (
	waDailyLimit = 200
	waQueueMax   = 30 * time.Minute
)

// StartWhatsApp menyalakan gateway & pengirim antrean dokumen.
func StartWhatsApp(cfg *config.Config) {
	db, err := database.DB.DB()
	if err != nil {
		log.Printf("[WA] database: %v", err)
		return
	}
	services.WhatsApp.OnProblem = func(msg string) { notifyOwners(uuid.Nil, "approval_wa", "WhatsApp perlu diperiksa", msg) }
	services.WhatsApp.OnReceipt = func(ids []string, read bool) {
		now := time.Now()
		q := database.DB.Model(&models.WaMessage{}).Where("wa_id IN ?", ids)
		if read {
			q.Where("read_at IS NULL").Updates(map[string]interface{}{"status": "DIBACA", "read_at": now})
		} else {
			q.Where("status = 'TERKIRIM'").Updates(map[string]interface{}{"status": "DITERIMA", "delivered_at": now})
		}
	}
	services.WhatsApp.Start(cfg, db)
	go func() {
		for {
			if sendNextWaDoc() {
				time.Sleep(time.Duration(4000+rand.IntN(5000)) * time.Millisecond)
			} else {
				time.Sleep(3 * time.Second)
			}
		}
	}()
}

// sendNextWaDoc mengirim satu dokumen dari antrean. true = ada yang dicoba dikirim.
func sendNextWaDoc() (tried bool) {
	var m models.WaMessage
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[WA] kirim dokumen panic: %v", r)
			if m.ID != uuid.Nil {
				database.DB.Model(&m).Updates(map[string]interface{}{"status": "GAGAL", "error": "Kesalahan saat mengirim"})
			}
		}
	}()
	if !services.WhatsApp.Connected() { // hanya proses pemegang sesi yang mengirim
		return false
	}
	if database.DB.Where("status = 'ANTRE'").Order("created_at").Limit(1).Find(&m).RowsAffected == 0 {
		return false
	}
	// Tertinggal saat server mati di tengah pengiriman: tidak dikirim ulang otomatis supaya tidak terkirim dua kali
	database.DB.Model(&models.WaMessage{}).Where("status = 'MENGIRIM' AND updated_at < ?", time.Now().Add(-5*time.Minute)).
		Updates(map[string]interface{}{"status": "GAGAL", "error": "Server terputus saat mengirim. Periksa di HP sebelum kirim ulang."})
	if time.Since(m.CreatedAt) > waQueueMax {
		database.DB.Model(&m).Updates(map[string]interface{}{"status": "GAGAL", "error": "WhatsApp terputus lebih dari 30 menit"})
		return false
	}
	if database.DB.Model(&models.WaMessage{}).Where("id = ? AND status = 'ANTRE'", m.ID).Update("status", "MENGIRIM").RowsAffected == 0 {
		return false
	}
	doc, err := buildDoc(m.Kind, m.CompanyID, m.DocID, m.SupplierID)
	var id string
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		id, err = services.WhatsApp.SendPDF(ctx, m.ToPhone, m.Caption, doc.FileName, doc.PDF)
	}
	if errors.Is(err, services.ErrWaNotConnected) {
		database.DB.Model(&m).Update("status", "ANTRE")
		return false
	}
	if err != nil {
		log.Printf("[WA] %s %s gagal: %v", m.Kind, m.DocNo, err)
		database.DB.Model(&m).Updates(map[string]interface{}{"status": "GAGAL", "error": truncRunes(err.Error(), 250)})
		return true
	}
	database.DB.Model(&m).Updates(map[string]interface{}{"status": "TERKIRIM", "wa_id": id, "sent_at": time.Now(), "error": ""})
	return true
}

// waParams: unit usaha, id dokumen, dan (khusus SP) supplier yang dipilih.
func waParams(c *gin.Context) (companyID, id uuid.UUID, sup *uuid.UUID, ok bool) {
	companyID = c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	if s := c.Query("supplier_id"); s != "" {
		sid, err := uuid.Parse(s)
		if err != nil {
			utils.SendError(c, http.StatusBadRequest, "Supplier tidak valid", nil)
			return
		}
		sup = &sid
	}
	return companyID, id, sup, true
}

type waMessageRow struct {
	models.WaMessage
	Sender string `json:"sender"`
}

// GET .../:id/whatsapp — isi awal jendela Kirim WA: nomor, pesan, status sambungan, dan riwayat kirim dokumen ini.
func WaDocInfo(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		companyID, id, sup, ok := waParams(c)
		if !ok {
			return
		}
		doc, err := buildDoc(kind, companyID, id, sup)
		if err != nil {
			utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		q := database.DB.Table("wa_messages m").Select("m.*, u.full_name AS sender").Joins("LEFT JOIN users u ON u.id = m.created_by").
			Where("m.kind = ? AND m.doc_id = ? AND m.deleted_at IS NULL", kind, id)
		if sup != nil {
			q = q.Where("m.supplier_id = ?", *sup)
		}
		rows := []waMessageRow{}
		q.Order("m.created_at DESC").Limit(10).Scan(&rows)
		utils.SendSuccess(c, "Dokumen WhatsApp", gin.H{
			"title": doc.Title, "doc_no": doc.No, "party": doc.Party, "phone": doc.Phone, "phone_ok": services.NormalizePhone(doc.Phone) != "",
			"caption": doc.Caption, "warnings": doc.Warnings, "connected": services.WhatsApp.Connected(), "history": rows,
		})
	}
}

// GET .../:id/whatsapp/pdf — lihat PDF yang akan dikirim.
func WaDocPDF(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		companyID, id, sup, ok := waParams(c)
		if !ok {
			return
		}
		doc, err := buildDoc(kind, companyID, id, sup)
		if err != nil {
			utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		c.Header("Content-Disposition", `inline; filename="`+doc.FileName+`"`)
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusOK, "application/pdf", doc.PDF)
	}
}

// POST .../:id/whatsapp {phone, caption, resend}
func WaDocSend(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		companyID, id, sup, ok := waParams(c)
		if !ok {
			return
		}
		// Nomor tujuan TIDAK diterima dari klien: selalu nomor pelanggan (faktur jual) atau pemasok (faktur beli, SP)
		// pada transaksinya, supaya dokumen tidak bisa dikirim ke nomor sembarang.
		var req struct {
			Caption string `json:"caption"`
			Resend  bool   `json:"resend"`
		}
		if c.ShouldBindJSON(&req) != nil {
			utils.SendError(c, http.StatusBadRequest, "Data tidak valid", nil)
			return
		}
		if len([]rune(req.Caption)) > 1000 {
			utils.SendError(c, http.StatusBadRequest, "Pesan paling panjang 1.000 huruf", nil)
			return
		}
		if !services.WhatsApp.Connected() {
			utils.SendError(c, http.StatusServiceUnavailable, "WhatsApp belum terhubung. Minta owner scan QR di menu Persetujuan & WhatsApp.", nil)
			return
		}
		doc, err := buildDoc(kind, companyID, id, sup)
		if err != nil {
			utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		phone := services.NormalizePhone(doc.Phone)
		if phone == "" {
			utils.SendError(c, http.StatusBadRequest, "Nomor WhatsApp "+doc.Party+" belum ada atau bukan nomor HP di data master. Isi dulu nomornya di data pelanggan/pemasok, lalu kirim lagi.", nil)
			return
		}
		var today, same int64
		database.DB.Model(&models.WaMessage{}).Where("created_at >= ? AND status <> 'GAGAL'", time.Now().Add(-24*time.Hour)).Count(&today)
		if today >= waDailyLimit {
			utils.SendError(c, http.StatusTooManyRequests, fmt.Sprintf("Batas %d dokumen per 24 jam sudah tercapai, supaya nomor tidak diblokir WhatsApp.", waDailyLimit), nil)
			return
		}
		q := database.DB.Model(&models.WaMessage{}).Where("kind = ? AND doc_id = ? AND to_phone = ? AND status <> 'GAGAL'", kind, id, phone)
		if sup != nil {
			q = q.Where("supplier_id = ?", *sup)
		}
		q.Count(&same)
		if same > 0 && !req.Resend {
			utils.SendError(c, http.StatusConflict, doc.Title+" ini sudah pernah dikirim ke nomor tersebut.", gin.H{"already_sent": true})
			return
		}
		caption := strings.TrimSpace(req.Caption)
		if caption == "" {
			caption = doc.Caption
		}
		m := models.WaMessage{CompanyID: companyID, Kind: kind, DocID: id, SupplierID: sup, DocNo: doc.No, ToPhone: phone, ToName: doc.Party,
			Caption: caption, FileName: doc.FileName, Status: "ANTRE", CreatedBy: c.MustGet("user_id").(uuid.UUID)}
		if err := database.DB.Create(&m).Error; err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan antrean", err.Error())
			return
		}
		c.Set("audit_logged", true)
		services.RecordActivity(database.DB, services.ActivityLogParam{
			CompanyID: companyID, UserID: m.CreatedBy, Category: "TRANSAKSI", Action: "KIRIM_WA", Entity: "WHATSAPP", EntityID: id.String(), DocNo: doc.No,
			Description: "Kirim " + doc.Title + " ke " + doc.Party + " (" + phone + ")", IPAddress: utils.GetClientIP(c),
			UserAgent: truncRunes(c.Request.UserAgent(), 255), ComputerName: truncRunes(utils.GetComputerName(c), 100),
		})
		utils.SendSuccess(c, doc.Title+" masuk antrean kirim", m)
	}
}

// ===== Khusus owner =====

// GET /whatsapp/status
func WaStatusHandler(c *gin.Context) {
	s := services.WhatsApp.Status()
	qr := ""
	if s.QR != "" {
		if png, err := qrcode.Encode(s.QR, qrcode.Medium, 320); err == nil {
			qr = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
		}
	}
	c.Header("Cache-Control", "no-store")
	utils.SendSuccess(c, "Status WhatsApp", gin.H{"state": s.State, "phone": s.Phone, "name": s.Name, "error": s.Error, "qr": qr})
}

// POST /whatsapp/pair
func WaPair(c *gin.Context) {
	if err := services.WhatsApp.Pair(); err != nil {
		utils.SendError(c, http.StatusConflict, err.Error(), nil)
		return
	}
	utils.SendSuccess(c, "Menyiapkan QR", nil)
}

// POST /whatsapp/unlink
func WaUnlink(c *gin.Context) {
	msg := "Nomor WhatsApp diputus"
	if services.WhatsApp.Status().Phone == "" {
		msg = "Dibatalkan"
	}
	if err := services.WhatsApp.Unlink(); err != nil {
		utils.SendError(c, http.StatusConflict, err.Error(), nil)
		return
	}
	utils.SendSuccess(c, msg, nil)
}

// GET /whatsapp/settings
func GetWaSettings(c *gin.Context) {
	s, rec, scopes := loadWaSetting(c.MustGet("company_id").(uuid.UUID))
	utils.SendSuccess(c, "Pengaturan", gin.H{"approval_enabled": s.ApprovalEnabled, "recipients": rec, "scopes": scopes})
}

// PUT /whatsapp/settings
func UpdateWaSettings(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		ApprovalEnabled bool          `json:"approval_enabled"`
		Recipients      []waRecipient `json:"recipients"`
		Scopes          []string      `json:"scopes"`
	}
	if c.ShouldBindJSON(&req) != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", nil)
		return
	}
	if len(req.Recipients) > 5 {
		utils.SendError(c, http.StatusBadRequest, "Paling banyak 5 penerima kode", nil)
		return
	}
	rec, seen := []waRecipient{}, map[string]bool{}
	self := services.WhatsApp.Status().Phone
	for _, r := range req.Recipients {
		r.Name = truncRunes(strings.TrimSpace(r.Name), 60)
		n := services.NormalizePhone(r.Phone)
		if n == "" || r.Name == "" {
			utils.SendError(c, http.StatusBadRequest, "Isi nama dan nomor WhatsApp yang benar untuk setiap penerima", nil)
			return
		}
		if n == self {
			utils.SendError(c, http.StatusBadRequest, "Nomor "+n+" adalah nomor pengirim. Pakai nomor owner yang lain.", nil)
			return
		}
		if seen[n] {
			utils.SendError(c, http.StatusBadRequest, "Nomor "+n+" diisi dua kali", nil)
			return
		}
		seen[n] = true
		rec = append(rec, waRecipient{r.Name, n})
	}
	scopes := []string{}
	for _, v := range approvalScopes {
		if contains(req.Scopes, v) {
			scopes = append(scopes, v)
		}
	}
	if req.ApprovalEnabled && len(scopes) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Pilih minimal satu jenis transaksi yang perlu kode", nil)
		return
	}
	s, _, _ := loadWaSetting(companyID)
	s.CompanyID, s.ApprovalEnabled, s.UpdatedBy = companyID, req.ApprovalEnabled, &userID
	a, _ := json.Marshal(rec)
	b, _ := json.Marshal(scopes)
	s.RecipientsJSON, s.ScopesJSON = string(a), string(b)
	if err := database.DB.Save(&s).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan", err.Error())
		return
	}
	utils.SendSuccess(c, "Pengaturan disimpan", nil)
}

const waTestText = "Pesan percobaan dari ERP. Nomor ini akan menerima kode persetujuan transaksi."

// POST /whatsapp/test {phone} — pesan percobaan ke nomor owner.
func WaTest(c *gin.Context) {
	var req struct {
		Phone string `json:"phone"`
	}
	_ = c.ShouldBindJSON(&req)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	if _, err := services.WhatsApp.SendText(ctx, req.Phone, waTestText); err != nil {
		utils.SendError(c, http.StatusBadGateway, "Pesan percobaan gagal: "+err.Error(), nil)
		return
	}
	utils.SendSuccess(c, "Pesan percobaan terkirim", nil)
}

// GET /whatsapp/messages — riwayat dokumen terkirim.
func WaMessages(c *gin.Context) {
	rows := []waMessageRow{}
	database.DB.Table("wa_messages m").Select("m.*, u.full_name AS sender").Joins("LEFT JOIN users u ON u.id = m.created_by").
		Where("m.company_id = ? AND m.deleted_at IS NULL", c.MustGet("company_id").(uuid.UUID)).Order("m.created_at DESC").Limit(200).Scan(&rows)
	utils.SendSuccess(c, "Riwayat WhatsApp", rows)
}
