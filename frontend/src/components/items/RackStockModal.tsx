"use client";

import React, { useEffect, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { PackageOpen, X } from "lucide-react";
import { api } from "@/lib/api";
import { useRackLocations, RackSuggestion } from "@/lib/rackLocations";
import { useUnchanged } from "@/lib/useUnchanged";

const num = (v: number) => v.toLocaleString("id-ID", { maximumFractionDigits: 4 });
const errMsg = (e: any) => e?.response?.data?.message || e?.message || "Gagal";

/** Rak, tempat simpan, dan jumlah per satuan di satu gudang. Yang belum masuk rak tampil "Belum ditempatkan". */
export function RackStockModal({ item, onClose }: { item: { id: string; name: string }; onClose: () => void }) {
  const qc = useQueryClient();
  const [warehouse, setWarehouse] = useState("");
  const rackOptions = useRackLocations();
  const { data: suggestion } = useQuery({
    queryKey: ["rack-suggest-product", item.id],
    queryFn: async () => (await api.get("/rack-locations/suggest", { params: { product_id: item.id } })).data?.data as RackSuggestion,
  });
  const { data, error, dataUpdatedAt } = useQuery({
    queryKey: ["product-racks", item.id, warehouse],
    queryFn: async () => (await api.get(`/products/${item.id}/racks`, { params: { warehouse_id: warehouse || undefined } })).data?.data,
    refetchOnWindowFocus: false,
  });
  const [rows, setRows] = useState<any[]>([]);
  useEffect(() => {
    if (data) setRows(data.units.map((u: any) => ({ ...u, qty: String(u.qty) })));
  }, [data]);
  const unchanged = useUnchanged(rows, !!data && `rak:${dataUpdatedAt}`);

  const refresh = () => ["product-racks", "products", "product"].forEach((k) => qc.invalidateQueries({ queryKey: [k] }));
  const save = useMutation({
    mutationFn: async () => api.put(`/products/${item.id}/racks`, { warehouse_id: data.warehouse_id, units: rows.map((r) => ({ ...r, qty: Number(r.qty) || 0 })) }),
    onSuccess: refresh,
    onError: (e) => alert(errMsg(e)),
  });
  const open = useMutation({
    mutationFn: async (unit_id: string) => api.post(`/products/${item.id}/racks/open`, { warehouse_id: data.warehouse_id, unit_id }),
    onSuccess: (r) => { alert(r.data?.message); refresh(); },
    onError: (e) => alert(errMsg(e)),
  });
  const set = (i: number, patch: object) => setRows((l) => l.map((r, j) => (j === i ? { ...r, ...patch } : r)));

  const base = data?.units?.[0]?.unit_name || "";
  const total = data?.total || 0;
  const unplaced = total - rows.reduce((a, r) => a + (Number(r.qty) || 0) * r.multiplier, 0);
  const input = "h-7 px-2 rounded border border-slate-300 w-full";

  return (
    <div className="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4" onClick={onClose}>
      <div className="bg-white rounded-xl shadow-2xl w-full max-w-3xl max-h-[90vh] flex flex-col text-xs" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center gap-2 px-4 py-3 border-b border-slate-200">
          <div className="font-bold text-sm">Rak & Stok per Satuan: {item.name}</div>
          <button type="button" onClick={onClose} aria-label="Tutup" className="ml-auto p-1 rounded hover:bg-slate-100"><X className="w-4 h-4" /></button>
        </div>
        <div className="p-4 space-y-2 overflow-auto">
          {error ? <div className="text-rose-600">{errMsg(error)}</div> : !data ? <div className="text-slate-500">Memuat...</div> : (
            <>
              <label className="flex items-center gap-2 font-semibold">
                Gudang
                <select value={data.warehouse_id} onChange={(e) => setWarehouse(e.target.value)} className="h-7 px-2 rounded border border-slate-300 bg-white font-normal">
                  {data.warehouses.map((w: any) => <option key={w.id} value={w.id}>{w.name}</option>)}
                </select>
              </label>
              <datalist id="rack-location-options">{rackOptions.map((r) => <option key={r.id} value={r.code}>{r.name}</option>)}</datalist>
              {suggestion && <div className="text-[11px] text-slate-500">Saran rak untuk obat ini: <b>{suggestion.code}</b> ({suggestion.reason}){rackOptions.length > 0 && !suggestion.exists && " - belum dibuat di Daftar Rak"}</div>}
              <table className="w-full text-left border-collapse">
                <thead className="bg-slate-100">
                  <tr><th className="py-1.5 px-2">Satuan</th><th className="py-1.5 px-2">Rak</th><th className="py-1.5 px-2">Penyimpanan</th><th className="py-1.5 px-2 w-32">Jumlah di Rak</th><th className="py-1.5 px-2 w-24" /></tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {rows.map((r, i) => (
                    <tr key={r.unit_id}>
                      <td className="py-1.5 px-2 whitespace-nowrap font-semibold">{r.unit_name}{i > 0 && <span className="font-normal text-slate-500"> (isi {num(r.multiplier)} {base})</span>}</td>
                      <td className="py-1.5 px-2"><input aria-label={`Rak ${r.unit_name}`} list="rack-location-options" maxLength={100} value={r.rack} onChange={(e) => set(i, { rack: e.target.value.toUpperCase() })} placeholder={suggestion ? `saran: ${suggestion.code}` : ""} className={input} /></td>
                      <td className="py-1.5 px-2"><input aria-label={`Penyimpanan ${r.unit_name}`} maxLength={200} value={r.storage_location} onChange={(e) => set(i, { storage_location: e.target.value })} className={input} /></td>
                      <td className="py-1.5 px-2"><input aria-label={`Jumlah ${r.unit_name}`} type="number" min={0} step="any" value={r.qty} onChange={(e) => set(i, { qty: e.target.value })} className={`${input} text-right`} /></td>
                      <td className="py-1.5 px-2">
                        {i > 0 && (
                          <button type="button" onClick={() => confirm(`Buka 1 ${r.unit_name} ${item.name}?`) && open.mutate(r.unit_id)} disabled={open.isPending || !unchanged || Number(r.qty) < 1}
                            title={unchanged ? "Pindahkan 1 kemasan ke rak satuan yang lebih kecil" : "Simpan dulu perubahan"}
                            className="h-7 px-2 rounded border border-slate-300 hover:bg-slate-50 inline-flex items-center gap-1 whitespace-nowrap disabled:opacity-40 disabled:cursor-not-allowed">
                            <PackageOpen className="w-3.5 h-3.5" /> Buka 1
                          </button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <div className="flex flex-wrap gap-x-4 font-semibold">
                <span>Stok gudang: {num(total)} {base}</span>
                <span className={unplaced < -0.0001 ? "text-rose-600" : unplaced > 0.0001 ? "text-amber-700" : "text-emerald-700"}>
                  {unplaced < -0.0001 ? `Melebihi stok: ${num(-unplaced)} ${base}` : `Belum ditempatkan: ${num(Math.max(unplaced, 0))} ${base}`}
                </span>
              </div>
              <div className="text-slate-500">Batch dan kedaluwarsa tetap dicatat per gudang, tidak per rak.</div>
            </>
          )}
        </div>
        <div className="flex justify-end gap-2 px-4 py-3 border-t border-slate-200">
          <button type="button" onClick={onClose} className="h-8 px-4 border border-slate-300 rounded">Tutup</button>
          <button type="button" onClick={() => save.mutate()} disabled={!data || save.isPending || unchanged || unplaced < -0.0001}
            className="h-8 px-4 bg-emerald-600 hover:bg-emerald-700 text-white rounded font-semibold disabled:opacity-50 disabled:cursor-not-allowed">
            {save.isPending ? "Menyimpan..." : "Simpan"}
          </button>
        </div>
      </div>
    </div>
  );
}
