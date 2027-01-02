package handlers

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"farmasi/backend/config"
	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// =====================================================================
// PERSETUJUAN OWNER (OTP) untuk ubah / hapus / batal transaksi
//
// Alur (satu middleware, berlaku untuk semua halaman & aplikasi):
//  1. Permintaan tanpa kode               → 428 "perlu persetujuan", transaksi tidak disentuh.
//  2. Dikirim ulang + X-Approval-Reason   → permohonan dibuat, rincian + kode dikirim ke WA owner, 428 + id permohonan.
//  3. Dikirim ulang + X-Approval-Id/-Code → kode cocok: permintaan diteruskan ke handler aslinya.
// Kode terikat ke pemohon, transaksi, dan isi perubahan; sekali pakai, 10 menit, hangus setelah 5x salah.
// Owner / SuperAdmin tidak memerlukan kode.
// =====================================================================

const (
	approvalTTL         = 10 * time.Minute
	approvalMaxAttempts = 5
	approvalMaxPer10Min = 10
	approvalMaxLocked   = 2
	approvalLockWindow  = 10 * time.Minute
	approvalPage        = "/settings/whatsapp"
)

const (
	apWaiting  = "MENUNGGU"
	apRunning  = "DIPROSES"
	apApproved = "DISETUJUI"
	apRejected = "DITOLAK"
	apExpired  = "HANGUS"
	apReplaced = "DIGANTI"
)

var approvalScopes = []string{"sales", "purchases", "returns", "payments", "orders", "stock"}
var defaultApprovalScopes = []string{"sales", "purchases", "returns", "payments"}

type waRecipient struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

func loadWaSetting(companyID uuid.UUID) (models.WaSetting, []waRecipient, []string) {
	var s models.WaSetting
	database.DB.Where("company_id = ?", companyID).Limit(1).Find(&s)
	rec, scopes := []waRecipient{}, []string{}
	if s.RecipientsJSON != "" {
		_ = json.Unmarshal([]byte(s.RecipientsJSON), &rec)
	}
	if s.ScopesJSON == "" {
		scopes = defaultApprovalScopes
	} else {
		_ = json.Unmarshal([]byte(s.ScopesJSON), &scopes)
	}
	return s, rec, scopes
}

// approvalRule: rute yang memerlukan persetujuan. items = tabel barang & kolom induknya (untuk rincian perubahan).
type approvalRule struct {
	scope, action, table, doc string
	items, itemFK             string
	party                     string // customers | suppliers | sales_representatives
	bgCancel                  bool   // hanya bila status BG/Cek diubah menjadi selain LUNAS
}

