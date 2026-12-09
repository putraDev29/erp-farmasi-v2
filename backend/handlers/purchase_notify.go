package handlers

import (
	"fmt"
	"log"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"

	"github.com/google/uuid"
)

type purchaseNotifInfo struct {
	CompanyID    uuid.UUID
	InvoiceNo    string
	SupplierName string
	ItemCount    int
	VerifierName string
}

func loadPurchaseNotif(id uuid.UUID) purchaseNotifInfo {
	var p purchaseNotifInfo
	database.DB.Raw(`SELECT p.company_id, p.invoice_no, COALESCE(s.name, '') AS supplier_name,
			(SELECT COUNT(*) FROM purchase_items pi WHERE pi.purchase_id = p.id AND pi.deleted_at IS NULL) AS item_count,
			COALESCE(u.full_name, u.username, '') AS verifier_name
		FROM purchases p LEFT JOIN suppliers s ON s.id = p.supplier_id LEFT JOIN users u ON u.id = p.warehouse_verified_by
		WHERE p.id = ?`, id).Scan(&p)
	return p
}

// pushPurchaseToGudang: faktur pembelian masuk tahap Penerimaan / Verifikasi Gudang → notif ke HP petugas gudang.
func pushPurchaseToGudang(purchaseID uuid.UUID) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[Notif pembelian] panic: %v", r)
			}
		}()
		p := loadPurchaseNotif(purchaseID)
		if p.InvoiceNo == "" {
			return
		}
		recipients := usersWithRole(p.CompanyID, "GUDANG")
		if len(recipients) == 0 {
			return
		}
		title := "Barang masuk: verifikasi faktur " + p.InvoiceNo
		body := fmt.Sprintf("%s • %d item. Terima & verifikasi fisik barang di menu Terima PO.", p.SupplierName, p.ItemCount)
		data := map[string]string{
			"type": "fulfillment", "event": "purchase_receive", "stage": "PURCHASE", "sale_id": purchaseID.String(),
			"invoice_no": p.InvoiceNo, "status": "MENUNGGU_PENERIMAAN", "title": title, "body": body, "by": "",
		}
		services.Realtime.SendToUsers(recipients, data)
		var tokens []string
		database.DB.Model(&models.DeviceToken{}).Where("user_id IN ?", recipients).Pluck("token", &tokens)
		if len(tokens) == 0 {
			return
		}
		if invalid := services.FCM.Send(tokens, services.PushMessage{Title: title, Body: body, Tag: purchaseID.String(), Data: data}); len(invalid) > 0 {
			database.DB.Unscoped().Where("token IN ?", invalid).Delete(&models.DeviceToken{})
		}
	}()
}

// pushPurchasesOfPO: semua faktur MENUNGGU_PENERIMAAN yang baru dibuat dari PO ini.
func pushPurchasesOfPO(poID uuid.UUID) {
	var ids []uuid.UUID
	database.DB.Raw(`SELECT id FROM purchases WHERE purchase_order_id = ? AND verification_status = 'MENUNGGU_PENERIMAAN'
		AND deleted_at IS NULL AND created_at > ?`, poID, time.Now().Add(-2*time.Minute)).Scan(&ids)
	for _, id := range ids {
		pushPurchaseToGudang(id)
	}
}

// pushPurchaseWeb: kabar ke web ERP (Admin) — verifikasi gudang selesai, dsb. Modal Alur Pembelian ikut memuat ulang.
func pushPurchaseWeb(purchaseID uuid.UUID, event string) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[Notif web pembelian] panic: %v", r)
			}
		}()
		p := loadPurchaseNotif(purchaseID)
		if p.InvoiceNo == "" {
			return
		}
		var level, title, body string
		switch event {
		case "purchase_verified":
			level, title = "success", "Verifikasi gudang selesai"
			body = fmt.Sprintf("%s • %s • %d item diterima & diverifikasi %s. Menunggu persetujuan Admin.", p.InvoiceNo, p.SupplierName, p.ItemCount, p.VerifierName)
		default:
			return
		}
		services.Realtime.SendToCompanyWeb(p.CompanyID, map[string]string{
			"type": "fulfillment_web", "kind": "purchase", "href": "/purchasing/invoices", "event": event, "level": level,
			"sale_id": purchaseID.String(), "invoice_no": p.InvoiceNo, "title": title, "body": body, "at": time.Now().Format(time.RFC3339),
		})
	}()
}
