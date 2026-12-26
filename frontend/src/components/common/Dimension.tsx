"use client";

// Dimensi barang dari master item (cm, untuk satuan terkecil). Volume satuan lain = dimensi × isi satuan (perkiraan).

import React from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";

type Row = { product_id?: string; unit_id?: string; qty?: any };
type Dim = { product_id: string; unit_id?: string | null; length: number; width: number; height: number; multiplier: number };

const angka = (n: number) => n.toLocaleString("id-ID", { maximumFractionDigits: 2 });
/** cm³ → "750 cm³", "12,5 liter", "1,2 m³" */
export const fmtVolume = (cm3: number) => (cm3 < 1000 ? `${angka(cm3)} cm³` : cm3 < 1_000_000 ? `${angka(cm3 / 1000)} liter` : `${angka(cm3 / 1_000_000)} m³`);

export function useDimensions(rows: Row[]) {
  const ids = Array.from(new Set(rows.map((r) => r.product_id).filter(Boolean) as string[])).sort();
  const { data } = useQuery<Dim[]>({
    queryKey: ["unit-weights", ids],
    queryFn: async () => (await api.get(`/products/unit-weights?ids=${ids.join(",")}`)).data?.data || [],
    enabled: ids.length > 0,
    placeholderData: keepPreviousData,
  });
  const find = (r: Row) =>
    (data || []).find((d) => d.product_id === r.product_id && (d.unit_id || "") === (r.unit_id || "")) ||
    (data || []).find((d) => d.product_id === r.product_id && !d.unit_id);
  const filled = (d?: Dim) => !!d && d.length > 0 && d.width > 0 && d.height > 0;
  let volume = 0, missing = 0;
  if (data)
    rows.filter((r) => r.product_id && Number(r.qty) > 0).forEach((r) => {
      const d = find(r);
      if (filled(d)) volume += d!.length * d!.width * d!.height * d!.multiplier * Number(r.qty);
      else missing++;
    });
  return {
    volume,
    missing,
    /** "10 × 5 × 2 cm"; kosong bila dimensi belum diisi */
    label: (r: Row) => {
      const d = find(r);
      return filled(d) ? `${angka(d!.length)} × ${angka(d!.width)} × ${angka(d!.height)} cm` : "";
    },
  };
}

/** Total volume isi faktur, beserta jumlah item yang dimensinya belum diisi. */
export function VolumeText({ dims }: { dims: ReturnType<typeof useDimensions> }) {
  return (
    <span title="Perkiraan: panjang × lebar × tinggi satuan terkecil × jumlah">
      Total volume: <b className="text-slate-800">{dims.volume > 0 ? fmtVolume(dims.volume) : "-"}</b>
      {dims.missing > 0 && <span className="text-amber-700 font-semibold"> ({dims.missing} item dimensi belum diisi)</span>}
    </span>
  );
}
