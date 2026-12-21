"use client";

import React, { useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, CheckCircle2, ChevronLeft, Download, Loader2, Save, Upload, XCircle } from "lucide-react";
import { api, formatCurrency } from "@/lib/api";
import { downloadBlob } from "@/lib/xlsxExport";

type Status = "BARU" | "UBAH" | "SAMA" | "LEWATI" | "ERROR";
interface Row { line: number; code: string; name: string; status: Status; message: string; notes: string[] | null }
interface Preview {
  sheets: string[];
  sheet: string;
  problem?: string;
  rows: Row[];
  count?: Record<Status, number>;
  created_refs?: string[] | null;
  unknown_columns?: string[] | null;
  total?: number;
}
interface Info {
  title: string;
  notes: string[];
  max: number;
  columns: { header: string; required: boolean; help: string; sample: string | number }[];
}

const STATUS: Record<Status, { label: string; cls: string }> = {
  BARU: { label: "Baru", cls: "bg-emerald-100 text-emerald-800" },
  UBAH: { label: "Diperbarui", cls: "bg-sky-100 text-sky-800" },
  SAMA: { label: "Sama", cls: "bg-slate-100 text-slate-600" },
  LEWATI: { label: "Sudah ada", cls: "bg-slate-100 text-slate-600" },
  ERROR: { label: "Salah", cls: "bg-red-100 text-red-700" },
};
const ORDER: Status[] = ["BARU", "UBAH", "SAMA", "LEWATI", "ERROR"];

const errText = (e: any) => e?.response?.data?.message || e?.message || "Terjadi kesalahan";
const btn = "h-8 px-3.5 border rounded font-medium flex items-center gap-1.5 shadow-2xs disabled:opacity-50 disabled:cursor-not-allowed";

