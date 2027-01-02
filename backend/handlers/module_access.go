package handlers

import (
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"farmasi/backend/database"

	"github.com/gin-gonic/gin"
)

// Kunci API per modul: setiap endpoint dipetakan ke modul di Pengaturan > Kelompok Akses User.
//   GET            → hak Buka
//   POST (koleksi) → hak Tambah
//   POST aksi /:id/…, PUT, PATCH → hak Ubah
//   DELETE         → hak Hapus
// Modul yang di Kelompok Akses tidak punya kolom Tambah/Ubah/Hapus cukup memakai hak Buka.
// SuperAdmin & Owner bebas; akun pelanggan sudah dibatasi CustomerOnlyRoutes.

type apiRule struct {
	pat   string   // pola path tanpa /api/v1; "*" = parameter (:id)
	read  []string // modul untuk GET (salah satu cukup); nil + any=false → pakai write
	write []string // modul untuk POST/PUT/PATCH/DELETE (salah satu cukup)
	act   string   // paksa jenis hak: open/create/edit/delete
	roles []string // peran lapangan yang selalu boleh (alur gudang/sopir/checker di aplikasi HP)
	any   bool     // cukup login (data pilihan/lookup, atau dibatasi di handler)
	anyR  bool     // GET cukup login, tulis tetap dicek
}

func m(mods ...string) []string { return mods }

var fieldRoles = m("Gudang", "Checker", "Sopir", "Picker")

// carrierRoles: pembawa barang di HP, termasuk Sales ("Dibawa Sales"). Handler membatasi ke antarannya sendiri.
var carrierRoles = append(m("Sales"), fieldRoles...)

var (
	readSales     = m("Penjualan", "Pesanan Penjualan", "Bayar Piutang", "Retur Jual", "Kasir", "Picking & Cek Nota", "Pengiriman", "Stasiun Cetak Faktur", "Data Pengiriman", "Faktur Pajak Keluaran", "Insentif Sales")
	readSO        = m("Pesanan Penjualan", "Penjualan", "Kasir", "Picking & Cek Nota", "Pengiriman", "Stasiun Cetak Faktur", "Data Pengiriman")
	readPurchase  = m("Pembelian", "Pesanan Pembelian", "Bayar Hutang", "Retur Beli", "Faktur Pajak Masukan", "Item Masuk", "History Harga Beli")
	readPO        = m("Pesanan Pembelian", "Pembelian", "Usulan Pembelian", "Item Masuk")
	readFulfill   = m("Picking & Cek Nota", "Pengiriman", "Stasiun Cetak Faktur", "Data Pengiriman", "Pesanan Penjualan", "Penjualan", ModMobileGudang, ModMobilePicking, ModMobileChecker)
	writeFulfill  = m("Picking & Cek Nota", "Pengiriman", "Stasiun Cetak Faktur", ModMobileGudang, ModMobilePicking, ModMobileChecker)
	cashModules   = m("Kas Masuk", "Kas Keluar", "Kas Transfer")
	depositModule = m("Deposit Supplier", "Deposit Pelanggan", "Deposit Saldo")
)

