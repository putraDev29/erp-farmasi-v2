"use client";

import { localISODate } from "@/lib/date";
import React, { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  ChevronLeft,
  ChevronRight,
  ArrowUpDown,
  FileText,
  ChevronLeft as BackIcon,
  CheckCircle2,
  Truck,
  PackageCheck,
  Eye,
  RefreshCw,
  Smartphone,
  ExternalLink,
  XCircle,
  AlertCircle,
  Building,
} from "lucide-react";
import { api, API_BASE_URL, formatCurrency, formatDate } from "@/lib/api";
import { useAuthStore } from "@/lib/auth-store";
import { isObatKeras, needsResep, ResepFiles } from "@/components/sales/ResepUpload";

/** Surat Pesanan yang dilampirkan pelanggan (diunggah atau dibuat otomatis). */
function SpFiles({ orderId }: { orderId: string }) {
  const { data: docs = [], isLoading, isError } = useQuery({
    queryKey: ["documents", "sales_order", orderId, "SURAT_PESANAN"],
    queryFn: async () => (await api.get(`/documents?entity_type=sales_order&entity_id=${orderId}&document_type=SURAT_PESANAN`)).data?.data || [],
  });
  if (isLoading) return <span className="text-slate-400">Memuat berkas SP...</span>;
  if (isError) return <span className="text-rose-600">Berkas SP gagal dimuat.</span>;
  if (docs.length === 0) return <span className="text-rose-600 font-semibold">Belum ada berkas SP.</span>;
  return (
    <div className="flex flex-wrap gap-1.5">
      {docs.map((d: any) => (
        <a
          key={d.id}
          href={API_BASE_URL.replace(/\/api\/v1\/?$/, "") + d.file_path}
          target="_blank"
          rel="noreferrer"
          className="h-6 px-2 rounded border border-sky-300 bg-white hover:bg-sky-50 text-sky-700 font-semibold inline-flex items-center gap-1"
        >
          <FileText className="w-3 h-3" />
          <span className="max-w-[220px] truncate">{d.original_name}</span>
          <ExternalLink className="w-3 h-3" />
        </a>
      ))}
    </div>
  );
}

function SpBadge({ source }: { source?: string }) {
  if (!source) return null;
  if (source === "RESEP") return <span className="px-1 rounded border text-[10px] font-bold bg-rose-50 text-rose-700 border-rose-200">Ada Resep</span>;
  const auto = source === "AUTO";
  return (
    <span className={`px-1 rounded border text-[10px] font-bold ${auto ? "bg-violet-50 text-violet-700 border-violet-200" : "bg-sky-50 text-sky-700 border-sky-200"}`}>
      {auto ? "SP Otomatis" : "SP Upload"}
    </span>
  );
}

/** B2C = pelanggan umum ke apotek, B2B = sarana farmasi ke PBF. */
const isB2C = (o: any) => o?.customer?.is_pharmacy_facility === false;

function TypeBadge({ order }: { order: any }) {
  const b2c = isB2C(order);
  return (
    <span className={`px-1 rounded border text-[10px] font-bold ${b2c ? "bg-orange-50 text-orange-700 border-orange-200" : "bg-slate-50 text-slate-600 border-slate-200"}`}>
      {b2c ? "B2C Umum" : "B2B PBF"}
    </span>
  );
}

export default function MarketplaceOrdersPage() {
  return (
    <Suspense>
      <MarketplaceOrders />
    </Suspense>
  );
}

