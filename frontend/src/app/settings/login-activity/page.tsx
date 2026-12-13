"use client";

import React, { useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ShieldCheck, LogIn, AlertTriangle, Lock, Users, RefreshCw, Search, LogOut, KeyRound, Bell, ChevronLeft, ChevronRight, Loader2 } from "lucide-react";
import { api } from "@/lib/api";
import { useAuthStore } from "@/lib/auth-store";

type Tab = "history" | "sessions" | "users" | "settings";

const ACTION_LABEL: Record<string, { label: string; cls: string }> = {
  LOGIN: { label: "Berhasil", cls: "bg-emerald-50 text-emerald-700 border-emerald-200" },
  LOGIN_GAGAL: { label: "Salah password", cls: "bg-rose-50 text-rose-700 border-rose-200" },
  OTP_GAGAL: { label: "Kode salah", cls: "bg-rose-50 text-rose-700 border-rose-200" },
  LOGIN_TERKUNCI: { label: "Terkunci", cls: "bg-rose-100 text-rose-800 border-rose-300" },
  LOGIN_DITOLAK: { label: "Ditolak", cls: "bg-amber-50 text-amber-800 border-amber-200" },
  LOGOUT: { label: "Keluar", cls: "bg-slate-50 text-slate-600 border-slate-200" },
  SESI_DICABUT: { label: "Dipaksa keluar", cls: "bg-amber-50 text-amber-800 border-amber-200" },
  AKTIF_2FA: { label: "Pasang authenticator", cls: "bg-sky-50 text-sky-700 border-sky-200" },
  RESET_2FA: { label: "Reset authenticator", cls: "bg-violet-50 text-violet-700 border-violet-200" },
  KODE_CADANGAN_BARU: { label: "Kode cadangan baru", cls: "bg-sky-50 text-sky-700 border-sky-200" },
};

const METHOD_LABEL: Record<string, string> = {
  password: "Password",
  authenticator: "Password + Authenticator",
  kode_cadangan: "Password + Kode cadangan",
  daftar: "Pendaftaran",
};