// Urutan penting: aturan pertama yang cocok yang dipakai (yang spesifik di atas).
var apiRules = []apiRule{
	// --- Umum / milik sendiri / dibatasi di handler ---
	{pat: "/auth", any: true},
	{pat: "/devices", any: true},
	{pat: "/dashboard", any: true},
	{pat: "/payment-methods", any: true},
	{pat: "/permissions", any: true},
	{pat: "/documents", any: true}, // hak dokumen PBF/CDOB dicek di handler dokumen
	{pat: "/sales-app", any: true}, // aplikasi Sales: data sales yang login
	{pat: "/customer-app", any: true},
	{pat: "/sales-incentive/me", any: true},
	{pat: "/security", any: true}, // sudah RequireRole SuperAdmin
	{pat: "/users", read: m("User Manajemen", "Sales"), write: m("User Manajemen")},
	{pat: "/roles", read: m("User Manajemen"), write: m("User Manajemen")},
	{pat: "/companies", anyR: true, write: m("Data Perusahaan")},
	{pat: "/branches", anyR: true, write: m("Unit Usaha & Cabang")},

	// --- Gudang / lapangan (aplikasi HP) ---
	{pat: "/fulfillment/me", any: true},
	{pat: "/fulfillment/my-deliveries", any: true},
	{pat: "/fulfillment/settings", anyR: true, write: writeFulfill, roles: fieldRoles},
	{pat: "/fulfillment/drivers", any: true},
	{pat: "/fulfillment/workers", any: true},
	{pat: "/fulfillment/ship/proof", write: append(m(ModMobileSopir, ModMobileSales, ModMobileGudang), writeFulfill...), act: "open", roles: carrierRoles},
	{pat: "/fulfillment/ship/cancel", write: append(m(ModMobileSopir, ModMobileSales, ModMobileGudang), writeFulfill...), act: "open", roles: carrierRoles},
	{pat: "/fulfillment/ship/location", write: append(m(ModMobileSopir, ModMobileSales, ModMobileGudang), writeFulfill...), act: "open", roles: carrierRoles},
	{pat: "/fulfillment", read: readFulfill, write: writeFulfill, act: "open", roles: fieldRoles},
	{pat: "/warehouse/returns", read: m("Retur Jual", "Retur Beli", ModMobileReturn, ModMobileGudang), roles: fieldRoles},

	// --- Master data: GET dipakai sebagai pilihan di banyak form → cukup login ---
	{pat: "/products/apply-margin-profit", write: m("Daftar Item"), act: "edit"},
	{pat: "/products/datasheet/export", read: m("Datasheet", "Daftar Item")},
	{pat: "/products/datasheet/import", write: m("Datasheet", "Daftar Item"), act: "edit"},
	{pat: "/products/export", read: m("Daftar Item")},
	{pat: "/products/unit-audit", read: m("Daftar Item")},
	{pat: "/products/margin-preview", read: m("Daftar Item")},
	{pat: "/products/weights", read: m("Daftar Item"), write: m("Daftar Item"), act: "edit"},
	{pat: "/products/barcode-import", write: m("Daftar Item", "Item Baru"), act: "create"},
	{pat: "/products/upload", write: m("Daftar Item", "Item Baru"), act: "open"},
	{pat: "/products/:id/selling-price", write: m("Daftar Item", "Item Baru", "Pesanan Pembelian", "Pembelian")},
	{pat: "/products", anyR: true, write: m("Daftar Item", "Item Baru")},
	{pat: "/categories", anyR: true, write: m("Jenis")},
	{pat: "/sub-categories", anyR: true, write: m("Jenis")},
	{pat: "/units", anyR: true, write: m("Satuan")},
	{pat: "/brands", anyR: true, write: m("Merek")},
	{pat: "/variants", anyR: true, write: m("Varian")},
	{pat: "/banks", anyR: true, write: m("Bank")},
	{pat: "/e-moneys", anyR: true, write: m("Emoney")},
	{pat: "/warehouses", anyR: true, write: m("Gudang")},
	{pat: "/suppliers", anyR: true, write: m("Supplier")},
	{pat: "/customers/*/verify", write: m("Pelanggan"), act: "edit"},
	{pat: "/customers", anyR: true, write: m("Pelanggan")},
	{pat: "/customer-groups", anyR: true, write: m("Grup Pelanggan")},
	{pat: "/sales-reps", anyR: true, write: m("Sales")},
	{pat: "/territories", anyR: true, write: m("Wilayah dan Sub Wilayah")},
	{pat: "/sub-territories", anyR: true, write: m("Wilayah dan Sub Wilayah")},
	{pat: "/sp-types", anyR: true, write: m("Jenis SP")},
	{pat: "/shipping-fees", anyR: true, write: m("Ongkir")},
	{pat: "/promotions/tebus-murah", anyR: true, write: m("Periode Tebus Murah (Total Belanja)")},
	{pat: "/tebus-murah-promotions", anyR: true, write: m("Periode Tebus Murah (Total Belanja)")},
	{pat: "/promotions", anyR: true, write: m("Periode Promosi")},
	{pat: "/periodic-promotions", anyR: true, write: m("Periode Promosi")},
	{pat: "/discounts", anyR: true, write: m("Diskon Periode")},
	{pat: "/periodic-discounts", anyR: true, write: m("Diskon Periode")},
	{pat: "/customer-point-settings", anyR: true, write: m("Point Pelanggan")},
	{pat: "/customer-points", read: m("Point Pelanggan", "Cek Point"), write: m("Point Pelanggan")},
	{pat: "/prescriptions/doctors", any: true},
	{pat: "/prescriptions/*/cancel", write: m("Resep Dokter"), act: "edit"},
	{pat: "/prescriptions", read: m("Resep Dokter", "Kasir"), write: m("Resep Dokter")},

	// --- Penjualan ---
	{pat: "/sales/promotions/active", any: true},
	{pat: "/sales/sellable-stock", any: true},
	{pat: "/sales/product-batches", any: true},
	{pat: "/sales/kasir-customer", any: true},
	{pat: "/sales/returnable-items", read: m("Retur Jual")},
	{pat: "/sales/price-history", read: m("History Harga Jual", "Penjualan", "Pesanan Penjualan", "Kasir")},
	{pat: "/sales/cash-drawer", read: m("Kas Laci", "Kasir"), write: m("Kas Laci", "Kasir"), act: "open"},
	{pat: "/sales/deliveries", read: m("Data Pengiriman", "Pengiriman"), write: m("Data Pengiriman", "Pengiriman"), act: "open"},
	{pat: "/sales/points/fix", write: m("Cek Point"), act: "open"},
	{pat: "/sales/points", read: m("Cek Point", "Point Pelanggan")},
	{pat: "/sales/payments/import", write: m("Bayar Piutang"), act: "create"},
	{pat: "/sales/payments", read: m("Bayar Piutang"), write: m("Bayar Piutang")},
	{pat: "/sales/bg-checks", read: m("Bayar Piutang"), write: m("Bayar Piutang"), act: "edit"},
	{pat: "/sales/commissions", read: m("Bayar Komisi Sales"), write: m("Bayar Komisi Sales")},
	{pat: "/sales/returns/*/verify-warehouse", write: m("Retur Jual", ModMobileReturn, ModMobileGudang), act: "edit", roles: fieldRoles},
	{pat: "/sales/returns/*/restock", write: m("Retur Jual", ModMobileReturn, ModMobileGudang), act: "edit", roles: fieldRoles},
	{pat: "/sales/returns", read: m("Retur Jual"), write: m("Retur Jual")},
	{pat: "/sales/orders/merge-candidates", read: readSO},
	{pat: "/sales/orders/*/ship", write: m("Pesanan Penjualan", "Pengiriman", "Picking & Cek Nota"), act: "edit", roles: fieldRoles},
	{pat: "/sales/orders/*/process", write: m("Pesanan Penjualan", "Pengiriman", "Picking & Cek Nota"), act: "edit", roles: fieldRoles},
	{pat: "/sales/orders/*/receive", write: m("Pesanan Penjualan", "Pengiriman"), act: "edit", roles: fieldRoles},
	{pat: "/sales/orders/*/print", read: readSO, write: readSO, act: "open"},
	{pat: "/sales/orders", read: readSO, write: m("Pesanan Penjualan")},
	{pat: "/sales/*/tax-invoice", read: m("Faktur Pajak Keluaran", "Penjualan"), write: m("Faktur Pajak Keluaran", "Penjualan"), act: "edit"},
	{pat: "/sales/*/ship", write: m("Penjualan", "Pengiriman"), act: "edit", roles: fieldRoles},
	{pat: "/sales/*/receive", write: m("Penjualan", "Pengiriman"), act: "edit", roles: fieldRoles},
	{pat: "/sales/*/print", read: readSales, write: readSales, act: "open"},
	{pat: "/sales/*/payment-history", read: readSales},
	{pat: "/sales/*/whatsapp", read: readSales, write: m("Penjualan"), act: "open"},
	{pat: "/sales", read: readSales, write: m("Penjualan", "Kasir")},
	{pat: "/cashier-shifts", read: m("Kasir", "Shift Kasir & Setoran"), write: m("Kasir", "Shift Kasir & Setoran"), act: "open"},
	{pat: "/sales-incentive", read: m("Insentif Sales"), write: m("Insentif Sales")},

	// --- Pembelian ---
	{pat: "/purchases/product-batches", any: true},
	{pat: "/purchases/cheapest-price", read: readPurchase},
	{pat: "/purchases/price-history", read: m("History Harga Beli", "Pembelian", "Pesanan Pembelian")},
	{pat: "/purchases/suggestions", read: m("Usulan Pembelian", "Pesanan Pembelian")},
	{pat: "/purchases/check-tax-invoice", read: m("Faktur Pajak Masukan", "Pembelian")},
	{pat: "/purchases/coretax", read: m("Faktur Pajak Masukan"), write: m("Faktur Pajak Masukan")},
	{pat: "/purchases/returnable-items", read: m("Retur Beli")},
	{pat: "/purchases/payments/import", write: m("Bayar Hutang"), act: "create"},
	{pat: "/purchases/payments", read: m("Bayar Hutang"), write: m("Bayar Hutang")},
	{pat: "/purchases/bg-checks", read: m("Bayar Hutang"), write: m("Bayar Hutang"), act: "edit"},
	{pat: "/purchases/returns/*/warehouse-verify", write: m("Retur Beli", ModMobileReturn, ModMobileGudang), act: "edit", roles: fieldRoles},
	{pat: "/purchases/returns", read: m("Retur Beli"), write: m("Retur Beli")},
	{pat: "/purchases/orders/*/receive", write: m("Pesanan Pembelian", "Pembelian", "Item Masuk", ModMobileReceivePO, ModMobileGudang), act: "edit", roles: fieldRoles},
	{pat: "/purchases/orders/*/whatsapp", read: readPO, write: m("Pesanan Pembelian"), act: "open"},
	{pat: "/purchases/orders", read: readPO, write: m("Pesanan Pembelian")},
	{pat: "/purchases/*/whatsapp", read: readPurchase, write: m("Pembelian"), act: "open"},
	{pat: "/purchases/*/receive", write: m("Pembelian", "Item Masuk", ModMobileReceivePO, ModMobileGudang), act: "edit", roles: fieldRoles},
	{pat: "/purchases/*/start-receive", write: m("Pembelian", "Item Masuk", ModMobileReceivePO, ModMobileGudang), act: "edit", roles: fieldRoles},
	{pat: "/purchases", read: readPurchase, write: m("Pembelian")},

	// --- Persediaan ---
	{pat: "/inventory/balances", any: true},
	{pat: "/inventory/expiry-labels", any: true},
	{pat: "/inventory/stock-card", read: m("Kartu Stok", "Daftar Item")},
	{pat: "/inventory/item-entries/*/verify", write: m("Item Masuk"), act: "edit", roles: fieldRoles},
	{pat: "/inventory/item-entries", read: m("Item Masuk"), write: m("Item Masuk")},
	{pat: "/inventory/item-exits", read: m("Item Keluar"), write: m("Item Keluar")},
	{pat: "/inventory/transfer-orders", read: m("Pesanan Transfer Item", "Transfer Item"), write: m("Pesanan Transfer Item")},
	{pat: "/inventory/transfers/*/receive", write: m("Transfer Item"), act: "edit"},
	{pat: "/inventory/transfers", read: m("Transfer Item"), write: m("Transfer Item")},
	{pat: "/inventory/initial-stock", read: m("Saldo Awal Item"), write: m("Saldo Awal Item")},
	{pat: "/stock-app", read: m("Daftar Item", "Stok Opname", ModMobileStockOpname, ModMobileVerifyBar, ModMobileGudang, ModMobileChecker), write: m("Daftar Item", "Stok Opname", ModMobileStockOpname, ModMobileVerifyBar, ModMobileGudang, ModMobileChecker), act: "open", roles: fieldRoles},
	{pat: "/rack-tasks", read: m("Daftar Item", "Stok Opname", ModMobileRackTask, ModMobileGudang), write: m("Daftar Item", "Stok Opname", ModMobileRackTask, ModMobileGudang), act: "open", roles: fieldRoles},
	{pat: "/rack-locations", anyR: true, write: m("Daftar Item")},
	{pat: "/inventory/opname/*/items/*/recount", write: m("Stok Opname"), act: "edit"},
	{pat: "/inventory/opname/*/approve", write: m("Persetujuan Stok Opname"), act: "edit"},
	{pat: "/inventory/opname/*/reject", write: m("Persetujuan Stok Opname"), act: "edit"},
	{pat: "/inventory/opname/*/submit", write: m("Stok Opname"), act: "edit"},
	{pat: "/inventory/opname/*/account", read: m("Stok Opname", "Persetujuan Stok Opname"), write: m("Stok Opname", "Persetujuan Stok Opname"), act: "edit"},
	{pat: "/inventory/opname/*/pas", write: m("Stok Opname"), act: "edit"},
	{pat: "/inventory/opname/*/import", write: m("Stok Opname"), act: "edit"},
	{pat: "/inventory/quarantine/release", write: m("Karantina Stok"), act: "edit"},
	{pat: "/inventory/quarantine", read: m("Karantina Stok"), write: m("Karantina Stok"), act: "create"},
	{pat: "/inventory/minimum-stock", read: m("Stok Minimum")},
	{pat: "/inventory/batches", read: m("Riwayat Serial", "Penelusuran Batch / Recall", "Karantina Stok")},
	{pat: "/inventory/cost-corrections", read: m("Koreksi Nilai Persediaan"), write: m("Koreksi Nilai Persediaan")},
	{pat: "/inventory/balance-check", read: m("Proses Perbaikan Saldo")},
	{pat: "/inventory/opname", read: m("Stok Opname", "Persetujuan Stok Opname"), write: m("Stok Opname")},
	{pat: "/inventory/expired-drugs", read: m("Obat Kadaluarsa (ED)"), write: m("Obat Kadaluarsa (ED)")},
	{pat: "/inventory/destructions", read: m("Pemusnahan & Berita Acara"), write: m("Pemusnahan & Berita Acara")},
	{pat: "/inventory/batch-trace", read: m("Penelusuran Batch / Recall")},
	{pat: "/inventory/temperature-logs", read: m("Log Suhu Gudang (CDOB)"), write: m("Log Suhu Gudang (CDOB)")},
	{pat: "/inventory/fix-balances", read: m("Proses Perbaikan Saldo"), write: m("Proses Perbaikan Saldo"), act: "open"},

	// --- Perakitan ---
	{pat: "/assembly/boms", read: m("Pesanan Perakitan", "Perakitan", "Proses Jadi"), write: m("Pesanan Perakitan", "Perakitan")},
	{pat: "/assembly/orders", read: m("Pesanan Perakitan"), write: m("Pesanan Perakitan")},
	{pat: "/assembly/processes", read: m("Perakitan"), write: m("Perakitan")},
	{pat: "/assembly/finished", read: m("Proses Jadi"), write: m("Proses Jadi")},

	// --- Akuntansi ---
	{pat: "/accounting/accounts", anyR: true, write: m("Perkiraan")},
	{pat: "/accounting/account-settings", read: m("Setting Akun"), write: m("Setting Akun"), act: "edit"},
	{pat: "/accounting/cash-transactions", read: cashModules, write: cashModules},
	{pat: "/accounting/journals", read: m("Jurnal", "Buku Besar"), write: m("Jurnal")},
	{pat: "/accounting/ledger", read: m("Buku Besar", "Laporan Buku Besar")},
	{pat: "/accounting/balance-sheet", read: m("Laporan Neraca")},
	{pat: "/accounting/profit-and-loss", read: m("Laporan Laba/Rugi", "Laporan Laba/Rugi YTD")},
	{pat: "/accounting/trial-balance", read: m("Laporan Neraca Saldo", "Laporan Neraca Lajur", "Laporan Neraca")},
	{pat: "/accounting/deposits", read: depositModule, write: depositModule},
	{pat: "/accounting/fixed-assets", read: m("Data Aset"), write: m("Data Aset")},
	{pat: "/accounting/assets/groups", read: m("Grup Aset", "Data Aset"), write: m("Grup Aset")},
	{pat: "/accounting/assets/depreciate", read: m("Proses Penyusutan"), write: m("Proses Penyusutan"), act: "open"},
	{pat: "/accounting/yearly-closing", read: m("Proses Tahun"), write: m("Proses Tahun"), act: "open"},
	{pat: "/accounting/initial-balances", read: m("Saldo Awal Akuntansi"), write: m("Saldo Awal Akuntansi")},
	{pat: "/accounting/audit-notes", read: m("Catatan Transaksi"), write: m("Catatan Transaksi")},
	{pat: "/accounting/sync-balances", write: m("Perkiraan", "Jurnal"), act: "open"},

	// --- Laporan ---
	{pat: "/reports/menu", read: m("Menu Laporan")}, // tiap laporan dicek lagi ke modulnya di handler
	{pat: "/reports/invoices", any: true},           // PDF faktur (dibagikan dari aplikasi Sales)
	{pat: "/reports/table-pdf", any: true},          // PDF tabel dari baris yang sedang tampil di layar (data sudah dibatasi hak akses halamannya)
	{pat: "/reports/aging", read: m("Umur Piutang / Hutang")},
	{pat: "/reports/consolidated", read: m("Konsolidasi Owner")},
	{pat: "/reports/inventory", read: m("Laporan Persediaan (Excel)")},
	{pat: "/reports/sales", read: m("Laporan Penjualan (Excel)")},
	{pat: "/reports/regulatory", read: m("Laporan Regulasi (e-Report / SIPNAP)")},

	// --- Pengaturan ---
	{pat: "/settings/audit-logs", read: m("Akses Log Aktivitas")},
	{pat: "/settings/open-modules", read: m("Akses Daftar Modul Terbuka"), write: m("Akses Daftar Modul Terbuka")},
	{pat: "/settings/system-info", read: m("Informasi Sistem")},
	{pat: "/settings/database", read: m("Restore Database"), write: m("Restore Database"), act: "open"},
	{pat: "/settings/import", read: m("Import Data"), write: m("Import Data"), act: "open"},
	{pat: "/settings/numbering", anyR: true, write: m("Pengaturan Nomor Transaksi dan Master")},
	{pat: "/settings/apply-margin-profit", write: m("Pengaturan Umum"), act: "open"},
	{pat: "/settings", anyR: true, write: m("Pengaturan Umum")},
}