var approvalRules = map[string]approvalRule{
	"PUT /sales/:id":                                     {scope: "sales", action: "Ubah Faktur Penjualan", table: "sales", doc: "invoice_no", items: "sale_items", itemFK: "sale_id", party: "customers"},
	"DELETE /sales/:id":                                  {scope: "sales", action: "Hapus Faktur Penjualan", table: "sales", doc: "invoice_no", party: "customers"},
	"POST /fulfillment/:id/cancel-items":                 {scope: "sales", action: "Batalkan Item Faktur Penjualan", table: "sales", doc: "invoice_no", items: "sale_items", itemFK: "sale_id", party: "customers"},
	"POST /prescriptions/:id/cancel":                     {scope: "sales", action: "Batalkan Resep", table: "prescriptions", doc: "prescription_no"},
	"PUT /purchases/:id":                                 {scope: "purchases", action: "Ubah Faktur Pembelian", table: "purchases", doc: "invoice_no", items: "purchase_items", itemFK: "purchase_id", party: "suppliers"},
	"DELETE /purchases/:id":                              {scope: "purchases", action: "Hapus Faktur Pembelian", table: "purchases", doc: "invoice_no", party: "suppliers"},
	"PUT /purchases/orders/:id":                          {scope: "purchases", action: "Ubah Pesanan Pembelian", table: "purchase_orders", doc: "order_no", items: "purchase_order_items", itemFK: "purchase_order_id", party: "suppliers"},
	"DELETE /purchases/orders/:id":                       {scope: "purchases", action: "Hapus Pesanan Pembelian", table: "purchase_orders", doc: "order_no", party: "suppliers"},
	"POST /purchases/orders/:id/cancel-remaining":        {scope: "purchases", action: "Batalkan Sisa Pesanan Pembelian", table: "purchase_orders", doc: "order_no", party: "suppliers"},
	"PUT /sales/orders/:id":                              {scope: "orders", action: "Ubah Pesanan Penjualan", table: "sales_orders", doc: "order_no", items: "sales_order_items", itemFK: "sales_order_id", party: "customers"},
	"DELETE /sales/orders/:id":                           {scope: "orders", action: "Hapus Pesanan Penjualan", table: "sales_orders", doc: "order_no", party: "customers"},
	"DELETE /sales/returns/:id":                          {scope: "returns", action: "Hapus Retur Penjualan", table: "sales_returns", doc: "return_no", party: "customers"},
	"DELETE /purchases/returns/:id":                      {scope: "returns", action: "Hapus Retur Pembelian", table: "purchase_returns", doc: "return_no", party: "suppliers"},
	"DELETE /sales/payments/:id":                         {scope: "payments", action: "Hapus Pembayaran Piutang", table: "customer_payments", doc: "payment_no", party: "customers"},
	"DELETE /purchases/payments/:id":                     {scope: "payments", action: "Hapus Pembayaran Hutang", table: "supplier_payments", doc: "payment_no", party: "suppliers"},
	"DELETE /sales/commissions/:id":                      {scope: "payments", action: "Hapus Pembayaran Insentif Sales", table: "sales_commission_payments", doc: "payment_no", party: "sales_representatives"},
	"DELETE /accounting/initial-balances/:id":            {scope: "payments", action: "Hapus Saldo Awal", table: "initial_balance_entries", doc: "invoice_no", party: "-"},
	"DELETE /accounting/fixed-assets/:id":                {scope: "payments", action: "Hapus Aset Tetap", table: "fixed_assets", doc: "asset_code", party: "-"},
	"POST /accounting/assets/depreciate/runs/:id/cancel": {scope: "payments", action: "Batalkan Penyusutan Aset", table: "asset_depreciation_runs", doc: "doc_no", party: "-"},
	"PUT /sales/bg-checks/:id":                           {scope: "payments", action: "Batalkan BG/Cek Piutang", table: "customer_payments", doc: "payment_no", party: "customers", bgCancel: true},
	"PUT /purchases/bg-checks/:id":                       {scope: "payments", action: "Batalkan BG/Cek Hutang", table: "supplier_payments", doc: "payment_no", party: "suppliers", bgCancel: true},
	"PUT /sales/commissions/bg-checks/:id":               {scope: "payments", action: "Batalkan BG/Cek Insentif Sales", table: "sales_commission_payments", doc: "payment_no", party: "sales_representatives", bgCancel: true},
	"DELETE /accounting/cash-transactions/:id":         {scope: "payments", action: "Hapus Kas Masuk/Keluar", table: "cash_transactions", doc: "trx_no", party: "-"},
	"DELETE /accounting/deposits/:id":                  {scope: "payments", action: "Hapus Setoran/Deposit", table: "deposit_records", doc: "doc_no", party: "-"},
	"DELETE /inventory/item-entries/:id":               {scope: "stock", action: "Hapus Barang Masuk", table: "item_entries", doc: "doc_no", party: "-"},
	"DELETE /inventory/item-exits/:id":                 {scope: "stock", action: "Hapus Barang Keluar", table: "item_exits", doc: "doc_no", party: "-"},
	"DELETE /inventory/transfers/:id":                  {scope: "stock", action: "Hapus Transfer Gudang", table: "warehouse_transfers", doc: "transfer_no", party: "-"},
	"DELETE /inventory/transfer-orders/:id":            {scope: "stock", action: "Hapus Pesanan Transfer", table: "item_transfer_orders", doc: "order_no", party: "-"},
	"DELETE /inventory/initial-stock/:id":              {scope: "stock", action: "Hapus Stok Awal", table: "initial_stock_entries", doc: "doc_no", party: "-"},
	"DELETE /inventory/opname/:id":                     {scope: "stock", action: "Batalkan Stok Opname", table: "stock_opnames", doc: "opname_no", party: "-"},
	"PATCH /products/:id/selling-price":                  {scope: "products", action: "Ubah Harga Jual & Margin", table: "products", doc: "name", party: "-"},
}

