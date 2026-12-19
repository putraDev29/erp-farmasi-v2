"use client";

import React, { useState } from "react";
import { useRouter } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft as BackIcon, Printer, Settings, AlertTriangle, List, Undo2, X } from "lucide-react";
import { api, formatCurrency, formatDateOnly } from "@/lib/api";
import { periodLabel, todayStr } from "@/lib/assets";

interface Row {
  id: string;
  asset_code: string;
  name: string;
  acquisition_date: string;
  useful_life_months: number;
  qty: number;
  acquisition_cost: number;
  accumulated_deprec: number;
  book_value: number;
  amount: number;
  status: string;
  next_period: string;
}

interface Run {
  id: string;
  doc_no: string;
  period: string;
  date: string;
  asset_count: number;
  total_amount: number;
  status: string;
  created_by_name: string;
  cancel_reason: string;
  can_cancel: boolean;
}

const STATUS: Record<string, [string, string]> = {
  SIAP: ["Siap diproses", "text-sky-700"],
  SUDAH: ["Sudah diproses", "text-emerald-700"],
  BELUM_MULAI: ["Belum mulai", "text-slate-500"],
  HABIS: ["Sudah habis disusutkan", "text-slate-500"],
  NON_DEPRESIASI: ["Tidak disusutkan", "text-slate-500"],
  NONAKTIF: ["Nonaktif", "text-slate-500"],
};

const statusText = (r: Row) =>
  r.status === "TERLEWAT" ? `Proses dulu ${periodLabel(r.next_period)}` : r.status === "BELUM_MULAI" ? `Mulai ${periodLabel(r.next_period)}` : STATUS[r.status]?.[0] || r.status;

const errText = (e: any) => e?.response?.data?.message || e?.message || "Terjadi kesalahan";
const btn = "h-6 px-3 bg-white hover:bg-slate-50 border border-slate-300 text-slate-700 font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition disabled:opacity-50";
const th = "py-0.5 px-3 border-r border-slate-200";
const td = "py-0.5 px-3 border-r border-slate-200";

