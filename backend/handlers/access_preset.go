package handlers

import (
	"log"
	"strings"

	"farmasi/backend/database"
	"farmasi/backend/models"

	"github.com/google/uuid"
)

// Modul tambahan untuk halaman yang belum ada di Kelompok Akses User, supaya setiap halaman
// di menu web punya hak "Buka" yang bisa diatur per kelompok.
var extraModules = []DefaultModuleDef{
	{"Master Data", "Datasheet", false, false, false, false, false},
	{"Master Data", "Point Pelanggan", true, true, true, false, false},
	{"Master Data", "Bank", true, true, true, false, false},
	{"Master Data", "Jenis SP", true, true, true, false, false},
	{"Master Data", "Varian", true, true, true, false, false},

	{"Pembelian", "Usulan Pembelian", true, false, false, false, false},
	{"Pembelian", "Faktur Pajak Masukan", true, true, true, false, false},

	{"Penjualan", "Kasir", true, true, true, false, false},
	{"Penjualan", "Shift Kasir & Setoran", true, true, false, false, false},
	{"Penjualan", "Picking & Cek Nota", true, true, false, false, false},
	{"Penjualan", "Pengiriman", true, true, false, false, false},
	{"Penjualan", "Stasiun Cetak Faktur", false, false, false, false, false},
	{"Penjualan", "Data Pengiriman", false, false, false, false, false},
	{"Penjualan", "Resep Dokter", true, true, true, false, false},
	{"Penjualan", "Insentif Sales", true, true, false, false, false},
	{"Penjualan", "Faktur Pajak Keluaran", true, true, true, false, false},

	{"Persediaan", "Obat Kadaluarsa (ED)", false, false, false, false, false},
	{"Persediaan", "Karantina Stok", true, true, false, false, false},           // tambah = karantina, ubah = lepas
	{"Persediaan", "Persetujuan Stok Opname", false, true, false, false, false}, // ubah = setujui / kembalikan
	{"Persediaan", "Pemusnahan & Berita Acara", true, true, true, false, false},
	{"Persediaan", "Penelusuran Batch / Recall", false, false, false, false, false},
	{"Persediaan", "Log Suhu Gudang (CDOB)", true, true, true, false, false},
	{"Persediaan", "Proses Perbaikan Saldo", true, false, false, false, false},

	{"Laporan", "Menu Laporan", false, false, false, false, false},
	{"Laporan", "Laporan Penjualan (Excel)", false, false, false, false, false},
	{"Laporan", "Laporan Persediaan (Excel)", false, false, false, false, false},
	{"Laporan", "Laporan Regulasi (e-Report / SIPNAP)", false, false, false, false, false},
	{"Laporan", "Umur Piutang / Hutang", false, false, false, false, false},
	{"Laporan", "Konsolidasi Owner", false, false, false, false, false},

	{"Pengaturan Lainnya", "Unit Usaha & Cabang", false, true, false, false, false},
	{"Pengaturan Lainnya", "Mini Printer", false, true, false, false, false},
	{"Pengaturan Lainnya", "Pengaturan Tema", false, true, false, false, false},
	{"Pengaturan Lainnya", "Aktivitas Login", false, false, false, false, false},
	{"Pengaturan Lainnya", "Informasi Sistem", false, false, false, false, false},

	// 12. Akses Mobile (pengaturan khusus aplikasi HP)
	{"Akses Mobile", ModMobileGudang, false, false, false, false, false},
	{"Akses Mobile", ModMobilePicking, false, false, false, false, false},
	{"Akses Mobile", ModMobileReceivePO, false, false, false, false, false},
	{"Akses Mobile", ModMobileReturn, false, false, false, false, false},
	{"Akses Mobile", ModMobileStockOpname, false, false, false, false, false},
	{"Akses Mobile", ModMobileRackTask, false, false, false, false, false},
	{"Akses Mobile", ModMobileChecker, false, false, false, false, false},
	{"Akses Mobile", ModMobileVerifyBar, false, false, false, false, false},
	{"Akses Mobile", ModMobileSopir, false, false, false, false, false},
	{"Akses Mobile", ModMobileSales, false, false, false, false, false},
	{"Akses Mobile", ModMobileCustomer, false, false, false, false, false},
}

