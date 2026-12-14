"use client";

// Dashboard akun Sales / SPV / Manager. Isi dan urutannya sama dengan menu Dashboard di aplikasi HP.
// Batas data (sendiri / tim) ditentukan server lewat Master Sales.

import React, { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import {
  Award, ChevronLeft, ChevronRight, Crown, Flag, Gem, Lock, Medal, Phone, Printer, Search, Sparkles, Trophy,
  type LucideIcon,
} from "lucide-react";
import { Bar, BarChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { api } from "@/lib/api";
import { LinesTable, payoutParts, printIncentiveSlip } from "./IncentiveParts";
import { levelOf, periodLabel, rupiah, thisPeriod } from "./incentiveShared";
import { VisitHistoryModal } from "./VisitHistoryModal";

const num = (v: any) => Number(v) || 0;
const pctText = (v: number) => `${num(v).toLocaleString("id-ID", { maximumFractionDigits: 2 })}%`;
const tgl = (d?: string) => (d ? new Date(d).toLocaleDateString("id-ID", { day: "2-digit", month: "short", year: "numeric" }) : "-");
const singkat = (v: number) => new Intl.NumberFormat("id-ID", { notation: "compact", maximumFractionDigits: 1 }).format(v);
const shift = (p: string, n: number) => {
  const [y, m] = p.split("-").map(Number);
  const d = new Date(y, m - 1 + n, 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
};
const errText = (e: any) => e?.response?.data?.message || e?.message || "Gagal memuat data";

const Card = ({ title, right, children, className = "" }: { title?: string; right?: React.ReactNode; children: React.ReactNode; className?: string }) => (
  <div className={`bg-white rounded-2xl border border-slate-200/80 shadow-sm p-4 ${className}`}>
    {title && (
      <div className="flex items-center justify-between gap-2 mb-3">
        <h3 className="font-bold text-slate-800 text-sm">{title}</h3>
        {right}
      </div>
    )}
    {children}
  </div>
);
const Empty = ({ children }: { children: React.ReactNode }) => <div className="py-8 text-center text-slate-500 text-xs">{children}</div>;
const Failed = ({ error, retry }: { error: any; retry: () => void }) => (
  <Card>
    <Empty>
      {errText(error)}
      <div className="mt-3"><button onClick={retry} className="px-3 py-1.5 rounded-lg border border-slate-300 font-semibold hover:bg-slate-50">Coba lagi</button></div>
    </Empty>
  </Card>
);
const LevelChip = ({ level }: { level?: string }) => {
  const l = levelOf(level);
  return <span className={`px-1.5 py-0.5 rounded border text-[10px] font-bold ${l.cls}`}>{l.label}</span>;
};
const Meter = ({ pct, tall }: { pct: number; tall?: boolean }) => (
  <div className={`${tall ? "h-2.5" : "h-1.5"} rounded-full bg-slate-200 overflow-hidden`}>
    <div className={`h-full rounded-full ${pct >= 100 ? "bg-emerald-600" : "bg-emerald-500"}`} style={{ width: `${Math.min(100, Math.max(0, pct))}%` }} />
  </div>
);

function MineTeam({ team, onChange }: { team: boolean; onChange: (v: boolean) => void }) {
  return (
    <div className="inline-flex rounded-lg border border-slate-300 bg-white overflow-hidden">
      {([[false, "Saya"], [true, "Tim"]] as const).map(([v, label]) => (
        <button key={label} aria-pressed={team === v} onClick={() => onChange(v)} className={`px-3 py-1.5 font-semibold ${team === v ? "bg-emerald-600 text-white" : "text-slate-600 hover:bg-slate-50"}`}>{label}</button>
      ))}
    </div>
  );
}

function PeriodPicker({ period, onPick }: { period: string; onPick: (p: string) => void }) {
  const now = thisPeriod();
  return (
    <div className="inline-flex items-center rounded-lg border border-slate-300 bg-white">
      <button title="Bulan sebelumnya" onClick={() => onPick(shift(period, -1))} className="p-1.5 hover:bg-slate-50"><ChevronLeft className="w-4 h-4" /></button>
      <input type="month" aria-label="Bulan" value={period} max={now} onChange={(e) => e.target.value && e.target.value <= now && onPick(e.target.value)} className="px-1 py-1 font-bold text-slate-700 outline-none bg-transparent" />
      <button title="Bulan berikutnya" disabled={period >= now} onClick={() => onPick(shift(period, 1))} className="p-1.5 hover:bg-slate-50 disabled:opacity-30"><ChevronRight className="w-4 h-4" /></button>
    </div>
  );
}

// ───────── Ringkasan ─────────
function Stat({ label, value, sub, warn }: { label: string; value: string; sub?: string; warn?: boolean }) {
  return (
    <Card>
      <p className="text-xs font-semibold text-slate-500">{label}</p>
      <div className="text-lg font-bold text-slate-900 mt-1">{value}</div>
      {sub && <p className={`text-[11px] mt-0.5 ${warn ? "text-rose-600 font-semibold" : "text-slate-500"}`}>{sub}</p>}
    </Card>
  );
}

function Achievement({ title, a }: { title: string; a: any }) {
  return (
    <Card title={title} right={a.target > 0 && <span className="text-lg font-black text-emerald-700">{pctText(a.pct)}</span>}>
      <Meter pct={a.pct} tall />
      <div className="flex justify-between gap-3 mt-2">
        <div><div className="text-slate-500">Sudah tercapai</div><div className="font-bold text-sm">{rupiah(a.base)}</div></div>
        <div className="text-right"><div className="text-slate-500">Target</div><div className="font-bold text-sm">{a.target > 0 ? rupiah(a.target) : "Belum diatur"}</div></div>
      </div>
      {a.target > 0 && <p className="mt-2 text-slate-600">{a.remaining > 0 ? `Kurang ${rupiah(a.remaining)} lagi untuk mencapai target.` : "Target sudah tercapai."}</p>}
    </Card>
  );
}

const Rows = ({ rows, empty }: { rows: any[]; empty: string }) =>
  rows.length === 0 ? <Empty>{empty}</Empty> : (
    <div className="divide-y divide-slate-100">
      {rows.map((r, i) => (
        <div key={i} className="py-2 flex items-center gap-3">
          <div className="min-w-0 flex-1"><div className="font-semibold text-slate-800 truncate">{r.name}</div><div className="text-[11px] text-slate-500">{r.sub}</div></div>
          <div className="font-bold text-slate-800 whitespace-nowrap">{r.value}</div>
        </div>
      ))}
    </div>
  );

function Overview({ d, team }: { d: any; team: boolean }) {
  const growth = num(d.prev_sales?.amount) > 0 ? ((num(d.sales.amount) - num(d.prev_sales.amount)) / num(d.prev_sales.amount)) * 100 : null;
  return (
    <div className="space-y-3">
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
        {d.achievement && <Achievement title="Pencapaian saya" a={d.achievement} />}
        {d.team_achievement && <Achievement title="Pencapaian tim (termasuk saya)" a={d.team_achievement} />}
      </div>
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        <Stat label="Penjualan bulan ini" value={rupiah(d.sales.amount)} sub={`${d.sales.count} faktur${growth === null ? "" : ` • ${growth >= 0 ? "naik" : "turun"} ${pctText(Math.abs(Math.round(growth)))} dari bulan lalu`}`} />
        <Stat label="Pesanan bulan ini" value={`${d.orders.count} pesanan`} sub={`${d.orders_waiting} menunggu Admin • ${d.orders_running} sedang diproses`} />
        <Stat label="Tagihan belum lunas" value={rupiah(d.receivables.total)} sub={d.receivables.overdue_count > 0 ? `${d.receivables.overdue_count} lewat tempo, ${rupiah(d.receivables.overdue)}` : `${d.receivables.count} faktur`} warn={d.receivables.overdue_count > 0} />
        <Stat label="Pelanggan" value={`${d.customers.total} pelanggan`} sub={`${d.customers.active} membeli bulan ini`} />
      </div>
      <div className="grid grid-cols-1 xl:grid-cols-3 gap-3">
        <Card title="Penjualan dan omzet lunas 6 bulan" className="xl:col-span-2">
          <div className="h-64">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={d.chart.map((x: any) => ({ ...x, label: periodLabel(x.period).split(" ")[0].slice(0, 3) }))} barGap={2}>
                <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="#e2e8f0" />
                <XAxis dataKey="label" tickLine={false} axisLine={false} fontSize={11} />
                <YAxis tickFormatter={singkat} tickLine={false} axisLine={false} fontSize={11} width={54} />
                <Tooltip formatter={(v: any) => rupiah(num(v))} labelFormatter={(_, p: any) => periodLabel(p?.[0]?.payload?.period || "")} />
                <Legend wrapperStyle={{ fontSize: 11 }} />
                <Bar dataKey="sales" name="Penjualan" fill="#0284c7" radius={[4, 4, 0, 0]} maxBarSize={28} />
                <Bar dataKey="paid" name="Omzet lunas" fill="#059669" radius={[4, 4, 0, 0]} maxBarSize={28} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </Card>
        <Card title="Jatuh tempo 7 hari ke depan dan yang sudah lewat">
          <div className="max-h-64 overflow-y-auto">
            <Rows empty="Tidak ada tagihan yang mendesak" rows={d.due_receivables.map((x: any) => ({
              name: x.customer_name, value: rupiah(x.remaining),
              sub: <>{x.invoice_no}{team && x.sales_name ? ` • ${x.sales_name}` : ""} • <span className={x.days < 0 ? "text-rose-600 font-semibold" : ""}>{x.days < 0 ? `lewat ${-x.days} hari` : x.days === 0 ? "hari ini" : `${x.days} hari lagi`}</span></>,
            }))} />
          </div>
        </Card>
      </div>
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-3">
        <Card title="Pelanggan teratas"><Rows empty="Belum ada penjualan" rows={d.top_customers.map((x: any) => ({ name: x.name, sub: `${x.qty} faktur`, value: rupiah(x.amount) }))} /></Card>
        <Card title="Produk terlaris"><Rows empty="Belum ada penjualan" rows={d.top_products.map((x: any) => ({ name: x.name, sub: `${num(x.qty).toLocaleString("id-ID")} terjual`, value: rupiah(x.amount) }))} /></Card>
        <Card title="Penjualan terakhir" right={<Link href="/sales/invoices" className="text-emerald-700 font-semibold hover:underline">Lihat semua</Link>}>
          <Rows empty="Belum ada penjualan" rows={d.recent_sales.map((x: any) => ({ name: x.customer_name || "-", sub: `${x.invoice_no} • ${tgl(x.date)}${team && x.sales_name ? ` • ${x.sales_name}` : ""}`, value: rupiah(x.total_amount) }))} />
        </Card>
      </div>
    </div>
  );
}

// ───────── Pencapaian ─────────
const RANKS: { name: string; icon: LucideIcon; from: string; to: string }[] = [
  { name: "Perunggu", icon: Medal, from: "#9A5B2B", to: "#C07A45" },
  { name: "Perak", icon: Award, from: "#475569", to: "#7C8CA1" },
  { name: "Emas", icon: Trophy, from: "#A16207", to: "#CA8A04" },
  { name: "Platinum", icon: Gem, from: "#0369A1", to: "#0891B2" },
  { name: "Berlian", icon: Crown, from: "#6D28D9", to: "#A855F7" },
];

function AchievementTab({ me, period, onPick }: { me: any; period: string; onPick: (p: string) => void }) {
  const rep = me.rep || {}, p = me.payout || {}, lines: any[] = me.lines || [];
  const locked = me.status === "DISETUJUI" || me.status === "DIBAYAR";
  const ended = !!me.month_ended;
  // goal dihitung server: Sales = omzet sendiri, SPV / Manager = omzet tim (sama dengan aplikasi HP)
  const goal = me.goal || {}, mine = goal.team ? " tim" : "";
  const target = num(goal.target), base = num(goal.base), pct = num(goal.pct), total = num(p.total_amount);
  const ranks = target > 0
    ? (goal.tiers || []).map((t: any, i: number) => ({ ...(RANKS[i] || { name: `Level ${i + 1}`, icon: Sparkles, from: RANKS[4].from, to: RANKS[4].to }), min: num(t.min_pct), rate: num(t.rate), bonus: num(t.bonus), sum: +(num(t.rate) + num(t.bonus)).toFixed(3) }))
    : [];
  const passed = (r: any) => base > (target * r.min) / 100 + 0.005; // harus lebih dari batasnya
  const reached = ranks.filter(passed).length;
  const rank = reached > 0 ? ranks[reached - 1] : null;
  const next = ranks.find((r: any) => !passed(r));
  const parts = payoutParts(p);
  const now = new Date();
  const daysLeft = new Date(now.getFullYear(), now.getMonth() + 1, 0).getDate() - now.getDate() + 1;
  const status = me.status === "DIBAYAR" || p.payment_no ? `Sudah dibayar ${p.payment_no || ""}`
    : locked ? (total > 0 ? "Sudah final, menunggu pembayaran" : "Sudah final")
    : ended ? (total === 0 ? "Tidak ada insentif di bulan ini" : "Menunggu dikunci admin")
    : "Bulan berjalan, angka masih bisa bertambah";
  const RankIcon = rank?.icon || Flag;
  const trend: any[] = me.trend || [];
  const maxTrend = Math.max(1, ...trend.map((t) => num(t.base)));

  return (
    <div className="grid grid-cols-1 xl:grid-cols-2 gap-3 items-start">
      <div className="space-y-3">
        <div className="rounded-2xl p-5 text-white" style={{ background: `linear-gradient(135deg, ${rank?.from || "#00764B"}, ${rank?.to || "#00A066"})` }}>
          <div className="flex items-start gap-4">
            <div className="flex-1 min-w-0">
              <div className="font-bold text-base">{rep.name}</div>
              <div>{levelOf(rep.level).label}{me.parent_name ? ` • Atasan ${me.parent_name}` : ""}</div>
              {ranks.length > 0 && <div className="mt-3 inline-flex items-center gap-1.5 bg-white/20 rounded-full px-3 py-1 font-bold"><RankIcon className="w-4 h-4" />{rank ? `Level ${rank.name}` : "Belum ada level"}</div>}
            </div>
            {target > 0 && (
              <div className="relative w-20 h-20 shrink-0">
                <svg viewBox="0 0 80 80" className="w-20 h-20 -rotate-90">
                  <circle cx="40" cy="40" r="34" fill="none" stroke="rgba(255,255,255,.25)" strokeWidth="8" />
                  <circle cx="40" cy="40" r="34" fill="none" stroke="#fff" strokeWidth="8" strokeLinecap="round" strokeDasharray={`${(Math.min(100, Math.max(0, pct)) / 100) * 213.6} 213.6`} />
                </svg>
                <div className="absolute inset-0 flex flex-col items-center justify-center"><b className="text-lg leading-none">{Math.max(0, Math.round(pct))}%</b><span className="text-[10px]">target</span></div>
              </div>
            )}
          </div>
          <div className="mt-4">{locked ? "Insentif" : "Perkiraan insentif"} {periodLabel(period)}</div>
          <div className="text-3xl font-black">{rupiah(total)}</div>
          <div>{status}</div>
        </div>
        {total < 0 && <div className="rounded-xl bg-rose-50 text-rose-700 p-3">Minus tidak perlu Anda bayar. Jumlah ini dipotong dari insentif bulan berikutnya.</div>}
        <Card>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            <div><div className="text-slate-500">Target{mine}</div><div className="font-bold text-sm">{target > 0 ? rupiah(target) : "Belum diatur"}</div></div>
            <div><div className="text-slate-500">Sudah tercapai</div><div className="font-bold text-sm">{rupiah(base)}</div></div>
            <div><div className="text-slate-500">Kurang</div><div className="font-bold text-sm">{target > 0 ? (num(goal.remaining) > 0 ? rupiah(goal.remaining) : "Target tercapai") : "-"}</div></div>
            <div><div className="text-slate-500">Insentif + bonus</div><div className="font-bold text-sm">{num(goal.bonus) > 0 ? `${pctText(num(goal.rate))} + ${pctText(num(goal.bonus))}` : pctText(num(goal.rate))}</div></div>
          </div>
          <p className="mt-2 text-slate-500">Dihitung dari faktur yang sudah lunas di bulan ini, tanpa PPN &amp; ongkir, dikurangi retur</p>
          {target <= 0 && <p className="mt-1 text-amber-700">Target belum diisi, jadi insentif omzet belum bisa dihitung. Minta Admin mengisinya.</p>}
        </Card>
        <Card title={`Outlet baru${mine}`} right={<b className="text-lg">{num(goal.outlet_count)}{num(goal.outlet_target) > 0 && <span className="text-slate-500 text-sm">/{num(goal.outlet_target)}</span>}</b>}>
          {goal.team ? <p>Anda mendapat {rupiah(goal.outlet_per_item)} per outlet baru dari bawahan.{num(goal.outlet_amount) > 0 && <> Sekarang <b className="text-emerald-700">{rupiah(goal.outlet_amount)}</b>.</>}</p> : (
            <div className="flex flex-wrap gap-2">
              {(goal.outlet_bonus || []).map((b: any, i: number, all: any[]) => {
                const on = num(goal.outlet_count) >= num(b.count) && (i === all.length - 1 || num(goal.outlet_count) < num(all[i + 1].count));
                return <span key={b.count} className={`rounded-lg border px-3 py-1.5 ${on ? "border-emerald-600 bg-emerald-50 text-emerald-800 font-bold" : "border-slate-200"}`}>{b.count}{i === all.length - 1 ? " atau lebih" : ""} outlet: {rupiah(b.amount)}</span>;
              })}
            </div>
          )}
          {(goal.outlet_names || []).length > 0 && <p className="mt-2 text-slate-500">{goal.outlet_names.join(", ")}</p>}
          <p className="mt-2 text-slate-500">Dihitung setelah faktur pertama outlet itu lunas.</p>
        </Card>
        {!ended && !locked && next && (
          <Card title={`Menuju level ${next.name}`} right={<span className="text-slate-500">{daysLeft} hari lagi</span>}>
            <Meter pct={(base / ((target * next.min) / 100)) * 100} tall />
            <p className="mt-2">Kurang <b>{rupiah((target * next.min) / 100 - base)}</b> omzet lunas lagi. Insentif omzet Anda jadi sekitar <b className="text-emerald-700">{rupiah((target * next.min * next.sum) / 10000)}</b>.</p>
          </Card>
        )}
        {!ended && !locked && !next && rank && <div className="rounded-xl bg-emerald-50 text-emerald-800 p-3">Anda sudah di level tertinggi. Setiap tambahan omzet lunas tetap menambah insentif {pctText(rank.sum)}.</div>}
        {parts.length > 0 && (
          <Card title="Asal insentif">
            {parts.map(([k, v]) => <div key={k} className="flex justify-between py-1"><span>{k}</span><b className={num(v) < 0 ? "text-rose-600" : ""}>{rupiah(num(v))}</b></div>)}
            <div className="flex justify-between border-t border-slate-200 mt-1 pt-2 font-bold"><span>Total</span><span className={total < 0 ? "text-rose-600" : "text-emerald-700"}>{rupiah(total)}</span></div>
          </Card>
        )}
      </div>
      <div className="space-y-3">
        {ranks.length > 0 && (
          <Card title="Level pencapaian">
            <p className="text-slate-500 -mt-2 mb-2">Perkiraan insentif omzet begitu melewati syaratnya</p>
            <div className="space-y-2">
              {ranks.map((r: any, i: number) => ({ r, i })).reverse().map(({ r, i }: any) => {
                const done = i < reached, current = i === reached - 1, amount = (target * r.min) / 100;
                const Icon = done ? r.icon : Lock;
                return (
                  <div key={r.name} className="flex items-center gap-3 rounded-xl border p-2.5" style={current ? { borderColor: r.to, background: `${r.to}1a` } : { borderColor: "#e2e8f0" }}>
                    <div className="w-9 h-9 rounded-full flex items-center justify-center" style={{ background: done ? r.from : "#e2e8f0", color: done ? "#fff" : "#64748b" }}><Icon className="w-4 h-4" /></div>
                    <div className="flex-1"><div className="font-bold">{r.name}{current && " • level Anda"}</div><div className="text-slate-500">{amount > 0 ? `Lebih dari ${pctText(r.min)} target, ${rupiah(amount)}` : "Mulai dari faktur lunas pertama"}</div></div>
                    <div className="text-right"><div>{r.bonus > 0 ? `${pctText(r.rate)} + bonus ${pctText(r.bonus)}` : pctText(r.rate)}</div>{amount > 0 && <div className="font-bold text-emerald-700">{rupiah((amount * r.sum) / 100)}</div>}</div>
                  </div>
                );
              })}
            </div>
          </Card>
        )}
        <Card title={`Omzet lunas${mine} 6 bulan terakhir`}>
          <div className="flex items-end gap-2 h-32">
            {trend.map((t) => (
              <button key={t.period} disabled={t.period === period} onClick={() => onPick(t.period)} title={`${periodLabel(t.period)}: ${rupiah(t.base)}`} className="flex-1 h-full flex flex-col justify-end items-center">
                <span className="text-[10px]">{num(t.base) === 0 ? "" : singkat(num(t.base))}</span>
                <span className={`w-full max-w-10 rounded ${t.period === period ? "bg-emerald-700" : "bg-emerald-300"}`} style={{ height: 2 + 80 * (Math.max(0, num(t.base)) / maxTrend) }} />
                <span className={`mt-1 ${t.period === period ? "font-bold" : "text-slate-500"}`}>{periodLabel(t.period).slice(0, 3)}</span>
              </button>
            ))}
          </div>
        </Card>
      </div>
      <Card title={`Rincian per faktur (${lines.length})`} className="xl:col-span-2"><div className="overflow-x-auto"><LinesTable lines={lines} /></div></Card>
    </div>
  );
}

// ───────── Tim ─────────
function TeamTab({ d }: { d: any }) {
  const members: any[] = d.members || [];
  return (
    <div className="space-y-3">
      {d.team_achievement && <Achievement title={`Tim saya, ${periodLabel(d.period)} (termasuk saya)`} a={d.team_achievement} />}
      <Card title="Pencapaian per anggota">
        <div className="overflow-x-auto">
          <table className="w-full">
            <thead className="text-slate-500 text-left border-b border-slate-200">
              <tr><th className="py-2 pr-3">Nama</th><th className="py-2 px-3 text-right">Penjualan</th><th className="py-2 px-3 text-right">Omzet lunas</th><th className="py-2 px-3 text-right">Target</th><th className="py-2 px-3 w-40">Pencapaian</th><th className="py-2 px-3 text-right">Pelanggan</th><th className="py-2 pl-3 text-right">Piutang</th></tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {members.map((m) => (
                <tr key={m.id}>
                  <td className="py-2 pr-3" style={{ paddingLeft: m.depth * 20 }}><LevelChip level={m.level} /> <b className="ml-1">{m.name}</b>{m.depth === 0 && <span className="text-slate-500"> (saya)</span>}{m.members > 0 && <div className="text-[11px] text-slate-500 mt-0.5">{m.members} bawahan, omzet lunas tim {rupiah(m.team_base)}</div>}</td>
                  <td className="py-2 px-3 text-right whitespace-nowrap">{rupiah(m.sales_amount)}<div className="text-[11px] text-slate-500">{m.sales_count} faktur</div></td>
                  <td className="py-2 px-3 text-right font-bold whitespace-nowrap">{rupiah(m.base)}</td>
                  <td className="py-2 px-3 text-right whitespace-nowrap">{m.target > 0 ? rupiah(m.target) : "-"}</td>
                  <td className="py-2 px-3">{m.target > 0 ? <><Meter pct={m.pct} /><div className="mt-0.5">{pctText(m.pct)}</div></> : "Target belum diatur"}</td>
                  <td className="py-2 px-3 text-right">{m.customers}</td>
                  <td className="py-2 pl-3 text-right whitespace-nowrap">{rupiah(m.outstanding)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}

// ───────── Pelanggan, Tagihan, Slip, Antar Barang ─────────
function CustomersTab({ team }: { team: boolean }) {
  const [q, setQ] = useState("");
  const [visits, setVisits] = useState<{ id: string; name: string } | null>(null);
  const r = useQuery({ queryKey: ["my-customers", team], queryFn: async () => (await api.get(`/sales-incentive/me/customers${team ? "?scope=team" : ""}`)).data?.data || [] });
  if (r.error) return <Failed error={r.error} retry={() => r.refetch()} />;
  const list = ((r.data as any[]) || []).filter((c) => `${c.name} ${c.city} ${c.code}`.toLowerCase().includes(q.toLowerCase()));
  return (
    <Card title={`${list.length} pelanggan`} right={<b>Piutang {rupiah(list.reduce((a, c) => a + num(c.outstanding), 0))}</b>}>
      <label className="flex items-center gap-2 border border-slate-300 rounded-lg px-3 mb-2 max-w-sm"><Search className="w-4 h-4 text-slate-400" /><input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Cari pelanggan" className="flex-1 py-2 outline-none" /></label>
      {r.isLoading ? <Empty>Memuat...</Empty> : list.length === 0 ? <Empty>Belum ada pelanggan. Admin mengatur pelanggan per sales di Insentif Sales &gt; Pelanggan Sales.</Empty> : (
        <div className="divide-y divide-slate-100">
          {list.map((c) => (
            <div key={c.id} className="py-2 flex items-center gap-3">
              <div className="flex-1 min-w-0"><div className="font-bold">{c.name}</div><div className="text-slate-500 truncate">{[c.address, c.city].filter(Boolean).join(", ")}</div>{team && c.sales_name && <div className="text-sky-700">Sales: {c.sales_name}</div>}</div>
              {num(c.outstanding) > 0 && <div className={`text-right font-semibold ${num(c.overdue) > 0 ? "text-rose-600" : ""}`}>Piutang {rupiah(c.outstanding)}{num(c.overdue) > 0 && <div className="text-[11px]">macet {rupiah(c.overdue)}</div>}</div>}
              <div className="text-right text-[11px] text-slate-500 max-w-[260px]">{c.last_visit_at ? <><button onClick={() => setVisits({ id: c.id, name: c.name })} title="Lihat riwayat kunjungan" className="text-sky-700 hover:underline">Dikunjungi {tgl(c.last_visit_at)}</button><div className="truncate" title={c.last_visit_place}>{c.last_visit_place || "Tanpa lokasi"}</div></> : "Belum dikunjungi"}{c.release_in_days != null && c.release_in_days <= 7 && <div className="text-rose-600 font-semibold">Dilepas {c.release_in_days} hari lagi bila tidak dikunjungi</div>}</div>
              {c.phone && <a href={`tel:${c.phone}`} title={c.phone} className="p-2 text-emerald-700 hover:bg-emerald-50 rounded-lg"><Phone className="w-4 h-4" /></a>}
            </div>
          ))}
        </div>
      )}
      {visits && <VisitHistoryModal customer={visits} onClose={() => setVisits(null)} />}
    </Card>
  );
}

function ReceivablesTab({ team }: { team: boolean }) {
  const r = useQuery({ queryKey: ["my-receivables", team], queryFn: async () => (await api.get(`/sales-incentive/me/receivables${team ? "?scope=team" : ""}`)).data?.data });
  if (r.error) return <Failed error={r.error} retry={() => r.refetch()} />;
  const d = r.data as any;
  if (!d) return <Card><Empty>Memuat...</Empty></Card>;
  return (
    <div className="space-y-3">
      <Card>
        <div className="flex flex-wrap items-center gap-6">
          <div><div className="text-slate-500">Total tagihan belum lunas</div><div className="text-2xl font-black">{rupiah(d.total)}</div></div>
          {["0-30 hari", "31-60", "61-90", "91-180", ">180"].map((n, i) => <div key={n}><div className="text-slate-500">{n}</div><div className={`font-bold ${i >= 3 && num(d.buckets?.[i]) > 0 ? "text-rose-600" : ""}`}>{num(d.buckets?.[i]) ? rupiah(d.buckets[i]) : "-"}</div></div>)}
        </div>
        {num(d.overdue) > 0 && d.overdue_enabled && <div className="mt-3 rounded-lg bg-rose-50 text-rose-700 p-2 font-semibold">{rupiah(d.overdue)} belum lunas lebih dari {d.overdue_months} bulan dan harus Anda ganti. Keuangan memotongnya dari insentif.</div>}
      </Card>
      <Card>
        {d.invoices.length === 0 ? <Empty>Tidak ada tagihan</Empty> : (
          <div className="overflow-x-auto">
            <table className="w-full">
              <thead className="text-slate-500 text-left border-b border-slate-200"><tr><th className="py-2 pr-3">Pelanggan</th><th className="py-2 px-3">Faktur</th><th className="py-2 px-3">Tanggal</th><th className="py-2 px-3">Jatuh tempo</th>{team && <th className="py-2 px-3">Sales</th>}<th className="py-2 pl-3 text-right">Sisa</th></tr></thead>
              <tbody className="divide-y divide-slate-100">
                {d.invoices.map((i: any) => (
                  <tr key={i.invoice_no} className={i.overdue ? "bg-rose-50" : ""}>
                    <td className="py-2 pr-3 font-semibold">{i.customer}</td><td className="py-2 px-3 font-mono">{i.invoice_no}</td><td className="py-2 px-3 whitespace-nowrap">{tgl(i.date)} ({i.age_days} hari)</td>
                    <td className={`py-2 px-3 whitespace-nowrap ${i.past_due_days > 0 ? "text-rose-600 font-semibold" : ""}`}>{tgl(i.due_date)}{i.past_due_days > 0 && `, lewat ${i.past_due_days} hari`}</td>
                    {team && <td className="py-2 px-3">{i.sales_name}</td>}<td className="py-2 pl-3 text-right font-bold whitespace-nowrap">{rupiah(i.remaining)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}

function SlipsTab() {
  const r = useQuery({ queryKey: ["my-slips"], queryFn: async () => (await api.get("/sales-incentive/me/slips")).data?.data || [] });
  if (r.error) return <Failed error={r.error} retry={() => r.refetch()} />;
  const list = (r.data as any[]) || [];
  return (
    <Card title="Slip insentif">
      {list.length === 0 ? <Empty>{r.isLoading ? "Memuat..." : "Belum ada slip. Slip muncul setelah insentif bulanan dikunci admin."}</Empty> : (
        <div className="divide-y divide-slate-100">
          {list.map((s) => (
            <div key={s.period_id} className="py-2.5 flex items-center gap-3">
              <div className="flex-1"><div className="font-bold">{periodLabel(s.period)}</div><div className={s.total_amount < 0 ? "text-rose-600" : s.payment_no ? "text-emerald-700" : "text-amber-700"}>{s.total_amount < 0 ? "Minus, dipotong di periode berikutnya" : s.payment_no ? `Dibayar, ${s.payment_no}` : "Sudah final, menunggu pembayaran"}</div></div>
              <b className={s.total_amount < 0 ? "text-rose-600" : ""}>{rupiah(s.total_amount)}</b>
              <button onClick={() => printIncentiveSlip(`/sales-incentive/me/slips/${s.period_id}`)} className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-slate-300 font-semibold hover:bg-slate-50"><Printer className="w-4 h-4" /> Lihat slip</button>
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}

function DeliveriesTab() {
  const [done, setDone] = useState(false);
  const r = useQuery({ queryKey: ["my-deliveries", done], queryFn: async () => (await api.get(`/fulfillment/my-deliveries?tab=${done ? "done" : "shipping"}`)).data?.data || [] });
  if (r.error) return <Failed error={r.error} retry={() => r.refetch()} />;
  const list = (r.data as any[]) || [];
  return (
    <Card title="Barang yang saya antar" right={
      <div className="inline-flex rounded-lg border border-slate-300 overflow-hidden">{([[false, "Antar"], [true, "Selesai"]] as const).map(([v, l]) => <button key={l} aria-pressed={done === v} onClick={() => setDone(v)} className={`px-3 py-1 font-semibold ${done === v ? "bg-emerald-600 text-white" : "text-slate-600"}`}>{l}</button>)}</div>}>
      {!done && <p className="text-slate-500 -mt-1 mb-2">Konfirmasi barang sampai dan foto buktinya dilakukan di aplikasi HP, menu Pesanan &gt; Antar Barang.</p>}
      <Rows empty={r.isLoading ? "Memuat..." : done ? "Belum ada antaran selesai" : "Tidak ada barang yang harus diantar"} rows={list.map((x) => ({ name: x.customer_name, sub: [x.invoice_no, x.delivery_order_no, x.customer_address].filter(Boolean).join(" • "), value: "" }))} />
    </Card>
  );
}

// ───────── Halaman ─────────
export default function SalesDashboard() {
  return <Suspense fallback={null}><SalesDashboardPage /></Suspense>;
}

function SalesDashboardPage() {
  const wanted = useSearchParams().get("tab"); // mis. dari lonceng peringatan: ?tab=tagihan
  const [tab, setTab] = useState("");
  const [period, setPeriod] = useState(thisPeriod());
  const [team, setTeam] = useState(true);
  useEffect(() => {
    if (wanted) setTab(wanted);
  }, [wanted]);

  const sum = useQuery({
    queryKey: ["dashboard-summary", "sales", period, team],
    queryFn: async () => (await api.get(`/dashboard/summary?period=${period}&scope=${team ? "team" : "me"}`)).data?.data,
    placeholderData: keepPreviousData,
  });
  const d = sum.data as any;
  const hasTeam = !!d?.has_team;
  const tabs = [
    ["pencapaian", "Pencapaian"], ["ringkasan", "Ringkasan"], ...(hasTeam ? [["tim", "Tim Saya"]] : []),
    ["pelanggan", "Pelanggan"], ["tagihan", "Tagihan"], ["slip", "Slip"], ["antar", "Antar Barang"],
  ];
  const cur = tabs.some(([k]) => k === tab) ? tab : d?.rep ? "pencapaian" : "ringkasan";
  const me = useQuery({
    queryKey: ["my-incentive", period],
    queryFn: async () => (await api.get(`/sales-incentive/me?period=${period}`)).data?.data,
    enabled: cur === "pencapaian" && !!d?.rep,
  });

  if (sum.error && !d) return <Failed error={sum.error} retry={() => sum.refetch()} />;
  if (!d) return <div className="h-40 bg-slate-200 rounded-2xl animate-pulse" />;

  const needRep = !d.rep && ["pencapaian", "pelanggan", "tagihan", "slip"].includes(cur);

  return (
    <div className="flex flex-col h-full min-h-0 text-xs space-y-3">
      <div className="shrink-0 flex flex-wrap items-center gap-2">
        <div className="mr-auto">
          <h1 className="text-xl font-bold text-slate-800">Dashboard {d.rep ? levelOf(d.rep.level).label : "Sales"}</h1>
          {d.rep && <p className="text-slate-500">{d.rep.name}{d.rep.parent_name ? ` • Atasan ${d.rep.parent_name}` : ""}</p>}
        </div>
        {hasTeam && ["ringkasan", "pelanggan", "tagihan"].includes(cur) && <MineTeam team={team} onChange={setTeam} />}
        {["ringkasan", "pencapaian", "tim"].includes(cur) && <PeriodPicker period={period} onPick={setPeriod} />}
      </div>
      <div className="shrink-0 flex gap-1 border-b border-slate-200 overflow-x-auto overflow-y-hidden">
        {tabs.map(([k, label]) => <button key={k} onClick={() => { setTab(k); if (k === "tim") setTeam(true); }} className={`px-3 py-2 font-semibold whitespace-nowrap border-b-2 -mb-px ${cur === k ? "border-emerald-600 text-emerald-700" : "border-transparent text-slate-500 hover:text-slate-800"}`}>{label}</button>)}
      </div>
      <div className={`flex-1 min-h-0 overflow-y-auto pr-1 space-y-3 ${sum.isPlaceholderData ? "opacity-60" : ""}`}>
        {d.notice && <div className="rounded-xl bg-amber-50 border border-amber-200 text-amber-800 p-3">{d.notice}</div>}
        {needRep ? null : cur === "ringkasan" ? <Overview d={d} team={hasTeam && team} />
          : cur === "pencapaian" ? (me.error ? <Failed error={me.error} retry={() => me.refetch()} /> : me.data ? <AchievementTab me={me.data} period={period} onPick={setPeriod} /> : <Card><Empty>Memuat...</Empty></Card>)
          : cur === "tim" ? <TeamTab d={d} />
          : cur === "pelanggan" ? <CustomersTab team={hasTeam && team} />
          : cur === "tagihan" ? <ReceivablesTab team={hasTeam && team} />
          : cur === "slip" ? <SlipsTab /> : <DeliveriesTab />}
      </div>
    </div>
  );
}
