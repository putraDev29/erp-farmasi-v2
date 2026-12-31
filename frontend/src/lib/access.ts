"use client";

import { useQuery } from "@tanstack/react-query";
import { api } from "./api";
import { useAuthStore } from "./auth-store";

/**
 * Peta halaman → nama modul di Pengaturan > Kelompok Akses User (hak "Buka").
 * Dicocokkan dengan awalan path terpanjang. Halaman yang tidak ada di sini (mis. /dashboard) terbuka untuk semua.
 */
const PAGE_MODULES: [string, string][] = [
  // Master Data
  ["/master/items", "Daftar Item"],
  ["/itemad", "Daftar Item"],
  ["/inventory/stock-card", "Kartu Stok"],
  ["/kartustok", "Kartu Stok"],
  ["/master/datasheet", "Datasheet"],
  ["/datasheet", "Datasheet"],
  ["/master/suppliers", "Supplier"],
  ["/listsupp", "Supplier"],
  ["/master/customers", "Pelanggan"],
  ["/master/sales-reps", "Sales"],
  ["/master/customer-groups", "Grup Pelanggan"],
  ["/master/territories", "Wilayah dan Sub Wilayah"],
  ["/master/sub-territories", "Wilayah dan Sub Wilayah"],
  ["/master/discounts", "Diskon Periode"],
  ["/master/promotions/tebus-murah", "Periode Tebus Murah (Total Belanja)"],
  ["/master/promotions", "Periode Promosi"],
  ["/master/customer-points", "Point Pelanggan"],
  ["/master/units", "Satuan"],
  ["/master/racks", "Daftar Item"],
  ["/master/brands", "Merek"],
  ["/master/categories", "Jenis"],
  ["/master/sub-categories", "Jenis"],
  ["/master/variants", "Varian"],
  ["/listvarian", "Varian"],
  ["/master/banks", "Bank"],
  ["/listbank", "Bank"],
  ["/master/e-money", "Emoney"],
  ["/listemoney", "Emoney"],
  ["/master/sp-types", "Jenis SP"],
  ["/master/shipping-fees", "Ongkir"],
  ["/listongkir", "Ongkir"],
  ["/master/warehouses", "Gudang"],
  ["/listdept", "Gudang"],
  // Pembelian
  ["/purchasing/orders", "Pesanan Pembelian"],
  ["/orderbeliad", "Pesanan Pembelian"],
  ["/purchasing/invoices", "Pembelian"],
  ["/belilist", "Pembelian"],
  ["/purchasing/returns", "Retur Beli"],
  ["/returbelilist", "Retur Beli"],
  ["/purchasing/suggestions", "Usulan Pembelian"],
  ["/purchasing/price-history", "History Harga Beli"],
  ["/purchasing/payments", "Bayar Hutang"],
  ["/purchasing/tax-invoices", "Faktur Pajak Masukan"],
  // Penjualan
  ["/sales/orders", "Pesanan Penjualan"],
  ["/ecommerce/orders", "Pesanan Marketplace"],
  ["/ecommerce/marketplace", "History Pesanan Marketplace"],
  ["/sales/invoices", "Penjualan"],
  ["/sales/fulfillment", "Picking & Cek Nota"],
  ["/sales/shipping", "Pengiriman"],
  ["/sales/print-station", "Stasiun Cetak Faktur"],
  ["/pharmacy/prescriptions", "Resep Dokter"],
  ["/sales/cashier", "Kasir"],
  ["/pos", "Kasir"],
  ["/sales/shifts", "Shift Kasir & Setoran"],
  ["/sales/returns", "Retur Jual"],
  ["/sales/points", "Cek Point"],
  ["/sales/price-history", "History Harga Jual"],
  ["/sales/deliveries", "Data Pengiriman"],
  ["/sales/payments", "Bayar Piutang"],
  ["/sales/commissions", "Bayar Komisi Sales"],
  ["/sales/incentive", "Insentif Sales"],
  ["/sales/tax-invoices", "Faktur Pajak Keluaran"],
  ["/sales/price-terminal", "Terminal Harga"],
  // Perakitan
  ["/assembly/orders", "Pesanan Perakitan"],
  ["/assembly/process", "Perakitan"],
  ["/assembly/finished", "Proses Jadi"],
  ["/assembly/boms", "Pesanan Perakitan"],
  // Persediaan
  ["/inventory/in", "Item Masuk"],
  ["/inventory/out", "Item Keluar"],
  ["/inventory/transfer-orders", "Pesanan Transfer Item"],
  ["/inventory/transfers", "Transfer Item"],
  ["/inventory/balances", "Kartu Stok"],
  ["/inventory/initial-stock", "Saldo Awal Item"],
  ["/inventory/opname", "Stok Opname"],
  ["/inventory/minimum-stock", "Stok Minimum"],
  ["/inventory/expired", "Obat Kadaluarsa (ED)"],
  ["/inventory/quarantine", "Karantina Stok"],
  ["/inventory/rack-tasks", "Daftar Item"],
  ["/inventory/destructions", "Pemusnahan & Berita Acara"],
  ["/inventory/batch-trace", "Penelusuran Batch / Recall"],
  ["/inventory/temperature", "Log Suhu Gudang (CDOB)"],
  ["/inventory/fix-balance", "Proses Perbaikan Saldo"],
  ["/inventory/cost-correction", "Koreksi Nilai Persediaan"],
  ["/inventory/serial-history", "Riwayat Serial"],
  // Akuntansi
  ["/accounting/accounts", "Perkiraan"],
  ["/accounting/cash-in", "Kas Masuk"],
  ["/accounting/cash-out", "Kas Keluar"],
  ["/accounting/cash-transfer", "Kas Transfer"],
  ["/accounting/journals", "Jurnal"],
  ["/accounting/trial-balance", "Laporan Neraca Saldo"],
  ["/accounting/ledger", "Buku Besar"],
  ["/accounting/profit-and-loss", "Laporan Laba/Rugi"],
  ["/accounting/balance-sheet", "Laporan Neraca"],
  ["/accounting/deposits/supplier", "Deposit Supplier"],
  ["/accounting/deposits/customer", "Deposit Pelanggan"],
  ["/accounting/deposits/balance", "Deposit Saldo"],
  ["/accounting/assets/groups", "Grup Aset"],
  ["/accounting/assets/depreciation", "Proses Penyusutan"],
  ["/accounting/assets", "Data Aset"],
  ["/accounting/yearly-closing", "Proses Tahun"],
  ["/accounting/initial-balance", "Saldo Awal Akuntansi"],
  ["/accounting/account-settings", "Setting Akun"],
  ["/accounting/audit-notes", "Catatan Transaksi"],
  // Laporan
  ["/reports/sales", "Laporan Penjualan (Excel)"],
  ["/reports/inventory", "Laporan Persediaan (Excel)"],
  ["/reports/regulatory", "Laporan Regulasi (e-Report / SIPNAP)"],
  ["/reports/aging", "Umur Piutang / Hutang"],
  ["/reports/consolidated", "Konsolidasi Owner"],
  ["/reports", "Menu Laporan"],
  // Pengaturan
  ["/settings/roles", "User Manajemen"],
  ["/settings/mobile-access", "User Manajemen"],
  ["/settings/users", "User Manajemen"],
  ["/settings/theme", "Pengaturan Tema"],
  ["/settings/general", "Pengaturan Umum"],
  ["/settings/company", "Data Perusahaan"],
  ["/settings/business-units", "Unit Usaha & Cabang"],
  ["/settings/ppob", "Setting PPOB (Pulsa, Listrik, dan lainnya)"],
  ["/settings/marketplace", "Setting Marketplace (Omnichannel)"],
  ["/settings/payment-gateway", "Setting Payment Gateway (E-Money)"],
  ["/settings/printer", "Mini Printer"],
  ["/settings/numbering", "Pengaturan Nomor Transaksi dan Master"],
  ["/settings/audit-logs", "Akses Log Aktivitas"],
  ["/settings/login-activity", "Aktivitas Login"],
  ["/settings/whatsapp", "Persetujuan & WhatsApp"],
  ["/settings/open-modules", "Akses Daftar Modul Terbuka"],
  ["/settings/import", "Import Data"],
  ["/settings/database", "Restore Database"],
  ["/settings/system-info", "Informasi Sistem"],
].sort((a, b) => b[0].length - a[0].length) as [string, string][];

