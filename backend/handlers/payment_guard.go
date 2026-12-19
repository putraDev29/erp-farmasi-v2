package handlers

import (
	"errors"
	"fmt"
	"net/http"

	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Dokumen yang bisa dibayar lewat Bayar Hutang / Bayar Piutang.
type payDoc struct{ table, party, noCol, label, partyLabel string }

var (
	payDocSale     = payDoc{"sales", "customer_id", "invoice_no", "Faktur penjualan", "pelanggan"}
	payDocSO       = payDoc{"sales_orders", "customer_id", "order_no", "Pesanan penjualan", "pelanggan"}
	payDocPurchase = payDoc{"purchases", "supplier_id", "invoice_no", "Faktur pembelian", "supplier"}
	payDocPO       = payDoc{"purchase_orders", "supplier_id", "order_no", "Pesanan pembelian (PO)", "supplier"}
)

// checkPayment mengunci dokumen lalu menolak bayar + potongan yang melebihi sisa tagihannya saat ini.
// Penguncian membuat dua pembayaran bersamaan untuk faktur yang sama diperiksa bergantian.
// Dipanggil setelah potongan retur, jadi sisa yang dipakai sudah dikurangi retur.
func checkPayment(tx *gorm.DB, d payDoc, companyID, partyID, id uuid.UUID, paid, discount float64) error {
	if paid < 0 || discount < 0 {
		return docErr("Jumlah bayar dan potongan tidak boleh minus")
	}
	var row struct {
		No, Status      string
		PartyID         uuid.UUID
		RemainingAmount float64
	}
	res := tx.Raw("SELECT "+d.noCol+" AS no, COALESCE(status, '') AS status, "+d.party+" AS party_id, remaining_amount FROM "+d.table+
		" WHERE id = ? AND company_id = ? AND deleted_at IS NULL FOR UPDATE", id, companyID).Scan(&row)
	switch {
	case res.Error != nil:
		return res.Error
	case res.RowsAffected == 0:
		return docErr(d.label + " tidak ditemukan")
	case row.PartyID != partyID:
		return docErr(fmt.Sprintf("%s %s bukan milik %s yang dipilih", d.label, row.No, d.partyLabel))
	case row.Status == "CANCELLED":
		return docErr(fmt.Sprintf("%s %s sudah dibatalkan", d.label, row.No))
	case paid+discount <= 0:
		return nil
	case row.RemainingAmount <= 0.009:
		return docErr(fmt.Sprintf("%s %s sudah lunas. Muat ulang halaman untuk melihat sisa tagihan terbaru", d.label, row.No))
	case round2(paid+discount-row.RemainingAmount) > 0.01:
		return docErr(fmt.Sprintf("Pembayaran %s Rp %s melebihi sisa tagihan Rp %s. Muat ulang halaman untuk melihat sisa terbaru",
			row.No, importNum(round2(paid+discount)), importNum(row.RemainingAmount)))
	}
	return nil
}

// payRejected membatalkan transaksi dan mengirim pesan bila checkPayment menolak.
func payRejected(c *gin.Context, tx *gorm.DB, err error) bool {
	if err == nil {
		return false
	}
	tx.Rollback()
	var de docErr
	if errors.As(err, &de) {
		utils.SendError(c, http.StatusBadRequest, de.Error(), nil)
	} else {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa sisa tagihan", err.Error())
	}
	return true
}
