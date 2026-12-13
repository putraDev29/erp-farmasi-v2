"use client";

import React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";

const TABS = [
  { href: "/purchasing/tax-invoices", label: "Daftar & Ekspor" },
  { href: "/purchasing/tax-invoices/compare", label: "Cocokkan Coretax" },
];

/** Judul & tab Faktur Pajak Masukan. children = tombol di kanan. */
export function TaxInputTabs({ children }: { children?: React.ReactNode }) {
  const path = usePathname();
  return (
    <div className="shrink-0 flex flex-wrap items-center gap-x-4 gap-y-1.5 border-b border-slate-200 text-xs">
      <h1 className="text-sm font-semibold text-slate-800 pb-1">Faktur Pajak Masukan</h1>
      <nav className="flex self-end">
        {TABS.map((t) => (
          <Link key={t.href} href={t.href} aria-current={path === t.href ? "page" : undefined}
            className={`px-3 pb-1.5 pt-1 -mb-px border-b-2 font-semibold ${path === t.href ? "border-emerald-600 text-emerald-700" : "border-transparent text-slate-500 hover:text-slate-800"}`}>
            {t.label}
          </Link>
        ))}
      </nav>
      <div className="ml-auto flex items-center gap-1.5 flex-wrap pb-1">{children}</div>
    </div>
  );
}
