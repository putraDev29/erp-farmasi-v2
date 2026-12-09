"use client";

import { usePersistedState } from "@/lib/navigation";
import React, { useState } from "react";
import { useRouter } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  Plus,
  Pencil,
  Trash2,
  Search,
  ChevronLeft,
  ChevronRight,
  ArrowUpDown,
  ChevronLeft as BackIcon,
  ShieldCheck,
  Barcode,
} from "lucide-react";
import { api, formatDate } from "@/lib/api";
import { sortTableData } from "@/components/common/TableSortSelect";
import ExpiryLabelPrintModal from "@/components/inventory/ExpiryLabelPrintModal";

export default function ItemInListPage() {
  const router = useRouter();
  const queryClient = useQueryClient();

  const [keyword, setKeyword] = usePersistedState("inventory/in:keyword", "");
  const [selectedWarehouse, setSelectedWarehouse] = usePersistedState("inventory/in:selectedWarehouse", "all");
  const [startDate, setStartDate] = usePersistedState("inventory/in:startDate", () => { const n = new Date(); return `${n.getFullYear()}-${String(n.getMonth()+1).padStart(2,'0')}-01`; });
  const [endDate, setEndDate] = usePersistedState("inventory/in:endDate", () => { const n = new Date(); return (d => `${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}` )(new Date(n.getFullYear(), n.getMonth()+1, 0)); });
  const [sortOption, setSortOption] = usePersistedState<string>("inventory/in:sortOption", "created_at_desc");
  const [sortBy, setSortBy] = usePersistedState("inventory/in:sortBy", "created_at");
  const [sortDir, setSortDir] = usePersistedState<"asc" | "desc">("inventory/in:sortDir", "desc");

  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [page, setPage] = usePersistedState("inventory/in:page", 1);
  const pageSize = 15;
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false);
  // Verifikasi Admin: isi No. Batch & ED, stok & jurnal dibukukan saat diverifikasi
  const [verifyEntry, setVerifyEntry] = useState<any | null>(null);
  const [labelFor, setLabelFor] = useState<string | null>(null);
  const [verifyRows, setVerifyRows] = useState<{ id: string; name: string; qty: number; unit: string; batch_number: string; expired_date: string }[]>([]);
  const openVerify = async (id: string) => {
    try {
      const res = await api.get(`/inventory/item-entries/${id}`);
      const e = res.data?.data;
      if (e?.status && e.status !== "MENUNGGU_VERIFIKASI") { alert("Barang masuk ini sudah diverifikasi."); return; }
      setVerifyEntry(e);
      setVerifyRows((e?.items || []).map((it: any) => ({
        id: it.id, name: it.product_name || it.product?.name || "-", qty: Number(it.qty || 0), unit: it.unit_name || "",
        batch_number: it.batch_number || "", expired_date: it.expired_date ? String(it.expired_date).slice(0, 10) : "",
      })));
    } catch (err: any) { alert(err.response?.data?.message || "Gagal memuat barang masuk"); }
  };
  const verifyMutation = useMutation({
    mutationFn: async () => {
      const missing = verifyRows.find((r) => !r.batch_number.trim() || !r.expired_date);
      if (missing) throw new Error(`No. Batch dan ED wajib diisi untuk ${missing.name}`);
      return await api.post(`/inventory/item-entries/${verifyEntry.id}/verify`, {
        items: verifyRows.map((r) => ({ id: r.id, batch_number: r.batch_number.trim(), expired_date: r.expired_date })),
      });
    },
    onSuccess: (res: any) => {
      queryClient.invalidateQueries({ queryKey: ["item-entries"] });
      const vid = verifyEntry?.id;
      setVerifyEntry(null);
      if (confirm((res?.data?.message || "Barang masuk terverifikasi") + "\n\nCetak label barcode ED sekarang?") && vid) setLabelFor(vid);
    },
    onError: (err: any) => alert(err.response?.data?.message || err.message || "Gagal memverifikasi"),
  });

  const { data: entries = [], isLoading } = useQuery({
    queryKey: [
      "item-entries",
      keyword,
      selectedWarehouse,
      startDate,
      endDate,
    ],
    queryFn: async () => {
      const params = new URLSearchParams();
      if (keyword) params.append("search", keyword);
      if (selectedWarehouse && selectedWarehouse !== "all") params.append("warehouse_id", selectedWarehouse);
      if (startDate) params.append("start_date", startDate);
      if (endDate) params.append("end_date", endDate);

      const res = await api.get(`/inventory/item-entries?${params.toString()}`);
      return res.data?.data || [];
    },
  });

  const { data: warehouses = [] } = useQuery({
    queryKey: ["warehouses"],
    queryFn: async () => {
      const res = await api.get("/warehouses");
      return res.data?.data || [];
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async (id: string) => {
      return await api.delete(`/inventory/item-entries/${id}`);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["item-entries"] });
      setSelectedId(null);
      setDeleteConfirmOpen(false);
    },
    onError: (err: any) => {
      alert(err.response?.data?.message || "Gagal menghapus item masuk");
    },
  });

  const selectedEntry = entries.find((e: any) => e.id === selectedId);
  const selectedPending = selectedEntry?.status === "MENUNGGU_VERIFIKASI";
  const sortedEntries = sortTableData(entries, sortOption, {
    getCode: (e: any) => e.entry_no,
    getName: (e: any) => e.warehouse?.name || e.notes,
    getDate: (e: any) => e.created_at || e.date,
  });
  const totalPages = Math.max(1, Math.ceil(sortedEntries.length / pageSize));
  const paginated = sortedEntries.slice((page - 1) * pageSize, page * pageSize);

  const renderToolbar = () => (
    <div className="flex items-center gap-1.5 py-1">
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
          Hal {entries.length === 0 ? "1/0" : `${page}/${totalPages}`}
        </span>
        <button
          type="button"
          disabled={page >= totalPages || entries.length === 0}
          onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
          className="px-2 h-full hover:bg-slate-100 disabled:opacity-40 border-l border-slate-200 transition"
        >
          <ChevronRight className="w-3.5 h-3.5" />
        </button>
      </div>

      <button
        type="button"
        onClick={() => queryClient.invalidateQueries({ queryKey: ["item-entries"] })}
        className="h-6 w-7 bg-white hover:bg-slate-50 border border-slate-300 text-sky-600 rounded flex items-center justify-center shadow-2xs"
        title="Cari"
      >
        <Search className="w-3.5 h-3.5 stroke-[2.5]" />
      </button>

      <button
        type="button"
        onClick={() => router.push("/inventory/in/new")}
        className="h-6 px-2.5 bg-[#00c875] hover:bg-[#00b066] text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition active:scale-95"
      >
        <Plus className="w-3.5 h-3.5 stroke-[3]" />
        <span>Tambah</span>
      </button>

      <button
        type="button"
        onClick={() => selectedId && router.push(`/inventory/in/${selectedId}/edit`)}
        disabled={!selectedId}
        className="h-6 px-2.5 bg-[#3b82f6] hover:bg-blue-600 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition disabled:opacity-40"
      >
        <Pencil className="w-3 h-3 stroke-[2.5]" />
        <span>Ubah</span>
      </button>

      <button
        type="button"
        onClick={() => selectedId && openVerify(selectedId)}
        disabled={!selectedId || !selectedPending}
        title="Verifikasi Admin: isi No. Batch & ED, stok bertambah setelah diverifikasi"
        className="h-6 px-2.5 bg-[#0ea5e9] hover:bg-sky-600 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition disabled:opacity-40"
      >
        <ShieldCheck className="w-3 h-3 stroke-[2.5]" />
        <span>Verifikasi</span>
      </button>

      <button
        type="button"
        onClick={() => selectedId && setLabelFor(selectedId)}
        disabled={!selectedId || selectedPending}
        className="h-6 px-2.5 bg-slate-800 hover:bg-slate-900 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition disabled:opacity-40"
        title="Cetak label barcode ED untuk ditempel di setiap kemasan (setelah diverifikasi Admin)"
      >
        <Barcode className="w-3 h-3 stroke-[2.5]" />
        <span>Label ED</span>
      </button>

      <button
        type="button"
        onClick={() => setDeleteConfirmOpen(true)}
        disabled={!selectedId || !selectedPending}
        title={selectedId && !selectedPending ? "Barang masuk yang sudah diverifikasi tidak dapat dihapus" : undefined}
        className="h-6 px-2.5 bg-[#ef4444] hover:bg-red-600 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition disabled:opacity-40"
      >
        <Trash2 className="w-3 h-3 stroke-[2.5]" />
        <span>Hapus</span>
      </button>
    </div>
  );

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1 text-xs select-none">
      {/* 1. TOP HEADER */}
      <div className="shrink-0 flex items-center justify-between border-b border-slate-200 pb-1">
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => router.back()}
            className="text-slate-600 hover:text-slate-900"
          >
            <BackIcon className="w-4 h-4" />
          </button>
          <h1 className="text-sm font-bold text-slate-800">
            Daftar Item Masuk
          </h1>
        </div>
        <div className="flex items-center gap-2 text-[11px] font-semibold text-slate-600">
          <span>APOTEK BERKAT PURNAMA [UTAMA]</span>
          <span className="w-4 h-4 bg-red-600 text-white text-[10px] rounded-full flex items-center justify-center font-bold">
            33
          </span>
          <span className="w-5 h-5 bg-emerald-600 text-white text-[10px] rounded-full flex items-center justify-center font-bold">
            A
          </span>
          <span>ADMIN2</span>
        </div>
      </div>

      {/* 2. FILTER SECTION (Matching Screenshot 2) */}
      <div className="shrink-0 bg-white p-2 rounded border border-slate-200 space-y-1.5 shadow-2xs">
        <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-5 gap-2 text-[11px]">
          <div>
            <label className="block text-slate-600 font-semibold mb-0.5">Kata Kunci :</label>
            <input
              type="text"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder="Cari transaksi..."
              className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-emerald-500"
            />
          </div>
          <div>
            <label className="block text-slate-600 font-semibold mb-0.5">Dept/Gudang :</label>
            <select
              value={selectedWarehouse}
              onChange={(e) => setSelectedWarehouse(e.target.value)}
              className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-emerald-500"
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
          <div>
            <label className="block text-slate-600 font-semibold mb-0.5">Urut Berdasar :</label>
            <select
              value={sortOption}
              onChange={(e) => {
                setSortOption(e.target.value);
                setPage(1);
              }}
              className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-emerald-500 font-medium shadow-2xs truncate cursor-pointer"
            >
              <option value="created_at_desc">1. Urutan sesuai waktu input paling atas</option>
              <option value="code_asc">2. Kode (A - Z)</option>
              <option value="code_desc">3. Kode (Z - A)</option>
              <option value="name_asc">4. Nama (A - Z)</option>
              <option value="name_desc">5. Nama (Z - A)</option>
            </select>
          </div>
        </div>
      </div>

      {/* 3. TOP TOOLBAR */}
      <div className="shrink-0">{renderToolbar()}</div>

      {/* 4. MAIN DATA TABLE (7 Columns matching Screenshot 2) */}
      <div className="flex-1 min-h-0 bg-white border border-slate-300 rounded overflow-auto shadow-2xs">
        <table className="w-full text-left text-[11px] border-collapse">
          <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 shadow-2xs">
            <tr className="bg-slate-50 border-b border-slate-300 text-slate-700 font-semibold">
              <th className="py-1 px-2.5 border-r border-slate-200">No Transaksi</th>
              <th className="py-1 px-2.5 border-r border-slate-200">Tanggal</th>
              <th className="py-1 px-2.5 border-r border-slate-200 text-center">Status</th>
              <th className="py-1 px-2.5 border-r border-slate-200">Dept/Gudang</th>
              <th className="py-1 px-2.5 border-r border-slate-200">Keterangan</th>
              <th className="py-1 px-2.5 border-r border-slate-200">User Buat</th>
              <th className="py-1 px-2.5 border-r border-slate-200">User Ubah</th>
              <th className="py-1 px-2.5">Komputer</th>
            </tr>
          </thead>
          <tbody>
            {isLoading ? (
              <tr>
                <td colSpan={8} className="py-12 text-center text-slate-400">
                  Memuat data...
                </td>
              </tr>
            ) : paginated.length === 0 ? (
              <tr>
                <td colSpan={8} className="py-24 text-center text-slate-400">
                  No data
                </td>
              </tr>
            ) : (
              paginated.map((entry: any) => {
                const isSelected = selectedId === entry.id;
                return (
                  <tr
                    key={entry.id}
                    onClick={() => setSelectedId(isSelected ? null : entry.id)}
                    className={`border-b border-slate-200 cursor-pointer transition ${
                      isSelected ? "bg-amber-100" : "hover:bg-slate-50"
                    }`}
                  >
                    <td className="py-1 px-2.5 border-r border-slate-200 font-medium text-slate-800">
                      {entry.doc_no}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-slate-600">
                      {formatDate(entry.date)}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-center">
                      {entry.status === "MENUNGGU_VERIFIKASI" ? (
                        <span className="px-1.5 py-0.5 rounded bg-amber-100 text-amber-800 font-semibold text-[10px]">Menunggu Verifikasi</span>
                      ) : (
                        <span className="px-1.5 py-0.5 rounded bg-emerald-100 text-emerald-800 font-semibold text-[10px]">Terverifikasi</span>
                      )}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-slate-600">
                      {entry.warehouse?.name || "UTAMA - APOTEK BERKAT"}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-slate-600 max-w-xs truncate">
                      {entry.notes || "-"}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-slate-600">
                      {entry.created_by_name || "ADMIN2"}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-slate-600">
                      {entry.updated_by_name || "-"}
                    </td>
                    <td className="py-1 px-2.5 text-slate-600">
                      {entry.computer_name || "SERVER"}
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

      {labelFor && <ExpiryLabelPrintModal source="ITEM_IN" id={labelFor} onClose={() => setLabelFor(null)} />}

      {/* VERIFY MODAL */}
      {verifyEntry && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 backdrop-blur-xs p-4">
          <div className="bg-white rounded-lg shadow-xl w-full max-w-3xl border border-slate-200 p-4 text-xs space-y-3 max-h-[90vh] overflow-y-auto">
            <h3 className="font-bold text-slate-800 text-sm">Verifikasi Barang Masuk {verifyEntry.doc_no}</h3>
            <p className="text-slate-600">Isi No. Batch dan Tanggal Kedaluwarsa (ED) setiap obat. Setelah diverifikasi, stok bertambah per batch dan jurnal persediaan dibukukan.</p>
            <table className="w-full border-collapse text-[11px]">
              <thead>
                <tr className="bg-slate-50 text-slate-700">
                  <th className="py-1 px-2 border border-slate-200 text-left">Obat</th>
                  <th className="py-1 px-2 border border-slate-200 text-right">Qty</th>
                  <th className="py-1 px-2 border border-slate-200 text-left">No. Batch</th>
                  <th className="py-1 px-2 border border-slate-200 text-left">ED</th>
                </tr>
              </thead>
              <tbody>
                {verifyRows.map((r, i) => (
                  <tr key={r.id}>
                    <td className="py-1 px-2 border border-slate-200">{r.name}</td>
                    <td className="py-1 px-2 border border-slate-200 text-right">{r.qty} {r.unit}</td>
                    <td className="py-1 px-2 border border-slate-200">
                      <input className="w-full h-6 px-1.5 border border-slate-300 rounded" value={r.batch_number}
                        onChange={(e) => setVerifyRows((rows) => rows.map((x, j) => (j === i ? { ...x, batch_number: e.target.value } : x)))} />
                    </td>
                    <td className="py-1 px-2 border border-slate-200">
                      <input type="date" className="w-full h-6 px-1.5 border border-slate-300 rounded" value={r.expired_date}
                        onChange={(e) => setVerifyRows((rows) => rows.map((x, j) => (j === i ? { ...x, expired_date: e.target.value } : x)))} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            <div className="flex justify-end gap-2 pt-2 border-t border-slate-100">
              <button type="button" onClick={() => setVerifyEntry(null)} className="h-6 px-3 border border-slate-300 rounded text-slate-600 hover:bg-slate-100 text-xs">Batal</button>
              <button type="button" onClick={() => verifyMutation.mutate()} disabled={verifyMutation.isPending}
                className="h-6 px-3 bg-[#0ea5e9] hover:bg-sky-600 text-white font-semibold rounded text-xs transition disabled:opacity-50">
                {verifyMutation.isPending ? "Memverifikasi..." : "Verifikasi & Masukkan Stok"}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* CONFIRM DELETE MODAL */}
      {deleteConfirmOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 backdrop-blur-xs p-4">
          <div className="bg-white rounded-lg shadow-xl w-full max-w-sm border border-slate-200 p-4 text-xs space-y-3">
            <h3 className="font-bold text-slate-800 text-sm">Hapus Item Masuk</h3>
            <p className="text-slate-600">
              Apakah Anda yakin ingin menghapus transaksi item masuk yang dipilih?
            </p>
            <div className="flex justify-end gap-2 pt-2 border-t border-slate-100">
              <button
                type="button"
                onClick={() => setDeleteConfirmOpen(false)}
                className="h-6 px-3 border border-slate-300 rounded text-slate-600 hover:bg-slate-100 text-xs"
              >
                Batal
              </button>
              <button
                type="button"
                onClick={() => selectedId && deleteMutation.mutate(selectedId)}
                disabled={deleteMutation.isPending}
                className="h-6 px-3 bg-[#ef4444] hover:bg-red-600 text-white font-semibold rounded text-xs transition disabled:opacity-50"
              >
                {deleteMutation.isPending ? "Menghapus..." : "Hapus"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
