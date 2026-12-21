"use client";

import React, { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, Pencil, Search, X, FileSignature } from "lucide-react";
import { api } from "@/lib/api";
import { useUnchanged } from "@/lib/useUnchanged";
import { MasterToolbarButtons } from "@/components/common/MasterToolbarButtons";
import { useSPTypes, SPTypeMaster } from "@/lib/spTypes";

const DRUG_CLASSES = [
  { value: "", label: "Semua item (tanpa filter)" },
  { value: "OOT", label: "OOT" },
  { value: "PREKURSOR", label: "Prekursor" },
  { value: "PSIKOTROPIKA", label: "Psikotropika" },
  { value: "NARKOTIKA", label: "Narkotika" },
  { value: "OBAT_KERAS", label: "Obat Keras" },
  { value: "OBAT_BEBAS", label: "Obat Bebas" },
  { value: "OBAT_BEBAS_TERBATAS", label: "Obat Bebas Terbatas" },
  { value: "ALKES", label: "Alkes" },
];

const FORM_TEMPLATES = [
  { value: "REGULER", label: "SP Reguler" },
  { value: "OOT", label: "SP Obat-Obat Tertentu (OOT)" },
  { value: "PREKURSOR", label: "SP Prekursor Farmasi" },
  { value: "PSIKOTROPIKA", label: "SP Psikotropika" },
  { value: "NARKOTIKA", label: "SP Narkotika" },
];

const emptyForm = {
  id: "",
  code: "",
  name: "",
  drug_classification: "",
  form_template: "REGULER",
  for_purchase: true,
  for_sales: true,
  sort_order: 0,
  description: "",
  is_active: true,
};

const labelOf = (list: { value: string; label: string }[], v: string) =>
  list.find((x) => x.value === (v || ""))?.label || v || "-";