const CategoryMobileAccess = "Akses Mobile"

const (
	ModMobileGudang      = "Mobile : Aplikasi Gudang"
	ModMobilePicking     = "Mobile : Picking Nota"
	ModMobileReceivePO   = "Mobile : Terima PO"
	ModMobileReturn      = "Mobile : Retur Gudang"
	ModMobileStockOpname = "Mobile : Stock Opname & Daftar Barcode"
	ModMobileRackTask    = "Mobile : Tugas Isi Ulang Rak"
	ModMobileChecker     = "Mobile : Aplikasi Checker"
	ModMobileVerifyBar   = "Mobile : Verifikasi Barcode"
	ModMobileSopir       = "Mobile : Aplikasi Sopir (Pengiriman)"
	ModMobileSales       = "Mobile : Aplikasi Sales"
	ModMobileCustomer    = "Mobile : Aplikasi Pelanggan"
)

// defaultMobileOpen mengembalikan hak akses default aplikasi mobile sesuai peran yang berlaku saat ini.
func defaultMobileOpen(roleName, module string) bool {
	up := strings.ToUpper(strings.TrimSpace(roleName))
	switch {
	case up == "GUDANG" || up == "WAREHOUSE" || strings.Contains(up, "GUDANG") || strings.Contains(up, "PICKER"):
		switch module {
		case ModMobileGudang, ModMobilePicking, ModMobileReceivePO, ModMobileReturn, ModMobileStockOpname, ModMobileRackTask:
			return true
		}
		return false
	case strings.Contains(up, "CHECKER"):
		switch module {
		case ModMobileChecker, ModMobileStockOpname, ModMobileVerifyBar:
			return true
		}
		return false
	case strings.Contains(up, "SOPIR") || strings.Contains(up, "SUPIR") || strings.Contains(up, "DRIVER"):
		return module == ModMobileSopir
	case strings.Contains(up, "SALES") && !strings.Contains(up, "ADMIN"):
		return module == ModMobileSales
	case strings.Contains(up, "PELANGGAN") || strings.Contains(up, "CUSTOMER"):
		return module == ModMobileCustomer
	default:
		return false
	}
}

func isExtraModule(name string) bool {
	for _, m := range extraModules {
		if m.Module == name {
			return true
		}
	}
	return false
}

func init() {
	DefaultModules = append(DefaultModules, extraModules...)
}

// accessGrant: hak per modul pada preset kelompok (Buka, Tambah, Ubah, Hapus).
type accessGrant struct{ open, create, edit, del bool }

var (
	view = accessGrant{open: true}
	add  = accessGrant{open: true, create: true}
	work = accessGrant{open: true, create: true, edit: true}
	full = accessGrant{open: true, create: true, edit: true, del: true}
)

