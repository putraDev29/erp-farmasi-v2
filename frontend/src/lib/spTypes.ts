"use client";

import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";

export interface SPTypeMaster {
  id: string;
  code: string;
  name: string;
  drug_classification: string;
  form_template: string;
  for_purchase: boolean;
  for_sales: boolean;
  sort_order: number;
  description: string;
  is_active: boolean;
}

/** Daftar Jenis SP (BPOM) dari master. Semua data, termasuk yang nonaktif. */
export function useSPTypes() {
  return useQuery<SPTypeMaster[]>({
    queryKey: ["sp-types"],
    queryFn: async () => {
      const res = await api.get("/sp-types");
      return res.data?.data || [];
    },
    staleTime: 5 * 60 * 1000,
  });
}

/**
 * Pilihan dropdown Jenis SP untuk form pembelian / penjualan:
 * yang aktif dan berlaku untuk modul tsb, ditambah kode yang sedang terpakai
 * (agar dokumen lama dengan jenis SP yang kini nonaktif tetap tampil benar).
 */
export function spTypeOptions(list: SPTypeMaster[] | undefined, usage: "purchase" | "sales", current?: string) {
  const all = list || [];
  const opts = all.filter((t) => t.is_active && (usage === "purchase" ? t.for_purchase : t.for_sales));
  const cur = (current || "").toUpperCase();
  if (cur && !opts.some((t) => t.code.toUpperCase() === cur)) {
    const found = all.find((t) => t.code.toUpperCase() === cur);
    opts.push(found || ({ code: cur, name: `SP ${cur}` } as SPTypeMaster));
  }
  if (opts.length === 0) opts.push({ code: "REGULER", name: "SP REGULER" } as SPTypeMaster);
  return opts;
}

const LEGACY_FILTER = ["OOT", "PREKURSOR", "NARKOTIKA", "PSIKOTROPIKA"];

/** Golongan obat yang boleh dicari untuk jenis SP ini ("" = semua item). */
export function spDrugClass(list: SPTypeMaster[] | undefined, code?: string) {
  const c = (code || "").toUpperCase();
  if (!c) return "";
  const found = (list || []).find((t) => t.code.toUpperCase() === c);
  if (found) return (found.drug_classification || "").toUpperCase();
  return LEGACY_FILTER.includes(c) ? c : "";
}

/** Format cetak dokumen SP untuk jenis SP ini. */
export function spFormTemplate(list: SPTypeMaster[] | undefined, code?: string) {
  const c = (code || "REGULER").toUpperCase();
  const found = (list || []).find((t) => t.code.toUpperCase() === c);
  return (found?.form_template || c).toUpperCase();
}
