package handlers

import (
	"fmt"
	"math"
	"strings"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Peringatan saat isi satuan atau satuan terkecil sebuah item diubah padahal item itu sudah punya stok atau mutasi.
// Stok tersimpan dalam satuan terkecil, jadi angka stok & nota yang sudah tercatat tidak ikut berubah; yang berubah adalah
// konversi penjualan Box berikutnya, tampilan stok dalam Box, harga satuan besar, dan stok ditahan nota yang belum selesai.
// Perubahan baru diteruskan bila klien mengirim header X-Confirm-Unit-Change: true setelah pengguna menyetujui peringatannya.

const confirmUnitChangeHeader = "X-Confirm-Unit-Change"

// unitChangeWarning mengembalikan teks peringatan, atau "" bila tidak ada perubahan satuan / item belum punya stok maupun mutasi.
func unitChangeWarning(tx *gorm.DB, existing *models.Product, payload *models.Product) string {
	var changes []string
	names := map[uuid.UUID]string{}
	unitName := func(id uuid.UUID) string {
		if n, ok := names[id]; ok {
			return n
		}
		var n string
		tx.Raw("SELECT name FROM units WHERE id = ?", id).Scan(&n)
		names[id] = n
		return n
	}

	sameBase := (existing.BaseUnitID == nil && payload.BaseUnitID == nil) ||
		(existing.BaseUnitID != nil && payload.BaseUnitID != nil && *existing.BaseUnitID == *payload.BaseUnitID)
	if !sameBase && existing.BaseUnitID != nil {
		to := "(kosong)"
		if payload.BaseUnitID != nil {
			to = unitName(*payload.BaseUnitID)
		}
		changes = append(changes, fmt.Sprintf("satuan terkecil %s menjadi %s", unitName(*existing.BaseUnitID), to))
	}

	if payload.Conversions != nil {
		var old []models.UnitConversion
		tx.Where("product_id = ? AND deleted_at IS NULL", existing.ID).Find(&old)
		now := map[uuid.UUID]float64{}
		for _, c := range payload.Conversions {
			now[c.FromUnitID] = c.Multiplier
		}
		for _, o := range old {
			m, ok := now[o.FromUnitID]
			switch {
			case !ok:
				changes = append(changes, fmt.Sprintf("satuan %s (isi %s) dihapus", unitName(o.FromUnitID), ffQty(o.Multiplier)))
			case math.Abs(m-o.Multiplier) > 0.000001:
				changes = append(changes, fmt.Sprintf("isi %s dari %s menjadi %s", unitName(o.FromUnitID), ffQty(o.Multiplier), ffQty(m)))
			}
		}
	}
	if len(changes) == 0 {
		return ""
	}

	var stock float64
	var moves int64
	tx.Raw("SELECT COALESCE(SUM(qty), 0) FROM stock_balances WHERE product_id = ? AND deleted_at IS NULL", existing.ID).Scan(&stock)
	tx.Raw("SELECT COUNT(*) FROM stock_movements WHERE product_id = ?", existing.ID).Scan(&moves)
	if math.Abs(stock) < qtyEps && moves == 0 {
		return ""
	}
	return fmt.Sprintf("Satuan item ini diubah: %s.\n\nItem sudah punya stok %s (satuan terkecil) dan %d mutasi stok. Stok dan nota yang sudah tercatat TIDAK berubah, tetapi perubahan ini memengaruhi: penjualan Box berikutnya, tampilan stok dalam Box, harga satuan besar, dan stok ditahan nota yang belum selesai. Stok lama dan baru yang isinya berbeda tidak bisa dibedakan; untuk kemasan beda isi sebaiknya buat item baru.\n\nLanjutkan menyimpan?",
		strings.Join(changes, "; "), ffQty(stock), moves)
}
