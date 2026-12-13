"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import { Loader2 } from "lucide-react";
import { busyTitle, subscribeBusy } from "@/lib/busy";

/** Layar tunggu untuk semua halaman. Penguncian klik & ketikan ada di lib/busy. */
export function BusyOverlay() {
  const title = useSyncExternalStore(subscribeBusy, busyTitle, () => "");
  const on = title !== "";
  const [slow, setSlow] = useState(false);
  useEffect(() => {
    if (!on) return;
    const t = setTimeout(() => setSlow(true), 15000);
    return () => { clearTimeout(t); setSlow(false); };
  }, [on]);
  if (!on) return null;
  return createPortal(
    <div data-busy role="alertdialog" aria-modal="true" aria-busy="true" aria-label={title} className="print:hidden fixed inset-0 z-[99999] bg-slate-900/40 flex items-center justify-center p-4 cursor-wait">
      <div className="bg-white rounded-lg shadow-xl px-6 py-5 flex items-center gap-4 max-w-sm">
        <Loader2 className="w-8 h-8 animate-spin text-emerald-600 shrink-0" />
        <div>
          <p className="text-sm font-semibold text-slate-800">{title}</p>
          <p className="text-xs text-slate-500 mt-0.5">{slow ? "Masih diproses, mohon tunggu. Jangan menutup atau memuat ulang halaman." : "Mohon tunggu sampai selesai."}</p>
        </div>
      </div>
    </div>,
    document.body
  );
}
