package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type bodyLogWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer
}

func (w bodyLogWriter) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

// auditRes: data yang dikelola satu kelompok endpoint. table & doc dipakai untuk membaca nomor dokumen dan
// isi data sebelum / sesudah diubah (kosong = tidak ada satu baris data yang jelas).
type auditRes struct{ prefix, category, entity, label, table, doc string }

// Urutan penting: yang spesifik di atas, yang pertama cocok dipakai.
var auditResources = []auditRes{
	// Penjualan
	{"/sales/orders", "TRANSAKSI", "PESANAN PENJUALAN", "Pesanan Penjualan", "sales_orders", "order_no"},
	{"/customer-app/orders", "TRANSAKSI", "PESANAN PENJUALAN", "Pesanan Pelanggan (aplikasi)", "sales_orders", "order_no"},
	{"/sales/returns", "TRANSAKSI", "RETUR PENJUALAN", "Retur Penjualan", "sales_returns", "return_no"},
	{"/sales/payments", "AKUNTANSI", "PELUNASAN PIUTANG", "Pembayaran Piutang", "customer_payments", "payment_no"},
	{"/sales/bg-checks", "AKUNTANSI", "PELUNASAN PIUTANG", "Status BG/Cek Piutang", "customer_payments", "payment_no"},
	{"/sales/commissions/bg-checks", "AKUNTANSI", "INSENTIF SALES", "Status BG/Cek Insentif Sales", "sales_commission_payments", "payment_no"},
	{"/sales/commissions", "AKUNTANSI", "INSENTIF SALES", "Pembayaran Insentif Sales", "sales_commission_payments", "payment_no"},
	{"/sales/deliveries", "TRANSAKSI", "PENGIRIMAN", "Data Pengiriman", "sales_deliveries", "delivery_no"},
	{"/sales/points", "MASTER", "POINT PELANGGAN", "Point Pelanggan", "", ""},
	{"/sales-incentive", "AKUNTANSI", "INSENTIF SALES", "Insentif Sales", "", ""},
	{"/sales-reps", "MASTER", "SALES", "Data Sales", "sales_representatives", "code"},
	{"/fulfillment/settings", "SISTEM", "PENGATURAN", "Pengaturan Picking", "", ""},
	{"/fulfillment", "TRANSAKSI", "PICKING & CEK NOTA", "Picking & Cek Nota", "sales", "invoice_no"},
	{"/sales", "TRANSAKSI", "PENJUALAN", "Penjualan", "sales", "invoice_no"},
	// Pembelian
	{"/purchases/orders", "TRANSAKSI", "PESANAN PEMBELIAN", "Pesanan Pembelian", "purchase_orders", "order_no"},
	{"/purchases/returns", "TRANSAKSI", "RETUR PEMBELIAN", "Retur Pembelian", "purchase_returns", "return_no"},
	{"/purchases/payments", "AKUNTANSI", "PELUNASAN HUTANG", "Pembayaran Hutang", "supplier_payments", "payment_no"},
	{"/purchases/bg-checks", "AKUNTANSI", "PELUNASAN HUTANG", "Status BG/Cek Hutang", "supplier_payments", "payment_no"},
	{"/purchases/coretax", "AKUNTANSI", "PAJAK MASUKAN", "Pajak Masukan Coretax", "coretax_input_invoices", "tax_invoice_no"},
	{"/purchases", "TRANSAKSI", "PEMBELIAN", "Pembelian", "purchases", "invoice_no"},
	// Persediaan & produksi
	{"/stock-app/opname", "TRANSAKSI", "STOK OPNAME", "Stok Opname (HP)", "stock_opnames", "opname_no"},
	{"/stock-app/barcode", "MASTER", "BARCODE OBAT", "Barcode Obat (HP)", "", ""},
	{"/inventory/quarantine", "TRANSAKSI", "KARANTINA STOK", "Karantina Stok", "", ""},
	{"/inventory/cost-corrections", "TRANSAKSI", "KOREKSI NILAI", "Koreksi Nilai Persediaan", "cost_corrections", "doc_no"},
	{"/inventory/fix-balances", "TRANSAKSI", "PERBAIKAN SALDO", "Pelengkapan Kartu Stok", "", ""},
	{"/inventory/opname", "TRANSAKSI", "STOK OPNAME", "Stok Opname", "stock_opnames", "opname_no"},
	{"/inventory/transfer-orders", "TRANSAKSI", "PESANAN TRANSFER", "Pesanan Transfer Stok", "item_transfer_orders", "order_no"},
	{"/inventory/transfers", "TRANSAKSI", "TRANSFER STOK", "Transfer Stok", "warehouse_transfers", "transfer_no"},
	{"/inventory/item-entries", "TRANSAKSI", "ITEM MASUK", "Item Masuk", "item_entries", "doc_no"},
	{"/inventory/item-exits", "TRANSAKSI", "ITEM KELUAR", "Item Keluar", "item_exits", "doc_no"},
	{"/inventory/initial-stock", "TRANSAKSI", "STOK AWAL", "Stok Awal", "product_batches", "doc_no"},
	{"/inventory/expired-drugs", "TRANSAKSI", "BATCH & ED", "Batch / Tanggal Kedaluwarsa", "product_batches", "batch_number"},
	{"/inventory/destructions", "TRANSAKSI", "PEMUSNAHAN OBAT", "Pemusnahan Obat", "drug_destructions", "doc_no"},
	{"/inventory/temperature-logs", "TRANSAKSI", "SUHU RUANG", "Catatan Suhu", "", ""},
	{"/inventory", "TRANSAKSI", "PERSEDIAAN", "Persediaan", "", ""},
	{"/assembly/boms", "MASTER", "FORMULA RAKITAN", "Formula Rakitan", "bill_of_materials", "code"},
	{"/assembly/orders", "TRANSAKSI", "RAKITAN", "Pesanan Rakitan", "assembly_orders", "order_no"},
	{"/assembly/processes", "TRANSAKSI", "RAKITAN", "Proses Rakitan", "assembly_processes", "process_no"},
	{"/assembly/finished", "TRANSAKSI", "RAKITAN", "Hasil Rakitan", "assembly_finisheds", "finished_no"},
	{"/prescriptions", "TRANSAKSI", "RESEP", "Resep", "prescriptions", "prescription_no"},
	{"/cashier-shifts", "TRANSAKSI", "SHIFT KASIR", "Shift Kasir", "cashier_shifts", "shift_no"},
	// Akuntansi
	{"/accounting/accounts", "AKUNTANSI", "AKUN PERKIRAAN", "Akun Perkiraan", "accounts", "code"},
	{"/accounting/journals", "AKUNTANSI", "JURNAL", "Jurnal", "journals", "doc_no"},
	{"/accounting/cash-transactions", "AKUNTANSI", "KAS", "Transaksi Kas", "cash_transactions", "trx_no"},
	{"/accounting/deposits", "AKUNTANSI", "DEPOSIT", "Deposit", "deposit_records", "doc_no"},
	{"/accounting/fixed-assets", "AKUNTANSI", "ASET TETAP", "Aset Tetap", "fixed_assets", "name"},
	{"/accounting/assets/depreciate/runs", "AKUNTANSI", "PENYUSUTAN ASET", "Penyusutan Aset", "asset_depreciation_runs", "doc_no"},
	{"/accounting/assets/depreciate", "AKUNTANSI", "PENYUSUTAN ASET", "Proses Penyusutan Aset", "", ""},
	{"/accounting/assets", "AKUNTANSI", "ASET TETAP", "Grup Aset", "asset_groups", "code"},
	{"/accounting/account-settings", "AKUNTANSI", "PENGATURAN AKUNTANSI", "Pengaturan Akun", "", ""},
	{"/accounting/audit-notes", "AKUNTANSI", "CATATAN AUDIT", "Catatan Audit", "audit_notes", "doc_no"},
	{"/accounting/initial-balances", "AKUNTANSI", "SALDO AWAL", "Saldo Awal", "initial_balance_entries", "invoice_no"},
	{"/accounting/yearly-closing/reopen", "AKUNTANSI", "TUTUP BUKU", "Pembukaan Kembali Tahun Buku", "", ""},
	{"/accounting/yearly-closing", "AKUNTANSI", "TUTUP BUKU", "Tutup Buku Tahunan", "", ""},
	{"/accounting", "AKUNTANSI", "AKUNTANSI", "Akuntansi", "", ""},
	// Master
	{"/products", "MASTER", "ITEM OBAT", "Item", "products", "code"},
	{"/sub-categories", "MASTER", "SUB KATEGORI", "Sub Kategori", "sub_categories", "code"},
	{"/categories", "MASTER", "KATEGORI", "Kategori", "categories", "code"},
	{"/brands", "MASTER", "MEREK", "Merek", "brands", "code"},
	{"/units", "MASTER", "SATUAN", "Satuan", "units", "code"},
	{"/suppliers", "MASTER", "SUPPLIER", "Supplier", "suppliers", "code"},
	{"/customers", "MASTER", "PELANGGAN", "Pelanggan", "customers", "code"},
	{"/customer-groups", "MASTER", "KELOMPOK PELANGGAN", "Kelompok Pelanggan", "customer_groups", "code"},
	{"/customer-point", "MASTER", "POINT PELANGGAN", "Point Pelanggan", "", ""},
	{"/sub-territories", "MASTER", "SUB WILAYAH", "Sub Wilayah", "sub_territories", "code"},
	{"/territories", "MASTER", "WILAYAH", "Wilayah", "territories", "code"},
	{"/periodic-discounts", "MASTER", "DISKON PERIODE", "Diskon Periode", "periodic_discounts", "code"},
	{"/discounts", "MASTER", "DISKON PERIODE", "Diskon Periode", "periodic_discounts", "code"},
	{"/tebus-murah-promotions", "MASTER", "PROMO", "Promo Tebus Murah", "tebus_murah_promotions", "code"},
	{"/promotions/tebus-murah", "MASTER", "PROMO", "Promo Tebus Murah", "tebus_murah_promotions", "code"},
	{"/periodic-promotions", "MASTER", "PROMO", "Promo Periode", "periodic_promotions", "code"},
	{"/promotions", "MASTER", "PROMO", "Promo Periode", "periodic_promotions", "code"},
	{"/banks", "MASTER", "BANK", "Bank", "banks", "code"},
	{"/variants", "MASTER", "VARIAN", "Varian", "variants", "code"},
	{"/e-moneys", "MASTER", "E-MONEY", "E-Money", "e_moneys", "code"},
	{"/sp-types", "MASTER", "JENIS SP", "Jenis SP", "sp_types", "code"},
	{"/shipping-fees", "MASTER", "ONGKOS KIRIM", "Ongkos Kirim", "", ""},
	{"/warehouses", "MASTER", "GUDANG", "Gudang", "warehouses", "code"},
	{"/documents", "MASTER", "DOKUMEN", "Dokumen", "", ""},
	// Sistem
	{"/users", "SISTEM", "DAFTAR USER", "User", "users", "username"},
	{"/roles", "SISTEM", "HAK AKSES", "Kelompok Akses User", "roles", "name"},
	{"/companies", "SISTEM", "UNIT USAHA", "Unit Usaha", "companies", "name"},
	{"/branches", "SISTEM", "CABANG", "Cabang", "branches", "name"},
	{"/approvals", "SISTEM", "PERSETUJUAN", "Permohonan Persetujuan", "approval_requests", "doc_no"},
	{"/whatsapp", "SISTEM", "WHATSAPP", "Pengaturan Persetujuan & WhatsApp", "", ""},
	{"/settings/import", "MASTER", "IMPOR DATA", "Master", "", ""},
	{"/settings", "SISTEM", "PENGATURAN", "Pengaturan", "", ""},
}