export default function AssetDepreciationPage() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [date, setDate] = useState(todayStr);
  const [tab, setTab] = useState<"proses" | "riwayat">("proses");
  const [cancelRun, setCancelRun] = useState<Run | null>(null);
  const [reason, setReason] = useState("");

  const { data, isLoading, error } = useQuery<{ period: string; blocked: string; rows: Row[] }>({
    queryKey: ["asset-depreciation", date],
    queryFn: async () => (await api.get("/accounting/assets/depreciate", { params: { date } })).data.data,
    enabled: !!date,
  });
  const runsQ = useQuery<Run[]>({
    queryKey: ["asset-depreciation-runs"],
    queryFn: async () => (await api.get("/accounting/assets/depreciate/runs")).data.data || [],
  });
  const rows = data?.rows || [];
  const runs = runsQ.data || [];
  const ready = rows.filter((r) => r.status === "SIAP");
  const readyTotal = ready.reduce((s, r) => s + r.amount, 0);
  const gaps = rows.filter((r) => r.status === "TERLEWAT");
  const firstGap = gaps.map((r) => r.next_period).sort()[0];
  const period = periodLabel(date.slice(0, 7));

  const refresh = () => ["asset-depreciation", "asset-depreciation-runs", "fixed-assets", "journals", "accounts"].forEach((k) => queryClient.invalidateQueries({ queryKey: [k] }));

  const processMut = useMutation({
    mutationFn: async () => (await api.post("/accounting/assets/depreciate", { date })).data.data,
    onSuccess: (d: any) => {
      refresh();
      alert(`Penyusutan ${period} selesai (${d.doc_no}).\n${d.assets_processed} aset, total ${formatCurrency(d.total_amount)}.`);
    },
    onError: (e: any) => {
      refresh();
      alert(errText(e));
    },
  });

  const cancelMut = useMutation({
    mutationFn: async () => (await api.post(`/accounting/assets/depreciate/runs/${cancelRun!.id}/cancel`, { reason: reason.trim() })).data,
    onSuccess: (d: any) => {
      refresh();
      setCancelRun(null);
      setReason("");
      alert(d.message);
    },
    onError: (e: any) => alert(errText(e)),
  });

  const empty = (cols: number, text: string) => (
    <tr>
      <td colSpan={cols} className="py-16 text-center text-slate-400">{text}</td>
    </tr>
  );

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1 text-xs bg-[#fafbfc]">
      <div className="shrink-0 flex items-center gap-1.5 border-b border-slate-200 pb-1 px-1">
        <button type="button" onClick={() => router.back()} className="text-slate-600 hover:text-slate-900 print:hidden" title="Kembali">
          <BackIcon className="w-4 h-4" />
        </button>
        <h1 className="text-sm font-bold text-slate-800">{tab === "proses" ? `Proses Penyusutan ${period}` : "Riwayat Penyusutan"}</h1>
      </div>

      <div className="shrink-0 bg-white p-2 rounded border border-slate-200 shadow-2xs flex flex-wrap items-end gap-2 text-[11px] print:hidden">
        <div>
          <label htmlFor="tgl" className="block text-slate-600 font-semibold mb-0.5">Tanggal :</label>
          <input id="tgl" type="date" value={date} onChange={(e) => { setDate(e.target.value); setTab("proses"); }} className="w-40 h-6 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-sky-500" />
        </div>
        <button
          type="button"
          onClick={() => {
            if (confirm(`Bukukan penyusutan ${period}?\n${ready.length} aset, total ${formatCurrency(readyTotal)}.`)) processMut.mutate();
          }}
          disabled={processMut.isPending || ready.length === 0 || !!data?.blocked}
          className="h-6 px-3 bg-[#00c875] hover:bg-[#00b066] text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition active:scale-95 disabled:opacity-50"
        >
          <Settings className="w-3.5 h-3.5" />
          {processMut.isPending ? "Memproses..." : "Proses"}
        </button>
        <button type="button" onClick={() => setTab(tab === "proses" ? "riwayat" : "proses")} className={btn}>
          <List className="w-3.5 h-3.5" />
          {tab === "proses" ? "List Proses" : "Kembali ke Proses"}
        </button>
        <button type="button" onClick={() => window.print()} className={btn}>
          <Printer className="w-3.5 h-3.5" /> Cetak
        </button>
        {tab === "proses" && ready.length > 0 && !data?.blocked && (
          <span className="ml-auto text-slate-700">
            Akan dibukukan: <b>{ready.length} aset, {formatCurrency(readyTotal)}</b>
          </span>
        )}
      </div>

      <div className="shrink-0 bg-[#fffbeb] border border-amber-300 px-3 py-1.5 rounded flex items-center gap-2 text-[11px] text-amber-900 print:hidden">
        <AlertTriangle className="w-4 h-4 text-amber-600 shrink-0" />
        <span>
          {data?.blocked ||
            (firstGap
              ? `${gaps.length} aset belum disusutkan untuk bulan sebelumnya. Penyusutan harus berurutan, mulai dari ${periodLabel(firstGap)}.`
              : "Penyusutan dilakukan per bulan. Pilih salah satu tanggal pada bulan itu; tanggal tersebut menjadi tanggal jurnal.")}
        </span>
        {firstGap && !data?.blocked && (
          <button type="button" onClick={() => {
            const [y, m] = firstGap.split("-").map(Number);
            setDate(`${firstGap}-${String(new Date(y, m, 0).getDate()).padStart(2, "0")}`);
          }} className={btn}>
            Buka {periodLabel(firstGap)}
          </button>
        )}
      </div>

      <div className="flex-1 min-h-0 bg-white border border-slate-300 rounded overflow-auto shadow-2xs print:overflow-visible">
        {tab === "proses" ? (
          <table className="w-full text-left text-[11px] border-collapse whitespace-nowrap">
            <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 h-6">
              <tr>
                <th className={th}>Kode Aset</th>
                <th className={th}>Nama Aset</th>
                <th className={th}>Tgl Perolehan</th>
                <th className={`${th} text-center`}>Umur (Bulan)</th>
                <th className={`${th} text-right`}>Jml Aset</th>
                <th className={`${th} text-right`}>Total Nilai</th>
                <th className={`${th} text-right`}>Penyusutan Bulan Ini</th>
                <th className={`${th} text-right`}>Akum. Penyusutan</th>
                <th className={`${th} text-right`}>Nilai Buku</th>
                <th className="py-0.5 px-3">Status</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 text-slate-800">
              {isLoading ? empty(10, "Memuat...") : error ? empty(10, errText(error)) : rows.length === 0 ? empty(10, "Belum ada aset") : rows.map((r) => (
                <tr key={r.id} className="h-6 hover:bg-slate-50">
                  <td className={`${td} font-mono font-semibold text-blue-700`}>{r.asset_code}</td>
                  <td className={td}>{r.name}</td>
                  <td className={td}>{formatDateOnly(r.acquisition_date)}</td>
                  <td className={`${td} text-center`}>{r.useful_life_months || "-"}</td>
                  <td className={`${td} text-right tabular-nums`}>{r.qty}</td>
                  <td className={`${td} text-right tabular-nums`}>{formatCurrency(r.acquisition_cost)}</td>
                  <td className={`${td} text-right tabular-nums font-bold`}>{r.amount ? formatCurrency(r.amount) : "-"}</td>
                  <td className={`${td} text-right tabular-nums`}>{formatCurrency(r.accumulated_deprec)}</td>
                  <td className={`${td} text-right tabular-nums`}>{formatCurrency(r.book_value)}</td>
                  <td className={`py-0.5 px-3 font-semibold ${STATUS[r.status]?.[1] || "text-amber-700"}`}>{statusText(r)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <table className="w-full text-left text-[11px] border-collapse whitespace-nowrap">
            <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 h-6">
              <tr>
                <th className={th}>No Proses</th>
                <th className={th}>Bulan</th>
                <th className={th}>Tgl Jurnal</th>
                <th className={`${th} text-right`}>Jml Aset</th>
                <th className={`${th} text-right`}>Total</th>
                <th className={th}>Diproses Oleh</th>
                <th className={th}>Status</th>
                <th className="py-0.5 px-3 print:hidden" />
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 text-slate-800">
              {runsQ.isLoading ? empty(8, "Memuat...") : runsQ.error ? empty(8, errText(runsQ.error)) : runs.length === 0 ? empty(8, "Belum ada proses penyusutan") : runs.map((r) => (
                <tr key={r.id} className="h-7 hover:bg-slate-50">
                  <td className={`${td} font-mono font-semibold text-blue-700`}>{r.doc_no}</td>
                  <td className={td}>{periodLabel(r.period)}</td>
                  <td className={td}>{formatDateOnly(r.date)}</td>
                  <td className={`${td} text-right tabular-nums`}>{r.asset_count}</td>
                  <td className={`${td} text-right tabular-nums font-bold`}>{formatCurrency(r.total_amount)}</td>
                  <td className={td}>{r.created_by_name || "-"}</td>
                  <td className={`${td} ${r.status === "CANCELLED" ? "text-rose-700" : "text-emerald-700"}`}>{r.status === "CANCELLED" ? `Dibatalkan: ${r.cancel_reason}` : "Dibukukan"}</td>
                  <td className="py-0.5 px-3 print:hidden">
                    {r.can_cancel && (
                      <button type="button" onClick={() => { setReason(""); setCancelRun(r); }} className="text-rose-700 hover:underline font-semibold inline-flex items-center gap-1">
                        <Undo2 className="w-3 h-3" /> Batalkan
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      {cancelRun && (
        <div className="fixed inset-0 bg-black/40 z-50 flex items-center justify-center p-3">
          <form
            onSubmit={(e) => { e.preventDefault(); if (reason.trim().length >= 5) cancelMut.mutate(); }}
            className="bg-white rounded shadow-xl w-full max-w-sm border border-slate-300 text-[11px]"
          >
            <div className="flex items-center justify-between px-3 py-1.5 border-b border-slate-200 bg-slate-50 font-bold text-xs text-slate-800">
              Batalkan Penyusutan {periodLabel(cancelRun.period)}
              <button type="button" onClick={() => setCancelRun(null)} title="Tutup" className="text-slate-400 hover:text-slate-700"><X className="w-4 h-4" /></button>
            </div>
            <div className="p-3 space-y-2">
              <p>{cancelRun.doc_no}, {cancelRun.asset_count} aset, {formatCurrency(cancelRun.total_amount)}. Jurnal pembalik dibuat otomatis dan nilai buku aset dikembalikan.</p>
              <label className="block font-semibold text-slate-600">
                Alasan *
                <input autoFocus value={reason} maxLength={200} onChange={(e) => setReason(e.target.value)} placeholder="Minimal 5 huruf" className="mt-0.5 w-full h-7 px-2 border border-slate-300 rounded font-normal focus:outline-none focus:border-sky-500" />
              </label>
            </div>
            <div className="flex justify-end gap-1.5 px-3 py-2 border-t border-slate-200 bg-slate-50">
              <button type="button" onClick={() => setCancelRun(null)} className={btn}>Kembali</button>
              <button type="submit" disabled={cancelMut.isPending || reason.trim().length < 5} className="h-6 px-3 bg-rose-600 hover:bg-rose-700 text-white font-semibold rounded disabled:opacity-50">
                {cancelMut.isPending ? "Memproses..." : "Batalkan Penyusutan"}
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
}
