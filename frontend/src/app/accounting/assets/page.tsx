"use client";

import React, { useState, useMemo } from "react";
import { useRouter } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  ChevronLeft as BackIcon,
  Search,
  Plus,
  Pencil,
  Trash2,
  ChevronLeft,
  ChevronRight,
  ArrowUpDown,
  Save,
  AlertTriangle,
} from "lucide-react";
import { api, formatCurrency, formatDateOnly } from "@/lib/api";
import { addMonths, periodLabel, splitAssetAccounts, todayStr } from "@/lib/assets";
import SearchableAccountSelect from "@/components/common/SearchableAccountSelect";
import { useUnchanged } from "@/lib/useUnchanged";

export default function FixedAssetsPage() {
  const router = useRouter();
  const queryClient = useQueryClient();

  // Mode: "list" or "form"
  const [viewMode, setViewMode] = useState<"list" | "form">("list");
  const [editingId, setEditingId] = useState<string | null>(null);

  // Filters (List)
  const [keyword, setKeyword] = useState("");
  const [sortBy, setSortBy] = useState("Tanggal Perolehan");
  const [sortOrder, setSortOrder] = useState<"asc" | "desc">("desc");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [page, setPage] = useState(1);
  const pageSize = 20;

  // Form State (Aset Baru - Screenshot 3)
  const [kodeAset, setKodeAset] = useState("Auto");
  const [namaAset, setNamaAset] = useState("");
  const [jumlahAset, setJumlahAset] = useState<number>(1);
  const [nilaiAset, setNilaiAset] = useState<number>(0);
  const [umurBulan, setUmurBulan] = useState<number>(48);
  const [nilaiSisa, setNilaiSisa] = useState<number>(0);
  const [akumAwal, setAkumAwal] = useState<number>(0);
  const [tglPerolehan, setTglPerolehan] = useState(todayStr);
  const [bulanMulai, setBulanMulai] = useState(""); // kosong = bulan perolehan
  const [akunAsetId, setAkunAsetId] = useState("");
  const [akunBebanId, setAkunBebanId] = useState("");
  const [akunAkumId, setAkunAkumId] = useState("");
  const [grupAsetId, setGrupAsetId] = useState("");
  const [nonDepresiasi, setNonDepresiasi] = useState(false);
  const [nonJurnal, setNonJurnal] = useState(false);
  const [kreditAkunId, setKreditAkunId] = useState("");

  // Queries
  const { data: accounts = [] } = useQuery({
    queryKey: ["accounts"],
    queryFn: async () => {
      const res = await api.get("/accounting/accounts");
      return res.data?.data || [];
    },
  });

  const { data: assetGroups = [] } = useQuery({
    queryKey: ["asset-groups"],
    queryFn: async () => {
      const res = await api.get("/accounting/assets/groups");
      return res.data?.data || [];
    },
  });

  const { data: assets = [], isLoading } = useQuery({
    queryKey: ["fixed-assets"],
    queryFn: async () => {
      const res = await api.get("/accounting/fixed-assets");
      return res.data?.data || [];
    },
  });

  const { assetAccounts, expenseAccounts, accumAccounts, creditAccounts } = useMemo(() => splitAssetAccounts(accounts), [accounts]);

  // Yang sudah masuk jurnal / sudah disusutkan terkunci (aturan sama di backend)
  const editing = editingId ? assets.find((a: any) => a.id === editingId) : null;
  const lockDep = !!editing?.deprec_count;
  const lockBase = lockDep || !!editing?.acquisition_journal_id;
  const totalNilai = Math.round(jumlahAset * nilaiAset * 100) / 100;
  const mulai = bulanMulai || tglPerolehan.slice(0, 7);
  const perBulan = umurBulan > 0 ? Math.round(((totalNilai - nilaiSisa) / umurBulan) * 100) / 100 : 0;
  const sisaBulan = perBulan > 0 ? Math.max(0, Math.round((totalNilai - nilaiSisa - akumAwal) / perBulan)) : 0;

  // Grup mengisi akun dan umur ekonomis
  const pilihGrup = (id: string) => {
    setGrupAsetId(id);
    const g = assetGroups.find((x: any) => x.id === id);
    if (!g || lockDep) return;
    if (g.asset_acc_id && !lockBase) setAkunAsetId(g.asset_acc_id);
    if (g.deprec_acc_id) setAkunBebanId(g.deprec_acc_id);
    if (g.accum_acc_id) setAkunAkumId(g.accum_acc_id);
    if (g.useful_life_year) setUmurBulan(g.useful_life_year * 12);
  };

  // Sorting & Filtering
  const filteredAssets = useMemo(() => {
    return assets
      .filter((a: any) => {
        if (keyword) {
          const q = keyword.toLowerCase();
          const matchCode = (a.asset_code || "").toLowerCase().includes(q);
          const matchName = (a.name || "").toLowerCase().includes(q);
          if (!matchCode && !matchName) return false;
        }
        return true;
      })
      .sort((a: any, b: any) => {
        if (sortBy === "Tanggal Perolehan") {
          const da = new Date(a.acquisition_date).getTime();
          const db = new Date(b.acquisition_date).getTime();
          return sortOrder === "asc" ? da - db : db - da;
        }
        return sortOrder === "asc"
          ? (a.asset_code || "").localeCompare(b.asset_code || "")
          : (b.asset_code || "").localeCompare(a.asset_code || "");
      });
  }, [assets, keyword, sortBy, sortOrder]);

  const totalPages = Math.max(1, Math.ceil(filteredAssets.length / pageSize));
  const paginated = filteredAssets.slice((page - 1) * pageSize, page * pageSize);

  // Mutations
  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!namaAset.trim()) {
        throw new Error("Nama aset wajib diisi");
      }
      if (!nonDepresiasi && !(Number(umurBulan) > 0)) {
        throw new Error("Umur ekonomis wajib diisi, atau centang Aset Non Depresiasi");
      }
      if (Number(nilaiAset) <= 0) {
        throw new Error("Nilai aset harus lebih besar dari 0");
      }

      const payload = {
        asset_code: kodeAset,
        name: namaAset.trim(),
        acquisition_date: tglPerolehan,
        qty: Number(jumlahAset),
        // Nilai terkunci dikirim persis sama supaya pembulatan per unit tidak mengubah totalnya
        unit_cost: lockBase ? editing.acquisition_cost / Number(jumlahAset || 1) : Number(nilaiAset),
        salvage_value: nonDepresiasi ? 0 : Number(nilaiSisa),
        useful_life_months: nonDepresiasi ? 0 : Number(umurBulan),
        opening_accum: nonDepresiasi || !nonJurnal ? 0 : Number(akumAwal),
        deprec_start: nonDepresiasi ? "" : mulai,
        asset_group_id: grupAsetId || null,
        asset_account_id: akunAsetId || null,
        deprec_account_id: nonDepresiasi ? null : akunBebanId || null,
        accum_deprec_acc_id: nonDepresiasi ? null : akunAkumId || null,
        non_journal: nonJurnal,
        credit_account_id: nonJurnal ? null : kreditAkunId || null,
      };

      if (editingId) {
        return await api.put(`/accounting/fixed-assets/${editingId}`, payload);
      }
      return await api.post("/accounting/fixed-assets", payload);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["fixed-assets"] });
      alert("Aset berhasil disimpan.");
      setViewMode("list");
      resetForm();
    },
    onError: (err: any) => {
      alert("Gagal menyimpan aset: " + (err.response?.data?.message || err.message));
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async (id: string) => {
      return await api.delete(`/accounting/fixed-assets/${id}`);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["fixed-assets"] });
      setSelectedId(null);
      alert("Aset berhasil dihapus.");
    },
    onError: (err: any) => {
      alert("Gagal menghapus aset: " + (err.response?.data?.message || err.message));
    },
  });

  const resetForm = () => {
    setEditingId(null);
    setKodeAset("Auto");
    setNamaAset("");
    setJumlahAset(1);
    setNilaiAset(0);
    setUmurBulan(48);
    setNilaiSisa(0);
    setAkumAwal(0);
    setTglPerolehan(todayStr());
    setBulanMulai("");
    setGrupAsetId("");
    setAkunAsetId("");
    setAkunBebanId("");
    setAkunAkumId("");
    setNonDepresiasi(false);
    setNonJurnal(false);
    setKreditAkunId("");
  };

  const handleOpenCreate = () => {
    resetForm();
    if (assetGroups.length > 0) pilihGrup(assetGroups[0].id);
    setViewMode("form");
  };

  const handleOpenEdit = () => {
    if (!selectedId) return;
    const a = assets.find((x: any) => x.id === selectedId);
    if (!a) return;
    const tgl = new Date(a.acquisition_date).toLocaleDateString("en-CA", { timeZone: "Asia/Jakarta" });
    setEditingId(a.id);
    setKodeAset(a.asset_code);
    setNamaAset(a.name);
    setJumlahAset(a.qty);
    setNilaiAset(Math.round((a.acquisition_cost / a.qty) * 100) / 100);
    setUmurBulan(a.useful_life_months);
    setNilaiSisa(a.salvage_value);
    setAkumAwal(a.opening_accum);
    setTglPerolehan(tgl);
    setBulanMulai(a.deprec_start === tgl.slice(0, 7) ? "" : a.deprec_start);
    setGrupAsetId(a.asset_group_id || "");
    setAkunAsetId(a.asset_account_id || "");
    setAkunBebanId(a.deprec_account_id || "");
    setAkunAkumId(a.accum_deprec_acc_id || "");
    setNonDepresiasi(a.useful_life_months === 0);
    setNonJurnal(!a.acquisition_journal_id);
    setKreditAkunId(a.credit_account_id || "");
    setViewMode("form");
  };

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
          Hal {filteredAssets.length === 0 ? "1 / 0" : `${page} / ${totalPages}`}
        </span>
        <button
          type="button"
          disabled={page >= totalPages || filteredAssets.length === 0}
          onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
          className="px-2 h-full hover:bg-slate-100 disabled:opacity-40 border-l border-slate-200 transition"
        >
          <ChevronRight className="w-3.5 h-3.5" />
        </button>
      </div>

      <button
        type="button"
        onClick={handleOpenCreate}
        className="h-6 w-7 bg-[#00c875] hover:bg-[#00b066] text-white rounded flex items-center justify-center shadow-2xs transition active:scale-95"
        title="Tambah Aset"
      >
        <Plus className="w-4 h-4 stroke-[3]" />
      </button>

      <button
        type="button"
        disabled={!selectedId}
        onClick={handleOpenEdit}
        className="h-6 w-7 bg-[#3b82f6] hover:bg-blue-600 text-white rounded flex items-center justify-center shadow-2xs transition disabled:opacity-40"
        title="Ubah Aset"
      >
        <Pencil className="w-3.5 h-3.5 stroke-[2.5]" />
      </button>

      <button
        type="button"
        disabled={!selectedId}
        onClick={() => {
          if (confirm("Apakah Anda yakin ingin menghapus data aset ini?")) {
            deleteMutation.mutate(selectedId!);
          }
        }}
        className="h-6 w-7 bg-[#ef4444] hover:bg-red-600 text-white rounded flex items-center justify-center shadow-2xs transition disabled:opacity-40"
        title="Hapus Aset"
      >
        <Trash2 className="w-3.5 h-3.5 stroke-[2.5]" />
      </button>
    </div>
  );

  const unchanged = useUnchanged([namaAset, jumlahAset, nilaiAset, umurBulan, nilaiSisa, akumAwal, tglPerolehan, bulanMulai, akunAsetId, akunBebanId, akunAkumId, grupAsetId, nonDepresiasi, nonJurnal, kreditAkunId], viewMode === "form" && editingId);
  return (
    <div className="flex flex-col h-full min-h-0 space-y-1 text-xs select-none bg-[#fafbfc]">
      {/* 1. Header */}
      <div className="shrink-0 flex items-center justify-between border-b border-slate-200 pb-1 px-1">
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => (viewMode === "form" ? setViewMode("list") : router.back())}
            className="text-slate-600 hover:text-slate-900"
            title="Kembali"
          >
            <BackIcon className="w-4 h-4" />
          </button>
          <h1 className="text-sm font-bold text-slate-800">
            {viewMode === "form" ? (editingId ? "Ubah Aset" : "Aset Baru") : "Daftar Aset"}
          </h1>
        </div>
      </div>

      {viewMode === "list" ? (
        /* ======================== LIST VIEW (Screenshot 2) ======================== */
        <div className="flex-1 min-h-0 flex flex-col space-y-1 overflow-hidden">
          {/* Filter Bar */}
          <div className="shrink-0 bg-white p-2 rounded border border-slate-200 shadow-2xs">
            <div className="flex flex-wrap items-end gap-2 text-[11px]">
              <div className="flex-1 min-w-[200px]">
                <label className="block text-slate-600 font-semibold mb-0.5">Kata Kunci :</label>
                <input
                  type="text"
                  value={keyword}
                  onChange={(e) => setKeyword(e.target.value)}
                  placeholder="Cari aset..."
                  className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-sky-500"
                />
              </div>

              <div className="w-48">
                <label className="block text-slate-600 font-semibold mb-0.5">Urut Berdasar :</label>
                <div className="flex items-center gap-1">
                  <select
                    value={sortBy}
                    onChange={(e) => setSortBy(e.target.value)}
                    className="flex-1 h-6 px-2 border border-slate-300 rounded bg-white text-[11px] focus:outline-none focus:border-sky-500"
                  >
                    <option value="Tanggal Perolehan">Tanggal Perolehan</option>
                    <option value="Kode Aset">Kode Aset</option>
                  </select>
                  <button
                    type="button"
                    onClick={() => setSortOrder((o) => (o === "asc" ? "desc" : "asc"))}
                    className="h-6 w-7 bg-white hover:bg-slate-50 border border-slate-300 rounded flex items-center justify-center text-slate-600"
                  >
                    <ArrowUpDown className="w-3 h-3" />
                  </button>
                </div>
              </div>

              <button
                type="button"
                onClick={() => queryClient.invalidateQueries({ queryKey: ["fixed-assets"] })}
                className="h-6 px-3 bg-[#3b82f6] hover:bg-blue-600 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition active:scale-95"
              >
                <Search className="w-3.5 h-3.5 stroke-[2.5]" />
                <span>Cari</span>
              </button>
            </div>
          </div>

          {/* Toolbar */}
          <div className="shrink-0">
            {renderToolbar()}
          </div>

          {/* Table (Screenshot 2: Kode Aset | Nama Aset | Jumlah Aset | Nilai Aset | Umur (Tahun) | Tgl Perolehan | Tgl Habis | Grup Aset) */}
          <div className="flex-1 min-h-0 bg-white border border-slate-300 rounded overflow-auto shadow-2xs">
            <table className="w-full text-left text-[11px] border-collapse whitespace-nowrap">
              <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 h-6 shadow-2xs">
                <tr>
                  <th className="py-0.5 px-3 border-r border-slate-200 w-36">Kode Aset</th>
                  <th className="py-0.5 px-3 border-r border-slate-200">Nama Aset</th>
                  <th className="py-0.5 px-3 border-r border-slate-200 text-right w-28">Jumlah Aset</th>
                  <th className="py-0.5 px-3 border-r border-slate-200 text-right w-36">Total Nilai</th>
                  <th className="py-0.5 px-3 border-r border-slate-200 text-right w-36">Akum. Penyusutan</th>
                  <th className="py-0.5 px-3 border-r border-slate-200 text-right w-36">Nilai Buku</th>
                  <th className="py-0.5 px-3 border-r border-slate-200 text-center w-28">Umur (Bulan)</th>
                  <th className="py-0.5 px-3 border-r border-slate-200 w-36">Tgl Perolehan</th>
                  <th className="py-0.5 px-3 border-r border-slate-200 w-36">Bulan Terakhir</th>
                  <th className="py-0.5 px-3 w-40">Grup Aset</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 bg-white text-slate-800">
                {isLoading ? (
                  <tr>
                    <td colSpan={10} className="py-16 text-center text-slate-400">
                      Memuat daftar aset...
                    </td>
                  </tr>
                ) : paginated.length === 0 ? (
                  <tr>
                    <td colSpan={10} className="py-20 text-center text-slate-400 font-normal">
                      No data
                    </td>
                  </tr>
                ) : (
                  paginated.map((a: any) => {
                    const isSelected = selectedId === a.id;
                    const perBln = a.monthly_deprec_rate;
                    const akhir = a.useful_life_months > 0 && perBln > 0 ? addMonths(a.deprec_start, Math.max(1, Math.round((a.acquisition_cost - a.salvage_value - a.opening_accum) / perBln)) - 1) : "";
                    return (
                      <tr
                        key={a.id}
                        onClick={() => setSelectedId(isSelected ? null : a.id)}
                        className={`h-6 transition cursor-pointer hover:bg-slate-50 ${
                          isSelected ? "bg-[#9ec5f7] font-semibold text-slate-900" : ""
                        }`}
                      >
                        <td className="py-0.5 px-3 font-mono font-semibold text-blue-700 border-r border-slate-200">
                          {a.asset_code}
                        </td>
                        <td className="py-0.5 px-3 border-r border-slate-200">
                          {a.name}
                        </td>
                        <td className="py-0.5 px-3 text-right font-mono border-r border-slate-200">
                          {a.qty}
                        </td>
                        <td className="py-0.5 px-3 text-right font-mono font-bold text-slate-900 border-r border-slate-200">
                          {formatCurrency(a.acquisition_cost)}
                        </td>
                        <td className="py-0.5 px-3 text-right font-mono border-r border-slate-200">{formatCurrency(a.accumulated_deprec)}</td>
                        <td className="py-0.5 px-3 text-right font-mono border-r border-slate-200">{formatCurrency(a.book_value)}</td>
                        <td className="py-0.5 px-3 text-center border-r border-slate-200">
                          {a.useful_life_months || "-"}
                        </td>
                        <td className="py-0.5 px-3 border-r border-slate-200">
                          {formatDateOnly(a.acquisition_date)}
                        </td>
                        <td className="py-0.5 px-3 border-r border-slate-200">
                          {akhir ? periodLabel(akhir) : "-"}
                        </td>
                        <td className="py-0.5 px-3 text-slate-600">
                          {a.asset_group?.name || "-"}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>

          {/* Bottom Toolbar */}
          <div className="shrink-0 pt-0.5">
            {renderToolbar()}
          </div>
        </div>
      ) : (
        /* ======================== BARU VIEW (Screenshot 3) ======================== */
        <div className="flex-1 min-h-0 bg-white p-3 rounded border border-slate-300 shadow-2xs flex flex-col overflow-hidden">
          <div className="flex-1 min-h-0 overflow-y-auto pr-2 grid grid-cols-1 lg:grid-cols-3 gap-4">
            {/* Left Form Inputs (2 cols) */}
            <div className="lg:col-span-2 space-y-2 text-[11px]">
              <div>
                <label className="block text-slate-600 font-semibold mb-0.5">Kode Aset :</label>
                <input
                  type="text"
                  value={kodeAset}
                  readOnly={!!editingId}
                  onFocus={(e) => e.target.select()}
                  onChange={(e) => setKodeAset(e.target.value)}
                  title="Biarkan Auto untuk nomor otomatis"
                  className="w-full h-6 px-2 border border-slate-300 rounded read-only:bg-slate-100 font-mono text-[11px] text-slate-700 font-bold"
                />
              </div>

              <div>
                <label className="block text-slate-600 font-semibold mb-0.5">Nama Aset :</label>
                <input
                  type="text"
                  value={namaAset}
                  onChange={(e) => setNamaAset(e.target.value)}
                  placeholder="Nama aset tetap..."
                  className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-sky-500"
                />
              </div>

              <div>
                <label className="block text-slate-600 font-semibold mb-0.5">Jumlah Aset :</label>
                <input
                  type="number"
                  value={jumlahAset}
                  onChange={(e) => setJumlahAset(parseFloat(e.target.value) || 0)}
                  className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-sky-500 font-mono text-right"
                />
              </div>

              <div>
                <label className="block text-slate-600 font-semibold mb-0.5">Nilai Aset (per unit) :</label>
                <input
                  type="number"
                  disabled={lockBase}
                  value={nilaiAset || ""}
                  onChange={(e) => setNilaiAset(parseFloat(e.target.value) || 0)}
                  placeholder="0.00"
                  className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-sky-500 font-mono text-right font-bold text-slate-800"
                />
              </div>

              <div className="text-right text-slate-600">Total nilai aset: <b className="text-slate-900">{formatCurrency(lockBase ? editing.acquisition_cost : totalNilai)}</b></div>

              <div>
                <label className="block text-slate-600 font-semibold mb-0.5">Tanggal Perolehan :</label>
                <input type="date" max={todayStr()} disabled={lockBase} value={tglPerolehan} onChange={(e) => setTglPerolehan(e.target.value)} className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-sky-500 disabled:bg-slate-100" />
              </div>

              <div>
                <label className="block text-slate-600 font-semibold mb-0.5">Grup Aset :</label>
                <div className="flex items-center gap-1">
                  <select
                    value={grupAsetId}
                    onChange={(e) => pilihGrup(e.target.value)}
                    className="flex-1 h-6 px-2 border border-slate-300 rounded bg-white text-[11px] focus:outline-none focus:border-sky-500"
                  >
                    <option value="">Select...</option>
                    {assetGroups.map((g: any) => (
                      <option key={g.id} value={g.id}>
                        {g.code} - {g.name}
                      </option>
                    ))}
                  </select>
                  <button
                    type="button"
                    onClick={() => router.push("/accounting/assets/groups")}
                    className="h-6 w-7 bg-white hover:bg-slate-50 border border-slate-300 rounded flex items-center justify-center text-slate-600"
                    title="Tambah Grup Aset"
                  >
                    <Plus className="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>

              <div>
                <label className="block text-slate-600 font-semibold mb-0.5">Akun Aset :</label>
                <SearchableAccountSelect accounts={assetAccounts} value={akunAsetId} onChange={(v) => setAkunAsetId(v)} disabled={lockBase} placeholder="Pilih akun aset tetap..." />
                {accounts.length > 0 && assetAccounts.length === 0 && <p className="mt-0.5 text-amber-700">Belum ada akun aset tetap. Buat dulu di Data Perkiraan (kode depan 1).</p>}
              </div>

              <div className="flex items-center gap-2 pt-1">
                <input
                  type="checkbox"
                  id="chkNonDep"
                  checked={nonDepresiasi}
                  disabled={lockDep}
                  onChange={(e) => setNonDepresiasi(e.target.checked)}
                  className="w-4 h-4 accent-sky-600 cursor-pointer"
                />
                <label htmlFor="chkNonDep" className="font-semibold text-slate-700 cursor-pointer">
                  Aset Non Depresiasi
                </label>
              </div>

              {!nonDepresiasi && (
                <div className="grid sm:grid-cols-2 gap-2 border border-slate-200 rounded p-2">
                  <div>
                    <label className="block text-slate-600 font-semibold mb-0.5">Umur Ekonomis (Bulan) :</label>
                    <input type="number" min={1} disabled={lockDep} value={umurBulan || ""} onChange={(e) => setUmurBulan(parseInt(e.target.value) || 0)} className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-sky-500 disabled:bg-slate-100 text-right font-mono" />
                    <span className="text-slate-500">{umurBulan ? `${(umurBulan / 12).toLocaleString("id-ID", { maximumFractionDigits: 1 })} tahun, metode garis lurus` : ""}</span>
                  </div>
                  <div>
                    <label className="block text-slate-600 font-semibold mb-0.5">Nilai Sisa di Akhir Umur :</label>
                    <input type="number" min={0} disabled={lockDep} value={nilaiSisa || ""} placeholder="0" onChange={(e) => setNilaiSisa(parseFloat(e.target.value) || 0)} className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-sky-500 disabled:bg-slate-100 text-right font-mono" />
                  </div>
                  <div>
                    <label className="block text-slate-600 font-semibold mb-0.5">Akun Beban Penyusutan :</label>
                    <SearchableAccountSelect accounts={expenseAccounts} value={akunBebanId} onChange={(v) => setAkunBebanId(v)} disabled={lockDep} placeholder="Pilih akun beban..." />
                  </div>
                  <div>
                    <label className="block text-slate-600 font-semibold mb-0.5">Akun Akumulasi Penyusutan :</label>
                    <SearchableAccountSelect accounts={accumAccounts} value={akunAkumId} onChange={(v) => setAkunAkumId(v)} disabled={lockDep} placeholder="Pilih akun akumulasi..." />
                    {accounts.length > 0 && accumAccounts.length === 0 && <p className="mt-0.5 text-amber-700">Belum ada akun akumulasi. Buat di Data Perkiraan, centang Akumulasi Penyusutan.</p>}
                  </div>
                  <div>
                    <label className="block text-slate-600 font-semibold mb-0.5">Mulai Disusutkan :</label>
                    <input type="month" disabled={lockDep} min={tglPerolehan.slice(0, 7)} value={mulai} onChange={(e) => setBulanMulai(e.target.value)} className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] disabled:bg-slate-100" />
                  </div>
                  {nonJurnal && (
                    <div>
                      <label className="block text-slate-600 font-semibold mb-0.5">Akumulasi Penyusutan Sebelumnya :</label>
                      <input type="number" min={0} disabled={lockBase} value={akumAwal || ""} placeholder="0" onChange={(e) => setAkumAwal(parseFloat(e.target.value) || 0)} className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-sky-500 disabled:bg-slate-100 text-right font-mono" />
                      <span className="text-slate-500">Jumlah yang sudah disusutkan sebelum bulan mulai</span>
                    </div>
                  )}
                  {perBulan > 0 && sisaBulan > 0 && (
                    <p className="sm:col-span-2 text-slate-700">
                      Penyusutan <b>{formatCurrency(perBulan)}</b> per bulan, {sisaBulan} bulan, dari {periodLabel(mulai)} sampai {periodLabel(addMonths(mulai, sisaBulan - 1))}.
                    </p>
                  )}
                </div>
              )}

              <div className="flex items-center gap-2">
                <input
                  type="checkbox"
                  id="chkNonJrn"
                  checked={nonJurnal}
                  disabled={!!editingId}
                  onChange={(e) => setNonJurnal(e.target.checked)}
                  className="w-4 h-4 accent-sky-600 cursor-pointer"
                />
                <label htmlFor="chkNonJrn" className="font-semibold text-slate-700 cursor-pointer">
                  Aset Non Jurnal
                </label>
              </div>

              <div className={nonJurnal ? "hidden" : ""}>
                <label className="block text-slate-600 font-semibold mb-0.5">
                  Dikreditkan ke Kode Akun :
                </label>
                <SearchableAccountSelect
                  accounts={creditAccounts}
                  value={kreditAkunId}
                  onChange={(val) => setKreditAkunId(val)}
                  disabled={!!editingId}
                  placeholder="Pilih kas/bank, hutang, atau modal..."
                />
              </div>
            </div>

            {/* Right Side Yellow Notice Box (Screenshot 3) */}
            <div className="bg-[#fffbeb] border border-amber-300 rounded p-3 text-[11px] text-amber-900 space-y-2 h-fit">
              <div className="flex items-center gap-1.5 font-bold text-amber-800">
                <AlertTriangle className="w-4 h-4 text-amber-600" />
                <span>PENTING :</span>
              </div>
              {lockBase && (
                <p className="leading-relaxed">
                  {lockDep
                    ? "Aset ini sudah disusutkan. Hanya nama, jumlah, dan grup yang bisa diubah. Batalkan penyusutannya dulu bila nilai, umur, atau akun salah."
                    : "Pembelian aset ini sudah masuk jurnal, jadi nilai, tanggal, dan akun aset terkunci. Bila salah, hapus lalu daftarkan ulang."}
                </p>
              )}
              <p className="leading-relaxed">
                <strong>Aset Non Depresiasi :</strong> (dipilih) = Aset yang tidak disusutkan (Contoh : Aset Tanah)
              </p>
              <div className="space-y-1">
                <strong>Aset Non Jurnal :</strong>
                <p className="text-[10px] leading-relaxed">
                  (tidak dipilih) = mencatat pembelian aset jika aset tersebut sama sekali belum pernah tercatat pada Jurnal atau dengan Jurnal Umum sebelumnya.
                </p>
                <p className="text-[10px] leading-relaxed">
                  (dipilih) = mencatat aset yang sudah dibeli dan datanya sudah masuk ke dalam Jurnal namun belum masuk ke dalam fitur pengaturan aset.
                </p>
              </div>
            </div>
          </div>

          {/* Bottom Save Button (Screenshot 3) */}
          <div className="shrink-0 pt-2 border-t border-slate-200">
            <button
              type="button"
              onClick={() => saveMutation.mutate()}
              disabled={saveMutation.isPending || unchanged}
              className="h-6 px-4 bg-[#00c875] hover:bg-[#00b066] text-white font-bold rounded text-[11px] inline-flex items-center gap-1.5 shadow-2xs transition active:scale-95 disabled:opacity-50 disabled:cursor-not-allowed"
            >
              <Save className="w-3.5 h-3.5" />
              <span>Simpan</span>
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