// Aksi lanjutan /:id/<aksi> → nama aksi & keterangan.
var auditVerbs = map[string][2]string{
	"approve": {"APPROVAL", "Setujui"}, "admin-approve": {"APPROVAL", "Setujui"}, "approval": {"APPROVAL", "Persetujuan"},
	"reject": {"TOLAK", "Tolak"}, "admin-reject": {"TOLAK", "Tolak"}, "reject-item": {"TOLAK", "Tolak item"},
	"verify": {"VERIFIKASI", "Verifikasi"}, "verify-warehouse": {"VERIFIKASI", "Verifikasi gudang"}, "warehouse-verify": {"VERIFIKASI", "Verifikasi gudang"},
	"ship": {"KIRIM", "Kirim"}, "send": {"KIRIM", "Kirim"}, "receive": {"TERIMA", "Penerimaan barang"}, "print": {"CETAK", "Cetak"},
	"cancel-items": {"BATAL", "Batalkan item"}, "cancel-remaining": {"BATAL", "Batalkan sisa"}, "cancel": {"BATAL", "Batalkan"},
	"process": {"PROSES", "Proses"}, "finalize": {"PROSES", "Selesaikan"}, "settle": {"PROSES", "Selesaikan pembayaran"}, "pay": {"BAYAR", "Bayar"},
	"claim": {"AMBIL TUGAS", "Ambil tugas"}, "release": {"LEPAS TUGAS", "Lepas tugas"}, "assign": {"TUGASKAN", "Tugaskan picker"},
	"handover": {"SERAH PENGIRIMAN", "Serah ke Pengiriman"}, "finish": {"SELESAI", "Selesai tahap"}, "revise": {"UPDATE", "Ubah jumlah"},
	"active": {"UPDATE", "Ubah status aktif"}, "permissions": {"UPDATE", "Ubah hak akses"}, "tax-invoice": {"UPDATE", "Ubah nomor faktur pajak"},
	"count": {"HITUNG", "Hitung"}, "void": {"BATAL", "Batalkan hitungan"}, "recount": {"HITUNG ULANG", "Hitung ulang baris"},
	"reopen": {"UPDATE", "Buka kembali"}, "close": {"PROSES", "Tutup"}, "convert-to-invoice": {"PROSES", "Jadikan faktur"},
}

