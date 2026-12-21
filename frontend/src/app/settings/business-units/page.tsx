"use client";

import { useUnchanged } from "@/lib/useUnchanged";
import React, { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Building2, GitBranch, Pencil, Pill, Plus, Trash2, X } from "lucide-react";
import { api } from "@/lib/api";
import { useAuthStore } from "@/lib/auth-store";

interface Branch {
  id: string;
  company_id: string;
  code: string;
  name: string;
  address: string;
  phone: string;
  is_head_office: boolean;
  is_active: boolean;
  license_no: string;
  pharmacist_name: string;
  pharmacist_sipa: string;
  has_transactions?: boolean;
}

interface Company {
  id: string;
  code: string;
  name: string;
  business_type: string;
  tax_number: string;
  address: string;
  phone: string;
  email: string;
  is_active: boolean;
  has_transactions?: boolean;
  branches?: Branch[];
}

const typeStyle: Record<string, string> = {
  PBF: "bg-indigo-50 text-indigo-700 border-indigo-200",
  APOTEK: "bg-emerald-50 text-emerald-700 border-emerald-200",
};

const inputCls =
  "w-full px-3 py-2 rounded-lg border border-slate-200 text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500/30 focus:border-emerald-500 disabled:bg-slate-100 disabled:text-slate-500";

const Field: React.FC<{ label: string; children: React.ReactNode; hint?: string }> = ({ label, children, hint }) => (
  <label className="block">
    <span className="block text-xs font-semibold text-slate-600 mb-1">{label}</span>
    {children}
    {hint && <span className="block text-[11px] text-slate-400 mt-1">{hint}</span>}
  </label>
);

const Modal: React.FC<{ title: string; onClose: () => void; children: React.ReactNode }> = ({ title, onClose, children }) => (
  <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4">
    <div className="bg-white rounded-2xl shadow-2xl w-full max-w-lg max-h-[90vh] overflow-y-auto">
      <div className="flex items-center justify-between px-5 py-3.5 border-b border-slate-100">
        <h3 className="font-bold text-slate-800">{title}</h3>
        <button onClick={onClose} className="p-1 rounded hover:bg-slate-100 text-slate-500">
          <X className="w-4 h-4" />
        </button>
      </div>
      <div className="p-5">{children}</div>
    </div>
  </div>
);

const emptyUnit = {
  code: "",
  name: "",
  business_type: "APOTEK",
  tax_number: "",
  address: "",
  phone: "",
  email: "",
  is_active: true,
  branch_code: "",
  branch_name: "",
};

const emptyBranch = {
  code: "",
  name: "",
  address: "",
  phone: "",
  license_no: "",
  pharmacist_name: "",
  pharmacist_sipa: "",
  is_active: true,
};

