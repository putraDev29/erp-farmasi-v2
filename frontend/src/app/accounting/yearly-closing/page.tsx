"use client";

import React, { useState } from "react";
import { useRouter } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, ChevronLeft as BackIcon, Lightbulb, Lock, LockOpen, X, XCircle } from "lucide-react";
import { api, formatCurrency, formatDateOnly } from "@/lib/api";
import SearchableAccountSelect from "@/components/common/SearchableAccountSelect";

interface Line { code: string; name: string; type: string; amount: number }
interface Hist {
  id: string;
  year: number;
  is_closed: boolean;
  closed_at: string;
  closed_by_name: string;
  net_profit: number;
  account_name: string;
  reopened_at: string | null;
  reopened_by_name: string;
  reopen_reason: string;
  can_reopen: boolean;
}
interface Info {
  blocked: string[];
  warnings: string[];
  accounts: Line[];
  total_revenue: number;
  total_expense: number;
  net_profit: number;
  default_account_id: string | null;
  history: Hist[];
}

const errText = (e: any) => e?.response?.data?.message || e?.message || "Terjadi kesalahan";
const td = "py-0.5 px-3 border-r border-slate-200";
const box = "bg-white border border-slate-300 rounded shadow-2xs";

export default function YearlyClosingPage() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [year, setYear] = useState(() => new Date().getFullYear() - 1);
  const [account, setAccount] = useState("");
  const [checked, setChecked] = useState(false);
  const [reopen, setReopen] = useState<Hist | null>(null);
  const [reason, setReason] = useState("");

  const valid = year >= 2000 && year <= 2100;
  const { data, isLoading, error } = useQuery<Info>({
    queryKey: ["yearly-closing", year],
    queryFn: async () => (await api.get("/accounting/yearly-closing", { params: { year } })).data.data,
    enabled: valid,
  });
  const { data: accounts = [] } = useQuery<any[]>({
    queryKey: ["accounts"],
    queryFn: async () => (await api.get("/accounting/accounts")).data?.data || [],
  });
  const equity = accounts.filter((a) => a.type === "EQUITY" && !a.is_header && a.is_active !== false);
  const target = account || data?.default_account_id || "";

  const closeMut = useMutation({
    mutationFn: async () => (await api.post("/accounting/yearly-closing", { year, equity_account_id: target || null, confirm_warnings: checked })).data,
    onSuccess: (d: any) => {
      queryClient.invalidateQueries();
      setChecked(false);
      alert(d.message);
    },
    onError: (e: any) => alert(errText(e)),
  });
  const reopenMut = useMutation({
    mutationFn: async () => (await api.post("/accounting/yearly-closing/reopen", { year: reopen!.year, reason: reason.trim() })).data,
    onSuccess: (d: any) => {
      queryClient.invalidateQueries();
      setReopen(null);
      alert(d.message);
    },
    onError: (e: any) => alert(errText(e)),
  });

  const blocked = data?.blocked || [];
  const warnings = data?.warnings || [];
  const canClose = !!data && blocked.length === 0 && !!target && (warnings.length === 0 || checked) && !closeMut.isPending;

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1.5 text-xs bg-[#fafbfc] overflow-y-auto">
      <div className="shrink-0 flex items-center gap-1.5 border-b border-slate-200 pb-1 px-1">
        <button type="button" onClick={() => router.back()} className="text-slate-600 hover:text-slate-900" title="Kembali">
          <BackIcon className="w-4 h-4" />
        </button>
        <h1 className="text-sm font-bold text-slate-800">Proses Tahunan</h1>
      </div>

      <div className="shrink-0 bg-[#eff6ff] border border-blue-200 p-2.5 rounded text-[11px] text-slate-700 space-y-1">
        <div className="flex items-center gap-1.5 font-bold text-amber-700">
          <Lightbulb className="w-4 h-4 text-amber-500 fill-amber-500" /> KETERANGAN :
        </div>
        <ol className="list-decimal list-inside space-y-0.5 pl-1">
          <li>Tutup tahun memindahkan laba atau rugi ke akun modal, sehingga pendapatan dan beban tahun berikutnya mulai dari nol.</li>
          <li>Setelah ditutup, transaksi bertanggal di tahun itu tidak bisa dicatat, diubah, atau dihapus.</li>
          <li>Saldo kas, piutang, hutang, dan persediaan berlanjut sendiri ke tahun berikutnya.</li>
          <li>Bila ada yang perlu diperbaiki, owner bisa membuka kembali tahun itu, lalu menutupnya lagi.</li>
        </ol>
      </div>

      <div className={`shrink-0 p-3 space-y-2.5 text-[11px] ${box}`}>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
          <div>
            <label htmlFor="tahun" className="block text-slate-600 font-semibold mb-0.5">Tahun :</label>
            <input id="tahun" type="number" value={year || ""} onChange={(e) => { setYear(parseInt(e.target.value) || 0); setChecked(false); }} className="w-full h-6 px-2 border border-slate-300 rounded focus:outline-none focus:border-sky-500" />
            {valid && <p className="mt-1 text-slate-500">Periode 01/01/{year} sampai 31/12/{year}, semua cabang</p>}
          </div>
          <div>
            <label className="block text-slate-600 font-semibold mb-0.5">Laba dipindah ke akun :</label>
            <SearchableAccountSelect accounts={equity} value={target} onChange={(v) => setAccount(v)} placeholder="Pilih akun modal..." />
          </div>
        </div>

        {error && <p className="text-rose-700">{errText(error)}</p>}
        {blocked.map((t) => (
          <p key={t} className="flex gap-1.5 text-rose-800 bg-rose-50 border border-rose-200 rounded px-2 py-1"><XCircle className="w-3.5 h-3.5 shrink-0 mt-px" />{t}</p>
        ))}
        {warnings.length > 0 && (
          <div className="text-amber-900 bg-amber-50 border border-amber-300 rounded px-2 py-1.5 space-y-1">
            {warnings.map((t) => <p key={t} className="flex gap-1.5"><AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-px text-amber-600" />{t}</p>)}
            {blocked.length === 0 && (
              <label className="flex items-center gap-2 font-semibold pt-0.5 cursor-pointer">
                <input type="checkbox" checked={checked} onChange={(e) => setChecked(e.target.checked)} className="w-4 h-4" />
                Sudah saya periksa, tetap tutup tahun {year}
              </label>
            )}
          </div>
        )}

        <button
          type="button"
          disabled={!canClose}
          onClick={() => { if (confirm(`Tutup buku tahun ${year}?\n${data!.net_profit < 0 ? "Rugi" : "Laba"} ${formatCurrency(Math.abs(data!.net_profit))} dipindah ke akun modal dan tahun ${year} dikunci.`)) closeMut.mutate(); }}
          className="h-6 px-3 bg-[#00c875] hover:bg-[#00b066] text-white font-semibold rounded inline-flex items-center gap-1 shadow-2xs transition active:scale-95 disabled:opacity-50"
        >
          <Lock className="w-3.5 h-3.5" /> {closeMut.isPending ? "Memproses..." : "Tutup Tahun"}
        </button>
      </div>

      <div className={`shrink-0 overflow-x-auto ${box}`}>
        <h2 className="px-3 py-1.5 font-bold text-slate-800">Saldo yang akan dipindah, tahun {year || "-"}</h2>
        <table className="w-full text-left text-[11px] border-collapse whitespace-nowrap">
          <thead className="bg-[#f8fafc] text-slate-700 font-bold border-y border-slate-300">
            <tr><th className={td}>Kode</th><th className={td}>Nama Akun</th><th className={`${td} text-right`}>Pendapatan</th><th className="py-0.5 px-3 text-right">Beban</th></tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {isLoading || !data?.accounts.length ? (
              <tr><td colSpan={4} className="py-8 text-center text-slate-400">{isLoading ? "Memuat..." : "Tidak ada saldo pendapatan atau beban"}</td></tr>
            ) : data.accounts.map((a) => (
              <tr key={a.code}>
                <td className={`${td} font-mono`}>{a.code}</td>
                <td className={td}>{a.name}</td>
                <td className={`${td} text-right tabular-nums`}>{a.type === "REVENUE" ? formatCurrency(a.amount) : ""}</td>
                <td className="py-0.5 px-3 text-right tabular-nums">{a.type === "EXPENSE" ? formatCurrency(-a.amount) : ""}</td>
              </tr>
            ))}
          </tbody>
          {!!data?.accounts.length && (
            <tfoot className="border-t border-slate-300 font-bold">
              <tr><td className={td} colSpan={2}>Jumlah</td><td className={`${td} text-right tabular-nums`}>{formatCurrency(data.total_revenue)}</td><td className="py-0.5 px-3 text-right tabular-nums">{formatCurrency(data.total_expense)}</td></tr>
              <tr><td className={td} colSpan={2}>{data.net_profit < 0 ? "Rugi" : "Laba"} bersih</td><td colSpan={2} className="py-0.5 px-3 text-right tabular-nums">{formatCurrency(Math.abs(data.net_profit))}</td></tr>
            </tfoot>
          )}
        </table>
      </div>

      {!!data?.history.length && (
        <div className={`shrink-0 overflow-x-auto ${box}`}>
          <h2 className="px-3 py-1.5 font-bold text-slate-800">Riwayat tutup tahun</h2>
          <table className="w-full text-left text-[11px] border-collapse whitespace-nowrap">
            <thead className="bg-[#f8fafc] text-slate-700 font-bold border-y border-slate-300">
              <tr><th className={td}>Tahun</th><th className={td}>Status</th><th className={`${td} text-right`}>Laba / Rugi</th><th className={td}>Akun Modal</th><th className={td}>Ditutup</th><th className={td}>Dibuka Kembali</th><th className="py-0.5 px-3" /></tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {data.history.map((h) => (
                <tr key={h.id} className="h-7">
                  <td className={`${td} font-bold`}>{h.year}</td>
                  <td className={`${td} font-semibold ${h.is_closed ? "text-emerald-700" : "text-amber-700"}`}>{h.is_closed ? "Ditutup" : "Terbuka"}</td>
                  <td className={`${td} text-right tabular-nums`}>{formatCurrency(h.net_profit)}</td>
                  <td className={td}>{h.account_name || "-"}</td>
                  <td className={td}>{formatDateOnly(h.closed_at)}, {h.closed_by_name || "-"}</td>
                  <td className={td}>{h.reopened_at ? `${formatDateOnly(h.reopened_at)}, ${h.reopened_by_name || "-"}: ${h.reopen_reason}` : "-"}</td>
                  <td className="py-0.5 px-3">
                    {h.can_reopen && (
                      <button type="button" onClick={() => { setReason(""); setReopen(h); }} className="text-rose-700 hover:underline font-semibold inline-flex items-center gap-1"><LockOpen className="w-3 h-3" /> Buka kembali</button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {reopen && (
        <div className="fixed inset-0 bg-black/40 z-50 flex items-center justify-center p-3">
          <form onSubmit={(e) => { e.preventDefault(); if (reason.trim().length >= 5) reopenMut.mutate(); }} className="bg-white rounded shadow-xl w-full max-w-sm border border-slate-300 text-[11px]">
            <div className="flex items-center justify-between px-3 py-1.5 border-b border-slate-200 bg-slate-50 font-bold text-xs text-slate-800">
              Buka kembali tahun {reopen.year}
              <button type="button" onClick={() => setReopen(null)} title="Tutup" className="text-slate-400 hover:text-slate-700"><X className="w-4 h-4" /></button>
            </div>
            <div className="p-3 space-y-2">
              <p>Laba {formatCurrency(reopen.net_profit)} dikembalikan lewat jurnal pembalik dan transaksi tahun {reopen.year} bisa diubah lagi. Tutup kembali setelah selesai.</p>
              <label className="block font-semibold text-slate-600">
                Alasan *
                <input autoFocus value={reason} maxLength={200} onChange={(e) => setReason(e.target.value)} placeholder="Minimal 5 huruf" className="mt-0.5 w-full h-7 px-2 border border-slate-300 rounded font-normal focus:outline-none focus:border-sky-500" />
              </label>
            </div>
            <div className="flex justify-end gap-1.5 px-3 py-2 border-t border-slate-200 bg-slate-50">
              <button type="button" onClick={() => setReopen(null)} className="h-6 px-3 bg-white border border-slate-300 rounded font-semibold">Batal</button>
              <button type="submit" disabled={reopenMut.isPending || reason.trim().length < 5} className="h-6 px-3 bg-rose-600 hover:bg-rose-700 text-white font-semibold rounded disabled:opacity-50">{reopenMut.isPending ? "Memproses..." : "Buka Kembali"}</button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
}