const fmt = (s?: string | null) =>
  s ? new Date(s).toLocaleString("id-ID", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", second: "2-digit" }) : "-";

const ago = (s?: string | null) => {
  if (!s) return "-";
  const m = Math.round((Date.now() - new Date(s).getTime()) / 60000);
  if (m < 1) return "baru saja";
  if (m < 60) return `${m} menit lalu`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h} jam lalu`;
  return `${Math.round(h / 24)} hari lalu`;
};

const today = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
};
const daysAgo = (n: number) => {
  const d = new Date(Date.now() - n * 86400000);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
};

export default function LoginActivityPage() {
  const user = useAuthStore((s) => s.user);
  const isSuper = (user?.roles || []).some((r: any) => String(typeof r === "string" ? r : r?.name) === "SuperAdmin");
  const [tab, setTab] = useState<Tab>("history");
  const qc = useQueryClient();
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  // Riwayat
  const [from, setFrom] = useState(daysAgo(6));
  const [to, setTo] = useState(today());
  const [result, setResult] = useState("");
  const [kw, setKw] = useState("");
  const [page, setPage] = useState(1);
  const limit = 50;

  const history = useQuery({
    queryKey: ["login-activity", from, to, result, kw, page],
    enabled: isSuper && tab === "history",
    queryFn: async () => {
      const p = new URLSearchParams({ from, to, page: String(page), limit: String(limit) });
      if (result) p.set("result", result);
      if (kw.trim()) p.set("q", kw.trim());
      return (await api.get(`/security/login-activity?${p}`)).data.data;
    },
    refetchInterval: 30000,
  });
  const sessions = useQuery({
    queryKey: ["login-sessions"],
    enabled: isSuper && tab === "sessions",
    queryFn: async () => (await api.get("/security/sessions")).data.data,
    refetchInterval: 30000,
  });
  const users = useQuery({
    queryKey: ["login-users-2fa"],
    enabled: isSuper && tab === "users",
    queryFn: async () => (await api.get("/security/users")).data.data,
  });
  const settings = useQuery({
    queryKey: ["login-security-settings"],
    enabled: isSuper,
    queryFn: async () => (await api.get("/security/settings")).data.data,
  });

  const act = async (fn: () => Promise<any>, keys: string[]) => {
    setMsg(null);
    try {
      const r = await fn();
      setMsg({ ok: true, text: r?.data?.message || "Berhasil" });
      keys.forEach((k) => qc.invalidateQueries({ queryKey: [k] }));
    } catch (e: any) {
      setMsg({ ok: false, text: e?.response?.data?.message || "Gagal" });
    }
  };

  const summary = history.data?.summary;
  const totalPages = Math.max(1, Math.ceil((history.data?.total || 0) / limit));
  const notSetUp = useMemo(() => (users.data || []).filter((u: any) => u.is_active && !u.totp_enabled && !/^PELANGGAN$/i.test(u.roles)).length, [users.data]);

  if (!isSuper) {
    return (
      <div className="p-6">
        <div className="max-w-lg mx-auto mt-10 p-5 rounded-xl border border-amber-200 bg-amber-50 text-sm text-amber-800 flex gap-2">
          <Lock className="w-5 h-5 shrink-0" /> Menu Aktivitas Login hanya untuk Superadmin.
        </div>
      </div>
    );
  }

  const tabBtn = (id: Tab, label: string, Icon: any) => (
    <button
      onClick={() => {
        setTab(id);
        setMsg(null);
      }}
      className={`px-3 py-2 text-xs font-semibold border-b-2 flex items-center gap-1.5 ${tab === id ? "border-emerald-600 text-emerald-700" : "border-transparent text-slate-500 hover:text-slate-700"}`}
    >
      <Icon className="w-3.5 h-3.5" /> {label}
    </button>
  );

  return (
    <div className="p-4 md:p-6 space-y-4 text-slate-800">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-lg font-bold flex items-center gap-2">
            <ShieldCheck className="w-5 h-5 text-emerald-600" /> Aktivitas Login
          </h1>
          <p className="text-xs text-slate-500">Pantau siapa yang login, sesi yang sedang aktif, dan status authenticator setiap pengguna.</p>
        </div>
      </div>

      {summary && (
        <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
          {[
            { label: "Login berhasil (24 jam)", v: summary.ok_24h, Icon: LogIn, c: "text-emerald-600" },
            { label: "Gagal (24 jam)", v: summary.failed_24h, Icon: AlertTriangle, c: summary.failed_24h > 0 ? "text-amber-600" : "text-slate-400" },
            { label: "Akun terkunci (24 jam)", v: summary.locked_24h, Icon: Lock, c: summary.locked_24h > 0 ? "text-rose-600" : "text-slate-400" },
            { label: "Sesi aktif", v: summary.active_sessions, Icon: Users, c: "text-sky-600" },
          ].map((k) => (
            <div key={k.label} className="rounded-xl border border-slate-200 bg-white p-3 flex items-center gap-3">
              <k.Icon className={`w-6 h-6 ${k.c}`} />
              <div>
                <div className="text-xl font-bold leading-none">{k.v}</div>
                <div className="text-[11px] text-slate-500 mt-1">{k.label}</div>
              </div>
            </div>
          ))}
        </div>
      )}

      <div className="bg-white rounded-xl border border-slate-200">
        <div className="flex flex-wrap border-b border-slate-200 px-2">
          {tabBtn("history", "Riwayat Login", LogIn)}
          {tabBtn("sessions", "Sesi Aktif", Users)}
          {tabBtn("users", "Authenticator Pengguna", KeyRound)}
          {tabBtn("settings", "Notifikasi", Bell)}
        </div>

        {msg && <div className={`mx-3 mt-3 p-2.5 rounded-lg text-xs border ${msg.ok ? "bg-emerald-50 border-emerald-200 text-emerald-800" : "bg-rose-50 border-rose-200 text-rose-800"}`}>{msg.text}</div>}

        {tab === "history" && (
          <div className="p-3 space-y-3">
            <div className="flex flex-wrap items-end gap-2 text-xs">
              <label className="flex flex-col gap-1">
                <span className="text-slate-500">Dari</span>
                <input type="date" value={from} onChange={(e) => { setFrom(e.target.value); setPage(1); }} className="border border-slate-300 rounded-lg px-2 py-1.5" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="text-slate-500">Sampai</span>
                <input type="date" value={to} onChange={(e) => { setTo(e.target.value); setPage(1); }} className="border border-slate-300 rounded-lg px-2 py-1.5" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="text-slate-500">Hasil</span>
                <select value={result} onChange={(e) => { setResult(e.target.value); setPage(1); }} className="border border-slate-300 rounded-lg px-2 py-1.5">
                  <option value="">Semua</option>
                  <option value="ok">Berhasil</option>
                  <option value="failed">Gagal / terkunci / ditolak</option>
                  <option value="logout">Keluar / dipaksa keluar</option>
                  <option value="security">Perubahan authenticator</option>
                </select>
              </label>
              <label className="flex flex-col gap-1 flex-1 min-w-[180px]">
                <span className="text-slate-500">Cari</span>
                <div className="relative">
                  <Search className="w-3.5 h-3.5 absolute left-2 top-2.5 text-slate-400" />
                  <input value={kw} onChange={(e) => { setKw(e.target.value); setPage(1); }} placeholder="Nama, username, IP..." className="w-full border border-slate-300 rounded-lg pl-7 pr-2 py-1.5" />
                </div>
              </label>
              <button onClick={() => history.refetch()} className="px-3 py-1.5 rounded-lg border border-slate-300 hover:bg-slate-50 flex items-center gap-1">
                <RefreshCw className={`w-3.5 h-3.5 ${history.isFetching ? "animate-spin" : ""}`} /> Muat ulang
              </button>
            </div>
            <div className="overflow-x-auto">
              <table className="w-full text-xs [&_td]:whitespace-nowrap">
                <thead>
                  <tr className="bg-slate-50 text-slate-600 text-left">
                    <th className="px-2 py-2">Waktu</th>
                    <th className="px-2 py-2">Pengguna</th>
                    <th className="px-2 py-2">Hasil</th>
                    <th className="px-2 py-2">Keterangan</th>
                    <th className="px-2 py-2">IP</th>
                    <th className="px-2 py-2">Perangkat</th>
                    <th className="px-2 py-2">Unit</th>
                  </tr>
                </thead>
                <tbody>
                  {history.isLoading && (
                    <tr>
                      <td colSpan={7} className="text-center py-8 text-slate-400"><Loader2 className="w-4 h-4 animate-spin inline" /> Memuat...</td>
                    </tr>
                  )}
                  {(history.data?.rows || []).map((r: any) => {
                    const a = ACTION_LABEL[r.action] || { label: r.action, cls: "bg-slate-50 text-slate-600 border-slate-200" };
                    return (
                      <tr key={r.id} className="border-t border-slate-100 hover:bg-slate-50">
                        <td className="px-2 py-1.5 text-slate-500">{fmt(r.created_at)}</td>
                        <td className="px-2 py-1.5">
                          <div className="font-semibold">{r.full_name || "-"}</div>
                          <div className="text-[10px] text-slate-400 font-mono">{r.username}</div>
                        </td>
                        <td className="px-2 py-1.5"><span className={`px-1.5 py-0.5 rounded border text-[10px] font-semibold ${a.cls}`}>{a.label}</span></td>
                        <td className="px-2 py-1.5 text-slate-600 !whitespace-normal min-w-[220px]">{r.description}</td>
                        <td className="px-2 py-1.5 font-mono">{r.ip_address}</td>
                        <td className="px-2 py-1.5" title={r.user_agent}>{r.device}</td>
                        <td className="px-2 py-1.5 text-slate-500">{r.company_name}</td>
                      </tr>
                    );
                  })}
                  {!history.isLoading && (history.data?.rows || []).length === 0 && (
                    <tr>
                      <td colSpan={7} className="text-center py-8 text-slate-400">Tidak ada aktivitas login pada periode ini</td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
            <div className="flex items-center justify-between text-xs text-slate-500">
              <span>{history.data?.total || 0} catatan</span>
              <div className="flex items-center gap-2">
                <button disabled={page <= 1} onClick={() => setPage(page - 1)} className="p-1 rounded border border-slate-300 disabled:opacity-40"><ChevronLeft className="w-3.5 h-3.5" /></button>
                <span>Hal. {page} / {totalPages}</span>
                <button disabled={page >= totalPages} onClick={() => setPage(page + 1)} className="p-1 rounded border border-slate-300 disabled:opacity-40"><ChevronRight className="w-3.5 h-3.5" /></button>
              </div>
            </div>
          </div>
        )}

        {tab === "sessions" && (
          <div className="p-3 overflow-x-auto">
            <table className="w-full text-xs [&_td]:whitespace-nowrap">
              <thead>
                <tr className="bg-slate-50 text-slate-600 text-left">
                  <th className="px-2 py-2">Pengguna</th>
                  <th className="px-2 py-2">Aplikasi</th>
                  <th className="px-2 py-2">Cara login</th>
                  <th className="px-2 py-2">IP</th>
                  <th className="px-2 py-2">Perangkat</th>
                  <th className="px-2 py-2">Login</th>
                  <th className="px-2 py-2">Terakhir aktif</th>
                  <th className="px-2 py-2"></th>
                </tr>
              </thead>
              <tbody>
                {(sessions.data?.rows || []).map((s: any) => {
                  const mine = s.id === sessions.data?.current_session_id;
                  return (
                    <tr key={s.id} className="border-t border-slate-100 hover:bg-slate-50">
                      <td className="px-2 py-1.5">
                        <div className="font-semibold">{s.full_name} {mine && <span className="text-[10px] text-emerald-700 font-normal">(sesi Anda)</span>}</div>
                        <div className="text-[10px] text-slate-400">{s.username} • {s.roles} • {s.company}</div>
                      </td>
                      <td className="px-2 py-1.5">{s.client === "mobile" ? "Aplikasi HP" : "Web ERP"}</td>
                      <td className="px-2 py-1.5">{METHOD_LABEL[s.method] || s.method}</td>
                      <td className="px-2 py-1.5 font-mono">{s.ip_address}</td>
                      <td className="px-2 py-1.5">{s.device}</td>
                      <td className="px-2 py-1.5 text-slate-500">{fmt(s.created_at)}</td>
                      <td className="px-2 py-1.5 text-slate-500">{ago(s.last_seen_at)}</td>
                      <td className="px-2 py-1.5 text-right">
                        {!mine && (
                          <button
                            onClick={() => confirm(`Paksa keluar ${s.full_name} dari ${s.device}?`) && act(() => api.post(`/security/sessions/${s.id}/revoke`), ["login-sessions", "login-activity"])}
                            className="px-2 py-1 rounded-lg border border-rose-300 text-rose-700 hover:bg-rose-50 font-semibold flex items-center gap-1 ml-auto"
                          >
                            <LogOut className="w-3 h-3" /> Paksa keluar
                          </button>
                        )}
                      </td>
                    </tr>
                  );
                })}
                {!sessions.isLoading && (sessions.data?.rows || []).length === 0 && (
                  <tr>
                    <td colSpan={8} className="text-center py-8 text-slate-400">Tidak ada sesi aktif</td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        )}

        {tab === "users" && (
          <div className="p-3 space-y-3">
            <div className="text-xs text-slate-600 bg-slate-50 border border-slate-200 rounded-lg p-2.5">
              Authenticator wajib untuk semua pengguna web ERP. Bila HP authenticator seseorang <b>hilang atau rusak</b> dan ia tidak punya kode cadangan, tekan
              <b> Reset Authenticator</b>: semua sesinya diakhiri dan saat login berikutnya ia memindai QR baru.
              {notSetUp > 0 && <span className="text-amber-700"> {notSetUp} pengguna aktif belum memasang authenticator (akan diminta saat login berikutnya).</span>}
            </div>
            <div className="overflow-x-auto">
              <table className="w-full text-xs [&_td]:whitespace-nowrap">
                <thead>
                  <tr className="bg-slate-50 text-slate-600 text-left">
                    <th className="px-2 py-2">Pengguna</th>
                    <th className="px-2 py-2">Peran</th>
                    <th className="px-2 py-2">Authenticator</th>
                    <th className="px-2 py-2 text-center">Kode cadangan</th>
                    <th className="px-2 py-2">Login terakhir</th>
                    <th className="px-2 py-2 text-center">Sesi aktif</th>
                    <th className="px-2 py-2"></th>
                  </tr>
                </thead>
                <tbody>
                  {(users.data || []).map((u: any) => {
                    const self = u.id === user?.id;
                    const locked = u.locked_until && new Date(u.locked_until) > new Date();
                    return (
                      <tr key={u.id} className={`border-t border-slate-100 hover:bg-slate-50 ${!u.is_active ? "opacity-50" : ""}`}>
                        <td className="px-2 py-1.5">
                          <div className="font-semibold">{u.full_name} {!u.is_active && <span className="text-[10px] font-normal">(nonaktif)</span>}</div>
                          <div className="text-[10px] text-slate-400">{u.username} • {u.company}</div>
                        </td>
                        <td className="px-2 py-1.5">{u.roles || "-"}</td>
                        <td className="px-2 py-1.5">
                          {u.totp_enabled ? (
                            <span className="px-1.5 py-0.5 rounded border text-[10px] font-semibold bg-emerald-50 text-emerald-700 border-emerald-200">Aktif sejak {new Date(u.totp_enabled_at).toLocaleDateString("id-ID")}</span>
                          ) : /^PELANGGAN$/i.test(u.roles) ? (
                            <span className="text-[10px] text-slate-400">Tidak wajib (pelanggan)</span>
                          ) : (
                            <span className="px-1.5 py-0.5 rounded border text-[10px] font-semibold bg-amber-50 text-amber-800 border-amber-200">Belum dipasang</span>
                          )}
                          {locked && <span className="ml-1 px-1.5 py-0.5 rounded border text-[10px] font-semibold bg-rose-50 text-rose-700 border-rose-200">Terkunci</span>}
                        </td>
                        <td className={`px-2 py-1.5 text-center ${u.totp_enabled && u.backup_codes_left <= 2 ? "text-amber-700 font-semibold" : ""}`}>{u.totp_enabled ? `${u.backup_codes_left} / 10` : "-"}</td>
                        <td className="px-2 py-1.5 text-slate-500">{u.last_login_at ? fmt(u.last_login_at) : "-"}</td>
                        <td className="px-2 py-1.5 text-center">{u.active_sessions}</td>
                        <td className="px-2 py-1.5">
                          {!self && (
                            <div className="flex gap-1.5 justify-end">
                              {u.active_sessions > 0 && (
                                <button
                                  onClick={() => confirm(`Akhiri semua sesi ${u.full_name}?`) && act(() => api.post(`/security/users/${u.id}/revoke-sessions`), ["login-users-2fa", "login-sessions"])}
                                  className="px-2 py-1 rounded-lg border border-slate-300 hover:bg-slate-100 font-semibold"
                                >
                                  Paksa keluar
                                </button>
                              )}
                              {u.totp_enabled && (
                                <button
                                  onClick={() =>
                                    confirm(`Reset authenticator ${u.full_name}?\n\nPakai ini bila HP authenticator-nya hilang/rusak. Semua sesinya diakhiri dan saat login berikutnya ia memindai QR baru.`) &&
                                    act(() => api.post(`/security/users/${u.id}/reset-2fa`), ["login-users-2fa", "login-sessions"])
                                  }
                                  className="px-2 py-1 rounded-lg border border-violet-300 text-violet-700 hover:bg-violet-50 font-semibold"
                                >
                                  Reset Authenticator
                                </button>
                              )}
                            </div>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </div>
        )}

        {tab === "settings" && (
          <div className="p-4 space-y-3 max-w-xl">
            <div className="text-sm font-semibold">Notifikasi login ke Superadmin</div>
            <p className="text-xs text-slate-500">Muncul sebagai pop-up dan di lonceng notifikasi web Superadmin, saat pengguna lain login.</p>
            {[
              { v: "ALL", t: "Semua login", d: "Setiap login berhasil, ditambah peringatan (salah password/kode, akun terkunci, perangkat baru, di luar jam 06.00–22.00, kode cadangan)." },
              { v: "SUSPICIOUS", t: "Hanya yang mencurigakan", d: "Hanya peringatan. Login biasa tetap tercatat di Riwayat Login." },
              { v: "OFF", t: "Matikan notifikasi", d: "Semua tetap tercatat di Riwayat Login." },
            ].map((o) => (
              <label key={o.v} className={`flex gap-3 p-3 rounded-xl border cursor-pointer ${settings.data?.notify_mode === o.v ? "border-emerald-400 bg-emerald-50" : "border-slate-200 hover:bg-slate-50"}`}>
                <input
                  type="radio"
                  name="notify"
                  checked={settings.data?.notify_mode === o.v}
                  onChange={() => act(() => api.put("/security/settings", { notify_mode: o.v }), ["login-security-settings"])}
                  className="mt-0.5 accent-emerald-600"
                />
                <div>
                  <div className="text-xs font-semibold">{o.t}</div>
                  <div className="text-[11px] text-slate-500">{o.d}</div>
                </div>
              </label>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
