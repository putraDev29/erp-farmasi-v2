package handlers

import (
	"time"

	"github.com/google/uuid"

	"farmasi/backend/models"
)

// adminApproveItem adalah satu baris hasil pemeriksaan fisik pada persetujuan admin retur penjualan.
type adminApproveItem struct {
	ID          uuid.UUID  `json:"id"`
	Condition   string     `json:"condition"`
	BatchNumber string     `json:"batch_number"`
	ExpiredDate *time.Time `json:"expired_date"`
	AcceptedQty float64    `json:"accepted_qty"`
	RejectedQty float64    `json:"rejected_qty"`
}

// fillApproveItems melengkapi daftar item persetujuan: item retur yang tidak disebut di permintaan
// dianggap diterima penuh dengan kondisi/batch yang tercatat saat retur dibuat. Tanpa ini, permintaan
// tanpa item menandai retur SELESAI dan "sudah di-restock" padahal tidak ada stok yang masuk.
func fillApproveItems(items []models.SalesReturnItem, given []adminApproveItem) []adminApproveItem {
	out := make([]adminApproveItem, 0, len(items))
	out = append(out, given...)
	seen := make(map[uuid.UUID]bool, len(given))
	for _, g := range given {
		seen[g.ID] = true
	}
	for _, it := range items {
		if seen[it.ID] {
			continue
		}
		out = append(out, adminApproveItem{
			ID:          it.ID,
			Condition:   it.Condition,
			BatchNumber: it.BatchNumber,
			ExpiredDate: it.ExpiredDate,
			AcceptedQty: it.Qty,
		})
	}
	return out
}
