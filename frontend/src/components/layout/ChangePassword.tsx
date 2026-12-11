"use client";

import React, { useState } from "react";
import { KeyRound, X } from "lucide-react";
import { api } from "@/lib/api";
import { useAuthStore } from "@/lib/auth-store";

/** Aturan sama dengan server (utils.ValidatePassword). */
export function passwordProblem(pw: string, username: string): string | null {
  if (pw.length < 8) return "Minimal 8 karakter";
  if (!/[A-Za-z]/.test(pw) || !/[0-9]/.test(pw)) return "Harus berisi huruf dan angka";
  if (username.length >= 3 && pw.toLowerCase().includes(username.toLowerCase())) return "Tidak boleh memuat username";
  return null;
}

/**
 * Form ganti password. forced = layar penuh saat login pertama / password lama lemah (tidak bisa ditutup).
 */
export function ChangePasswordForm({ forced, onClose }: { forced?: boolean; onClose?: () => void }) {
  const { user, token, setAuth, logout } = useAuthStore();
  const [oldPw, setOldPw] = useState("");
  const [newPw, setNewPw] = useState("");
  const [again, setAgain] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const problem = newPw ? passwordProblem(newPw, user?.username || "") : null;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (problem) return setError(problem);
    if (newPw !== again) return setError("Ulangi password baru tidak sama");
    setBusy(true);
    try {
      await api.post("/auth/change-password", { old_password: oldPw, new_password: newPw });
      if (user && token) setAuth(token, { ...user, must_change_password: false } as any);
      alert("Password berhasil diganti.");
      onClose?.();
    } catch (err: any) {
      setError(err.response?.data?.message || "Gagal mengganti password");
    } finally {
      setBusy(false);
    }
  };

  const input = "w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-emerald-500 focus:outline-none";
  return (
    <form onSubmit={submit} className="w-full max-w-sm rounded-xl bg-white p-5 shadow-2xl space-y-3">
      <div className="flex items-start justify-between">
        <div>
          <h2 className="flex items-center gap-2 text-lg font-bold text-slate-800">
            <KeyRound className="h-5 w-5 text-emerald-600" /> Ganti Password
          </h2>
          {forced && (
            <p className="mt-1 text-xs text-amber-700">
              Demi keamanan, password akun <b>{user?.username}</b> harus diganti sebelum memakai sistem.
            </p>
          )}
        </div>
        {!forced && (
          <button type="button" onClick={onClose} className="rounded p-1 text-slate-400 hover:bg-slate-100">
            <X className="h-5 w-5" />
          </button>
        )}
      </div>
      <input type="password" autoComplete="current-password" placeholder="Password lama" value={oldPw} onChange={(e) => setOldPw(e.target.value)} className={input} required />
      <input type="password" autoComplete="new-password" placeholder="Password baru" value={newPw} onChange={(e) => setNewPw(e.target.value)} className={input} required />
      <input type="password" autoComplete="new-password" placeholder="Ulangi password baru" value={again} onChange={(e) => setAgain(e.target.value)} className={input} required />
      <ul className="text-[11px] text-slate-500 list-disc pl-4">
        <li>Minimal 8 karakter, berisi huruf dan angka</li>
        <li>Tidak memuat username, bukan password umum (mis. admin123)</li>
      </ul>
      {(error || problem) && <div className="rounded bg-rose-50 px-3 py-2 text-xs font-semibold text-rose-700">{error || problem}</div>}
      <button type="submit" disabled={busy} className="w-full rounded-lg bg-emerald-600 py-2 font-bold text-white hover:bg-emerald-700 disabled:opacity-50">
        {busy ? "Menyimpan..." : "Simpan Password Baru"}
      </button>
      {forced && (
        <button type="button" onClick={logout} className="w-full text-xs text-slate-500 hover:underline">
          Keluar
        </button>
      )}
    </form>
  );
}