var paramSeg = regexp.MustCompile(`/:[^/]+`)

func ruleMatches(pat, path string) bool {
	ps, xs := strings.Split(pat, "/"), strings.Split(path, "/")
	if len(xs) < len(ps) {
		return false
	}
	for i, p := range ps {
		if p != "*" && p != xs[i] {
			return false
		}
	}
	return true
}

func findRule(path string) *apiRule {
	for i := range apiRules {
		if ruleMatches(apiRules[i].pat, path) {
			return &apiRules[i]
		}
	}
	return nil
}

// Jenis hak dari metode & bentuk path.
func actionFor(method, path, pat string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return "open"
	case http.MethodPut, http.MethodPatch:
		return "edit"
	case http.MethodDelete:
		return "delete"
	}
	// POST ke koleksi = tambah; POST ke /:id/aksi = ubah
	rest := strings.TrimPrefix(path, strings.TrimRight(strings.ReplaceAll(pat, "*", ""), "/"))
	if strings.Contains(path, "/*") && strings.Count(rest, "/") >= 1 {
		return "edit"
	}
	return "create"
}

// Kolom hak yang memang ada untuk modul (Kelompok Akses). Bila tidak ada, cukup hak Buka.
// Dihitung saat pertama dipakai: DefaultModules baru lengkap setelah init() modul tambahan.
var (
	moduleHasOnce sync.Once
	moduleHasMap  map[string]DefaultModuleDef
)

