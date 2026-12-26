package handlers

import (
	"fmt"

	"farmasi/backend/database"
	"farmasi/backend/models"

	"github.com/google/uuid"
)

type salesReturnLine struct {
	ProductID       uuid.UUID
	UnitID          uuid.UUID
	Qty             float64
	UnitPrice       float64
	DiscountPercent float64
}

// validateSalesReturnItems memeriksa baris retur penjualan di server, bukan hanya di form:
// jumlah > 0, harga tidak minus, diskon 0-100%, dan bila berasal dari faktur, jumlah retur
// tidak boleh melebihi sisa yang belum diretur pada faktur itu. Pesan kosong = lolos.
func validateSalesReturnItems(companyID uuid.UUID, saleID *uuid.UUID, customerID uuid.UUID, lines []salesReturnLine) string {
	for i, l := range lines {
		switch {
		case l.Qty <= 0:
			return fmt.Sprintf("Jumlah retur baris %d harus lebih dari 0", i+1)
		case l.UnitPrice < 0:
			return fmt.Sprintf("Harga retur baris %d tidak boleh minus", i+1)
		case l.DiscountPercent < 0 || l.DiscountPercent > 100:
			return fmt.Sprintf("Diskon retur baris %d harus antara 0 dan 100 persen", i+1)
		}
	}
	if saleID == nil || *saleID == uuid.Nil {
		return ""
	}
	var sale models.Sale
	if err := database.DB.Preload("Items").Where("id = ? AND company_id = ?", *saleID, companyID).First(&sale).Error; err != nil {
		return "Faktur penjualan asal tidak ditemukan"
	}
	if sale.CustomerID != customerID {
		return "Pelanggan retur tidak sama dengan pelanggan pada faktur asal"
	}
	type key struct{ product, unit uuid.UUID }
	sold := map[key]float64{}
	for _, it := range sale.Items {
		sold[key{it.ProductID, it.UnitID}] += it.Qty
	}
	asked := map[key]float64{}
	for _, l := range lines {
		asked[key{l.ProductID, l.UnitID}] += l.Qty
	}
	for k, q := range asked {
		s, ok := sold[k]
		if !ok {
			return "Obat atau satuan pada retur tidak ada di faktur asal"
		}
		var prior float64
		database.DB.Model(&models.SalesReturnItem{}).
			Joins("JOIN sales_returns ON sales_returns.id = sales_return_items.sales_return_id").
			Where("sales_returns.company_id = ? AND sales_returns.sale_id = ? AND sales_return_items.product_id = ? AND sales_return_items.unit_id = ? AND sales_returns.status NOT IN ('CANCELLED', 'DITOLAK') AND sales_returns.deleted_at IS NULL",
				companyID, sale.ID, k.product, k.unit).
			Select("COALESCE(SUM(sales_return_items.qty), 0)").Scan(&prior)
		if q > s-prior+0.0001 {
			return fmt.Sprintf("Jumlah retur (%.2f) melebihi sisa yang bisa diretur pada faktur %s (%.2f)", q, sale.InvoiceNo, s-prior)
		}
	}
	return ""
}
