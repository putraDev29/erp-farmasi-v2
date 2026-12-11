"use client";

import React, { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ChevronLeft, TrendingUp, TrendingDown } from "lucide-react";
import { api } from "@/lib/api";
import { levelOf, periodLabel, rupiah, thisPeriod } from "@/components/sales/incentiveShared";
import { IncentiveLinesModal } from "@/components/sales/IncentiveParts";

export default function IncentiveAchievementPage() {
  const [period, setPeriod] = useState(thisPeriod());
  const [level, setLevel] = useState("");
  const [territory, setTerritory] = useState("");
  const [detail, setDetail] = useState<any>(null);
  const { data, isLoading } = useQuery({
    queryKey: ["incentive-achievement", period],
    queryFn: async () => (await api.get(`/sales-incentive/achievement?period=${period}`)).data?.data,
  });
  const rows: any[] = data?.rows || [];
  const territories = useMemo(() => Array.from(new Set(rows.map((r) => r.territory_name).filter(Boolean))).sort(), [rows]);
  const list = rows.filter((r) => (!level || r.level === level) && (!territory || r.territory_name === territory));
  const sum = (k: string) => list.reduce((a, r) => a + (Number(r[k]) || 0), 0);
  const tiers: any[] = data?.scheme?.tiers || [];

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1.5 text-xs">
      <div className="shrink-0 flex flex-wrap items-center gap-2 border-b border-slate-200 pb-1">
        <button onClick={() => window.history.back()} className="p-1 text-slate-600 hover:text-slate-900 rounded hover:bg-slate-100"><ChevronLeft className="w-5 h-5" /></button>
        <h1 className="text-base font-semibold text-slate-800">Pencapaian Sales</h1>
        <input type="month" value={period} onChange={(e) => e.target.value && setPeriod(e.target.value)} className="h-7 px-2 rounded border border-slate-300" />
        <select value={level} onChange={(e) => setLevel(e.target.value)} className="h-7 px-2 rounded border border-slate-300 bg-white">
          <option value="">Semua level</option><option value="MANAGER">Manager</option><option value="SPV">SPV</option><option value="SALES">Sales</option>
        </select>
        <select value={territory} onChange={(e) => setTerritory(e.target.value)} className="h-7 px-2 rounded border border-slate-300 bg-white">
          <option value="">Semua wilayah</option>{territories.map((t) => <option key={t}>{t}</option>)}
        </select>
        <span className="text-[11px] text-slate-500">{periodLabel(period)} • {data?.status === "PERKIRAAN" ? "perkiraan berjalan" : data?.status}</span>
        {tiers.length > 0 && (
          <span className="ml-auto text-[10px] text-slate-500">
            Tingkat: {tiers.map((t) => `≥${t.min_pct}% → ${t.rate}%`).join(" • ")} | SPV {data?.scheme?.spv_rate}% • Manager {data?.scheme?.manager_rate}%
          </span>
        )}
      </div>

      <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded overflow-auto">
        <table className="w-full text-left border-collapse [&_td]:whitespace-nowrap">
          <thead className="bg-slate-100 text-[11px] text-slate-700 sticky top-0 z-10">
            <tr>
              <th className="py-2 px-2">Sales</th>
              <th className="py-2 px-2">Atasan</th>
              <th className="py-2 px-2">Wilayah</th>
              <th className="py-2 px-2 text-right">Target</th>
              <th className="py-2 px-2 text-right">Bayar Masuk</th>
              <th className="py-2 px-2 text-right">Retur</th>
              <th className="py-2 px-2 text-right">%</th>
              <th className="py-2 px-2 text-right">vs Bln Lalu</th>
              <th className="py-2 px-2 text-right">Tarif</th>
              <th className="py-2 px-2 text-right">Ins. Penjualan</th>
              <th className="py-2 px-2 text-right">Override Tim</th>
              <th className="py-2 px-2 text-right">Retur / Potongan</th>
              <th className="py-2 px-2 text-right">Total</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {isLoading ? <tr><td colSpan={13} className="py-8 text-center text-slate-400">Menghitung...</td></tr>
              : list.length === 0 ? <tr><td colSpan={13} className="py-8 text-center text-slate-400">Tidak ada data</td></tr>
              : list.map((r) => {
                const lv = levelOf(r.level);
                const pct = r.target > 0 ? (r.personal_base / r.target) * 100 : 0;
                const diff = r.personal_base - r.prev_base;
                const minus = (r.return_amount || 0) + (r.overdue_amount || 0) + (r.refund_amount || 0);
                return (
                  <tr key={r.id} className="hover:bg-slate-50 cursor-pointer" onClick={() => setDetail(r)}>
                    <td className="py-1.5 px-2 whitespace-nowrap">
                      <span className={`px-1.5 py-0.5 rounded border text-[9px] font-bold mr-1 ${lv.cls}`}>{lv.label}</span>
                      <span className="font-semibold">{r.name}</span>
                    </td>
                    <td className="py-1.5 px-2">{r.parent_name || "-"}</td>
                    <td className="py-1.5 px-2">{r.territory_name || "-"}</td>
                    <td className="py-1.5 px-2 text-right font-mono">{r.target > 0 ? rupiah(r.target) : "-"}</td>
                    <td className="py-1.5 px-2 text-right font-mono font-semibold">{rupiah(r.personal_base)}</td>
                    <td className="py-1.5 px-2 text-right font-mono text-rose-600">{r.return_base ? rupiah(r.return_base) : "-"}</td>
                    <td className={`py-1.5 px-2 text-right font-bold ${pct >= 100 ? "text-emerald-700" : pct >= 80 ? "text-sky-700" : "text-slate-700"}`}>{r.target > 0 ? `${pct.toFixed(0)}%` : "-"}</td>
                    <td className="py-1.5 px-2 text-right whitespace-nowrap">
                      {r.prev_base || r.personal_base ? (
                        <span className={`inline-flex items-center gap-0.5 ${diff >= 0 ? "text-emerald-700" : "text-rose-600"}`}>
                          {diff >= 0 ? <TrendingUp className="w-3 h-3" /> : <TrendingDown className="w-3 h-3" />}
                          {r.prev_base ? `${((diff / Math.abs(r.prev_base)) * 100).toFixed(0)}%` : "baru"}
                        </span>
                      ) : "-"}
                    </td>
                    <td className="py-1.5 px-2 text-right">{Number(r.sales_rate)}%</td>
                    <td className="py-1.5 px-2 text-right font-mono">{rupiah(r.sales_amount)}</td>
                    <td className="py-1.5 px-2 text-right font-mono">{r.override_amount ? rupiah(r.override_amount) : "-"}</td>
                    <td className={`py-1.5 px-2 text-right font-mono ${minus < 0 ? "text-rose-600" : ""}`}>{minus ? rupiah(minus) : "-"}</td>
                    <td className={`py-1.5 px-2 text-right font-mono font-bold ${r.incentive < 0 ? "text-rose-600" : "text-emerald-700"}`}>{rupiah(r.incentive)}</td>
                  </tr>
                );
              })}
          </tbody>
          {list.length > 0 && (
            <tfoot className="bg-slate-50 font-bold sticky bottom-0">
              <tr>
                <td className="py-2 px-2" colSpan={3}>Total ({list.length})</td>
                <td className="py-2 px-2 text-right font-mono">{rupiah(sum("target"))}</td>
                <td className="py-2 px-2 text-right font-mono">{rupiah(sum("personal_base"))}</td>
                <td className="py-2 px-2 text-right font-mono text-rose-600">{rupiah(sum("return_base"))}</td>
                <td colSpan={3}></td>
                <td className="py-2 px-2 text-right font-mono">{rupiah(sum("sales_amount"))}</td>
                <td className="py-2 px-2 text-right font-mono">{rupiah(sum("override_amount"))}</td>
                <td className="py-2 px-2 text-right font-mono text-rose-600">{rupiah(sum("return_amount") + sum("overdue_amount") + sum("refund_amount"))}</td>
                <td className="py-2 px-2 text-right font-mono">{rupiah(sum("incentive"))}</td>
              </tr>
            </tfoot>
          )}
        </table>
      </div>
      {data?.unassigned_base ? (
        <div className="shrink-0 text-[11px] bg-amber-50 border border-amber-200 text-amber-800 rounded p-2">
          Pembayaran masuk {rupiah(data.unassigned_base)} belum punya sales (faktur & pelanggan tanpa sales) sehingga tidak dihitung.{" "}
          <a href="/sales/incentive/customers?unassigned=1" className="underline font-semibold">Atur sales pelanggan</a>
        </div>
      ) : null}
      {detail && <IncentiveLinesModal period={period} rep={detail} onClose={() => setDetail(null)} />}
    </div>
  );
}