// Preset hak akses web per kelompok. Bisa diubah lagi kapan saja di Pengaturan > Kelompok Akses User.
var accessPresets = map[string]map[string]accessGrant{
	// Kasir apotek: jualan, shift & kas laci, resep, cek stok/harga. Tanpa piutang, komisi, laporan laba.
	"KASIR": {
		"Kasir":                 work,
		"Penjualan":             work,
		"Shift Kasir & Setoran": add,
		"Kas Laci":              {open: true, edit: true},
		"Resep Dokter":          work,
		"Retur Jual":            view,
		"Daftar Item":           view,
		"Kartu Stok":            view,
		"Pelanggan":             view,
		"Cek Point":             view,
		"History Harga Jual":    view,
		"Terminal Harga":        view,
		"Tampil Menu Master":    view,
		"Tampil Menu Penjualan": view,
		"Aktif Potongan pada Pesanan Jual, Penjualan & Kasir":                                 view,
		"Aktif Harga pada Pesanan Jual, Penjualan & Kasir":                                    view,
		"Modul Cek Point, Penjualan & Kasir : Aktif Ambil Point":                              view,
		"Modul Kasir : Bisa Cetak Laporan Kasir":                                              view,
		"Modul Kasir : Aktif Pending Kasir":                                                   view,
		"Modul Kasir : Aktif Pembayaran Kredit":                                               view,
		"Modul Kasir : Harus Cetak Struk/Nota (Simpan+Cetak)":                                 view,
		"Modul Kasir : Bisa menutup modul kasir (Desktop)":                                    view,
		"Modul Kasir : Kunci Kolom Pelanggan":                                                 view,
		"Kunci Tanggal Penjualan & Kasir (Hanya 1 Hari)":                                      view,
		"Modul Pesanan Penjualan : Cetak Mengikuti Mode Printer pada Pengaturan Mini Printer": view,
	},
	// Sales: pesanan & pelanggan sendiri, lihat stok/harga, tagihan dan insentifnya
	"SALES": {
		"Daftar Item":                    view,
		"Pelanggan":                      work,
		"Pesanan Penjualan":              full,
		"Penjualan":                      view,
		"Bayar Piutang":                  view,
		"Retur Jual":                     view,
		"Dokumen Penjualan (PBF & CDOB)": add,
		"History Harga Jual":             view,
		"Tampil Menu Master":             view,
		"Tampil Menu Penjualan":          view,
	},
	// Checker: cek nota & kirim; lihat item/stok. Tanpa pembelian, harga pokok, dan keuangan.
	"CHECKER": {
		"Picking & Cek Nota":             work,
		"Stasiun Cetak Faktur":           view,
		"Data Pengiriman":                view,
		"Daftar Item":                    view,
		"Kartu Stok":                     view,
		"Dokumen Pembelian (PBF & CDOB)": view,
		"Dokumen Penjualan (PBF & CDOB)": view,
		"Tampil Menu Master":             view,
		"Tampil Menu Penjualan":          view,
	},
	// Keuangan: piutang, hutang, kas & akuntansi, pajak, komisi/insentif, semua laporan ("cat:" = semua modul di kategori itu)
	"KEUANGAN": {
		"cat:Akuntansi":         full,
		"cat:Laporan":           view,
		"Daftar Item":           view,
		"Kartu Stok":            view,
		"Supplier":              view,
		"Pelanggan":             view,
		"Sales":                 view,
		"Bank":                  view,
		"Pesanan Pembelian":     view,
		"Pembelian":             view,
		"Retur Beli":            view,
		"Bayar Hutang":          full,
		"History Harga Beli":    view,
		"Faktur Pajak Masukan":  work,
		"Pesanan Penjualan":     view,
		"Penjualan":             view,
		"Retur Jual":            work,
		"Bayar Piutang":         full,
		"Bayar Komisi Sales":    work,
		"Insentif Sales":        work,
		"Faktur Pajak Keluaran": work,
		"Shift Kasir & Setoran": view,
		"Tampil Menu Master":    view,
		"Tampil Menu Pembelian": view,
		"Tampil Menu Penjualan": view,
		"Tampil Menu Akuntansi": view,
		"Tampil Menu Laporan":   view,
	},
	// Purchasing: pesanan & pembelian ke supplier, usulan beli, stok minimum/ED
	"PURCHASING": {
		"Daftar Item":                    view,
		"Kartu Stok":                     view,
		"Supplier":                       work,
		"Pesanan Pembelian":              full,
		"Pembelian":                      work,
		"Retur Beli":                     work,
		"Dokumen Pembelian (PBF & CDOB)": add,
		"History Harga Beli":             view,
		"Usulan Pembelian":               view,
		"Stok Minimum":                   view,
		"Obat Kadaluarsa (ED)":           view,
		"Laporan Item Masuk":             view,
		"Laporan Persediaan (Excel)":     view,
		"Tampil Menu Master":             view,
		"Tampil Menu Pembelian":          view,
		"Tampil Menu Persediaan":         view,
		"Tampil Menu Laporan":            view,
	},
	// Gudang: terima barang, picking/cek, kirim, mutasi stok, ED, CDOB
	"GUDANG": {
		"Daftar Item":                    view,
		"Kartu Stok":                     view,
		"Gudang":                         view,
		"Pesanan Pembelian":              view,
		"Pembelian":                      view,
		"Retur Beli":                     view,
		"Dokumen Pembelian (PBF & CDOB)": add,
		"Dokumen Penjualan (PBF & CDOB)": view,
		"Picking & Cek Nota":             work,
		"Pengiriman":                     work,
		"Stasiun Cetak Faktur":           view,
		"Data Pengiriman":                view,
		"Item Masuk":                     work,
		"Item Keluar":                    work,
		"Pesanan Transfer Item":          work,
		"Transfer Item":                  work,
		"Stok Opname":                    work,
		"Karantina Stok":                 add,
		"Stok Minimum":                   view,
		"Obat Kadaluarsa (ED)":           view,
		"Pemusnahan & Berita Acara":      add,
		"Penelusuran Batch / Recall":     view,
		"Log Suhu Gudang (CDOB)":         work,
		"Laporan Item Masuk":             view,
		"Laporan Item Keluar":            view,
		"Laporan Mutasi Item":            view,
		"Laporan Item Opname":            view,
		"Laporan Persediaan (Excel)":     view,
		"Tampil Menu Master":             view,
		"Tampil Menu Pembelian":          view,
		"Tampil Menu Penjualan":          view,
		"Tampil Menu Persediaan":         view,
		"Tampil Menu Laporan":            view,
	},
}

