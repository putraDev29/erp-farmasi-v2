"use client";

import React, { useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  X,
  Upload,
  Loader2,
  CheckCircle2,
  AlertTriangle,
  XCircle,
  FileSpreadsheet,
  Save,
} from "lucide-react";
import { api } from "@/lib/api";

type RowStatus = "UBAH" | "SAMA" | "ERROR";

interface PriceChange {
  field: string;
  old: number;
  new: number;
}

interface ImportRow {
  line: number;
  code: string;
  name: string;
  unit: string;
  status: RowStatus;
  changes?: PriceChange[];
  message: string;
  notes?: string[];
}

interface PreviewData {
  sheets: string[];
  sheet: string;
  mode: string;
  can_view_cost: boolean;
  unknown_columns?: string[];
  count: Record<RowStatus, number>;
  rows: ImportRow[];
}

const STATUS_META: Record<RowStatus, { label: string; cls: string }> = {
  UBAH: { label: "Berubah", cls: "bg-sky-100 text-sky-800" },
  SAMA: { label: "Sama", cls: "bg-slate-100 text-slate-600" },
  ERROR: { label: "Error", cls: "bg-red-100 text-red-700" },
};

const MODE_LABEL: Record<string, string> = {
  SATU_HARGA_ATAU_SATUAN: "Satu Harga / Satuan",
  JUMLAH: "Harga Jumlah (Qty)",
  LEVEL_HARGA: "Level Harga (1–6)",
};

const errText = (e: any) =>
  e?.response?.data?.message || e?.message || "Terjadi kesalahan saat memproses file.";