function MarketplaceOrders() {
  const router = useRouter();
  const focusId = useSearchParams().get("focus");
  const { user } = useAuthStore();
  const isApotek = user?.company?.business_type === "APOTEK"; // apotek tidak memakai alur Picker
  const processLabel = isApotek ? "Proses Pesanan" : "Proses → Kirim ke Picker";
  const queryClient = useQueryClient();

  // Filters
  const [keyword, setKeyword] = useState("");
  const [selectedWarehouse, setSelectedWarehouse] = useState("all");
  const [startDate, setStartDate] = useState(() => {
    const d = new Date();
    d.setDate(d.getDate() - 60);
    return localISODate(d);
  });
  const [endDate, setEndDate] = useState(() => {
    const d = new Date();
    d.setDate(d.getDate() + 1);
    return localISODate(d);
  });
  const [orderFilter, setOrderFilter] = useState("Semua Pesanan Marketplace");
  const [processStatus, setProcessStatus] = useState("Semua");
  const [orderStatus, setOrderStatus] = useState("");
  const [sortBy, setSortBy] = useState("date");
  const [sortDir, setSortDir] = useState<"asc" | "desc">("desc");

  // Selection & Pagination
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [page, setPage] = useState(1);
  const pageSize = 15;

  // Modals state
  const [detailModalOpen, setDetailModalOpen] = useState(false);
  const [rejectOpen, setRejectOpen] = useState(false);
  const [rejectReason, setRejectReason] = useState("");

  // Dibuka dari notifikasi: ?focus=<id> langsung membuka detail pesanan itu
  useEffect(() => {
    if (!focusId) return;
    setKeyword("");
    setSelectedWarehouse("all");
    setOrderFilter("Semua Pesanan Marketplace");
    setProcessStatus("Semua");
    setOrderStatus("");
    setSelectedId(focusId);
    setDetailModalOpen(true);
  }, [focusId]);
  useEffect(() => setPage(1), [keyword, selectedWarehouse, startDate, endDate, orderFilter, processStatus, orderStatus]);

  // Live Query - pesanan baru juga langsung dimuat lewat notifikasi realtime
  const { data: orders = [], isLoading, isFetching } = useQuery({
    queryKey: [
      "marketplace-orders",
      keyword,
      selectedWarehouse,
      startDate,
      endDate,
      orderFilter,
      processStatus,
      orderStatus,
      sortBy,
      sortDir,
    ],
    queryFn: async () => {
      const params = new URLSearchParams();
      if (keyword) params.append("search", keyword);
      if (startDate) params.append("start_date", startDate);
      if (endDate) params.append("end_date", endDate);
      if (selectedWarehouse && selectedWarehouse !== "all") params.append("warehouse_id", selectedWarehouse);
      if (orderStatus && orderStatus !== "Semua") params.append("status", orderStatus);
      if (processStatus && processStatus !== "Semua") params.append("process_status", processStatus);
      if (orderFilter && orderFilter !== "Semua Pesanan Marketplace") {
        if (orderFilter === "Mobile App") params.append("source", "MOBILE,MARKETPLACE");
        else params.append("source", orderFilter);
      }
      params.append("type", "MARKETPLACE");
      params.append("sort_by", sortBy);
      params.append("sort_dir", sortDir);

      const res = await api.get(`/sales/orders?${params.toString()}`);
      return res.data?.data || [];
    },
    refetchInterval: 10000, // Otomatis sinkron realtime data order mobile & web
  });

  const { data: warehouses = [] } = useQuery({
    queryKey: ["warehouses"],
    queryFn: async () => {
      const res = await api.get("/warehouses");
      return res.data?.data || [];
    },
  });

  const selectedOrder = orders.find((o: any) => o.id === selectedId);

  // Mutations for Status Transitions (Sync back to Mobile)
  const approveMutation = useMutation({
    mutationFn: async (orderId: string) => {
      return await api.post(`/sales/orders/${orderId}/approve`);
    },
    onSuccess: () => {
      ["marketplace-orders", "sales", "sales-invoices", "sales-orders", "dashboard-alerts"].forEach((k) => queryClient.invalidateQueries({ queryKey: [k] }));
      alert(isApotek ? "Pesanan diproses. Siapkan obatnya, lalu klik Kirim di menu Penjualan." : "Pesanan diproses. Faktur sudah masuk ke menu Penjualan dan tugas dikirim ke Picker.");
    },
    onError: (err: any) => {
      alert("Gagal memproses: " + (err.response?.data?.message || err.message));
    },
  });

  const rejectMutation = useMutation({
    mutationFn: async ({ id, reason }: { id: string; reason: string }) => api.post(`/sales/orders/${id}/reject`, { reason }),
    onSuccess: () => {
      ["marketplace-orders", "sales-orders", "dashboard-alerts"].forEach((k) => queryClient.invalidateQueries({ queryKey: [k] }));
      setRejectOpen(false);
      setDetailModalOpen(false);
      setRejectReason("");
    },
    onError: (err: any) => alert("Gagal menolak: " + (err.response?.data?.message || err.message)),
  });

  const processOrder = (o: any) => {
    const warn = o.customer?.is_verified === false && !isB2C(o) ? "PERHATIAN: data pelanggan ini belum terverifikasi.\n\n" : "";
    const ask = isApotek
      ? `Proses ${o.order_no}? ${o.customer_sp_source === "RESEP" ? "Pastikan resep dokter sudah diperiksa Apoteker. " : ""}Faktur akan dibuat di menu Penjualan.`
      : `${warn}Proses ${o.order_no} dan kirim ke Picker? Pastikan Surat Pesanan sudah diperiksa. Faktur akan dibuat di menu Penjualan.`;
    if (confirm(ask)) approveMutation.mutate(o.id);
  };

  const receiveMutation = useMutation({
    mutationFn: async (orderId: string) => {
      return await api.post(`/sales/orders/${orderId}/receive`, {
        received_by: "Admin / Petugas Konfirmasi",
        notes: "Dikonfirmasi selesai lewat Web ERP",
      });
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["marketplace-orders"] });
      alert("Penerimaan dikonfirmasi. Pesanan selesai.");
    },
    onError: (err: any) => {
      alert("Gagal konfirmasi: " + (err.response?.data?.message || err.message));
    },
  });

  const totalPages = Math.max(1, Math.ceil(orders.length / pageSize));
  const paginatedOrders = orders.slice((page - 1) * pageSize, page * pageSize);

  const renderStatusBadge = (o: any) => {
    const tones: Record<string, string> = {
      SO_MASUK: "bg-amber-100 text-amber-800 border-amber-300",
      DIPROSES: "bg-blue-100 text-blue-800 border-blue-300",
      PICKING: "bg-blue-100 text-blue-800 border-blue-300",
      PENGECEKAN: "bg-blue-100 text-blue-800 border-blue-300",
      SIAP_KIRIM: "bg-indigo-100 text-indigo-800 border-indigo-300",
      DIKIRIM: "bg-indigo-100 text-indigo-800 border-indigo-300",
      SELESAI: "bg-emerald-100 text-emerald-800 border-emerald-300",
      BATAL: "bg-rose-100 text-rose-800 border-rose-300",
    };
    const stage = o.stage || "SO_MASUK";
    const Icon = { SO_MASUK: AlertCircle, DIKIRIM: Truck, SELESAI: PackageCheck, BATAL: XCircle }[stage as string] || CheckCircle2;
    return (
      <span className={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] font-bold border ${tones[stage] || tones.DIPROSES}`}>
        <Icon className="w-3 h-3" />
        <span>{o.reject_reason ? "Ditolak" : o.stage_label}</span>
      </span>
    );
  };

  const renderSourceBadge = (source: string) => {
    const src = (source || "").toUpperCase();
    if (src === "MOBILE" || src === "MARKETPLACE" || src === "APP") {
      return (
        <span className="inline-flex items-center gap-1 px-1.5 py-0.5 bg-emerald-50 text-emerald-700 border border-emerald-300 rounded text-[10px] font-bold">
          <Smartphone className="w-3 h-3 text-emerald-600" />
          <span>Aplikasi Pelanggan</span>
        </span>
      );
    }
    if (src === "SHOPEE") {
      return (
        <span className="px-1.5 py-0.5 bg-orange-100 text-orange-700 border border-orange-300 rounded text-[10px] font-bold">
          Shopee
        </span>
      );
    }
    if (src === "TOKOPEDIA") {
      return (
        <span className="px-1.5 py-0.5 bg-green-100 text-green-700 border border-green-300 rounded text-[10px] font-bold">
          Tokopedia
        </span>
      );
    }
    return (
      <span className="px-1.5 py-0.5 bg-slate-100 text-slate-700 rounded text-[10px] font-medium">
        {source || "Marketplace"}
      </span>
    );
  };

  const renderToolbar = () => (
    <div className="flex items-center gap-1.5 py-1 flex-wrap">
      {/* Pagination pill */}
      <div className="inline-flex items-center border border-slate-300 rounded bg-white text-[11px] text-slate-700 h-6">
        <button
          type="button"
          disabled={page <= 1}
          onClick={() => setPage((p) => Math.max(1, p - 1))}
          className="px-2 h-full hover:bg-slate-100 disabled:opacity-40 border-r border-slate-200 transition"
        >
          <ChevronLeft className="w-3.5 h-3.5" />
        </button>
        <span className="font-semibold px-2.5 h-full flex items-center text-[11px]">
          Hal {page} / {totalPages}
        </span>
        <button
          type="button"
          disabled={page >= totalPages}
          onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
          className="px-2 h-full hover:bg-slate-100 disabled:opacity-40 border-l border-slate-200 transition"
        >
          <ChevronRight className="w-3.5 h-3.5" />
        </button>
      </div>

      {/* Cari / Refresh button */}
      <button
        type="button"
        onClick={() => queryClient.invalidateQueries({ queryKey: ["marketplace-orders"] })}
        className="h-6 px-2 bg-white hover:bg-slate-50 border border-slate-300 text-sky-600 rounded flex items-center gap-1 shadow-2xs cursor-pointer"
        title="Refresh Data Otomatis"
      >
        <RefreshCw className={`w-3.5 h-3.5 ${isFetching ? "animate-spin" : ""}`} />
        <span className="text-[11px] font-medium">Refresh Sinkron</span>
      </button>

      {/* Detail Button */}
      <button
        type="button"
        disabled={!selectedOrder}
        onClick={() => setDetailModalOpen(true)}
        className="h-6 px-2.5 bg-white hover:bg-slate-50 border border-slate-300 disabled:opacity-40 text-slate-700 font-semibold rounded text-[11px] inline-flex items-center gap-1.5 shadow-2xs transition cursor-pointer"
      >
        <Eye className="w-3.5 h-3.5 text-slate-500" />
        <span>Detail Pesanan</span>
      </button>

      {selectedOrder?.status === "PENDING" && (
        <>
          <button
            type="button"
            disabled={approveMutation.isPending}
            onClick={() => processOrder(selectedOrder)}
            className="h-6 px-2.5 bg-emerald-600 hover:bg-emerald-700 text-white font-bold rounded text-[11px] inline-flex items-center gap-1.5 shadow-2xs transition cursor-pointer active:scale-95"
          >
            <CheckCircle2 className="w-3.5 h-3.5 stroke-[2.5]" />
            <span>{approveMutation.isPending ? "Memproses..." : processLabel}</span>
          </button>
          <button
            type="button"
            onClick={() => setRejectOpen(true)}
            className="h-6 px-2.5 bg-white hover:bg-rose-50 border border-rose-300 text-rose-700 font-bold rounded text-[11px] inline-flex items-center gap-1.5 cursor-pointer"
          >
            <XCircle className="w-3.5 h-3.5" />
            <span>Tolak</span>
          </button>
        </>
      )}

      {/* Konfirmasi Terima Button */}
      {selectedOrder && selectedOrder.status === "DIKIRIM" && (
        <button
          type="button"
          disabled={receiveMutation.isPending}
          onClick={() => receiveMutation.mutate(selectedOrder.id)}
          className="h-6 px-2.5 bg-blue-600 hover:bg-blue-700 text-white font-bold rounded text-[11px] inline-flex items-center gap-1.5 shadow-2xs transition cursor-pointer active:scale-95"
        >
          <PackageCheck className="w-3.5 h-3.5 stroke-[2.5]" />
          <span>{receiveMutation.isPending ? "Memproses..." : "Konfirmasi Diterima"}</span>
        </button>
      )}

      {/* Daftar Penjualan button */}
      <Link
        href="/sales/invoices"
        className="h-6 px-2.5 bg-[#4ba3e3] hover:bg-[#388ecf] text-white font-semibold rounded text-[11px] inline-flex items-center gap-1.5 shadow-2xs transition active:scale-95 ml-auto"
      >
        <FileText className="w-3 h-3" />
        <span>Daftar Faktur Penjualan</span>
      </Link>

    </div>
  );

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1 text-xs select-none">
      {/* 1. TOP HEADER BAR */}
      <div className="shrink-0 flex items-center justify-between border-b border-slate-200 pb-1">
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => router.back()}
            className="text-slate-600 hover:text-slate-900 cursor-pointer"
          >
            <BackIcon className="w-4 h-4" />
          </button>
          <div>
            <h1 className="text-sm font-bold text-slate-800 flex items-center gap-1.5">
              <Smartphone className="w-4 h-4 text-emerald-600" />
              <span>Pesanan Marketplace</span>
            </h1>
            
          </div>
        </div>
        <div className="flex items-center gap-2 text-[11px] font-semibold text-slate-600">
          <span className="flex items-center gap-1">
            <span className="w-2 h-2 rounded-full bg-emerald-500 animate-pulse" />
            <span className="text-emerald-700 text-[10px] font-bold">Sinkron Realtime Aktif</span>
          </span>
          <span className="text-slate-300">|</span>
          <span>{(user as any)?.company_name || (user as any)?.company?.name || ""}</span>
        </div>
      </div>

      {/* 2. FILTER SECTION */}
      <div className="shrink-0 bg-white p-2 rounded border border-slate-200 space-y-1.5 shadow-2xs">
        {/* Row 1 */}
        <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-4 gap-2 text-[11px]">
          <div>
            <label className="block text-slate-600 font-semibold mb-0.5">Kata Kunci :</label>
            <input
              type="text"
              placeholder="No SO, No SP, Nama Pemesan..."
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-emerald-500"
            />
          </div>
          <div>
            <label className="block text-slate-600 font-semibold mb-0.5">Gudang Pengirim :</label>
            <select
              value={selectedWarehouse}
              onChange={(e) => setSelectedWarehouse(e.target.value)}
              className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-emerald-500 cursor-pointer"
            >
              <option value="all">Semua Gudang</option>
              {warehouses.map((w: any) => (
                <option key={w.id} value={w.id}>
                  {w.name}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="block text-slate-600 font-semibold mb-0.5">Tanggal Dari :</label>
            <input
              type="date"
              value={startDate}
              onChange={(e) => setStartDate(e.target.value)}
              className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-emerald-500"
            />
          </div>
          <div>
            <label className="block text-slate-600 font-semibold mb-0.5">Tanggal Sampai :</label>
            <input
              type="date"
              value={endDate}
              onChange={(e) => setEndDate(e.target.value)}
              className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-emerald-500"
            />
          </div>
        </div>

        {/* Row 2 */}
        <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-4 gap-2 text-[11px]">
          <div>
            <label className="block text-slate-600 font-semibold mb-0.5">Sumber / Platform :</label>
            <div className="flex gap-1">
              <select
                value={orderFilter}
                onChange={(e) => setOrderFilter(e.target.value)}
                className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-emerald-500 cursor-pointer"
              >
                <option value="Semua Pesanan Marketplace">Semua Pesanan Marketplace</option>
                <option value="Mobile App">Aplikasi Pelanggan</option>
                <option value="Shopee">Shopee</option>
                <option value="Tokopedia">Tokopedia</option>
                <option value="TikTok Shop">TikTok Shop</option>
                <option value="Lazada">Lazada</option>
              </select>
            </div>
          </div>
          <div>
            <label className="block text-slate-600 font-semibold mb-0.5">Status Faktur :</label>
            <select
              value={processStatus}
              onChange={(e) => setProcessStatus(e.target.value)}
              className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-emerald-500 cursor-pointer"
            >
              <option value="Semua">Semua</option>
              <option value="PROCESSED">Sudah Jadi Faktur</option>
              <option value="UNPROCESSED">Belum Jadi Faktur</option>
            </select>
          </div>
          <div>
            <label className="block text-slate-600 font-semibold mb-0.5">Status Pesanan :</label>
            <select
              value={orderStatus}
              onChange={(e) => setOrderStatus(e.target.value)}
              className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-emerald-500 text-slate-700 cursor-pointer"
            >
              <option value="">Semua Status</option>
              <option value="PENDING">Order Baru</option>
              <option value="APPROVED">Disetujui / Diproses</option>
              <option value="DIKIRIM">Dalam Pengiriman</option>
              <option value="SELESAI">Selesai (Diterima)</option>
              <option value="CANCELLED">Ditolak / Dibatalkan</option>
            </select>
          </div>
          <div>
            <label className="block text-slate-600 font-semibold mb-0.5">Urut Berdasar :</label>
            <div className="flex gap-1">
              <select
                value={sortBy}
                onChange={(e) => setSortBy(e.target.value)}
                className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-emerald-500 cursor-pointer"
              >
                <option value="date">Tanggal</option>
                <option value="order_no">No Transaksi</option>
                <option value="customer">Nama Pemesan</option>
                <option value="total">Total Nilai</option>
              </select>
              <button
                type="button"
                onClick={() => setSortDir((prev) => (prev === "asc" ? "desc" : "asc"))}
                className="h-6 w-6 flex items-center justify-center border border-slate-300 rounded hover:bg-slate-50 text-slate-600 shrink-0 cursor-pointer"
                title={`Urutan: ${sortDir.toUpperCase()}`}
              >
                <ArrowUpDown className="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
        </div>
      </div>

      {/* 3. TOP TOOLBAR */}
      <div className="shrink-0">{renderToolbar()}</div>

      {/* 4. TABLE VIEW */}
      <div className="flex-1 min-h-0 bg-white border border-slate-300 rounded overflow-auto shadow-2xs">
        <table className="w-full text-[11px] text-left border-collapse whitespace-nowrap">
          <thead className="bg-slate-50 text-slate-700 font-bold border-b border-slate-200 sticky top-0 z-10 shadow-2xs h-6">
            <tr>
              <th className="py-0.5 px-2.5 border-r border-slate-200">No. Transaksi</th>
              <th className="py-0.5 px-2.5 border-r border-slate-200">{isApotek ? "Resep" : "Surat Pesanan"}</th>
              <th className="py-0.5 px-2.5 border-r border-slate-200">Platform</th>
              <th className="py-0.5 px-2.5 border-r border-slate-200">Pemesan</th>
              <th className="py-0.5 px-2.5 border-r border-slate-200 text-center">Status Pesanan</th>
              <th className="py-0.5 px-2.5 border-r border-slate-200 text-center">Faktur Penjualan</th>
              <th className="py-0.5 px-2.5 border-r border-slate-200">Tanggal</th>
              <th className="py-0.5 px-2.5 border-r border-slate-200 text-right">Jml Item</th>
              <th className="py-0.5 px-2.5 border-r border-slate-200">Catatan</th>
              <th className="py-0.5 px-2.5 text-right">Total Transaksi</th>
            </tr>
          </thead>
          <tbody>
            {isLoading ? (
              <tr>
                <td colSpan={10} className="text-center py-12 text-slate-400">
                  <div className="flex flex-col items-center justify-center gap-1">
                    <RefreshCw className="w-5 h-5 text-sky-500 animate-spin" />
                    <span>Sinkronisasi pesanan mobile &amp; marketplace...</span>
                  </div>
                </td>
              </tr>
            ) : paginatedOrders.length === 0 ? (
              <tr>
                <td colSpan={10} className="text-center py-20 text-slate-400">
                  <div className="flex flex-col items-center justify-center gap-1.5">
                    <Smartphone className="w-8 h-8 text-slate-300" />
                    <span className="font-medium text-slate-500">Belum ada pesanan marketplace/mobile yang sesuai kriteria.</span>
                    <span className="text-[10px] text-slate-400">Setiap order obat dari aplikasi mobile akan otomatis masuk ke tabel ini secara realtime.</span>
                  </div>
                </td>
              </tr>
            ) : (
              paginatedOrders.map((s: any) => {
                const isSelected = selectedId === s.id;
                const totalItemsCount = s.items?.length || 0;

                return (
                  <tr
                    key={s.id}
                    onClick={() => setSelectedId(isSelected ? null : s.id)}
                    onDoubleClick={() => {
                      setSelectedId(s.id);
                      setDetailModalOpen(true);
                    }}
                    className={`border-b border-slate-100 cursor-pointer h-6 transition-colors ${
                      isSelected ? "bg-sky-50 text-sky-900 font-medium" : "hover:bg-slate-50/80"
                    }`}
                  >
                    {/* No Transaksi */}
                    <td className="py-0.5 px-2.5 border-r border-slate-100 font-semibold text-emerald-700">
                      {s.order_no}
                    </td>

                    {/* No SP / Nota */}
                    <td className="py-0.5 px-2.5 border-r border-slate-100 font-mono text-slate-600">
                      <span className="inline-flex items-center gap-1.5">
                        {s.customer_sp_number || s.marketplace_order_no || "-"}
                        <SpBadge source={s.customer_sp_source} />
                      </span>
                    </td>

                    {/* Platform / Source */}
                    <td className="py-0.5 px-2.5 border-r border-slate-100">
                      {renderSourceBadge(s.source)}
                    </td>

                    {/* Pemesan */}
                    <td className="py-0.5 px-2.5 border-r border-slate-100 font-medium text-slate-800 max-w-[200px] truncate" title={s.customer?.name || s.marketplace_store}>
                      <TypeBadge order={s} /> {s.customer?.name || s.marketplace_store || "-"}
                      {s.customer?.is_verified === false && !isB2C(s) && <span className="ml-1 text-[10px] font-bold text-amber-700">(belum terverifikasi)</span>}
                    </td>

                    {/* Status Alur */}
                    <td className="py-0.5 px-2.5 border-r border-slate-100 text-center">
                      {renderStatusBadge(s)}
                    </td>

                    {/* Status Faktur */}
                    <td className="py-0.5 px-2.5 border-r border-slate-100 text-center">
                      {s.sale?.invoice_no ? (
                        <span className="font-mono font-semibold text-emerald-700">{s.sale.invoice_no}</span>
                      ) : (
                        <span className="text-slate-400">Belum ada</span>
                      )}
                    </td>

                    {/* Tanggal */}
                    <td className="py-0.5 px-2.5 border-r border-slate-100 text-slate-500">
                      {formatDate(s.date)}
                    </td>

                    {/* Jml Item */}
                    <td className="py-0.5 px-2.5 border-r border-slate-100 text-right font-mono">
                      {totalItemsCount} Obat
                    </td>

                    {/* Catatan */}
                    <td className="py-0.5 px-2.5 border-r border-slate-100 text-slate-500 max-w-[150px] truncate" title={s.notes}>
                      {s.notes || "-"}
                    </td>

                    {/* Total */}
                    <td className="py-0.5 px-2.5 text-right font-mono font-bold text-slate-800">
                      {formatCurrency(s.total_amount)}
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      {/* 5. BOTTOM TOOLBAR */}
      <div className="shrink-0 pt-0.5">{renderToolbar()}</div>

      {/* MODAL DETAIL PESANAN MARKETPLACE & STATUS SINKRON */}
      {detailModalOpen && selectedOrder && (
        <div className="fixed inset-0 bg-black/50 z-50 flex items-center justify-center p-3 animate-fade-in">
          <div className="bg-white rounded-xl shadow-2xl w-full max-w-2xl max-h-[90vh] flex flex-col overflow-hidden border text-xs">
            {/* Header */}
            <div className="shrink-0 flex justify-between items-center bg-slate-50 px-4 py-2.5 border-b border-slate-200">
              <div className="flex items-center gap-2">
                <Smartphone className="w-4 h-4 text-emerald-600" />
                <h3 className="font-bold text-slate-800 text-sm">
                  Detail Pesanan: {selectedOrder.order_no}
                </h3>
                {renderSourceBadge(selectedOrder.source)}
              </div>
              <button
                type="button"
                onClick={() => setDetailModalOpen(false)}
                className="w-6 h-6 flex items-center justify-center rounded-full hover:bg-slate-200 text-slate-500 cursor-pointer"
              >
                ✕
              </button>
            </div>

            {/* Body */}
            <div className="flex-1 overflow-y-auto p-4 space-y-3">
              {/* Order Info Cards */}
              <div className="grid grid-cols-2 gap-3 bg-slate-50 p-3 rounded-lg border border-slate-200">
                <div className="space-y-1">
                  <div className="text-[11px] text-slate-500">Pemesan:</div>
                  <div className="font-bold text-slate-800 text-xs flex items-center gap-1">
                    <Building className="w-3.5 h-3.5 text-slate-400" />
                    <span>{selectedOrder.customer?.name || selectedOrder.marketplace_store}</span>
                    <TypeBadge order={selectedOrder} />
                  </div>
                  <div className="text-[10.5px] text-slate-600">
                    Alamat: {selectedOrder.customer?.address || "-"}, {selectedOrder.customer?.city || ""}
                  </div>
                  <div className="text-[10.5px] text-slate-600">
                    Telp: {selectedOrder.customer?.phone || "-"}
                  </div>
                </div>

                <div className="space-y-1">
                  <div className="text-[11px] text-slate-500">Status Pesanan:</div>
                  <div className="pt-0.5">
                    {renderStatusBadge(selectedOrder)}
                  </div>
                  {!isB2C(selectedOrder) && (
                    <div className="text-[10.5px] text-slate-600 mt-1">
                      No. SP Pemesan: <span className="font-mono font-bold">{selectedOrder.customer_sp_number || "-"}</span>
                    </div>
                  )}
                  <div className="text-[10.5px] text-slate-600">
                    Gudang: {selectedOrder.warehouse?.name || "Gudang Utama Farmasi"}
                  </div>
                </div>
              </div>

              {selectedOrder.customer?.is_verified === false && !isB2C(selectedOrder) && (
                <div className="p-2.5 rounded-lg border border-amber-300 bg-amber-50 text-amber-800 flex items-center gap-2">
                  <AlertCircle className="w-4 h-4 shrink-0" />
                  <span className="flex-1">Data pelanggan ini belum terverifikasi. Periksa izin dan SIPA sebelum memproses pesanan.</span>
                  <Link href={`/master/customers?focus=${selectedOrder.customer_id}`} className="font-bold underline whitespace-nowrap">
                    Buka data pelanggan
                  </Link>
                </div>
              )}
              {selectedOrder.reject_reason && (
                <div className="p-2.5 rounded-lg border border-rose-300 bg-rose-50 text-rose-800">
                  <strong>Alasan ditolak:</strong> {selectedOrder.reject_reason}
                </div>
              )}

              {isB2C(selectedOrder) ? (
              <div className="p-3 rounded-lg border border-slate-200 space-y-2 text-[11px]">
                <div className="font-bold text-slate-700 text-xs">Resep Dokter</div>
                {selectedOrder.customer_sp_source === "RESEP" ? <ResepFiles type="sales_order" id={selectedOrder.id} /> : <span className="text-slate-500">Tidak ada obat wajib resep.</span>}
              </div>
              ) : (
              <div className="p-3 rounded-lg border border-slate-200 space-y-2 text-[11px]">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="font-bold text-slate-700 text-xs">Surat Pesanan</span>
                  <span className="font-mono">{selectedOrder.customer_sp_number || "-"}</span>
                  <span className="text-slate-500">
                    {selectedOrder.customer_sp_type || "REGULER"}
                    {selectedOrder.customer_sp_date ? ` • ${formatDate(selectedOrder.customer_sp_date)}` : ""}
                  </span>
                  <SpBadge source={selectedOrder.customer_sp_source} />
                </div>
                <SpFiles orderId={selectedOrder.id} />
              </div>
              )}

              {selectedOrder.sale?.invoice_no && (
                <div className="p-2.5 rounded-lg border border-emerald-200 bg-emerald-50 text-emerald-800">
                  Faktur <strong className="font-mono">{selectedOrder.sale.invoice_no}</strong> sudah ada di menu Penjualan. {isApotek ? "Siapkan obat lalu klik Kirim dari sana." : "Picking, pengecekan dan pengiriman dilanjutkan dari sana."}
                </div>
              )}

              {/* Items List */}
              <div className="space-y-1.5">
                <div className="font-bold text-slate-700 text-xs">
                  Daftar Obat / Barang Pesanan:
                </div>
                <div className="border border-slate-200 rounded-lg overflow-hidden">
                  <table className="w-full text-[11px] text-left">
                    <thead className="bg-slate-100 text-slate-700 font-bold border-b border-slate-200">
                      <tr>
                        <th className="py-1.5 px-2.5">Nama Obat</th>
                        <th className="py-1.5 px-2.5 text-center">Qty Pesan</th>
                        <th className="py-1.5 px-2.5 text-right">Harga Satuan</th>
                        <th className="py-1.5 px-2.5 text-right">Total</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100">
                      {(selectedOrder.items || []).map((it: any, iIdx: number) => (
                        <tr key={it.id || iIdx} className="hover:bg-slate-50">
                          <td className="py-1.5 px-2.5">
                            <div className="font-bold text-slate-800">{it.product?.name || "Item Obat"}{isB2C(selectedOrder) && (needsResep(it.product) || isObatKeras(it.product?.drug_classification)) && <span className="ml-1 px-1 rounded bg-rose-100 text-rose-700 text-[10px]">Wajib Resep</span>}</div>
                            <div className="text-[10px] text-slate-400">Kode: {it.product?.code || "-"}</div>
                          </td>
                          <td className="py-1.5 px-2.5 text-center font-bold text-sky-700">
                            {it.qty} {it.unit?.name || "PCS"}
                          </td>
                          <td className="py-1.5 px-2.5 text-right font-mono text-slate-600">
                            {formatCurrency(it.unit_price)}
                          </td>
                          <td className="py-1.5 px-2.5 text-right font-mono font-bold text-slate-800">
                            {formatCurrency(it.total_amount)}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>

              {/* Summary */}
              <div className="bg-slate-50 p-2.5 rounded-lg border border-slate-200 flex justify-between items-center text-xs">
                <div className="text-slate-500 text-[11px]">
                  Catatan: {selectedOrder.notes || "Tidak ada catatan."}
                </div>
                <div className="text-right">
                  <span className="text-slate-500 text-[11px] mr-2">Total Nilai Pesanan:</span>
                  <span className="text-sm font-bold font-mono text-slate-900">
                    {formatCurrency(selectedOrder.total_amount)}
                  </span>
                </div>
              </div>
            </div>

            {/* Footer Actions */}
            <div className="shrink-0 bg-slate-50 px-4 py-2 border-t border-slate-200 flex justify-between items-center">
              <span className="text-[10.5px] text-slate-400">
                Perubahan status langsung terlihat di aplikasi pelanggan.
              </span>
              <div className="flex items-center gap-2">
                {selectedOrder.status === "PENDING" && (
                  <>
                    <button
                      type="button"
                      onClick={() => setRejectOpen(true)}
                      className="h-7 px-3 bg-white hover:bg-rose-50 border border-rose-300 text-rose-700 font-bold rounded text-xs cursor-pointer"
                    >
                      Tolak
                    </button>
                    <button
                      type="button"
                      disabled={approveMutation.isPending}
                      onClick={() => processOrder(selectedOrder)}
                      className="h-7 px-3 bg-emerald-600 hover:bg-emerald-700 text-white font-bold rounded text-xs flex items-center gap-1 shadow-2xs transition cursor-pointer"
                    >
                      <CheckCircle2 className="w-3.5 h-3.5" />
                      <span>{approveMutation.isPending ? "Memproses..." : processLabel}</span>
                    </button>
                  </>
                )}

                {/* Receive Button */}
                {selectedOrder.status === "DIKIRIM" && (
                  <button
                    type="button"
                    disabled={receiveMutation.isPending}
                    onClick={() => {
                      receiveMutation.mutate(selectedOrder.id);
                      setDetailModalOpen(false);
                    }}
                    className="h-7 px-3 bg-blue-600 hover:bg-blue-700 text-white font-bold rounded text-xs flex items-center gap-1 shadow-2xs transition cursor-pointer"
                  >
                    <PackageCheck className="w-3.5 h-3.5" />
                    <span>Konfirmasi Diterima</span>
                  </button>
                )}

                <button
                  type="button"
                  onClick={() => setDetailModalOpen(false)}
                  className="h-7 px-3 bg-slate-200 hover:bg-slate-300 text-slate-700 font-semibold rounded text-xs cursor-pointer"
                >
                  Tutup
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {rejectOpen && selectedOrder && (
        <div className="fixed inset-0 bg-black/50 z-[60] flex items-center justify-center p-3">
          <div className="bg-white rounded-xl shadow-2xl w-full max-w-md p-4 space-y-3 border text-xs">
            <h3 className="font-bold text-slate-800 text-sm">Tolak pesanan {selectedOrder.order_no}</h3>
            <div>
              <label className="block text-slate-700 font-bold mb-1">Alasan (dikirim ke aplikasi pelanggan)</label>
              <textarea
                autoFocus
                maxLength={255}
                rows={3}
                value={rejectReason}
                onChange={(e) => setRejectReason(e.target.value)}
                placeholder={isApotek ? "Contoh: resep tidak terbaca" : "Contoh: SP belum ditandatangani Apoteker"}
                className="w-full p-2 border border-slate-300 rounded focus:outline-none focus:border-rose-400"
              />
            </div>
            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setRejectOpen(false)} className="h-7 px-3 bg-slate-100 hover:bg-slate-200 text-slate-700 rounded cursor-pointer">
                Batal
              </button>
              <button
                type="button"
                disabled={!rejectReason.trim() || rejectMutation.isPending}
                onClick={() => rejectMutation.mutate({ id: selectedOrder.id, reason: rejectReason })}
                className="h-7 px-3 bg-rose-600 hover:bg-rose-700 disabled:opacity-50 text-white font-bold rounded cursor-pointer"
              >
                {rejectMutation.isPending ? "Menyimpan..." : "Tolak Pesanan"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
