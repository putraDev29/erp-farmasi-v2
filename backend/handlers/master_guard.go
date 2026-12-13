package handlers

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm/clause"
)

// =====================================================================
// Proteksi data master:
//  1. Kode unik per perusahaan (tidak boleh dobel, tidak peka huruf besar/kecil)
//  2. Data yang masih dipakai transaksi / master lain tidak boleh dihapus
//  3. Ubah & hapus selalu dibatasi ke perusahaan user (company_id)
// =====================================================================

// refCheck adalah satu tempat pemakaian data master: tabel + kolom relasi + label untuk pesan.
type refCheck struct {
	Table  string
	Column string
	Label  string
}

var (
	softDeleteTablesOnce sync.Once
	softDeleteTables     map[string]bool
)

// tableHasDeletedAt memberi tahu apakah tabel punya kolom deleted_at (soft delete),
// supaya baris yang sudah dihapus tidak ikut dihitung sebagai "masih dipakai".
func tableHasDeletedAt(table string) bool {
	softDeleteTablesOnce.Do(func() {
		var tables []string
		database.DB.Raw(`SELECT table_name FROM information_schema.columns
			WHERE table_schema = current_schema() AND column_name = 'deleted_at'`).Scan(&tables)
		softDeleteTables = make(map[string]bool, len(tables))
		for _, t := range tables {
			softDeleteTables[t] = true
		}
	})
	return softDeleteTables[table]
}

// findUsages menghitung pemakaian id pada setiap refCheck dan mengembalikan ringkasan
// seperti "12 transaksi penjualan". Label yang sama digabung jumlahnya.
func findUsages(id uuid.UUID, refs []refCheck) []string {
	counts := map[string]int64{}
	var order []string
	for _, r := range refs {
		q := fmt.Sprintf("SELECT COUNT(*) FROM %q WHERE %q = ?", r.Table, r.Column)
		if tableHasDeletedAt(r.Table) {
			q += " AND deleted_at IS NULL"
		}
		var n int64
		if err := database.DB.Raw(q, id).Scan(&n).Error; err != nil || n == 0 {
			continue
		}
		if _, ok := counts[r.Label]; !ok {
			order = append(order, r.Label)
		}
		counts[r.Label] += n
	}
	usages := make([]string, 0, len(order))
	for _, label := range order {
		usages = append(usages, fmt.Sprintf("%d %s", counts[label], label))
	}
	return usages
}

// codeTaken mengecek apakah kode sudah dipakai record lain milik perusahaan yang sama.
func codeTaken(model interface{}, companyID uuid.UUID, column, value string, excludeID uuid.UUID) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	var n int64
	q := database.DB.Model(model).
		Where("company_id = ?", companyID).
		Where(fmt.Sprintf("LOWER(TRIM(%s)) = LOWER(?)", column), value)
	if excludeID != uuid.Nil {
		q = q.Where("id <> ?", excludeID)
	}
	q.Count(&n)
	return n > 0
}

// rejectDuplicateCode mengirim 409 bila kode sudah dipakai. Mengembalikan true bila request ditolak.
func rejectDuplicateCode(c *gin.Context, model interface{}, companyID uuid.UUID, code string, excludeID uuid.UUID, label string) bool {
	if codeTaken(model, companyID, "code", code, excludeID) {
		utils.SendError(c, http.StatusConflict,
			fmt.Sprintf("Kode %s \"%s\" sudah digunakan. Gunakan kode lain.", label, strings.TrimSpace(code)), "duplicate code")
		return true
	}
	return false
}

// rejectDuplicateBarcode mengirim 409 bila barcode sudah dipakai item lain.
func rejectDuplicateBarcode(c *gin.Context, companyID uuid.UUID, barcode string, excludeID uuid.UUID) bool {
	if codeTaken(&models.Product{}, companyID, "barcode", barcode, excludeID) {
		utils.SendError(c, http.StatusConflict,
			fmt.Sprintf("Barcode \"%s\" sudah digunakan item lain.", strings.TrimSpace(barcode)), "duplicate barcode")
		return true
	}
	return false
}

// nextAutoCode membuat kode otomatis berformat (mis. "KAT-%03d") yang belum dipakai.
func nextAutoCode(model interface{}, companyID uuid.UUID, format string) string {
	var count int64
	database.DB.Model(model).Where("company_id = ?", companyID).Count(&count)
	for i := count + 1; ; i++ {
		code := fmt.Sprintf(format, i)
		if !codeTaken(model, companyID, "code", code, uuid.Nil) {
			return code
		}
	}
}

// isAutoCode: kode kosong atau "auto" berarti minta dibuatkan otomatis.
func isAutoCode(code string) bool {
	code = strings.TrimSpace(code)
	return code == "" || strings.EqualFold(code, "auto")
}

