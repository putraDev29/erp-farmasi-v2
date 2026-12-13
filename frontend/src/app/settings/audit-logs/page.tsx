"use client";

import React, { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { ChevronLeft, ChevronRight, Loader2, RefreshCw, X } from "lucide-react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";

/** Log Aktivitas: siapa menambah, mengubah, menghapus apa dan kapan. Ubah / hapus bisa dibuka rinciannya. */

const TABS = [
  ["", "Semua"],
  ["TRANSAKSI", "Transaksi"],
  ["MASTER", "Master"],
  ["AKUNTANSI", "Akuntansi"],
  ["IMPOR", "Impor"],
  ["SISTEM", "Sistem"],
  ["AUTO_PATCH", "Auto Patch"],
] as const;

const ACTS = [
  ["", "Semua aksi"],
  ["tambah", "Tambah"],
  ["ubah", "Ubah / Edit"],
  ["hapus", "Hapus / Batal"],
  ["proses", "Proses lain (setujui, kirim, dll)"],
  ["login", "Login / Logout"],
] as const;

interface LogRow {
  id: string; created_at: string; category: string; action: string; entity: string; doc_no: string; description: string; status: string;
  old_values?: string; new_values?: string; ip_address: string; computer_name: string;
  user?: { username: string; full_name: string; is_active: boolean; deleted_at?: string | null } | null;
}
interface LogUser { id: string; username: string; full_name: string; is_active: boolean; deleted: boolean }

const pad = (n: number) => String(n).padStart(2, "0");
const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
const dateTime = (s: string) => {
  const d = new Date(s);
  return isNaN(d.getTime()) ? "-" : `${ymd(d)} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
};

function actionTone(a: string): string {
  const u = a.toUpperCase();
  if (/DELETE|HAPUS|BATAL|CANCEL|TOLAK|REJECT/.test(u)) return "bg-rose-100 text-rose-800";
  if (/UPDATE|PUT|PATCH|EDIT/.test(u)) return "bg-amber-100 text-amber-800";
  if (/INSERT|POST|CREATE/.test(u)) return "bg-emerald-100 text-emerald-800";
  return "bg-slate-100 text-slate-700";
}
const ACTION_TEXT: Record<string, string> = { INSERT: "TAMBAH", POST: "TAMBAH", CREATE: "TAMBAH", UPDATE: "UBAH", PUT: "UBAH", PATCH: "UBAH", DELETE: "HAPUS" };

const parseObj = (s?: string): Record<string, unknown> | null => {
  try {
    const v = JSON.parse(s || "");
    return v && typeof v === "object" && !Array.isArray(v) ? v : null;
  } catch {
    return null;
  }
};
const showValue = (k: string, v: unknown): string => {
  if (v === null || v === undefined || v === "") return "(kosong)";
  if (typeof v === "boolean") return v ? "Ya" : "Tidak";
  if (typeof v === "number") return v.toLocaleString("id-ID");
  if (typeof v === "object") return JSON.stringify(v);
  if (/_(id|by)$/.test(k)) return `data ${String(v).slice(0, 8)}`;
  if (/^\d{4}-\d{2}-\d{2}T/.test(String(v))) return dateTime(String(v));
  return String(v);
};

export default function LogAktivitasPage() {
  const router = useRouter();
  const [category, setCategory] = useState("");
  const [userId, setUserId] = useState("");
  const [act, setAct] = useState("");
  const [keyword, setKeyword] = useState("");
  const [q, setQ] = useState("");
  const [from, setFrom] = useState(() => { const n = new Date(); return ymd(new Date(n.getFullYear(), n.getMonth(), 1)); });
  const [to, setTo] = useState(() => ymd(new Date()));
  const [page, setPage] = useState(1);
  const [detail, setDetail] = useState<LogRow | null>(null);
  const pageSize = 25;

  // Cari setelah berhenti mengetik
  useEffect(() => {
    const t = setTimeout(() => { setQ(keyword.trim()); setPage(1); }, 350);
    return () => clearTimeout(t);
  }, [keyword]);

  const { data: users = [] } = useQuery<LogUser[]>({
    queryKey: ["audit-log-users"],
    queryFn: async () => (await api.get("/settings/audit-logs/users")).data?.data || [],
  });

  const { data, isLoading, isFetching, isError, refetch } = useQuery<{ rows: LogRow[]; total: number }>({
    queryKey: ["audit-logs", category, userId, act, from, to, q, page],
    queryFn: async () => {
      const p = new URLSearchParams({ category, user_id: userId, act, from, to, q, page: String(page), page_size: String(pageSize) });
      return (await api.get(`/settings/audit-logs?${p}`)).data?.data;
    },
    placeholderData: keepPreviousData,
  });
  const rows = data?.rows || [];
  const total = data?.total || 0;
  const totalPages = Math.max(1, Math.ceil(total / pageSize));
  const set = (fn: (v: string) => void) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => { fn(e.target.value); setPage(1); };
  const field = "h-7 px-2 text-xs bg-white border border-slate-300 rounded text-slate-800 focus:outline-none focus:border-cyan-500";
  const filtered = !!(userId || act || keyword);

  return (
    <div className="flex flex-col h-full bg-white text-slate-800 text-xs">
      <div className="h-10 px-4 border-b border-slate-200 flex items-center shrink-0">
        <button type="button" onClick={() => router.back()} className="text-slate-800 flex items-center">
          <ChevronLeft className="w-4 h-4 mr-0.5" />
          <span className="font-semibold text-sm">Log Aktivitas</span>
        </button>
      </div>

      <div className="flex-1 p-3 space-y-3 flex flex-col min-h-0">
        <div className="flex flex-wrap items-end gap-3 shrink-0">
          <label className="text-[11px] text-slate-600">User
            <select value={userId} onChange={set(setUserId)} className={`${field} block w-56`}>
              <option value="">Semua user</option>
              {users.map((u) => (
                <option key={u.id} value={u.id}>
                  {u.full_name || u.username} ({u.username}){u.deleted ? " - dihapus" : !u.is_active ? " - nonaktif" : ""}
                </option>
              ))}
            </select>
          </label>
          <label className="text-[11px] text-slate-600">Aksi
            <select value={act} onChange={set(setAct)} className={`${field} block w-48`}>
              {ACTS.map(([v, t]) => <option key={v} value={v}>{t}</option>)}
            </select>
          </label>
          <label className="text-[11px] text-slate-600">Dari tanggal
            <input type="date" value={from} onChange={set(setFrom)} className={`${field} block`} />
          </label>
          <label className="text-[11px] text-slate-600">Sampai
            <input type="date" value={to} onChange={set(setTo)} className={`${field} block`} />
          </label>
          <label className="text-[11px] text-slate-600 flex-1 min-w-[200px]">Kata kunci
            <input type="text" value={keyword} onChange={(e) => setKeyword(e.target.value)} placeholder="No transaksi, keterangan, obyek, IP..." className={`${field} block w-full`} />
          </label>
          {filtered && (
            <button type="button" onClick={() => { setUserId(""); setAct(""); setKeyword(""); setPage(1); }} className="h-7 px-2 text-slate-600 hover:underline">Hapus filter</button>
          )}
          <button type="button" onClick={() => refetch()} title="Segarkan data" className="h-7 px-2 border border-slate-300 rounded hover:bg-slate-50">
            {isFetching ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <RefreshCw className="w-3.5 h-3.5" />}
          </button>
        </div>

        <div className="flex items-center border-b border-slate-300 shrink-0 flex-wrap">
          {TABS.map(([v, t]) => (
            <button
              key={v}
              type="button"
              onClick={() => { setCategory(v); setPage(1); }}
              className={`px-4 py-1.5 font-semibold border-t border-l border-r rounded-t whitespace-nowrap ${
                category === v ? "bg-white text-slate-900 border-slate-300 -mb-px" : "bg-slate-100 text-slate-600 border-transparent hover:bg-slate-200"
              }`}
            >
              {t}
            </button>
          ))}
        </div>

        <div className="flex-1 min-h-0 border border-slate-300 rounded overflow-auto">
          <table className="w-full text-left text-[11px] border-collapse">
            <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 whitespace-nowrap">
              <tr>
                {["Tanggal", "User", "Aksi", "Obyek", "No Transaksi / Kode", "Keterangan", "Status", "IP Address", "Komputer"].map((h, i) => (
                  <th key={i} className="py-2 px-3 border-r border-slate-200 last:border-r-0">{h}</th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200">
              {rows.length === 0 ? (
                <tr>
                  <td colSpan={9} className="py-12 text-center text-slate-500">
                    {isLoading ? "Memuat log aktivitas..." : isError ? "Gagal mengambil log aktivitas. Coba segarkan." : "Tidak ada aktivitas pada filter ini."}
                  </td>
                </tr>
              ) : rows.map((r) => {
                const hasDetail = !!(r.old_values || r.new_values);
                return (
                  <tr key={r.id} className="hover:bg-slate-50 align-top">
                    <td className="py-1.5 px-3 border-r border-slate-200 whitespace-nowrap tabular-nums">{dateTime(r.created_at)}</td>
                    <td className="py-1.5 px-3 border-r border-slate-200 whitespace-nowrap">
                      <span className="font-semibold">{r.user?.full_name || r.user?.username || "-"}</span>
                      {r.user && (r.user.deleted_at || !r.user.is_active) && <span className="ml-1 text-slate-500">({r.user.deleted_at ? "dihapus" : "nonaktif"})</span>}
                    </td>
                    <td className="py-1.5 px-3 border-r border-slate-200 whitespace-nowrap">
                      <span className={`px-2 py-0.5 rounded font-bold text-[10px] ${actionTone(r.action)}`}>{ACTION_TEXT[r.action?.toUpperCase()] || r.action?.replace(/_/g, " ")}</span>
                    </td>
                    <td className="py-1.5 px-3 border-r border-slate-200 whitespace-nowrap">{r.entity?.replace(/_/g, " ")}</td>
                    <td className="py-1.5 px-3 border-r border-slate-200 font-mono whitespace-nowrap">{r.doc_no || "-"}</td>
                    <td className="py-1.5 px-3 border-r border-slate-200 min-w-[220px]">
                      {r.description || "-"}
                      {hasDetail && <button type="button" onClick={() => setDetail(r)} className="ml-2 font-semibold text-sky-700 hover:underline whitespace-nowrap">Lihat rincian</button>}
                    </td>
                    <td className={`py-1.5 px-3 border-r border-slate-200 font-semibold ${r.status === "Gagal" ? "text-rose-700" : "text-emerald-700"}`}>{r.status}</td>
                    <td className="py-1.5 px-3 border-r border-slate-200 whitespace-nowrap text-slate-600">{r.ip_address || "-"}</td>
                    <td className="py-1.5 px-3 whitespace-nowrap text-slate-600">{r.computer_name || "-"}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>

        <div className="flex items-center justify-between shrink-0 text-slate-600">
          <span>{total.toLocaleString("id-ID")} aktivitas</span>
          <div className="flex items-center gap-2">
            <button type="button" aria-label="Halaman sebelumnya" disabled={page <= 1} onClick={() => setPage(page - 1)} className="p-1 border border-slate-300 rounded disabled:opacity-40"><ChevronLeft className="w-3.5 h-3.5" /></button>
            <span>Hal {page} / {totalPages}</span>
            <button type="button" aria-label="Halaman berikutnya" disabled={page >= totalPages} onClick={() => setPage(page + 1)} className="p-1 border border-slate-300 rounded disabled:opacity-40"><ChevronRight className="w-3.5 h-3.5" /></button>
          </div>
        </div>
      </div>

      {detail && <DetailModal row={detail} onClose={() => setDetail(null)} />}
    </div>
  );
}

function DetailModal({ row, onClose }: { row: LogRow; onClose: () => void }) {
  const before = parseObj(row.old_values);
  const after = parseObj(row.new_values);
  const deleted = !!before && !after;
  // Data yang dihapus: kolom kosong tidak perlu ditampilkan
  const keys = Object.keys({ ...before, ...after })
    .filter((k) => k !== "company_id" && k !== "branch_id")
    .filter((k) => !deleted || (before![k] !== null && before![k] !== "" && k !== "id"))
    .sort();
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") onClose(); };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4" onClick={onClose}>
      <div role="dialog" aria-label="Rincian aktivitas" className="flex max-h-[88vh] w-full max-w-3xl flex-col rounded-lg bg-white shadow-2xl" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-start justify-between border-b border-slate-200 px-4 py-3">
          <div>
            <h2 className="text-sm font-bold">{row.description}</h2>
            <p className="text-slate-600">{row.doc_no} oleh {row.user?.full_name || row.user?.username || "-"}, {dateTime(row.created_at)}</p>
          </div>
          <button type="button" onClick={onClose} aria-label="Tutup" className="p-1 text-slate-500 hover:bg-slate-100 rounded"><X className="w-4 h-4" /></button>
        </div>
        <div className="overflow-auto p-4">
          {keys.length > 0 ? (
            <table className="w-full text-left text-xs">
              <thead className="text-slate-600 border-b border-slate-300">
                <tr>
                  <th className="py-1.5 pr-3">Data</th>
                  <th className="py-1.5 pr-3">{deleted ? "Isi saat dihapus" : "Sebelum"}</th>
                  {!deleted && <th className="py-1.5">Sesudah</th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {keys.map((k) => (
                  <tr key={k} className="align-top">
                    <td className="py-1.5 pr-3 font-semibold whitespace-nowrap">{k.replace(/_/g, " ")}</td>
                    <td className="py-1.5 pr-3 break-all text-slate-600">{showValue(k, before?.[k])}</td>
                    {!deleted && <td className="py-1.5 break-all font-semibold">{showValue(k, after?.[k])}</td>}
                  </tr>
                ))}
              </tbody>
            </table>
          ) : (
            <div className="space-y-2 whitespace-pre-wrap break-words">
              {row.old_values && <p><b>Sebelum:</b> {row.old_values}</p>}
              {row.new_values && <p><b>Sesudah:</b> {row.new_values}</p>}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
