"use client";

import React, { useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  ChevronLeft,
  Bell,
  ChevronDown,
  LogOut,
  Menu,
  Building,
  User,
  Shield,
  Search,
  Sparkles,
} from "lucide-react";
import { useAuthStore } from "@/lib/auth-store";
import { useGoBack } from "@/lib/navigation";
import { UnitSwitcher } from "./UnitSwitcher";
import { ChangePasswordForm } from "./ChangePassword";
import AlertBell from "./AlertBell";
import FulfillmentNotifier from "./FulfillmentNotifier";
import { AccountSecurityModal, SecurityNotice } from "./AccountSecurity";

export const Header: React.FC<{ onToggleSidebar: () => void }> = ({ onToggleSidebar }) => {
  const pathname = usePathname();
  const router = useRouter();
  const { user, logout } = useAuthStore();
  const [userDropdownOpen, setUserDropdownOpen] = useState(false);
  const [pwOpen, setPwOpen] = useState(false);
  const [secOpen, setSecOpen] = useState(false);

  // Determine current page title & category
  let pageTitle = "Dashboard";
  let pageCategory = "Home";
  let hasBack = false;
  let backHref = "/dashboard";

  if (pathname.includes("/master/items/new") || pathname === "/itemad") {
    pageTitle = "Tambah Item Baru";
    pageCategory = "Master Data";
    hasBack = true;
    backHref = "/master/items";
  } else if (pathname.includes("/master/items/") && pathname.includes("/edit")) {
    pageTitle = "Ubah Data Item";
    pageCategory = "Master Data";
    hasBack = true;
    backHref = "/master/items";
  } else if (pathname.includes("/master/items")) {
    pageTitle = "Daftar Item & Harga";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/inventory/stock-card") || pathname === "/kartustok") {
    pageTitle = "Kartu Stok (Ledger Mutasi)";
    pageCategory = "Gudang & Inventori";
  } else if (pathname.includes("/master/datasheet") || pathname === "/datasheet") {
    pageTitle = "Datasheet & Spesifikasi";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/suppliers") || pathname === "/listsupp") {
    pageTitle = "Daftar Supplier (Pemasok)";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/customers")) {
    pageTitle = "Daftar Pelanggan (Pasien)";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/sales-reps")) {
    pageTitle = "Daftar Sales Representative";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/customer-groups")) {
    pageTitle = "Daftar Grup Pelanggan";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/territories")) {
    pageTitle = "Daftar Wilayah";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/sub-territories")) {
    pageTitle = "Daftar Sub Wilayah";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/discounts/periodic")) {
    pageTitle = "Diskon Periode";
    pageCategory = "Diskon & Promosi";
  } else if (pathname.includes("/master/promotions/periodic")) {
    pageTitle = "Periode Promosi";
    pageCategory = "Diskon & Promosi";
  } else if (pathname.includes("/master/promotions/tebus-murah")) {
    pageTitle = "Periode Tebus Murah";
    pageCategory = "Diskon & Promosi";
  } else if (pathname.includes("/master/customer-points")) {
    pageTitle = "Setting Point Pelanggan";
    pageCategory = "Master Data Depo";
  } else if (pathname.startsWith("/assembly/boms")) {
    pageTitle = "Resep Perakitan (BOM)";
    pageCategory = "PERAKITAN";
  } else if (pathname.includes("/master/racks")) {
    pageTitle = "Daftar Rak";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/units")) {
    pageTitle = "Daftar Satuan (Units)";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/brands")) {
    pageTitle = "Daftar Merek (Brand)";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/categories")) {
    pageTitle = "Daftar Jenis (Kategori)";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/sub-categories")) {
    pageTitle = "Daftar Sub Jenis";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/variants") || pathname === "/listvarian") {
    pageTitle = "Daftar Varian";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/banks") || pathname === "/listbank") {
    pageTitle = "Daftar Rekening Bank";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/sp-types")) {
    pageTitle = "Daftar Jenis SP (BPOM)";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/e-money") || pathname === "/listemoney") {
    pageTitle = "Daftar E-Money & QRIS";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/shipping-fees") || pathname === "/listongkir") {
    pageTitle = "Daftar Ongkos Kirim (Ongkir)";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/master/warehouses") || pathname === "/listdept") {
    pageTitle = "Daftar Gudang / Departemen";
    pageCategory = "Master Data Depo";
  } else if (pathname.includes("/pharmacy/prescriptions")) {
    pageTitle = "Resep Dokter";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/shifts")) {
    pageTitle = "Shift Kasir & Setoran";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/purchasing/suggestions")) {
    pageTitle = "Usulan Pembelian";
    pageCategory = "Pembelian";
  } else if (pathname.startsWith("/inventory/rack-tasks")) {
    pageTitle = "Tugas & Riwayat Rak";
    pageCategory = "Persediaan";
  } else if (pathname.startsWith("/inventory/quarantine")) {
    pageTitle = "Karantina Stok";
    pageCategory = "Persediaan";
  } else if (pathname.startsWith("/inventory/minimum-stock")) {
    pageTitle = "Stok Minimum";
    pageCategory = "Persediaan";
  } else if (pathname.startsWith("/inventory/cost-correction")) {
    pageTitle = "Koreksi Nilai Persediaan";
    pageCategory = "Persediaan";
  } else if (pathname.startsWith("/inventory/fix-balance")) {
    pageTitle = "Pemeriksaan Saldo";
    pageCategory = "Persediaan";
  } else if (pathname.startsWith("/inventory/serial-history")) {
    pageTitle = "Riwayat Batch";
    pageCategory = "Persediaan";
  } else if (pathname.startsWith("/inventory/initial-stock")) {
    pageTitle = "Saldo Awal";
    pageCategory = "Persediaan";
  } else if (pathname.startsWith("/inventory/expired")) {
    pageTitle = "Obat Kadaluarsa (ED)";
    pageCategory = "Persediaan";
  } else if (pathname.startsWith("/inventory/out")) {
    pageTitle = "Item Keluar";
    pageCategory = "Persediaan";
  } else if (pathname.includes("/inventory/destructions")) {
    pageTitle = "Pemusnahan & Berita Acara";
    pageCategory = "Persediaan";
  } else if (pathname.includes("/inventory/batch-trace")) {
    pageTitle = "Penelusuran Batch / Recall";
    pageCategory = "Persediaan";
  } else if (pathname.includes("/inventory/temperature")) {
    pageTitle = "Log Suhu Gudang";
    pageCategory = "Persediaan";
  } else if (pathname.includes("/reports/aging")) {
    pageTitle = "Umur Piutang / Hutang";
    pageCategory = "Laporan";
  } else if (pathname.includes("/reports/consolidated")) {
    pageTitle = "Konsolidasi Owner";
    pageCategory = "Laporan";
  } else if (pathname.includes("/reports/regulatory")) {
    pageTitle = "Laporan Regulasi (e-Report / e-WAS / SIPNAP)";
    pageCategory = "Laporan";
  } else if (pathname.includes("/settings/business-units")) {
    pageTitle = "Unit Usaha & Cabang";
    pageCategory = "Pengaturan";
  } else if (pathname.includes("/pos")) {
    pageTitle = "Kasir POS & Resep";
    pageCategory = "Transaksi Kasir";
  } else if (pathname.includes("/purchasing/orders/new")) {
    pageTitle = "Pesanan Pembelian Baru (PO)";
    pageCategory = "Pembelian";
    hasBack = true;
    backHref = "/purchasing/orders";
  } else if (pathname.includes("/purchasing/orders")) {
    pageTitle = "Pesanan Pembelian (PO)";
    pageCategory = "Pembelian";
  } else if (pathname.includes("/purchasing/invoices/new")) {
    pageTitle = "Faktur Penerimaan Barang Baru";
    pageCategory = "Pembelian";
    hasBack = true;
    backHref = "/purchasing/invoices";
  } else if (pathname.includes("/purchasing/invoices")) {
    pageTitle = "Faktur Penerimaan Barang";
    pageCategory = "Pembelian";
  } else if (pathname.includes("/purchasing/returns")) {
    pageTitle = "Retur Pembelian";
    pageCategory = "Pembelian";
  } else if (pathname.includes("/purchasing/price-history")) {
    pageTitle = "Riwayat Harga Beli";
    pageCategory = "Pembelian";
  } else if (pathname.includes("/purchasing/tax-invoices")) {
    pageTitle = "Faktur Pajak Masukan";
    pageCategory = "Pembelian";
  } else if (pathname.includes("/purchasing/payments/bg-check-status") || pathname.includes("/purchasing/bg-cek-status")) {
    pageTitle = "Status Cek / BG Pembelian";
    pageCategory = "Keuangan";
  } else if (pathname.includes("/purchasing/payments/new")) {
    pageTitle = "Bayar Hutang Baru";
    pageCategory = "Pembelian";
    hasBack = true;
    backHref = "/purchasing/payments";
  } else if (pathname.includes("/purchasing/payments")) {
    pageTitle = "Pembayaran Hutang Pemasok";
    pageCategory = "Keuangan";
  } else if (pathname.includes("/sales/orders")) {
    pageTitle = "Pesanan Penjualan (SO)";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/print-station")) {
    pageTitle = "Stasiun Cetak Faktur";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/shipping")) {
    pageTitle = "Pengiriman Barang";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/fulfillment")) {
    pageTitle = "Picking & Pengecekan Nota";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/invoices")) {
    pageTitle = "Faktur Penjualan (Grosir)";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/cashier")) {
    pageTitle = "Kasir POS & Resep";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/returns")) {
    pageTitle = "Retur Penjualan";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/points/fix")) {
    pageTitle = "Perbaikan Poin Pelanggan";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/points")) {
    pageTitle = "Poin Pelanggan";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/price-history")) {
    pageTitle = "Riwayat Harga Jual";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/deliveries")) {
    pageTitle = "Pengiriman & Ekspedisi";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/payments/bg-check-status")) {
    pageTitle = "Status Cek / BG Penjualan";
    pageCategory = "Keuangan";
  } else if (pathname.includes("/sales/payments")) {
    pageTitle = "Pelunasan Piutang Pelanggan";
    pageCategory = "Keuangan";
  } else if (pathname.includes("/sales/incentive")) {
    pageTitle = "Insentif & Target Sales";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/tax-invoices")) {
    pageTitle = "Faktur Pajak Keluaran";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/tax-export")) {
    pageTitle = "Ekspor Pajak (Coretax)";
    pageCategory = "Penjualan";
  } else if (pathname.includes("/sales/price-terminal")) {
    pageTitle = "Terminal Cek Harga";
    pageCategory = "Penjualan";
  } else if (pathname.startsWith("/assembly/orders")) {
    pageTitle = "Perintah Perakitan";
    pageCategory = "Perakitan";
  } else if (pathname.startsWith("/assembly/process")) {
    pageTitle = "Proses Perakitan";
    pageCategory = "Perakitan";
  } else if (pathname.startsWith("/assembly/finished")) {
    pageTitle = "Hasil Perakitan";
    pageCategory = "Perakitan";
  } else if (pathname.startsWith("/inventory/in")) {
    pageTitle = "Item Masuk";
    pageCategory = "Persediaan";
  } else if (pathname.startsWith("/inventory/transfer-orders")) {
    pageTitle = "Order Transfer Gudang";
    pageCategory = "Persediaan";
  } else if (pathname.includes("/inventory/balances")) {
    pageTitle = "Stok & Nilai Barang Gudang";
    pageCategory = "Gudang & Inventori";
  } else if (pathname.includes("/inventory/opname")) {
    pageTitle = "Stok Opname Fisik";
    pageCategory = "Gudang & Inventori";
  } else if (pathname.includes("/inventory/transfers")) {
    pageTitle = "Transfer Antar Gudang";
    pageCategory = "Gudang & Inventori";
  } else if (pathname.includes("/accounting/accounts")) {
    pageTitle = "Bagan Akun (Chart of Accounts)";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/cash-in")) {
    pageTitle = "Kas Masuk";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/cash-out")) {
    pageTitle = "Kas Keluar";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/cash-transfer")) {
    pageTitle = "Transfer Kas / Bank";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/journals")) {
    pageTitle = "Jurnal Pembukuan";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/ledger")) {
    pageTitle = "Buku Besar (General Ledger)";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/trial-balance")) {
    pageTitle = "Neraca Saldo";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/profit-and-loss")) {
    pageTitle = "Laporan Laba Rugi";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/balance-sheet")) {
    pageTitle = "Laporan Neraca";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/deposits/supplier")) {
    pageTitle = "Deposit Pemasok";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/deposits/customer")) {
    pageTitle = "Deposit Pelanggan";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/deposits/balance")) {
    pageTitle = "Saldo Deposit";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/assets/groups")) {
    pageTitle = "Golongan Aset Tetap";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/assets/depreciation")) {
    pageTitle = "Penyusutan Aset Tetap";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/assets") || pathname.includes("/accounting/fixed-assets")) {
    pageTitle = "Daftar Aset Tetap";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/yearly-closing")) {
    pageTitle = "Tutup Buku Tahunan";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/initial-balance/accounts")) {
    pageTitle = "Saldo Awal Akun";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/initial-balance/payables")) {
    pageTitle = "Saldo Awal Hutang";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/initial-balance/receivables")) {
    pageTitle = "Saldo Awal Piutang";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/account-settings")) {
    pageTitle = "Pengaturan Akun Default";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/accounting/audit-notes")) {
    pageTitle = "Catatan Audit Akuntansi";
    pageCategory = "Akuntansi";
  } else if (pathname.includes("/reports")) {
    pageTitle = "Laporan & Analitik Bisnis";
    pageCategory = "Laporan";
  } else if (pathname.includes("/ecommerce")) {
    pageTitle = "Integrasi E-Commerce";
    pageCategory = "Marketplace";
  } else if (pathname.includes("/settings")) {
    pageTitle = "Pengaturan Sistem";
    pageCategory = "Pengaturan";
  }

  const initialLetter = (user?.full_name || user?.username || "David").charAt(0).toUpperCase();

  const goBackHeader = useGoBack(backHref);

  return (
    <>
      <AccountSecurityModal open={secOpen} onClose={() => setSecOpen(false)} />
      <SecurityNotice />
      {pwOpen && (
        <div className="fixed inset-0 z-[150] flex items-center justify-center bg-black/50 p-4">
          <ChangePasswordForm onClose={() => setPwOpen(false)} />
        </div>
      )}
    <header className="print:hidden h-13 sm:h-14 bg-white/95 backdrop-blur-md border-b border-slate-200/80 sticky top-0 z-30 flex items-center justify-between px-3 sm:px-6 select-none shadow-[0_1px_3px_rgba(0,0,0,0.02)] shrink-0 py-1.5">
      {/* Left: Hamburger + Modern Breadcrumb Title */}
      <div className="flex items-center gap-2.5 min-w-0">
        <button
          onClick={onToggleSidebar}
          className="p-1.5 rounded-lg text-slate-600 hover:bg-slate-100 hover:text-slate-900 transition shrink-0"
          aria-label="Toggle Menu"
          title="Buka / Tutup Sidebar Menu"
        >
          <Menu className="w-5 h-5" />
        </button>

        {hasBack ? (
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={goBackHeader}
              className="p-1.5 rounded-lg text-slate-500 hover:text-slate-900 hover:bg-slate-100 transition shrink-0"
              title="Kembali ke halaman sebelumnya"
            >
              <ChevronLeft className="w-5 h-5" />
            </button>
            <div className="min-w-0 flex flex-col justify-center py-0.5">
              <Link
                href={backHref}
                className="text-[10px] uppercase font-extrabold text-slate-400 hover:text-emerald-700 tracking-wider block transition leading-tight pt-0.5"
                title="Kembali ke halaman sebelumnya"
              >
                {pageCategory} &bull; Kembali
              </Link>
              <h1 className="text-sm sm:text-base font-bold text-slate-900 tracking-tight truncate leading-snug mt-0.5">
                {pageTitle}
              </h1>
            </div>
          </div>
        ) : (
          <div className="min-w-0 flex flex-col justify-center py-0.5">
            <span className="text-[10px] uppercase font-extrabold text-slate-400 tracking-wider block leading-tight pt-0.5">
              {pageCategory}
            </span>
            <h1 className="text-sm sm:text-base font-bold text-slate-900 tracking-tight truncate leading-snug mt-0.5">
              {pageTitle}
            </h1>
          </div>
        )}
      </div>

      {/* Right Controls: Branch Badge, Bell, User Profile */}
      <div className="flex items-center gap-2.5 sm:gap-4 shrink-0">
        {/* Unit usaha (PBF / Apotek) & cabang aktif */}
        <UnitSwitcher />

        {/* Notification Bell */}
        <AlertBell />
        <FulfillmentNotifier />

        {/* User Profile Pill & Dropdown */}
        <div className="relative">
          <button
            onClick={() => setUserDropdownOpen(!userDropdownOpen)}
            className="flex items-center gap-2 pl-1.5 pr-2 py-1 rounded-full hover:bg-slate-100 transition border border-transparent hover:border-slate-200"
          >
            <div className="w-7 h-7 rounded-full bg-[#064e3b] text-emerald-300 font-bold flex items-center justify-center text-xs shadow-xs border border-emerald-500/30">
              {initialLetter}
            </div>
            <div className="text-left hidden sm:block">
              <span className="text-xs font-bold text-slate-800 block leading-tight">
                {user?.full_name?.split(" ")[0] || "David"}
              </span>
              <span className="text-[9px] font-bold text-emerald-700 uppercase block">
                {user?.roles?.[0] || "SUPER ADMIN"}
              </span>
            </div>
            <ChevronDown className="w-3.5 h-3.5 text-slate-400" />
          </button>

          {/* User Dropdown Menu */}
          {userDropdownOpen && (
            <div className="absolute right-0 mt-2 w-52 bg-white rounded-xl shadow-xl border border-slate-200/80 py-1.5 z-50 text-xs">
              <div className="px-3.5 py-2 border-b border-slate-100">
                <p className="font-bold text-slate-800 text-xs">{user?.full_name || "David"}</p>
                <p className="text-[11px] text-slate-400 font-mono mt-0.5">{user?.username || "admin"}</p>
                <span className="inline-block mt-1 bg-emerald-50 text-emerald-800 font-semibold text-[9px] px-1.5 py-0.2 rounded border border-emerald-200 uppercase">
                  {user?.roles?.[0] || "SUPER ADMIN"}
                </span>
              </div>

              <Link
                href="/settings/company"
                onClick={() => setUserDropdownOpen(false)}
                className="flex items-center gap-2 px-3.5 py-2 hover:bg-slate-50 text-slate-700 font-medium transition"
              >
                <Building className="w-3.5 h-3.5 text-slate-400" />
                <span>Profil Perusahaan</span>
              </Link>
              <Link
                href="/settings/users"
                onClick={() => setUserDropdownOpen(false)}
                className="flex items-center gap-2 px-3.5 py-2 hover:bg-slate-50 text-slate-700 font-medium transition"
              >
                <Shield className="w-3.5 h-3.5 text-slate-400" />
                <span>Manajemen Hak Akses</span>
              </Link>

              <button
                onClick={() => {
                  setUserDropdownOpen(false);
                  setPwOpen(true);
                }}
                className="w-full flex items-center gap-2 px-3.5 py-2 hover:bg-slate-50 text-slate-700 font-medium transition"
              >
                <Shield className="w-3.5 h-3.5 text-slate-400" />
                <span>Ganti Password</span>
              </button>
              <button
                onClick={() => {
                  setUserDropdownOpen(false);
                  setSecOpen(true);
                }}
                className="w-full flex items-center gap-2 px-3.5 py-2 hover:bg-slate-50 text-slate-700 font-medium transition"
              >
                <Shield className="w-3.5 h-3.5 text-slate-400" />
                <span>Keamanan Akun</span>
              </button>

              <div className="border-t border-slate-100 my-1"></div>

              <button
                onClick={() => {
                  setUserDropdownOpen(false);
                  logout();
                }}
                className="w-full flex items-center gap-2 px-3.5 py-2 hover:bg-rose-50 text-rose-600 font-semibold transition"
              >
                <LogOut className="w-3.5 h-3.5 text-rose-500" />
                <span>Keluar dari Sistem</span>
              </button>
            </div>
          )}
        </div>
      </div>
    </header>
    </>
  );
};