/** Pilih file → pratinjau tiap baris → simpan. `base` = alamat API jenis impornya. */
export function ImportForm({ base, refsLabel = "", canUpdate = true }: { base: string; refsLabel?: string; canUpdate?: boolean }) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [file, setFile] = useState<File | null>(null);
  const [update, setUpdate] = useState(false);
  const [createRefs, setCreateRefs] = useState(true);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [filter, setFilter] = useState<Status | "">("");
  const [busy, setBusy] = useState<"" | "read" | "save" | "template">("");
  const [error, setError] = useState("");
  const [done, setDone] = useState("");
  const seq = useRef(0);
  const migrate = useRef(false); // mode migrasi item: berat boleh kosong (SuperAdmin) & barcode kosong tetap kosong
  const [migrateOn, setMigrateOn] = useState(false);

  const { data: info, error: infoError } = useQuery<Info>({
    queryKey: ["import-info", base],
    queryFn: async () => (await api.get(base)).data.data,
    retry: false,
  });

  const form = (f: File, sheet: string, upd: boolean, refs: boolean) => {
    const fd = new FormData();
    fd.append("file", f);
    fd.append("sheet", sheet);
    fd.append("update", String(upd));
    fd.append("create_refs", String(refs));
    if (migrate.current) {
      fd.append("allow_no_weight", "true");
      fd.append("empty_barcode", "true");
    }
    return fd;
  };

  const read = async (f: File, sheet: string, upd: boolean, refs: boolean) => {
    const me = ++seq.current;
    setBusy("read");
    setError("");
    setDone("");
    setFilter("");
    try {
      const res = await api.post(`${base}/parse`, form(f, sheet, upd, refs), { headers: { "Content-Type": "multipart/form-data" } });
      if (me === seq.current) setPreview(res.data.data);
    } catch (e: any) {
      if (me !== seq.current) return;
      setPreview(null);
      setError(errText(e));
    } finally {
      if (me === seq.current) setBusy("");
    }
  };

  const save = async () => {
    if (!file || !preview || busy) return;
    setBusy("save");
    setError("");
    try {
      const res = await api.post(base, form(file, preview.sheet, update, createRefs), { headers: { "Content-Type": "multipart/form-data" } });
      setPreview(res.data.data);
      setDone(res.data.message);
      setFile(null);
      queryClient.invalidateQueries();
    } catch (e: any) {
      setError(errText(e));
    } finally {
      setBusy("");
    }
  };

  const template = async () => {
    setBusy("template");
    setError("");
    try {
      const res = await api.get(`${base}/template`, { responseType: "blob" });
      downloadBlob(res.data, `Contoh Import ${info?.title || "Data"}.xlsx`);
    } catch {
      setError("Contoh file gagal diunduh. Coba lagi.");
    } finally {
      setBusy("");
    }
  };

  const count = preview?.count;
  const toSave = count ? count.BARU + count.UBAH : 0;
  const rows = (preview?.rows || []).filter((r) => !filter || r.status === filter);
  const refs = preview?.created_refs || [];
  const unknown = preview?.unknown_columns || [];

  return (
    <div className="flex flex-col h-full bg-white text-slate-800 text-xs">
      <div className="h-10 px-4 border-b border-slate-200 flex items-center shrink-0">
        <button onClick={() => router.back()} className="flex items-center text-slate-600 hover:text-slate-800">
          <ChevronLeft className="w-4 h-4 mr-0.5" />
          <span className="font-semibold text-sm text-slate-800">Import Data {info?.title || ""}</span>
        </button>
      </div>

      <div className="flex-1 min-h-0 p-4 overflow-y-auto space-y-3">
        {infoError ? (
          <div className="p-3 bg-red-50 border border-red-200 rounded text-red-700">{errText(infoError)}</div>
        ) : (
          <>
            <div className="flex flex-wrap items-center gap-2">
              <label className={`${btn} bg-sky-600 border-sky-600 text-white hover:bg-sky-700 ${busy ? "opacity-50 pointer-events-none" : "cursor-pointer"}`}>
                <Upload className="w-3.5 h-3.5" />
                <span>{file ? "Ganti File" : "Pilih File"}</span>
                <input
                  type="file"
                  accept=".xlsx,.csv"
                  className="hidden"
                  onChange={(e) => {
                    const f = e.target.files?.[0];
                    e.target.value = ""; // file yang sama boleh dipilih lagi setelah diperbaiki
                    if (!f) return;
                    setFile(f);
                    setPreview(null);
                    read(f, "", update, createRefs);
                  }}
                />
              </label>
              <button type="button" onClick={template} disabled={!!busy} className={`${btn} bg-white border-slate-300 hover:bg-slate-50`}>
                {busy === "template" ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Download className="w-3.5 h-3.5" />}
                <span>Contoh File</span>
              </button>
              {file && <span className="font-semibold text-slate-700">{file.name}</span>}
              {file && preview && preview.sheets?.length > 1 && (
                <label className="flex items-center gap-1.5">
                  <span>Sheet</span>
                  <select
                    value={preview.sheet}
                    disabled={!!busy}
                    onChange={(e) => read(file, e.target.value, update, createRefs)}
                    className="h-8 px-2 bg-white border border-slate-300 rounded"
                  >
                    {preview.sheets.map((s) => <option key={s} value={s}>{s}</option>)}
                  </select>
                </label>
              )}
            </div>

            <div className="flex flex-wrap gap-x-6 gap-y-1.5">
              {canUpdate && <label className="flex items-center gap-1.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={update}
                  disabled={!!busy}
                  onChange={(e) => {
                    setUpdate(e.target.checked);
                    if (file) read(file, preview?.sheet || "", e.target.checked, createRefs);
                  }}
                />
                <span>Perbarui data yang sudah ada</span>
              </label>}
              {base.includes("/item") && (
                <label className="flex items-center gap-1.5 cursor-pointer" title="Untuk memindahkan data obat dari aplikasi lama: berat boleh kosong (hanya SuperAdmin) dan barcode yang kosong dibiarkan kosong untuk didaftarkan lewat scan HP">
                  <input
                    type="checkbox"
                    checked={migrateOn}
                    disabled={!!busy}
                    onChange={(e) => {
                      migrate.current = e.target.checked;
                      setMigrateOn(e.target.checked);
                      if (file) read(file, preview?.sheet || "", update, createRefs);
                    }}
                  />
                  <span>Mode migrasi (berat boleh kosong, barcode dikosongkan)</span>
                </label>
              )}
              {refsLabel && (
                <label className="flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={createRefs}
                    disabled={!!busy}
                    onChange={(e) => {
                      setCreateRefs(e.target.checked);
                      if (file) read(file, preview?.sheet || "", update, e.target.checked);
                    }}
                  />
                  <span>Buat {refsLabel} yang belum ada</span>
                </label>
              )}
            </div>

            {error && (
              <div className="p-2.5 bg-red-50 border border-red-200 rounded text-red-700 flex items-center gap-2">
                <XCircle className="w-4 h-4 shrink-0" /> {error}
              </div>
            )}
            {done && (
              <div className="p-2.5 bg-emerald-50 border border-emerald-200 rounded text-emerald-800 font-semibold flex items-center gap-2">
                <CheckCircle2 className="w-4 h-4 shrink-0" /> Tersimpan. {done}
              </div>
            )}
            {busy === "read" && (
              <div className="p-3 flex items-center gap-2 text-slate-500">
                <Loader2 className="w-4 h-4 animate-spin" /> Memeriksa isi file...
              </div>
            )}
            {preview?.problem && busy !== "read" && (
              <div className="p-2.5 bg-amber-50 border border-amber-200 rounded text-amber-900">{preview.problem}</div>
            )}

            {preview && count && busy !== "read" && (
              <>
                {(refs.length > 0 || unknown.length > 0) && (
                  <div className="p-2.5 bg-amber-50 border border-amber-200 rounded text-amber-900 space-y-1">
                    {refs.length > 0 && (
                      <div>
                        <b>{done ? "Master baru yang dibuat" : "Master baru yang akan ikut dibuat"} ({refs.length}):</b> {refs.slice(0, 30).join(", ")}
                        {refs.length > 30 && ", ..."}
                        {!done && ". Periksa ejaannya supaya tidak dobel."}
                      </div>
                    )}
                    {unknown.length > 0 && <div><b>Kolom yang tidak dikenali dan diabaikan:</b> {unknown.join(", ")}</div>}
                  </div>
                )}
                <div className="flex flex-wrap items-center gap-1.5">
                  <button type="button" onClick={() => setFilter("")} className={`h-7 px-2.5 rounded border ${filter === "" ? "border-sky-500 font-bold" : "border-slate-200"}`}>
                    Semua {preview.rows.length}
                  </button>
                  {ORDER.filter((s) => count[s] > 0).map((s) => (
                    <button key={s} type="button" onClick={() => setFilter(s)} className={`h-7 px-2.5 rounded border ${STATUS[s].cls} ${filter === s ? "border-sky-500 font-bold" : "border-transparent"}`}>
                      {STATUS[s].label} {count[s]}
                    </button>
                  ))}
                  {!!preview.total && <span className="ml-2">Total <b>{formatCurrency(preview.total)}</b></span>}
                  {!done && (
                    <button type="button" onClick={save} disabled={!!busy || toSave === 0} className={`${btn} ml-auto bg-emerald-600 border-emerald-600 text-white hover:bg-emerald-700`}>
                      {busy === "save" ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Save className="w-3.5 h-3.5" />}
                      <span>
                        {toSave === 0 ? "Tidak ada yang disimpan" : `Simpan ${toSave} data`}
                        {toSave > 0 && count.ERROR > 0 && ` (${count.ERROR} yang salah dilewati)`}
                      </span>
                    </button>
                  )}
                </div>
                <div className="border border-slate-300 rounded overflow-auto max-h-[60vh]">
                  <table className="w-full text-left border-collapse">
                    <thead className="sticky top-0 bg-slate-100 text-slate-700">
                      <tr>
                        {["Baris", "Status", "Kode", "Nama", "Keterangan"].map((h) => <th key={h} className="py-1.5 px-3 border-b border-slate-300 font-semibold whitespace-nowrap">{h}</th>)}
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((r) => (
                        <tr key={r.line} className="border-b border-slate-100 align-top">
                          <td className="py-1 px-3 text-slate-500">{r.line}</td>
                          <td className="py-1 px-3"><span className={`px-1.5 py-0.5 rounded whitespace-nowrap ${STATUS[r.status].cls}`}>{STATUS[r.status].label}</span></td>
                          <td className="py-1 px-3 whitespace-nowrap">{r.code}</td>
                          <td className="py-1 px-3 min-w-[180px]">{r.name}</td>
                          <td className="py-1 px-3 w-full">
                            <span className={r.status === "ERROR" ? "text-red-700" : ""}>{r.message}</span>
                            {(r.notes || []).map((n, i) => (
                              <div key={i} className="text-amber-800 flex items-start gap-1"><AlertTriangle className="w-3 h-3 mt-0.5 shrink-0" /> {n}</div>
                            ))}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </>
            )}

            {!file && !preview && info && (
              <>
                <ul className="p-3 bg-[#fff9e6] border border-[#ffe58f] rounded list-disc list-inside space-y-0.5 leading-relaxed">
                  <li>Belum ada yang tersimpan saat file dipilih. Hasil pemeriksaan tiap baris tampil dulu, baru Anda menyimpan.</li>
                  {info.notes.map((n) => <li key={n}>{n}</li>)}
                </ul>
                <div className="border border-slate-300 rounded overflow-x-auto">
                  <table className="w-full text-left border-collapse">
                    <thead className="bg-slate-100 text-slate-700">
                      <tr>{["Kolom", "Wajib", "Contoh", "Keterangan"].map((h) => <th key={h} className="py-1.5 px-3 border-b border-slate-300 font-semibold">{h}</th>)}</tr>
                    </thead>
                    <tbody>
                      {info.columns.map((c) => (
                        <tr key={c.header} className="border-b border-slate-100">
                          <td className="py-1 px-3 font-semibold whitespace-nowrap">{c.header}</td>
                          <td className="py-1 px-3">{c.required ? "Ya" : ""}</td>
                          <td className="py-1 px-3 whitespace-nowrap">{c.sample}</td>
                          <td className="py-1 px-3 w-full">{c.help}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </>
            )}
          </>
        )}
      </div>
    </div>
  );
}
