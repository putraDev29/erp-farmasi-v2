"use client";

import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ChevronLeft, AlertTriangle, X } from "lucide-react";
import { api } from "@/lib/api";
import { levelOf, rupiah } from "@/components/sales/incentiveShared";

const BUCKETS = ["0-30 hari", "31-60 hari", "61-90 hari", "91-180 hari", "> 180 hari"];
const fmtDate = (d: string) => (d ? new Date(d).toLocaleDateString("id-ID", { day: "2-digit", month: "short", year: "numeric" }) : "-");

function InvoicesModal({ rep, months, onClose }: { rep: any; months: number; onClose: () => void }) {
  const { data, isLoading } = useQuery({
    queryKey: ["incentive-recv", rep.id || "none"],
    queryFn: async () => (await api.get(`/sales-incentive/receivables?rep_id=${rep.id || "none"}`)).data?.data,
  });
  const list: any[] = data?.invoices || [];
  return (
    <div className="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4" onClick={onClose}>
      <div className="bg-white rounded-xl shadow-2xl w-full max-w-4xl max-h-[90vh] flex flex-col" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center px-4 py-3 border-b border-slate-200">
          <div className="font-bold text-sm">Faktur belum lunas — {rep.name}</div>
          <button onClick={onClose} className="ml-auto p-1 rounded hover:bg-slate-100"><X className="w-4 h-4" /></button>
        </div>
        <div className="overflow-auto">
          <table className="w-full text-[11px] border-collapse">
            <thead className="bg-slate-100 sticky top-0">
              <tr>
                <th className="py-1.5 px-2 text-left">No. Faktur</th>
                <th className="py-1.5 px-2 text-left">Tanggal</th>
                <th className="py-1.5 px-2 text-left">Jatuh Tempo</th>
                <th className="py-1.5 px-2 text-left">Pelanggan</th>
                <th className="py-1.5 px-2 text-right">Total</th>
                <th className="py-1.5 px-2 text-right">Sisa</th>
                <th className="py-1.5 px-2 text-right">Umur</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {isLoading ? <tr><td colSpan={7} className="py-6 text-center text-slate-400">Memuat...</td></tr>
                : list.map((i) => (
                  <tr key={i.sale_id} className={i.overdue ? "bg-rose-50" : ""}>
                    <td className="py-1 px-2 font-mono">{i.invoice_no}</td>
                    <td className="py-1 px-2">{fmtDate(i.date)}</td>
                    <td className="py-1 px-2">{fmtDate(i.due_date)}{i.past_due_days > 0 && <span className="text-rose-600"> (lewat {i.past_due_days} hr)</span>}</td>
                    <td className="py-1 px-2">{i.customer}</td>
                    <td className="py-1 px-2 text-right font-mono">{rupiah(i.total)}</td>
                    <td className="py-1 px-2 text-right font-mono font-semibold">{rupiah(i.remaining)}</td>
                    <td className="py-1 px-2 text-right whitespace-nowrap">
                      {i.age_days} hr {i.overdue && <span className="text-rose-600 font-bold" title={`Lebih dari ${months} bulan: memotong insentif`}>⚠</span>}
                    </td>
                  </tr>
                ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}

export default function IncentiveReceivablesPage() {
  const [detail, setDetail] = useState<any>(null);
  const { data, isLoading } = useQuery({
    queryKey: ["incentive-receivables"],
    queryFn: async () => (await api.get("/sales-incentive/receivables")).data?.data,
  });
  const rows: any[] = data?.rows || [];
  const months = data?.overdue_months || 6;
  const tot = (f: (r: any) => number) => rows.reduce((a, r) => a + f(r), 0);

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1.5 text-xs">
      <div className="shrink-0 flex flex-wrap items-center gap-2 border-b border-slate-200 pb-1">
        <button onClick={() => window.history.back()} className="p-1 text-slate-600 hover:text-slate-900 rounded hover:bg-slate-100"><ChevronLeft className="w-5 h-5" /></button>
        <h1 className="text-base font-semibold text-slate-800">Piutang per Sales</h1>
        <span className="text-[11px] text-slate-500">Umur dihitung dari tanggal faktur.</span>
        {data?.overdue_enabled && (
          <span className="ml-auto text-[11px] text-rose-700 flex items-center gap-1">
            <AlertTriangle className="w-3.5 h-3.5" /> Faktur &gt; {months} bulan memotong insentif sales & atasannya
          </span>
        )}
      </div>
      <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded overflow-auto">
        <table className="w-full text-left border-collapse [&_td]:whitespace-nowrap">
          <thead className="bg-slate-100 text-[11px] text-slate-700 sticky top-0">
            <tr>
              <th className="py-2 px-2">Sales</th>
              <th className="py-2 px-2">Atasan</th>
              <th className="py-2 px-2">Wilayah</th>
              <th className="py-2 px-2 text-right">Faktur</th>
              {BUCKETS.map((b) => <th key={b} className="py-2 px-2 text-right">{b}</th>)}
              <th className="py-2 px-2 text-right">Total Piutang</th>
              <th className="py-2 px-2 text-right">Lewat {months} Bln</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {isLoading ? <tr><td colSpan={11} className="py-8 text-center text-slate-400">Memuat...</td></tr>
              : rows.length === 0 ? <tr><td colSpan={11} className="py-8 text-center text-slate-400">Tidak ada piutang</td></tr>
              : rows.map((r) => (
                <tr key={r.id || "none"} className="hover:bg-slate-50 cursor-pointer" onClick={() => setDetail(r)}>
                  <td className="py-1.5 px-2 whitespace-nowrap">
                    {r.id ? <span className={`px-1.5 py-0.5 rounded border text-[9px] font-bold mr-1 ${levelOf(r.level).cls}`}>{levelOf(r.level).label}</span> : null}
                    <span className={`font-semibold ${r.id ? "" : "text-amber-700"}`}>{r.name}</span>
                  </td>
                  <td className="py-1.5 px-2">{r.parent_name || "-"}</td>
                  <td className="py-1.5 px-2">{r.territory_name || "-"}</td>
                  <td className="py-1.5 px-2 text-right">{r.count}</td>
                  {r.buckets.map((b: number, i: number) => (
                    <td key={i} className={`py-1.5 px-2 text-right font-mono ${b && i >= 3 ? "text-rose-600" : ""}`}>{b ? rupiah(b) : "-"}</td>
                  ))}
                  <td className="py-1.5 px-2 text-right font-mono font-bold">{rupiah(r.total)}</td>
                  <td className={`py-1.5 px-2 text-right font-mono font-bold ${r.overdue ? "text-rose-700" : "text-slate-400"}`}>{r.overdue ? rupiah(r.overdue) : "-"}</td>
                </tr>
              ))}
          </tbody>
          {rows.length > 0 && (
            <tfoot className="bg-slate-50 font-bold sticky bottom-0">
              <tr>
                <td className="py-2 px-2" colSpan={3}>Total</td>
                <td className="py-2 px-2 text-right">{tot((r) => r.count)}</td>
                {BUCKETS.map((_, i) => <td key={i} className="py-2 px-2 text-right font-mono">{rupiah(tot((r) => r.buckets[i]))}</td>)}
                <td className="py-2 px-2 text-right font-mono">{rupiah(tot((r) => r.total))}</td>
                <td className="py-2 px-2 text-right font-mono text-rose-700">{rupiah(tot((r) => r.overdue))}</td>
              </tr>
            </tfoot>
          )}
        </table>
      </div>
      {detail && <InvoicesModal rep={detail} months={months} onClose={() => setDetail(null)} />}
    </div>
  );
}
