"use client";

import React, { useEffect, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, Plus, Trash2, Save, Info } from "lucide-react";
import { api } from "@/lib/api";
import { rupiah } from "@/components/sales/incentiveShared";

type Tier = { min_pct: number; rate: number };
type Scheme = {
  sales_rate: number;
  spv_rate: number;
  manager_rate: number;
  tiers: Tier[];
  overdue_enabled: boolean;
  overdue_months: number;
};

export default function IncentiveSchemePage() {
  const qc = useQueryClient();
  const { data, isLoading } = useQuery({
    queryKey: ["incentive-scheme"],
    queryFn: async () => (await api.get("/sales-incentive/scheme")).data?.data as Scheme,
  });
  const [form, setForm] = useState<Scheme | null>(null);
  useEffect(() => {
    if (data) setForm({ ...data, tiers: (data.tiers || []).map((t) => ({ ...t })) });
  }, [data]);

  const save = useMutation({
    mutationFn: async (f: Scheme) =>
      api.put("/sales-incentive/scheme", {
        ...f,
        sales_rate: Number(f.sales_rate) || 0,
        spv_rate: Number(f.spv_rate) || 0,
        manager_rate: Number(f.manager_rate) || 0,
        overdue_months: Number(f.overdue_months) || 6,
        tiers: f.tiers.map((t) => ({ min_pct: Number(t.min_pct) || 0, rate: Number(t.rate) || 0 })),
      }),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ["incentive-scheme"] });
      alert(res.data?.message || "Skema disimpan");
    },
    onError: (e: any) => alert("Gagal menyimpan: " + (e.response?.data?.message || e.message)),
  });

  if (isLoading || !form) return <div className="p-6 text-xs text-slate-500">Memuat skema...</div>;

  const set = (patch: Partial<Scheme>) => setForm({ ...form, ...patch });
  const setTier = (i: number, patch: Partial<Tier>) => set({ tiers: form.tiers.map((t, j) => (j === i ? { ...t, ...patch } : t)) });
  const sorted = [...form.tiers].sort((a, b) => Number(a.min_pct) - Number(b.min_pct));

  // Contoh perhitungan
  const ex = { target: 300_000_000, paid: 330_000_000, team: 900_000_000 };
  const exPct = (ex.paid / ex.target) * 100;
  let exRate = Number(form.sales_rate) || 0;
  if (sorted.length) {
    exRate = 0;
    sorted.forEach((t) => { if (exPct >= Number(t.min_pct)) exRate = Number(t.rate); });
  }

  const inputCls = "h-7 px-2 rounded border border-slate-300 text-right text-xs focus:outline-none focus:ring-1 focus:ring-sky-500";

  return (
    <div className="flex flex-col h-full min-h-0 space-y-2 text-xs overflow-auto">
      <div className="shrink-0 flex items-center gap-2 border-b border-slate-200 pb-1">
        <button onClick={() => window.history.back()} className="p-1 text-slate-600 hover:text-slate-900 rounded hover:bg-slate-100">
          <ChevronLeft className="w-5 h-5" />
        </button>
        <h1 className="text-base font-semibold text-slate-800">Skema Insentif Sales</h1>
        <button
          onClick={() => save.mutate(form)}
          disabled={save.isPending}
          className="ml-auto h-7 px-4 bg-emerald-600 hover:bg-emerald-700 text-white font-semibold rounded flex items-center gap-1.5 disabled:opacity-50"
        >
          <Save className="w-3.5 h-3.5" /> {save.isPending ? "Menyimpan..." : "Simpan Skema"}
        </button>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
        {/* Tarif per level */}
        <div className="bg-white border border-slate-200 rounded-lg p-3 space-y-2">
          <div className="font-bold text-slate-800">Tarif per Level</div>
          <p className="text-[11px] text-slate-500">
            Dasar insentif = pembayaran yang sudah masuk, nilai barang saja (PPN & ongkos kirim dikeluarkan).
          </p>
          <table className="w-full">
            <tbody className="divide-y divide-slate-100">
              <tr>
                <td className="py-1.5">
                  <div className="font-semibold">Sales — tarif dasar</div>
                  <div className="text-[10px] text-slate-500">Dipakai bila sales tidak punya target, atau tingkat target kosong.</div>
                </td>
                <td className="py-1.5 w-28"><input type="number" step="0.01" value={form.sales_rate} onChange={(e) => set({ sales_rate: e.target.value as any })} className={inputCls + " w-20"} /> %</td>
              </tr>
              <tr>
                <td className="py-1.5">
                  <div className="font-semibold">SPV — atas penjualan tim</div>
                  <div className="text-[10px] text-slate-500">Dari semua pembayaran masuk sales di bawahnya + penjualannya sendiri.</div>
                </td>
                <td className="py-1.5"><input type="number" step="0.01" value={form.spv_rate} onChange={(e) => set({ spv_rate: e.target.value as any })} className={inputCls + " w-20"} /> %</td>
              </tr>
              <tr>
                <td className="py-1.5">
                  <div className="font-semibold">Manager — atas penjualan tim</div>
                  <div className="text-[10px] text-slate-500">Dari semua SPV & sales di bawahnya + penjualannya sendiri.</div>
                </td>
                <td className="py-1.5"><input type="number" step="0.01" value={form.manager_rate} onChange={(e) => set({ manager_rate: e.target.value as any })} className={inputCls + " w-20"} /> %</td>
              </tr>
            </tbody>
          </table>
          <div className="text-[10px] text-slate-500 bg-slate-50 border border-slate-200 rounded p-2">
            SPV / Manager yang menjual sendiri mendapat tarif Sales (sesuai pencapaian targetnya) <b>ditambah</b> tarif levelnya.
            Tarif khusus per orang dapat diatur di Master Sales.
          </div>
        </div>

        {/* Tingkat target */}
        <div className="bg-white border border-slate-200 rounded-lg p-3 space-y-2">
          <div className="flex items-center">
            <div className="font-bold text-slate-800">Tarif Sales Bertingkat (pencapaian target pribadi)</div>
            <button
              onClick={() => set({ tiers: [...form.tiers, { min_pct: (Math.max(0, ...form.tiers.map((t) => Number(t.min_pct))) || 0) + 20, rate: 0 }] })}
              className="ml-auto h-6 px-2 border border-sky-300 text-sky-700 rounded flex items-center gap-1 hover:bg-sky-50"
            >
              <Plus className="w-3 h-3" /> Tambah tingkat
            </button>
          </div>
          <table className="w-full">
            <thead className="text-[11px] text-slate-600 bg-slate-50">
              <tr>
                <th className="py-1 px-2 text-left">Pencapaian mulai</th>
                <th className="py-1 px-2 text-left">Tarif sales</th>
                <th></th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {form.tiers.length === 0 && (
                <tr><td colSpan={3} className="py-3 text-center text-slate-400">Tanpa tingkat: semua sales memakai tarif dasar.</td></tr>
              )}
              {form.tiers.map((t, i) => (
                <tr key={i}>
                  <td className="py-1 px-2">≥ <input type="number" value={t.min_pct} onChange={(e) => setTier(i, { min_pct: e.target.value as any })} className={inputCls + " w-20"} /> %</td>
                  <td className="py-1 px-2"><input type="number" step="0.01" value={t.rate} onChange={(e) => setTier(i, { rate: e.target.value as any })} className={inputCls + " w-20"} /> %</td>
                  <td className="py-1 px-2 text-right">
                    <button onClick={() => set({ tiers: form.tiers.filter((_, j) => j !== i) })} className="p-1 text-rose-500 hover:bg-rose-50 rounded">
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="text-[10px] text-slate-500">
            Pencapaian = pembayaran masuk dari penjualan sendiri (dikurangi retur) ÷ target pribadi bulanan. Tarif yang dipakai adalah tingkat tertinggi yang tercapai;
            di bawah tingkat terendah tarifnya 0%. Sales tanpa target memakai tarif dasar.
          </p>
        </div>

        {/* Potongan tagihan macet */}
        <div className="bg-white border border-slate-200 rounded-lg p-3 space-y-2">
          <label className="flex items-center gap-2 font-bold text-slate-800 cursor-pointer">
            <input type="checkbox" checked={form.overdue_enabled} onChange={(e) => set({ overdue_enabled: e.target.checked })} />
            Potongan tagihan belum dibayar
          </label>
          <div className={form.overdue_enabled ? "" : "opacity-50 pointer-events-none"}>
            <div className="flex items-center gap-2">
              Faktur belum lunas lebih dari
              <input type="number" min={1} max={60} value={form.overdue_months} onChange={(e) => set({ overdue_months: e.target.value as any })} className={inputCls + " w-16"} />
              bulan sejak tanggal faktur
            </div>
            <ul className="list-disc ml-5 mt-2 text-[11px] text-slate-600 space-y-0.5">
              <li>Insentif dipotong: tarif × sisa tagihan (nilai barang), untuk sales penjual dan semua atasannya.</li>
              <li>Potongan dikenakan sekali, di periode saat faktur melewati batas.</li>
              <li>Saat faktur akhirnya lunas, potongan dikembalikan di periode pelunasan.</li>
            </ul>
          </div>
        </div>

        {/* Contoh */}
        <div className="bg-sky-50 border border-sky-200 rounded-lg p-3 space-y-1 text-[11px] text-slate-700">
          <div className="font-bold text-sky-800 flex items-center gap-1"><Info className="w-3.5 h-3.5" /> Contoh dengan skema di atas</div>
          <div>Sales A target {rupiah(ex.target)}, pembayaran masuk {rupiah(ex.paid)} → pencapaian {exPct.toFixed(0)}% → tarif {exRate}%</div>
          <div className="pl-3">Insentif Sales A = {rupiah(ex.paid)} × {exRate}% = <b>{rupiah((ex.paid * exRate) / 100)}</b></div>
          <div>Tim SPV B (3 sales) total pembayaran masuk {rupiah(ex.team)}</div>
          <div className="pl-3">Insentif SPV B = {rupiah(ex.team)} × {Number(form.spv_rate)}% = <b>{rupiah((ex.team * Number(form.spv_rate)) / 100)}</b></div>
          <div>Manager C membawahi SPV B</div>
          <div className="pl-3">Insentif Manager C = {rupiah(ex.team)} × {Number(form.manager_rate)}% = <b>{rupiah((ex.team * Number(form.manager_rate)) / 100)}</b></div>
          <div className="text-[10px] text-slate-500 pt-1">Retur mengurangi dasar di bulan retur. Struktur atasan yang dipakai = yang berlaku saat pembayaran diterima.</div>
        </div>
      </div>
    </div>
  );
}
