"use client";

import React, { useState } from "react";
import { useRouter } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  Plus,
  Trash2,
  Search,
  ChevronLeft,
  ChevronRight,
  ArrowUpDown,
  ChevronLeft as BackIcon,
} from "lucide-react";
import { api, formatDate } from "@/lib/api";
import { CancelDocModal } from "@/components/inventory/StockDocParts";
import { ReceiveTransferModal } from "@/components/inventory/ReceiveTransferModal";
import { useAccess } from "@/lib/access";
import { dt, num } from "@/components/pharma-ui";
import { TableSortSelect, parseSortValue, sortTableData } from "@/components/common/TableSortSelect";

export default function TransfersListPage() {
  const router = useRouter();
  const queryClient = useQueryClient();

  const [keyword, setKeyword] = useState("");
  const [selectedWarehouse, setSelectedWarehouse] = useState("all");
  const [startDate, setStartDate] = useState(() => { const n = new Date(); return `${n.getFullYear()}-${String(n.getMonth()+1).padStart(2,'0')}-01`; });
  const [endDate, setEndDate] = useState(() => { const n = new Date(); return (d => `${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}` )(new Date(n.getFullYear(), n.getMonth()+1, 0)); });
  const [sortOption, setSortOption] = useState<string>("created_at_desc");
  const [sortBy, setSortBy] = useState("created_at");
  const [sortDir, setSortDir] = useState<"asc" | "desc">("desc");

  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [page, setPage] = useState(1);
  const pageSize = 15;
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false);
  const { can } = useAccess();
  const [receiving, setReceiving] = useState<any>(null);

  const { data: transfers = [], isLoading } = useQuery({
    queryKey: [
      "transfers",
      keyword,
      selectedWarehouse,
      startDate,
      endDate,
      sortBy,
      sortDir,
    ],
    queryFn: async () => {
      const params = new URLSearchParams();
      if (keyword) params.append("search", keyword);
      if (selectedWarehouse && selectedWarehouse !== "all") params.append("warehouse_id", selectedWarehouse);
      if (startDate) params.append("start_date", startDate);
      if (endDate) params.append("end_date", endDate);
      params.append("sort_by", sortBy);
      params.append("sort_dir", sortDir);

      const res = await api.get(`/inventory/transfers?${params.toString()}`);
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

  const selected = transfers.find((t: any) => t.id === selectedId);

  const sortedTransfers = sortTableData(transfers, sortOption, {
    getCode: (item: any) => item.transfer_no,
    getName: (item: any) => item.from_warehouse?.name || item.to_warehouse?.name,
    getDate: (item: any) => item.created_at || item.date,
  });
  const totalPages = Math.max(1, Math.ceil(sortedTransfers.length / pageSize));
  const paginated = sortedTransfers.slice((page - 1) * pageSize, page * pageSize);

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
          Hal {transfers.length === 0 ? "1/0" : `${page}/${totalPages}`}
        </span>
        <button
          type="button"
          disabled={page >= totalPages || transfers.length === 0}
          onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
          className="px-2 h-full hover:bg-slate-100 disabled:opacity-40 border-l border-slate-200 transition"
        >
          <ChevronRight className="w-3.5 h-3.5" />
        </button>
      </div>

      <button
        type="button"
        onClick={() => queryClient.invalidateQueries({ queryKey: ["transfers"] })}
        className="h-6 w-7 bg-white hover:bg-slate-50 border border-slate-300 text-sky-600 rounded flex items-center justify-center shadow-2xs"
        title="Cari"
      >
        <Search className="w-3.5 h-3.5 stroke-[2.5]" />
      </button>

      <button
        type="button"
        onClick={() => router.push("/inventory/transfers/new")}
        className="h-6 px-2.5 bg-[#00c875] hover:bg-[#00b066] text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition active:scale-95"
      >
        <Plus className="w-3.5 h-3.5 stroke-[3]" />
        <span>Tambah</span>
      </button>

      <button
        type="button"
        onClick={() => setReceiving(selected)}
        disabled={selected?.status !== "SENT" || !can("Transfer Item", "edit")}
        className="h-6 px-2.5 bg-[#3b82f6] hover:bg-blue-600 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition disabled:opacity-40"
      >
        <span>Terima</span>
      </button>

      <button
        type="button"
        onClick={() => setDeleteConfirmOpen(true)}
        disabled={!selected || selected.status === "CANCELLED" || !can("Transfer Item", "delete")}
        className="h-6 px-2.5 bg-[#ef4444] hover:bg-red-600 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition disabled:opacity-40"
      >
        <Trash2 className="w-3 h-3 stroke-[2.5]" />
        <span>Batalkan</span>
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
            Daftar Item Transfer
          </h1>
        </div>
      </div>

      {/* 2. FILTER SECTION (Matching Screenshot 10/11) */}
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
                const val = e.target.value;
                setSortOption(val);
                const { sortBy: sb, sortDir: sd } = parseSortValue(val);
                setSortBy(sb);
                setSortDir(sd);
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

      {/* 4. MAIN DATA TABLE (8 Columns matching Screenshot 10/11) */}
      <div className="flex-1 min-h-0 bg-white border border-slate-300 rounded overflow-auto shadow-2xs">
        <table className="w-full text-left text-[11px] border-collapse">
          <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 shadow-2xs">
            <tr className="bg-slate-50 border-b border-slate-300 text-slate-700 font-semibold">
              <th className="py-1 px-2.5 border-r border-slate-200">No Transaksi</th>
              <th className="py-1 px-2.5 border-r border-slate-200">Tanggal</th>
              <th className="py-1 px-2.5 border-r border-slate-200">Dari</th>
              <th className="py-1 px-2.5 border-r border-slate-200">Tujuan</th>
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
              paginated.map((tr: any) => {
                const isSelected = selectedId === tr.id;
                const cancelled = tr.status === "CANCELLED";
                return (
                  <React.Fragment key={tr.id}>
                  <tr
                    onClick={() => setSelectedId(isSelected ? null : tr.id)}
                    className={`border-b border-slate-200 cursor-pointer transition ${cancelled ? "opacity-60 " : ""}${
                      isSelected ? "bg-amber-100" : "hover:bg-slate-50"
                    }`}
                  >
                    <td className="py-1 px-2.5 border-r border-slate-200 font-medium text-slate-800">
                      {tr.transfer_no}
                      {tr.status === "SENT" && <span className="ml-1 text-amber-600 font-bold">(Dalam perjalanan)</span>}
                      {cancelled && <span className="ml-1 text-rose-600 font-bold">(Dibatalkan)</span>}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-slate-600">
                      {formatDate(tr.date)}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-slate-600">
                      {tr.from_warehouse?.name || "UTAMA"}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-slate-600">
                      {tr.to_warehouse?.name || "-"}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-slate-600 max-w-xs truncate">
                      {tr.notes || "-"}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-slate-600">
                      {tr.created_by_name || "-"}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-slate-600">
                      {tr.updated_by_name || "-"}
                    </td>
                    <td className="py-1 px-2.5 text-slate-600">
                      {tr.computer_name || "SERVER"}
                    </td>
                  </tr>
                  {isSelected && (
                    <tr className="border-b border-slate-200 bg-amber-50/60">
                      <td colSpan={8} className="px-4 py-2">
                        {cancelled && (
                          <div className="text-rose-700 mb-1">
                            Dibatalkan {dt(tr.cancelled_at, true)} oleh {tr.cancelled_by_name}: {tr.cancel_reason}
                          </div>
                        )}
                        {tr.received_at && (
                          <div className="text-emerald-700 mb-1">
                            Diterima {dt(tr.received_at, true)} oleh {tr.received_by_name}
                            {tr.shortage_action && `. Selisih ${tr.shortage_action === "LOSS" ? "hilang/rusak di jalan" : "kembali ke gudang asal"}: ${tr.receive_notes}`}
                          </div>
                        )}
                        {(tr.items || []).map((it: any) => (
                          <div key={it.id} className="text-slate-700">
                            {it.product_code} · {it.product_name} · Batch <b>{it.batch_number || "-"}</b> · ED {dt(it.expired_date)} · {num(it.qty, 2)} {it.unit_name}
                            {tr.received_at && it.received_qty !== it.qty && <b className="text-rose-700"> (diterima {num(it.received_qty, 2)})</b>}
                          </div>
                        ))}
                      </td>
                    </tr>
                  )}
                  </React.Fragment>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      {/* 5. BOTTOM TOOLBAR */}
      <div className="shrink-0 pt-0.5">{renderToolbar()}</div>

      {receiving && (
        <ReceiveTransferModal
          transfer={receiving}
          onClose={() => setReceiving(null)}
          onDone={(msg) => {
            setReceiving(null);
            queryClient.invalidateQueries({ queryKey: ["transfers"] });
            alert(msg);
          }}
        />
      )}
      {deleteConfirmOpen && selected && (
        <CancelDocModal
          title={"Batalkan " + selected.transfer_no}
          text="Barang kembali ke gudang asal dengan batch yang sama (bila sudah diterima, ditarik dari gudang tujuan). Dokumen tetap tersimpan dengan status Dibatalkan."
          url={`/inventory/transfers/${selected.id}`}
          onClose={() => setDeleteConfirmOpen(false)}
          onDone={(msg) => {
            setDeleteConfirmOpen(false);
            queryClient.invalidateQueries({ queryKey: ["transfers"] });
            alert(msg);
          }}
        />
      )}
    </div>
  );
}
