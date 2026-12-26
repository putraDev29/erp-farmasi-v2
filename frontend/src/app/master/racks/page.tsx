"use client";

import { usePrintAll } from "@/lib/usePrintAll";
import React, { useEffect, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, Pencil, X, Warehouse, Wand2, Download } from "lucide-react";
import { api } from "@/lib/api";
import { DOSAGE_FORMS, RackLocation } from "@/lib/rackLocations";
import { MasterToolbarButtons } from "@/components/common/MasterToolbarButtons";
import { TableSortSelect, sortTableData } from "@/components/common/TableSortSelect";

const errMsg = (e: any) => e?.response?.data?.message || e?.message || "Terjadi kesalahan";

export default function RacksPage() {
  const qc = useQueryClient();
  const [tab, setTab] = useState<"racks" | "dosage">("racks");

  // Filters & Pagination
  const [keyword, setKeyword] = useState("");
  const [searchParam, setSearchParam] = useState("");
  const [kindFilter, setKindFilter] = useState<"ALL" | "KHUSUS" | "ABJAD">("ALL");
  const [sortOption, setSortOption] = useState<string>("code_asc");
  const [page, setPage] = useState(1);
  const printing = usePrintAll(page, setPage);
  const pageSize = 15;
  const [selectedId, setSelectedId] = useState<string | null>(null);

  // Modal State
  const [modal, setModal] = useState<null | {
    id?: string;
    code: string;
    name: string;
    kind: string;
    notes: string;
    is_active: boolean;
  }>(null);

  useEffect(() => {
    if (searchParam === keyword) return;
    const t = setTimeout(() => {
      setSearchParam(keyword);
      setPage(1);
    }, 300);
    return () => clearTimeout(t);
  }, [keyword, searchParam]);

  const { data: racks = [], isLoading } = useQuery({
    queryKey: ["rack-locations", "all"],
    queryFn: async () => ((await api.get("/rack-locations")).data?.data || []) as RackLocation[],
  });

  const { data: unlisted = [] } = useQuery({
    queryKey: ["rack-locations-unlisted"],
    queryFn: async () =>
      ((await api.get("/rack-locations/unlisted")).data?.data || []) as { name: string; products: number }[],
  });

  const refresh = () =>
    ["rack-locations", "rack-locations-unlisted", "rack-suggest", "dosage-preview"].forEach((k) =>
      qc.invalidateQueries({ queryKey: [k] })
    );

  const save = useMutation({
    mutationFn: async (m: NonNullable<typeof modal>) =>
      m.id
        ? api.put(`/rack-locations/${m.id}`, {
            name: m.name,
            kind: m.kind,
            notes: m.notes,
            is_active: m.is_active,
          })
        : api.post("/rack-locations", {
            code: m.code,
            name: m.name,
            kind: m.kind,
            notes: m.notes,
          }),
    onSuccess: () => {
      setModal(null);
      refresh();
    },
    onError: (e: any) => alert("Gagal menyimpan rak: " + errMsg(e)),
  });

  const remove = useMutation({
    mutationFn: async (id: string) => api.delete(`/rack-locations/${id}`),
    onSuccess: () => {
      setSelectedId(null);
      refresh();
    },
    onError: (e: any) => alert("Gagal menghapus rak: " + errMsg(e)),
  });

  const seed = useMutation({
    mutationFn: async () => api.post("/rack-locations/seed"),
    onSuccess: (r: any) => {
      refresh();
      alert(r.data?.message || "Rak standar dibuat");
    },
    onError: (e: any) => alert("Gagal membuat rak standar: " + errMsg(e)),
  });

  const importOld = useMutation({
    mutationFn: async () => api.post("/rack-locations/import-unlisted"),
    onSuccess: (r: any) => {
      refresh();
      alert(r.data?.message || "Rak diimpor");
    },
    onError: (e: any) => alert("Gagal mengimpor rak: " + errMsg(e)),
  });

  const filteredRacks = racks.filter((r) => {
    if (kindFilter !== "ALL" && r.kind !== kindFilter) return false;
    if (!searchParam.trim()) return true;
    const term = searchParam.trim().toLowerCase();
    return (
      r.code?.toLowerCase().includes(term) ||
      r.name?.toLowerCase().includes(term) ||
      r.notes?.toLowerCase().includes(term)
    );
  });

  const sortedRacks = sortTableData(filteredRacks, sortOption, {
    getCode: (r) => r.code,
    getName: (r) => r.name,
    getDate: (r: any) => r.created_at || r.id,
  });

  const totalPages = Math.max(1, Math.ceil(sortedRacks.length / pageSize));
  const paginatedData = printing ? sortedRacks : sortedRacks.slice((page - 1) * pageSize, page * pageSize);
  const selectedRack = racks.find((r) => r.id === selectedId);

  const handleOpenAdd = () => {
    setModal({ code: "", name: "", kind: "KHUSUS", notes: "", is_active: true });
  };

  const handleOpenEdit = (item?: RackLocation) => {
    const target = item || selectedRack;
    if (!target) {
      alert("Silakan pilih rak terlebih dahulu.");
      return;
    }
    setSelectedId(target.id);
    setModal({
      id: target.id,
      code: target.code,
      name: target.name,
      kind: target.kind,
      notes: target.notes || "",
      is_active: target.is_active,
    });
  };

  const handleDelete = () => {
    if (!selectedRack) {
      alert("Silakan pilih rak yang ingin dihapus.");
      return;
    }
    if (selectedRack.used > 0) {
      alert(`Rak "${selectedRack.code}" masih dipakai oleh ${selectedRack.used} obat dan tidak dapat dihapus.`);
      return;
    }
    if (confirm(`Apakah Anda yakin ingin menghapus rak "${selectedRack.code}"?`)) {
      remove.mutate(selectedRack.id);
    }
  };

  const renderToolbar = () => (
    <div className="flex flex-wrap items-center gap-1.5 py-1">
      <div className="inline-flex items-center border border-slate-300 rounded bg-white text-xs text-slate-700 shadow-xs h-6">
        <button
          onClick={() => setPage((p) => Math.max(1, p - 1))}
          disabled={page <= 1}
          className="px-2.5 h-full hover:bg-slate-100 disabled:opacity-40 border-r border-slate-200 transition"
          title="Halaman Sebelumnya"
        >
          &lt;
        </button>
        <span className="px-3 h-full flex items-center font-medium">
          Hal {page}/{totalPages}
        </span>
        <button
          onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
          disabled={page >= totalPages}
          className="px-2.5 h-full hover:bg-slate-100 disabled:opacity-40 border-l border-slate-200 transition"
          title="Halaman Berikutnya"
        >
          &gt;
        </button>
      </div>

      <MasterToolbarButtons
        onAdd={handleOpenAdd}
        onEdit={() => handleOpenEdit()}
        editDisabled={!selectedId}
        onDelete={handleDelete}
        deleteDisabled={!selectedId || (selectedRack?.used || 0) > 0}
        onPrint={() => window.print()}
        extraButtons={
          <button
            type="button"
            onClick={() => seed.mutate()}
            disabled={seed.isPending}
            className="h-6 px-2.5 bg-white hover:bg-slate-50 border border-slate-300 text-slate-700 font-medium rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition disabled:opacity-40"
            title="Buat rak standar (Prekursor, OOT, Injeksi, Salep, dan A-Z)"
          >
            <Wand2 className="w-3 h-3 text-sky-600" />
            <span>Buat Rak Standar</span>
          </button>
        }
      />
    </div>
  );

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1 text-xs select-none">
      {/* Header */}
      <div className="shrink-0 flex items-center gap-2 border-b border-slate-200 pb-1">
        <button
          onClick={() => window.history.back()}
          className="p-1 text-slate-600 hover:text-slate-900 rounded hover:bg-slate-100 transition"
        >
          <ChevronLeft className="w-5 h-5" />
        </button>
        <h1 className="text-base font-semibold text-slate-800 tracking-tight">Daftar Rak</h1>

        <div className="ml-auto flex items-center gap-1">
          <button
            type="button"
            onClick={() => setTab("racks")}
            className={`h-6 px-3 rounded text-[11px] font-semibold transition ${
              tab === "racks"
                ? "bg-sky-600 text-white shadow-2xs"
                : "bg-slate-100 hover:bg-slate-200 text-slate-700"
            }`}
          >
            Daftar Rak
          </button>
          <button
            type="button"
            onClick={() => setTab("dosage")}
            className={`h-6 px-3 rounded text-[11px] font-semibold transition ${
              tab === "dosage"
                ? "bg-sky-600 text-white shadow-2xs"
                : "bg-slate-100 hover:bg-slate-200 text-slate-700"
            }`}
          >
            Bentuk Sediaan Obat
          </button>
        </div>
      </div>

      {tab === "racks" && (
        <>
          {/* Filter Bar */}
          <div className="shrink-0 bg-white border border-slate-200 rounded p-2 shadow-2xs space-y-1.5">
            <div className="flex flex-wrap items-center gap-3 text-xs">
              <label className="text-slate-700 font-medium">Kata Kunci :</label>
              <input
                type="text"
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    setSearchParam(keyword);
                    setPage(1);
                  }
                }}
                placeholder="Cari kode, nama rak, keterangan..."
                className="flex-1 max-w-xs h-6 px-2.5 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-blue-500 text-xs"
              />
              <div className="flex items-center gap-1.5">
                <label className="text-slate-700 font-medium">Jenis :</label>
                <select
                  value={kindFilter}
                  onChange={(e) => {
                    setKindFilter(e.target.value as "ALL" | "KHUSUS" | "ABJAD");
                    setPage(1);
                  }}
                  className="h-6 px-2 rounded border border-slate-300 bg-white text-xs focus:outline-none focus:ring-1 focus:ring-blue-500"
                >
                  <option value="ALL">Semua</option>
                  <option value="KHUSUS">Khusus</option>
                  <option value="ABJAD">Abjad</option>
                </select>
              </div>
              <div className="w-64">
                <TableSortSelect
                  value={sortOption}
                  onChange={(val) => {
                    setSortOption(val);
                    setPage(1);
                  }}
                  codeLabel="Kode Rak"
                  nameLabel="Nama Rak"
                  compact
                />
              </div>
            </div>
          </div>

          {/* Unlisted rack warning */}
          {unlisted.length > 0 && (
            <div className="shrink-0 rounded border border-amber-300 bg-amber-50 text-amber-900 px-3 py-1.5 flex flex-wrap items-center gap-2 text-[11px]">
              <span>
                <b>{unlisted.length} nama rak</b> sudah dipakai obat tetapi belum ada di daftar:{" "}
                {unlisted
                  .slice(0, 8)
                  .map((u) => `${u.name} (${u.products})`)
                  .join(", ")}
                {unlisted.length > 8 ? ", ..." : ""}
              </span>
              <button
                type="button"
                onClick={() => importOld.mutate()}
                disabled={importOld.isPending}
                className="ml-auto h-6 px-2.5 flex items-center gap-1 rounded bg-amber-600 hover:bg-amber-700 text-white font-medium text-[11px] disabled:opacity-50"
              >
                <Download size={12} />
                <span>Impor ke daftar</span>
              </button>
            </div>
          )}

          {/* Top Toolbar */}
          <div className="shrink-0">{renderToolbar()}</div>

          {/* Table Section */}
          <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded shadow-2xs overflow-auto">
            <table className="w-full text-left text-xs border-collapse">
              <thead className="bg-slate-100 text-slate-700 font-semibold text-[11px] border-b border-slate-200 sticky top-0 z-10 shadow-2xs">
                <tr>
                  <th className="py-2 px-2.5 w-10 text-center border-r border-slate-200">Aksi</th>
                  <th className="py-2 px-4 border-r border-slate-200 w-40">Kode Rak</th>
                  <th className="py-2 px-4 border-r border-slate-200">Nama Rak</th>
                  <th className="py-2 px-4 border-r border-slate-200 w-28">Jenis</th>
                  <th className="py-2 px-4 border-r border-slate-200 w-28 text-right">Dipakai Obat</th>
                  <th className="py-2 px-4 border-r border-slate-200 w-24 text-center">Status</th>
                  <th className="py-2 px-4">Keterangan</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {isLoading ? (
                  <tr>
                    <td colSpan={7} className="py-8 text-center text-slate-400">
                      Memuat data rak...
                    </td>
                  </tr>
                ) : paginatedData.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="py-8 text-center text-slate-400">
                      <Warehouse className="inline mr-1.5" size={14} />
                      {racks.length === 0
                        ? 'Belum ada data rak. Klik "Buat Rak Standar" untuk membuat Prekursor, OOT, Injeksi, Salep, dan rak A-Z.'
                        : "Data rak tidak ditemukan."}
                    </td>
                  </tr>
                ) : (
                  paginatedData.map((r) => {
                    const isSelected = selectedId === r.id;
                    return (
                      <tr
                        key={r.id}
                        onClick={() => setSelectedId(r.id)}
                        onDoubleClick={() => handleOpenEdit(r)}
                        className={`cursor-pointer transition border-b border-slate-100 ${
                          isSelected
                            ? "bg-sky-50/80 font-medium text-sky-950"
                            : "hover:bg-slate-50/80 text-slate-800"
                        } ${r.is_active ? "" : "opacity-60"}`}
                      >
                        <td className="py-2 px-2 text-center border-r border-slate-100">
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation();
                              handleOpenEdit(r);
                            }}
                            className="p-1 text-sky-600 hover:text-sky-800 hover:bg-sky-100 rounded transition"
                            title="Edit Rak"
                          >
                            <Pencil className="w-3.5 h-3.5" />
                          </button>
                        </td>
                        <td className="py-2 px-4 border-r border-slate-100 font-mono font-semibold text-slate-900">
                          {r.code}
                        </td>
                        <td className="py-2 px-4 border-r border-slate-100 font-medium text-slate-900">
                          {r.name}
                        </td>
                        <td className="py-2 px-4 border-r border-slate-100">
                          <span
                            className={`px-1.5 py-0.5 rounded text-[10px] font-semibold ${
                              r.kind === "KHUSUS"
                                ? "bg-amber-100 text-amber-800"
                                : "bg-sky-100 text-sky-800"
                            }`}
                          >
                            {r.kind === "KHUSUS" ? "Khusus" : "Abjad"}
                          </span>
                        </td>
                        <td className="py-2 px-4 border-r border-slate-100 text-right font-mono">
                          {r.used}
                        </td>
                        <td className="py-2 px-4 border-r border-slate-100 text-center">
                          <span
                            className={`px-1.5 py-0.5 rounded text-[10px] font-semibold ${
                              r.is_active
                                ? "bg-emerald-100 text-emerald-700"
                                : "bg-slate-200 text-slate-600"
                            }`}
                          >
                            {r.is_active ? "Aktif" : "Nonaktif"}
                          </span>
                        </td>
                        <td className="py-2 px-4 text-slate-700">{r.notes || "-"}</td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>

          {/* Bottom Toolbar */}
          <div className="shrink-0 pt-0.5">{renderToolbar()}</div>
        </>
      )}

      {tab === "dosage" && <DosageTab onApplied={refresh} />}

      {/* Add / Edit Modal */}
      {modal && (
        <div className="fixed inset-0 z-50 bg-black/40 backdrop-blur-xs flex items-center justify-center p-4">
          <div className="bg-white rounded-xl shadow-2xl max-w-md w-full border border-slate-200 overflow-hidden animate-in fade-in zoom-in-95 duration-150">
            <div className="flex items-center justify-between px-5 py-3.5 bg-slate-50 border-b border-slate-200">
              <div className="flex items-center gap-2">
                <Warehouse className="w-5 h-5 text-sky-600" />
                <h2 className="text-sm font-bold text-slate-800">
                  {modal.id ? "Edit Data Rak" : "Tambah Rak Baru"}
                </h2>
              </div>
              <button
                type="button"
                onClick={() => setModal(null)}
                className="text-slate-400 hover:text-slate-600 rounded p-1 hover:bg-slate-200/60 transition"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                save.mutate(modal);
              }}
              className="p-5 space-y-3.5 text-xs"
            >
              <div>
                <label className="block text-slate-700 font-semibold mb-1">
                  Kode Rak <span className="text-rose-500">*</span>
                </label>
                <input
                  type="text"
                  required
                  disabled={!!modal.id}
                  value={modal.code}
                  onChange={(e) => setModal({ ...modal, code: e.target.value.toUpperCase() })}
                  placeholder="Mis. P atau PREKURSOR"
                  maxLength={100}
                  className="w-full h-8 px-3 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500 disabled:bg-slate-100"
                />
              </div>

              <div>
                <label className="block text-slate-700 font-semibold mb-1">
                  Nama Rak <span className="text-rose-500">*</span>
                </label>
                <input
                  type="text"
                  required
                  value={modal.name}
                  onChange={(e) => setModal({ ...modal, name: e.target.value })}
                  placeholder="Contoh: Rak P / Rak Prekursor"
                  maxLength={150}
                  className="w-full h-8 px-3 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                />
              </div>

              <div>
                <label className="block text-slate-700 font-semibold mb-1">Jenis</label>
                <select
                  value={modal.kind}
                  onChange={(e) => setModal({ ...modal, kind: e.target.value })}
                  className="w-full h-8 px-3 rounded border border-slate-300 bg-white focus:outline-none focus:ring-1 focus:ring-sky-500"
                >
                  <option value="ABJAD">Abjad (huruf pertama nama obat)</option>
                  <option value="KHUSUS">Khusus (prekursor, OOT, injeksi, salep, dll.)</option>
                </select>
              </div>

              <div>
                <label className="block text-slate-700 font-semibold mb-1">Keterangan</label>
                <input
                  type="text"
                  value={modal.notes}
                  onChange={(e) => setModal({ ...modal, notes: e.target.value })}
                  placeholder="Keterangan tambahan..."
                  maxLength={300}
                  className="w-full h-8 px-3 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                />
              </div>

              {modal.id && (
                <label className="flex items-center gap-2 text-slate-700 font-medium cursor-pointer">
                  <input
                    type="checkbox"
                    checked={modal.is_active}
                    onChange={(e) => setModal({ ...modal, is_active: e.target.checked })}
                  />
                  <span>Aktif</span>
                </label>
              )}

              <div className="flex justify-end gap-2 pt-3 border-t border-slate-200">
                <button
                  type="button"
                  onClick={() => setModal(null)}
                  className="px-4 py-2 border border-slate-300 rounded-lg text-slate-700 hover:bg-slate-50 transition"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={save.isPending || !modal.code.trim()}
                  className="px-4 py-2 bg-emerald-600 hover:bg-emerald-700 text-white font-medium rounded-lg shadow-sm transition disabled:opacity-50 disabled:cursor-not-allowed"
                >
                  {save.isPending ? "Menyimpan..." : "Simpan Data"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}

