"use client";

import React, { useEffect, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { Copy, Lock, Save } from "lucide-react";
import { api } from "@/lib/api";
import { CurrencyInput } from "@/components/common/CurrencyInput";
import { levelOf, periodLabel, rupiah, thisPeriod } from "@/components/sales/incentiveShared";

const before = (p: string) => {
  const [y, m] = p.split("-").map(Number);
  const d = new Date(y, m - 2, 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
};
const load = async (period: string) => (await api.get(`/sales-incentive/targets?period=${period}`)).data?.data;

export default function IncentiveTargetsPage() {
  const qc = useQueryClient();
  const [period, setPeriod] = useState(thisPeriod());
  const { data, isLoading, error } = useQuery({ queryKey: ["incentive-targets", period], queryFn: () => load(period) });
  const [rows, setRows] = useState<any[]>([]);
  const [dirty, setDirty] = useState(false);
  useEffect(() => {
    if (data) { setRows(data.rows); setDirty(false); }
  }, [data]);

  const save = useMutation({
    mutationFn: async () => api.put("/sales-incentive/targets", {
      period, rows: rows.map((r) => ({ sales_rep_id: r.sales_rep_id, target_omzet: Number(r.target_omzet) || 0, target_outlet: Math.round(Number(r.target_outlet) || 0) })),
    }),
    onSuccess: (r) => {
      ["incentive-targets", "incentive-achievement", "incentive-lines"].forEach((k) => qc.invalidateQueries({ queryKey: [k] }));
      alert(r.data?.message);
    },
    onError: (e: any) => alert(e.response?.data?.message || e.message),
  });
  const copyPrev = async () => {
    try {
      const prev = new Map((await load(before(period))).rows.map((r: any) => [r.sales_rep_id, r]));
      setRows(rows.map((r) => { const p: any = prev.get(r.sales_rep_id); return p ? { ...r, target_omzet: p.target_omzet, target_outlet: p.target_outlet } : r; }));
      setDirty(true);
    } catch (e: any) { alert(e.response?.data?.message || e.message); }
  };
  const set = (id: string, patch: any) => { setRows(rows.map((r) => (r.sales_rep_id === id ? { ...r, ...patch } : r))); setDirty(true); };
  const locked = !!data?.locked;
  const sales = rows.filter((r) => r.level === "SALES"), leaders = rows.filter((r) => r.level !== "SALES");
  const total = sales.reduce((a, r) => a + (Number(r.target_omzet) || 0), 0);

  return (
    <div className="flex flex-col h-full min-h-0 gap-2 text-xs">
      <div className="shrink-0 flex flex-wrap items-center gap-3 bg-white border border-slate-200 rounded-lg p-3">
        <input type="month" aria-label="Bulan" value={period} onChange={(e) => e.target.value && (!dirty || confirm("Perubahan belum disimpan. Pindah bulan?")) && setPeriod(e.target.value)} className="h-8 px-2 rounded border border-slate-300 font-semibold" />
        <div><div className="text-slate-500">Total target {periodLabel(period)}</div><div className="font-bold text-sm">{rupiah(total)}</div></div>
        <div className="ml-auto flex items-center gap-2">
          {locked ? <span className="flex items-center gap-1 text-slate-600"><Lock className="w-3.5 h-3.5" /> Insentif bulan ini sudah dikunci</span> : (
            <>
              <button onClick={copyPrev} className="h-8 px-3 border border-slate-300 rounded bg-white hover:bg-slate-50 flex items-center gap-1.5"><Copy className="w-3.5 h-3.5" /> Salin dari {periodLabel(before(period))}</button>
              <button disabled={save.isPending || !rows.length || !dirty} onClick={() => save.mutate()} className="h-8 px-4 bg-emerald-600 hover:bg-emerald-700 text-white rounded font-semibold flex items-center gap-1.5 disabled:opacity-50"><Save className="w-4 h-4" /> {save.isPending ? "Menyimpan..." : "Simpan Target"}</button>
            </>
          )}
        </div>
      </div>
      <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded-lg overflow-auto">
        <table className="w-full text-left border-collapse [&_td]:whitespace-nowrap">
          <thead className="bg-slate-100 text-slate-700 sticky top-0 z-10">
            <tr><th className="py-2 px-3">Sales</th><th className="py-2 px-3">Atasan</th><th className="py-2 px-3">Target omzet (tanpa PPN)</th><th className="py-2 px-3">Target outlet baru</th></tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {isLoading ? <tr><td colSpan={4} className="py-8 text-center text-slate-400">Memuat...</td></tr>
              : error ? <tr><td colSpan={4} className="py-8 text-center text-rose-600">{(error as any)?.response?.data?.message || "Gagal memuat target"}</td></tr>
              : sales.map((r) => (
                <tr key={r.sales_rep_id}>
                  <td className="py-1.5 px-3 font-semibold">{r.name}</td>
                  <td className="py-1.5 px-3">{r.parent_name || <span className="text-amber-700">Belum ada atasan</span>}</td>
                  <td className="py-1.5 px-3"><CurrencyInput disabled={locked} value={Number(r.target_omzet) || 0} onChange={(v) => set(r.sales_rep_id, { target_omzet: v })} className={`h-8 w-44 px-2 rounded border text-right ${Number(r.target_omzet) > 0 ? "border-slate-300" : "border-amber-400 bg-amber-50"}`} /></td>
                  <td className="py-1.5 px-3"><input type="number" min={0} aria-label={`Target outlet ${r.name}`} disabled={locked} value={r.target_outlet} onChange={(e) => set(r.sales_rep_id, { target_outlet: e.target.value })} className="h-8 w-20 px-2 rounded border border-slate-300 text-right disabled:opacity-60" /></td>
                </tr>
              ))}
            {leaders.map((r) => (
              <tr key={r.sales_rep_id} className="bg-slate-50">
                <td className="py-1.5 px-3 font-semibold">{r.name} <span className="font-normal text-slate-500">{levelOf(r.level).label}</span></td>
                <td className="py-1.5 px-3">{r.parent_name || "-"}</td>
                <td className="py-1.5 px-3 font-mono">{rupiah(r.team_target)}</td>
                <td className="py-1.5 px-3 text-slate-500">Otomatis dari target bawahannya{dirty ? ", dihitung ulang setelah disimpan" : ""}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