func productPriceApprovalCheck(id uuid.UUID, req map[string]interface{}) (skip bool, oldPrice, oldPct, newPrice, newPct float64) {
	var p struct {
		BaseUnitID    *uuid.UUID
		SellingPrice  float64
		MarkupPercent float64
	}
	database.DB.Raw("SELECT base_unit_id, selling_price, markup_percent FROM products WHERE id = ? AND deleted_at IS NULL", id).Scan(&p)
	oldPrice, oldPct = p.SellingPrice, p.MarkupPercent
	var targetUnitID *uuid.UUID = p.BaseUnitID
	if uidStr := strings.TrimSpace(rowStr(req, "unit_id")); uidStr != "" && (p.BaseUnitID == nil || uidStr != p.BaseUnitID.String()) {
		if uid, err := uuid.Parse(uidStr); err == nil {
			targetUnitID = &uid
			var c struct {
				SellingPrice  float64
				MarkupPercent float64
			}
			database.DB.Raw("SELECT selling_price, markup_percent FROM unit_conversions WHERE product_id = ? AND from_unit_id = ? AND deleted_at IS NULL LIMIT 1", id, uid).Scan(&c)
			if c.SellingPrice > 0 || c.MarkupPercent > 0 {
				oldPrice, oldPct = c.SellingPrice, c.MarkupPercent
			}
		}
	}
	newPrice = rowNum(req, "selling_price")
	newPct = rowNum(req, "markup_percent")
	if oldPrice <= 0 || oldPct <= 0 {
		return true, oldPrice, oldPct, newPrice, newPct
	}
	if tiers, ok := req["tiers"].([]interface{}); ok && len(tiers) > 0 && targetUnitID != nil {
		var rows []struct {
			TierIndex     int
			Price         float64
			MarkupPercent float64
		}
		database.DB.Raw("SELECT tier_index, price, markup_percent FROM product_prices WHERE product_id = ? AND unit_id = ? AND price_type = 'LEVEL' AND deleted_at IS NULL", id, *targetUnitID).Scan(&rows)
		oldMap := map[int][2]float64{}
		for _, r := range rows {
			oldMap[r.TierIndex] = [2]float64{r.Price, r.MarkupPercent}
		}
		for _, rawT := range tiers {
			t, _ := rawT.(map[string]interface{})
			ti := int(rowNum(t, "tier_index"))
			np, nm := rowNum(t, "price"), rowNum(t, "markup_percent")
			op, om := oldMap[ti][0], oldMap[ti][1]
			if ti == 1 && op == 0 && om == 0 {
				op, om = oldPrice, oldPct
			}
			if math.Abs(np-op) >= 0.01 || math.Abs(nm-om) >= 0.01 {
				return false, oldPrice, oldPct, newPrice, newPct
			}
		}
	}
	if math.Abs(newPrice-oldPrice) < 0.01 && math.Abs(newPct-oldPct) < 0.01 {
		return true, oldPrice, oldPct, newPrice, newPct
	}
	return false, oldPrice, oldPct, newPrice, newPct
}

func rowStr(row map[string]interface{}, k string) string {
	switch v := row[k].(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return trimNum(v)
	default:
		return fmt.Sprint(v)
	}
}

func rowNum(row map[string]interface{}, k string) float64 {
	v, _ := row[k].(float64)
	return v
}

func trimNum(v float64) string {
	s := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
	if s == "" || s == "-0" {
		return "0"
	}
	return strings.Replace(s, ".", ",", 1)
}

// docLocked: transaksi yang memang tidak bisa diubah / dihapus lagi. Ditolak di sini supaya owner tidak dikirimi kode yang sia-sia.
func docLocked(table, method string, row map[string]interface{}) bool {
	st := strings.ToUpper(rowStr(row, "status"))
	yes := func(k string) bool { b, _ := row[k].(bool); return b }
	switch table {
	case "sales":
		if method == http.MethodPut && st == "POSTED" && rowStr(row, "type") == "POS" {
			return false
		}
		return st == "POSTED" && method != http.MethodPost || st == "SELESAI" || st == "DIKIRIM" || isCancelledStatus(st)
	case "prescriptions":
		return st == rxCancelled
	case "asset_depreciation_runs":
		return st == "CANCELLED"
	case "purchases":
		v := strings.ToUpper(rowStr(row, "verification_status"))
		return yes("is_verified") || st == "POSTED" || v == "APPROVED" || v == "SELESAI"
	case "purchase_orders":
		return st == "COMPLETED" || rowStr(row, "process_status") == "Selesai"
	case "sales_returns":
		return st == "SELESAI"
	case "purchase_returns":
		return st == "SELESAI" || st == "DALAM_PENGIRIMAN" || yes("is_stock_deducted") || yes("is_journal_created")
	}
	return false
}

