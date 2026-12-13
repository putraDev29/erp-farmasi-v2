"use client";

// Keamanan Akun (menu pengguna di header): status authenticator dan buat ulang kode cadangan.
// SecurityNotice: pesan sekali setelah login memakai kode cadangan.

import React, { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { ShieldCheck, X, KeyRound, Copy, Printer, AlertTriangle } from "lucide-react";
import { api } from "@/lib/api";
import { useAuthStore } from "@/lib/auth-store";

export function AccountSecurityModal({ open, onClose }: { open: boolean; onClose: () => void }) {
  const user = useAuthStore((s) => s.user);
  const [status, setStatus] = useState<{ enabled: boolean; enabled_at?: string; backup_codes_left: number } | null>(null);
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[]>([]);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    setCode("");
    setCodes([]);
    setErr("");
    api.get("/auth/2fa/status").then((r) => setStatus(r.data.data)).catch(() => setStatus(null));
  }, [open]);

  if (!open || typeof document === "undefined") return null;

  const regenerate = async () => {
    setBusy(true);
    setErr("");
    try {
      const r = await api.post("/auth/2fa/backup-codes", { code });
      setCodes(r.data.data.backup_codes || []);
      setCode("");
      setStatus((s) => (s ? { ...s, backup_codes_left: 10 } : s));
    } catch (e: any) {
      setErr(e?.response?.data?.message || "Gagal");
    } finally {
      setBusy(false);
    }
  };

  const print = () => {
    const w = window.open("", "_blank", "width=480,height=640");
    if (!w) return;
    w.document.write(`<html><head><title>Kode Cadangan</title><style>body{font-family:Segoe UI,Arial;padding:24px}.c{display:grid;grid-template-columns:1fr 1fr;gap:8px 24px;margin:16px 0;font:600 16px Consolas,monospace}p{font-size:12px;color:#444}</style></head><body>
      <h2>Kode Cadangan Login</h2><p>${user?.full_name || ""} (${user?.username || ""}) • dibuat ${new Date().toLocaleString("id-ID")}</p>
      <div class="c">${codes.map((c) => `<div>☐ ${c}</div>`).join("")}</div>
      <p>Setiap kode hanya bisa dipakai sekali, sebagai pengganti kode authenticator bila HP hilang atau rusak. Kode lama sudah tidak berlaku.</p>
      <script>window.onload=()=>{window.print()}</script></body></html>`);
    w.document.close();
  };

  return createPortal(
    <div className="fixed inset-0 z-[120] bg-black/40 flex items-center justify-center p-4" onClick={onClose}>
      <div className="bg-white rounded-2xl shadow-2xl w-full max-w-md p-5 text-sm" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between mb-3">
          <div className="font-bold flex items-center gap-2">
            <ShieldCheck className="w-5 h-5 text-emerald-600" /> Keamanan Akun
          </div>
          <button onClick={onClose} className="p-1 rounded hover:bg-slate-100">
            <X className="w-4 h-4" />
          </button>
        </div>
        {!status ? (
          <div className="text-xs text-slate-500">Memuat...</div>
        ) : !status.enabled ? (
          <div className="text-xs text-slate-600">Authenticator belum aktif untuk akun ini.</div>
        ) : (
          <div className="space-y-3 text-xs">
            <div className="p-3 rounded-xl bg-emerald-50 border border-emerald-200 text-emerald-900">
              Authenticator aktif sejak {status.enabled_at ? new Date(status.enabled_at).toLocaleDateString("id-ID") : "-"}.
              <div className={`mt-1 ${status.backup_codes_left <= 2 ? "text-amber-700 font-semibold" : ""}`}>Sisa kode cadangan: {status.backup_codes_left} dari 10</div>
            </div>
            {codes.length > 0 ? (
              <>
                <div className="text-slate-700">Kode cadangan baru (hanya ditampilkan sekali, kode lama sudah tidak berlaku):</div>
                <div className="grid grid-cols-2 gap-2 p-3 bg-slate-50 rounded-xl border border-slate-200 font-mono text-sm font-semibold text-center">
                  {codes.map((c) => (
                    <div key={c} className="py-1 bg-white rounded border border-slate-200">
                      {c}
                    </div>
                  ))}
                </div>
                <div className="flex gap-2">
                  <button onClick={() => navigator.clipboard?.writeText(codes.join("\n"))} className="flex-1 py-2 font-semibold rounded-xl border border-slate-300 hover:bg-slate-50 flex items-center justify-center gap-1.5">
                    <Copy className="w-3.5 h-3.5" /> Salin
                  </button>
                  <button onClick={print} className="flex-1 py-2 font-semibold rounded-xl border border-slate-300 hover:bg-slate-50 flex items-center justify-center gap-1.5">
                    <Printer className="w-3.5 h-3.5" /> Cetak
                  </button>
                </div>
              </>
            ) : (
              <>
                <div className="text-slate-600">
                  Buat ulang 10 kode cadangan (mis. kode lama hilang atau hampir habis). Masukkan kode 6 angka dari aplikasi authenticator untuk konfirmasi.
                </div>
                <div className="flex gap-2">
                  <div className="relative flex-1">
                    <KeyRound className="w-4 h-4 absolute left-2.5 top-2.5 text-slate-400" />
                    <input
                      value={code}
                      onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))}
                      maxLength={6}
                      inputMode="numeric"
                      placeholder="000000"
                      className="w-full pl-8 pr-2 py-2 border border-slate-300 rounded-xl font-mono tracking-[0.3em] text-center"
                    />
                  </div>
                  <button disabled={busy || code.length !== 6} onClick={regenerate} className="px-3 py-2 rounded-xl bg-emerald-600 text-white font-semibold disabled:opacity-50">
                    Buat ulang
                  </button>
                </div>
              </>
            )}
            {err && <div className="p-2 rounded-lg bg-rose-50 border border-rose-200 text-rose-700">{err}</div>}
            <div className="text-[11px] text-slate-500">HP authenticator hilang dan kode cadangan juga tidak ada? Minta Superadmin melakukan Reset Authenticator.</div>
          </div>
        )}
      </div>
    </div>,
    document.body
  );
}

export function SecurityNotice() {
  const [text, setText] = useState("");
  useEffect(() => {
    const t = sessionStorage.getItem("security_notice");
    if (t) {
      sessionStorage.removeItem("security_notice");
      setText(t);
    }
  }, []);
  if (!text || typeof document === "undefined") return null;
  return createPortal(
    <div className="fixed top-16 left-1/2 -translate-x-1/2 z-[110] max-w-lg w-[calc(100vw-2rem)] p-3 rounded-xl border border-amber-300 bg-amber-50 shadow-xl text-xs text-amber-900 flex gap-2">
      <AlertTriangle className="w-4 h-4 shrink-0 text-amber-600 mt-0.5" />
      <span className="flex-1">{text}</span>
      <button onClick={() => setText("")} className="p-0.5 rounded hover:bg-amber-100">
        <X className="w-3.5 h-3.5" />
      </button>
    </div>,
    document.body
  );
}