func presetKey(roleName string) string {
	up := strings.ToUpper(strings.TrimSpace(roleName))
	switch {
	case up == "GUDANG" || up == "WAREHOUSE":
		return "GUDANG"
	case strings.Contains(up, "SALES") && !strings.Contains(up, "ADMIN"):
		return "SALES"
	case up == "KEUANGAN" || up == "FINANCE":
		return "KEUANGAN"
	case up == "PURCHASING" || up == "PEMBELIAN":
		return "PURCHASING"
	case up == "KASIR":
		return "KASIR"
	case up == "CHECKER":
		return "CHECKER"
	}
	return ""
}

// applyPreset mengisi hak modul baru sesuai preset kelompok (bila ada). Aktivitas Login hanya untuk SuperAdmin.
func applyPreset(p *models.RoleModulePermission, roleName string) {
	if p.Category == CategoryMobileAccess {
		p.CanOpen = defaultMobileOpen(roleName, p.Module)
		p.CanCreate, p.CanEdit, p.CanDelete = false, false, false
		p.LockTransactionNumber, p.LockDate = false, false
		return
	}
	if p.Module == "Aktivitas Login" && !strings.EqualFold(roleName, "SuperAdmin") {
		p.CanOpen, p.CanCreate, p.CanEdit, p.CanDelete = false, false, false, false
		return
	}
	preset := accessPresets[presetKey(roleName)]
	if preset == nil {
		return
	}
	g, found := preset[p.Module]
	if !found {
		g = preset["cat:"+p.Category]
	}
	p.CanOpen, p.CanCreate, p.CanEdit, p.CanDelete = g.open, g.create, g.edit, g.del
	p.LockTransactionNumber, p.LockDate = false, false
}

const accessPresetFlag = "access_preset_v1"