// RequireApproval: middleware global, dipasang setelah pemeriksaan unit usaha & hak akses.
func RequireApproval() gin.HandlerFunc {
	return func(c *gin.Context) {
		rule, ok := approvalRules[c.Request.Method+" "+strings.TrimPrefix(c.FullPath(), "/api/v1")]
		if !ok || isSuperOrOwner(c) {
			c.Next()
			return
		}
		companyID := c.MustGet("company_id").(uuid.UUID)
		setting, recipients, scopes := loadWaSetting(companyID)
		if !setting.ApprovalEnabled {
			c.Next()
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.Next() // ditolak handler: ID tidak valid
			return
		}

		var body []byte
		if c.Request.Body != nil {
			body, err = io.ReadAll(c.Request.Body)
			if err != nil {
				utils.SendError(c, http.StatusBadRequest, "Data tidak terbaca", nil)
				c.Abort()
				return
			}
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
		}
		req := map[string]interface{}{}
		_ = json.Unmarshal(body, &req)
		if rule.bgCancel && strings.EqualFold(fmt.Sprint(req["check_status"]), "LUNAS") {
			c.Next() // pencairan BG/Cek: alur biasa
			return
		}
		if rule.table == "products" {
			if skip, _, _, _, _ := productPriceApprovalCheck(id, req); skip {
				c.Next() // belum ada harga jual/persentase atau tidak ada perubahan
				return
			}
		}

		var raw string
		database.DB.Raw("SELECT to_jsonb(t)::text FROM "+rule.table+" t WHERE id = ? AND company_id = ? AND deleted_at IS NULL", id, companyID).Scan(&raw)
		row := map[string]interface{}{}
		if raw == "" || json.Unmarshal([]byte(raw), &row) != nil {
			c.Next() // ditolak handler: tidak ditemukan
			return
		}
		docNo := rowStr(row, rule.doc)

		scope := rule.scope
		if rule.table == "purchase_orders" {
			if st := strings.ToUpper(rowStr(row, "status")); st == "PENDING" || st == "DRAFT" {
				scope = "orders" // belum dikirim ke supplier
			}
		}
		if rule.table != "products" && !contains(scopes, scope) {
			c.Next()
			return
		}
		if docLocked(rule.table, c.Request.Method, row) {
			utils.SendError(c, http.StatusBadRequest, "Transaksi "+docNo+" sudah selesai / dibatalkan dan terkunci, tidak dapat diubah atau dihapus.", nil)
			c.Abort()
			return
		}

		userID := c.MustGet("user_id").(uuid.UUID)
		sum := sha256.Sum256([]byte(c.Request.Method + "\n" + c.Request.URL.Path + "\n" + c.Request.URL.RawQuery + "\n" + string(body)))
		hash := hex.EncodeToString(sum[:])
		version := rowStr(row, "updated_at")

		if code := strings.NewReplacer("-", "", " ", "").Replace(c.GetHeader("X-Approval-Code")); code != "" {
			runWithCode(c, companyID, userID, hash, version, code)
			return
		}

		c.Set("audit_logged", true) // belum ada yang berubah; permohonan dicatat sendiri
		info := gin.H{"approval_required": true, "action": rule.action, "doc_no": docNo}
		reason := strings.TrimSpace(c.GetHeader("X-Approval-Reason"))
		if reason == "" {
			sendApproval(c, "Perlu persetujuan owner. Lanjutkan lewat web ERP.", info)
			return
		}
		if v, err := url.QueryUnescape(reason); err == nil {
			reason = v
		}
		reason = truncRunes(strings.Join(strings.Fields(reason), " "), 200)
		if len([]rune(reason)) < 5 {
			sendApproval(c, "Alasan minimal 5 huruf", info)
			return
		}

		// Tebakan kode lewat permohonan ulang: dua permohonan untuk transaksi ini sudah hangus karena salah kode
		var locked int64
		database.DB.Model(&models.ApprovalRequest{}).Where("requested_by = ? AND entity_id = ? AND status = ? AND attempts >= ? AND updated_at > ?",
			userID, id.String(), apExpired, approvalMaxAttempts, time.Now().Add(-approvalLockWindow)).Count(&locked)
		if locked >= approvalMaxLocked {
			utils.SendError(c, http.StatusTooManyRequests, "Kode salah terlalu sering untuk transaksi ini. Tunggu 10 menit sebelum mengajukan lagi.", nil)
			c.Abort()
			return
		}
		var recent int64
		database.DB.Model(&models.ApprovalRequest{}).Where("requested_by = ? AND created_at > ?", userID, time.Now().Add(-10*time.Minute)).Count(&recent)
		if recent >= approvalMaxPer10Min {
			utils.SendError(c, http.StatusTooManyRequests, "Terlalu banyak permohonan. Tunggu beberapa menit.", nil)
			c.Abort()
			return
		}

		code, err := newCode()
		if err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal membuat kode", nil)
			c.Abort()
			return
		}
		enc, err := utils.EncryptSecret(code, config.AppConfig.TOTPKey)
		if err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal membuat kode", nil)
			c.Abort()
			return
		}
		ap := models.ApprovalRequest{
			CompanyID: companyID, RequestedBy: userID, Action: rule.action, EntityTable: rule.table, EntityID: id.String(), DocNo: docNo,
			Party: partyName(rule.party, row), Amount: rowNum(row, "total_amount") + rowNum(row, "acquisition_cost"), Reason: reason, Changes: describeChanges(c.Request.Method, rule, id, row, req),
			BodyHash: hash, DocVersion: version, CodeEnc: enc, Status: apWaiting, ExpiresAt: time.Now().Add(approvalTTL),
		}
		err = database.DB.Transaction(func(tx *gorm.DB) error {
			// Kode lama untuk transaksi yang sama tidak berlaku lagi
			if err := tx.Model(&models.ApprovalRequest{}).Where("requested_by = ? AND entity_id = ? AND status = ?", userID, ap.EntityID, apWaiting).
				Update("status", apReplaced).Error; err != nil {
				return err
			}
			return tx.Create(&ap).Error
		})
		if err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan permohonan", err.Error())
			c.Abort()
			return
		}
		who := ffUserName(userID)
		logApproval(c, ap, "MINTA_PERSETUJUAN", "Minta persetujuan: "+rule.action+". Alasan: "+reason, "Info")
		sent, waErr := sendApprovalCode(ap, who, code, recipients)
		database.DB.Model(&ap).Updates(map[string]interface{}{"wa_sent": sent, "wa_error": waErr})
		notifyOwners(userID, "approval_new", "Permohonan "+rule.action, who+" • "+docNo+" • "+reason)

		info["approval_id"] = ap.ID
		info["expires_at"] = ap.ExpiresAt
		info["wa_sent"] = sent
		msg := "Kode dikirim ke WhatsApp owner. Minta kodenya ke owner."
		if sent == 0 {
			msg = "WhatsApp tidak terkirim. Minta owner membuka menu Persetujuan & WhatsApp di web ERP untuk melihat kodenya."
		}
		sendApproval(c, msg, info)
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func sendApproval(c *gin.Context, msg string, info gin.H) {
	c.AbortWithStatusJSON(http.StatusPreconditionRequired, gin.H{"success": false, "message": msg, "data": info})
}

