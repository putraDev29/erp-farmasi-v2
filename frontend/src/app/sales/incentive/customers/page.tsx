"use client";

import React, { useEffect, useMemo, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { Search, UserCheck } from "lucide-react";
import { api } from "@/lib/api";
import { levelOf, rupiah } from "@/components/sales/incentiveShared";
import { VisitHistoryModal } from "@/components/sales/VisitHistoryModal";

const tgl = (d?: string) => (d ? new Date(d).toLocaleDateString("id-ID", { day: "2-digit", month: "short", year: "numeric" }) : "-");

export default function IncentiveCustomersPage() {
  const qc = useQueryClient();
  const [territory, setTerritory] = useState("");
  const [salesFilter, setSalesFilter] = useState("");
  const [unassigned, setUnassigned] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [search, setSearch] = useState("");
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [target, setTarget] = useState("");
  const [moveTerritory, setMoveTerritory] = useState(true);
  const [visits, setVisits] = useState<{ id: string; name: string } | null>(null);
  useEffect(() => {
    if (new URLSearchParams(window.location.search).get("unassigned") === "1") setUnassigned(true);
  }, []);

  const { data: territories = [] } = useQuery({
    queryKey: ["territories-all"],
    queryFn: async () => (await api.get("/territories")).data?.data || [],
  });
  const { data: reps = [] } = useQuery({
    queryKey: ["sales-reps-active"],
    queryFn: async () => (await api.get("/sales-reps?active=1&sort_by=name&sort_dir=asc")).data?.data || [],
  });
  const { data: rows = [], isLoading } = useQuery({
    queryKey: ["incentive-customers", territory, salesFilter, unassigned, search],
    queryFn: async () => {
      const p = new URLSearchParams();
      if (territory) p.set("territory_id", territory);
      if (salesFilter) p.set("sales_rep_id", salesFilter);
      if (unassigned) p.set("unassigned", "1");
      if (search) p.set("search", search);
      return (await api.get(`/sales-incentive/customers?${p}`)).data?.data || [];
    },
  });

  const assign = useMutation({
    mutationFn: async () =>
      api.post("/sales-incentive/customers/assign", {
        customer_ids: Array.from(picked),
        sales_rep_id: target === "__none" ? null : target,
        set_territory: moveTerritory,
      }),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ["incentive-customers"] });
      qc.invalidateQueries({ queryKey: ["customers"] });
      setPicked(new Set());
      alert(res.data?.message || "Tersimpan");
    },
    onError: (e: any) => alert("Gagal: " + (e.response?.data?.message || e.message)),
  });

  const summary = useMemo(() => {
    const m = new Map<string, { name: string; n: number; out: number }>();
    rows.forEach((r: any) => {
      const k = r.sales_rep_id || "";
      const cur = m.get(k) || { name: r.sales_rep_name || "Belum ada sales", n: 0, out: 0 };
      cur.n++;
      cur.out += Number(r.outstanding) || 0;
      m.set(k, cur);
    });
    return Array.from(m.entries()).sort((a, b) => b[1].n - a[1].n);
  }, [rows]);

  const allPicked = rows.length > 0 && rows.every((r: any) => picked.has(r.id));
  const toggle = (id: string) => {
    const n = new Set(picked);
    n.has(id) ? n.delete(id) : n.add(id);
    setPicked(n);
  };

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1.5 text-xs">
      <div className="shrink-0 flex items-center gap-2 border-b border-slate-200 pb-1">
        <span className="text-[11px] text-slate-500">Centang pelanggan, lalu pilih sales yang memegangnya. Semua pesanannya, termasuk dari aplikasi pelanggan, dihitung ke sales ini.</span>
      </div>

      <div className="shrink-0 bg-white border border-slate-200 rounded p-2 flex flex-wrap items-center gap-2">
        <select value={territory} onChange={(e) => setTerritory(e.target.value)} className="h-7 px-2 rounded border border-slate-300 bg-white">
          <option value="">Semua wilayah</option>
          <option value="none">Tanpa wilayah</option>
          {territories.map((t: any) => <option key={t.id} value={t.id}>{t.name}</option>)}
        </select>
        <select value={salesFilter} onChange={(e) => setSalesFilter(e.target.value)} className="h-7 px-2 rounded border border-slate-300 bg-white">
          <option value="">Semua sales</option>
          {reps.map((r: any) => <option key={r.id} value={r.id}>{r.name}</option>)}
        </select>
        <label className="flex items-center gap-1 cursor-pointer">
          <input type="checkbox" checked={unassigned} onChange={(e) => setUnassigned(e.target.checked)} /> Hanya yang belum ada sales
        </label>
        <input
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && setSearch(keyword)}
          placeholder="Cari nama / kode / kota"
          className="h-7 px-2 rounded border border-slate-300 w-56"
        />
        <button onClick={() => setSearch(keyword)} className="h-7 px-3 bg-sky-500 hover:bg-sky-600 text-white rounded flex items-center gap-1">
          <Search className="w-3.5 h-3.5" /> Cari
        </button>
      </div>

      <div className="shrink-0 flex flex-wrap gap-1.5">
        {summary.map(([id, s]) => (
          <span key={id || "none"} className={`px-2 py-1 rounded border ${id ? "bg-white border-slate-200" : "bg-amber-50 border-amber-200 text-amber-800"}`}>
            <b>{s.name}</b>: {s.n} pelanggan • piutang {rupiah(s.out)}
          </span>
        ))}
      </div>

      {picked.size > 0 && (
        <div className="shrink-0 flex flex-wrap items-center gap-2 bg-sky-50 border border-sky-200 rounded p-2">
          <UserCheck className="w-4 h-4 text-sky-700" />
          <b>{picked.size} pelanggan dipilih</b> → pindahkan ke
          <select value={target} onChange={(e) => setTarget(e.target.value)} className="h-7 px-2 rounded border border-slate-300 bg-white">
            <option value="">-- pilih sales --</option>
            <option value="__none">(Lepas, tanpa sales)</option>
            {reps.map((r: any) => (
              <option key={r.id} value={r.id}>{r.name} ({levelOf(r.level).label}){r.territory?.name ? ` • ${r.territory.name}` : ""}</option>
            ))}
          </select>
          <label className="flex items-center gap-1 cursor-pointer">
            <input type="checkbox" checked={moveTerritory} onChange={(e) => setMoveTerritory(e.target.checked)} /> ikut pindahkan wilayah pelanggan ke wilayah sales
          </label>
          <button
            disabled={!target || assign.isPending}
            onClick={() => assign.mutate()}
            className="h-7 px-3 bg-emerald-600 hover:bg-emerald-700 text-white rounded font-semibold disabled:opacity-50"
          >
            Simpan
          </button>
          <button onClick={() => setPicked(new Set())} className="h-7 px-3 border border-slate-300 rounded bg-white">Batal pilih</button>
        </div>
      )}

      <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded overflow-auto">
        <table className="w-full text-left border-collapse">
          <thead className="bg-slate-100 text-[11px] text-slate-700 sticky top-0">
            <tr>
              <th className="py-2 px-2 w-8 text-center">
                <input type="checkbox" checked={allPicked} onChange={() => setPicked(allPicked ? new Set() : new Set(rows.map((r: any) => r.id)))} />
              </th>
              <th className="py-2 px-3">Kode</th>
              <th className="py-2 px-3">Pelanggan</th>
              <th className="py-2 px-3">Kota</th>
              <th className="py-2 px-3">Wilayah</th>
              <th className="py-2 px-3">Sales</th>
              <th className="py-2 px-3">Dikunci Sampai</th>
              <th className="py-2 px-3">Kunjungan Terakhir</th>
              <th className="py-2 px-3 text-right">Piutang</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {isLoading ? (
              <tr><td colSpan={9} className="py-8 text-center text-slate-400">Memuat...</td></tr>
            ) : rows.length === 0 ? (
              <tr><td colSpan={9} className="py-8 text-center text-slate-400">Tidak ada pelanggan</td></tr>
            ) : (
              rows.map((r: any) => (
                <tr key={r.id} onClick={() => toggle(r.id)} className={`cursor-pointer ${picked.has(r.id) ? "bg-sky-50" : "hover:bg-slate-50"}`}>
                  <td className="py-1.5 px-2 text-center"><input type="checkbox" checked={picked.has(r.id)} readOnly /></td>
                  <td className="py-1.5 px-3 font-mono text-[11px]">{r.code}</td>
                  <td className="py-1.5 px-3 font-semibold">{r.name}</td>
                  <td className="py-1.5 px-3">{r.city || "-"}</td>
                  <td className="py-1.5 px-3">{r.territory_name || <span className="text-amber-600">-</span>}</td>
                  <td className="py-1.5 px-3">{r.sales_rep_name || <span className="text-amber-600">{r.sales_released_at ? `Dilepas ${tgl(r.sales_released_at)}, tidak dikunjungi` : "Belum ada"}</span>}</td>
                  <td className="py-1.5 px-3">{tgl(r.locked_until)}</td>
                  <td className="py-1.5 px-3 max-w-[260px]">{r.last_visit_at ? <button onClick={(e) => { e.stopPropagation(); setVisits({ id: r.id, name: r.name }); }} title="Lihat riwayat kunjungan" className="text-sky-700 hover:underline">{tgl(r.last_visit_at)}</button> : "-"}{r.release_in_days != null && r.release_in_days <= 7 && <span className="text-rose-600"> (dilepas {r.release_in_days} hari lagi)</span>}{r.last_visit_at && <div className="text-[11px] text-slate-500 truncate" title={r.last_visit_place}>{r.last_visit_place || "Tanpa lokasi"}</div>}</td>
                  <td className="py-1.5 px-3 text-right font-mono">{rupiah(r.outstanding)}</td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      {visits && <VisitHistoryModal admin customer={visits} onClose={() => setVisits(null)} />}
    </div>
  );
}
