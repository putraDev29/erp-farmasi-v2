package handlers

import "testing"

func TestDefaultMobileOpenMatchesCurrentRoles(t *testing.T) {
	for _, role := range []string{"Gudang", "PICKER"} {
		if !defaultMobileOpen(role, ModMobileGudang) || !defaultMobileOpen(role, ModMobilePicking) ||
			!defaultMobileOpen(role, ModMobileReceivePO) || !defaultMobileOpen(role, ModMobileReturn) ||
			!defaultMobileOpen(role, ModMobileStockOpname) || !defaultMobileOpen(role, ModMobileRackTask) {
			t.Errorf("role %s harus memiliki akses Gudang beserta seluruh tabnya", role)
		}
		if defaultMobileOpen(role, ModMobileChecker) || defaultMobileOpen(role, ModMobileVerifyBar) {
			t.Errorf("role %s default tidak membuka layar Checker / Verifikasi Barcode", role)
		}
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
	if !defaultMobileOpen("PELANGGAN", ModMobileCustomer) || defaultMobileOpen("PELANGGAN", ModMobileGudang) {
		t.Error("role PELANGGAN hanya membuka Aplikasi Pelanggan")
	}
	if defaultMobileOpen("SuperAdmin", ModMobileCustomer) || defaultMobileOpen("SuperAdmin", ModMobileSopir) {
		t.Error("peran web-only default tidak membuka aplikasi mobile sebelum diaktifkan")
	}
}