// runWithCode: cocokkan kode, lalu teruskan ke handler. Bila handler menolak, kode bisa dipakai lagi selama masih berlaku.
func runWithCode(c *gin.Context, companyID, userID uuid.UUID, hash, version, code string) {
	var ap models.ApprovalRequest
	msg := ""
	left := 0
	apID, _ := uuid.Parse(c.GetHeader("X-Approval-Id"))
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ? AND requested_by = ?", apID, companyID, userID).Limit(1).Find(&ap).RowsAffected == 0 {
			msg = "Permohonan tidak ditemukan. Ajukan ulang."
			return nil
		}
		switch {
		case ap.Status == apRejected:
			msg = "Permohonan ditolak owner."
		case ap.Status != apWaiting:
			msg = "Kode sudah dipakai atau tidak berlaku lagi. Ajukan ulang."
		case time.Now().After(ap.ExpiresAt):
			msg = "Kode sudah lewat 10 menit. Ajukan ulang."
			return tx.Model(&ap).Update("status", apExpired).Error
		case ap.BodyHash != hash:
			msg = "Isi perubahan berbeda dari yang diajukan. Ajukan ulang."
		case ap.DocVersion != version:
			msg = "Transaksi sudah berubah sejak diajukan. Muat ulang lalu ajukan lagi."
			return tx.Model(&ap).Update("status", apExpired).Error
		}
		if msg != "" {
			return nil
		}
		want, err := utils.DecryptSecret(ap.CodeEnc, config.AppConfig.TOTPKey)
		if err != nil {
			return err
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) != 1 {
			ap.Attempts++
			left = approvalMaxAttempts - ap.Attempts
			up := map[string]interface{}{"attempts": ap.Attempts}
			msg = fmt.Sprintf("Kode salah. Sisa %d kali percobaan.", left)
			if left <= 0 {
				up["status"] = apExpired
				msg = "Kode salah 5 kali, permohonan hangus. Ajukan ulang."
			}
			return tx.Model(&ap).Updates(up).Error
		}
		return tx.Model(&ap).Update("status", apRunning).Error
	})
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa kode", err.Error())
		c.Abort()
		return
	}
	if msg != "" {
		c.Set("audit_logged", true)
		if ap.ID != uuid.Nil {
			logApproval(c, ap, "KODE_DITOLAK", ap.Action+": "+msg, "Gagal")
			if left <= 0 && ap.Attempts >= approvalMaxAttempts {
				notifyOwners(userID, "approval_locked", "Kode persetujuan salah 5 kali", ffUserName(userID)+" • "+ap.DocNo)
			}
		}
		info := gin.H{"approval_required": true, "action": ap.Action, "doc_no": ap.DocNo}
		if left > 0 {
			info["approval_id"], info["expires_at"], info["wrong_code"] = ap.ID, ap.ExpiresAt, true
		}
		sendApproval(c, msg, info)
		return
	}

	finish := func(ok bool) {
		now := time.Now()
		up := map[string]interface{}{"status": apWaiting}
		if ok {
			up = map[string]interface{}{"status": apApproved, "decided_at": now, "code_enc": ""}
		}
		if err := database.DB.Model(&models.ApprovalRequest{}).Where("id = ? AND status = ?", ap.ID, apRunning).Updates(up).Error; err != nil {
			log.Printf("[Persetujuan] gagal menutup %s: %v", ap.ID, err)
		}
	}
	done := false
	defer func() {
		if !done { // handler panic
			finish(false)
		}
	}()
	c.Next()
	done = true
	ok := c.Writer.Status() < 400
	finish(ok)
	if ok {
		logApproval(c, ap, "DISETUJUI_OWNER", ap.Action+" dijalankan dengan kode owner. Alasan: "+ap.Reason, "Sukses")
	}
}

func logApproval(c *gin.Context, ap models.ApprovalRequest, action, desc, status string) {
	services.RecordActivity(database.DB, services.ActivityLogParam{
		CompanyID: ap.CompanyID, UserID: ap.RequestedBy, Category: "TRANSAKSI", Action: action, Entity: "PERSETUJUAN", EntityID: ap.ID.String(),
		DocNo: ap.DocNo, Description: desc, Status: status, IPAddress: utils.GetClientIP(c), UserAgent: truncRunes(c.Request.UserAgent(), 255), ComputerName: truncRunes(utils.GetComputerName(c), 100),
	})
}