// ApplyAccessPresets dijalankan sekali saat server mulai: melengkapi modul baru di semua kelompok
// dan menerapkan preset untuk kelompok Sales & Gudang yang sudah ada. Setelah itu tidak diulang,
// sehingga perubahan manual di Kelompok Akses User tidak tertimpa.
func ApplyAccessPresets() {
	// defer pertama = dijalankan terakhir
	defer seedMobileAccessV3()
	defer seedMobileAccessV2()
	defer seedMobileAccessV1()
	defer rewritePresetOnce("access_preset_v6", "CHECKER", "Menu web Checker")
	defer rewritePresetOnce("access_preset_v5", "KASIR", "Hak akses Kasir dirapikan")
	defer grantFinanceSalesReturnV3()
	defer fixSalesIncentiveV2()
	defer stockOpnameQuarantineV4()
	var done models.Setting
	if database.DB.Where("company_id = ? AND key = ?", uuid.Nil, accessPresetFlag).First(&done).Error == nil {
		return
	}
	var roles []models.Role
	database.DB.Find(&roles)
	for _, r := range roles {
		perms := EnsureDefaultRolePermissions(r.ID, r.Name)
		if presetKey(r.Name) == "" && !strings.EqualFold(r.Name, "ADMINISTRATOR") {
			continue
		}
		for _, p := range perms {
			before := p
			applyPreset(&p, r.Name)
			if before.CanOpen != p.CanOpen || before.CanCreate != p.CanCreate || before.CanEdit != p.CanEdit || before.CanDelete != p.CanDelete ||
				before.LockTransactionNumber != p.LockTransactionNumber || before.LockDate != p.LockDate {
				database.DB.Model(&models.RoleModulePermission{}).Where("id = ?", p.ID).Updates(map[string]interface{}{
					"can_open": p.CanOpen, "can_create": p.CanCreate, "can_edit": p.CanEdit, "can_delete": p.CanDelete,
					"lock_transaction_number": p.LockTransactionNumber, "lock_date": p.LockDate,
				})
			}
		}
	}
	database.DB.Create(&models.Setting{CompanyID: uuid.Nil, Key: accessPresetFlag, Value: "1", Group: "SECURITY",
		Description: "Preset hak akses halaman (Sales & Gudang) sudah diterapkan"})
	log.Printf("[Akses] Preset hak akses halaman diterapkan untuk %d kelompok", len(roles))
}

// v3: retur penjualan dikerjakan Keuangan, Admin, atau Owner (bukan Sales). Sekali saja; setelah itu ikut Kelompok Akses User.
func grantFinanceSalesReturnV3() {
	const flag = "access_preset_v3"
	var done models.Setting
	if database.DB.Where("company_id = ? AND key = ?", uuid.Nil, flag).First(&done).Error == nil {
		return
	}
	if err := database.DB.Exec(`UPDATE role_module_permissions SET can_open = true, can_create = true, can_edit = true
		WHERE module = 'Retur Jual' AND deleted_at IS NULL AND role_id IN (SELECT id FROM roles WHERE upper(name) IN ('KEUANGAN', 'FINANCE'))`).Error; err != nil {
		log.Printf("[Akses] Hak retur penjualan Keuangan gagal diterapkan: %v", err)
		return
	}
	database.DB.Create(&models.Setting{CompanyID: uuid.Nil, Key: flag, Value: "1", Group: "SECURITY", Description: "Keuangan boleh membuat & memproses retur penjualan"})
}

// v4: modul Karantina & Persetujuan Stok Opname untuk kelompok yang sudah ada; Gudang boleh mengisi lembar opname. Sekali saja.
func stockOpnameQuarantineV4() {
	const flag = "access_preset_v4"
	var done models.Setting
	if database.DB.Where("company_id = ? AND key = ?", uuid.Nil, flag).First(&done).Error == nil {
		return
	}
	var roles []models.Role
	if err := database.DB.Find(&roles).Error; err != nil {
		return
	}
	for _, r := range roles {
		var n int64
		database.DB.Model(&models.RoleModulePermission{}).Where("role_id = ?", r.ID).Count(&n)
		if n < 10 { // kelompok percobaan / belum diatur
			continue
		}
		EnsureDefaultRolePermissions(r.ID, r.Name)
		upd := map[string]interface{}{}
		mods := []string{"Stok Opname"}
		switch strings.ToUpper(strings.TrimSpace(r.Name)) {
		case "GUDANG", "WAREHOUSE":
			upd = map[string]interface{}{"can_open": true, "can_create": true, "can_edit": true}
		case "ADMINISTRATOR":
			upd = map[string]interface{}{"can_create": true}
			mods = append(mods, "Koreksi Nilai Persediaan")
			database.DB.Model(&models.RoleModulePermission{}).Where("role_id = ? AND module = 'Stok Opname'", r.ID).Updates(map[string]interface{}{"can_edit": true, "can_delete": true})
		default:
			continue
		}
		if err := database.DB.Model(&models.RoleModulePermission{}).Where("role_id = ? AND module IN ?", r.ID, mods).Updates(upd).Error; err != nil {
			log.Printf("[Akses] Hak opname kelompok %s gagal: %v", r.Name, err)
			return
		}
	}
	database.DB.Create(&models.Setting{CompanyID: uuid.Nil, Key: flag, Value: "1", Group: "SECURITY", Description: "Modul Karantina & Persetujuan Stok Opname ditambahkan"})
}

