"use client";

import React, { useCallback, useEffect, useState } from "react";
import { X, Check, Ban } from "lucide-react";
import { api } from "@/lib/api";

interface Claim {
  id: string;
  barcode: string;
  status: string;
  set_by: string;
  created_at: string;
  note: string;
  product_code: string;
  product_name: string;
  unit_name: string;
}
interface Progress { total: number; with_barcode: number; missing: number; pending: number; conflict: number }

/**
 * Admin: kemajuan pendaftaran barcode + usulan dari HP gudang.
 * Usulan MENUNGGU bisa disetujui / ditolak; KONFLIK (barcode sama diklaim dua obat) hanya diputuskan di sini.
 */
export default function BarcodeClaimsModal({ onClose, onDone }: { onClose: () => void; onDone?: () => void }) {
  const [tab, setTab] = useState<"MENUNGGU" | "KONFLIK">("KONFLIK");
  const [rows, setRows] = useState<Claim[]>([]);
  const [prog, setProg] = useState<Progress | null>(null);
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const [c, p] = await Promise.all([api.get(`/stock-app/barcode/claims?status=${tab}`), api.get("/stock-app/barcode/progress")]);
      setRows(c.data?.data || []);
      setProg(p.data?.data || null);
      setErr("");
    } catch (e: any) {
      setErr(e?.response?.data?.message || "Gagal memuat usulan barcode");
    }
  }, [tab]);

  useEffect(() => { load(); }, [load]);

  const decide = async (c: Claim, approve: boolean) => {
    if (approve && !confirm(`Barcode ${c.barcode} ditetapkan milik:\n${c.product_name} (${c.unit_name})\n\nUsulan lain untuk barcode ini akan ditolak.`)) return;
    setBusy(true);
    setErr("");
    try {
      const res = await api.post(`/stock-app/barcode/claims/${c.id}/verify`, { approve });
      setMsg(res.data?.message || "Tersimpan");
      onDone?.();
      await load();
    } catch (e: any) {
      setErr(e?.response?.data?.message || "Gagal menyimpan keputusan");
    } finally {
      setBusy(false);
    }
  };

  const pct = prog && prog.total > 0 ? Math.round((prog.with_barcode / prog.total) * 100) : 0;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4" onClick={onClose}>
      <div className="bg-white rounded-lg shadow-xl w-full max-w-3xl max-h-[90vh] flex flex-col" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between px-4 py-3 border-b">
          <h3 className="font-semibold text-slate-800">Usulan Barcode dari HP Gudang</h3>
          <button onClick={onClose} className="p-1 hover:bg-slate-100 rounded"><X className="w-4 h-4" /></button>
        </div>
        <div className="px-4 py-3 border-b bg-slate-50 text-sm">
          {prog ? (
            <>
              <div className="flex justify-between mb-1">
                <span>Sudah punya barcode: <b>{prog.with_barcode.toLocaleString("id-ID")}</b> dari {prog.total.toLocaleString("id-ID")} satuan ({pct}%)</span>
                <span className="text-slate-500">Belum: {prog.missing.toLocaleString("id-ID")}</span>
              </div>
              <div className="h-2 rounded bg-slate-200 overflow-hidden"><div className="h-full bg-emerald-500" style={{ width: `${pct}%` }} /></div>
            </>
          ) : <span className="text-slate-400">Memuat…</span>}
        </div>
        <div className="flex gap-2 px-4 pt-3">
          {(["KONFLIK", "MENUNGGU"] as const).map((t) => (
            <button key={t} onClick={() => setTab(t)} className={"px-3 py-1.5 rounded-lg text-sm font-medium " + (tab === t ? "bg-slate-800 text-white" : "bg-slate-100 text-slate-700 hover:bg-slate-200")}>
              {t === "KONFLIK" ? `Konflik${prog ? ` (${prog.conflict})` : ""}` : `Menunggu${prog ? ` (${prog.pending})` : ""}`}
            </button>
          ))}
        </div>
        {msg && <div className="mx-4 mt-3 px-3 py-2 rounded bg-emerald-50 border border-emerald-200 text-emerald-800 text-sm">{msg}</div>}
        {err && <div className="mx-4 mt-3 px-3 py-2 rounded bg-rose-50 border border-rose-200 text-rose-700 text-sm">{err}</div>}
        <div className="p-4 overflow-auto">
          {rows.length === 0 ? (
            <div className="text-center text-slate-400 py-8 text-sm">{tab === "KONFLIK" ? "Tidak ada konflik barcode." : "Tidak ada usulan yang menunggu."}</div>
          ) : (
            <table className="w-full text-sm">
              <thead><tr className="text-left text-xs text-slate-500 border-b"><th className="py-2">Barcode</th><th>Obat / Satuan</th><th>Diusulkan</th><th></th></tr></thead>
              <tbody>
                {rows.map((c) => (
                  <tr key={c.id} className="border-b last:border-0 align-top">
                    <td className="py-2 font-mono">{c.barcode}</td>
                    <td className="py-2">{c.product_name}<div className="text-xs text-slate-400">{c.product_code} • {c.unit_name}</div></td>
                    <td className="py-2 text-xs text-slate-600">{c.set_by}<div className="text-slate-400">{new Date(c.created_at).toLocaleString("id-ID")}</div></td>
                    <td className="py-2 text-right whitespace-nowrap">
                      <button disabled={busy} onClick={() => decide(c, true)} className="inline-flex items-center gap-1 px-2.5 py-1 rounded bg-emerald-600 text-white text-xs font-medium hover:bg-emerald-700 disabled:opacity-50"><Check className="w-3.5 h-3.5" /> Setujui</button>
                      <button disabled={busy} onClick={() => decide(c, false)} className="ml-1.5 inline-flex items-center gap-1 px-2.5 py-1 rounded bg-white border border-slate-300 text-slate-700 text-xs font-medium hover:bg-slate-50 disabled:opacity-50"><Ban className="w-3.5 h-3.5" /> Tolak</button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </div>
    </div>
  );
}
