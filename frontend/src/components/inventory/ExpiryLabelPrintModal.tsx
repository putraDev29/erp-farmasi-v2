"use client";

import React, { useEffect, useRef, useState } from "react";
import { Printer, X } from "lucide-react";
import { api } from "@/lib/api";
import { BarcodeImage } from "@/components/common/BarcodeImage";

interface LabelRow {
  product_code: string;
  product_name: string;
  unit_name: string;
  batch_number: string;
  expired_date: string;
  expiry_barcode: string;
  qty: number;
}

const fmtED = (v?: string) => {
  if (!v) return "-";
  const d = new Date(v);
  return isNaN(d.getTime()) ? "-" : d.toLocaleDateString("id-ID", { day: "2-digit", month: "2-digit", year: "numeric" });
};

/**
 * Cetak label barcode ED massal untuk ditempel di setiap kemasan.
 * Barcode berisi YYMMDD + BATCH (ED 6 angka di depan) — di-scan picker & checker satu kali per barang (satu scan = satu barang).
 */
export default function ExpiryLabelPrintModal({ source, id, onClose }: { source: "PURCHASE" | "ITEM_IN"; id: string; onClose: () => void }) {
  const [rows, setRows] = useState<LabelRow[]>([]);
  const [counts, setCounts] = useState<number[]>([]);
  const [docNo, setDocNo] = useState("");
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(true);
  const [size, setSize] = useState<"THERMAL" | "A4">("THERMAL");
  const sheet = useRef<HTMLDivElement>(null);

  useEffect(() => {
    api.get(`/inventory/expiry-labels?source=${source}&id=${id}`)
      .then((res) => {
        const list: LabelRow[] = res.data?.data?.rows || [];
        setRows(list);
        setCounts(list.map((r) => Math.max(1, Math.ceil(Number(r.qty) || 1))));
        setDocNo(res.data?.data?.doc_no || "");
      })
      .catch((e) => setErr(e?.response?.data?.message || e?.message || "Gagal memuat data label"))
      .finally(() => setLoading(false));
  }, [source, id]);

  const total = counts.reduce((s, n) => s + (Number(n) || 0), 0);

  const print = () => {
    if (!sheet.current || total === 0) return;
    const w = window.open("", "_blank", "width=900,height=700");
    if (!w) return alert("Pop-up diblokir browser. Izinkan pop-up untuk mencetak label.");
    const css = size === "THERMAL"
      ? `@page{size:50mm 30mm;margin:0} body{margin:0} .lbl{width:50mm;height:30mm;padding:1.5mm 2mm;page-break-after:always}`
      : `@page{size:A4;margin:8mm} body{margin:0} .wrap{display:grid;grid-template-columns:repeat(3,1fr);gap:2mm} .lbl{height:30mm;padding:1.5mm 2mm;border:1px dashed #bbb;page-break-inside:avoid}`;
    w.document.write(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>Label ED ${String(docNo ?? "").replace(/[&<>"]/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" } as Record<string, string>)[ch])}</title><style>
      *{box-sizing:border-box} body{font-family:Arial,Helvetica,sans-serif;color:#000}
      .lbl{overflow:hidden;display:flex;flex-direction:column;justify-content:space-between}
      .nm{font-size:8pt;font-weight:bold;line-height:1.1;max-height:2.2em;overflow:hidden}
      .meta{font-size:7pt;display:flex;justify-content:space-between}
      .bc{text-align:center} .bc svg{max-width:100%;height:auto}
      ${css}</style></head><body><div class="wrap">${sheet.current.innerHTML}</div>
      <script>window.onload=function(){window.print()}</script></body></html>`);
    w.document.close();
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
      <div className="bg-white rounded-lg shadow-xl w-full max-w-3xl max-h-[90vh] flex flex-col text-xs">
        <div className="flex items-center justify-between px-4 py-2.5 border-b border-slate-200">
          <h3 className="font-bold text-slate-800 text-sm">Cetak Label Barcode ED {docNo}</h3>
          <button onClick={onClose} className="p-1 rounded hover:bg-slate-100"><X className="w-4 h-4" /></button>
        </div>
        <div className="p-4 space-y-3 overflow-y-auto">
          <p className="text-slate-600">Tempel satu label di setiap kemasan. Jumlah label bawaan = jumlah yang diterima; ubah bila perlu.</p>
          {loading && <div className="text-slate-400">Memuat...</div>}
          {err && <div className="px-3 py-2 rounded bg-rose-50 border border-rose-200 text-rose-700">{err}</div>}
          {!loading && !err && rows.length === 0 && <div className="text-slate-500">Tidak ada item dengan No. Batch & ED.</div>}
          {rows.length > 0 && (
            <table className="w-full border-collapse">
              <thead>
                <tr className="bg-slate-50 text-slate-700">
                  <th className="px-2 py-1.5 text-left border border-slate-200">Obat</th>
                  <th className="px-2 py-1.5 text-left border border-slate-200">Batch</th>
                  <th className="px-2 py-1.5 text-left border border-slate-200">ED</th>
                  <th className="px-2 py-1.5 text-right border border-slate-200">Diterima</th>
                  <th className="px-2 py-1.5 text-right border border-slate-200">Jumlah Label</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r, i) => (
                  <tr key={i}>
                    <td className="px-2 py-1 border border-slate-200">{r.product_name}<div className="text-[10px] text-slate-400 font-mono">{r.expiry_barcode}</div></td>
                    <td className="px-2 py-1 border border-slate-200">{r.batch_number}</td>
                    <td className="px-2 py-1 border border-slate-200">{fmtED(r.expired_date)}</td>
                    <td className="px-2 py-1 border border-slate-200 text-right">{Number(r.qty)} {r.unit_name}</td>
                    <td className="px-2 py-1 border border-slate-200 text-right">
                      <input type="number" min={0} className="w-20 h-6 px-1.5 border border-slate-300 rounded text-right" value={counts[i] ?? 0}
                        onChange={(e) => setCounts((c) => c.map((n, j) => (j === i ? Math.max(0, Math.floor(Number(e.target.value) || 0)) : n)))} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          {/* Lembar label (disalin ke jendela cetak) */}
          <div ref={sheet} className="hidden">
            {rows.flatMap((r, i) =>
              Array.from({ length: counts[i] || 0 }, (_, k) => (
                <div className="lbl" key={`${i}-${k}`}>
                  <div className="nm">{r.product_name}</div>
                  <div className="meta"><span>Batch: {r.batch_number}</span><span>ED: {fmtED(r.expired_date)}</span></div>
                  <div className="bc"><BarcodeImage value={r.expiry_barcode} height={34} moduleWidth={1} /></div>
                </div>
              ))
            )}
          </div>
        </div>
        <div className="flex items-center justify-between gap-2 px-4 py-2.5 border-t border-slate-200">
          <label className="flex items-center gap-2 text-slate-600">
            Ukuran
            <select className="h-7 px-2 border border-slate-300 rounded" value={size} onChange={(e) => setSize(e.target.value as any)}>
              <option value="THERMAL">Printer label thermal 50×30 mm</option>
              <option value="A4">Kertas A4 (3 kolom)</option>
            </select>
          </label>
          <div className="flex gap-2">
            <button onClick={onClose} className="h-7 px-3 border border-slate-300 rounded text-slate-600 hover:bg-slate-100">Tutup</button>
            <button onClick={print} disabled={total === 0} className="h-7 px-3 bg-slate-800 text-white rounded font-semibold inline-flex items-center gap-1.5 hover:bg-slate-900 disabled:opacity-40">
              <Printer className="w-3.5 h-3.5" /> Cetak {total} Label
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