func moduleDef(name string) (DefaultModuleDef, bool) {
	moduleHasOnce.Do(func() {
		moduleHasMap = map[string]DefaultModuleDef{}
		for _, d := range DefaultModules {
			moduleHasMap[d.Module] = d
		}
	})
	d, ok := moduleHasMap[name]
	return d, ok
}

func effectiveAction(module, act string) string {
	d, ok := moduleDef(module)
	if !ok {
		return "open"
	}
	switch act {
	case "create":
		if !d.HasCreate {
			return "open"
		}
	case "edit":
		if !d.HasEdit {
			return "open"
		}
	case "delete":
		if !d.HasDelete {
			return "open"
		}
	}
	return act
}

// ---- Cache hak per kumpulan peran ----
type permRow struct {
	Module    string
	CanOpen   bool
	CanCreate bool
	CanEdit   bool
	CanDelete bool
}

type permSet struct {
	at   time.Time
	mods map[string]permRow
}

var (
	permMu    sync.Mutex
	permCache = map[string]permSet{}
)

// ForgetModulePerms dipanggil setelah hak kelompok diubah agar langsung berlaku.
func ForgetModulePerms() {
	permMu.Lock()
	permCache = map[string]permSet{}
	permMu.Unlock()
}

func permsForRoles(roles []string) map[string]permRow {
	key := append([]string{}, roles...)
	sort.Strings(key)
	k := strings.Join(key, "|")
	permMu.Lock()
	if s, ok := permCache[k]; ok && time.Since(s.at) < 30*time.Second {
		permMu.Unlock()
		return s.mods
	}
	permMu.Unlock()

	var rows []permRow
	database.DB.Raw(`SELECT m.module,
			bool_or(m.can_open) AS can_open, bool_or(m.can_create) AS can_create,
			bool_or(m.can_edit) AS can_edit, bool_or(m.can_delete) AS can_delete
		FROM role_module_permissions m
		JOIN roles r ON r.id = m.role_id AND r.deleted_at IS NULL
		WHERE m.deleted_at IS NULL AND r.name IN ?
		GROUP BY m.module`, roles).Scan(&rows)
	mods := make(map[string]permRow, len(rows))
	for _, r := range rows {
		mods[r.Module] = r
	}
	permMu.Lock()
	permCache[k] = permSet{at: time.Now(), mods: mods}
	permMu.Unlock()
	return mods
}

