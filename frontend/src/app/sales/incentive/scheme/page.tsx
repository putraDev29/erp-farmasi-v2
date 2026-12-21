"use client";

import { useUnchanged } from "@/lib/useUnchanged";
import React, { useEffect, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { Plus, Trash2, Save } from "lucide-react";
import { api } from "@/lib/api";
import { rupiah } from "@/components/sales/incentiveShared";

type Tier = { min_pct: number; rate: number; bonus: number };
type OutletBonus = { count: number; amount: number };
type TierKey = "tiers" | "spv_tiers" | "manager_tiers";
type Scheme = {
  sales_rate: number; tiers: Tier[]; spv_tiers: Tier[]; manager_tiers: Tier[];
  outlet_target: number; outlet_window: number; outlet_bonus: OutletBonus[]; outlet_spv_rate: number; outlet_manager_rate: number;
  lock_months: number; release_days: number; overdue_enabled: boolean; overdue_months: number;
};

const LEVELS: { key: TierKey; label: string; base: string }[] = [
  { key: "tiers", label: "Sales", base: "omzet sendiri terhadap target pribadi" },
  { key: "spv_tiers", label: "SPV", base: "omzet tim terhadap target tim" },
  { key: "manager_tiers", label: "Manager / Kacab", base: "omzet cabang terhadap target cabang" },
];
const n = (v: any) => Number(v) || 0;
const numCls = "h-8 px-2 rounded border border-slate-300 text-right focus:outline-none focus:ring-1 focus:ring-emerald-500 disabled:opacity-50";
const card = "bg-white border border-slate-200 rounded-lg p-4 space-y-3";

export default function IncentiveSchemePage() {
  const qc = useQueryClient();
  const { data, isLoading, error } = useQuery({
    queryKey: ["incentive-scheme"],
    queryFn: async () => (await api.get("/sales-incentive/scheme")).data?.data as Scheme,
  });
  const [form, setForm] = useState<Scheme | null>(null);
  const [tab, setTab] = useState<TierKey>("tiers");
  useEffect(() => {
    if (data) setForm(structuredClone(data));
  }, [data]);

  const save = useMutation({
    mutationFn: async (f: Scheme) => {
      const tiers = (t: Tier[]) => t.map((x) => ({ min_pct: n(x.min_pct), rate: n(x.rate), bonus: n(x.bonus) }));
      return api.put("/sales-incentive/scheme", {
        sales_rate: n(f.sales_rate), tiers: tiers(f.tiers), spv_tiers: tiers(f.spv_tiers), manager_tiers: tiers(f.manager_tiers),
        outlet_target: n(f.outlet_target), outlet_window: n(f.outlet_window), outlet_spv_rate: n(f.outlet_spv_rate), outlet_manager_rate: n(f.outlet_manager_rate),
        outlet_bonus: f.outlet_bonus.map((b) => ({ count: n(b.count), amount: n(b.amount) })),
        lock_months: n(f.lock_months), release_days: n(f.release_days), overdue_enabled: f.overdue_enabled, overdue_months: n(f.overdue_months) || 6,
      });
    },
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ["incentive-scheme"] });
      qc.invalidateQueries({ queryKey: ["incentive-achievement"] });
      alert(res.data?.message || "Aturan disimpan");
    },
    onError: (e: any) => alert("Gagal menyimpan: " + (e.response?.data?.message || e.message)),
  });
  const unchanged = useUnchanged(form, !!form && `scheme:${save.isSuccess ? save.submittedAt : 0}`);

  if (error) return <div className="p-6 text-xs text-rose-600">{(error as any)?.response?.data?.message || "Gagal memuat aturan"}</div>;
  if (isLoading || !form) return <div className="p-6 text-xs text-slate-500">Memuat aturan...</div>;

  const set = (patch: Partial<Scheme>) => setForm({ ...form, ...patch });
  const list = form[tab];
  const setTier = (i: number, patch: Partial<Tier>) => set({ [tab]: list.map((t, j) => (j === i ? { ...t, ...patch } : t)) } as any);
  const setOutlet = (i: number, patch: Partial<OutletBonus>) => set({ outlet_bonus: form.outlet_bonus.map((b, j) => (j === i ? { ...b, ...patch } : b)) });
  const field = (key: keyof Scheme, width = "w-20") => (
    <input type="number" min={0} step="any" value={form[key] as number} onChange={(e) => set({ [key]: e.target.value } as any)} className={`${numCls} ${width}`} />
  );

  // Contoh: omzet lunas 100 juta dengan pencapaian tepat 100%
  const rateAt = (tiers: Tier[], pct: number) => [...tiers].sort((a, b) => n(a.min_pct) - n(b.min_pct)).reduce((r, t) => (pct > n(t.min_pct) ? n(t.rate) + n(t.bonus) : r), 0);
  const sample = 100_000_000;

  return (
    <div className="h-full overflow-auto text-xs">
      <div className="max-w-3xl space-y-3 pb-4">
        <div className={card}>
          <div className="font-bold text-sm text-slate-800">1. Insentif dan bonus omzet</div>
          <div className="flex gap-1">
            {LEVELS.map((l) => (
              <button key={l.key} onClick={() => setTab(l.key)} className={`px-3 py-1.5 rounded border font-semibold ${tab === l.key ? "bg-emerald-600 border-emerald-600 text-white" : "border-slate-300 text-slate-600 hover:bg-slate-50"}`}>{l.label}</button>
            ))}
          </div>
          <div className="text-slate-500">Dihitung dari {LEVELS.find((l) => l.key === tab)!.base}. Tepat di angka batas masih ikut tingkat di bawahnya.</div>
          <table className="border-collapse">
            <thead className="text-slate-500 text-left">
              <tr><th className="pr-4 pb-1 font-medium">Pencapaian lebih dari</th><th className="pr-4 pb-1 font-medium">Insentif sistem</th><th className="pr-4 pb-1 font-medium">Bonus omzet</th><th className="pr-4 pb-1 font-medium text-right">Jumlah</th><th /></tr>
            </thead>
            <tbody>
              {list.map((t, i) => (
                <tr key={i}>
                  <td className="pr-4 py-1"><input type="number" min={0} step="any" aria-label="Pencapaian lebih dari" value={t.min_pct} onChange={(e) => setTier(i, { min_pct: e.target.value as any })} className={`${numCls} w-20`} /> %</td>
                  <td className="pr-4 py-1"><input type="number" min={0} step="any" aria-label="Insentif sistem" value={t.rate} onChange={(e) => setTier(i, { rate: e.target.value as any })} className={`${numCls} w-20`} /> %</td>
                  <td className="pr-4 py-1"><input type="number" min={0} step="any" aria-label="Bonus omzet" value={t.bonus} onChange={(e) => setTier(i, { bonus: e.target.value as any })} className={`${numCls} w-20`} /> %</td>
                  <td className="pr-4 py-1 text-right font-semibold">{+(n(t.rate) + n(t.bonus)).toFixed(3)}%</td>
                  <td><button aria-label="Hapus tingkat" disabled={list.length === 1} onClick={() => set({ [tab]: list.filter((_, j) => j !== i) } as any)} className="p-1 text-rose-500 hover:bg-rose-50 rounded disabled:opacity-30"><Trash2 className="w-3.5 h-3.5" /></button></td>
                </tr>
              ))}
            </tbody>
          </table>
          <button onClick={() => set({ [tab]: [...list, { min_pct: Math.max(0, ...list.map((t) => n(t.min_pct))) + 20, rate: 0, bonus: 0 }] } as any)} className="h-7 px-2 border border-slate-300 rounded flex items-center gap-1 hover:bg-slate-50"><Plus className="w-3 h-3" /> Tambah tingkat</button>
          {tab !== "tiers" && <label className="flex items-center gap-2 pt-1">SPV / Manager yang menjual sendiri dapat {field("sales_rate")} % dari penjualannya</label>}
        </div>

        <div className={card}>
          <div className="font-bold text-sm text-slate-800">2. Bonus outlet baru</div>
          <div className="flex flex-wrap items-center gap-2">Target tiap sales {field("outlet_target", "w-16")} outlet baru per bulan</div>
          <div className="space-y-1.5">
            {form.outlet_bonus.map((b, i) => (
              <div key={i} className="flex items-center gap-2">
                Sales dapat
                <input type="number" min={1} aria-label="Jumlah outlet" value={b.count} onChange={(e) => setOutlet(i, { count: e.target.value as any })} className={`${numCls} w-16`} />
                outlet{i === form.outlet_bonus.length - 1 ? " atau lebih" : ""}: Rp
                <input type="number" min={0} aria-label="Bonus" value={b.amount} onChange={(e) => setOutlet(i, { amount: e.target.value as any })} className={`${numCls} w-28`} />
                <button aria-label="Hapus" onClick={() => set({ outlet_bonus: form.outlet_bonus.filter((_, j) => j !== i) })} className="p-1 text-rose-500 hover:bg-rose-50 rounded"><Trash2 className="w-3.5 h-3.5" /></button>
              </div>
            ))}
            <button onClick={() => set({ outlet_bonus: [...form.outlet_bonus, { count: Math.max(0, ...form.outlet_bonus.map((b) => n(b.count))) + 1, amount: 0 }] })} className="h-7 px-2 border border-slate-300 rounded flex items-center gap-1 hover:bg-slate-50"><Plus className="w-3 h-3" /> Tambah</button>
          </div>
          <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
            <label className="flex items-center gap-2">SPV Rp {field("outlet_spv_rate", "w-24")} per outlet baru bawahan</label>
            <label className="flex items-center gap-2">Manager Rp {field("outlet_manager_rate", "w-24")} per outlet baru bawahan</label>
          </div>
          <label className="flex flex-wrap items-center gap-2">Faktur pertama boleh lunas sampai {field("outlet_window", "w-16")} bulan setelah bulan outlet didaftarkan (0 = harus di bulan yang sama)</label>
        </div>

        <div className={card}>
          <div className="font-bold text-sm text-slate-800">3. Anti rebutan pelanggan</div>
          <label className="flex flex-wrap items-center gap-2">Pelanggan dikunci untuk satu sales selama {field("lock_months", "w-16")} bulan</label>
          <label className="flex flex-wrap items-center gap-2">Dilepas otomatis bila tidak ada check-in di aplikasi HP selama {field("release_days", "w-16")} hari (0 = tidak dilepas)</label>
          <div className="text-slate-500">Hanya berlaku untuk sales yang punya akun login. Sales yang nonaktif tidak mengunci pelanggannya.</div>
        </div>

        <div className={card}>
          <div className="font-bold text-sm text-slate-800">4. Faktur belum lunas</div>
          <label className="flex flex-wrap items-center gap-2 cursor-pointer">
            <input type="checkbox" checked={form.overdue_enabled} onChange={(e) => set({ overdue_enabled: e.target.checked })} /> Sales mengganti faktur yang belum lunas lebih dari
            <input type="number" aria-label="Batas bulan" min={1} max={60} disabled={!form.overdue_enabled} value={form.overdue_months} onChange={(e) => set({ overdue_months: e.target.value as any })} className={`${numCls} w-16`} /> bulan
          </label>
          <div className="text-slate-500">Keuangan mencatat penggantiannya di tab Piutang Sales, lalu dipotong dari insentif sales. Insentif fakturnya tetap diberikan setelah lunas.</div>
        </div>

        <div className="bg-slate-50 border border-slate-200 rounded-lg p-4 space-y-1 text-slate-700">
          <div className="font-bold">Contoh: omzet lunas {rupiah(sample)}, pencapaian tepat 100%</div>
          {LEVELS.map((l) => { const r = +rateAt(form[l.key], 100).toFixed(3); return <div key={l.key}>{l.label} {r}% = <b>{rupiah((sample * r) / 100)}</b></div>; })}
          <div className="text-slate-500">Omzet = faktur yang sudah lunas di bulan itu, tanpa PPN dan ongkir, dikurangi retur.</div>
        </div>

        <button onClick={() => save.mutate(form)} disabled={save.isPending || unchanged} className="h-9 px-6 bg-emerald-600 hover:bg-emerald-700 text-white font-semibold rounded flex items-center gap-1.5 disabled:opacity-50">
          <Save className="w-4 h-4" /> {save.isPending ? "Menyimpan..." : "Simpan Aturan"}
        </button>
      </div>
    </div>
  );
}
