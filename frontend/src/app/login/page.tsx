"use client";

import React, { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { Pill, Lock, User, AlertCircle, ShieldCheck, Smartphone, KeyRound, Copy, Printer, ArrowLeft, CheckCircle2 } from "lucide-react";
import { api } from "@/lib/api";
import { useAuthStore } from "@/lib/auth-store";
import LoginHero, { LoginBackground } from "./LoginHero";

type Step = "password" | "code" | "setup" | "backup";

export default function LoginPage() {
  const router = useRouter();
  const { setAuth } = useAuthStore();
  const [step, setStep] = useState<Step>("password");
  const [mounted, setMounted] = useState(false);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  // Langkah authenticator
  const [mfaToken, setMfaToken] = useState("");
  const [fullName, setFullName] = useState("");
  const [code, setCode] = useState("");
  const [useBackup, setUseBackup] = useState(false);
  const [setup, setSetup] = useState<{ secret: string; otpauth_url: string; account: string; qr: string } | null>(null);
  const [qr, setQr] = useState("");
  const [backupCodes, setBackupCodes] = useState<string[]>([]);
  const [savedAck, setSavedAck] = useState(false);
  const pending = useRef<{ token: string; user: any } | null>(null);
  const codeRef = useRef<HTMLInputElement>(null);

  // Keluar otomatis karena tidak aktif: tampilkan alasannya sekali
  useEffect(() => {
    setMounted(true);
    const r = sessionStorage.getItem("logout_reason");
    if (r) {
      sessionStorage.removeItem("logout_reason");
      setError(r);
    }
  }, []);

  useEffect(() => {
    if (step === "code" || step === "setup") setTimeout(() => codeRef.current?.focus(), 50);
  }, [step, useBackup, setup]);

  const errMsg = (err: any) => err?.response?.data?.message || "Koneksi ke server gagal. Pastikan backend aktif.";

  const finish = (token: string, user: any) => {
    setAuth(token, user);
    router.push("/dashboard");
  };

  const restart = (msg?: string) => {
    setStep("password");
    setMfaToken("");
    setCode("");
    setSetup(null);
    setQr("");
    setUseBackup(false);
    setPassword("");
    setInfo(null);
    if (msg) setError(msg);
  };

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const res = await api.post("/auth/login", { username, password });
      const d = res.data?.data || {};
      if (!res.data?.success) {
        setError(res.data?.message || "Login gagal");
      } else if (d.mfa_required) {
        setMfaToken(d.mfa_token);
        setFullName(d.full_name || "");
        setCode("");
        setStep("code");
      } else if (d.mfa_setup_required) {
        setMfaToken(d.mfa_token);
        setFullName(d.full_name || "");
        await startSetup(d.mfa_token);
      } else {
        finish(d.token, d.user);
      }
    } catch (err: any) {
      setError(errMsg(err));
    } finally {
      setLoading(false);
    }
  };

  const startSetup = async (tok: string) => {
    const res = await api.post("/auth/2fa/setup", { mfa_token: tok });
    const s = res.data.data;
    setSetup(s);
    setQr(s.qr || "");
    setCode("");
    setStep("setup");
  };

  const handleVerify = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const res = await api.post("/auth/2fa/verify", { mfa_token: mfaToken, code });
      const d = res.data.data;
      if (d.backup_codes_left !== undefined) {
        // Login memakai kode cadangan: ingatkan sisa kode
        sessionStorage.setItem(
          "security_notice",
          `Anda login memakai kode cadangan. Sisa ${d.backup_codes_left} kode. Bila HP authenticator hilang, minta Superadmin reset authenticator Anda.`
        );
      }
      finish(d.token, d.user);
    } catch (err: any) {
      const status = err?.response?.status;
      const m = errMsg(err);
      if (status === 401 && /Waktu verifikasi habis|tidak aktif/.test(m)) restart(m);
      else if (status === 429) restart(m);
      else setError(m);
      setCode("");
    } finally {
      setLoading(false);
    }
  };

  const handleEnable = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const res = await api.post("/auth/2fa/enable", { mfa_token: mfaToken, code });
      const d = res.data.data;
      pending.current = { token: d.token, user: d.user };
      setBackupCodes(d.backup_codes || []);
      setSavedAck(false);
      setStep("backup");
    } catch (err: any) {
      const status = err?.response?.status;
      const m = errMsg(err);
      if ((status === 401 && /Waktu verifikasi habis|tidak aktif/.test(m)) || status === 429) restart(m);
      else setError(m);
      setCode("");
    } finally {
      setLoading(false);
    }
  };

  const printBackup = () => {
    const w = window.open("", "_blank", "width=480,height=640");
    if (!w) return;
    w.document.write(`<html><head><title>Kode Cadangan</title><style>body{font-family:Segoe UI,Arial;padding:24px}h2{margin:0 0 4px}
      .c{display:grid;grid-template-columns:1fr 1fr;gap:8px 24px;margin:16px 0;font:600 16px Consolas,monospace}p{font-size:12px;color:#444}</style></head><body>
      <h2>Kode Cadangan Login</h2><p>${fullName} (${username}) • dibuat ${new Date().toLocaleString("id-ID")}</p>
      <div class="c">${backupCodes.map((c) => `<div>☐ ${c}</div>`).join("")}</div>
      <p>Setiap kode hanya bisa dipakai sekali, sebagai pengganti kode authenticator bila HP hilang atau rusak. Simpan di tempat aman, jangan difoto atau dibagikan.</p>
      <script>window.onload=()=>{window.print()}</script></body></html>`);
    w.document.close();
  };

  const inputCls =
    "w-full pl-9 pr-3 py-2.5 text-sm bg-slate-50 border border-slate-200 rounded-xl focus:outline-none focus:ring-2 focus:ring-emerald-500 transition";
  const btnCls =
    "w-full py-2.5 px-4 bg-gradient-to-r from-emerald-600 to-teal-600 hover:from-emerald-700 hover:to-teal-700 text-white font-semibold rounded-xl text-sm transition shadow-md shadow-emerald-600/20 disabled:opacity-50 cursor-pointer flex items-center justify-center gap-2";
  const spinner = (label: string) => (
    <>
      <span className="w-4 h-4 border-2 border-white border-t-transparent rounded-full animate-spin" />
      <span>{label}</span>
    </>
  );

  // Kode authenticator 6 digit lengkap -> langsung kirim tanpa klik tombol
  useEffect(() => {
    if (loading || code.length !== 6 || !/^\d{6}$/.test(code)) return;
    if (step === "setup" || (step === "code" && !useBackup)) codeRef.current?.form?.requestSubmit();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [code]);

  // Setelah gagal, kembalikan fokus ke kolom kode
  useEffect(() => {
    if (!loading && (step === "code" || step === "setup")) setTimeout(() => codeRef.current?.focus(), 30);
  }, [loading, step]);

  const codeInput = (placeholder: string, isBackup: boolean) => (
    <div className="relative">
      <KeyRound className="w-4 h-4 absolute left-3 top-3 text-slate-400" />
      <input
        ref={codeRef}
        type="text"
        required
        inputMode={isBackup ? "text" : "numeric"}
        autoComplete="one-time-code"
        maxLength={isBackup ? 12 : 6}
        disabled={loading}
        value={code}
        onChange={(e) => setCode(isBackup ? e.target.value.toUpperCase() : e.target.value.replace(/\D/g, ""))}
        placeholder={placeholder}
        className={`${inputCls} tracking-[0.3em] font-mono text-base text-center disabled:opacity-60 disabled:cursor-wait`}
      />
      {loading && (
        <span className="absolute right-3 top-3 w-4 h-4 border-2 border-emerald-600 border-t-transparent rounded-full animate-spin" />
      )}
    </div>
  );

  return (
    <div className="min-h-screen flex bg-gradient-to-br from-emerald-950 via-emerald-800 to-teal-600" suppressHydrationWarning>
      <LoginBackground />
      <LoginHero />
      <main className="relative flex w-full items-center justify-center p-4 sm:p-8 lg:w-auto lg:shrink-0 lg:pr-16 xl:pr-24">
      {mounted && (
      <div
        className={`w-full ${step === "setup" || step === "backup" ? "max-w-md lg:w-[448px]" : "max-w-sm lg:w-[384px]"} rounded-3xl border-t-4 border-emerald-500 bg-white p-8 shadow-2xl shadow-emerald-950/40`}
        suppressHydrationWarning
      >
        <div className="flex flex-col items-center text-center mb-6">
          <div className="w-16 h-16 bg-gradient-to-br from-emerald-500 to-teal-600 ring-8 ring-emerald-50 rounded-2xl flex items-center justify-center text-white shadow-lg shadow-emerald-500/30 mb-4">
            {step === "password" ? <Pill className="w-8 h-8" /> : <ShieldCheck className="w-8 h-8" />}
          </div>
          <h1 className="text-2xl font-black text-slate-800 tracking-tight">
            {step === "password" ? "FARMASI ERP" : step === "code" ? "Verifikasi Login" : step === "setup" ? "Pasang Authenticator" : "Simpan Kode Cadangan"}
          </h1>
          <p className="text-xs text-slate-500 mt-1">
            {step === "password" ? "Sistem Terpadu POS, Inventori & Akuntansi" : fullName ? `${fullName} • ${username}` : username}
          </p>
        </div>

        {error && (
          <div className="mb-4 p-3 bg-red-50 border border-red-200 text-red-700 text-xs rounded-xl flex items-center gap-2">
            <AlertCircle className="w-4 h-4 shrink-0 text-red-500" />
            <span>{error}</span>
          </div>
        )}
        {info && <div className="mb-4 p-3 bg-sky-50 border border-sky-200 text-sky-800 text-xs rounded-xl">{info}</div>}

        {step === "password" && (
          <form onSubmit={handleLogin} className="space-y-4" suppressHydrationWarning>
            <div>
              <label className="block text-xs font-semibold text-slate-700 mb-1">Username / Email</label>
              <div className="relative">
                <User className="w-4 h-4 absolute left-3 top-3 text-slate-400" />
                <input
                  type="text"
                  required
                  autoComplete="username"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  placeholder="admin"
                  className={inputCls}
                  suppressHydrationWarning
                />
              </div>
            </div>
            <div>
              <label className="block text-xs font-semibold text-slate-700 mb-1">Kata Sandi</label>
              <div className="relative">
                <Lock className="w-4 h-4 absolute left-3 top-3 text-slate-400" />
                <input
                  type="password"
                  required
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="••••••••"
                  className={inputCls}
                  suppressHydrationWarning
                />
              </div>
            </div>
            <button type="submit" disabled={loading} className={btnCls}>
              {loading ? spinner("Memverifikasi...") : "Masuk ke Sistem"}
            </button>
          </form>
        )}

        {step === "code" && (
          <form onSubmit={handleVerify} className="space-y-4">
            {!useBackup ? (
              <>
                <div className="flex gap-3 items-start p-3 rounded-xl bg-slate-50 border border-slate-200 text-xs text-slate-600">
                  <Smartphone className="w-5 h-5 text-emerald-600 shrink-0" />
                  <span>Buka aplikasi authenticator di HP Anda (Google Authenticator / Microsoft Authenticator), lalu masukkan kode 6 angka untuk <b>Farmasi ERP</b>.</span>
                </div>
                {codeInput("000000", false)}
              </>
            ) : (
              <>
                <div className="p-3 rounded-xl bg-amber-50 border border-amber-200 text-xs text-amber-800">
                  Masukkan salah satu <b>kode cadangan</b> (format XXXX-XXXX) yang Anda simpan saat memasang authenticator. Setiap kode hanya bisa dipakai sekali.
                </div>
                {codeInput("XXXX-XXXX", true)}
              </>
            )}
            {useBackup ? (
              <button type="submit" disabled={loading || code.replace(/[^A-Z0-9]/g, "").length < 8} className={btnCls}>
                {loading ? spinner("Memeriksa kode...") : "Verifikasi"}
              </button>
            ) : (
              <p className="h-5 text-center text-sm text-slate-500 flex items-center justify-center gap-2">
              {loading ? (<><span className="w-4 h-4 border-2 border-emerald-600 border-t-transparent rounded-full animate-spin" />Memeriksa kode...</>) : "Kode diperiksa otomatis setelah 6 angka terisi"}
            </p>
            )}
            <div className="flex items-center justify-between text-xs">
              <button type="button" onClick={() => restart()} className="text-slate-500 hover:text-slate-700 flex items-center gap-1">
                <ArrowLeft className="w-3.5 h-3.5" /> Kembali
              </button>
              <button
                type="button"
                onClick={() => {
                  setUseBackup(!useBackup);
                  setCode("");
                  setError(null);
                }}
                className="text-emerald-700 hover:underline font-semibold"
              >
                {useBackup ? "Pakai kode authenticator" : "HP hilang? Pakai kode cadangan"}
              </button>
            </div>
            {useBackup && (
              <p className="text-[11px] text-slate-500 text-center">Tidak punya kode cadangan? Minta Superadmin melakukan <b>Reset Authenticator</b> untuk akun Anda.</p>
            )}
          </form>
        )}

        {step === "setup" && setup && (
          <form onSubmit={handleEnable} className="space-y-4">
            <div className="p-3 rounded-xl bg-emerald-50 border border-emerald-200 text-xs text-emerald-900">
              Demi keamanan, setiap akun ERP wajib memakai <b>aplikasi authenticator</b>. Cukup dipasang sekali.
            </div>
            <ol className="text-xs text-slate-700 space-y-1.5 list-decimal pl-4">
              <li>
                Pasang <b>Google Authenticator</b> atau <b>Microsoft Authenticator</b> dari Play Store / App Store (gratis).
              </li>
              <li>
                Di aplikasi, tekan <b>+</b> lalu <b>Pindai kode QR</b>, arahkan ke gambar di bawah.
              </li>
              <li>Masukkan kode 6 angka yang muncul di aplikasi.</li>
            </ol>
            <div className="flex flex-col items-center gap-2">
              {qr && <img src={qr} alt="QR authenticator" className="w-48 h-48 border border-slate-200 rounded-xl p-1 bg-white" />}
              <details className="text-[11px] text-slate-500 w-full">
                <summary className="cursor-pointer text-center">Tidak bisa memindai? Masukkan kunci manual</summary>
                <div className="mt-2 p-2 bg-slate-50 rounded-lg border border-slate-200 text-center">
                  <div>Akun: {setup.account}</div>
                  <div className="font-mono text-xs text-slate-800 break-all mt-1 select-all">{setup.secret.replace(/(.{4})/g, "$1 ").trim()}</div>
                  <div className="mt-1">Jenis: berbasis waktu</div>
                </div>
              </details>
              <p className="text-[11px] text-slate-500 text-center">Tips: pindai QR yang sama di HP kedua (mis. HP kantor) sebagai cadangan.</p>
            </div>
            {codeInput("000000", false)}
<p className="h-5 text-center text-sm text-slate-500 flex items-center justify-center gap-2">
              {loading ? (<><span className="w-4 h-4 border-2 border-emerald-600 border-t-transparent rounded-full animate-spin" />Mengaktifkan...</>) : "Kode diperiksa otomatis setelah 6 angka terisi"}
            </p>
            <button type="button" onClick={() => restart()} className="w-full text-xs text-slate-500 hover:text-slate-700 flex items-center justify-center gap-1">
              <ArrowLeft className="w-3.5 h-3.5" /> Batal
            </button>
          </form>
        )}

        {step === "backup" && (
          <div className="space-y-4">
            <div className="flex gap-2 items-start p-3 rounded-xl bg-emerald-50 border border-emerald-200 text-xs text-emerald-900">
              <CheckCircle2 className="w-4 h-4 shrink-0 mt-0.5" />
              <span>Authenticator aktif. Simpan 10 kode cadangan di bawah ini: dipakai untuk login bila HP authenticator hilang atau rusak. Kode ini <b>hanya ditampilkan sekali</b>.</span>
            </div>
            <div className="grid grid-cols-2 gap-2 p-3 bg-slate-50 rounded-xl border border-slate-200 font-mono text-sm font-semibold text-slate-800 text-center">
              {backupCodes.map((c) => (
                <div key={c} className="py-1 bg-white rounded border border-slate-200">
                  {c}
                </div>
              ))}
            </div>
            <div className="flex gap-2">
              <button
                type="button"
                onClick={() => navigator.clipboard?.writeText(backupCodes.join("\n")).then(() => setInfo("Kode cadangan disalin."))}
                className="flex-1 py-2 text-xs font-semibold rounded-xl border border-slate-300 hover:bg-slate-50 flex items-center justify-center gap-1.5"
              >
                <Copy className="w-3.5 h-3.5" /> Salin
              </button>
              <button
                type="button"
                onClick={printBackup}
                className="flex-1 py-2 text-xs font-semibold rounded-xl border border-slate-300 hover:bg-slate-50 flex items-center justify-center gap-1.5"
              >
                <Printer className="w-3.5 h-3.5" /> Cetak
              </button>
            </div>
            <label className="flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
              <input type="checkbox" checked={savedAck} onChange={(e) => setSavedAck(e.target.checked)} className="w-4 h-4 accent-emerald-600" />
              Saya sudah menyimpan kode cadangan di tempat aman
            </label>
            <button
              type="button"
              disabled={!savedAck}
              onClick={() => pending.current && finish(pending.current.token, pending.current.user)}
              className={btnCls}
            >
              Lanjut ke Dashboard
            </button>
          </div>
        )}

        <p className="text-center text-[11px] text-slate-400 mt-6 pt-4 border-t border-slate-100">ApotekPro &bull; PT Berkat Jaya</p>
      </div>
      )}
      </main>
    </div>
  );
}
