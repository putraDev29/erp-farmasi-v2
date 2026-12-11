"use client";

import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ChevronLeft, ChevronDown, ChevronRight, Users, AlertTriangle, Smartphone } from "lucide-react";
import { api } from "@/lib/api";
import { levelOf, periodLabel, rupiah, thisPeriod } from "@/components/sales/incentiveShared";
import { IncentiveLinesModal } from "@/components/sales/IncentiveParts";

function Bar({ pct }: { pct: number }) {
  const w = Math.min(100, Math.max(0, pct));
  const color = pct >= 100 ? "bg-emerald-500" : pct >= 80 ? "bg-sky-500" : pct >= 50 ? "bg-amber-500" : "bg-rose-400";
  return (
    <div className="w-24 h-1.5 bg-slate-200 rounded overflow-hidden">
      <div className={`h-full ${color}`} style={{ width: `${w}%` }} />
    </div>
  );
}

function Node({ n, depth, open, toggle, onDetail }: { n: any; depth: number; open: Set<string>; toggle: (id: string) => void; onDetail: (n: any) => void }) {
  const isOpen = open.has(n.id);
  const lv = levelOf(n.level);
  const pct = n.target > 0 ? (n.personal_base / n.target) * 100 : 0;
  const teamPct = n.team_target > 0 ? (n.team_base / n.team_target) * 100 : 0;
  return (
    <>
      <tr className="hover:bg-slate-50 border-b border-slate-100">
        <td className="py-1.5 px-2">
          <div className="flex items-center gap-1" style={{ paddingLeft: depth * 22 }}>
            {n.children.length > 0 ? (
              <button onClick={() => toggle(n.id)} className="p-0.5 rounded hover:bg-slate-200">
                {isOpen ? <ChevronDown className="w-3.5 h-3.5" /> : <ChevronRight className="w-3.5 h-3.5" />}
              </button>
            ) : <span className="w-4.5 inline-block" style={{ width: 18 }} />}
            <span className={`px-1.5 py-0.5 rounded border text-[9px] font-bold ${lv.cls}`}>{lv.label}</span>
            <button onClick={() => onDetail(n)} className="font-semibold text-slate-800 hover:text-sky-700 hover:underline">{n.name}</button>
            {n.has_login && <span title="Punya akun aplikasi HP"><Smartphone className="w-3 h-3 text-slate-400" /></span>}
            {!n.is_active && <span className="text-[9px] text-rose-600 font-bold">NONAKTIF</span>}
            {n.members > 0 && <span className="text-[10px] text-slate-500 flex items-center gap-0.5"><Users className="w-3 h-3" />{n.members}</span>}
          </div>
        </td>
        <td className="py-1.5 px-2 text-slate-600">{n.territory_name || "-"}</td>
        <td className="py-1.5 px-2 text-right">{n.customers}</td>
        <td className="py-1.5 px-2 text-right font-mono">{n.target > 0 ? rupiah(n.target) : "-"}</td>
        <td className="py-1.5 px-2 text-right font-mono">{rupiah(n.personal_base)}</td>
        <td className="py-1.5 px-2">
          {n.target > 0 ? <div className="flex items-center gap-1.5"><Bar pct={pct} /><span className="text-[10px] w-10">{pct.toFixed(0)}%</span></div> : <span className="text-slate-400">-</span>}
        </td>
        <td className="py-1.5 px-2 text-right font-mono">
          {n.members > 0 ? (
            <div>
              {rupiah(n.team_base)}
              {n.team_target > 0 && <div className="text-[9px] text-slate-500">{teamPct.toFixed(0)}% dari {rupiah(n.team_target)}</div>}
            </div>
          ) : "-"}
        </td>
        <td className="py-1.5 px-2 text-right font-mono">
          {rupiah(n.outstanding)}
          {n.overdue > 0 && <div className="text-[9px] text-rose-600 flex items-center justify-end gap-0.5"><AlertTriangle className="w-3 h-3" />macet {rupiah(n.overdue)}</div>}
        </td>
        <td className={`py-1.5 px-2 text-right font-mono font-bold ${n.incentive < 0 ? "text-rose-600" : "text-emerald-700"}`}>{rupiah(n.incentive)}</td>
      </tr>
      {isOpen && n.children.map((c: any) => <Node key={c.id} n={c} depth={depth + 1} open={open} toggle={toggle} onDetail={onDetail} />)}
    </>
  );
}

