package handlers

import "testing"

func TestDefaultMobileOpenMatchesCurrentRoles(t *testing.T) {
	if !defaultMobileOpen("Gudang", ModMobileGudang) || !defaultMobileOpen("Gudang", ModMobilePicking) ||
		!defaultMobileOpen("Gudang", ModMobileReceivePO) || !defaultMobileOpen("Gudang", ModMobileReturn) ||
		!defaultMobileOpen("Gudang", ModMobileStockOpname) || !defaultMobileOpen("Gudang", ModMobileRackTask) {
		t.Error("role Gudang harus memiliki akses Gudang beserta seluruh tabnya")
	}
	if defaultMobileOpen("Gudang", ModMobileChecker) || defaultMobileOpen("Gudang", ModMobileVerifyBar) {
		t.Error("role Gudang default tidak membuka layar Checker / Verifikasi Barcode")
	}

	if !defaultMobileOpen("Checker", ModMobileChecker) || !defaultMobileOpen("Checker", ModMobileStockOpname) || !defaultMobileOpen("Checker", ModMobileVerifyBar) {
		t.Error("role Checker harus memiliki akses Checker, Stock Opname, dan Verifikasi Barcode")
	}
	if defaultMobileOpen("Checker", ModMobileGudang) {
		t.Error("role Checker default tidak membuka layar Gudang")
	}

	if !defaultMobileOpen("Sopir", ModMobileSopir) || defaultMobileOpen("Sopir", ModMobileCustomer) {
		t.Error("role Sopir hanya membuka Aplikasi Sopir")
	}
	if !defaultMobileOpen("Sales", ModMobileSales) || defaultMobileOpen("Sales", ModMobileCustomer) {
		t.Error("role Sales hanya membuka Aplikasi Sales")
	}
	if !defaultMobileOpen("SuperAdmin", ModMobileCustomer) || defaultMobileOpen("SuperAdmin", ModMobileSopir) {
		t.Error("peran web/pelanggan default tetap ke Aplikasi Pelanggan bila membuka HP")
	}
}