// updateMasterRecord: ubah satu record master milik perusahaan user.
// ID, company_id dan created_at tidak bisa diubah dari request; relasi (preload) tidak ikut disimpan.
// codeLabel != "" berarti record punya kolom Code yang wajib diisi & unik.
func updateMasterRecord[T any](c *gin.Context, label, codeLabel string) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var rec T
	if err := database.DB.Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&rec).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, label+" tidak ditemukan", err.Error())
		return
	}

	v := reflect.ValueOf(&rec).Elem()
	idField := v.FieldByName("ID")
	createdField := v.FieldByName("CreatedAt")
	origID := idField.Interface()
	var origCreated interface{}
	if createdField.IsValid() {
		origCreated = createdField.Interface()
	}
	origCode := ""
	if codeLabel != "" {
		origCode = v.FieldByName("Code").String()
	}

	if err := c.ShouldBindJSON(&rec); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data "+strings.ToLower(label)+" tidak valid", err.Error())
		return
	}

	idField.Set(reflect.ValueOf(origID))
	v.FieldByName("CompanyID").Set(reflect.ValueOf(companyID))
	if createdField.IsValid() {
		createdField.Set(reflect.ValueOf(origCreated))
	}

	if codeLabel != "" {
		codeField := v.FieldByName("Code")
		code := strings.TrimSpace(codeField.String())
		if code == "" {
			code = origCode // kode dikosongkan saat edit: pertahankan kode lama
		}
		codeField.SetString(code)
		if rejectDuplicateCode(c, new(T), companyID, code, origID.(uuid.UUID), codeLabel) {
			return
		}
	}

	if err := database.DB.Omit(clause.Associations).Save(&rec).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui "+strings.ToLower(label), err.Error())
		return
	}
	utils.SendSuccess(c, label+" berhasil diperbarui", rec)
}

// deleteMasterRecord: hapus satu record master milik perusahaan user, ditolak bila masih dipakai.
func deleteMasterRecord[T any](c *gin.Context, label string, refs []refCheck) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}
	var rec T
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&rec).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, label+" tidak ditemukan", err.Error())
		return
	}
	if rejectIfInUse(c, id, label, refs) {
		return
	}
	if err := database.DB.Delete(&rec).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus "+strings.ToLower(label), err.Error())
		return
	}
	utils.SendSuccess(c, label+" berhasil dihapus", nil)
}

// rejectIfInUse mengirim 409 bila data masih dipakai. Mengembalikan true bila request ditolak.
func rejectIfInUse(c *gin.Context, id uuid.UUID, label string, refs []refCheck) bool {
	if len(refs) == 0 {
		return false
	}
	usages := findUsages(id, refs)
	if len(usages) == 0 {
		return false
	}
	utils.SendError(c, http.StatusConflict,
		fmt.Sprintf("%s tidak dapat dihapus karena masih digunakan di: %s. Nonaktifkan saja bila tidak dipakai lagi.",
			label, strings.Join(usages, ", ")),
		"in use")
	return true
}

// ---------------------------------------------------------------------
// Daftar pemakaian tiap data master
// ---------------------------------------------------------------------