// v2: halaman Insentif di web khusus admin/keuangan (server menolak Sales); Sales melihat insentifnya di aplikasi HP.
func fixSalesIncentiveV2() {
	const flag = "access_preset_v2"
	var done models.Setting
	if database.DB.Where("company_id = ? AND key = ?", uuid.Nil, flag).First(&done).Error == nil {
		return
	}
	database.DB.Exec(`UPDATE role_module_permissions SET can_open = false, can_create = false, can_edit = false, can_delete = false
		WHERE module = 'Insentif Sales' AND deleted_at IS NULL AND role_id IN (SELECT id FROM roles WHERE upper(name) = 'SALES')`)
	database.DB.Create(&models.Setting{CompanyID: uuid.Nil, Key: flag, Value: "1", Group: "SECURITY", Description: "Insentif Sales di web hanya admin/keuangan"})
}

// v5/v6: hak satu kelompok ditulis ulang sesuai preset. Sekali saja; setelah itu ikut Kelompok Akses User.
func rewritePresetOnce(flag, roleName, desc string) {
	var done models.Setting
	if database.DB.Where("company_id = ? AND key = ?", uuid.Nil, flag).First(&done).Error == nil {
		return
	}
	var roles []models.Role
	if err := database.DB.Where("upper(name) = ?", roleName).Find(&roles).Error; err != nil {
		return
	}
	for _, r := range roles {
		for _, p := range EnsureDefaultRolePermissions(r.ID, r.Name) {
			applyPreset(&p, r.Name)
			if err := database.DB.Model(&models.RoleModulePermission{}).Where("id = ?", p.ID).Updates(map[string]interface{}{
				"can_open": p.CanOpen, "can_create": p.CanCreate, "can_edit": p.CanEdit, "can_delete": p.CanDelete,
			}).Error; err != nil {
				log.Printf("[Akses] Hak %s gagal diterapkan: %v", roleName, err)
				return
			}
		}
	}
	database.DB.Create(&models.Setting{CompanyID: uuid.Nil, Key: flag, Value: "1", Group: "SECURITY", Description: desc})
}

// seedMobileAccessV1 mengisi hak kategori "Akses Mobile" untuk seluruh kelompok yang sudah ada
// sesuai pembagian akses mobile saat ini. Dijalankan sekali saja agar perubahan manual di UI tidak tertimpa.
func seedMobileAccessV1() {
	const flag = "mobile_access_v1"
	var done models.Setting
	if database.DB.Where("company_id = ? AND key = ?", uuid.Nil, flag).First(&done).Error == nil {
		return
	}
	var roles []models.Role
	if err := database.DB.Find(&roles).Error; err != nil {
		return
	}
	for _, r := range roles {
		EnsureDefaultRolePermissions(r.ID, r.Name)
	}
	database.DB.Create(&models.Setting{CompanyID: uuid.Nil, Key: flag, Value: "1", Group: "SECURITY", Description: "Hak akses user mobile sesuai akses mobile saat ini"})
	log.Printf("[Akses] Hak akses mobile disiapkan untuk %d kelompok", len(roles))
}

