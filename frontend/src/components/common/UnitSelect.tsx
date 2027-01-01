"use client";

import React from "react";
import type { ProductUnitOption } from "@/lib/productUnits";

/** Kolom Satuan di baris item: pilihan satuan obat (Tablet / Strip / Box) bila obat punya lebih dari satu satuan, selain itu teks biasa. */
export function UnitSelect({
  options,
  unitId,
  name,
  disabled,
  onPick,
  className = "",
  rowIndex,
  onEnterKey,
}: {
  options: ProductUnitOption[];
  unitId: string;
  name: string;
  disabled?: boolean;
  onPick: (unitId: string) => void;
  className?: string;
  rowIndex?: number;
  onEnterKey?: () => void;
}) {
  if (disabled || options.length < 2) return <>{name}</>;
  return (
    <select
      value={unitId}
      data-row-unit={rowIndex}
      onClick={(e) => e.stopPropagation()}
      onChange={(e) => onPick(e.target.value)}
      onKeyDown={(e) => {
        if (e.key === "Enter" && onEnterKey) {
          e.preventDefault();
          onEnterKey();
        }
      }}
      title="Pilih satuan. Stok, harga, dan rak mengikuti satuan ini."
      className={`h-5 max-w-[110px] px-0.5 border border-slate-300 rounded text-[10.5px] bg-white focus:outline-none focus:border-sky-500 ${className}`}
    >
      {options.map((o) => (
        <option key={o.unit_id} value={o.unit_id}>
          {o.multiplier > 1 ? `${o.name} (${o.multiplier})` : o.name}
        </option>
      ))}
    </select>
  );
}

/** Harga untuk satuan baru: harga satuan itu di master item; bila kosong, harga satuan sekarang diskalakan dengan isi satuan. */
export function priceForUnit(opts: ProductUnitOption[], currentUnitId: string, nextUnitId: string, currentPrice: number, kind: "purchase" | "sales"): number {
  const next = opts.find((o) => o.unit_id === nextUnitId);
  if (!next) return currentPrice;
  const set = kind === "purchase" ? next.purchase_price : next.selling_price;
  if (set && set > 0) return set;
  const curMult = opts.find((o) => o.unit_id === currentUnitId)?.multiplier || 1;
  return Math.round((currentPrice / curMult) * next.multiplier * 100) / 100;
}
