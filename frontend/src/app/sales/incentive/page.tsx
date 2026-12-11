"use client";

import React, { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, Calculator, CheckCircle2, RotateCcw, Wallet, Printer, FileText, X, AlertTriangle } from "lucide-react";
import { api } from "@/lib/api";
import { levelOf, periodLabel, rupiah, thisPeriod } from "@/components/sales/incentiveShared";
import { IncentiveLinesModal, printIncentiveSlip } from "@/components/sales/IncentiveParts";

const STATUS: Record<string, string> = {
  DRAFT: "bg-slate-100 text-slate-700 border-slate-300",
  DISETUJUI: "bg-amber-100 text-amber-800 border-amber-300",
  DIBAYAR: "bg-emerald-100 text-emerald-800 border-emerald-300",
};
const errMsg = (e: any) => e?.response?.data?.message || e?.message || "Gagal";
const fmtDT = (d?: string) => (d ? new Date(d).toLocaleString("id-ID", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" }) : "-");

function PayModal({ period, payouts, onClose, onDone }: { period: any; payouts: any[]; onClose: () => void; onDone: () => void }) {
  const unpaid = payouts.filter((p) => !p.payment_no && p.total_amount > 0);
  const [picked, setPicked] = useState<Set<string>>(new Set(unpaid.map((p) => p.sales_rep_id)));
  const [method, setMethod] = useState("KAS");
  const [accountId, setAccountId] = useState("");
  const [date, setDate] = useState(new Date().toISOString().slice(0, 10));
  const { data: accounts = [] } = useQuery({
    queryKey: ["cash-bank-accounts"],
    queryFn: async () => ((await api.get("/accounting/accounts")).data?.data || []).filter((a: any) => !a.is_header && (a.subtype === "CASH_BANK" || (a.code && a.code.startsWith("1-11")))),
  });
  const pay = useMutation({
    mutationFn: async () => api.post(`/sales-incentive/periods/${period.id}/pay`, {
      payment_method: method, account_id: accountId || null, date,
      rep_ids: picked.size === unpaid.length ? [] : Array.from(picked),
    }),
    onSuccess: (r) => { alert(r.data?.message); onDone(); },
    onError: (e) => alert(errMsg(e)),
  });
  const total = unpaid.filter((p) => picked.has(p.sales_rep_id)).reduce((a, p) => a + p.total_amount, 0);
  return (
    <div className="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4">
      <div className="bg-white rounded-xl shadow-2xl w-full max-w-lg text-xs">
        <div className="flex items-center px-4 py-3 border-b border-slate-200">
          <div className="font-bold text-sm">Bayar Insentif {periodLabel(period.period)}</div>
          <button onClick={onClose} className="ml-auto p-1 rounded hover:bg-slate-100"><X className="w-4 h-4" /></button>
        </div>
        <div className="p-4 space-y-3">
          <div className="max-h-56 overflow-auto border border-slate-200 rounded">
            {unpaid.map((p) => (
              <label key={p.sales_rep_id} className="flex items-center gap-2 px-2 py-1.5 border-b border-slate-100 cursor-pointer hover:bg-slate-50">
                <input type="checkbox" checked={picked.has(p.sales_rep_id)} onChange={() => { const s = new Set(picked); s.has(p.sales_rep_id) ? s.delete(p.sales_rep_id) : s.add(p.sales_rep_id); setPicked(s); }} />
                <span className={`px-1 rounded border text-[9px] font-bold ${levelOf(p.level).cls}`}>{levelOf(p.level).label}</span>
                <span className="font-semibold">{p.name}</span>
                <span className="ml-auto font-mono">{rupiah(p.total_amount)}</span>
              </label>
            ))}
          </div>
          <div className="grid grid-cols-3 gap-2">
            <div>
              <label className="block font-semibold mb-0.5">Cara bayar</label>
              <select value={method} onChange={(e) => setMethod(e.target.value)} className="w-full h-7 px-2 rounded border border-slate-300 bg-white">
                <option value="KAS">Kas</option><option value="TRANSFER">Transfer Bank</option>
              </select>
            </div>
            <div>
              <label className="block font-semibold mb-0.5">Akun kas/bank</label>
              <select value={accountId} onChange={(e) => setAccountId(e.target.value)} className="w-full h-7 px-2 rounded border border-slate-300 bg-white">
                <option value="">Otomatis ({method === "KAS" ? "Kas Besar" : "Bank"})</option>
                {accounts.map((a: any) => <option key={a.id} value={a.id}>{a.code} {a.name}</option>)}
              </select>
            </div>
            <div>
              <label className="block font-semibold mb-0.5">Tanggal</label>
              <input type="date" value={date} onChange={(e) => setDate(e.target.value)} className="w-full h-7 px-2 rounded border border-slate-300" />
            </div>
          </div>
          <p className="text-[10px] text-slate-500">Tiap penerima dibuatkan bukti Pembayaran Komisi (KOM) dan jurnal: Debit Biaya Komisi, Kredit Kas/Bank. Insentif minus tidak dibayar dan dibawa ke periode berikutnya.</p>
          <div className="flex items-center gap-2 pt-2 border-t border-slate-200">
            <span>Total dibayar: <b className="font-mono text-sm">{rupiah(total)}</b> ({picked.size} orang)</span>
            <button disabled={!picked.size || pay.isPending} onClick={() => confirm(`Bayar insentif ${rupiah(total)} ke ${picked.size} orang?`) && pay.mutate()}
              className="ml-auto h-8 px-4 bg-emerald-600 hover:bg-emerald-700 text-white font-semibold rounded disabled:opacity-50">
              {pay.isPending ? "Memproses..." : "Bayar"}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

export default function IncentivePeriodsPage() {
  const qc = useQueryClient();
  const [calcPeriod, setCalcPeriod] = useState(thisPeriod());
  const [selected, setSelected] = useState<string | null>(null);
  const [detail, setDetail] = useState<any>(null);
  const [paying, setPaying] = useState(false);

  const { data: periods = [], isLoading } = useQuery({
    queryKey: ["incentive-periods"],
    queryFn: async () => (await api.get("/sales-incentive/periods")).data?.data || [],
  });
  const current = selected || periods[0]?.id || null;
  const { data: det } = useQuery({
    queryKey: ["incentive-period", current],
    enabled: !!current,
    queryFn: async () => (await api.get(`/sales-incentive/periods/${current}`)).data?.data,
  });
  const refresh = () => { qc.invalidateQueries({ queryKey: ["incentive-periods"] }); qc.invalidateQueries({ queryKey: ["incentive-period"] }); };

  const calc = useMutation({
    mutationFn: async (period: string) => api.post("/sales-incentive/periods/calculate", { period }),
    onSuccess: (r) => { setSelected(r.data?.data?.id); refresh(); },
    onError: (e) => alert(errMsg(e)),
  });
  const action = useMutation({
    mutationFn: async ({ id, act }: { id: string; act: "approve" | "reopen" }) => api.post(`/sales-incentive/periods/${id}/${act}`),
    onSuccess: (r) => { alert(r.data?.message); refresh(); },
    onError: (e) => alert(errMsg(e)),
  });

  const p = det?.period;
  const payouts: any[] = det?.payouts || [];
  const positive = payouts.filter((x) => x.total_amount > 0);
  const unpaid = positive.filter((x) => !x.payment_no);

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1.5 text-xs">
      <div className="shrink-0 flex flex-wrap items-center gap-2 border-b border-slate-200 pb-1">
        <button onClick={() => window.history.back()} className="p-1 text-slate-600 hover:text-slate-900 rounded hover:bg-slate-100"><ChevronLeft className="w-5 h-5" /></button>
        <h1 className="text-base font-semibold text-slate-800">Hitung & Bayar Insentif Sales</h1>
        <div className="ml-auto flex items-center gap-2">
          <input type="month" value={calcPeriod} max={thisPeriod()} onChange={(e) => e.target.value && setCalcPeriod(e.target.value)} className="h-7 px-2 rounded border border-slate-300" />
          <button onClick={() => calc.mutate(calcPeriod)} disabled={calc.isPending} className="h-7 px-3 bg-sky-600 hover:bg-sky-700 text-white rounded font-semibold flex items-center gap-1 disabled:opacity-50">
            <Calculator className="w-3.5 h-3.5" /> {calc.isPending ? "Menghitung..." : "Hitung Insentif"}
          </button>
        </div>
      </div>

      <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-[260px_1fr] gap-2">
        {/* Daftar periode */}
        <div className="bg-white border border-slate-200 rounded overflow-auto">
          <div className="px-2 py-1.5 font-semibold bg-slate-50 border-b border-slate-200">Periode</div>
          {isLoading ? <div className="p-3 text-slate-400">Memuat...</div> : periods.length === 0 ? (
            <div className="p-3 text-slate-400">Belum ada periode. Pilih bulan lalu klik <b>Hitung Insentif</b>.</div>
          ) : periods.map((x: any) => (
            <button key={x.id} onClick={() => setSelected(x.id)} className={`w-full text-left px-2 py-2 border-b border-slate-100 ${current === x.id ? "bg-sky-50" : "hover:bg-slate-50"}`}>
              <div className="flex items-center">
                <span className="font-semibold">{periodLabel(x.period)}</span>
                <span className={`ml-auto px-1.5 py-0.5 rounded border text-[9px] font-bold ${STATUS[x.status] || ""}`}>{x.status}</span>
              </div>
              <div className="text-[10px] text-slate-500 flex justify-between"><span>{x.receivers} penerima</span><span className="font-mono">{rupiah(x.total_amount)}</span></div>
            </button>
          ))}
        </div>

        {/* Detail */}
        <div className="bg-white border border-slate-200 rounded flex flex-col min-h-0">
          {!p ? <div className="p-6 text-slate-400">Pilih periode</div> : (
            <>
              <div className="shrink-0 p-2 border-b border-slate-200 flex flex-wrap items-center gap-2">
                <div>
                  <div className="font-bold text-sm">{periodLabel(p.period)} <span className={`ml-1 px-1.5 py-0.5 rounded border text-[9px] font-bold ${STATUS[p.status] || ""}`}>{p.status}</span></div>
                  <div className="text-[10px] text-slate-500">
                    Dihitung {fmtDT(p.calculated_at)}{p.approved_at && ` • Disetujui ${fmtDT(p.approved_at)}`}{p.paid_at && ` • Dibayar ${fmtDT(p.paid_at)}`}
                  </div>
                </div>
                <div className="ml-auto flex flex-wrap gap-1.5">
                  {p.status === "DRAFT" && (
                    <>
                      <button onClick={() => calc.mutate(p.period)} disabled={calc.isPending} className="h-7 px-3 border border-sky-300 text-sky-700 rounded flex items-center gap-1 hover:bg-sky-50"><Calculator className="w-3.5 h-3.5" />Hitung Ulang</button>
                      <button onClick={() => confirm(`Setujui insentif ${periodLabel(p.period)}? Setelah disetujui angka dikunci.`) && action.mutate({ id: p.id, act: "approve" })} className="h-7 px-3 bg-amber-500 hover:bg-amber-600 text-white rounded font-semibold flex items-center gap-1"><CheckCircle2 className="w-3.5 h-3.5" />Setujui</button>
                    </>
                  )}
                  {p.status === "DISETUJUI" && (
                    <>
                      {positive.every((x) => !x.payment_no) && (
                        <button onClick={() => confirm("Buka kembali ke DRAFT agar bisa dihitung ulang?") && action.mutate({ id: p.id, act: "reopen" })} className="h-7 px-3 border border-slate-300 rounded flex items-center gap-1 hover:bg-slate-50"><RotateCcw className="w-3.5 h-3.5" />Buka Kembali</button>
                      )}
                      {unpaid.length > 0 && <button onClick={() => setPaying(true)} className="h-7 px-3 bg-emerald-600 hover:bg-emerald-700 text-white rounded font-semibold flex items-center gap-1"><Wallet className="w-3.5 h-3.5" />Bayar Insentif</button>}
                    </>
                  )}
                </div>
              </div>
              {p.notes && <div className="shrink-0 mx-2 mt-2 text-[11px] bg-amber-50 border border-amber-200 text-amber-800 rounded p-2 flex gap-1"><AlertTriangle className="w-3.5 h-3.5 shrink-0" />{p.notes}</div>}
              <div className="flex-1 min-h-0 overflow-auto mt-1">
                <table className="w-full text-left border-collapse [&_td]:whitespace-nowrap">
                  <thead className="bg-slate-100 text-[11px] text-slate-700 sticky top-0">
                    <tr>
                      <th className="py-2 px-2">Penerima</th>
                      <th className="py-2 px-2">Atasan</th>
                      <th className="py-2 px-2 text-right">Bayar Masuk</th>
                      <th className="py-2 px-2 text-right">%</th>
                      <th className="py-2 px-2 text-right">Penjualan</th>
                      <th className="py-2 px-2 text-right">Override</th>
                      <th className="py-2 px-2 text-right">Retur</th>
                      <th className="py-2 px-2 text-right">Potongan / Kembali</th>
                      <th className="py-2 px-2 text-right">Saldo Lalu</th>
                      <th className="py-2 px-2 text-right">Total</th>
                      <th className="py-2 px-2">Bayar</th>
                      <th className="py-2 px-2"></th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {payouts.length === 0 ? <tr><td colSpan={12} className="py-8 text-center text-slate-400">Tidak ada insentif di periode ini</td></tr> : payouts.map((x) => (
                      <tr key={x.id} className="hover:bg-slate-50">
                        <td className="py-1.5 px-2 whitespace-nowrap">
                          <span className={`px-1.5 py-0.5 rounded border text-[9px] font-bold mr-1 ${levelOf(x.level).cls}`}>{levelOf(x.level).label}</span>
                          <button className="font-semibold hover:text-sky-700 hover:underline" onClick={() => setDetail({ id: x.sales_rep_id, name: x.name })}>{x.name}</button>
                        </td>
                        <td className="py-1.5 px-2">{x.parent_name || "-"}</td>
                        <td className="py-1.5 px-2 text-right font-mono">{rupiah(x.personal_base)}</td>
                        <td className="py-1.5 px-2 text-right">{x.target > 0 ? `${Number(x.achievement_pct).toFixed(0)}%` : "-"}</td>
                        <td className="py-1.5 px-2 text-right font-mono">{rupiah(x.sales_amount)}</td>
                        <td className="py-1.5 px-2 text-right font-mono">{x.override_amount ? rupiah(x.override_amount) : "-"}</td>
                        <td className="py-1.5 px-2 text-right font-mono text-rose-600">{x.return_amount ? rupiah(x.return_amount) : "-"}</td>
                        <td className="py-1.5 px-2 text-right font-mono">{x.overdue_amount || x.refund_amount ? rupiah(x.overdue_amount + x.refund_amount) : "-"}</td>
                        <td className="py-1.5 px-2 text-right font-mono text-rose-600">{x.carry_amount ? rupiah(x.carry_amount) : "-"}</td>
                        <td className={`py-1.5 px-2 text-right font-mono font-bold ${x.total_amount < 0 ? "text-rose-600" : "text-emerald-700"}`}>{rupiah(x.total_amount)}</td>
                        <td className="py-1.5 px-2 whitespace-nowrap text-[10px]">
                          {x.payment_no ? <span className="text-emerald-700 font-semibold">{x.payment_no}</span>
                            : x.total_amount < 0 ? <span className="text-rose-600">dibawa ke bln depan</span>
                            : x.total_amount > 0 ? <span className="text-slate-500">belum</span> : "-"}
                        </td>
                        <td className="py-1.5 px-2 whitespace-nowrap">
                          <button onClick={() => setDetail({ id: x.sales_rep_id, name: x.name })} className="p-1 text-sky-600 hover:bg-sky-50 rounded" title="Rincian"><FileText className="w-3.5 h-3.5" /></button>
                          {p.status !== "DRAFT" && (
                            <button onClick={() => printIncentiveSlip(`/sales-incentive/periods/${p.id}/slip/${x.sales_rep_id}`)} className="p-1 text-slate-600 hover:bg-slate-100 rounded" title="Cetak slip"><Printer className="w-3.5 h-3.5" /></button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                  {payouts.length > 0 && (
                    <tfoot className="bg-slate-50 font-bold sticky bottom-0">
                      <tr>
                        <td className="py-2 px-2" colSpan={9}>Total dibayarkan ({positive.length} orang)</td>
                        <td className="py-2 px-2 text-right font-mono text-emerald-700">{rupiah(positive.reduce((a, x) => a + x.total_amount, 0))}</td>
                        <td colSpan={2}></td>
                      </tr>
                    </tfoot>
                  )}
                </table>
              </div>
            </>
          )}
        </div>
      </div>
      {detail && p && <IncentiveLinesModal period={p.period} rep={detail} onClose={() => setDetail(null)} />}
      {paying && p && <PayModal period={p} payouts={payouts} onClose={() => setPaying(false)} onDone={() => { setPaying(false); refresh(); }} />}
    </div>
  );
}