export default function IncentiveStructurePage() {
  const [period, setPeriod] = useState(thisPeriod());
  const [inactive, setInactive] = useState(false);
  const [open, setOpen] = useState<Set<string> | null>(null);
  const [detail, setDetail] = useState<any>(null);
  const { data, isLoading } = useQuery({
    queryKey: ["incentive-structure", period, inactive],
    queryFn: async () => (await api.get(`/sales-incentive/structure?period=${period}${inactive ? "&inactive=1" : ""}`)).data?.data,
  });
  const roots: any[] = data?.roots || [];
  const all: any[] = [];
  const walk = (n: any) => { all.push(n); n.children.forEach(walk); };
  roots.forEach(walk);
  const openSet = open ?? new Set(all.filter((n) => n.children.length > 0).map((n) => n.id));
  const toggle = (id: string) => { const s = new Set(openSet); s.has(id) ? s.delete(id) : s.add(id); setOpen(s); };
  const total = roots.reduce((a, r) => a + r.team_base, 0);
  const totalInc = all.reduce((a, r) => a + (r.incentive > 0 ? r.incentive : 0), 0);
  const count = (lv: string) => all.filter((n) => n.level === lv).length;

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1.5 text-xs">
      <div className="shrink-0 flex flex-wrap items-center gap-2 border-b border-slate-200 pb-1">
        <button onClick={() => window.history.back()} className="p-1 text-slate-600 hover:text-slate-900 rounded hover:bg-slate-100"><ChevronLeft className="w-5 h-5" /></button>
        <h1 className="text-base font-semibold text-slate-800">Struktur Tim Sales</h1>
        <input type="month" value={period} onChange={(e) => e.target.value && setPeriod(e.target.value)} className="h-7 px-2 rounded border border-slate-300" />
        <label className="flex items-center gap-1 cursor-pointer"><input type="checkbox" checked={inactive} onChange={(e) => setInactive(e.target.checked)} />tampilkan nonaktif</label>
        <button onClick={() => setOpen(new Set(all.map((n) => n.id)))} className="h-7 px-2 border border-slate-300 rounded bg-white">Buka semua</button>
        <button onClick={() => setOpen(new Set())} className="h-7 px-2 border border-slate-300 rounded bg-white">Tutup semua</button>
        <a href="/master/sales-reps" className="ml-auto h-7 px-3 border border-sky-300 text-sky-700 rounded flex items-center hover:bg-sky-50">Atur struktur di Master Sales</a>
      </div>

      <div className="shrink-0 grid grid-cols-2 md:grid-cols-5 gap-2">
        <div className="bg-white border border-slate-200 rounded p-2"><div className="text-slate-500">Periode</div><div className="font-bold">{periodLabel(period)}</div><div className="text-[10px] text-slate-500">{data?.status === "PERKIRAAN" ? "Perkiraan berjalan" : data?.status}</div></div>
        <div className="bg-white border border-slate-200 rounded p-2"><div className="text-slate-500">Tim</div><div className="font-bold">{count("MANAGER")} Manager • {count("SPV")} SPV • {count("SALES")} Sales</div></div>
        <div className="bg-white border border-slate-200 rounded p-2"><div className="text-slate-500">Pembayaran masuk (nilai barang)</div><div className="font-bold font-mono">{rupiah(total)}</div></div>
        <div className="bg-white border border-slate-200 rounded p-2"><div className="text-slate-500">Total insentif</div><div className="font-bold font-mono text-emerald-700">{rupiah(totalInc)}</div></div>
        <div className={`border rounded p-2 ${data?.unassigned_base ? "bg-amber-50 border-amber-200" : "bg-white border-slate-200"}`}>
          <div className="text-slate-500">Pembayaran tanpa sales</div><div className="font-bold font-mono">{rupiah(data?.unassigned_base || 0)}</div>
          {data?.unassigned_base ? <a href="/sales/incentive/customers?unassigned=1" className="text-[10px] text-amber-700 underline">Atur sales pelanggan</a> : null}
        </div>
      </div>

      <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded overflow-auto">
        <table className="w-full text-left border-collapse">
          <thead className="bg-slate-100 text-[11px] text-slate-700 sticky top-0 z-10">
            <tr>
              <th className="py-2 px-2">Nama</th>
              <th className="py-2 px-2">Wilayah</th>
              <th className="py-2 px-2 text-right">Pelanggan</th>
              <th className="py-2 px-2 text-right">Target Pribadi</th>
              <th className="py-2 px-2 text-right">Bayar Masuk Pribadi</th>
              <th className="py-2 px-2">Pencapaian</th>
              <th className="py-2 px-2 text-right">Bayar Masuk Tim</th>
              <th className="py-2 px-2 text-right">Piutang</th>
              <th className="py-2 px-2 text-right">Insentif</th>
            </tr>
          </thead>
          <tbody>
            {isLoading ? <tr><td colSpan={9} className="py-8 text-center text-slate-400">Memuat...</td></tr>
              : roots.length === 0 ? <tr><td colSpan={9} className="py-8 text-center text-slate-400">Belum ada data sales</td></tr>
              : roots.map((r) => <Node key={r.id} n={r} depth={0} open={openSet} toggle={toggle} onDetail={setDetail} />)}
          </tbody>
        </table>
      </div>
      {detail && <IncentiveLinesModal period={period} rep={detail} onClose={() => setDetail(null)} />}
    </div>
  );
}
