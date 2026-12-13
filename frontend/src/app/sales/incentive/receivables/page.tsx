"use client";

import React, { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, X } from "lucide-react";
import { api } from "@/lib/api";
import { CurrencyInput } from "@/components/common/CurrencyInput";
import { levelOf, periodLabel, rupiah, thisPeriod } from "@/components/sales/incentiveShared";

const BUCKETS = ["0-30 hari", "31-60 hari", "61-90 hari", "91-180 hari", "> 180 hari"];
const fmtDate = (d: string) => (d ? new Date(d).toLocaleDateString("id-ID", { day: "2-digit", month: "short", year: "numeric" }) : "-");

const errMsg = (e: any) => e?.response?.data?.message || e?.message || "Gagal";
const useRefresh = () => {
  const qc = useQueryClient();
  return () => ["incentive-recv", "incentive-receivables", "incentive-deductions", "incentive-achievement", "incentive-lines"].forEach((k) => qc.invalidateQueries({ queryKey: [k] }));
};

/** Sales mengganti faktur yang belum lunas lewat batas: dipotong dari insentifnya. Jumlahnya bisa diubah Keuangan. */
function ReplaceModal({ inv, sales, onClose }: { inv: any; sales: string; onClose: () => void }) {
  const refresh = useRefresh();
  const left = Math.max(0, Number(inv.remaining) - Number(inv.replaced || 0));
  const [amount, setAmount] = useState(left);
  const [period, setPeriod] = useState(thisPeriod());
  const [note, setNote] = useState("");
  const save = useMutation({
    mutationFn: async () => api.post("/sales-incentive/deductions", { sale_id: inv.sale_id, amount, period, note }),
    onSuccess: (r) => { alert(r.data?.message); refresh(); onClose(); },
    onError: (e) => alert(errMsg(e)),
  });
  const cls = "w-full h-8 px-2 rounded border border-slate-300";
  return (
    <div className="fixed inset-0 z-[60] bg-black/40 flex items-center justify-center p-4" onClick={(e) => { e.stopPropagation(); onClose(); }}>
      <div className="bg-white rounded-xl shadow-2xl w-full max-w-md text-xs p-4 space-y-3" onClick={(e) => e.stopPropagation()}>
        <div className="font-bold text-sm">{sales} mengganti faktur {inv.invoice_no}</div>
        <div className="text-slate-600">{inv.customer}, sisa tagihan <b>{rupiah(inv.remaining)}</b>{Number(inv.replaced) > 0 && <>, sudah diganti <b>{rupiah(inv.replaced)}</b></>}. Jumlah ini dipotong dari insentif sales. Bila insentifnya kurang, sisanya dipotong di bulan berikutnya.</div>
        <div className="grid grid-cols-2 gap-2">
          <label className="block"><span className="font-semibold">Jumlah diganti</span><CurrencyInput value={amount} onChange={setAmount} className={`${cls} text-right`} /></label>
          <label className="block"><span className="font-semibold">Potong insentif bulan</span><input type="month" value={period} onChange={(e) => e.target.value && setPeriod(e.target.value)} className={cls} /></label>
        </div>
        <label className="block"><span className="font-semibold">Catatan</span><input value={note} maxLength={150} onChange={(e) => setNote(e.target.value)} className={cls} /></label>
        <div className="text-slate-500">Tagihan pelanggan tidak berubah. Bila pelanggan akhirnya membayar, kembalikan potongannya di daftar Faktur yang Sudah Diganti.</div>
        <div className="flex justify-end gap-2">
          <button onClick={onClose} className="h-8 px-4 border border-slate-300 rounded">Batal</button>
          <button disabled={!amount || save.isPending} onClick={() => save.mutate()} className="h-8 px-4 bg-rose-600 hover:bg-rose-700 text-white rounded font-semibold disabled:opacity-50">{save.isPending ? "Menyimpan..." : `Potong ${rupiah(amount)}`}</button>
        </div>
      </div>
    </div>
  );
}