// Kolom yang tidak ikut dicatat pada rincian perubahan (rahasia atau berubah otomatis).
var auditSkipCol = regexp.MustCompile(`(?i)password_hash|code_enc|body_hash|secret|totp|token|^(updated_at|updated_by|deleted_at|created_at)$`)

// auditSnapshot: isi satu baris data (tanpa kolom rahasia) dan nomor dokumennya.
func auditSnapshot(r *auditRes, id string) (map[string]interface{}, string) {
	if r == nil || r.table == "" {
		return nil, ""
	}
	if _, err := uuid.Parse(id); err != nil {
		return nil, ""
	}
	var raw string
	database.DB.Raw("SELECT to_jsonb(t)::text FROM "+r.table+" t WHERE id = ?", id).Scan(&raw)
	row := map[string]interface{}{}
	if raw == "" || json.Unmarshal([]byte(raw), &row) != nil {
		return nil, ""
	}
	doc, _ := row[r.doc].(string)
	for k := range row {
		if auditSkipCol.MatchString(k) {
			delete(row, k)
		}
	}
	return row, doc
}

// auditDiff: hanya kolom yang berubah, sebagai JSON {kolom: nilai}.
func auditDiff(before, after map[string]interface{}) (string, string) {
	oldV, newV := map[string]interface{}{}, map[string]interface{}{}
	for k, v := range after {
		if !reflect.DeepEqual(before[k], v) {
			oldV[k], newV[k] = before[k], v
		}
	}
	if len(newV) == 0 {
		return "", ""
	}
	a, _ := json.Marshal(oldV)
	b, _ := json.Marshal(newV)
	return string(a), string(b)
}

