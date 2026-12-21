"use client";

import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { MapPin, X } from "lucide-react";
import { api } from "@/lib/api";
import { levelOf, periodLabel, thisPeriod } from "@/components/sales/incentiveShared";

const jam = (d: string) => new Date(d).toLocaleString("id-ID", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
const errMsg = (e: any) => e?.response?.data?.message || e?.message || "Gagal memuat";

function DetailModal({ rep, period, onClose }: { rep: any; period: string; onClose: () => void }) {
  const [tab, setTab] = useState<"visits" | "missed">("visits");
  const { data, isLoading, error } = useQuery({
    queryKey: ["incentive-visit-recap", period, rep.id],
    queryFn: async () => (await api.get(`/sales-incentive/visit-recap?period=${period}&rep_id=${rep.id}`)).data?.data,
  });
  const visits: any[] = data?.visits || [];
  const missed: any[] = data?.not_visited || [];
  const btn = (key: typeof tab, label: string) => (
    <button onClick={() => setTab(key)} className={`px-3 py-1.5 border-b-2 ${tab === key ? "border-emerald-600 text-emerald-700 font-bold" : "border-transparent text-slate-500"}`}>{label}</button>
  );
  return (
    <div className="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4" onClick={onClose}>
      <div className="bg-white rounded-xl shadow-2xl w-full max-w-4xl max-h-[90vh] flex flex-col text-xs" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center px-4 py-3 border-b border-slate-200">
          <div className="font-bold text-sm">Kunjungan {rep.name}, {periodLabel(period)}</div>
          <button onClick={onClose} aria-label="Tutup" className="ml-auto p-1 rounded hover:bg-slate-100"><X className="w-4 h-4" /></button>
        </div>
        <div className="flex px-2 border-b border-slate-200">
          {btn("visits", `Kunjungan (${visits.length})`)}
          {btn("missed", `Outlet Belum Dikunjungi (${missed.length})`)}
        </div>
        <div className="overflow-auto">
          {isLoading ? <div className="py-6 text-center text-slate-400">Memuat...</div>
            : error ? <div className="py-6 text-center text-rose-600">{errMsg(error)}</div>
            : tab === "visits" ? (
              <table className="w-full text-left border-collapse">
                <thead className="bg-slate-100 sticky top-0"><tr><th className="py-1.5 px-2">Waktu</th><th className="py-1.5 px-2">Pelanggan</th><th className="py-1.5 px-2">Lokasi</th><th className="py-1.5 px-2">Catatan</th></tr></thead>
                <tbody className="divide-y divide-slate-100 align-top">
                  {visits.length === 0 ? <tr><td colSpan={4} className="py-6 text-center text-slate-400">Belum ada kunjungan</td></tr>
                    : visits.map((v, i) => (
                      <tr key={i}>
                        <td className="py-1.5 px-2 whitespace-nowrap">{jam(v.visited_at)}</td>
                        <td className="py-1.5 px-2 font-semibold">{v.customer}</td>
                        <td className="py-1.5 px-2">
                          {v.latitude == null ? <span className="text-amber-700">Tanpa lokasi</span> : (
                            <a href={`https://www.google.com/maps/search/?api=1&query=${v.latitude},${v.longitude}`} target="_blank" rel="noopener noreferrer" title="Buka peta" className="flex items-start gap-1 text-sky-700 hover:underline">
                              <MapPin className="w-3.5 h-3.5 shrink-0" />
                              <span>{v.address || `${v.latitude}, ${v.longitude}`}{v.accuracy > 0 && <span className="text-slate-500"> (±{Math.round(v.accuracy)} m)</span>}</span>
                            </a>
                          )}
                        </td>
                        <td className="py-1.5 px-2">{v.note}</td>
                      </tr>
                    ))}
                </tbody>
              </table>
            ) : (
              <table className="w-full text-left border-collapse">
                <thead className="bg-slate-100 sticky top-0"><tr><th className="py-1.5 px-2">Outlet Pegangan</th><th className="py-1.5 px-2">Kunjungan Terakhir</th></tr></thead>
                <tbody className="divide-y divide-slate-100">
                  {missed.length === 0 ? <tr><td colSpan={2} className="py-6 text-center text-slate-400">Semua outlet pegangan sudah dikunjungi</td></tr>
                    : missed.map((o) => (
                      <tr key={o.customer_id}>
                        <td className="py-1.5 px-2 font-semibold">{o.customer}</td>
                        <td className="py-1.5 px-2">{o.last_visit_at ? jam(o.last_visit_at) : "Belum pernah"}</td>
                      </tr>
                    ))}
                </tbody>
              </table>
            )}
        </div>
      </div>
    </div>
  );
}

export default function IncentiveVisitsPage() {
  const [period, setPeriod] = useState(thisPeriod());
  const [search, setSearch] = useState("");
  const [detail, setDetail] = useState<any>(null);
  const { data, isLoading, error } = useQuery({
    queryKey: ["incentive-visit-recap", period],
    queryFn: async () => (await api.get(`/sales-incentive/visit-recap?period=${period}`)).data?.data,
  });
  const all: any[] = data?.rows || [];
  const rows = all.filter((r) => r.name.toLowerCase().includes(search.trim().toLowerCase()));
  const tot = (key: string) => rows.reduce((a, r) => a + r[key], 0);

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1.5 text-xs">
      <div className="shrink-0 flex flex-wrap items-center gap-2 border-b border-slate-200 pb-1">
        <input type="month" aria-label="Bulan" value={period} onChange={(e) => e.target.value && setPeriod(e.target.value)} className="h-7 px-2 rounded border border-slate-300 bg-white" />
        <input placeholder="Cari sales..." value={search} onChange={(e) => setSearch(e.target.value)} className="h-7 px-2 rounded border border-slate-300 bg-white" />
        <span className="text-[11px] text-slate-500">Dihitung dari check-in di aplikasi HP. Outlet pegangan memakai pembagian saat ini. Klik baris untuk rincian.</span>
      </div>
      <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded overflow-auto">
        <table className="w-full text-left border-collapse [&_td]:whitespace-nowrap">
          <thead className="bg-slate-100 text-[11px] text-slate-700 sticky top-0">
            <tr>
              <th className="py-2 px-3">Sales</th>
              <th className="py-2 px-3">Atasan</th>
              <th className="py-2 px-3 text-right">Kunjungan</th>
              <th className="py-2 px-3 text-right">Hari Berkunjung</th>
              <th className="py-2 px-3 text-right">Outlet Dikunjungi</th>
              <th className="py-2 px-3 text-right">Outlet Pegangan</th>
              <th className="py-2 px-3 text-right">Belum Dikunjungi</th>
              <th className="py-2 px-3 text-right">Tanpa Lokasi</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {isLoading ? <tr><td colSpan={8} className="py-8 text-center text-slate-400">Memuat...</td></tr>
              : error ? <tr><td colSpan={8} className="py-8 text-center text-rose-600">{errMsg(error)}</td></tr>
              : rows.length === 0 ? <tr><td colSpan={8} className="py-8 text-center text-slate-400">Tidak ada sales</td></tr>
              : rows.map((r) => (
                <tr key={r.id} className="hover:bg-slate-50 cursor-pointer" onClick={() => setDetail(r)}>
                  <td className="py-1.5 px-3">
                    <span className={`px-1.5 py-0.5 rounded border text-[9px] font-bold mr-1 ${levelOf(r.level).cls}`}>{levelOf(r.level).label}</span>
                    <span className="font-semibold">{r.name}</span>
                    {!r.has_login && <span className="ml-1 text-[10px] text-amber-700">belum punya akun HP</span>}
                  </td>
                  <td className="py-1.5 px-3">{r.parent_name || "-"}</td>
                  <td className="py-1.5 px-3 text-right font-bold">{r.visits}</td>
                  <td className="py-1.5 px-3 text-right">{r.days}</td>
                  <td className="py-1.5 px-3 text-right">{r.outlets}</td>
                  <td className="py-1.5 px-3 text-right">{r.held}</td>
                  <td className={`py-1.5 px-3 text-right ${r.not_visited ? "text-rose-700 font-semibold" : ""}`}>{r.not_visited}</td>
                  <td className={`py-1.5 px-3 text-right ${r.no_location ? "text-amber-700 font-semibold" : ""}`}>{r.no_location}</td>
                </tr>
              ))}
          </tbody>
          {rows.length > 0 && (
            <tfoot className="bg-slate-50 font-bold sticky bottom-0">
              <tr>
                <td className="py-2 px-3" colSpan={2}>Total</td>
                <td className="py-2 px-3 text-right">{tot("visits")}</td>
                <td />
                <td className="py-2 px-3 text-right">{tot("outlets")}</td>
                <td className="py-2 px-3 text-right">{tot("held")}</td>
                <td className="py-2 px-3 text-right">{tot("not_visited")}</td>
                <td className="py-2 px-3 text-right">{tot("no_location")}</td>
              </tr>
            </tfoot>
          )}
        </table>
      </div>
      {detail && <DetailModal rep={detail} period={period} onClose={() => setDetail(null)} />}
    </div>
  );
}