function DeductionsModal({ onClose }: { onClose: () => void }) {
  const refresh = useRefresh();
  const { data: rows = [], isLoading } = useQuery({ queryKey: ["incentive-deductions"], queryFn: async () => (await api.get("/sales-incentive/deductions")).data?.data || [] });
  const cancel = useMutation({
    mutationFn: async (id: string) => api.post(`/sales-incentive/deductions/${id}/cancel`),
    onSuccess: (r) => alert(r.data?.message),
    onError: (e) => alert(errMsg(e)),
    onSettled: refresh,
  });
  return (
    <div className="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4" onClick={onClose}>
      <div className="bg-white rounded-xl shadow-2xl w-full max-w-4xl max-h-[90vh] flex flex-col text-xs" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center px-4 py-3 border-b border-slate-200"><div className="font-bold text-sm">Faktur yang sudah diganti sales</div><button aria-label="Tutup" onClick={onClose} className="ml-auto p-1 rounded hover:bg-slate-100"><X className="w-4 h-4" /></button></div>
        <div className="overflow-auto">
          <table className="w-full border-collapse [&_td]:whitespace-nowrap">
            <thead className="bg-slate-100 sticky top-0 text-left"><tr><th className="py-1.5 px-2">Bulan</th><th className="py-1.5 px-2">Sales</th><th className="py-1.5 px-2">Faktur</th><th className="py-1.5 px-2">Pelanggan</th><th className="py-1.5 px-2 text-right">Dipotong</th><th className="py-1.5 px-2 text-right">Sisa Tagihan</th><th className="py-1.5 px-2">Dicatat Oleh</th><th className="py-1.5 px-2" /></tr></thead>
            <tbody className="divide-y divide-slate-100">
              {isLoading ? <tr><td colSpan={8} className="py-6 text-center text-slate-400">Memuat...</td></tr>
                : rows.length === 0 ? <tr><td colSpan={8} className="py-6 text-center text-slate-400">Belum ada</td></tr>
                : rows.map((d: any) => (
                  <tr key={d.id} className={d.cancelled_at ? "text-slate-400 line-through" : ""}>
                    <td className="py-1.5 px-2">{periodLabel(d.period)}</td><td className="py-1.5 px-2 font-semibold">{d.sales_name}</td><td className="py-1.5 px-2 font-mono">{d.invoice_no}</td><td className="py-1.5 px-2">{d.customer}{d.note && <div className="text-[10px] text-slate-500">{d.note}</div>}</td>
                    <td className={`py-1.5 px-2 text-right font-mono ${d.amount < 0 ? "text-emerald-700" : ""}`}>{d.amount < 0 ? `Dikembalikan ${rupiah(-d.amount)}` : rupiah(d.amount)}</td><td className="py-1.5 px-2 text-right font-mono">{d.remaining > 0.5 ? rupiah(d.remaining) : "Lunas"}</td><td className="py-1.5 px-2">{d.user_name}</td>
                    <td className="py-1.5 px-2 text-right">{!d.cancelled_at && !d.refunded && d.amount > 0 && <button disabled={cancel.isPending} onClick={() => confirm(`Kembalikan ${rupiah(d.amount)} ke ${d.sales_name}?`) && cancel.mutate(d.id)} className="h-6 px-2 border border-slate-300 rounded hover:bg-slate-50">Kembalikan</button>}{d.refunded && "Sudah dikembalikan"}</td>
                  </tr>
                ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}

function InvoicesModal({ rep, months, onClose }: { rep: any; months: number; onClose: () => void }) {
  const { data, isLoading } = useQuery({
    queryKey: ["incentive-recv", rep.id || "none"],
    queryFn: async () => (await api.get(`/sales-incentive/receivables?rep_id=${rep.id || "none"}`)).data?.data,
  });
  const list: any[] = data?.invoices || [];
  const [replace, setReplace] = useState<any>(null);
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
                <th className="py-1.5 px-2" />
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {isLoading ? <tr><td colSpan={8} className="py-6 text-center text-slate-400">Memuat...</td></tr>
                : list.map((i) => (
                  <tr key={i.sale_id} className={i.overdue ? "bg-rose-50" : ""}>
                    <td className="py-1 px-2 font-mono">{i.invoice_no}</td>
                    <td className="py-1 px-2">{fmtDate(i.date)}</td>
                    <td className="py-1 px-2">{fmtDate(i.due_date)}{i.past_due_days > 0 && <span className="text-rose-600"> (lewat {i.past_due_days} hr)</span>}</td>
                    <td className="py-1 px-2">{i.customer}</td>
                    <td className="py-1 px-2 text-right font-mono">{rupiah(i.total)}</td>
                    <td className="py-1 px-2 text-right font-mono font-semibold">{rupiah(i.remaining)}</td>
                    <td className="py-1 px-2 text-right whitespace-nowrap">{i.age_days} hr</td>
                    <td className="py-1 px-2 text-right whitespace-nowrap">
                      {i.replaced > 0 && <span className="text-slate-600 mr-2">Sudah diganti {rupiah(i.replaced)}</span>}
                      {i.overdue && data?.overdue_enabled && rep.id && i.remaining - i.replaced > 0.5 && (
                        <button onClick={() => setReplace(i)} title={`Belum lunas lebih dari ${months} bulan`} className="h-6 px-2 bg-rose-600 hover:bg-rose-700 text-white rounded font-semibold">Sales ganti</button>
                      )}
                    </td>
                  </tr>
                ))}
            </tbody>
          </table>
        </div>
      </div>
      {replace && <ReplaceModal inv={replace} sales={rep.name} onClose={() => setReplace(null)} />}
    </div>
  );
}

export default function IncentiveReceivablesPage() {
  const [detail, setDetail] = useState<any>(null);
  const [history, setHistory] = useState(false);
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
        <span className="text-[11px] text-slate-500">Faktur belum lunas per sales, umur dihitung dari tanggal faktur. Klik baris untuk daftar fakturnya.</span>
        {data?.overdue_enabled && (
          <span className="ml-auto text-[11px] text-rose-700 flex items-center gap-1">
            <AlertTriangle className="w-3.5 h-3.5" /> Faktur belum lunas &gt; {months} bulan harus diganti sales
          </span>
        )}
        <button onClick={() => setHistory(true)} className={`h-7 px-3 border border-slate-300 rounded bg-white hover:bg-slate-50 ${data?.overdue_enabled ? "" : "ml-auto"}`}>Faktur yang Sudah Diganti</button>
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
              <th className="py-2 px-2 text-right">Sudah Diganti</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {isLoading ? <tr><td colSpan={12} className="py-8 text-center text-slate-400">Memuat...</td></tr>
              : rows.length === 0 ? <tr><td colSpan={12} className="py-8 text-center text-slate-400">Tidak ada piutang</td></tr>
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
                  <td className="py-1.5 px-2 text-right font-mono">{r.replaced ? rupiah(r.replaced) : "-"}</td>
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
                <td className="py-2 px-2 text-right font-mono">{rupiah(tot((r) => r.replaced))}</td>
              </tr>
            </tfoot>
          )}
        </table>
      </div>
      {history && <DeductionsModal onClose={() => setHistory(false)} />}
      {detail && <InvoicesModal rep={detail} months={months} onClose={() => setDetail(null)} />}
    </div>
  );
}
