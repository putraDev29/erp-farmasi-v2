"use client";

import React, { useState, useEffect } from "react";
import { useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  Search,
  Camera,
  Printer,
  ExternalLink,
  RotateCcw,
  Calendar,
  Warehouse as WarehouseIcon,
  CheckCircle2,
  Package,
  FileText,
} from "lucide-react";
import { api, formatCurrency, formatDate , formatDateOnly } from "@/lib/api";
import { BarcodeScannerModal } from "@/components/common/BarcodeScannerModal";
import { BarcodeImage } from "@/components/common/BarcodeImage";
import { openTablePdf } from "@/lib/tablePdf";

/** Label tipe transaksi kartu stok (Bahasa Indonesia). */
const DOC_TYPE_LABEL: Record<string, string> = {
  OPENING: "Stok Awal",
  PURCHASE: "Pembelian",
  PURCHASE_CANCEL: "Batal Pembelian",
  PURCHASE_RETURN: "Retur Pembelian",
  PURCHASE_RETURN_REJECT: "Retur Pembelian Ditolak",
  SALE: "Penjualan",
  SALE_INVOICE: "Penjualan",
  SALE_VOID: "Batal Penjualan",
  SALES_ORDER: "Pesanan Penjualan",
  SALES_DELIVERY: "Pengiriman Penjualan",
  SALES_RETURN: "Retur Penjualan",
  SALE_RETURN: "Retur Penjualan",
  SALES_RETURN_VOID: "Batal Retur Penjualan",
  TRANSFER_IN: "Transfer Masuk",
  TRANSFER_OUT: "Transfer Keluar",
  ITEM_IN: "Barang Masuk",
  ITEM_OUT: "Barang Keluar",
  OPNAME: "Stok Opname",
  CARD_FIX: "Pelengkapan Kartu Stok",
  ADJUSTMENT: "Penyesuaian Stok",
  ASSEMBLY_IN: "Perakitan Masuk",
  ASSEMBLY_OUT: "Perakitan Keluar",
  ASSEMBLY_FIN: "Hasil Perakitan",
  FAKTUR: "Faktur",
};
const docTypeLabel = (t?: string) =>
  t ? DOC_TYPE_LABEL[t] || t.replace(/_/g, " ").toLowerCase().replace(/\b\w/g, (c) => c.toUpperCase()) : "-";

// Nomor batch buatan sistem (stok awal migrasi / penerimaan tanpa batch) bukan batch asli: dikosongkan di kartu stok.
const PLACEHOLDER_BATCH = ["MIGRASI", "DEFAULT"];
const realBatch = (b?: string) => (b && !PLACEHOLDER_BATCH.includes(b.trim().toUpperCase()) ? b : "");