export function DatasheetImportModal({
  isOpen,
  onClose,
}: {
  isOpen: boolean;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<PreviewData | null>(null);
  const [filter, setFilter] = useState<RowStatus | "">("");
  const [busy, setBusy] = useState<"" | "read" | "save">("");
  const [error, setError] = useState("");
  const [doneMsg, setDoneMsg] = useState("");
  const seq = useRef(0);

  if (!isOpen) return null;

  const reset = () => {
    setFile(null);
    setPreview(null);
    setFilter("");
    setError("");
    setDoneMsg("");
  };

  const handleClose = () => {
    if (busy === "save") return;
    reset();
    onClose();
  };

  const parseFile = async (f: File, sheetName = "") => {
    const me = ++seq.current;
    setBusy("read");
    setError("");
    setDoneMsg("");
    setFilter("");
    try {
      const fd = new FormData();
      fd.append("file", f);
      if (sheetName) fd.append("sheet", sheetName);
      const res = await api.post("/products/datasheet/import/parse", fd, {
        headers: { "Content-Type": "multipart/form-data" },
      });
      if (me === seq.current) setPreview(res.data?.data);
    } catch (e: any) {
      if (me !== seq.current) return;
      setPreview(null);
      setError(errText(e));
    } finally {
      if (me === seq.current) setBusy("");
    }
  };

  const handleApply = async () => {
    if (!file || !preview || busy) return;
    setBusy("save");
    setError("");
    try {
      const fd = new FormData();
      fd.append("file", file);
      if (preview.sheet) fd.append("sheet", preview.sheet);
      const res = await api.post("/products/datasheet/import", fd, {
        headers: { "Content-Type": "multipart/form-data" },
      });
      setPreview(res.data?.data);
      setDoneMsg(res.data?.message || "Update harga berhasil diterapkan.");
      setFile(null);
      queryClient.invalidateQueries({ queryKey: ["datasheet-items"] });
      queryClient.invalidateQueries({ queryKey: ["products"] });
    } catch (e: any) {
      setError(errText(e));
    } finally {
      setBusy("");
    }
  };

  const rows = (preview?.rows || []).filter((r) => !filter || r.status === filter);
  const changedCount = preview?.count?.UBAH || 0;
  const errCount = preview?.count?.ERROR || 0;
  const sameCount = preview?.count?.SAMA || 0;

  return (
    <div className="fixed inset-0 z-50 bg-black/40 backdrop-blur-xs flex items-center justify-center p-4">
      <div className="bg-white rounded-xl shadow-2xl w-full max-w-5xl max-h-[88vh] border border-slate-200 flex flex-col overflow-hidden text-xs">
        {/* Header */}
        <div className="shrink-0 flex items-center justify-between px-5 py-3 bg-slate-50 border-b border-slate-200">
          <div className="flex items-center gap-2">
            <FileSpreadsheet className="w-5 h-5 text-emerald-600" />
            <div>
              <h2 className="text-sm font-bold text-slate-800">Import Update Harga (Datasheet)</h2>
              <p className="text-[11px] text-slate-500">
                Unggah file hasil Export Excel yang sudah diubah harganya — hanya kolom harga yang diperbarui.
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={handleClose}
            disabled={busy === "save"}
            className="text-slate-400 hover:text-slate-600 rounded p-1 hover:bg-slate-200/60 transition disabled:opacity-40"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        {/* Body */}
        <div className="flex-1 min-h-0 flex flex-col p-4 space-y-3 overflow-hidden">
          {/* File picker & controls */}
          <div className="shrink-0 flex flex-wrap items-center gap-2">
            <label
              className={`h-8 px-3.5 bg-sky-600 hover:bg-sky-700 text-white font-medium rounded flex items-center gap-1.5 shadow-2xs transition ${
                busy ? "opacity-50 pointer-events-none" : "cursor-pointer"
              }`}
            >
              <Upload className="w-3.5 h-3.5" />
              <span>{file ? "Ganti File" : "Pilih File (.xlsx / .csv)"}</span>
              <input
                type="file"
                accept=".xlsx,.xlsm,.csv"
                className="hidden"
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  e.target.value = "";
                  if (!f) return;
                  setFile(f);
                  parseFile(f);
                }}
              />
            </label>

            {file && (
              <span className="text-slate-600 font-medium truncate max-w-xs" title={file.name}>
                {file.name}
              </span>
            )}

            {preview && preview.sheets && preview.sheets.length > 1 && file && (
              <label className="flex items-center gap-1.5 ml-2 text-slate-600">
                <span>Sheet:</span>
                <select
                  value={preview.sheet}
                  disabled={!!busy}
                  onChange={(e) => parseFile(file, e.target.value)}
                  className="h-7 px-2 border border-slate-300 rounded bg-white text-xs"
                >
                  {preview.sheets.map((sh) => (
                    <option key={sh} value={sh}>
                      {sh}
                    </option>
                  ))}
                </select>
              </label>
            )}

            {preview && (
              <span className="ml-auto px-2.5 py-1 rounded bg-slate-100 text-slate-700 font-semibold text-[11px]">
                Mode: {MODE_LABEL[preview.mode] || preview.mode}
              </span>
            )}
          </div>

          {busy === "read" && (
            <div className="shrink-0 flex items-center gap-2 px-3 py-2 rounded bg-sky-50 border border-sky-200 text-sky-800">
              <Loader2 className="w-4 h-4 animate-spin" />
              <span>Membaca file dan membuat pratinjau perubahan harga...</span>
            </div>
          )}

          {error && (
            <div className="shrink-0 flex items-start gap-2 px-3 py-2 rounded bg-red-50 border border-red-200 text-red-700">
              <XCircle className="w-4 h-4 shrink-0 mt-0.5" />
              <span>{error}</span>
            </div>
          )}

          {doneMsg && (
            <div className="shrink-0 flex items-center gap-2 px-3 py-2 rounded bg-emerald-50 border border-emerald-200 text-emerald-800 font-medium">
              <CheckCircle2 className="w-4 h-4 shrink-0" />
              <span>{doneMsg}</span>
            </div>
          )}

          {preview && !preview.can_view_cost && (
            <div className="shrink-0 flex items-center gap-2 px-3 py-2 rounded bg-amber-50 border border-amber-200 text-amber-900">
              <AlertTriangle className="w-4 h-4 shrink-0" />
              <span>Akun Anda tidak memiliki akses HPP/Harga Pokok — perubahan kolom Harga Pokok akan diabaikan.</span>
            </div>
          )}

          {preview && preview.unknown_columns && preview.unknown_columns.length > 0 && (
            <div className="shrink-0 flex items-center gap-2 px-3 py-2 rounded bg-slate-50 border border-slate-200 text-slate-600">
              <AlertTriangle className="w-3.5 h-3.5 shrink-0 text-amber-600" />
              <span>
                Kolom tidak dikenali (diabaikan): <b>{preview.unknown_columns.join(", ")}</b>
              </span>
            </div>
          )}

          {/* Summary chips */}
          {preview && (
            <div className="shrink-0 flex flex-wrap items-center gap-1.5">
              <button
                type="button"
                onClick={() => setFilter("")}
                className={`px-2.5 py-1 rounded text-[11px] font-semibold border transition ${
                  filter === ""
                    ? "bg-slate-800 text-white border-slate-800"
                    : "bg-white text-slate-700 border-slate-300 hover:bg-slate-50"
                }`}
              >
                Semua ({preview.rows.length})
              </button>
              <button
                type="button"
                onClick={() => setFilter("UBAH")}
                className={`px-2.5 py-1 rounded text-[11px] font-semibold border transition ${
                  filter === "UBAH"
                    ? "bg-sky-600 text-white border-sky-600"
                    : "bg-sky-50 text-sky-800 border-sky-200 hover:bg-sky-100"
                }`}
              >
                Berubah ({changedCount})
              </button>
              <button
                type="button"
                onClick={() => setFilter("SAMA")}
                className={`px-2.5 py-1 rounded text-[11px] font-semibold border transition ${
                  filter === "SAMA"
                    ? "bg-slate-600 text-white border-slate-600"
                    : "bg-slate-50 text-slate-700 border-slate-200 hover:bg-slate-100"
                }`}
              >
                Sama ({sameCount})
              </button>
              <button
                type="button"
                onClick={() => setFilter("ERROR")}
                className={`px-2.5 py-1 rounded text-[11px] font-semibold border transition ${
                  filter === "ERROR"
                    ? "bg-red-600 text-white border-red-600"
                    : "bg-red-50 text-red-700 border-red-200 hover:bg-red-100"
                }`}
              >
                Error ({errCount})
              </button>
            </div>
          )}

          {/* Preview table */}
          {preview ? (
            <div className="flex-1 min-h-0 border border-slate-200 rounded overflow-auto">
              <table className="w-full text-left border-collapse text-[11px]">
                <thead className="bg-slate-100 text-slate-700 font-semibold border-b border-slate-200 sticky top-0 z-10">
                  <tr>
                    <th className="py-1.5 px-2.5 border-r border-slate-200 w-14 text-center">Baris</th>
                    <th className="py-1.5 px-2.5 border-r border-slate-200 w-32">Kode Item</th>
                    <th className="py-1.5 px-2.5 border-r border-slate-200 min-w-[180px]">Nama Item</th>
                    <th className="py-1.5 px-2.5 border-r border-slate-200 w-20 text-center">Satuan</th>
                    <th className="py-1.5 px-2.5 border-r border-slate-200 w-24 text-center">Status</th>
                    <th className="py-1.5 px-2.5">Keterangan / Perubahan Harga</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {rows.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="py-8 text-center text-slate-400">
                        Tidak ada baris pada filter ini.
                      </td>
                    </tr>
                  ) : (
                    rows.map((r) => {
                      const meta = STATUS_META[r.status] || STATUS_META.SAMA;
                      return (
                        <tr key={`${r.line}-${r.code}-${r.unit}`} className="hover:bg-slate-50/80">
                          <td className="py-1.5 px-2.5 border-r border-slate-100 text-center font-mono text-slate-500">
                            {r.line}
                          </td>
                          <td className="py-1.5 px-2.5 border-r border-slate-100 font-mono font-semibold text-slate-800">
                            {r.code}
                          </td>
                          <td className="py-1.5 px-2.5 border-r border-slate-100 text-slate-800">
                            {r.name || "-"}
                          </td>
                          <td className="py-1.5 px-2.5 border-r border-slate-100 text-center font-mono text-slate-600">
                            {r.unit || "-"}
                          </td>
                          <td className="py-1.5 px-2.5 border-r border-slate-100 text-center">
                            <span className={`px-2 py-0.5 rounded font-semibold text-[10px] ${meta.cls}`}>
                              {meta.label}
                            </span>
                          </td>
                          <td className="py-1.5 px-2.5 text-slate-700">
                            <div className={r.status === "ERROR" ? "text-red-700 font-medium" : r.status === "UBAH" ? "text-sky-900 font-medium" : "text-slate-500"}>
                              {r.message}
                            </div>
                            {r.notes && r.notes.length > 0 && (
                              <div className="text-[10.5px] text-amber-700 mt-0.5">
                                {r.notes.join("; ")}
                              </div>
                            )}
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
          ) : (
            !error &&
            busy === "" && (
              <div className="flex-1 min-h-[180px] border border-dashed border-slate-300 rounded-lg bg-slate-50/60 flex flex-col items-center justify-center text-slate-500 gap-2 p-6 text-center">
                <FileSpreadsheet className="w-8 h-8 text-slate-400" />
                <div className="font-semibold text-slate-700">Alur Update Harga</div>
                <ol className="text-[11px] space-y-0.5">
                  <li>1. Klik <b>Export Excel</b> di halaman Datasheet sesuai filter & Tipe Harga yang diinginkan.</li>
                  <li>2. Edit kolom harga di Excel (jangan ubah kolom Kode Item, Satuan, dan Isi).</li>
                  <li>3. Unggah kembali file tersebut di sini untuk pratinjau perubahan sebelum diterapkan.</li>
                </ol>
              </div>
            )
          )}
        </div>

        {/* Footer */}
        <div className="shrink-0 flex items-center justify-between px-5 py-3 bg-slate-50 border-t border-slate-200">
          <div className="text-[11px] text-slate-500">
            {errCount > 0 && !doneMsg
              ? "Baris error akan dilewati otomatis saat perubahan diterapkan."
              : "Tipe harga, nama, barcode, rak, stok, dan harga grup pelanggan tidak akan berubah."}
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={handleClose}
              disabled={busy === "save"}
              className="h-8 px-4 border border-slate-300 rounded-lg text-slate-700 bg-white hover:bg-slate-50 font-medium transition disabled:opacity-40"
            >
              {doneMsg ? "Tutup" : "Batal"}
            </button>
            {file && preview && !doneMsg && (
              <button
                type="button"
                onClick={handleApply}
                disabled={busy !== "" || changedCount === 0}
                className="h-8 px-4 bg-emerald-600 hover:bg-emerald-700 text-white rounded-lg font-semibold flex items-center gap-1.5 shadow-2xs transition disabled:opacity-50 disabled:cursor-not-allowed"
              >
                {busy === "save" ? (
                  <Loader2 className="w-3.5 h-3.5 animate-spin" />
                ) : (
                  <Save className="w-3.5 h-3.5" />
                )}
                <span>{busy === "save" ? "Menyimpan..." : `Terapkan (${changedCount} baris)`}</span>
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