func partyName(table string, row map[string]interface{}) string {
	if table == "" { // resep: pasien tidak ada di master pelanggan
		return rowStr(row, "patient_name")
	}
	if table == "-" { // dokumen tanpa pihak luar
		return "-"
	}
	col := map[string]string{"customers": "customer_id", "suppliers": "supplier_id", "sales_representatives": "sales_rep_id"}[table]
	id := rowStr(row, col)
	if id == "" {
		return "-"
	}
	var name string
	database.DB.Raw("SELECT name FROM "+table+" WHERE id = ?", id).Scan(&name)
	return name
}

type lineSum struct {
	name       string
	qty, price float64
	total      float64
}

// describeChanges: ringkasan yang dibaca owner sebelum menyetujui. Hanya membandingkan, tidak mengubah apa pun.
func describeChanges(method string, rule approvalRule, id uuid.UUID, row, req map[string]interface{}) string {
	if method == http.MethodDelete {
		return ""
	}
	if rule.bgCancel {
		return "Status BG/Cek menjadi " + strings.ReplaceAll(strings.ToUpper(fmt.Sprint(req["check_status"])), "_", " ")
	}
	if rule.table == "products" {
		_, oldP, oldM, newP, newM := productPriceApprovalCheck(id, req)
		return fmt.Sprintf("Harga Jual: Rp %s -> Rp %s; Margin: %s%% -> %s%%", trimNum(oldP), trimNum(newP), trimNum(oldM), trimNum(newM))
	}
	var out []string
	if rule.items != "" {
		old := map[string]*lineSum{}
		var rows []struct {
			ID, ProductID, UnitID uuid.UUID
			Name                  string
			Qty, UnitPrice        float64
			Discount              float64
		}
		database.DB.Raw("SELECT i.id, i.product_id, i.unit_id, p.name, i.qty, i.unit_price, i.discount FROM "+rule.items+" i JOIN products p ON p.id = i.product_id WHERE i."+rule.itemFK+" = ? AND i.deleted_at IS NULL", id).Scan(&rows)
		if ids, ok := req["sale_item_ids"].([]interface{}); ok { // batalkan item
			pick := map[string]bool{}
			for _, v := range ids {
				pick[fmt.Sprint(v)] = true
			}
			for _, r := range rows {
				if pick[r.ID.String()] {
					out = append(out, "Batal: "+r.Name+" ("+trimNum(r.Qty)+")")
				}
			}
			if len(pick) >= len(rows) && len(rows) > 0 {
				out = append([]string{"SELURUH ISI FAKTUR DIBATALKAN"}, out...)
			}
			return joinChanges(out)
		}
		add := func(m map[string]*lineSum, key, name string, qty, price, disc float64) {
			if m[key] == nil {
				m[key] = &lineSum{name: name}
			}
			m[key].qty += qty
			m[key].price = price
			m[key].total += qty*price - disc
		}
		for _, r := range rows {
			add(old, r.ProductID.String()+r.UnitID.String(), r.Name, r.Qty, r.UnitPrice, r.Discount)
		}
		if items, ok := req["items"].([]interface{}); ok {
			cur := map[string]*lineSum{}
			names := map[string]string{}
			for _, v := range items {
				it, _ := v.(map[string]interface{})
				pid := rowStr(it, "product_id")
				if _, ok := names[pid]; !ok {
					if u, err := uuid.Parse(pid); err == nil {
						var nm string
						database.DB.Raw("SELECT name FROM products WHERE id = ?", u).Scan(&nm)
						names[pid] = nm
					}
				}
				add(cur, pid+rowStr(it, "unit_id"), names[pid], rowNum(it, "qty"), rowNum(it, "unit_price"), rowNum(it, "discount"))
			}
			keys := map[string]bool{}
			for k := range old {
				keys[k] = true
			}
			for k := range cur {
				keys[k] = true
			}
			var oldTotal, newTotal float64
			var lines []string
			for k := range keys {
				a, b := old[k], cur[k]
				switch {
				case a == nil:
					lines = append(lines, fmt.Sprintf("Tambah: %s %s x %s", b.name, trimNum(b.qty), formatRp(b.price)))
				case b == nil:
					lines = append(lines, fmt.Sprintf("Hapus: %s %s x %s", a.name, trimNum(a.qty), formatRp(a.price)))
				default:
					var d []string
					if math.Abs(a.qty-b.qty) > 0.0001 {
						d = append(d, "jumlah "+trimNum(a.qty)+" → "+trimNum(b.qty))
					}
					if math.Abs(a.price-b.price) > 0.005 {
						d = append(d, "harga "+formatRp(a.price)+" → "+formatRp(b.price))
					}
					if len(d) == 0 && math.Abs(a.total-b.total) > 0.5 {
						d = append(d, "nilai setelah potongan "+formatRp(a.total)+" → "+formatRp(b.total))
					}
					if len(d) > 0 {
						lines = append(lines, a.name+": "+strings.Join(d, ", "))
					}
				}
				if a != nil {
					oldTotal += a.total
				}
				if b != nil {
					newTotal += b.total
				}
			}
			sort.Strings(lines)
			out = append(out, lines...)
			if math.Abs(oldTotal-newTotal) > 0.5 {
				out = append([]string{"Nilai barang " + formatRp(oldTotal) + " → " + formatRp(newTotal)}, out...)
			}
		}
	}
	for _, f := range []struct{ key, col, label, kind string }{
		{"customer_id", "customer_id", "Pelanggan", "customers"}, {"supplier_id", "supplier_id", "Supplier", "suppliers"}, {"warehouse_id", "warehouse_id", "Gudang", "warehouses"},
		{"sales_rep_id", "sales_rep_id", "Sales", "sales_representatives"},
		{"invoice_date", "date", "Tanggal", "date"}, {"date", "date", "Tanggal", "date"}, {"due_date", "due_date", "Jatuh tempo", "date"},
		{"discount_percent", "discount_percent", "Potongan %", "num"}, {"nota_discount_percent", "nota_discount_percent", "Potongan nota %", "num"},
		{"tax_percent", "tax_percent", "PPN %", "num"}, {"shipping_fee", "shipping_fee", "Ongkos kirim", "num"}, {"paid_amount", "paid_amount", "Dibayar", "num"},
		{"pbf_invoice_no", "pbf_invoice_no", "No. faktur supplier", "text"}, {"tax_invoice_no", "tax_invoice_no", "No. faktur pajak", "text"}, {"notes", "notes", "Catatan", "text"},
	} {
		nv, ok := req[f.key]
		if _, has := row[f.col]; !ok || !has || nv == nil {
			continue
		}
		ov := row[f.col]
		switch f.kind {
		case "num":
			a, _ := ov.(float64)
			b, isNum := nv.(float64)
			if isNum && math.Abs(a-b) > 0.005 {
				out = append(out, f.label+": "+trimNum(a)+" → "+trimNum(b))
			}
		case "date":
			if a, b := localDay(ov), localDay(nv); b != "" && a != b {
				out = append(out, f.label+": "+a+" → "+b)
			}
		case "text":
			if a, b := strings.TrimSpace(rowStr(row, f.col)), strings.TrimSpace(fmt.Sprint(nv)); a != b {
				out = append(out, f.label+": "+truncRunes(dashIf(a), 60)+" → "+truncRunes(dashIf(b), 60))
			}
		default:
			if a, b := rowStr(row, f.col), fmt.Sprint(nv); b != "" && a != b {
				names := [2]string{"-", "-"}
				for i, v := range []string{a, b} {
					if u, err := uuid.Parse(v); err == nil {
						database.DB.Raw("SELECT name FROM "+f.kind+" WHERE id = ?", u).Scan(&names[i])
					}
				}
				out = append(out, f.label+": "+names[0]+" → "+names[1])
			}
		}
	}
	if len(out) == 0 {
		return "Barang, harga, dan nilai tidak berubah"
	}
	return joinChanges(out)
}