// Halaman isian: butuh hak "Tambah", bukan hanya "Buka".
const CREATE_PAGES = ["/sales/returns/new", "/sales/returns/mode1", "/sales/returns/mode2"];

// Halaman yang belum berfungsi: tidak ada di menu, dan alamatnya hanya menampilkan pemberitahuan.
const UNAVAILABLE = ["/pos", "/settings/ppob", "/settings/marketplace", "/settings/payment-gateway", "/settings/printer", "/settings/theme", "/settings/open-modules"];
export const isUnavailablePath = (path: string) => UNAVAILABLE.some((x) => path === x || path.startsWith(x + "/"));

export function moduleForPath(path: string): string | null {
  const clean = path.split("?")[0];
  for (const [prefix, mod] of PAGE_MODULES) {
    if (clean === prefix || clean.startsWith(prefix + "/")) return mod;
  }
  return null;
}

type ModulePerm = { module: string; can_open: boolean; can_create: boolean; can_edit: boolean; can_delete: boolean };

/** Hak akses halaman pengguna yang sedang login (dibaca dari /auth/me). */
export function useAccess() {
  const user = useAuthStore((s) => s.user);
  const roles = (user?.roles || []).map((r) => r.toUpperCase());
  const isSuper = roles.includes("SUPERADMIN") || roles.includes("SUPER ADMIN") || !!user?.is_owner;

  const { data, isLoading } = useQuery({
    queryKey: ["auth-me-access", user?.id, user?.company_id],
    queryFn: async () => (await api.get("/auth/me")).data?.data,
    enabled: !!user && !isSuper,
    staleTime: 60_000,
  });

  const open = new Map<string, ModulePerm>();
  for (const p of ((data?.module_permissions as ModulePerm[]) || [])) {
    // Satu pengguna bisa punya beberapa kelompok: hak digabung (salah satu boleh → boleh)
    const prev = open.get(p.module);
    open.set(p.module, prev ? {
      ...prev,
      can_open: prev.can_open || p.can_open,
      can_create: prev.can_create || p.can_create,
      can_edit: prev.can_edit || p.can_edit,
      can_delete: prev.can_delete || p.can_delete,
    } : p);
  }

  const ready = isSuper || (!isLoading && !!data);
  const canOpenPath = (path: string) => {
    if (isSuper) return true;
    const mod = moduleForPath(path);
    if (!mod) return true;
    if (!ready) return false;
    const p = open.get(mod);
    if (CREATE_PAGES.some((x) => path === x || path.startsWith(x + "/"))) return !!p?.can_open && !!p.can_create;
    return !!p?.can_open;
  };
  const can = (module: string, action: "open" | "create" | "edit" | "delete" = "open") =>
    isSuper || !!(open.get(module) as any)?.["can_" + action];

  return { ready, isSuper, canOpenPath, can, moduleForPath };
}
