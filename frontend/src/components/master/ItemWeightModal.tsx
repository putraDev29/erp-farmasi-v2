"use client";

import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { X } from "lucide-react";
import { api } from "@/lib/api";

interface Row { id: string; code: string; name: string; unit: string; units: string; weight: number }

const toGram = (v: string) => parseFloat(v.replace(",", "."));

/** Isi berat banyak item sekaligus: gram per satuan terkecil. Baris yang dikosongkan tidak diubah. */
export default function ItemWeightModal({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [missing, setMissing] = useState(true);
  const [search, setSearch] = useState("");
  const [val, setVal] = useState<Record<string, string>>({});
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);

  const { data: all = [], isLoading, isError, refetch } = useQuery<Row[]>({
    queryKey: ["product-weights"],
    queryFn: async () => (await api.get("/products/weights")).data?.data || [],
  });
  const q = search.trim().toLowerCase();
  const rows = all.filter((r) => (!missing || !(Number(r.weight) > 0)) && (!q || `${r.code} ${r.name}`.toLowerCase().includes(q)));
  const empty = all.filter((r) => !(Number(r.weight) > 0)).length;
  const filled = Object.entries(val).filter(([, v]) => v.trim() !== "");

  const save = async () => {
    if (filled.some(([, v]) => !(toGram(v) > 0))) return setErr("Berat harus lebih dari 0 gram.");
    setErr("");
    setMsg("");
    setBusy(true);
    try {
      const res = await api.put("/products/weights", { items: filled.map(([id, v]) => ({ id, weight: toGram(v) })) });
      setVal({});
      setMsg(res.data?.message || "Berat tersimpan");
      await refetch();
      onDone();
    } catch (e: any) {
      setErr(e?.response?.data?.message || e?.message || "Gagal menyimpan berat");
    } finally {
      setBusy(false);
    }
  };

  // Enter = pindah ke baris berikutnya
  const next = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key !== "Enter") return;
    e.preventDefault();
    const list = Array.from(document.querySelectorAll<HTMLInputElement>("input[data-weight]"));
    list[list.indexOf(e.currentTarget) + 1]?.focus();
  };

  return (
    <div className="fixed inset-0 bg-slate-900/40 flex items-center justify-center z-50 p-4">
      <div className="bg-white rounded-lg border border-slate-200 shadow-xl max-w-3xl w-full max-h-[90vh] flex flex-col text-xs">
        <div className="flex items-center justify-between border-b border-slate-200 px-4 py-2.5">
          <div>
            <h3 className="font-bold text-sm text-slate-800">Isi Berat Item</h3>
            <p className="text-slate-600">Berat 1 satuan terkecil dalam gram. Berat Strip, Box, dan lainnya dihitung otomatis.</p>
          </div>
          <button type="button" onClick={onClose} className="p-1 text-slate-500 hover:text-slate-800" title="Tutup"><X className="w-4 h-4" /></button>
        </div>
        <div className="flex flex-wrap items-center gap-3 px-4 py-2">
          <input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Cari kode / nama item" className="h-8 px-2 w-64 border border-slate-300 rounded" />
          <label className="inline-flex items-center gap-1.5 cursor-pointer"><input type="checkbox" checked={missing} onChange={(e) => setMissing(e.target.checked)} />Hanya yang belum diisi ({empty})</label>
        </div>
        <div className="flex-1 min-h-0 overflow-auto border-y border-slate-200">
          <table className="w-full text-left border-collapse">
            <thead className="sticky top-0 bg-slate-100 text-slate-700">
              <tr><th className="px-3 py-1.5">Kode</th><th className="px-3 py-1.5">Nama Item</th><th className="px-3 py-1.5">Satuan terkecil</th><th className="px-3 py-1.5">Isi satuan lain</th><th className="px-3 py-1.5 text-right w-32">Berat (gram)</th></tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {rows.length === 0 && (
                <tr><td colSpan={5} className="px-3 py-8 text-center text-slate-500">{isLoading ? "Memuat..." : isError ? "Gagal memuat item." : missing && !q ? "Semua item sudah punya berat." : "Item tidak ditemukan."}</td></tr>
              )}
              {rows.map((r) => (
                <tr key={r.id}>
                  <td className="px-3 py-1 font-mono">{r.code}</td>
                  <td className="px-3 py-1 font-medium text-slate-900">{r.name}</td>
                  <td className="px-3 py-1">{r.unit || "-"}</td>
                  <td className="px-3 py-1 text-slate-600">{r.units || "-"}</td>
                  <td className="px-3 py-1">
                    <input data-weight inputMode="decimal" aria-label={`Berat ${r.name}`} value={val[r.id] ?? ""} placeholder={Number(r.weight) > 0 ? String(Number(r.weight)) : "0"} onKeyDown={next}
                      onChange={(e) => setVal((p) => ({ ...p, [r.id]: e.target.value.replace(/[^0-9.,]/g, "") }))}
                      className="w-full h-7 px-2 border border-slate-300 rounded text-right focus:outline-none focus:border-sky-500" />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <div className="flex items-center justify-between gap-3 px-4 py-2.5">
          <span className={err ? "text-rose-700 font-semibold" : "text-emerald-700 font-semibold"}>{err || msg}</span>
          <div className="flex gap-2">
            <button type="button" onClick={onClose} className="h-8 px-3 border border-slate-300 rounded font-semibold text-slate-700 hover:bg-slate-50">Tutup</button>
            <button type="button" onClick={save} disabled={busy || !filled.length} className="h-8 px-4 rounded bg-emerald-600 text-white font-bold hover:bg-emerald-700 disabled:opacity-50">{busy ? "Menyimpan..." : `Simpan${filled.length ? ` (${filled.length})` : ""}`}</button>
          </div>
        </div>
      </div>
    </div>
  );
}
