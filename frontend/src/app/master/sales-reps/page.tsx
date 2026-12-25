"use client";

import { localISODate } from "@/lib/date";
import { usePrintAll } from "@/lib/usePrintAll";
import React, { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  ChevronLeft,
  ChevronRight,
  Plus,
  Pencil,
  Trash2,
  Search,
  ArrowUpDown,
  X,
  Briefcase,
  UserCheck
} from "lucide-react";
import { api } from "@/lib/api";
import { useUnchanged } from "@/lib/useUnchanged";
import { SALES_LEVELS, LEVEL_RANK, rupiah } from "@/components/sales/incentiveShared";
import MasterToolbarButtons from "@/components/common/MasterToolbarButtons";
import { TableSortSelect, parseSortValue, sortTableData } from "@/components/common/TableSortSelect";

const EMPTY_STRUCT = {
  level: "SALES",
  parent_id: "",
  territory_id: "",
  monthly_target: 0,
  custom_rate: false,
  override_rate: 0,
  is_active: true,
  effective_date: "",
  orig_level: "",
  orig_parent: "",
};

export default function SalesRepsPage() {
  const queryClient = useQueryClient();

  // Filters & State
  const [keyword, setKeyword] = useState("");
  const [searchParam, setSearchParam] = useState("");
  const [sortOption, setSortOption] = useState<string>("created_at_desc");
  const [sortBy, setSortBy] = useState("created_at");
  const [sortDir, setSortDir] = useState<"asc" | "desc">("desc");
  const [page, setPage] = useState(1);
  const printing = usePrintAll(page, setPage);
  const pageSize = 15;

  // Selected Row for toolbar
  const [selectedId, setSelectedId] = useState<string | null>(null);

  // Modal State
  const [modalOpen, setModalOpen] = useState(false);
  const [isEditing, setIsEditing] = useState(false);
  const [formData, setFormData] = useState({
    id: "",
    code: "",
    name: "",
    address: "",
    city: "",
    province: "",
    phone: "",
    contact_person: "",
    email: "",
    notes: "",
    commission_rate: 0,
    user_id: "",
    ...EMPTY_STRUCT,
  });
  const unchanged = useUnchanged(formData, isEditing && modalOpen && formData.id);

  // Akun login yang bisa dihubungkan (role Sales)
  const { data: salesUsers = [] } = useQuery({
    queryKey: ["sales-login-users"],
    queryFn: async () => {
      const res = await api.get("/users?limit=500");
      const d = res.data?.data;
      const list = Array.isArray(d) ? d : d?.items || d?.users || [];
      return list.filter((u: any) => u.roles?.some((r: any) => {
        const n = String(typeof r === "string" ? r : r?.name || "").toUpperCase();
        return n.includes("SALES") && !n.includes("ADMIN");
      }));
    },
  });

  const { data: territories = [] } = useQuery({
    queryKey: ["territories-all"],
    queryFn: async () => (await api.get("/territories")).data?.data || [],
  });

  // Fetch Sales Reps
  const { data: salesReps = [], isLoading } = useQuery({
    queryKey: ["sales-reps", searchParam, sortBy, sortDir],
    queryFn: async () => {
      const res = await api.get(`/sales-reps?search=${encodeURIComponent(searchParam)}&sort_by=${sortBy}&sort_dir=${sortDir}`);
      return res.data?.data || [];
    },
  });

  const selectedRep = salesReps.find((s: any) => s.id === selectedId);
  const repName = (id?: string) => salesReps.find((r: any) => r.id === id)?.name || "-";
  // Pilihan atasan: level lebih tinggi, bukan diri sendiri
  const parentOptions = salesReps.filter((r: any) => r.id !== formData.id && (LEVEL_RANK[r.level || "SALES"] || 1) > (LEVEL_RANK[formData.level] || 1));
  const structureChanged = isEditing && (formData.level !== formData.orig_level || (formData.parent_id || "") !== (formData.orig_parent || ""));

  // Save Mutation
  const saveMutation = useMutation({
    mutationFn: async (form: typeof formData) => {
      const { id, orig_level, orig_parent, ...rest } = form;
      const payload = {
        ...rest, ...(id ? { id } : {}),
        user_id: form.user_id || null,
        parent_id: form.parent_id || null,
        territory_id: form.territory_id || null,
        monthly_target: Number(form.monthly_target) || 0,
        commission_rate: Number(form.commission_rate) || 0,
        override_rate: Number(form.override_rate) || 0,
      } as any;
      if (isEditing && payload.id) {
        return await api.put(`/sales-reps/${payload.id}`, payload);
      }
      return await api.post("/sales-reps", payload);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["sales-reps"] });
      setModalOpen(false);
      resetForm();
    },
    onError: (err: any) => {
      alert("Gagal menyimpan data sales: " + (err.response?.data?.message || err.message));
    },
  });

  // Delete Mutation
  const deleteMutation = useMutation({
    mutationFn: async (id: string) => {
      return await api.delete(`/sales-reps/${id}`);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["sales-reps"] });
      setSelectedId(null);
    },
    onError: (err: any) => {
      alert("Gagal menghapus sales: " + (err.response?.data?.message || err.message));
    },
  });

  const resetForm = () => {
    setFormData({
      id: "",
      code: "",
      name: "",
      address: "",
      city: "",
      province: "",
      phone: "",
      contact_person: "",
      email: "",
      notes: "",
      commission_rate: 0,
      user_id: "",
      ...EMPTY_STRUCT,
    });
    setIsEditing(false);
  };

  const handleOpenAdd = () => {
    resetForm();
    setIsEditing(false);
    setModalOpen(true);
  };

  const handleOpenEdit = (rep?: any) => {
    const target = rep || selectedRep;
    if (!target) {
      alert("Silakan pilih sales terlebih dahulu.");
      return;
    }
    setFormData({
      id: target.id,
      code: target.code || "",
      name: target.name || "",
      address: target.address || "",
      city: target.city || "",
      province: target.province || "",
      phone: target.phone || "",
      contact_person: target.contact_person || "",
      email: target.email || "",
      notes: target.notes || "",
      commission_rate: Number(target.commission_rate) || 0,
      user_id: target.user_id || "",
      level: target.level || "SALES",
      parent_id: target.parent_id || "",
      territory_id: target.territory_id || "",
      monthly_target: Number(target.monthly_target) || 0,
      custom_rate: !!target.custom_rate,
      override_rate: Number(target.override_rate) || 0,
      is_active: target.is_active !== false,
      effective_date: "",
      orig_level: target.level || "SALES",
      orig_parent: target.parent_id || "",
    });
    setSelectedId(target.id);
    setIsEditing(true);
    setModalOpen(true);
  };

  const handleDelete = () => {
    if (!selectedId) {
      alert("Silakan pilih data sales yang ingin dihapus.");
      return;
    }
    if (confirm(`Apakah Anda yakin ingin menghapus sales "${selectedRep?.name || selectedId}"?`)) {
      deleteMutation.mutate(selectedId);
    }
  };

  const handleSearch = () => {
    setSearchParam(keyword);
    setPage(1);
  };

  // Pagination & Sorting
  const sortedSalesReps = sortTableData(salesReps, sortOption, {
    getCode: (s: any) => s.code,
    getName: (s: any) => s.name,
    getDate: (s: any) => s.created_at,
  });
  const totalPages = Math.max(1, Math.ceil(sortedSalesReps.length / pageSize));
  const paginatedData = printing ? sortedSalesReps : sortedSalesReps.slice((page - 1) * pageSize, page * pageSize);

  const renderToolbar = () => (
    <div className="flex items-center gap-2 py-1">
      <div className="inline-flex items-center border border-slate-300 rounded bg-white text-xs text-slate-700 shadow-xs h-6">
        <button
          onClick={() => setPage((p) => Math.max(1, p - 1))}
          disabled={page <= 1}
          className="px-2.5 h-full hover:bg-slate-100 disabled:opacity-40 border-r border-slate-200 transition rounded-l-xl"
          title="Halaman Sebelumnya"
        >
          &lt;
        </button>
        <span className="px-3 h-full flex items-center font-semibold text-slate-700">
          Hal {page}/{totalPages}
        </span>
        <button
          onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
          disabled={page >= totalPages}
          className="px-2.5 h-full hover:bg-slate-100 disabled:opacity-40 border-l border-slate-200 transition rounded-r-xl"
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
        deleteDisabled={!selectedId}
        onPrint={() => window.print()}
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
        <h1 className="text-base font-semibold text-slate-800 tracking-tight">Daftar Sales</h1>
      </div>

      {/* Filter Bar */}
      <div className="shrink-0 bg-white border border-slate-200 rounded p-2 shadow-2xs space-y-1.5">
        <div className="grid grid-cols-1 md:grid-cols-12 gap-3 items-center text-xs">
          {/* Kata Kunci */}
          <div className="md:col-span-5 flex items-center gap-2">
            <label className="w-24 shrink-0 text-slate-700 font-medium">Kata Kunci :</label>
            <input
              type="text"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && handleSearch()}
              placeholder="Cari kode, nama, kota..."
              className="flex-1 h-6 px-2.5 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-blue-500 text-xs"
            />
          </div>

          {/* Urut Berdasar */}
          <div className="md:col-span-5 flex items-center gap-2">
            <label className="w-24 shrink-0 text-slate-700 font-medium">Urut Berdasar :</label>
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
              className="flex-1 h-6 px-2 rounded border border-slate-300 bg-white text-xs focus:outline-none focus:ring-1 focus:ring-blue-500 font-medium shadow-2xs truncate cursor-pointer"
            >
              <option value="created_at_desc">1. Urutan sesuai waktu input paling atas</option>
              <option value="code_asc">2. Kode (A - Z)</option>
              <option value="code_desc">3. Kode (Z - A)</option>
              <option value="name_asc">4. Nama (A - Z)</option>
              <option value="name_desc">5. Nama (Z - A)</option>
            </select>
          </div>

          {/* Cari Button */}
          <div className="md:col-span-2 flex justify-end">
            <button
              onClick={handleSearch}
              className="h-6 px-4 bg-sky-500 hover:bg-sky-600 text-white font-medium rounded flex items-center gap-1.5 shadow-xs transition text-xs"
            >
              <Search className="w-3.5 h-3.5" />
              <span>Cari</span>
            </button>
          </div>
        </div>
      </div>

      {/* Top Toolbar */}
      <div className="shrink-0">{renderToolbar()}</div>

      {/* Table Section */}
      <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded shadow-2xs overflow-auto">
        <table className="w-full text-left text-xs border-collapse">
          <thead className="bg-slate-100 text-slate-700 font-semibold text-[11px] border-b border-slate-200 sticky top-0 z-10 shadow-2xs">
              <tr>
                <th className="py-2 px-2.5 w-10 text-center border-r border-slate-200">Aksi</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Kode</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap min-w-[180px]">Nama</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Level</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Atasan</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Wilayah</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap text-right">Target / Bulan</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Tarif</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap min-w-[240px]">Alamat</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Kota</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Provinsi</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Telepon</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Kontak</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Email</th>
                <th className="py-2 px-3 whitespace-nowrap">Keterangan</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {isLoading ? (
                <tr>
                  <td colSpan={15} className="py-8 text-center text-slate-400">
                    Memuat data sales...
                  </td>
                </tr>
              ) : paginatedData.length === 0 ? (
                <tr>
                  <td colSpan={15} className="py-8 text-center text-slate-400">
                    Tidak ada data sales ditemukan.
                  </td>
                </tr>
              ) : (
                paginatedData.map((s: any) => {
                  const isSelected = selectedId === s.id;
                  return (
                    <tr
                      key={s.id}
                      onClick={() => setSelectedId(s.id)}
                      className={`cursor-pointer transition border-b border-slate-100 ${
                        isSelected ? "bg-sky-50/80 font-medium text-sky-950" : "hover:bg-slate-50/80 text-slate-800"
                      }`}
                    >
                      <td className="py-1.5 px-2 text-center border-r border-slate-100">
                        <button
                          onClick={(e) => {
                            e.stopPropagation();
                            handleOpenEdit(s);
                          }}
                          className="p-1 text-sky-600 hover:text-sky-800 hover:bg-sky-100 rounded transition"
                          title="Edit Sales"
                        >
                          <Pencil className="w-3.5 h-3.5" />
                        </button>
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 font-mono text-[11px] font-semibold text-slate-900 whitespace-nowrap">
                        {s.code}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 font-semibold text-slate-800 whitespace-nowrap">
                        {s.name}
                        {s.is_active === false && <span className="ml-1 text-[9px] text-rose-600 font-bold">NONAKTIF</span>}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 whitespace-nowrap">
                        <span className={`px-1.5 py-0.5 rounded border text-[10px] font-bold ${(SALES_LEVELS[s.level] || SALES_LEVELS.SALES).cls}`}>
                          {(SALES_LEVELS[s.level] || SALES_LEVELS.SALES).label}
                        </span>
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 whitespace-nowrap text-slate-700">{s.parent_id ? repName(s.parent_id) : "-"}</td>
                      <td className="py-1.5 px-3 border-r border-slate-100 whitespace-nowrap text-slate-700">{s.territory?.name || "-"}</td>
                      <td className="py-1.5 px-3 border-r border-slate-100 whitespace-nowrap text-right font-mono">{Number(s.monthly_target) > 0 ? rupiah(s.monthly_target) : "-"}</td>
                      <td className="py-1.5 px-3 border-r border-slate-100 whitespace-nowrap text-[11px]">
                        {s.custom_rate
                          ? <span className="text-amber-700 font-semibold">Khusus: {Number(s.commission_rate)}%{s.level !== "SALES" ? ` + ${Number(s.override_rate)}%` : ""}</span>
                          : <span className="text-slate-500">Ikut skema</span>}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-600 text-[11px]">
                        {s.address || "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-700 whitespace-nowrap">
                        {s.city || "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-700 whitespace-nowrap">
                        {s.province || "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-600 whitespace-nowrap font-mono text-[11px]">
                        {s.phone || "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-600 whitespace-nowrap">
                        {s.contact_person || "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-500 whitespace-nowrap">
                        {s.email || "-"}
                      </td>
                      <td className="py-1.5 px-3 text-slate-600 text-[11px]">
                        {s.notes || "-"}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
      </div>

      {/* Bottom Toolbar */}
      <div className="shrink-0 pt-0.5">{renderToolbar()}</div>

      {/* Add / Edit Sales Modal */}
      {modalOpen && (
        <div className="fixed inset-0 z-50 bg-black/40 backdrop-blur-xs flex items-center justify-center p-4">
          <div className="bg-white rounded-xl shadow-2xl max-w-2xl w-full border border-slate-200 overflow-hidden max-h-[92vh] overflow-y-auto animate-in fade-in zoom-in-95 duration-150">
            <div className="flex items-center justify-between px-5 py-3.5 bg-slate-50 border-b border-slate-200">
              <div className="flex items-center gap-2">
                <Briefcase className="w-5 h-5 text-sky-600" />
                <h2 className="text-sm font-bold text-slate-800">
                  {isEditing ? "Edit Data Sales" : "Tambah Sales Baru"}
                </h2>
              </div>
              <button
                onClick={() => setModalOpen(false)}
                className="text-slate-400 hover:text-slate-600 rounded p-1 hover:bg-slate-200/60 transition"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                saveMutation.mutate(formData);
              }}
              className="p-5 space-y-3.5 text-xs"
            >
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-slate-700 font-semibold mb-1">
                    Kode Sales <span className="text-rose-500">*</span>
                  </label>
                  <input
                    type="text"
                    required
                    value={formData.code}
                    onChange={(e) => setFormData({ ...formData, code: e.target.value })}
                    placeholder="Contoh: SL001 / BUNGA"
                    className="w-full h-6 px-3 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500 font-mono"
                  />
                </div>
                <div>
                  <label className="block text-slate-700 font-semibold mb-1">
                    Nama Sales <span className="text-rose-500">*</span>
                  </label>
                  <input
                    type="text"
                    required
                    value={formData.name}
                    onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                    placeholder="Contoh: BUNGA"
                    className="w-full h-6 px-3 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                  />
                </div>
              </div>

              <div>
                <label className="block text-slate-700 font-semibold mb-1">Alamat</label>
                <textarea
                  rows={2}
                  value={formData.address}
                  onChange={(e) => setFormData({ ...formData, address: e.target.value })}
                  placeholder="Jl. Raya..."
                  className="w-full p-2.5 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500 text-xs"
                />
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-slate-700 font-semibold mb-1">Kota</label>
                  <input
                    type="text"
                    value={formData.city}
                    onChange={(e) => setFormData({ ...formData, city: e.target.value })}
                    placeholder="Pontianak"
                    className="w-full h-6 px-3 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                  />
                </div>
                <div>
                  <label className="block text-slate-700 font-semibold mb-1">Provinsi</label>
                  <input
                    type="text"
                    value={formData.province}
                    onChange={(e) => setFormData({ ...formData, province: e.target.value })}
                    placeholder="Kalimantan Barat"
                    className="w-full h-6 px-3 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                  />
                </div>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-slate-700 font-semibold mb-1">Telepon</label>
                  <input
                    type="text"
                    value={formData.phone}
                    onChange={(e) => setFormData({ ...formData, phone: e.target.value })}
                    placeholder="08xxxxxxxxxx"
                    className="w-full h-6 px-3 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                  />
                </div>
                <div className="flex items-end">
                  <label className="flex items-center gap-2 text-slate-700 font-semibold cursor-pointer h-6">
                    <input type="checkbox" checked={formData.is_active} onChange={(e) => setFormData({ ...formData, is_active: e.target.checked })} />
                    Sales aktif
                  </label>
                </div>
              </div>

              {/* Struktur & insentif */}
              <div className="border border-sky-200 bg-sky-50/40 rounded-lg p-3 space-y-2.5">
                <div className="font-bold text-sky-800 text-[11px] uppercase tracking-wide">Struktur Tim & Insentif</div>
                <div className="grid grid-cols-3 gap-3">
                  <div>
                    <label className="block text-slate-700 font-semibold mb-1">Level</label>
                    <select
                      value={formData.level}
                      onChange={(e) => {
                        const level = e.target.value;
                        const parent = salesReps.find((r: any) => r.id === formData.parent_id);
                        const keep = parent && (LEVEL_RANK[parent.level || "SALES"] || 1) > (LEVEL_RANK[level] || 1);
                        setFormData({ ...formData, level, parent_id: keep ? formData.parent_id : "" });
                      }}
                      className="w-full h-7 px-2 rounded border border-slate-300 bg-white"
                    >
                      <option value="SALES">Sales</option>
                      <option value="SPV">SPV (Supervisor)</option>
                      <option value="MANAGER">Manager</option>
                    </select>
                  </div>
                  <div>
                    <label className="block text-slate-700 font-semibold mb-1">Atasan Langsung</label>
                    <select
                      value={formData.parent_id}
                      onChange={(e) => setFormData({ ...formData, parent_id: e.target.value })}
                      disabled={formData.level === "MANAGER"}
                      className="w-full h-7 px-2 rounded border border-slate-300 bg-white disabled:bg-slate-100"
                    >
                      <option value="">{formData.level === "MANAGER" ? "-- Manager: paling atas --" : "-- Tanpa atasan --"}</option>
                      {parentOptions.map((r: any) => (
                        <option key={r.id} value={r.id}>{r.name} ({(SALES_LEVELS[r.level] || SALES_LEVELS.SALES).label})</option>
                      ))}
                    </select>
                  </div>
                  <div>
                    <label className="block text-slate-700 font-semibold mb-1">Wilayah</label>
                    <select
                      value={formData.territory_id}
                      onChange={(e) => setFormData({ ...formData, territory_id: e.target.value })}
                      className="w-full h-7 px-2 rounded border border-slate-300 bg-white"
                    >
                      <option value="">-- Pilih wilayah --</option>
                      {territories.map((t: any) => (
                        <option key={t.id} value={t.id}>{t.name}</option>
                      ))}
                    </select>
                  </div>
                </div>
                {structureChanged && (
                  <div className="flex items-center gap-2 bg-amber-50 border border-amber-200 rounded p-2">
                    <label className="text-amber-800 font-semibold shrink-0">Perubahan atasan / level berlaku mulai</label>
                    <input
                      type="date"
                      value={formData.effective_date}
                      max={localISODate()}
                      onChange={(e) => setFormData({ ...formData, effective_date: e.target.value })}
                      className="h-6 px-2 rounded border border-amber-300 bg-white"
                    />
                    <span className="text-[10px] text-amber-700">Kosong = hari ini. Insentif bulan itu memakai struktur di akhir bulannya.</span>
                  </div>
                )}
                <div className="grid grid-cols-3 gap-3">
                  <div>
                    <label className="block text-slate-700 font-semibold mb-1">Target Pribadi / Bulan (Rp)</label>
                    <input
                      type="number"
                      min={0}
                      value={formData.monthly_target}
                      onChange={(e) => setFormData({ ...formData, monthly_target: Number(e.target.value) })}
                      className="w-full h-6 px-3 rounded border border-slate-300 text-right"
                    />
                    <p className="text-[10px] text-slate-500 mt-0.5">{rupiah(formData.monthly_target)}, dipakai bila target bulanan di menu Insentif Sales belum diisi</p>
                  </div>
                  <div className="col-span-2">
                    <label className="flex items-center gap-2 text-slate-700 font-semibold mb-1 cursor-pointer">
                      <input type="checkbox" checked={formData.custom_rate} onChange={(e) => setFormData({ ...formData, custom_rate: e.target.checked })} />
                      Pakai tarif khusus untuk orang ini
                    </label>
                    {formData.custom_rate ? (
                      <div className="grid grid-cols-2 gap-2">
                        <div>
                          <span className="text-[10px] text-slate-500">Tarif penjualan sendiri (%)</span>
                          <input type="number" step="0.01" min={0} max={100} value={formData.commission_rate}
                            onChange={(e) => setFormData({ ...formData, commission_rate: Number(e.target.value) })}
                            className="w-full h-6 px-3 rounded border border-slate-300 text-right" />
                        </div>
                        {formData.level !== "SALES" && (
                          <div>
                            <span className="text-[10px] text-slate-500">Tarif {formData.level === "SPV" ? "SPV" : "Manager"} atas tim (%)</span>
                            <input type="number" step="0.01" min={0} max={100} value={formData.override_rate}
                              onChange={(e) => setFormData({ ...formData, override_rate: Number(e.target.value) })}
                              className="w-full h-6 px-3 rounded border border-slate-300 text-right" />
                          </div>
                        )}
                      </div>
                    ) : (
                      <p className="text-[10px] text-slate-500">Tarif mengikuti <a href="/sales/incentive/scheme" className="text-sky-600 underline">Aturan Insentif</a> (tingkat pencapaian target per level).</p>
                    )}
                  </div>
                </div>
              </div>

              <div>
                <label className="block text-slate-700 font-semibold mb-1">Akun Login (Aplikasi Sales / Web)</label>
                <select
                  value={formData.user_id}
                  onChange={(e) => setFormData({ ...formData, user_id: e.target.value })}
                  className="w-full h-7 px-2 rounded border border-slate-300 bg-white focus:outline-none focus:ring-1 focus:ring-sky-500"
                >
                  <option value="">-- Belum dihubungkan --</option>
                  {salesUsers.map((u: any) => (
                    <option key={u.id} value={u.id}>{u.full_name || u.username} ({u.username})</option>
                  ))}
                </select>
                <p className="text-[10px] text-slate-500 mt-0.5">
                  Pesanan yang diinput akun ini otomatis tercatat atas nama sales ini. Daftar berisi user dengan role Sales.
                </p>
              </div>

              <div className="flex justify-end gap-2 pt-3 border-t border-slate-200">
                <button
                  type="button"
                  onClick={() => setModalOpen(false)}
                  className="px-4 py-2 border border-slate-300 rounded-lg text-slate-700 hover:bg-slate-50 transition"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={saveMutation.isPending || unchanged}
                  className="px-4 py-2 bg-emerald-600 hover:bg-emerald-700 text-white font-medium rounded-lg shadow-sm transition disabled:opacity-50 disabled:cursor-not-allowed"
                >
                  {saveMutation.isPending ? "Menyimpan..." : "Simpan Data"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
