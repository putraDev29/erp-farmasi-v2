"use client";

// Berat barang: dihitung dari berat satuan terkecil di master item (gram). Dipakai di penjualan, pembelian, gudang, dan pengiriman.

import React from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";

const angka = (n: number, d = 2) => n.toLocaleString("id-ID", { maximumFractionDigits: d });

/** 750 → "750 g", 1250 → "1,25 kg" */
export const fmtWeight = (gram: any) => {
  const g = Number(gram) || 0;
  return g < 1000 ? `${angka(g)} g` : `${angka(g / 1000, 3)} kg`;
};

/** Total berat dokumen; baris yang beratnya belum diisi di master diberi peringatan. */
export function WeightText({ total, missing, className = "" }: { total: any; missing?: any; className?: string }) {
  const none = !(Number(total) > 0);
  const n = Number(missing) || 0;
  return (
    <span className={className}>
      {none ? (n > 0 ? "" : "-") : fmtWeight(total)}
      {n > 0 && <span className="text-amber-700 font-semibold" title="Isi di Daftar Item > Isi Berat, supaya total beratnya lengkap">{none ? "Berat belum diisi" : ` (${n} item berat belum diisi)`}</span>}
    </span>
  );
}

/** Berat satu baris transaksi yang sudah tersimpan. */
export function LineWeight({ item, qty }: { item: any; qty?: number }) {
  const w = Number(item?.unit_weight) || 0;
  return w > 0 ? <span>{fmtWeight(w * (Number(qty ?? item.qty) || 0))}</span> : <span className="text-amber-700">Berat belum diisi</span>;
}

type FormRow = { product_id?: string; unit_id?: string; qty?: any };

/** Total berat isi form. `saved` = baris dokumen yang sudah tersimpan: item & satuan yang sama memakai berat saat dokumen dibuat. */
export function useFormWeight(rows: FormRow[], saved?: any[]) {
  const used = rows.filter((r) => r.product_id && Number(r.qty) > 0);
  const ids = Array.from(new Set(used.map((r) => r.product_id as string))).sort();
  const { data } = useQuery<any[]>({
    queryKey: ["unit-weights", ids],
    queryFn: async () => (await api.get(`/products/unit-weights?ids=${ids.join(",")}`)).data?.data || [],
    enabled: ids.length > 0,
    placeholderData: keepPreviousData,
  });
  const map = new Map((data || []).map((w) => [`${w.product_id}|${w.unit_id || ""}`, Number(w.weight) || 0]));
  (saved || []).forEach((i) => { if (Number(i.unit_weight) > 0) map.set(`${i.product_id}|${i.unit_id || ""}`, Number(i.unit_weight)); });
  let total = 0, missing = 0;
  if (data) used.forEach((r) => {
    const w = map.get(`${r.product_id}|${r.unit_id || ""}`) ?? map.get(`${r.product_id}|`) ?? 0;
    if (w > 0) total += w * Number(r.qty);
    else missing++;
  });
  return { total, missing };
}

export function FormWeight({ rows, saved, className }: { rows: FormRow[]; saved?: any[]; className?: string }) {
  const w = useFormWeight(rows, saved);
  return <WeightText total={w.total} missing={w.missing} className={className} />;
}

/** Isian berat hasil timbang (kg, boleh kosong) + selisih terhadap berat hitungan. */
export function WeighInput({ value, onChange, expected, missing, label = "Berat hasil timbang (kg)" }: {
  value: string; onChange: (v: string) => void; expected?: any; missing?: any; label?: string;
}) {
  const kg = weighKg(value);
  return (
    <label className="block text-xs font-semibold text-slate-700">
      {label} <span className="font-normal text-slate-500">boleh kosong</span>
      <input inputMode="decimal" value={value} onChange={(e) => onChange(e.target.value.replace(/[^0-9.,]/g, ""))} placeholder="Contoh: 2,5"
        className="mt-1 w-full h-9 px-2 border border-slate-300 rounded-md bg-white font-normal" />
      {expected !== undefined && (
        <span className="block mt-1 font-normal text-slate-600">
          Berat hitungan: <WeightText total={expected} missing={missing} />
          {kg !== null && Number(expected) > 0 && !(Number(missing) > 0) && <> · <WeightDiff actual={kg * 1000} expected={expected} /></>}
        </span>
      )}
    </label>
  );
}

/** "2,5" → 2.5; kosong / tidak valid → null */
export const weighKg = (v: string): number | null => {
  const n = parseFloat(v.replace(",", "."));
  return Number.isFinite(n) && n > 0 ? n : null;
};

export function WeightDiff({ actual, expected }: { actual: any; expected: any }) {
  const d = Number(actual) - Number(expected);
  if (Math.abs(d) < 1) return <span className="text-emerald-700 font-semibold">sesuai hitungan</span>;
  return <span className="font-semibold text-amber-700">{d < 0 ? "kurang" : "lebih"} {fmtWeight(Math.abs(d))} dari hitungan</span>;
}

/** Berat hitungan dan (bila ada) hasil timbang satu dokumen. */
export function DocWeight({ doc, dark }: { doc: any; dark?: boolean }) {
  return (
    <span className={dark ? "[&_span]:!text-inherit" : ""}>
      <WeightText total={doc?.total_weight} missing={doc?.weight_missing} />
      {Number(doc?.actual_weight) > 0 && (
        <span className="text-slate-600"> · timbang <b>{fmtWeight(doc.actual_weight)}</b>
          {Number(doc.total_weight) > 0 && !(Number(doc.weight_missing) > 0) && <> (<WeightDiff actual={doc.actual_weight} expected={doc.total_weight} />)</>}
        </span>
      )}
    </span>
  );
}