export default function StockCardPage() {
  const router = useRouter();
  const [productCodeInput, setProductCodeInput] = useState("");
  const [selectedProduct, setSelectedProduct] = useState<any>(null);
  const [warehouseID, setWarehouseID] = useState("all"); // "all" = Semua Gudang
  // Urutan tabel: default waktu input terakhir di paling atas
  const [sortOrder, setSortOrder] = useState("time_desc");
  // Default periode: bulan & tahun berjalan ("" = semua bulan)
  const [selectedMonth, setSelectedMonth] = useState(() => String(new Date().getMonth() + 1).padStart(2, "0"));
  const [selectedYear, setSelectedYear] = useState(() => String(new Date().getFullYear()));
  const [isScannerOpen, setIsScannerOpen] = useState(false);
  const [isItemPickerOpen, setIsItemPickerOpen] = useState(false);
  const [pickerSearch, setPickerSearch] = useState("");
  // Barang yang cocok dengan label ED hasil scan (bila lebih dari satu, user memilih)
  const [labelMatches, setLabelMatches] = useState<any[] | null>(null);
  const [selectedMovement, setSelectedMovement] = useState<any>(null);
  const [barcodePreview, setBarcodePreview] = useState<any>(null);

  const months = [
    { value: "01", label: "Januari" },
    { value: "02", label: "Februari" },
    { value: "03", label: "Maret" },
    { value: "04", label: "April" },
    { value: "05", label: "Mei" },
    { value: "06", label: "Juni" },
    { value: "07", label: "Juli" },
    { value: "08", label: "Agustus" },
    { value: "09", label: "September" },
    { value: "10", label: "Oktober" },
    { value: "11", label: "November" },
    { value: "12", label: "Desember" },
  ];

  // Fetch warehouses
  const { data: warehouses = [] } = useQuery({
    queryKey: ["warehouses"],
    queryFn: async () => {
      const res = await api.get("/warehouses");
      return res.data?.data || [];
    },
  });

  // Fetch all products for selector / auto-complete
  const { data: products = [] } = useQuery({
    queryKey: ["all-products-for-stock-card"],
    queryFn: async () => {
      const res = await api.get("/products?page_size=200");
      return res.data?.data?.items || [];
    },
  });

  // Pencarian di jendela pilih obat ke server (daftar awal hanya 200 item, padahal master bisa ribuan)
  const [pickerDebounced, setPickerDebounced] = useState("");
  useEffect(() => {
    const h = setTimeout(() => setPickerDebounced(pickerSearch.trim()), 300);
    return () => clearTimeout(h);
  }, [pickerSearch]);
  const { data: pickerResults = [], isFetching: pickerLoading } = useQuery({
    queryKey: ["stock-card-picker", pickerDebounced],
    queryFn: async () => {
      const res = await api.get(`/products?search=${encodeURIComponent(pickerDebounced)}&page_size=50`);
      return res.data?.data?.items || [];
    },
    enabled: isItemPickerOpen && !labelMatches,
  });

  // Set default product if none selected
  useEffect(() => {
    if (products.length > 0 && !selectedProduct) {
      setSelectedProduct(products[0]);
      setProductCodeInput(products[0].code);
    }
  }, [products, selectedProduct]);

  // Stock movements query
  const { data: rawMovements = [], isLoading } = useQuery({
    queryKey: ["stock-movements", selectedProduct?.id, warehouseID],
    queryFn: async () => {
      if (!selectedProduct?.id) return [];
      let url = `/inventory/stock-card?product_id=${selectedProduct.id}`;
      if (warehouseID && warehouseID !== "all") url += `&warehouse_id=${warehouseID}`;
      const res = await api.get(url);
      return res.data?.data || [];
    },
    enabled: Boolean(selectedProduct?.id),
  });

  // Saldo berjalan dihitung urut kronologis dulu (sebelum diurutkan untuk tampilan).
  // Satu gudang: pakai saldo per gudang dari server. Semua gudang: saldo gabungan.
  const isAllWarehouse = !warehouseID || warehouseID === "all";
  // Rentang periode (bulan/tahun). Bulan kosong = satu tahun penuh.
  const yearNum = Number(selectedYear) || new Date().getFullYear();
  const periodStart = selectedMonth ? new Date(yearNum, Number(selectedMonth) - 1, 1) : new Date(yearNum, 0, 1);
  const periodEnd = selectedMonth ? new Date(yearNum, Number(selectedMonth), 1) : new Date(yearNum + 1, 0, 1);

  const { movements, saldoAwal, saldoAkhir } = React.useMemo(() => {
    const ts = (m: any) => new Date(m.created_at).getTime() || 0;
    const chrono = [...(rawMovements as any[])].sort((a, b) => ts(a) - ts(b));
    let run = 0;
    const all = chrono.map((m, i) => {
      const q = Number(m.qty || 0);
      run += m.movement_type === "IN" ? q : m.movement_type === "OUT" ? -q : 0;
      return { ...m, _seq: i, _ts: ts(m), _saldo: isAllWarehouse ? run : Number(m.balance_after || 0) };
    });
    const startMs = periodStart.getTime();
    const endMs = periodEnd.getTime();
    const before = all.filter((m) => m._ts < startMs);
    const withSaldo = all.filter((m) => m._ts >= startMs && m._ts < endMs);
    const awal = before.length ? before[before.length - 1]._saldo : 0;
    const akhir = withSaldo.length ? withSaldo[withSaldo.length - 1]._saldo : awal;
    const txt = (v: any) => String(v || "");
    const cmp: Record<string, (a: any, b: any) => number> = {
      time_desc: (a, b) => b._seq - a._seq,
      time_asc: (a, b) => a._seq - b._seq,
      doc_asc: (a, b) => txt(a.doc_no).localeCompare(txt(b.doc_no), "id", { numeric: true }) || b._seq - a._seq,
      doc_desc: (a, b) => txt(b.doc_no).localeCompare(txt(a.doc_no), "id", { numeric: true }) || b._seq - a._seq,
      name_asc: (a, b) => txt(a.product?.name).localeCompare(txt(b.product?.name), "id") || b._seq - a._seq,
      name_desc: (a, b) => txt(b.product?.name).localeCompare(txt(a.product?.name), "id") || b._seq - a._seq,
    };
    return { movements: withSaldo.sort(cmp[sortOrder] || cmp.time_desc), saldoAwal: awal, saldoAkhir: akhir };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [rawMovements, isAllWarehouse, sortOrder, selectedMonth, selectedYear]);

  // Calculate totals
  let totalMasuk = 0;
  let totalKeluar = 0;
  movements.forEach((m: any) => {
    if (m.movement_type === "IN") {
      totalMasuk += Number(m.qty || 0);
    } else if (m.movement_type === "OUT") {
      totalKeluar += Number(m.qty || 0);
    }
  });

  // Handle scanned barcode from HP Camera or hardware scanner
  const handleBarcodeScanned = async (scannedCode: string) => {
    const raw = scannedCode.trim();
    // Label ED (YYMMDDBATCH, atau bentuk lama BATCH/YYMMDD): cari barang pemilik batch & ED itu.
    // Kode / barcode barang yang persis sama selalu didahulukan.
    const low = raw.toLowerCase();
    const exact = products.some((p: any) => [p.barcode, p.code, p.sku].some((v) => v && String(v).toLowerCase() === low));
    const slashLabel = /^[^/]+\/\d{6}$/.test(raw);
    if (!exact && (slashLabel || /^\d{2}(0[1-9]|1[0-2])(0[1-9]|[12]\d|3[01])[A-Za-z0-9.-]+$/.test(raw))) {
      let found: any[] = [];
      try {
        const res = await api.get(`/inventory/stock-card/by-label?label=${encodeURIComponent(raw)}`);
        found = res.data?.data || [];
      } catch (e: any) {
        alert(e?.response?.data?.message || "Gagal mencari label ED.");
        return;
      }
      if (found.length === 1) {
        setSelectedProduct(found[0]);
        setProductCodeInput(found[0].code);
        setSelectedMovement(null);
      } else if (found.length > 1) {
        setLabelMatches(found);
        setPickerSearch("");
        setIsItemPickerOpen(true);
      } else {
        setProductCodeInput(scannedCode);
        alert(`Batch & ED pada label "${scannedCode}" tidak ditemukan.`);
      }
      return;
    }
    // Label ED lama (KODE/BATCH/YYMMDD): ambil kode item di bagian depan
    const cleanCode = (raw.split("/").length === 3 ? raw.split("/")[0] : raw).toLowerCase();
    const match = products.find(
      (p: any) =>
        (p.barcode && p.barcode.toLowerCase() === cleanCode) ||
        (p.code && p.code.toLowerCase() === cleanCode) ||
        (p.sku && p.sku.toLowerCase() === cleanCode) ||
        p.name.toLowerCase().includes(cleanCode)
    );

    if (match) {
      setSelectedProduct(match);
      setProductCodeInput(match.code);
      setSelectedMovement(null);
      return;
    }
    // Tidak ada di 200 item pertama: cari ke seluruh master
    let hits: any[] = [];
    try {
      const res = await api.get(`/products?search=${encodeURIComponent(cleanCode)}&page_size=20`);
      hits = res.data?.data?.items || [];
    } catch {
      /* diabaikan: dianggap tidak ketemu */
    }
    const exactHit = hits.find((p: any) => [p.barcode, p.code, p.sku].some((v) => v && String(v).toLowerCase() === cleanCode));
    if (exactHit || hits.length === 1) {
      const p = exactHit || hits[0];
      setSelectedProduct(p);
      setProductCodeInput(p.code);
      setSelectedMovement(null);
    } else if (hits.length > 1) {
      setLabelMatches(null);
      setPickerSearch(raw);
      setIsItemPickerOpen(true);
    } else {
      setProductCodeInput(scannedCode);
      alert(`Item "${scannedCode}" tidak ditemukan di master item.`);
    }
  };

  // Find product by typed code on Enter
  const handleCodeSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    handleBarcodeScanned(productCodeInput);
  };

  // Resolve target URL for a transaction
  const getTargetUrl = (m: any): string | null => {
    if (!m) return null;
    if (m.target_url) return m.target_url;
    if (m.purchase_id) return `/purchasing/invoices/${m.purchase_id}/edit`;
    if (m.sale_id) return `/sales/invoices/${m.sale_id}/edit`;
    if (m.sales_order_id) return `/sales/orders/${m.sales_order_id}/edit`;

    const docNo = m.doc_no || "";
    const docType = m.doc_type || "";

    if (docType === "PURCHASE" || docNo.startsWith("PI/")) {
      return `/purchasing/invoices?search=${encodeURIComponent(docNo)}`;
    }
    if (docType.includes("PURCHASE_RETURN") || docNo.startsWith("RB/")) {
      return `/purchasing/returns?keyword=${encodeURIComponent(docNo)}`;
    }
    if (docType === "SALE" || docType === "SALE_INVOICE" || docType === "SALE_VOID" || docNo.startsWith("INV/")) {
      return `/sales/invoices?search=${encodeURIComponent(docNo)}`;
    }
    if (docType === "SALES_ORDER" || docNo.startsWith("SO/")) {
      return `/sales/orders?search=${encodeURIComponent(docNo)}`;
    }
    if (docType.includes("SALE_RETURN") || docType.includes("SALES_RETURN") || docNo.startsWith("RS/") || docNo.startsWith("RJ/")) {
      return `/sales/returns?keyword=${encodeURIComponent(docNo)}`;
    }
    if (docType === "SALES_DELIVERY" || docNo.startsWith("SJ/")) {
      return `/sales/deliveries?search=${encodeURIComponent(docNo)}`;
    }
    if (docType === "OPENING" || docNo.startsWith("OP-STK")) {
      return `/inventory/initial-stock`;
    }
    if (docType.includes("TRANSFER") || docNo.startsWith("TF/")) {
      return `/inventory/transfers?search=${encodeURIComponent(docNo)}`;
    }
    if (docType === "ITEM_IN" || docNo.startsWith("IN/")) {
      return `/inventory/in?search=${encodeURIComponent(docNo)}`;
    }
    if (docType === "ITEM_OUT" || docNo.startsWith("OUT/")) {
      return `/inventory/out?search=${encodeURIComponent(docNo)}`;
    }
    if (docType === "OPNAME" || docNo.startsWith("OPN") || docNo.startsWith("SO-STK")) {
      return `/inventory/opname?search=${encodeURIComponent(docNo)}`;
    }
    return null;
  };

  // Cetak langsung PDF dari baris yang sedang tampil (periode, gudang, dan urutan sama dengan layar).
  const printPdf = () => {
    const warehouseLabel = isAllWarehouse
      ? "Semua gudang"
      : (warehouses as any[]).find((w) => String(w.id) === String(warehouseID))?.name || "-";
    const monthLabel = selectedMonth ? months.find((m) => m.value === selectedMonth)?.label || selectedMonth : "Semua bulan";
    void openTablePdf({
      title: "Kartu Stok",
      subtitle: `Obat: ${selectedProduct?.name || "-"} (${selectedProduct?.base_unit?.code || "PCS"})  |  Gudang: ${warehouseLabel}  |  Periode: ${monthLabel} ${selectedYear}\nSaldo awal ${saldoAwal.toFixed(2)}  |  Masuk ${totalMasuk.toFixed(2)}  |  Keluar ${totalKeluar.toFixed(2)}  |  Saldo akhir ${saldoAkhir.toFixed(2)}`,
      footer: `Kartu Stok ${selectedProduct?.name || ""}`,
      landscape: true,
      columns: [
        { title: "No Transaksi", weight: 2.2 },
        { title: "Batch", weight: 1.3 },
        { title: "ED", weight: 1.1 },
        { title: "Gudang", weight: 1.5 },
        { title: "Tanggal", weight: 1.5 },
        { title: "Tipe", weight: 1.4 },
        { title: "Keterangan", weight: 3 },
        { title: "Masuk", weight: 1, align: "R" },
        { title: "Keluar", weight: 1, align: "R" },
        { title: "Saldo", weight: 1.1, align: "R" },
        { title: "Supplier/Pelanggan", weight: 2.2 },
      ],
      rows: (movements as any[]).map((m) => [
        m.doc_no || "-",
        realBatch(m.batch_number) || "-",
        m.expired_date ? formatDateOnly(m.expired_date) : "-",
        m.warehouse?.name || m.branch?.name || "UTAMA",
        formatDate(m.created_at),
        docTypeLabel(m.doc_type),
        m.notes || "-",
        m.movement_type === "IN" ? Number(m.qty || 0).toFixed(2) : "-",
        m.movement_type === "OUT" ? Number(m.qty || 0).toFixed(2) : "-",
        Number(m._saldo || 0).toFixed(2),
        m.party_name || "-",
      ]),
    });
  };

  // Open transaction in the same tab without opening new tab
  const handleOpenTransaction = async (movementToOpen?: any) => {
    let m = movementToOpen || selectedMovement;
    if (!m && movements.length > 0) {
      // Default to first transaction if none explicitly clicked
      m = movements[0];
      setSelectedMovement(m);
    }

    if (!m) {
      alert("Silakan klik / pilih salah satu baris transaksi pada tabel terlebih dahulu.");
      return;
    }

    // Attempt direct ID lookup if not yet populated
    if (!m.target_url && !m.purchase_id && !m.sale_id) {
      if (m.doc_type === "PURCHASE" || (m.doc_no && m.doc_no.startsWith("PI/"))) {
        try {
          const res = await api.get(`/purchases?search=${encodeURIComponent(m.doc_no)}`);
          const purchases = res.data?.data || [];
          const match = purchases.find((p: any) => p.invoice_no === m.doc_no) || purchases[0];
          if (match?.id) {
            router.push(`/purchasing/invoices/${match.id}/edit`);
            return;
          }
        } catch (e) {
          console.error("Gagal membuka faktur pembelian:", e);
        }
      } else if (m.doc_type === "SALE" || m.doc_type === "SALE_INVOICE" || (m.doc_no && m.doc_no.startsWith("INV/"))) {
        try {
          const res = await api.get(`/sales?search=${encodeURIComponent(m.doc_no)}`);
          const sales = res.data?.data?.items || res.data?.data || [];
          const match = sales.find((s: any) => s.invoice_no === m.doc_no) || sales[0];
          if (match?.id) {
            router.push(`/sales/invoices/${match.id}/edit`);
            return;
          }
        } catch (e) {
          console.error("Gagal membuka faktur penjualan:", e);
        }
      }
    }

    const url = getTargetUrl(m);
    if (url) {
      // Navigasi tetap di tab yang sama tanpa membuka tab baru
      router.push(url);
    } else {
      alert(`Detail untuk transaksi "${m.doc_no || docTypeLabel(m.doc_type)}" tidak tersedia.`);
    }
  };

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1 text-xs">
      {/* Top Filter Form Card matching Screenshot */}
      <div className="shrink-0 bg-white border border-slate-200 rounded p-2.5 shadow-2xs space-y-1.5">
        {/* ROW 1: Kode Item + Scan + Keterangan + Gudang */}
        <div className="grid grid-cols-1 md:grid-cols-12 gap-3 items-end">
          {/* Kode Item with Search & Camera Scan buttons */}
          <div className="md:col-span-4">
            <label className="block text-slate-700 font-medium text-[11px] mb-1">
              Kode Item :
            </label>
            <form onSubmit={handleCodeSubmit} className="flex items-center gap-1">
              <div className="relative flex-1">
                <input
                  type="text"
                  value={productCodeInput}
                  onChange={(e) => setProductCodeInput(e.target.value)}
                  placeholder="Ketik / scan kode item..."
                  className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-[11px] text-slate-800 font-mono font-medium focus:outline-none focus:border-sky-500 bg-white"
                />
              </div>

              {/* [🔍] Item Picker button */}
              <button
                type="button"
                onClick={() => { setLabelMatches(null); setIsItemPickerOpen(true); }}
                className="w-6 h-6 flex items-center justify-center border border-slate-300 hover:bg-slate-100 rounded text-slate-600 transition cursor-pointer"
                title="Pilih Item dari Daftar"
              >
                <Search className="w-3.5 h-3.5" />
              </button>

              {/* [📷] Camera Scan HP / Barcode Scanner button */}
              <button
                type="button"
                onClick={() => setIsScannerOpen(true)}
                className="h-6 px-2 bg-[#6b21a8] hover:bg-[#581c87] text-white rounded text-[11px] font-semibold flex items-center gap-1 shadow-2xs transition shrink-0 cursor-pointer"
                title="Scan Barcode via Kamera HP / Alat Scanner"
              >
                <Camera className="w-3 h-3" />
                <span className="hidden sm:inline">Scan Barcode</span>
              </button>
            </form>
          </div>

          {/* Keterangan (Readonly item name) */}
          <div className="md:col-span-4">
            <label className="block text-slate-700 font-medium text-[11px] mb-1">
              Keterangan :
            </label>
            <input
              type="text"
              readOnly
              value={selectedProduct ? `${selectedProduct.name} (${selectedProduct.base_unit?.code || "PCS"})` : "-"}
              className="w-full h-6 px-2 py-0 border border-slate-200 rounded text-[11px] text-slate-700 bg-slate-50 font-medium focus:outline-none truncate select-text"
            />
          </div>

          {/* Gudang */}
          <div className="md:col-span-4">
            <label className="block text-slate-700 font-medium text-[11px] mb-1">
              Gudang :
            </label>
            <select
              value={warehouseID}
              onChange={(e) => setWarehouseID(e.target.value)}
              className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-[11px] text-slate-800 focus:outline-none focus:border-sky-500 bg-white"
            >
              <option value="">Semua Gudang</option>
              {warehouses.map((w: any) => (
                <option key={w.id} value={w.id}>
                  {w.name.toUpperCase()} [{w.code}]
                </option>
              ))}
            </select>
          </div>
        </div>

        {/* ROW 2: Periode | Tahun | Buttons Proses, Cetak, Buka Transaksi */}
        <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-12 gap-3 items-end pt-1">
          {/* Periode Bulan */}
          <div className="md:col-span-2">
            <label className="block text-slate-700 font-medium text-[11px] mb-1">
              Periode :
            </label>
            <select
              value={selectedMonth}
              onChange={(e) => setSelectedMonth(e.target.value)}
              className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-[11px] text-slate-800 focus:outline-none focus:border-sky-500 bg-white"
            >
              <option value="">Semua Bulan</option>
              {months.map((m) => (
                <option key={m.value} value={m.value}>
                  {m.label}
                </option>
              ))}
            </select>
          </div>

          {/* Tahun */}
          <div className="md:col-span-1">
            <label className="block text-slate-700 font-medium text-[11px] mb-1">
              Tahun :
            </label>
            <input
              type="number"
              value={selectedYear}
              onChange={(e) => setSelectedYear(e.target.value)}
              className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-[11px] text-slate-800 focus:outline-none focus:border-sky-500 bg-white"
            />
          </div>

          {/* Urutan */}
          <div className="md:col-span-3">
            <label className="block text-slate-700 font-medium text-[11px] mb-1">
              Urutkan :
            </label>
            <select
              value={sortOrder}
              onChange={(e) => setSortOrder(e.target.value)}
              className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-[11px] text-slate-800 focus:outline-none focus:border-sky-500 bg-white"
            >
              <option value="time_desc">Waktu Input (Terbaru)</option>
              <option value="time_asc">Waktu Input (Terlama)</option>
              <option value="doc_asc">No Transaksi (A-Z)</option>
              <option value="doc_desc">No Transaksi (Z-A)</option>
              <option value="name_asc">Nama Obat (A-Z)</option>
              <option value="name_desc">Nama Obat (Z-A)</option>
            </select>
          </div>

          {/* Buttons matching screenshot: [Proses] [Cetak] [Buka Transaksi] */}
          <div className="md:col-span-6 flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={printPdf}
              className="h-6 px-2.5 bg-[#9faab5] hover:bg-[#8e9aa5] text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition active:scale-95 cursor-pointer"
            >
              <Printer className="w-3 h-3 stroke-[2.4]" />
              <span>Cetak</span>
            </button>

            {/* Buka Transaksi Button - Navigates in same tab without opening new tab */}
            <button
              type="button"
              onClick={() => handleOpenTransaction()}
              className={`h-6 px-2.5 rounded font-semibold text-[11px] shadow-2xs transition active:scale-95 flex items-center gap-1.5 cursor-pointer border ${
                selectedMovement
                  ? "bg-sky-600 hover:bg-sky-700 text-white border-sky-700 shadow-sm"
                  : "bg-white hover:bg-slate-50 text-slate-700 border-slate-300"
              }`}
              title={
                selectedMovement
                  ? `Buka transaksi: ${selectedMovement.doc_no || docTypeLabel(selectedMovement.doc_type)} (Tab Saat Ini)`
                  : "Klik salah satu baris tabel lalu klik Buka Transaksi"
              }
            >
              <ExternalLink className="w-3 h-3" />
              <span>Buka Transaksi</span>
              {selectedMovement?.doc_no && (
                <span className="font-mono text-[10px] bg-white/20 px-1 py-0.2 rounded font-normal truncate max-w-[140px]">
                  {selectedMovement.doc_no}
                </span>
              )}
            </button>
          </div>
        </div>
      </div>

      {/* Table matching Screenshot */}
      <div className="flex-1 min-h-0 bg-white border border-slate-300 rounded shadow-2xs overflow-hidden flex flex-col">
        <div className="flex-1 min-h-0 overflow-auto scrollbar-thin">
          <table className="w-full text-left border-collapse text-[11px] whitespace-nowrap">
            <thead className="bg-slate-100 border-b border-slate-300 text-slate-700 font-semibold sticky top-0 z-10 shadow-2xs">
              <tr>
                <th className="py-2 px-3 border-r border-slate-300">No Transaksi</th>
                <th className="py-2 px-3 border-r border-slate-300">No. Batch</th>
                <th className="py-2 px-3 border-r border-slate-300">Expired Date</th>
                <th className="py-2 px-3 border-r border-slate-300" title="Barcode expired per item/batch, dibuat saat Admin memverifikasi faktur pembelian">Barcode ED</th>
                <th className="py-2 px-3 border-r border-slate-300">Gudang</th>
                <th className="py-2 px-3 border-r border-slate-300">Tanggal</th>
                <th className="py-2 px-3 border-r border-slate-300">Tipe</th>
                <th className="py-2 px-3 border-r border-slate-300 min-w-[200px]">Keterangan</th>
                <th className="py-2 px-3 border-r border-slate-300 text-right">Masuk</th>
                <th className="py-2 px-3 border-r border-slate-300 text-right">Keluar</th>
                <th className="py-2 px-3 border-r border-slate-300 text-right">Saldo</th>
                <th className="py-2 px-3">Supplier/Pelanggan</th>
              </tr>
            </thead>
            <tbody>
              {isLoading ? (
                <tr>
                  <td colSpan={12} className="py-16 text-center text-slate-500">
                    <div className="w-6 h-6 border-2 border-sky-500 border-t-transparent rounded-full animate-spin mx-auto mb-2"></div>
                    <span>Memuat kartu stok...</span>
                  </td>
                </tr>
              ) : movements.length === 0 ? (
                <tr>
                  <td colSpan={12} className="py-20 text-center text-slate-400 font-medium">
                    No data
                  </td>
                </tr>
              ) : (
                movements.map((m: any, idx: number) => {
                  const qtyIn = m.movement_type === "IN" ? m.qty : 0;
                  const qtyOut = m.movement_type === "OUT" ? m.qty : 0;
                  const isSelected =
                    selectedMovement &&
                    (selectedMovement.id === m.id ||
                      (selectedMovement.doc_no &&
                        selectedMovement.doc_no === m.doc_no &&
                        selectedMovement.created_at === m.created_at));

                  return (
                    <tr
                      key={m.id || idx}
                      onClick={() => setSelectedMovement(m)}
                      onDoubleClick={() => handleOpenTransaction(m)}
                      className={`border-b border-slate-200 transition-colors cursor-pointer select-text ${
                        isSelected
                          ? "bg-sky-100 text-sky-950 font-medium ring-1 ring-inset ring-sky-500 shadow-2xs"
                          : "hover:bg-slate-50/90"
                      }`}
                      title="Klik untuk memilih / memblok baris ini. Klik 2x atau klik 'Buka Transaksi' untuk membuka detail transaksi di tab ini."
                    >
                      <td className="py-1.5 px-3 border-r border-slate-200 font-mono font-medium">
                        <div className="flex items-center gap-1.5">
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation();
                              setSelectedMovement(m);
                              handleOpenTransaction(m);
                            }}
                            className="text-blue-600 underline font-semibold hover:text-blue-800 text-left transition cursor-pointer"
                            title="Klik untuk membuka transaksi di tab yang sama"
                          >
                            {m.doc_no || "-"}
                          </button>
                          <ExternalLink className="w-3 h-3 text-blue-500 opacity-60 shrink-0" />
                        </div>
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-200 font-mono font-semibold text-slate-700">
                        {realBatch(m.batch_number)}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-200 font-mono text-slate-700">
                        {m.expired_date ? formatDateOnly(m.expired_date) : "-"}
                      </td>
                      <td className="py-1 px-2 border-r border-slate-200">
                        {m.expiry_barcode ? (
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation();
                              setBarcodePreview(m);
                            }}
                            className="block bg-white hover:ring-1 hover:ring-sky-400 rounded cursor-zoom-in"
                            title={`${m.expiry_barcode} — klik untuk memperbesar / cetak`}
                          >
                            <BarcodeImage value={m.expiry_barcode} height={22} moduleWidth={1} />
                          </button>
                        ) : (
                          <span className="text-slate-400">-</span>
                        )}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-200 text-slate-600">
                        {m.warehouse?.name || m.branch?.name || "UTAMA"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-200 text-slate-600 font-mono">
                        {formatDate(m.created_at)}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-200 font-semibold text-slate-700">
                        {docTypeLabel(m.doc_type)}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-200 text-slate-700">
                        {m.notes || "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-200 text-right font-mono font-semibold text-emerald-700">
                        {qtyIn > 0 ? qtyIn.toFixed(2) : "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-200 text-right font-mono font-semibold text-rose-700">
                        {qtyOut > 0 ? qtyOut.toFixed(2) : "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-200 text-right font-mono font-bold text-slate-900">
                        {Number(m._saldo || 0).toFixed(2)}
                      </td>
                      <td className="py-1.5 px-3 text-slate-600">
                        {(m as any).party_name || "-"}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {/* Bottom Summary Boxes matching Screenshot */}
        <div className="shrink-0 p-2 bg-slate-50/80 border-t border-slate-300 grid grid-cols-1 sm:grid-cols-2 gap-2 text-xs font-mono">
          <div className="space-y-1.5">
            <div className="flex items-center justify-between border-b border-slate-200 pb-1">
              <span className="text-slate-600 font-sans font-medium">Total Masuk :</span>
              <span className="font-bold text-emerald-700">{totalMasuk.toFixed(2)}</span>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-slate-600 font-sans font-medium">Total Keluar :</span>
              <span className="font-bold text-rose-700">{totalKeluar.toFixed(2)}</span>
            </div>
          </div>

          <div className="space-y-1.5 sm:border-l sm:border-slate-200 sm:pl-4">
            <div className="flex items-center justify-between border-b border-slate-200 pb-1">
              <span className="text-slate-600 font-sans font-medium">Saldo Awal :</span>
              <span className="font-bold text-slate-700">{saldoAwal.toFixed(2)}</span>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-slate-600 font-sans font-medium">Saldo Akhir :</span>
              <span className="font-bold text-sky-700 text-sm">{saldoAkhir.toFixed(2)}</span>
            </div>
          </div>
        </div>
      </div>

      {/* Pratinjau & cetak barcode expired */}
      {barcodePreview && (
        <div className="fixed inset-0 z-50 bg-slate-900/50 flex items-center justify-center p-3" onClick={() => setBarcodePreview(null)}>
          <div className="bg-white rounded-lg shadow-xl max-w-md w-full p-4 space-y-3 text-xs" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between border-b border-slate-200 pb-2">
              <span className="font-bold text-slate-800 text-sm">Barcode Expired</span>
              <button type="button" onClick={() => setBarcodePreview(null)} className="text-slate-400 hover:text-slate-700 font-bold">
                ×
              </button>
            </div>
            <div id="ed-barcode-label" className="flex flex-col items-center gap-1 py-2">
              <div className="font-semibold text-slate-800 text-center">{selectedProduct?.name}</div>
              <BarcodeImage value={barcodePreview.expiry_barcode} height={60} moduleWidth={2} />
              <div className="flex gap-4 text-slate-700">
                <span>Batch: <strong className="font-mono">{barcodePreview.batch_number}</strong></span>
                <span>ED: <strong className="font-mono">{barcodePreview.expired_date ? formatDateOnly(barcodePreview.expired_date) : "-"}</strong></span>
              </div>
            </div>
            <div className="flex justify-end gap-2 border-t border-slate-200 pt-2">
              <button
                type="button"
                onClick={() => {
                  const el = document.getElementById("ed-barcode-label");
                  const w = window.open("", "_blank", "width=420,height=300");
                  if (!el || !w) return;
                  w.document.write(`<html><head><title>${String(barcodePreview.expiry_barcode ?? "").replace(/[&<>"]/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" } as Record<string, string>)[ch])}</title><style>body{font-family:sans-serif;font-size:12px;display:flex;flex-direction:column;align-items:center;gap:4px;margin:12px}</style></head><body>${el.innerHTML}</body></html>`);
                  w.document.close();
                  w.focus();
                  w.print();
                }}
                className="h-7 px-3 bg-sky-600 hover:bg-sky-700 text-white font-semibold rounded inline-flex items-center gap-1.5"
              >
                <Printer className="w-3.5 h-3.5" /> Cetak Label
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Barcode Scanner Modal with Camera HP / USB Scanner */}
      <BarcodeScannerModal
        isOpen={isScannerOpen}
        onClose={() => setIsScannerOpen(false)}
        onScan={handleBarcodeScanned}
        title="Scan Barcode Kartu Stok (Kamera HP / Scanner)"
      />

      {/* Item Picker Modal when clicking Search */}
      {isItemPickerOpen && (
        <div className="fixed inset-0 z-50 bg-slate-900/50 backdrop-blur-xs flex items-center justify-center p-3 select-none">
          <div className="bg-white rounded-lg border border-slate-200 shadow-xl max-w-lg w-full p-4 space-y-3 text-xs">
            <div className="flex items-center justify-between border-b border-slate-200 pb-2">
              <span className="font-bold text-slate-800 text-sm">{labelMatches ? "Batch & ED ini dipakai beberapa obat, pilih salah satu" : "Pilih Produk / Obat"}</span>
              <button
                type="button"
                onClick={() => setIsItemPickerOpen(false)}
                className="text-slate-400 hover:text-slate-700 font-bold"
              >
                ×
              </button>
            </div>
            <input
              type="text"
              value={pickerSearch}
              onChange={(e) => setPickerSearch(e.target.value)}
              placeholder="Cari kode atau nama item..."
              className="w-full px-2.5 py-1.5 border border-slate-300 rounded text-xs focus:outline-none focus:border-sky-500 bg-white"
              autoFocus
            />
            <div className="max-h-60 overflow-y-auto divide-y divide-slate-100 border border-slate-200 rounded">
              {pickerLoading && !labelMatches && <div className="p-3 text-center text-slate-400">Mencari…</div>}
              {!pickerLoading && (labelMatches || pickerResults).length === 0 && <div className="p-3 text-center text-slate-400">Tidak ada item yang cocok.</div>}
              {(labelMatches
                ? labelMatches.filter(
                    (p: any) =>
                      p.name.toLowerCase().includes(pickerSearch.toLowerCase()) ||
                      p.code.toLowerCase().includes(pickerSearch.toLowerCase()) ||
                      (p.barcode && p.barcode.includes(pickerSearch))
                  )
                : pickerResults
              ).map((p: any) => (
                  <div
                    key={p.id}
                    onClick={() => {
                      setSelectedProduct(p);
                      setProductCodeInput(p.code);
                      setSelectedMovement(null);
                      setIsItemPickerOpen(false);
                    }}
                    className="p-2 hover:bg-sky-50 cursor-pointer flex items-center justify-between transition"
                  >
                    <div>
                      <span className="font-mono font-bold text-slate-800">{p.code}</span>
                      <p className="text-slate-900 font-medium">{p.name}</p>
                    </div>
                    <span className="text-[11px] text-slate-500 font-mono">
                      Stok: {(p.total_stock ?? 0).toFixed(2)} {p.base_unit?.code || "PCS"}
                    </span>
                  </div>
                ))}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
