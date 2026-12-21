"use client";

// Satu menu "Insentif Sales": semua halamannya dipindah lewat tab ini.

import React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useAccess } from "@/lib/access";

const TABS = [
  { title: "Insentif Bulanan", href: "/sales/incentive" },
  { title: "Target", href: "/sales/incentive/targets" },
  { title: "Pelanggan Sales", href: "/sales/incentive/customers" },
  { title: "Kunjungan", href: "/sales/incentive/visits" },
  { title: "Piutang Sales", href: "/sales/incentive/receivables" },
  { title: "Riwayat Pembayaran", href: "/sales/commissions" },
  { title: "Aturan Insentif", href: "/sales/incentive/scheme" },
];

export default function IncentiveTabs({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const access = useAccess();
  return (
    <div className="flex flex-col h-full min-h-0 gap-2">
      <div className="shrink-0 flex items-end gap-1 border-b border-slate-200 overflow-x-auto overflow-y-hidden">
        <h1 className="text-base font-semibold text-slate-800 pr-4 pb-1.5 whitespace-nowrap">Insentif Sales</h1>
        {TABS.filter((t) => access.canOpenPath(t.href)).map((t) => (
          <Link
            key={t.href}
            href={t.href}
            className={`px-3 py-1.5 text-xs whitespace-nowrap border-b-2 ${
              pathname === t.href ? "border-emerald-600 text-emerald-700 font-bold" : "border-transparent text-slate-500 hover:text-slate-800 font-medium"
            }`}
          >
            {t.title}
          </Link>
        ))}
      </div>
      <div className="flex-1 min-h-0">{children}</div>
    </div>
  );
}