var (
	categoryRefs = []refCheck{
		{"products", "category_id", "item"},
		{"sub_categories", "category_id", "sub jenis"},
	}
	subCategoryRefs = []refCheck{
		{"products", "sub_category_id", "item"},
	}
	brandRefs = []refCheck{
		{"products", "brand_id", "item"},
	}
	unitRefs = []refCheck{
		{"products", "base_unit_id", "item (satuan dasar)"},
		{"unit_conversions", "from_unit_id", "konversi satuan item"},
		{"unit_conversions", "to_unit_id", "konversi satuan item"},
		{"product_prices", "unit_id", "harga jual item"},
		{"purchase_order_items", "unit_id", "transaksi"},
		{"purchase_items", "unit_id", "transaksi"},
		{"purchase_return_items", "unit_id", "transaksi"},
		{"sales_order_items", "unit_id", "transaksi"},
		{"sale_items", "unit_id", "transaksi"},
		{"sales_return_items", "unit_id", "transaksi"},
		{"item_entry_items", "unit_id", "transaksi"},
		{"item_exit_items", "unit_id", "transaksi"},
		{"item_transfer_order_items", "unit_id", "transaksi"},
		{"warehouse_transfer_items", "unit_id", "transaksi"},
		{"initial_stock_entries", "unit_id", "transaksi"},
		{"bill_of_materials", "unit_id", "formula perakitan"},
		{"bom_items", "unit_id", "formula perakitan"},
		{"assembly_orders", "unit_id", "transaksi"},
		{"assembly_order_items", "unit_id", "transaksi"},
	}
	supplierRefs = []refCheck{
		{"products", "supplier_id", "item"},
		{"purchase_orders", "supplier_id", "pesanan pembelian"},
		{"purchases", "supplier_id", "faktur pembelian"},
		{"purchase_returns", "supplier_id", "retur pembelian"},
		{"supplier_payments", "supplier_id", "pembayaran hutang"},
		{"deposit_records", "supplier_id", "deposit"},
		{"initial_balance_entries", "supplier_id", "saldo awal hutang"},
		{"product_batches", "supplier_id", "batch stok"},
	}
	customerRefs = []refCheck{
		{"sales_orders", "customer_id", "pesanan penjualan"},
		{"sales", "customer_id", "faktur penjualan"},
		{"sales_returns", "customer_id", "retur penjualan"},
		{"customer_payments", "customer_id", "pembayaran piutang"},
		{"deposit_records", "customer_id", "deposit"},
		{"initial_balance_entries", "customer_id", "saldo awal piutang"},
		{"assembly_orders", "customer_id", "pesanan perakitan"},
		{"customer_point_adjustments", "customer_id", "saldo/tutup point"},
	}
	salesRepRefs = []refCheck{
		{"sales_orders", "sales_rep_id", "pesanan penjualan"},
		{"sales", "sales_rep_id", "faktur penjualan"},
		{"sales_returns", "sales_rep_id", "retur penjualan"},
		{"sales_commission_payments", "sales_rep_id", "pembayaran insentif"},
		{"sales_representatives", "parent_id", "bawahan (sales di bawahnya)"},
		{"customers", "sales_rep_id", "pelanggan"},
		{"incentive_lines", "sales_rep_id", "rincian insentif"},
	}
	customerGroupRefs = []refCheck{
		{"customers", "customer_group_id", "pelanggan"},
		{"product_prices", "customer_group_id", "harga jual item"},
		{"item_discounts", "customer_group_id", "diskon item"},
	}
	territoryRefs = []refCheck{
		{"customers", "territory_id", "pelanggan"},
		{"sub_territories", "territory_id", "sub wilayah"},
		{"sales_representatives", "territory_id", "sales"},
	}
	bankRefs = []refCheck{
		{"payment_methods", "bank_id", "metode pembayaran"},
		{"sale_payments", "bank_id", "pembayaran penjualan"},
		{"customer_payments", "bank_id", "pembayaran piutang"},
		{"supplier_payments", "bank_id", "pembayaran hutang"},
		{"giro_checks", "bank_id", "giro/cek"},
	}
	// Tabel turunan item (harga, konversi, gambar, diskon) ikut terhapus bersama item,
	// jadi yang dicek hanya transaksi & stok.
	productRefs = []refCheck{
		{"stock_movements", "product_id", "mutasi stok"},
		{"product_batches", "product_id", "batch stok"},
		{"purchase_order_items", "product_id", "pesanan pembelian"},
		{"purchase_items", "product_id", "faktur pembelian"},
		{"purchase_return_items", "product_id", "retur pembelian"},
		{"sales_order_items", "product_id", "pesanan penjualan"},
		{"sale_items", "product_id", "faktur penjualan"},
		{"sales_return_items", "product_id", "retur penjualan"},
		{"item_entry_items", "product_id", "barang masuk"},
		{"item_exit_items", "product_id", "barang keluar"},
		{"item_transfer_order_items", "product_id", "pesanan transfer"},
		{"warehouse_transfer_items", "product_id", "transfer gudang"},
		{"stock_opname_items", "product_id", "stok opname"},
		{"initial_stock_entries", "product_id", "saldo awal stok"},
		{"bill_of_materials", "product_id", "formula perakitan"},
		{"bom_items", "product_id", "formula perakitan"},
		{"assembly_orders", "product_id", "perakitan"},
		{"assembly_order_items", "product_id", "perakitan"},
		{"assembly_processes", "product_id", "perakitan"},
		{"assembly_finisheds", "product_id", "perakitan"},
	}
	warehouseRefs = []refCheck{
		{"stock_movements", "warehouse_id", "mutasi stok"},
		{"product_batches", "warehouse_id", "batch stok"},
		{"purchase_orders", "warehouse_id", "pesanan pembelian"},
		{"purchases", "warehouse_id", "faktur pembelian"},
		{"purchase_returns", "warehouse_id", "retur pembelian"},
		{"sales_orders", "warehouse_id", "pesanan penjualan"},
		{"sales", "warehouse_id", "faktur penjualan"},
		{"sales_returns", "warehouse_id", "retur penjualan"},
		{"item_entries", "warehouse_id", "barang masuk"},
		{"item_exits", "warehouse_id", "barang keluar"},
		{"item_transfer_orders", "from_warehouse_id", "pesanan transfer"},
		{"item_transfer_orders", "to_warehouse_id", "pesanan transfer"},
		{"warehouse_transfers", "from_warehouse_id", "transfer gudang"},
		{"warehouse_transfers", "to_warehouse_id", "transfer gudang"},
		{"stock_opnames", "warehouse_id", "stok opname"},
		{"initial_stock_entries", "warehouse_id", "saldo awal stok"},
		{"assembly_orders", "warehouse_id", "perakitan"},
		{"assembly_processes", "warehouse_id", "perakitan"},
		{"assembly_finisheds", "warehouse_id", "perakitan"},
		{"products", "share_warehouse_id", "item (gudang stok)"},
	}
)