export default function SPTypesPage() {
  const queryClient = useQueryClient();
  const { data: list = [], isLoading } = useSPTypes();

  const [keyword, setKeyword] = useState("");
  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [formData, setFormData] = useState({ ...emptyForm });
  const unchanged = useUnchanged(formData, modalOpen && formData.id);
  const isEditing = !!formData.id;

  const q = search.trim().toLowerCase();
  const rows = q
    ? list.filter((t) =>
        [t.code, t.name, t.description].some((v) => (v || "").toLowerCase().includes(q))
      )
    : list;
  const selectedItem = list.find((t) => t.id === selectedId);

  const saveMutation = useMutation({
    mutationFn: async (payload: typeof formData) => {
      const body = { ...payload, sort_order: Number(payload.sort_order) || 0 };
      if (payload.id) return api.put(`/sp-types/${payload.id}`, body);
      return api.post("/sp-types", body);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["sp-types"] });
      setModalOpen(false);
    },
    onError: (err: any) => {
      alert("Gagal menyimpan jenis SP: " + (err.response?.data?.message || err.message));
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async (id: string) => api.delete(`/sp-types/${id}`),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["sp-types"] });
      setSelectedId(null);
    },
    onError: (err: any) => {
      alert("Gagal menghapus jenis SP: " + (err.response?.data?.message || err.message));
    },
  });

  const openAdd = () => {
    const nextOrder = list.reduce((m, t) => Math.max(m, t.sort_order || 0), 0) + 1;
    setFormData({ ...emptyForm, sort_order: nextOrder });
    setModalOpen(true);
  };

  const openEdit = (item?: SPTypeMaster) => {
    const t = item || selectedItem;
    if (!t) {
      alert("Silakan pilih jenis SP terlebih dahulu.");
      return;
    }
    setSelectedId(t.id);
    setFormData({
      id: t.id,
      code: t.code || "",
      name: t.name || "",
      drug_classification: t.drug_classification || "",
      form_template: t.form_template || "REGULER",
      for_purchase: !!t.for_purchase,
      for_sales: !!t.for_sales,
      sort_order: t.sort_order || 0,
      description: t.description || "",
      is_active: !!t.is_active,
    });
    setModalOpen(true);
  };

  const handleDelete = () => {
    if (!selectedItem) {
      alert("Silakan pilih jenis SP yang ingin dihapus.");
      return;
    }
    if (confirm(`Hapus jenis SP "${selectedItem.code}"?`)) deleteMutation.mutate(selectedItem.id);
  };

  const toolbar = (
    <div className="flex items-center gap-1.5 py-1">
      <MasterToolbarButtons
        onAdd={openAdd}
        onEdit={() => openEdit()}
        editDisabled={!selectedId}
        onDelete={handleDelete}
        deleteDisabled={!selectedId}
        onPrint={() => window.print()}
      />
    </div>
  );

  const input = "w-full h-6 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500";

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1 text-xs select-none">
      <div className="shrink-0 flex items-center gap-2 border-b border-slate-200 pb-1">
        <button
          onClick={() => window.history.back()}
          className="p-1 text-slate-600 hover:text-slate-900 rounded hover:bg-slate-100 transition"
        >
          <ChevronLeft className="w-5 h-5" />
        </button>
        <h1 className="text-base font-semibold text-slate-800 tracking-tight">Daftar Jenis SP (BPOM)</h1>
      </div>

      <div className="shrink-0 bg-white border border-slate-200 rounded p-2 shadow-2xs">
        <div className="flex items-center gap-3 text-xs">
          <label className="text-slate-700 font-medium">Kata Kunci :</label>
          <input
            type="text"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && setSearch(keyword)}
            placeholder="Cari kode, nama atau keterangan..."
            className="flex-1 max-w-md h-6 px-2.5 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-blue-500 text-xs"
          />
          <button
            onClick={() => setSearch(keyword)}
            className="h-6 px-4 bg-sky-500 hover:bg-sky-600 text-white font-medium rounded flex items-center gap-1.5 shadow-xs transition text-xs"
          >
            <Search className="w-3.5 h-3.5" />
            <span>Cari</span>
          </button>
        </div>
      </div>

      <div className="shrink-0">{toolbar}</div>

      <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded shadow-2xs overflow-auto">
        <table className="w-full text-left text-xs border-collapse">
          <thead className="bg-slate-100 text-slate-700 font-semibold text-[11px] border-b border-slate-200 sticky top-0 z-10">
            <tr>
              <th className="py-2 px-2 w-10 text-center border-r border-slate-200">Aksi</th>
              <th className="py-2 px-2 w-12 text-center border-r border-slate-200">Urut</th>
              <th className="py-2 px-3 border-r border-slate-200">Kode</th>
              <th className="py-2 px-3 border-r border-slate-200">Nama di Form</th>
              <th className="py-2 px-3 border-r border-slate-200">Filter Item (Golongan)</th>
              <th className="py-2 px-3 border-r border-slate-200">Format Cetak SP</th>
              <th className="py-2 px-2 text-center border-r border-slate-200">Pembelian</th>
              <th className="py-2 px-2 text-center border-r border-slate-200">Penjualan</th>
              <th className="py-2 px-2 text-center border-r border-slate-200">Status</th>
              <th className="py-2 px-3">Keterangan</th>
            </tr>
          </thead>
          <tbody>
            {isLoading ? (
              <tr>
                <td colSpan={10} className="py-8 text-center text-slate-400">Memuat data jenis SP...</td>
              </tr>
            ) : rows.length === 0 ? (
              <tr>
                <td colSpan={10} className="py-8 text-center text-slate-400">Belum ada data jenis SP.</td>
              </tr>
            ) : (
              rows.map((t) => {
                const sel = selectedId === t.id;
                return (
                  <tr
                    key={t.id}
                    onClick={() => setSelectedId(t.id)}
                    onDoubleClick={() => openEdit(t)}
                    className={`cursor-pointer border-b border-slate-100 ${
                      sel ? "bg-sky-50/80 font-medium text-sky-950" : "hover:bg-slate-50/80 text-slate-800"
                    } ${t.is_active ? "" : "opacity-60"}`}
                  >
                    <td className="py-1.5 px-2 text-center border-r border-slate-100">
                      <button
                        onClick={(e) => {
                          e.stopPropagation();
                          openEdit(t);
                        }}
                        className="p-1 text-sky-600 hover:text-sky-800 hover:bg-sky-100 rounded"
                        title="Edit Jenis SP"
                      >
                        <Pencil className="w-3.5 h-3.5" />
                      </button>
                    </td>
                    <td className="py-1.5 px-2 text-center border-r border-slate-100">{t.sort_order}</td>
                    <td className="py-1.5 px-3 border-r border-slate-100 font-mono font-semibold text-[11px]">{t.code}</td>
                    <td className="py-1.5 px-3 border-r border-slate-100 font-semibold text-emerald-800">{t.name}</td>
                    <td className="py-1.5 px-3 border-r border-slate-100">{labelOf(DRUG_CLASSES, t.drug_classification)}</td>
                    <td className="py-1.5 px-3 border-r border-slate-100">{labelOf(FORM_TEMPLATES, t.form_template)}</td>
                    <td className="py-1.5 px-2 text-center border-r border-slate-100">{t.for_purchase ? "✓" : "-"}</td>
                    <td className="py-1.5 px-2 text-center border-r border-slate-100">{t.for_sales ? "✓" : "-"}</td>
                    <td className="py-1.5 px-2 text-center border-r border-slate-100">
                      <span
                        className={`px-1.5 py-0.5 rounded text-[10px] font-semibold ${
                          t.is_active ? "bg-emerald-100 text-emerald-700" : "bg-slate-200 text-slate-600"
                        }`}
                      >
                        {t.is_active ? "Aktif" : "Nonaktif"}
                      </span>
                    </td>
                    <td className="py-1.5 px-3 text-slate-600">{t.description || "-"}</td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      <div className="shrink-0 pt-0.5">{toolbar}</div>

      {modalOpen && (
        <div className="fixed inset-0 z-50 bg-black/40 backdrop-blur-xs flex items-center justify-center p-4">
          <div className="bg-white rounded-xl shadow-2xl max-w-lg w-full border border-slate-200 overflow-hidden">
            <div className="flex items-center justify-between px-5 py-3 bg-slate-50 border-b border-slate-200">
              <div className="flex items-center gap-2">
                <FileSignature className="w-5 h-5 text-sky-600" />
                <h2 className="text-sm font-bold text-slate-800">
                  {isEditing ? "Edit Jenis SP" : "Tambah Jenis SP"}
                </h2>
              </div>
              <button
                onClick={() => setModalOpen(false)}
                className="text-slate-400 hover:text-slate-600 rounded p-1 hover:bg-slate-200/60"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                saveMutation.mutate(formData);
              }}
              className="p-5 space-y-3 text-xs"
            >
              <div className="grid grid-cols-3 gap-3">
                <div className="col-span-2">
                  <label className="block text-slate-700 font-semibold mb-1">
                    Kode <span className="text-rose-500">*</span>
                  </label>
                  <input
                    required
                    value={formData.code}
                    onChange={(e) => setFormData({ ...formData, code: e.target.value.toUpperCase() })}
                    placeholder="Contoh: REGULER / OOT / PREKURSOR"
                    className={`${input} font-mono`}
                  />
                  {isEditing && (
                    <p className="mt-0.5 text-[10px] text-slate-500">
                      Kode yang sudah dipakai di transaksi tidak bisa diubah.
                    </p>
                  )}
                </div>
                <div>
                  <label className="block text-slate-700 font-semibold mb-1">No. Urut</label>
                  <input
                    type="number"
                    value={formData.sort_order}
                    onChange={(e) => setFormData({ ...formData, sort_order: Number(e.target.value) })}
                    className={input}
                  />
                </div>
              </div>

              <div>
                <label className="block text-slate-700 font-semibold mb-1">
                  Nama di Form <span className="text-rose-500">*</span>
                </label>
                <input
                  required
                  value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                  placeholder="Contoh: SP REGULER"
                  className={input}
                />
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-slate-700 font-semibold mb-1">Filter Item (Golongan Obat)</label>
                  <select
                    value={formData.drug_classification}
                    onChange={(e) => setFormData({ ...formData, drug_classification: e.target.value })}
                    className={input}
                  >
                    {DRUG_CLASSES.map((d) => (
                      <option key={d.value} value={d.value}>
                        {d.label}
                      </option>
                    ))}
                  </select>
                  <p className="mt-0.5 text-[10px] text-slate-500">Item yang bisa dicari saat jenis SP ini dipilih.</p>
                </div>
                <div>
                  <label className="block text-slate-700 font-semibold mb-1">Format Cetak SP</label>
                  <select
                    value={formData.form_template}
                    onChange={(e) => setFormData({ ...formData, form_template: e.target.value })}
                    className={input}
                  >
                    {FORM_TEMPLATES.map((d) => (
                      <option key={d.value} value={d.value}>
                        {d.label}
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              <div className="flex items-center gap-5 pt-1">
                <label className="flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={formData.for_purchase}
                    onChange={(e) => setFormData({ ...formData, for_purchase: e.target.checked })}
                  />
                  Dipakai di Pembelian
                </label>
                <label className="flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={formData.for_sales}
                    onChange={(e) => setFormData({ ...formData, for_sales: e.target.checked })}
                  />
                  Dipakai di Penjualan
                </label>
                <label className="flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={formData.is_active}
                    onChange={(e) => setFormData({ ...formData, is_active: e.target.checked })}
                  />
                  Aktif
                </label>
              </div>

              <div>
                <label className="block text-slate-700 font-semibold mb-1">Keterangan</label>
                <input
                  value={formData.description}
                  onChange={(e) => setFormData({ ...formData, description: e.target.value })}
                  className={input}
                />
              </div>

              <div className="flex justify-end gap-2 pt-3 border-t border-slate-200">
                <button
                  type="button"
                  onClick={() => setModalOpen(false)}
                  className="px-4 py-2 border border-slate-300 rounded-lg text-slate-700 hover:bg-slate-50"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={saveMutation.isPending || unchanged}
                  className="px-4 py-2 bg-emerald-600 hover:bg-emerald-700 text-white font-medium rounded-lg shadow-sm disabled:opacity-50 disabled:cursor-not-allowed"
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
