"use client";

import React, { Fragment, useState } from "react";
import Link from "next/link";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, Calculator, FileSpreadsheet, Lock, Wallet, Printer, X, AlertTriangle } from "lucide-react";
import { api } from "@/lib/api";
import { levelOf, periodLabel, rupiah, thisPeriod } from "@/components/sales/incentiveShared";
import { IncentiveLinesModal, printIncentiveSlip } from "@/components/sales/IncentiveParts";

const errMsg = (e: any) => e?.response?.data?.message || e?.message || "Gagal";
const today = () => `${thisPeriod()}-${String(new Date().getDate()).padStart(2, "0")}`;
const shiftMonth = (p: string, n: number) => {
  const [y, m] = p.split("-").map(Number);
  const d = new Date(y, m - 1 + n, 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
};

const INDENT = 28;

/** Urutkan sesuai tim: manager, lalu SPV-nya, lalu sales-nya.
 *  trail[i] = garis di kolom i masih berlanjut ke baris bawah (masih ada saudara berikutnya). */
function teamOrder(rows: any[]) {
  const ids = new Set(rows.map((r) => r.id));
  const out: any[] = [];
  const seen = new Set<string>();
  const add = (r: any, trail: boolean[]) => {
    if (seen.has(r.id)) return;
    seen.add(r.id);
    out.push({ ...r, trail });
    const kids = rows.filter((c) => c.parent_id === r.id && !seen.has(c.id));
    kids.forEach((c, i) => add(c, [...trail, i < kids.length - 1]));
  };
  rows.filter((r) => !r.parent_id || !ids.has(r.parent_id)).forEach((r) => add(r, []));
  return out;
}

/** Garis penghubung atasan ke bawahan: siku melengkung dengan panah kecil di ujungnya. */
function TreeLines({ trail }: { trail: boolean[] }) {
  return (
    <span aria-hidden="true" className="pointer-events-none">
      {trail.map((more, i) => {
        const left = 20 + i * INDENT;
        const own = i === trail.length - 1;
        return (
          <Fragment key={i}>
            {more && <span className="absolute -top-px -bottom-px border-l-[1.5px] border-slate-300" style={{ left }} />}
            {own && (
              <>
                <span className="absolute -top-px h-[calc(50%+1.75px)] border-l-[1.5px] border-b-[1.5px] border-slate-300 rounded-bl-lg" style={{ left, width: INDENT - 12 }} />
                <svg className="absolute top-1/2 -translate-y-1/2 text-slate-400" style={{ left: left + INDENT - 17 }} width="6" height="8" viewBox="0 0 6 8" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M1.5 1 4.75 4 1.5 7" />
                </svg>
              </>
            )}
          </Fragment>
        );
      })}
    </span>
  );
}

function PayModal({ periodId, period, unpaid, onClose, onDone }: { periodId: string; period: string; unpaid: any[]; onClose: () => void; onDone: () => void }) {
  const [picked, setPicked] = useState<Set<string>>(new Set(unpaid.map((p) => p.id)));
  const [method, setMethod] = useState("KAS");
  const [accountId, setAccountId] = useState("");
  const [date, setDate] = useState(today());
  const { data: accounts = [] } = useQuery({
    queryKey: ["cash-bank-accounts"],
    queryFn: async () => ((await api.get("/accounting/accounts")).data?.data || []).filter((a: any) => !a.is_header && (a.subtype === "CASH_BANK" || (a.code && a.code.startsWith("1-11")))),
  });
  const pay = useMutation({
    mutationFn: async () => api.post(`/sales-incentive/periods/${periodId}/pay`, {
      payment_method: method, account_id: accountId || null, date, rep_ids: Array.from(picked),
    }),
    onSuccess: (r) => { alert(r.data?.message); onDone(); },
    onError: (e) => alert(errMsg(e)),
  });
  const total = unpaid.filter((p) => picked.has(p.id)).reduce((a, p) => a + p.incentive, 0);
  const toggle = (id: string) => { const s = new Set(picked); if (s.has(id)) s.delete(id); else s.add(id); setPicked(s); };
  const cls = "w-full h-8 px-2 rounded border border-slate-300 bg-white";
  return (
    <div className="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4">
      <div className="bg-white rounded-xl shadow-2xl w-full max-w-lg text-xs">
        <div className="flex items-center px-4 py-3 border-b border-slate-200">
          <div className="font-bold text-sm">Bayar Insentif {periodLabel(period)}</div>
          <button aria-label="Tutup" onClick={onClose} className="ml-auto p-1 rounded hover:bg-slate-100"><X className="w-4 h-4" /></button>
        </div>
        <div className="p-4 space-y-3">
          <div className="max-h-56 overflow-auto border border-slate-200 rounded">
            {unpaid.map((p) => (
              <label key={p.id} className="flex items-center gap-2 px-2 py-1.5 border-b border-slate-100 cursor-pointer hover:bg-slate-50">
                <input type="checkbox" checked={picked.has(p.id)} onChange={() => toggle(p.id)} />
                <span className="font-semibold">{p.name}</span>
                <span className="text-slate-500">{levelOf(p.level).label}</span>
                <span className="ml-auto font-mono">{rupiah(p.incentive)}</span>
              </label>
            ))}
          </div>
          <div className="grid grid-cols-3 gap-2">
            <label className="block"><span className="font-semibold">Cara bayar</span>
              <select value={method} onChange={(e) => setMethod(e.target.value)} className={cls}>
                <option value="KAS">Kas</option><option value="TRANSFER">Transfer Bank</option>
              </select>
            </label>
            <label className="block"><span className="font-semibold">Dari akun</span>
              <select value={accountId} onChange={(e) => setAccountId(e.target.value)} className={cls}>
                <option value="">Otomatis ({method === "KAS" ? "Kas Besar" : "Bank"})</option>
                {accounts.map((a: any) => <option key={a.id} value={a.id}>{a.code} {a.name}</option>)}
              </select>
            </label>
            <label className="block"><span className="font-semibold">Tanggal</span>
              <input type="date" value={date} onChange={(e) => setDate(e.target.value)} className={cls} />
            </label>
          </div>
          <button disabled={!picked.size || pay.isPending} onClick={() => pay.mutate()}
            className="w-full h-9 bg-emerald-600 hover:bg-emerald-700 text-white font-semibold rounded disabled:opacity-50">
            {pay.isPending ? "Memproses..." : `Bayar ${rupiah(total)} ke ${picked.size} orang`}
          </button>
          <p className="text-[11px] text-slate-500 text-center">Jurnal Biaya Komisi dibuat otomatis.</p>
        </div>
      </div>
    </div>
  );
}

export default function IncentiveMonthlyPage() {
  const qc = useQueryClient();
  const [period, setPeriod] = useState(thisPeriod());
  const [detail, setDetail] = useState<any>(null);
  const [paying, setPaying] = useState(false);

  const { data, isLoading, error } = useQuery({
    queryKey: ["incentive-achievement", period],
    queryFn: async () => (await api.get(`/sales-incentive/achievement?period=${period}`)).data?.data,
  });
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["incentive-achievement"] });
    qc.invalidateQueries({ queryKey: ["incentive-lines"] });
    qc.invalidateQueries({ queryKey: ["sales-commissions"] });
  };

  const calculate = useMutation({
    mutationFn: async () => api.post("/sales-incentive/periods/calculate", { period }),
    onError: (e) => alert(errMsg(e)),
    onSettled: refresh,
  });
  // Kunci permanen. Server menolak bila datanya berubah sejak terakhir dihitung.
  const lock = useMutation({
    mutationFn: async () => api.post(`/sales-incentive/periods/${data.period_id}/approve`),
    onError: (e) => alert(errMsg(e)),
    onSettled: refresh,
  });
  const exportPayroll = async () => {
    try {
      const url = URL.createObjectURL((await api.get(`/sales-incentive/periods/${data.period_id}/export`, { responseType: "blob" })).data);
      const a = document.createElement("a");
      a.href = url;
      a.download = `Payroll_Insentif_${period}.xlsx`;
      a.click();
      URL.revokeObjectURL(url);
    } catch { alert("Gagal mengunduh file Excel"); }
  };

  const minusOf = (r: any) => (r.return_amount || 0) + (r.overdue_amount || 0) + (r.refund_amount || 0) + (r.carry_amount || 0);
  const rows = teamOrder(((data?.rows || []) as any[]).filter((r) => r.is_active || r.personal_base || r.incentive));
  const locked = data?.status === "DISETUJUI" || data?.status === "DIBAYAR";
  const ended = !!data?.month_ended;
  const receivers = rows.filter((r) => r.incentive > 0);
  const unpaid = receivers.filter((r) => !r.payment_no);
  const total = receivers.reduce((a, r) => a + r.incentive, 0);
  const warning = data?.notes || "";
  const draft = data?.status === "DRAFT";
  const jam = (d?: string) => (d ? new Date(d).toLocaleString("id-ID", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" }) : "");

  const status = !data ? "" : locked ? `${data.status === "DIBAYAR" ? "Sudah dibayar" : unpaid.length ? "Terkunci, belum dibayar" : "Terkunci"}${data.lock?.approved_at ? `. Dikunci ${data.lock.approved_name} ${jam(data.lock.approved_at)}` : ""}`
    : draft ? `DRAFT, dihitung ${jam(data.lock?.calculated_at)}${ended ? "" : ". Bisa dikunci setelah bulan berakhir"}` : ended ? "Belum dihitung" : "Bulan masih berjalan, angka bisa berubah";

  return (
    <div className="flex flex-col h-full min-h-0 gap-2 text-xs">
      <div className="shrink-0 flex flex-wrap items-center gap-3 bg-white border border-slate-200 rounded-lg p-3">
        <div className="flex items-center gap-1">
          <button aria-label="Bulan sebelumnya" onClick={() => setPeriod(shiftMonth(period, -1))} className="p-1.5 rounded border border-slate-300 hover:bg-slate-50"><ChevronLeft className="w-4 h-4" /></button>
          <input type="month" aria-label="Bulan" value={period} max={thisPeriod()} onChange={(e) => e.target.value && setPeriod(e.target.value)} className="h-8 px-2 rounded border border-slate-300 font-semibold" />
          <button aria-label="Bulan berikutnya" disabled={period >= thisPeriod()} onClick={() => setPeriod(shiftMonth(period, 1))} className="p-1.5 rounded border border-slate-300 hover:bg-slate-50 disabled:opacity-40"><ChevronRight className="w-4 h-4" /></button>
        </div>
        <div>
          <div className="text-lg font-bold text-emerald-700 leading-tight">{data ? rupiah(total) : "-"}</div>
          <div className="text-[11px] text-slate-500">Total insentif untuk {receivers.length} orang</div>
        </div>
        <div className="ml-auto flex items-center gap-2">
          <span className="text-slate-600">{status}</span>
          {data && !locked && (
            <button onClick={() => calculate.mutate()} disabled={calculate.isPending || lock.isPending}
              className="h-8 px-3 border border-slate-300 rounded bg-white hover:bg-slate-50 font-semibold flex items-center gap-1.5 disabled:opacity-50">
              <Calculator className="w-4 h-4" />{calculate.isPending ? "Menghitung..." : draft ? "Hitung Ulang" : "Hitung Komisi"}
            </button>
          )}
          {draft && ended && (
            <button onClick={() => confirm(`Kunci insentif ${periodLabel(period)}?\n\nSetelah dikunci, angka dan targetnya tidak bisa diubah lagi, termasuk oleh Admin.${warning ? `\n\nPerhatikan: ${warning}` : ""}`) && lock.mutate()} disabled={lock.isPending || calculate.isPending}
              className="h-8 px-4 bg-emerald-600 hover:bg-emerald-700 text-white rounded font-semibold flex items-center gap-1.5 disabled:opacity-50">
              <Lock className="w-4 h-4" />{lock.isPending ? "Memproses..." : "Kunci"}
            </button>
          )}
          {locked && (
            <button onClick={exportPayroll} className="h-8 px-3 border border-slate-300 rounded bg-white hover:bg-slate-50 font-semibold flex items-center gap-1.5">
              <FileSpreadsheet className="w-4 h-4" />Export Payroll
            </button>
          )}
          {data?.status === "DISETUJUI" && ended && unpaid.length > 0 && (
            <button onClick={() => setPaying(true)} className="h-8 px-4 bg-emerald-600 hover:bg-emerald-700 text-white rounded font-semibold flex items-center gap-1.5">
              <Wallet className="w-4 h-4" />Bayar
            </button>
          )}
        </div>
      </div>


      {warning && (
        <div className="shrink-0 bg-amber-50 border border-amber-200 text-amber-800 rounded-lg p-2 flex items-center gap-1.5">
          <AlertTriangle className="w-4 h-4 shrink-0" />
          <span>{warning} {!locked && <><Link href="/sales/incentive/customers?unassigned=1" className="underline font-semibold">Atur sales pelanggan</Link>{" atau "}<Link href="/sales/incentive/targets" className="underline font-semibold">isi target</Link></>}</span>
        </div>
      )}

      <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded-lg overflow-auto">
        <table className="w-full text-left border-collapse [&_td]:whitespace-nowrap">
          <thead className="bg-slate-100 text-slate-700 sticky top-0 z-10">
            <tr>
              <th className="py-2 px-3">Nama</th>
              <th className="py-2 px-3 text-right">Omzet Lunas</th>
              <th className="py-2 px-3">Pencapaian</th>
              <th className="py-2 px-3 text-right">Insentif</th>
              <th className="py-2 px-3 text-right">Bonus Omzet</th>
              <th className="py-2 px-3 text-right">Outlet Baru</th>
              <th className="py-2 px-3 text-right">Potongan</th>
              <th className="py-2 px-3 text-right">Diterima</th>
              <th className="py-2 px-3">Status</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {isLoading ? <tr><td colSpan={9} className="py-10 text-center text-slate-400">Menghitung...</td></tr>
              : error ? <tr><td colSpan={9} className="py-10 text-center text-rose-600">{errMsg(error)}</td></tr>
              : rows.length === 0 ? <tr><td colSpan={9} className="py-10 text-center text-slate-400">Belum ada sales. Tambahkan di Master Sales.</td></tr>
              : rows.map((r) => {
                const lead = r.level !== "SALES"; // SPV / Manager dinilai dari omzet timnya
                const target = lead ? r.team_target : r.target, base = lead ? r.team_base : r.personal_base;
                const pct = Math.max(0, Number(lead ? r.team_pct : r.achievement_pct) || 0);
                const rate = lead ? [r.team_rate, r.team_bonus_rate] : [r.sales_rate, r.sales_bonus_rate];
                const outlets = lead ? r.team_outlet_count : r.outlet_count;
                const why = [r.return_amount && "retur barang", r.overdue_amount && "ganti faktur belum lunas", r.refund_amount && "penggantian dikembalikan", r.carry_amount && "minus bulan lalu"].filter(Boolean).join(", ");
                const minus = minusOf(r);
                return (
                  <tr key={r.id} className="hover:bg-slate-50 cursor-pointer" onClick={() => setDetail(r)} title="Klik untuk melihat rincian">
                    <td className="relative py-2 px-3" style={{ paddingLeft: 12 + r.trail.length * INDENT }}>
                      <TreeLines trail={r.trail} />
                      <span className="font-semibold text-slate-800">{r.name}</span>
                      <span className="ml-1.5 text-slate-500">{levelOf(r.level).label}{r.territory_name ? ` • ${r.territory_name}` : ""}</span>
                    </td>
                    <td className="py-2 px-3 text-right">
                      <div className="font-mono">{rupiah(base)}</div>
                      {lead && r.personal_base !== 0 && <div className="text-[11px] text-slate-500">Jual sendiri {rupiah(r.personal_base)}</div>}
                      {!lead && r.return_base < 0 && <div className="text-[11px] text-rose-600">Sudah dikurangi retur {rupiah(-r.return_base)}</div>}
                    </td>
                    <td className="py-2 px-3">
                      {target > 0 ? (
                        <div className="flex items-center gap-2" title={`Target ${rupiah(target)}`}>
                          <div className="w-20 h-1.5 bg-slate-200 rounded overflow-hidden"><div className={`h-full ${pct >= 100 ? "bg-emerald-500" : "bg-sky-500"}`} style={{ width: `${Math.min(100, Math.max(0, pct))}%` }} /></div>
                          <span>{pct.toLocaleString("id-ID", { maximumFractionDigits: 1 })}%</span>
                        </div>
                      ) : <span className={base > 0 ? "text-amber-700 font-semibold" : "text-slate-400"}>Target belum diisi</span>}
                    </td>
                    <td className="py-2 px-3 text-right"><div className="font-mono">{rupiah((r.sales_amount || 0) + (r.override_amount || 0))}</div>{target > 0 && <div className="text-[11px] text-slate-500">{Number(rate[0]) || 0}%</div>}</td>
                    <td className="py-2 px-3 text-right"><div className="font-mono">{r.bonus_amount ? rupiah(r.bonus_amount) : "-"}</div>{Number(rate[1]) > 0 && <div className="text-[11px] text-slate-500">{Number(rate[1])}%</div>}</td>
                    <td className="py-2 px-3 text-right"><div className="font-mono">{r.outlet_amount ? rupiah(r.outlet_amount) : "-"}</div><div className="text-[11px] text-slate-500">{lead ? `${outlets || 0} outlet tim` : `${outlets || 0} dari ${r.outlet_target || 0}`}</div></td>
                    <td className={`py-2 px-3 text-right ${minus < 0 ? "text-rose-600" : "text-slate-500"}`}>
                      <div className="font-mono">{minus ? rupiah(minus) : "-"}</div>
                      {why && <div className="text-[11px]">{why}</div>}
                    </td>
                    <td className={`py-2 px-3 text-right font-mono font-bold ${r.incentive < 0 ? "text-rose-600" : "text-emerald-700"}`}>{rupiah(r.incentive)}</td>
                    <td className="py-2 px-3">
                      <div className="flex items-center gap-2">
                        {r.payment_no ? <span className="text-emerald-700 font-semibold">Dibayar {r.payment_no}</span>
                          : r.incentive < 0 ? <span className="text-rose-600">Tidak dibayar, dipotong dari insentif bulan depan</span>
                          : locked && r.incentive > 0 ? <span className="text-slate-500">Belum dibayar</span> : <span className="text-slate-400">-</span>}
                        {locked && r.incentive !== 0 && (
                          <button aria-label={`Cetak slip ${r.name}`} title="Cetak slip" onClick={(e) => { e.stopPropagation(); printIncentiveSlip(`/sales-incentive/periods/${data.period_id}/slip/${r.id}`); }}
                            className="p-1 text-slate-600 hover:bg-slate-200 rounded"><Printer className="w-3.5 h-3.5" /></button>
                        )}
                      </div>
                    </td>
                  </tr>
                );
              })}
          </tbody>
        </table>
      </div>
      <div className="shrink-0 text-[11px] text-slate-500">
        Omzet = faktur yang lunas di bulan ini, tanpa PPN dan ongkir, dikurangi retur. Klik nama untuk rincian. Atasan dan wilayah diatur di <Link href="/master/sales-reps" className="text-sky-600 underline">Master Sales</Link>.
      </div>

      {detail && <IncentiveLinesModal period={period} rep={detail} onClose={() => setDetail(null)} />}
      {paying && data?.period_id && <PayModal periodId={data.period_id} period={period} unpaid={unpaid} onClose={() => setPaying(false)} onDone={() => { setPaying(false); refresh(); }} />}
    </div>
  );
}