// auditSkip: bukan aktivitas yang perlu dicatat di sini.
// Login, authenticator, dan logout dicatat sendiri oleh handler; scan per barang ada di jejak picking.
func auditSkip(path string) bool {
	return path == "/health" || strings.HasPrefix(path, "/uploads") || strings.HasPrefix(path, "/auth/") || strings.HasPrefix(path, "/security/") ||
		strings.HasPrefix(path, "/devices/") || strings.HasPrefix(path, "/fulfillment/print-jobs/") || strings.HasSuffix(path, "/scan") || strings.HasSuffix(path, "/parse") || strings.HasSuffix(path, "/resolve")
}

func auditResourceFor(path string) *auditRes {
	for i := range auditResources {
		if strings.HasPrefix(path, auditResources[i].prefix) {
			return &auditResources[i]
		}
	}
	return nil
}

// auditAction: nama aksi & keterangan dari metode dan pola rute (mis. /sales/orders/:id/approve).
func auditAction(method, route, label string) (string, string) {
	if i := strings.LastIndex(route, "/:"); i >= 0 && method != http.MethodDelete {
		if rest := strings.SplitN(route[i+2:], "/", 2); len(rest) == 2 {
			if v, ok := auditVerbs[rest[1]]; ok {
				return v[0], v[1] + " " + label
			}
			return "PROSES", label + ": " + strings.ReplaceAll(rest[1], "-", " ")
		}
	}
	switch method {
	case http.MethodPost:
		return "INSERT", "Tambah " + label
	case http.MethodDelete:
		return "DELETE", "Hapus " + label
	}
	return "UPDATE", "Ubah " + label
}