func allowed(mods map[string]permRow, modules []string, act string) bool {
	for _, mod := range modules {
		p, ok := mods[mod]
		if !ok || !p.CanOpen {
			continue
		}
		switch effectiveAction(mod, act) {
		case "open":
			return true
		case "create":
			if p.CanCreate {
				return true
			}
		case "edit":
			if p.CanEdit {
				return true
			}
		case "delete":
			if p.CanDelete {
				return true
			}
		}
	}
	return false
}

var actLabel = map[string]string{"open": "membuka", "create": "menambah data di", "edit": "mengubah data di", "delete": "menghapus data di"}

// ModuleAccess memeriksa hak modul untuk setiap API yang butuh login.
func ModuleAccess() gin.HandlerFunc {
	return func(c *gin.Context) {
		if isSuperOrOwner(c) {
			c.Next()
			return
		}
		roles := ctxRoles(c)
		onlyCustomer := len(roles) > 0
		for _, r := range roles {
			if !strings.EqualFold(r, "PELANGGAN") {
				onlyCustomer = false
			}
		}
		if onlyCustomer { // dibatasi CustomerOnlyRoutes
			c.Next()
			return
		}

		path := strings.TrimPrefix(paramSeg.ReplaceAllString(c.FullPath(), "/*"), "/api/v1")
		rule := findRule(path)
		if rule == nil {
			noteUnruled(c.Request.Method, path)
			if moduleAccessStrict() {
				denyUnruled(c, path)
				return
			}
			c.Next()
			return
		}
		if rule.any {
			c.Next()
			return
		}
		isRead := c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead
		if isRead && rule.anyR {
			c.Next()
			return
		}
		for _, fr := range rule.roles {
			if hasRole(c, fr) {
				c.Next()
				return
			}
		}
		modules := rule.write
		if isRead && rule.read != nil {
			modules = rule.read
		}
		if len(modules) == 0 {
			modules = rule.read
		}
		act := rule.act
		if act == "" || isRead {
			act = actionFor(c.Request.Method, path, rule.pat)
		}
		if allowed(permsForRoles(roles), modules, act) {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"success": false,
			"message": "Akses ditolak: kelompok akses Anda tidak diizinkan " + actLabel[act] + " modul " + moduleLabel(modules[0]) + ". Hubungi Administrator.",
		})
	}
}

// moduleLabel: nama modul untuk pesan (nama di database tidak diubah agar hak akses lama tetap berlaku).
func moduleLabel(module string) string {
	if module == "Bayar Komisi Sales" {
		return "Riwayat Pembayaran Insentif"
	}
	return module
}
