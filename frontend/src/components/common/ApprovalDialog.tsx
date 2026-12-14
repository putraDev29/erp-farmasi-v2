"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import { KeyRound, X } from "lucide-react";
import { type ApprovalState, cancelApproval, currentApproval, submitCode, submitReason, subscribeApproval } from "@/lib/approval";

/** Jendela alasan & kode owner. Muncul sendiri saat server meminta persetujuan (lihat lib/approval). */
export function ApprovalDialog() {
  const s = useSyncExternalStore(subscribeApproval, currentApproval, () => null);
  if (!s) return null;
  return createPortal(<Body s={s} />, document.body);
}

// Yang ditempel boleh kodenya saja atau seluruh pesan WA dari owner
const readCode = (v: string) => /👉\s*\*?(\d{6})/.exec(v)?.[1] ?? v.replace(/\D/g, "").slice(0, 6);

const btn = "h-9 px-4 rounded-lg text-xs font-semibold disabled:opacity-50";

function Body({ s }: { s: ApprovalState }) {
  const [reason, setReason] = useState(s.reason);
  const [code, setCode] = useState("");
  const [left, setLeft] = useState(0);
  useEffect(() => {
    setCode("");
    if (!s.expiresAt) return;
    const tick = () => setLeft(Math.max(0, Math.round((new Date(s.expiresAt!).getTime() - Date.now()) / 1000)));
    tick();
    const t = setInterval(tick, 1000);
    return () => clearInterval(t);
  }, [s.approvalId, s.expiresAt]);
  const isCode = s.step === "code";
  return (
    <div role="dialog" aria-modal="true" aria-labelledby="approval-title" className="print:hidden fixed inset-0 z-[99990] bg-slate-900/50 flex items-center justify-center p-4 text-slate-800">
      <form
        className="bg-white rounded-xl shadow-2xl w-full max-w-md"
        onSubmit={(e) => {
          e.preventDefault();
          e.stopPropagation();
          if (isCode) submitCode(code);
          else submitReason(reason);
        }}
      >
        <div className="px-5 py-3 border-b border-slate-200 flex items-center justify-between">
          <h2 id="approval-title" className="text-sm font-bold flex items-center gap-2"><KeyRound className="w-4 h-4 text-amber-600" /> Perlu Persetujuan Owner</h2>
          <button type="button" onClick={cancelApproval} disabled={s.busy} title="Batal" className="p-1 rounded hover:bg-slate-100 text-slate-500"><X className="w-4 h-4" /></button>
        </div>
        <div className="p-5 space-y-3 text-xs">
          <div className="rounded-lg bg-slate-50 border border-slate-200 px-3 py-2">
            <div className="font-semibold">{s.action}</div>
            <div className="font-mono text-slate-600">{s.docNo}</div>
          </div>
          {s.message && <div role="alert" className={`rounded-lg border px-3 py-2 ${s.error ? "border-amber-300 bg-amber-50 text-amber-900" : "border-emerald-200 bg-emerald-50 text-emerald-800"}`}>{s.message}</div>}
          {isCode ? (
            <>
              <label className="block">
                <span className="font-semibold">Kode 6 angka dari owner</span>
                <input
                  key={s.approvalId} autoFocus inputMode="numeric" autoComplete="one-time-code" value={code}
                  onChange={(e) => setCode(readCode(e.target.value))}
                  className="mt-1 w-full h-12 text-center text-2xl font-mono tracking-[0.5em] border border-slate-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-emerald-500"
                />
              </label>
              <div className="flex items-center justify-between text-slate-500">
                <span>{left > 0 ? `Berlaku ${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")} lagi` : "Kode sudah lewat waktu"}</span>
                <button type="button" disabled={s.busy} onClick={() => submitReason(s.reason)} className="font-semibold text-sky-700 hover:underline disabled:opacity-50">Minta kode baru</button>
              </div>
            </>
          ) : (
            <label className="block">
              <span className="font-semibold">Alasan (dibaca owner)</span>
              <textarea autoFocus rows={3} maxLength={200} value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Contoh: salah input jumlah barang"
                className="mt-1 w-full border border-slate-300 rounded-lg px-3 py-2 focus:outline-none focus:ring-2 focus:ring-emerald-500" />
            </label>
          )}
        </div>
        <div className="px-5 py-3 border-t border-slate-200 flex justify-end gap-2">
          <button type="button" onClick={cancelApproval} disabled={s.busy} className={`${btn} border border-slate-300 hover:bg-slate-50`}>Batal</button>
          <button type="submit" disabled={s.busy || (isCode ? code.length !== 6 || left === 0 : reason.trim().length < 5)} className={`${btn} bg-emerald-600 hover:bg-emerald-700 text-white`}>
            {isCode ? "Jalankan" : "Minta Kode"}
          </button>
        </div>
      </form>
    </div>
  );
}