export default function BusinessUnitsPage() {
  const { user } = useAuthStore();
  const qc = useQueryClient();
  const [unitModal, setUnitModal] = useState<{ edit?: Company } | null>(null);
  const [unitForm, setUnitForm] = useState({ ...emptyUnit });
  const [branchModal, setBranchModal] = useState<{ edit?: Branch } | null>(null);
  const [branchForm, setBranchForm] = useState({ ...emptyBranch });
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // Unit yang cabangnya sedang dikelola (Owner bisa memilih; default unit aktif)
  const [manageId, setManageId] = useState<string>("");

  const { data: unitInfo } = useQuery({
    queryKey: ["auth-units", user?.id],
    queryFn: async () => (await api.get("/auth/units")).data?.data,
  });
  const isOwner = !!unitInfo?.is_owner;

  const { data: units = [] } = useQuery<Company[]>({
    queryKey: ["companies-all"],
    queryFn: async () => (await api.get("/companies/all")).data?.data || [],
    enabled: isOwner,
  });

  const { data: activeCompany } = useQuery<Company | null>({
    queryKey: ["company-active"],
    queryFn: async () => ((await api.get("/companies")).data?.data || [])[0] || null,
  });

  const { data: activeBranches = [] } = useQuery<Branch[]>({
    queryKey: ["branches"],
    queryFn: async () => (await api.get("/branches")).data?.data || [],
  });

  const managedId = manageId || user?.company_id || "";
  const managedUnit: Company | null | undefined = isOwner
    ? units.find((u) => u.id === managedId) || activeCompany
    : activeCompany;
  const branches: Branch[] =
    isOwner && managedUnit && managedUnit.id !== activeCompany?.id
      ? managedUnit.branches || []
      : activeBranches;

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["companies-all"] });
    qc.invalidateQueries({ queryKey: ["company-active"] });
    qc.invalidateQueries({ queryKey: ["branches"] });
    qc.invalidateQueries({ queryKey: ["auth-units"] });
  };

  const openUnit = (edit?: Company) => {
    setError(null);
    setUnitForm(
      edit
        ? { ...emptyUnit, code: edit.code, name: edit.name, business_type: edit.business_type, tax_number: edit.tax_number || "", address: edit.address || "", phone: edit.phone || "", email: edit.email || "", is_active: edit.is_active }
        : { ...emptyUnit }
    );
    setUnitModal({ edit });
  };

  const unitUnchanged = useUnchanged(unitForm, unitModal?.edit?.id);
  const branchUnchanged = useUnchanged(branchForm, branchModal?.edit?.id);

  const saveUnit = async () => {
    setSaving(true);
    setError(null);
    try {
      if (unitModal?.edit) {
        const { branch_code, branch_name, ...rest } = unitForm;
        await api.put(`/companies/${unitModal.edit.id}`, { ...unitModal.edit, ...rest, branches: undefined });
      } else {
        await api.post("/companies", unitForm);
      }
      setUnitModal(null);
      refresh();
    } catch (err: any) {
      setError(err?.response?.data?.message || "Gagal menyimpan unit usaha");
    } finally {
      setSaving(false);
    }
  };

  const openBranch = (edit?: Branch) => {
    setError(null);
    setBranchForm(
      edit
        ? { code: edit.code, name: edit.name, address: edit.address || "", phone: edit.phone || "", license_no: edit.license_no || "", pharmacist_name: edit.pharmacist_name || "", pharmacist_sipa: edit.pharmacist_sipa || "", is_active: edit.is_active }
        : { ...emptyBranch }
    );
    setBranchModal({ edit });
  };

  const [notice, setNotice] = useState<{ type: "success" | "error"; text: string } | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const flash = (type: "success" | "error", text: string) => {
    setNotice({ type, text });
    setTimeout(() => setNotice(null), 5000);
  };

  const runAction = async (id: string, fn: () => Promise<any>, ok: (res: any) => string) => {
    setBusyId(id);
    try {
      const res = await fn();
      flash("success", ok(res));
      refresh();
    } catch (err: any) {
      flash("error", err?.response?.data?.message || "Aksi gagal");
    } finally {
      setBusyId(null);
    }
  };

  const deleteUnit = (u: Company) => {
    if (!window.confirm(`Hapus unit usaha "${u.name}"?

Semua data master unit ini (item, pelanggan, supplier, akun, cabang, gudang, dan user unit ini) ikut terhapus dan tidak bisa dikembalikan.`)) return;
    if (manageId === u.id) setManageId("");
    runAction(u.id, () => api.delete(`/companies/${u.id}`), (r) => r.data?.message || "Unit dihapus");
  };

  const deleteBranch = (b: Branch) => {
    if (!window.confirm(`Hapus cabang "${b.name}" beserta gudangnya?`)) return;
    runAction(b.id, () => api.delete(`/branches/${b.id}`), (r) => r.data?.message || "Cabang dihapus");
  };

  const seedDrugs = (u: Company) => {
    if (!window.confirm(`Isi master obat contoh (±65 item beserta satuan & harga) ke "${u.name}"?
Item dengan kode yang sudah ada tidak diubah.`)) return;
    runAction(u.id, () => api.post(`/companies/${u.id}/seed-drugs`), (r) => `${r.data?.message} (${r.data?.data?.created ?? 0} item baru)`);
  };

  const saveBranch = async () => {
    if (!branchForm.code.trim() || !branchForm.name.trim()) {
      setError("Kode dan nama cabang wajib diisi");
      return;
    }
    setSaving(true);
    setError(null);
    try {
      if (branchModal?.edit) {
        await api.put(`/branches/${branchModal.edit.id}`, { ...branchModal.edit, ...branchForm, warehouses: undefined });
      } else {
        await api.post("/branches", {
          ...branchForm,
          code: branchForm.code.toUpperCase(),
          company_id: managedUnit?.id,
        });
      }
      setBranchModal(null);
      refresh();
    } catch (err: any) {
      setError(err?.response?.data?.message || "Gagal menyimpan cabang");
    } finally {
      setSaving(false);
    }
  };

  const activeType = managedUnit?.business_type || "PBF";

  return (
    <div className="p-4 sm:p-6 space-y-6 w-full">
      {notice && (
        <div
          className={`fixed top-20 right-6 z-50 max-w-md px-4 py-3 rounded-xl shadow-lg text-sm border ${
            notice.type === "success"
              ? "bg-emerald-50 text-emerald-800 border-emerald-200"
              : "bg-rose-50 text-rose-700 border-rose-200"
          }`}
        >
          {notice.text}
        </div>
      )}
      {/* Penjelasan singkat */}
      <div className="rounded-xl border border-slate-200 bg-white p-4 text-sm text-slate-600 leading-relaxed">
        <p>
          <b>PBF</b> dan <b>Apotek</b> adalah unit usaha terpisah: barang, stok, transaksi, dan akun keuangan
          masing-masing tidak tercampur. Apotek bisa memiliki banyak cabang dengan satu daftar barang yang sama,
          sedangkan stoknya dicatat per cabang.
        </p>
        <p className="mt-1.5">
          User biasa hanya dapat membuka unit & cabangnya sendiri. <b>Owner</b> dapat berpindah unit dan memilih
          &ldquo;Semua Cabang&rdquo; melalui tombol unit di kanan atas.
        </p>
      </div>

      {/* Unit usaha (Owner) */}
      {isOwner && (
        <section className="rounded-xl border border-slate-200 bg-white">
          <div className="flex items-center justify-between px-4 py-3 border-b border-slate-100">
            <h2 className="font-bold text-slate-800 flex items-center gap-2">
              <Building2 className="w-4 h-4 text-slate-500" /> Unit Usaha
            </h2>
            <button
              onClick={() => openUnit()}
              className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-semibold"
            >
              <Plus className="w-3.5 h-3.5" /> Tambah Unit
            </button>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead className="bg-slate-50 text-xs text-slate-500 uppercase">
                <tr>
                  <th className="text-left px-4 py-2">Kode</th>
                  <th className="text-left px-4 py-2">Nama</th>
                  <th className="text-left px-4 py-2">Jenis</th>
                  <th className="text-left px-4 py-2">NPWP</th>
                  <th className="text-right px-4 py-2">Cabang</th>
                  <th className="text-left px-4 py-2">Status</th>
                  <th className="px-4 py-2"></th>
                </tr>
              </thead>
              <tbody>
                {units.map((u) => (
                  <tr key={u.id} className="border-t border-slate-100">
                    <td className="px-4 py-2 font-mono text-xs">{u.code}</td>
                    <td className="px-4 py-2 font-semibold text-slate-800">
                      {u.name}
                      {u.id === user?.company_id && (
                        <span className="ml-2 text-[10px] font-bold text-sky-700 bg-sky-50 border border-sky-200 rounded px-1.5 py-0.5">
                          SEDANG DIBUKA
                        </span>
                      )}
                    </td>
                    <td className="px-4 py-2">
                      <span className={`text-[10px] font-extrabold px-1.5 py-0.5 rounded border ${typeStyle[u.business_type] || typeStyle.PBF}`}>
                        {u.business_type}
                      </span>
                    </td>
                    <td className="px-4 py-2 text-slate-600">{u.tax_number || "-"}</td>
                    <td className="px-4 py-2 text-right">{u.branches?.length || 0}</td>
                    <td className="px-4 py-2">
                      <span className={`text-[10px] font-bold px-1.5 py-0.5 rounded ${u.is_active ? "bg-emerald-50 text-emerald-700" : "bg-slate-100 text-slate-500"}`}>
                        {u.is_active ? "AKTIF" : "NONAKTIF"}
                      </span>
                    </td>
                    <td className="px-4 py-2 text-right whitespace-nowrap">
                      <button
                        onClick={() => setManageId(u.id)}
                        className={`mr-1 px-2 py-1 rounded text-[11px] font-semibold border ${
                          u.id === managedUnit?.id
                            ? "bg-emerald-600 text-white border-emerald-600"
                            : "border-slate-200 text-slate-600 hover:bg-slate-50"
                        }`}
                      >
                        Kelola Cabang
                      </button>
                      <button
                        onClick={() => seedDrugs(u)}
                        disabled={busyId === u.id}
                        className="p-1.5 rounded hover:bg-violet-50 text-violet-600 disabled:opacity-50"
                        title="Isi master obat contoh"
                      >
                        <Pill className="w-3.5 h-3.5" />
                      </button>
                      <button onClick={() => openUnit(u)} className="p-1.5 rounded hover:bg-slate-100 text-slate-500" title="Ubah">
                        <Pencil className="w-3.5 h-3.5" />
                      </button>
                      <button
                        onClick={() => deleteUnit(u)}
                        disabled={busyId === u.id || u.id === user?.company_id || u.has_transactions}
                        className="p-1.5 rounded hover:bg-rose-50 text-rose-500 disabled:opacity-30"
                        title={
                          u.has_transactions
                            ? "Sudah ada transaksi: tidak dapat dihapus (nonaktifkan saja)"
                            : u.id === user?.company_id
                            ? "Unit yang sedang dibuka tidak dapat dihapus"
                            : "Hapus"
                        }
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* Cabang unit aktif */}
      <section className="rounded-xl border border-slate-200 bg-white">
        <div className="flex items-center justify-between px-4 py-3 border-b border-slate-100">
          <h2 className="font-bold text-slate-800 flex items-center gap-2">
            <GitBranch className="w-4 h-4 text-slate-500" /> Cabang
            <span className={`text-[10px] font-extrabold px-1.5 py-0.5 rounded border ${typeStyle[activeType] || typeStyle.PBF}`}>
              {activeType}
            </span>
            <span className="font-semibold text-slate-600">{managedUnit?.name}</span>
          </h2>
          <button
            onClick={() => openBranch()}
            className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-semibold"
          >
            <Plus className="w-3.5 h-3.5" /> Tambah Cabang
          </button>
        </div>
        {isOwner && (
          <p className="px-4 pt-3 text-xs text-slate-500">
            Cabang baru akan ditambahkan ke unit <b>{managedUnit?.name}</b>. Pilih unit lain lewat tombol
            &ldquo;Kelola Cabang&rdquo; di tabel Unit Usaha.
          </p>
        )}
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead className="bg-slate-50 text-xs text-slate-500 uppercase">
              <tr>
                <th className="text-left px-4 py-2">Kode</th>
                <th className="text-left px-4 py-2">Nama Cabang</th>
                <th className="text-left px-4 py-2">Alamat / Telp</th>
                <th className="text-left px-4 py-2">No. Izin (SIA)</th>
                <th className="text-left px-4 py-2">Apoteker (SIPA)</th>
                <th className="text-left px-4 py-2">Status</th>
                <th className="px-4 py-2"></th>
              </tr>
            </thead>
            <tbody>
              {branches.map((b) => (
                <tr key={b.id} className="border-t border-slate-100 align-top">
                  <td className="px-4 py-2 font-mono text-xs">{b.code}</td>
                  <td className="px-4 py-2 font-semibold text-slate-800">
                    {b.name}
                    {b.is_head_office && <span className="ml-2 text-[10px] text-slate-500 font-bold">PUSAT</span>}
                  </td>
                  <td className="px-4 py-2 text-xs text-slate-600">
                    {b.address || "-"}
                    {b.phone && <div className="text-slate-400">{b.phone}</div>}
                  </td>
                  <td className="px-4 py-2 text-xs text-slate-600">{b.license_no || "-"}</td>
                  <td className="px-4 py-2 text-xs text-slate-600">
                    {b.pharmacist_name || "-"}
                    {b.pharmacist_sipa && <div className="text-slate-400">{b.pharmacist_sipa}</div>}
                  </td>
                  <td className="px-4 py-2">
                    <span className={`text-[10px] font-bold px-1.5 py-0.5 rounded ${b.is_active ? "bg-emerald-50 text-emerald-700" : "bg-slate-100 text-slate-500"}`}>
                      {b.is_active ? "AKTIF" : "NONAKTIF"}
                    </span>
                  </td>
                  <td className="px-4 py-2 text-right whitespace-nowrap">
                    <button onClick={() => openBranch(b)} className="p-1.5 rounded hover:bg-slate-100 text-slate-500" title="Ubah">
                      <Pencil className="w-3.5 h-3.5" />
                    </button>
                    <button
                      onClick={() => deleteBranch(b)}
                      disabled={busyId === b.id || b.id === user?.branch_id || b.has_transactions}
                      className="p-1.5 rounded hover:bg-rose-50 text-rose-500 disabled:opacity-30"
                      title={
                        b.has_transactions
                          ? "Sudah ada transaksi: tidak dapat dihapus (nonaktifkan saja)"
                          : b.id === user?.branch_id
                          ? "Cabang yang sedang dibuka tidak dapat dihapus"
                          : "Hapus"
                      }
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {unitModal && (
        <Modal title={unitModal.edit ? "Ubah Unit Usaha" : "Tambah Unit Usaha"} onClose={() => setUnitModal(null)}>
          <div className="space-y-3">
            <div className="grid grid-cols-3 gap-3">
              <Field label="Kode">
                <input
                  className={inputCls}
                  value={unitForm.code}
                  disabled={!!unitModal.edit?.has_transactions}
                  onChange={(e) => setUnitForm({ ...unitForm, code: e.target.value.toUpperCase() })}
                  placeholder="APT"
                />
              </Field>
              <div className="col-span-2">
                <Field label="Jenis Unit">
                  <select
                    className={inputCls}
                    value={unitForm.business_type}
                    disabled={!!unitModal.edit?.has_transactions}
                    onChange={(e) => setUnitForm({ ...unitForm, business_type: e.target.value })}
                  >
                    <option value="PBF">PBF (Pedagang Besar Farmasi)</option>
                    <option value="APOTEK">APOTEK</option>
                  </select>
                </Field>
              </div>
            </div>
            {unitModal.edit?.has_transactions && (
              <p className="text-[11px] text-amber-700 bg-amber-50 border border-amber-200 rounded-lg px-3 py-2">
                Unit ini sudah memiliki transaksi: kode & jenis unit dikunci. Data lain tetap bisa diubah.
              </p>
            )}
            <Field label="Nama Unit / Perusahaan">
              <input className={inputCls} value={unitForm.name} onChange={(e) => setUnitForm({ ...unitForm, name: e.target.value })} />
            </Field>
            <Field label="NPWP" hint="Boleh sama dengan unit lain bila memakai satu NPWP.">
              <input className={inputCls} value={unitForm.tax_number} onChange={(e) => setUnitForm({ ...unitForm, tax_number: e.target.value })} />
            </Field>
            <Field label="Alamat">
              <textarea className={inputCls} rows={2} value={unitForm.address} onChange={(e) => setUnitForm({ ...unitForm, address: e.target.value })} />
            </Field>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Telepon">
                <input className={inputCls} value={unitForm.phone} onChange={(e) => setUnitForm({ ...unitForm, phone: e.target.value })} />
              </Field>
              <Field label="Email">
                <input className={inputCls} value={unitForm.email} onChange={(e) => setUnitForm({ ...unitForm, email: e.target.value })} />
              </Field>
            </div>
            {unitModal.edit && (
              <label className="flex items-center gap-2 text-sm text-slate-700">
                <input
                  type="checkbox"
                  checked={unitForm.is_active}
                  disabled={unitModal.edit.id === user?.company_id}
                  onChange={(e) => setUnitForm({ ...unitForm, is_active: e.target.checked })}
                />
                Unit aktif (unit nonaktif tidak bisa dibuka oleh siapa pun)
              </label>
            )}
            {!unitModal.edit && (
              <div className="grid grid-cols-3 gap-3 pt-2 border-t border-slate-100">
                <Field label="Kode Cabang Pusat">
                  <input
                    className={inputCls}
                    value={unitForm.branch_code}
                    onChange={(e) => setUnitForm({ ...unitForm, branch_code: e.target.value.toUpperCase() })}
                    placeholder={unitForm.code ? `${unitForm.code}-01` : ""}
                  />
                </Field>
                <div className="col-span-2">
                  <Field label="Nama Cabang Pusat">
                    <input
                      className={inputCls}
                      value={unitForm.branch_name}
                      onChange={(e) => setUnitForm({ ...unitForm, branch_name: e.target.value })}
                      placeholder="Pusat"
                    />
                  </Field>
                </div>
                <p className="col-span-3 text-[11px] text-slate-400">
                  Otomatis dibuat: cabang pusat, gudang utama, dan bagan akun standar.
                </p>
              </div>
            )}
            {error && <p className="text-sm text-rose-600">{error}</p>}
            <div className="flex justify-end gap-2 pt-2">
              <button onClick={() => setUnitModal(null)} className="px-4 py-2 rounded-lg border border-slate-200 text-sm">
                Batal
              </button>
              <button
                onClick={saveUnit}
                disabled={saving || unitUnchanged}
                className="disabled:cursor-not-allowed px-4 py-2 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white text-sm font-semibold disabled:opacity-60"
              >
                {saving ? "Menyimpan..." : "Simpan"}
              </button>
            </div>
          </div>
        </Modal>
      )}

      {branchModal && (
        <Modal title={branchModal.edit ? "Ubah Cabang" : "Tambah Cabang"} onClose={() => setBranchModal(null)}>
          <div className="space-y-3">
            <div className="grid grid-cols-3 gap-3">
              <Field label="Kode">
                <input
                  className={inputCls}
                  value={branchForm.code}
                  disabled={!!branchModal.edit?.has_transactions}
                  onChange={(e) => setBranchForm({ ...branchForm, code: e.target.value.toUpperCase() })}
                />
              </Field>
              <div className="col-span-2">
                <Field label="Nama Cabang">
                  <input className={inputCls} value={branchForm.name} onChange={(e) => setBranchForm({ ...branchForm, name: e.target.value })} />
                </Field>
              </div>
            </div>
            {branchModal.edit?.has_transactions && (
              <p className="text-[11px] text-amber-700 bg-amber-50 border border-amber-200 rounded-lg px-3 py-2">
                Cabang ini sudah memiliki transaksi: kode cabang dikunci. Data lain tetap bisa diubah.
              </p>
            )}
            <Field label="Alamat">
              <textarea className={inputCls} rows={2} value={branchForm.address} onChange={(e) => setBranchForm({ ...branchForm, address: e.target.value })} />
            </Field>
            <Field label="Telepon">
              <input className={inputCls} value={branchForm.phone} onChange={(e) => setBranchForm({ ...branchForm, phone: e.target.value })} />
            </Field>
            <Field label={activeType === "APOTEK" ? "No. SIA (Surat Izin Apotek)" : "No. Izin Cabang"}>
              <input className={inputCls} value={branchForm.license_no} onChange={(e) => setBranchForm({ ...branchForm, license_no: e.target.value })} />
            </Field>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Apoteker Penanggung Jawab">
                <input className={inputCls} value={branchForm.pharmacist_name} onChange={(e) => setBranchForm({ ...branchForm, pharmacist_name: e.target.value })} />
              </Field>
              <Field label="No. SIPA">
                <input className={inputCls} value={branchForm.pharmacist_sipa} onChange={(e) => setBranchForm({ ...branchForm, pharmacist_sipa: e.target.value })} />
              </Field>
            </div>
            {branchModal.edit && (
              <label className="flex items-center gap-2 text-sm text-slate-700">
                <input
                  type="checkbox"
                  checked={branchForm.is_active}
                  onChange={(e) => setBranchForm({ ...branchForm, is_active: e.target.checked })}
                />
                Cabang aktif
              </label>
            )}
            {!branchModal.edit && (
              <p className="text-[11px] text-slate-400">Gudang utama cabang dibuat otomatis (stok tercatat per cabang).</p>
            )}
            {error && <p className="text-sm text-rose-600">{error}</p>}
            <div className="flex justify-end gap-2 pt-2">
              <button onClick={() => setBranchModal(null)} className="px-4 py-2 rounded-lg border border-slate-200 text-sm">
                Batal
              </button>
              <button
                onClick={saveBranch}
                disabled={saving || branchUnchanged}
                className="disabled:cursor-not-allowed px-4 py-2 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white text-sm font-semibold disabled:opacity-60"
              >
                {saving ? "Menyimpan..." : "Simpan"}
              </button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  );
}