func dashIf(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func localDay(v interface{}) string {
	s, _ := v.(string)
	for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999", "2006-01-02"} {
		if t, err := time.Parse(f, s); err == nil {
			if f == time.RFC3339Nano {
				t = t.Local()
			}
			return t.Format("02-01-2006")
		}
	}
	return ""
}

func joinChanges(out []string) string {
	for i := range out {
		out[i] = strings.Join(strings.Fields(out[i]), " ")
	}
	if len(out) > 12 {
		out = append(out[:12:12], fmt.Sprintf("... dan %d perubahan lain", len(out)-12))
	}
	return strings.Join(out, "\n")
}

func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// waSafe menetralkan tanda format WhatsApp pada teks yang diisi petugas, supaya tidak bisa membuat
// bagian pesan tampak tebal, miring, atau berupa kode yang menyerupai blok kode otorisasi.
func waSafe(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("*", "", "_", " ", "~", "-", "`", "'").Replace(s)), " ")
}

func approvalText(ap models.ApprovalRequest, who, code string) string {
	ap.Action, ap.DocNo, ap.Party, ap.Reason = waSafe(ap.Action), waSafe(ap.DocNo), waSafe(ap.Party), waSafe(ap.Reason)
	who = waSafe(who)
	ap.Changes = strings.Join(func() []string {
		ls := strings.Split(ap.Changes, "\n")
		for i := range ls {
			ls[i] = waSafe(ls[i])
		}
		return ls
	}(), "\n")
	var b strings.Builder
	b.WriteString("Halo Bapak/Ibu Owner,\nPetugas mengajukan permohonan otorisasi:\n\n")
	fmt.Fprintf(&b, "📋 *Aksi*: %s\n🧾 *No. Transaksi*: %s\n🏥 *Pihak*: %s\n💰 *Nilai Transaksi*: %s\n", ap.Action, ap.DocNo, ap.Party, formatRp(ap.Amount))
	if ap.Changes != "" {
		b.WriteString("🔄 *Perubahan*:\n- " + strings.ReplaceAll(ap.Changes, "\n", "\n- ") + "\n")
	}
	fmt.Fprintf(&b, "📝 *Alasan*: %s\n👤 *Petugas Pemohon*: %s\n⏰ *Waktu*: %s\n\n", ap.Reason, who, ap.CreatedAt.Format("02/01/06, 15.04 WIB"))
	fmt.Fprintf(&b, "🔐 *KODE OTORISASI (6 DIGIT)*:\n👉 *%s* 👈\n_(Berlaku 10 menit · 1x penggunaan)_\n\n", code)
	b.WriteString("⚠️ *PENTING*:\nJika Anda menyetujui, berikan 6 digit kode di atas kepada petugas. Jangan berikan kode ini jika Anda menolak.")
	return b.String()
}

