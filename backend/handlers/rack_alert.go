package handlers

// Peringatan stok rak untuk Purchasing & Admin: rak eceran sudah ≤ batas isi ulang tetapi tidak ada dus utuh yang
// bisa dibuka (stok perlu dipesan). Dibuat / ditutup otomatis oleh services.EvaluateRack. Di sini: notifikasi,
// daftar untuk halaman web, dan penutupan tugas yang sudah tidak berlaku.

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// isUserPurchasingAdmin: peran yang menerima & boleh melihat peringatan stok rak.
func isUserPurchasingAdmin(c *gin.Context) bool {
	for _, r := range getUserRoles(c) {
		u := strings.ToUpper(r)
		if strings.Contains(u, "PURCHASING") || strings.Contains(u, "ADMIN") {
			return true
		}
	}
	return false
}

func rackAlertRecipients(companyID uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, kw := range []string{"PURCHASING", "ADMIN"} {
		for _, id := range usersWithRole(companyID, kw) {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// pushRackAlerts: notifikasi "rak menipis, tidak ada dus" ke Purchasing & Admin (web + WebSocket + Firebase). Sekali per peringatan.
func pushRackAlerts(ids []uuid.UUID) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[RackAlert] panic notifikasi: %v", r)
		}
	}()
	var fresh []struct {
		ID                       uuid.UUID
		CompanyID                uuid.UUID
		Product, Unit, Warehouse string
		RackQty, TotalQty        float64
	}
	database.DB.Raw(`UPDATE rack_stock_alerts a SET notified_at = NOW()
		FROM products p, warehouses w
		WHERE a.id IN ? AND a.notified_at IS NULL AND a.status = 'BUKA' AND a.deleted_at IS NULL AND p.id = a.product_id AND w.id = a.warehouse_id
		RETURNING a.id, a.company_id, p.name AS product, COALESCE((SELECT name FROM units WHERE id = a.unit_id), '') AS unit,
			w.name AS warehouse, a.rack_qty, a.total_qty`, ids).Scan(&fresh)
	for _, a := range fresh {
		recipients := rackAlertRecipients(a.CompanyID)
		if len(recipients) == 0 {
			continue
		}
		title := "Stok menipis, tidak ada dus: " + a.Product
		body := fmt.Sprintf("%s • sisa rak eceran %g %s dan tidak ada dus utuh untuk dibuka. Perlu dipesan.", a.Warehouse, a.RackQty, a.Unit)
		services.Realtime.SendToUsers(recipients, map[string]string{
			"type": "fulfillment_web", "kind": "rack", "href": "/inventory/rack-tasks?tab=alerts", "event": "rack_stock_low", "level": "warning",
			"sale_id": a.ID.String(), "invoice_no": a.Product, "title": title, "body": body, "at": time.Now().Format(time.RFC3339),
		})
		// Firebase: sampai ke HP walau aplikasi tertutup (token terdaftar saat login di HP). Tanpa kredensial, FCM nonaktif dan
		// notifikasi tetap lewat WebSocket / lonceng web.
		var tokens []string
		database.DB.Model(&models.DeviceToken{}).Where("user_id IN ?", recipients).Pluck("token", &tokens)
		if len(tokens) > 0 {
			data := map[string]string{"type": "fulfillment", "event": "rack_stock_low", "stage": "RACK", "sale_id": a.ID.String(), "title": title, "body": body}
			if invalid := services.FCM.Send(tokens, services.PushMessage{Title: title, Body: body, Tag: a.ID.String(), Data: data}); len(invalid) > 0 {
				database.DB.Unscoped().Where("token IN ?", invalid).Delete(&models.DeviceToken{})
			}
		}
	}
}

// pushRackCancelled: tugas ditutup sistem → HP gudang memuat ulang daftar (tugas hilang), dan petugas yang sedang
// mengerjakannya diberi tahu alasannya.
func pushRackCancelled(ids []uuid.UUID) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[RackTask] panic notifikasi batal: %v", r)
		}
	}()
	var rows []struct {
		ID         uuid.UUID
		CompanyID  uuid.UUID
		ClaimedBy  *uuid.UUID
		Product    string
		CancelNote string
	}
	database.DB.Raw(`SELECT t.id, t.company_id, t.claimed_by, p.name AS product, t.cancel_note FROM rack_tasks t
		JOIN products p ON p.id = t.product_id WHERE t.id IN ?`, ids).Scan(&rows)
	for _, t := range rows {
		to := usersWithRole(t.CompanyID, "GUDANG")
		if len(to) == 0 {
			continue
		}
		services.Realtime.SendToUsers(to, map[string]string{
			"type": "fulfillment", "event": "rack_cancelled", "stage": "RACK", "sale_id": t.ID.String(), "silent": "1",
			"title": "Tugas rak dibatalkan: " + t.Product, "body": t.CancelNote,
		})
	}
}

// GET /rack-tasks/alerts — peringatan stok rak yang masih terbuka (Purchasing & Admin).
func ListRackAlerts(c *gin.Context) {
	if !isUserPurchasingAdmin(c) {
		utils.SendError(c, http.StatusForbidden, "Hanya Purchasing dan Admin yang dapat melihat peringatan ini", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	var rows []map[string]interface{}
	err := database.DB.Raw(`SELECT a.id, a.created_at, a.rack_qty, a.total_qty, p.id AS product_id, p.code AS product_code, p.name AS product_name,
			w.name AS warehouse_name, COALESCE(u.name, '') AS unit
		FROM rack_stock_alerts a
		JOIN products p ON p.id = a.product_id JOIN warehouses w ON w.id = a.warehouse_id LEFT JOIN units u ON u.id = a.unit_id
		WHERE a.company_id = ? AND a.status = 'BUKA' AND a.deleted_at IS NULL AND a.warehouse_id IN (?)
		ORDER BY a.created_at ASC`, companyID, viewWarehouseIDs(c)).Scan(&rows).Error
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca peringatan stok rak", err.Error())
		return
	}
	utils.SendSuccess(c, "Peringatan stok rak", rows)
}