interface DosageRow {
  id: string;
  code: string;
  name: string;
  drug_classification: string;
  dosage_form: string;
  guess: string;
  suggested_rack: string;
}

/** Tebakan bentuk sediaan dari nama obat. Tidak ada yang tersimpan sebelum Admin menekan "Terapkan". */
function DosageTab({ onApplied }: { onApplied: () => void }) {
  const [onlyEmpty, setOnlyEmpty] = useState(true);
  const [pick, setPick] = useState<Record<string, string>>({});
  const { data: rows = [], isLoading } = useQuery({
    queryKey: ["dosage-preview", onlyEmpty],
    queryFn: async () =>
      ((await api.get("/rack-locations/dosage-preview", { params: onlyEmpty ? { empty: 1 } : {} })).data?.data ||
        []) as DosageRow[],
  });
  const value = (r: DosageRow) => pick[r.id] ?? r.dosage_form ?? r.guess ?? "";
  const items = rows
    .filter((r) => value(r) && value(r) !== (r.dosage_form || ""))
    .map((r) => ({ product_id: r.id, dosage_form: value(r) }));
  const apply = useMutation({
    mutationFn: async () => api.post("/rack-locations/dosage-apply", { items }),
    onSuccess: (r: any) => {
      setPick({});
      onApplied();
      alert(r.data?.message || "Bentuk sediaan disimpan");
    },
    onError: (e: any) => alert("Gagal menyimpan bentuk sediaan: " + errMsg(e)),
  });

  return (
    <div className="flex flex-col flex-1 min-h-0 space-y-1.5">
      <div className="shrink-0 bg-white border border-slate-200 rounded p-2 shadow-2xs flex flex-wrap items-center gap-3 text-xs">
        <label className="flex items-center gap-1.5 text-slate-700 font-medium cursor-pointer">
          <input
            type="checkbox"
            checked={onlyEmpty}
            onChange={(e) => setOnlyEmpty(e.target.checked)}
          />
          <span>Hanya yang belum diisi</span>
        </label>
        <span className="text-slate-500">
          {rows.length} obat • {items.length} akan disimpan
        </span>
        <button
          type="button"
          onClick={() => apply.mutate()}
          disabled={apply.isPending || items.length === 0}
          className="ml-auto h-6 px-3 rounded bg-emerald-600 hover:bg-emerald-700 text-white font-medium text-[11px] disabled:opacity-40 transition"
        >
          Terapkan ({items.length})
        </button>
      </div>

      <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded shadow-2xs overflow-auto">
        <table className="w-full text-left text-xs border-collapse">
          <thead className="bg-slate-100 text-slate-700 font-semibold text-[11px] border-b border-slate-200 sticky top-0 z-10 shadow-2xs">
            <tr>
              <th className="py-2 px-4 border-r border-slate-200 w-36">Kode</th>
              <th className="py-2 px-4 border-r border-slate-200">Nama Obat</th>
              <th className="py-2 px-4 border-r border-slate-200 w-36">Golongan</th>
              <th className="py-2 px-4 border-r border-slate-200 w-52">Bentuk Sediaan</th>
              <th className="py-2 px-4 w-32">Rak Saran</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {isLoading ? (
              <tr>
                <td colSpan={5} className="py-8 text-center text-slate-400">
                  Memuat data obat...
                </td>
              </tr>
            ) : rows.length === 0 ? (
              <tr>
                <td colSpan={5} className="py-8 text-center text-slate-400">
                  Tidak ada obat yang perlu diisi.
                </td>
              </tr>
            ) : (
              rows.map((r) => (
                <tr key={r.id} className="hover:bg-slate-50/80 border-b border-slate-100">
                  <td className="py-2 px-4 border-r border-slate-100 font-mono">{r.code}</td>
                  <td className="py-2 px-4 border-r border-slate-100 text-slate-900">{r.name}</td>
                  <td className="py-2 px-4 border-r border-slate-100 text-slate-700">
                    {r.drug_classification || "-"}
                  </td>
                  <td className="py-1.5 px-3 border-r border-slate-100">
                    <select
                      value={value(r)}
                      onChange={(e) => setPick({ ...pick, [r.id]: e.target.value })}
                      className={`w-full h-6 px-2 rounded border text-xs bg-white focus:outline-none focus:ring-1 focus:ring-sky-500 ${
                        !r.dosage_form && r.guess && pick[r.id] === undefined
                          ? "border-amber-400 bg-amber-50"
                          : "border-slate-300"
                      }`}
                    >
                      <option value="">- belum diisi -</option>
                      {DOSAGE_FORMS.map((d) => (
                        <option key={d.value} value={d.value}>
                          {d.label}
                        </option>
                      ))}
                    </select>
                  </td>
                  <td className="py-2 px-4 font-mono font-semibold text-slate-900">
                    {r.suggested_rack}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}