// sendApprovalCode mengirim ke semua nomor owner sekaligus, paling lama 12 detik.
func sendApprovalCode(ap models.ApprovalRequest, who, code string, to []waRecipient) (int, string) {
	if len(to) == 0 {
		return 0, "Nomor WhatsApp owner belum diisi"
	}
	if !services.WhatsApp.Connected() {
		return 0, services.ErrWaNotConnected.Error()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	text := approvalText(ap, who, code)
	var wg sync.WaitGroup
	var mu sync.Mutex
	sent, errs := 0, []string{}
	for _, r := range to {
		wg.Add(1)
		go func(r waRecipient) {
			defer wg.Done()
			// Teks biasa saja: pesan dengan tombol salin diterima server WhatsApp, tetapi tidak sampai ke HP
			_, err := services.WhatsApp.SendText(ctx, r.Phone, text)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				log.Printf("[Persetujuan] WA ke %s gagal: %v", r.Name, err)
				errs = append(errs, r.Name+": "+err.Error())
				return
			}
			sent++
		}(r)
	}
	wg.Wait()
	return sent, strings.Join(errs, "; ")
}

// ownerIDs: SuperAdmin & Owner yang aktif.
func ownerIDs(except uuid.UUID) []uuid.UUID {
	var ids []uuid.UUID
	database.DB.Raw(`SELECT DISTINCT u.id FROM users u LEFT JOIN user_roles ur ON ur.user_id = u.id LEFT JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
		WHERE u.deleted_at IS NULL AND u.is_active = true AND (u.is_owner = true OR r.name = ?) AND u.id <> ?`, superAdminRole, except).Scan(&ids)
	return ids
}

func notifyOwners(actor uuid.UUID, event, title, body string) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[Persetujuan] notifikasi panic: %v", r)
			}
		}()
		services.Realtime.SendToUsersWeb(ownerIDs(actor), map[string]string{
			"type": "fulfillment_web", "event": event, "level": "warning", "sale_id": uuid.NewString(),
			"title": title, "body": body, "at": time.Now().Format(time.RFC3339), "href": approvalPage,
		})
	}()
}

// ===== Halaman owner =====

// RequireOwner: hanya Owner / SuperAdmin.
func RequireOwner() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !isSuperOrOwner(c) {
			utils.SendError(c, http.StatusForbidden, "Menu ini hanya untuk Owner / SuperAdmin", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}

// GET /approvals — daftar permohonan; kode hanya ditampilkan selama masih menunggu.
func ListApprovals(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	database.DB.Model(&models.ApprovalRequest{}).Where("status = ? AND expires_at < ?", apWaiting, time.Now()).Update("status", apExpired)
	type row struct {
		models.ApprovalRequest
		Requester string `json:"requester"`
		Code      string `json:"code"`
	}
	var rows []row
	database.DB.Table("approval_requests a").Select("a.*, u.full_name AS requester").Joins("JOIN users u ON u.id = a.requested_by").
		Where("a.company_id = ? AND a.deleted_at IS NULL", companyID).Order("a.created_at DESC").Limit(100).Scan(&rows)
	for i := range rows {
		if rows[i].Status == apWaiting {
			rows[i].Code, _ = utils.DecryptSecret(rows[i].CodeEnc, config.AppConfig.TOTPKey)
		}
	}
	utils.SendSuccess(c, "Permohonan persetujuan", rows)
}

// POST /approvals/:id/reject
func RejectApproval(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	by := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	r := database.DB.Model(&models.ApprovalRequest{}).Where("id = ? AND company_id = ? AND status = ?", id, companyID, apWaiting).
		Updates(map[string]interface{}{"status": apRejected, "decided_at": time.Now(), "decided_by": by, "code_enc": ""})
	if r.Error != nil || r.RowsAffected == 0 {
		utils.SendError(c, http.StatusConflict, "Permohonan sudah tidak menunggu", nil)
		return
	}
	utils.SendSuccess(c, "Permohonan ditolak. Kodenya tidak berlaku lagi.", nil)
}