// seedMobileAccessV2 menyelaraskan peran PICKER sebagai Gudang mobile dan menonaktifkan default Pelanggan pada peran web.
func seedMobileAccessV2() {
	const flag = "mobile_access_v2"
	var done models.Setting
	if database.DB.Where("company_id = ? AND key = ?", uuid.Nil, flag).First(&done).Error == nil {
		return
	}
	var roles []models.Role
	if err := database.DB.Find(&roles).Error; err != nil {
		return
	}
	for _, r := range roles {
		up := strings.ToUpper(strings.TrimSpace(r.Name))
		perms := EnsureDefaultRolePermissions(r.ID, r.Name)
		if strings.Contains(up, "PICKER") {
			// Bila user belum sempat mengatur PICKER secara manual, isi default Gudang mobile
			hasGudang := false
			for _, p := range perms {
				if p.Category == CategoryMobileAccess && p.Module == ModMobileGudang && p.CanOpen {
					hasGudang = true
					break
				}
			}
			if !hasGudang {
				for _, p := range perms {
					if p.Category == CategoryMobileAccess {
						database.DB.Model(&models.RoleModulePermission{}).Where("id = ?", p.ID).
							Update("can_open", defaultMobileOpen(r.Name, p.Module))
					}
				}
			}
			continue
		}
		isMobileRole := strings.Contains(up, "GUDANG") || up == "WAREHOUSE" ||
			strings.Contains(up, "CHECKER") ||
			strings.Contains(up, "SOPIR") || strings.Contains(up, "SUPIR") || strings.Contains(up, "DRIVER") ||
			(strings.Contains(up, "SALES") && !strings.Contains(up, "ADMIN")) ||
			strings.Contains(up, "PELANGGAN") || strings.Contains(up, "CUSTOMER")
		if !isMobileRole {
			database.DB.Model(&models.RoleModulePermission{}).
				Where("role_id = ? AND category = ?", r.ID, CategoryMobileAccess).
				Update("can_open", false)
		}
	}
	database.DB.Create(&models.Setting{CompanyID: uuid.Nil, Key: flag, Value: "1", Group: "SECURITY", Description: "Penyelarasan hak akses mobile PICKER dan peran web"})
}

// seedMobileAccessV3 menyelaraskan hak Akses Mobile seluruh kelompok sesuai alur aplikasi saat ini
// (Picker/Gudang: 6, Checker: 3, Sopir: 1, Sales: 1, Pelanggan: 1, peran web-only: 0). Sekali jalan saja.
func seedMobileAccessV3() {
	const flag = "mobile_access_v3"
	var done models.Setting
	if database.DB.Where("company_id = ? AND key = ?", uuid.Nil, flag).First(&done).Error == nil {
		return
	}
	var roles []models.Role
	if err := database.DB.Find(&roles).Error; err != nil {
		return
	}
	for _, r := range roles {
		for _, p := range EnsureDefaultRolePermissions(r.ID, r.Name) {
			if p.Category == CategoryMobileAccess {
				want := defaultMobileOpen(r.Name, p.Module)
				if p.CanOpen != want {
					database.DB.Model(&models.RoleModulePermission{}).Where("id = ?", p.ID).Update("can_open", want)
				}
			}
		}
	}
	ForgetModulePerms()
	database.DB.Create(&models.Setting{CompanyID: uuid.Nil, Key: flag, Value: "1", Group: "SECURITY", Description: "Penyelarasan otomatis hak Akses Mobile sesuai alur aplikasi"})
	log.Printf("[Akses] Hak Akses Mobile diselaraskan sesuai flow untuk %d kelompok", len(roles))
}

// mobilePermissionsOf mengembalikan daftar modul "Akses Mobile" yang diizinkan untuk akun user.
func mobilePermissionsOf(u *models.User) []string {
	out := []string{}
	if u == nil {
		return out
	}
	roleIDs := make([]uuid.UUID, 0, len(u.Roles))
	for _, r := range u.Roles {
		if r.ID != uuid.Nil {
			roleIDs = append(roleIDs, r.ID)
		}
	}
	if len(roleIDs) == 0 {
		return out
	}
	var cnt int64
	database.DB.Model(&models.RoleModulePermission{}).
		Where("role_id IN ? AND category = ? AND deleted_at IS NULL", roleIDs, CategoryMobileAccess).
		Count(&cnt)
	if cnt == 0 {
		for _, r := range u.Roles {
			if r.ID != uuid.Nil {
				EnsureDefaultRolePermissions(r.ID, r.Name)
			}
		}
	}
	database.DB.Raw(`SELECT DISTINCT module FROM role_module_permissions
		WHERE role_id IN ? AND category = ? AND can_open = true AND deleted_at IS NULL
		ORDER BY module`, roleIDs, CategoryMobileAccess).Scan(&out)
	if out == nil {
		return []string{}
	}
	return out
}
