"use client";

import React from "react";

const SOURCES: Record<string, { label: string; cls: string; sales?: boolean }> = {
  SALES_APP: { label: "📱 Sales Mobile", cls: "bg-violet-100 text-violet-800 border-violet-300", sales: true },
  SALES_WEB: { label: "Sales Web", cls: "bg-sky-100 text-sky-800 border-sky-300", sales: true },
  MOBILE: { label: "Aplikasi Pelanggan", cls: "bg-orange-100 text-orange-800 border-orange-300" },
  MARKETPLACE: { label: "Marketplace", cls: "bg-orange-100 text-orange-800 border-orange-300" },
  FAKTUR: { label: "Dari Faktur", cls: "bg-slate-100 text-slate-600 border-slate-300" },
  BACKOFFICE: { label: "Admin", cls: "bg-slate-100 text-slate-700 border-slate-300" },
};

export const isFromSales = (source?: string) => Boolean(SOURCES[(source || "").toUpperCase()]?.sales);

/** Asal pesanan. Untuk pesanan dari akun Sales, nama salesnya ikut ditampilkan. */
export function OrderSourceBadge({ source, salesName }: { source?: string; salesName?: string }) {
  const code = (source || "BACKOFFICE").toUpperCase();
  const s = SOURCES[code] || { label: code, cls: SOURCES.BACKOFFICE.cls };
  return (
    <span className="inline-flex items-center gap-1">
      <span className={`inline-block px-1.5 rounded border text-[10px] font-bold ${s.cls}`}>{s.label}</span>
      {salesName && <span className="font-semibold text-slate-800">{salesName}</span>}
    </span>
  );
}
