package handlers

import (
	"fmt"
	"net/http"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// StartReceivePurchase: petugas gudang menekan "Periksa & Terima". Faktur langsung berstatus Verifikasi Gudang dan
// terkunci (tidak bisa diedit/dihapus) sampai gudang menekan Verifikasi. Persetujuan Admin baru boleh setelah itu.
func (h *PurchaseHandler) StartReceivePurchase(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	if !isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Pemeriksaan fisik barang hanya dapat dilakukan oleh Petugas Gudang.", nil)
		return
	}
	tx := database.DB.Begin()
	var p models.Purchase
	if err := tx.Raw("SELECT * FROM purchases WHERE id = ? AND company_id = ? AND deleted_at IS NULL FOR UPDATE", c.Param("id"), companyID).Scan(&p).Error; err != nil || p.ID == uuid.Nil {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Faktur pembelian tidak ditemukan", nil)
		return
	}
	if p.IsVerified || p.VerificationStatus == "APPROVED" || p.VerificationStatus == "SELESAI" || p.Status == "POSTED" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Faktur pembelian sudah disetujui Admin.", nil)
		return
	}
	if p.VerificationStatus == "REJECTED" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Faktur pembelian sedang berstatus ditolak Admin. Admin harus memperbaiki data sebelum pemeriksaan ulang.", nil)
		return
	}
	// Sudah dimulai (oleh siapa pun di gudang) atau sudah selesai diverifikasi: tidak mengubah apa-apa.
	if p.VerificationStatus == "VERIFIKASI_GUDANG" {
		tx.Rollback()
		utils.SendSuccess(c, "Faktur sudah dalam Verifikasi Gudang", gin.H{"id": p.ID, "verification_status": p.VerificationStatus, "warehouse_verified_at": p.WarehouseVerifiedAt})
		return
	}
	now := time.Now()
	if err := tx.Model(&models.Purchase{}).Where("id = ?", p.ID).Updates(map[string]interface{}{
		"verification_status":   "VERIFIKASI_GUDANG",
		"warehouse_started_at":  now,
		"warehouse_started_by":  userID,
		"warehouse_verified_at": nil,
		"warehouse_verified_by": nil,
		"updated_by":            userID,
	}).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memulai pemeriksaan gudang", err.Error())
		return
	}
	tx.Create(&models.AuditLog{
		CompanyID: companyID, UserID: userID, Category: "TRANSAKSI", Action: "MULAI PERIKSA GUDANG", Entity: "PEMBELIAN",
		EntityID: p.ID.String(), DocNo: p.InvoiceNo, Status: "Sukses", IPAddress: c.ClientIP(), CreatedAt: now,
		Description: fmt.Sprintf("Gudang mulai memeriksa & menerima Faktur %s. Data dikunci sampai gudang menekan Verifikasi.", p.InvoiceNo),
	})
	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Pemeriksaan gudang dimulai", gin.H{"id": p.ID, "verification_status": "VERIFIKASI_GUDANG", "warehouse_verified_at": nil})
}
