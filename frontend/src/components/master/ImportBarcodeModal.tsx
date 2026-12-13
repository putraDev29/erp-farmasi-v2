"use client";

import React, { useRef, useState } from "react";
import { X, Download, Upload } from "lucide-react";
import { api } from "@/lib/api";
import { withBusy } from "@/lib/busy";
import { buildXlsx, downloadBlob } from "@/lib/xlsxExport";

interface Row {
  line: number;
  code: string;
  name: string;
  unit: string;
  old_barcode: string;
  new_barcode: string;
  status: "UBAH" | "SAMA" | "ERROR";
  message?: string;
}

/**
 * Impor barcode pabrik (kemasan) ke master obat lewat Excel.
 * Satu baris per obat × satuan: satuan dasar → barcode produk, Strip/Box → barcode satuan.
 * Barcode ini yang di-scan picker & checker di HP sebelum scan barcode ED.
 */
export default function ImportBarcodeModal({ onClose, onDone }: { onClose: () => void; onDone?: () => void }) {
  const fileRef = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [rows, setRows] = useState<Row[]>([]);
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState(false);

  const downloadTemplate = async () => withBusy("Menyiapkan file...", async () => {
    setBusy(true);
    try {
      const res = await api.get("/products/barcode-sheet");
      const list: any[] = res.data?.data || [];
      const blob = buildXlsx(
        "Barcode Obat",
        [
          { header: "Kode Obat", width: 18 },
          { header: "Nama Obat", width: 40 },
          { header: "Satuan", width: 14 },
          { header: "Isi (satuan dasar)", type: "number" },
          { header: "Barcode Saat Ini", width: 22 },
          { header: "Barcode Baru", width: 22 },
        ],
        list.map((r) => [r.code, r.name, r.unit, Number(r.multiplier) || 1, r.barcode || "", null]),
        "Isi kolom Barcode Baru (scan barcode kemasan pabrik). Baris yang dikosongkan tidak diubah."
      );
      downloadBlob(blob, "template-barcode-obat.xlsx");
    } catch (e: any) {
      setErr(e?.response?.data?.message || e?.message || "Gagal membuat template");
    } finally {
      setBusy(false);
    }
  });

  const send = async (f: File, apply: boolean) => {
    setBusy(true);
    setErr("");
    try {
      const fd = new FormData();
      fd.append("file", f);
      fd.append("apply", apply ? "true" : "false");
      const res = await api.post("/products/barcode-import", fd, { headers: { "Content-Type": "multipart/form-data" } });
      setRows(res.data?.data?.rows || []);
      setMsg(res.data?.message || "");
      if (apply) {
        setSaved(true);
        onDone?.();
      }
    } catch (e: any) {
      setErr(e?.response?.data?.message || e?.message || "File gagal diproses");
      setRows([]);
    } finally {
      setBusy(false);
      if (fileRef.current) fileRef.current.value = "";
    }
  };

  const changed = rows.filter((r) => r.status === "UBAH").length;
  const errors = rows.filter((r) => r.status === "ERROR").length;
  const tone = { UBAH: "bg-emerald-100 text-emerald-800", SAMA: "bg-slate-100 text-slate-600", ERROR: "bg-rose-100 text-rose-700" };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
      <div className="bg-white rounded-lg shadow-xl w-full max-w-4xl max-h-[90vh] flex flex-col text-xs">
        <div className="flex items-center justify-between px-4 py-2.5 border-b border-slate-200">
          <h3 className="font-bold text-slate-800 text-sm">Impor Barcode Obat</h3>
          <button onClick={onClose} className="p-1 rounded hover:bg-slate-100"><X className="w-4 h-4" /></button>
        </div>
        <div className="p-4 space-y-3 overflow-y-auto">
          <div className="grid md:grid-cols-2 gap-3">
            <div className="border border-slate-200 rounded p-3 space-y-1.5">
              <div className="font-semibold text-slate-700">1. Download template</div>
              <p className="text-slate-500">Berisi semua obat per satuan (dasar, Strip, Box) beserta barcode saat ini. Isi kolom <b>Barcode Baru</b> — paling mudah dengan scanner langsung ke Excel.</p>
              <button onClick={downloadTemplate} disabled={busy} className="h-7 px-3 bg-white border border-slate-300 rounded font-semibold inline-flex items-center gap-1.5 hover:bg-slate-50 disabled:opacity-50">
                <Download className="w-3.5 h-3.5" /> Download Template
              </button>
            </div>
            <div className="border border-slate-200 rounded p-3 space-y-1.5">
              <div className="font-semibold text-slate-700">2. Upload file yang sudah diisi</div>
              <p className="text-slate-500">File .xlsx atau .csv, maks. 5 MB. Akan ditampilkan pratinjau dulu sebelum disimpan.</p>
              <input ref={fileRef} type="file" accept=".xlsx,.csv" className="hidden"
                onChange={(e) => { const f = e.target.files?.[0]; if (f) { setFile(f); setSaved(false); send(f, false); } }} />
              <button onClick={() => fileRef.current?.click()} disabled={busy} className="h-7 px-3 bg-sky-600 text-white rounded font-semibold inline-flex items-center gap-1.5 hover:bg-sky-700 disabled:opacity-50">
                <Upload className="w-3.5 h-3.5" /> {file ? "Ganti File" : "Pilih File"}
              </button>
              {file && <span className="ml-2 text-slate-600">{file.name}</span>}
            </div>
          </div>

          {err && <div className="px-3 py-2 rounded bg-rose-50 border border-rose-200 text-rose-700">{err}</div>}
          {msg && !err && <div className={"px-3 py-2 rounded border " + (saved ? "bg-emerald-50 border-emerald-200 text-emerald-800" : "bg-sky-50 border-sky-200 text-sky-800")}>{msg}</div>}

          {rows.length > 0 && (
            <div className="border border-slate-200 rounded overflow-auto max-h-[45vh]">
              <table className="w-full border-collapse">
                <thead className="bg-slate-50 sticky top-0">
                  <tr className="text-slate-700">
                    <th className="px-2 py-1.5 text-right">Baris</th>
                    <th className="px-2 py-1.5 text-left">Kode</th>
                    <th className="px-2 py-1.5 text-left">Nama Obat</th>
                    <th className="px-2 py-1.5 text-left">Satuan</th>
                    <th className="px-2 py-1.5 text-left">Barcode Lama</th>
                    <th className="px-2 py-1.5 text-left">Barcode Baru</th>
                    <th className="px-2 py-1.5 text-center">Status</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {rows.map((r) => (
                    <tr key={r.line}>
                      <td className="px-2 py-1 text-right text-slate-500">{r.line}</td>
                      <td className="px-2 py-1">{r.code}</td>
                      <td className="px-2 py-1">{r.name || "-"}</td>
                      <td className="px-2 py-1">{r.unit}</td>
                      <td className="px-2 py-1 text-slate-500">{r.old_barcode || "-"}</td>
                      <td className="px-2 py-1 font-mono">{r.new_barcode}</td>
                      <td className="px-2 py-1 text-center">
                        <span className={"px-1.5 py-0.5 rounded font-semibold " + tone[r.status]}>{r.status === "UBAH" ? "Diubah" : r.status === "SAMA" ? "Sama" : "Error"}</span>
                        {r.message && <div className="text-[10px] text-rose-600 mt-0.5">{r.message}</div>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
        <div className="flex items-center justify-between gap-2 px-4 py-2.5 border-t border-slate-200">
          <span className="text-slate-500">{rows.length > 0 && `${changed} diubah · ${errors} error (dilewati)`}</span>
          <div className="flex gap-2">
            <button onClick={onClose} className="h-7 px-3 border border-slate-300 rounded text-slate-600 hover:bg-slate-100">Tutup</button>
            <button onClick={() => file && send(file, true)} disabled={busy || saved || changed === 0}
              className="h-7 px-3 bg-emerald-600 text-white rounded font-semibold hover:bg-emerald-700 disabled:opacity-40">
              {busy ? "Memproses..." : `Simpan ${changed} Barcode`}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
