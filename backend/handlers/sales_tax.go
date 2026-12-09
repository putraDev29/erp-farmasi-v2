package handlers

// salesTax menghitung PPN penjualan dari nilai setelah potongan.
// Exclude: PPN ditambahkan ke total. Include: harga sudah termasuk PPN, jadi PPN hanya dipisahkan dan addOn = 0.
// Total transaksi = afterDiscount + addOn + ongkir.
func salesTax(afterDiscount, percent float64, include bool) (tax, addOn float64) {
	if include {
		return afterDiscount * percent / (100 + percent), 0
	}
	tax = afterDiscount * percent / 100
	return tax, tax
}