func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// ActivityLoggerMiddleware mencatat semua perubahan data (POST, PUT, PATCH, DELETE) ke audit_logs:
// siapa, kapan, dokumen mana, dan untuk ubah / hapus juga isi data sebelum & sesudahnya.
// Yang tidak diketahui ditulis "-", tidak diisi perkiraan.
func ActivityLoggerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		method := c.Request.Method
		path := strings.TrimPrefix(c.Request.URL.Path, "/api/v1")
		if (method != "POST" && method != "PUT" && method != "DELETE" && method != "PATCH") || auditSkip(path) {
			c.Next()
			return
		}

		started := time.Now()
		res, id := auditResourceFor(path), c.Param("id")
		before, docNo := auditSnapshot(res, id)

		blw := &bodyLogWriter{body: bytes.NewBufferString(""), ResponseWriter: c.Writer}
		c.Writer = blw
		c.Next()

		if logged, ok := c.Get("audit_logged"); ok && logged.(bool) {
			return
		}
		// Tanpa login tidak ada pelaku yang bisa dicatat (permintaan sudah ditolak AuthMiddleware)
		uv, _ := c.Get("user_id")
		userID, _ := uv.(uuid.UUID)
		cv, _ := c.Get("company_id")
		companyID, _ := cv.(uuid.UUID)
		if userID == uuid.Nil {
			return
		}

		ok := c.Writer.Status() < 400
		// Kirim, bukti kirim, ambil barang, dan batal kirim sudah dicatat handler per faktur
		if ok && strings.HasPrefix(path, "/fulfillment/ship") && method == http.MethodPost {
			return
		}

		var resp struct {
			Message string          `json:"message"`
			Data    json.RawMessage `json:"data"`
		}
		_ = json.Unmarshal(blw.body.Bytes(), &resp)
		if docNo == "" {
			docNo = c.GetString("audit_doc_no")
		}
		newID := id
		if ok {
			data := map[string]interface{}{}
			_ = json.Unmarshal(resp.Data, &data)
			if newID == "" {
				newID, _ = data["id"].(string)
			}
			keys := []string{"invoice_no", "order_no", "return_no", "payment_no", "transaction_no", "trx_no", "transfer_no", "doc_no", "code", "username", "name"}
			if res != nil && res.doc != "" {
				keys = append([]string{res.doc}, keys...)
			}
			for _, k := range keys {
				if docNo != "" {
					break
				}
				docNo, _ = data[k].(string)
			}
		}
		if docNo == "" {
			docNo = "-"
		}

		category, entity, label := "SISTEM", "LAINNYA", path
		if res != nil {
			category, entity, label = res.category, res.entity, res.label
		}
		action, desc := auditAction(method, c.FullPath(), label)
		if note := c.GetString("audit_note"); note != "" { // rincian yang hanya diketahui handler (jumlah, batch, barcode)
			desc += ": " + cutRunes(note, 300)
		}
		if strings.Contains(path, "import") {
			category, action, desc = "IMPOR", "IMPORT", "Impor data "+label
		}
		status := "Sukses"
		var oldV, newV string
		if !ok {
			status = "Gagal"
			if resp.Message != "" {
				desc += " ditolak: " + resp.Message
			}
		} else if before != nil {
			if method == http.MethodDelete {
				b, _ := json.Marshal(before)
				oldV = string(b)
			} else {
				after, _ := auditSnapshot(res, id)
				oldV, newV = auditDiff(before, after)
			}
		}

		// Handler yang sudah mencatat sendiri dokumen ini: cukup lengkapi rincian perubahannya
		if ok && id != "" {
			var own models.AuditLog
			if database.DB.Where("user_id = ? AND entity_id = ? AND created_at >= ?", userID, id, started).
				Order("created_at DESC").Limit(1).Find(&own).RowsAffected > 0 {
				if own.OldValues == "" && own.NewValues == "" && (oldV != "" || newV != "") {
					database.DB.Model(&own).Updates(map[string]interface{}{"old_values": oldV, "new_values": newV})
				}
				return
			}
		}

		entry := models.AuditLog{
			CompanyID: companyID, UserID: userID, Category: category, Action: action, Entity: entity, EntityID: cutRunes(newID, 100),
			DocNo: cutRunes(docNo, 100), Description: desc, Status: status, OldValues: oldV, NewValues: newV,
			IPAddress: utils.GetClientIP(c), UserAgent: cutRunes(c.Request.UserAgent(), 255),
			ComputerName: cutRunes(utils.GetComputerName(c), 100), CreatedAt: time.Now(),
		}
		go database.DB.Create(&entry)
	}
}
