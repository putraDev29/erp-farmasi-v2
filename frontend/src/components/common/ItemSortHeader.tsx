"use client";

import React, { useMemo, useState } from "react";
import { ArrowDown, ArrowUp, ArrowUpDown } from "lucide-react";

export type ItemSortKey = "code" | "name";
export type ItemSort = { key: ItemSortKey; dir: "asc" | "desc" } | null;

/**
 * Urutan tampilan daftar item terpilih di form transaksi.
 * Default (null) = urutan saat item dipilih. Data asli tidak diubah: hasilnya
 * daftar index sehingga baris terpilih / edit tetap menunjuk item yang sama.
 */
export function useItemSortOrder<T extends { code?: string; name?: string }>(items: T[]) {
  const [sort, setSort] = useState<ItemSort>(null);
  const order = useMemo(() => {
    const idx = items.map((_, i) => i);
    if (!sort) return idx;
    const val = (i: number) => String(items[i]?.[sort.key] ?? "");
    return idx.sort((a, b) => {
      const c = val(a).localeCompare(val(b), "id", { numeric: true, sensitivity: "base" });
      return (sort.dir === "asc" ? c : -c) || a - b;
    });
  }, [items, sort]);

  /** Klik kolom: A-Z → Z-A → kembali ke urutan pilih. */
  const toggle = (key: ItemSortKey) =>
    setSort((prev) => (!prev || prev.key !== key ? { key, dir: "asc" } : prev.dir === "asc" ? { key, dir: "desc" } : null));

  return { order, sort, toggle };
}

interface HeaderProps {
  label: string;
  sortKey: ItemSortKey;
  sort: ItemSort;
  onToggle: (key: ItemSortKey) => void;
  className?: string;
}

export const ItemSortHeader: React.FC<HeaderProps> = ({ label, sortKey, sort, onToggle, className = "" }) => {
  const active = sort?.key === sortKey ? sort.dir : null;
  const next = !active ? "A-Z" : active === "asc" ? "Z-A" : "urutan pilih";
  return (
    <th className={`${className} cursor-pointer select-none hover:bg-slate-200/60`} onClick={() => onToggle(sortKey)} title={`Urutkan ${label}: ${next}`}>
      <span className="inline-flex items-center gap-1">
        {label}
        {active === "asc" ? (
          <ArrowUp className="w-3 h-3 text-sky-600" />
        ) : active === "desc" ? (
          <ArrowDown className="w-3 h-3 text-sky-600" />
        ) : (
          <ArrowUpDown className="w-3 h-3 text-slate-400" />
        )}
        {active && <span className="text-[9px] font-semibold text-sky-700">{active === "asc" ? "A-Z" : "Z-A"}</span>}
      </span>
    </th>
  );
};
