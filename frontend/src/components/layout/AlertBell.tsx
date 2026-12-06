"use client";

import React, { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { AlertTriangle, Bell, Info, XCircle } from "lucide-react";
import { api } from "@/lib/api";

interface Alert {
  kind: string;
  level: "danger" | "warning" | "info";
  title: string;
  detail?: string;
  link?: string;
  count?: number;
  samples?: string[];
}

const icon = {
  danger: <XCircle className="w-4 h-4 text-rose-600 shrink-0" />,
  warning: <AlertTriangle className="w-4 h-4 text-amber-500 shrink-0" />,
  info: <Info className="w-4 h-4 text-sky-500 shrink-0" />,
};

/** Lonceng peringatan: stok minimum, ED, izin pelanggan, suhu, shift, piutang/hutang jatuh tempo */
export default function AlertBell() {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const { data: alerts = [] } = useQuery<Alert[]>({
    queryKey: ["dashboard-alerts"],
    queryFn: async () => (await api.get("/dashboard/alerts")).data?.data || [],
    refetchInterval: 5 * 60 * 1000,
    staleTime: 60 * 1000,
  });
  useEffect(() => {
    const h = (e: MouseEvent) => { if (box.current && !box.current.contains(e.target as Node)) setOpen(false); };
    document.addEventListener("mousedown", h);
    return () => document.removeEventListener("mousedown", h);
  }, []);
  const important = alerts.filter((a) => a.level !== "info").length;

  return (
    <div className="relative" ref={box}>
      <button onClick={() => setOpen(!open)} className="relative p-1.5 rounded-lg hover:bg-slate-100 text-slate-600 hover:text-slate-900 transition" title="Peringatan">
        <Bell className="w-4 h-4" />
        {alerts.length > 0 && (
          <span className={"absolute -top-0.5 -right-0.5 min-w-[16px] h-4 px-1 rounded-full text-[10px] font-bold text-white flex items-center justify-center ring-2 ring-white " + (important ? "bg-rose-500" : "bg-sky-500")}>
            {alerts.length}
          </span>
        )}
      </button>
      {open && (
        <div className="absolute right-0 mt-2 w-[380px] max-h-[70vh] overflow-y-auto bg-white rounded-xl shadow-2xl border border-slate-200 z-50">
          <div className="px-4 py-2.5 border-b border-slate-100 font-semibold text-slate-800 text-sm">Peringatan</div>
          {alerts.length === 0 && <div className="px-4 py-6 text-sm text-slate-400 text-center">Tidak ada peringatan 🎉</div>}
          {alerts.map((a) => (
            <button key={a.kind} className="w-full text-left px-4 py-3 border-b border-slate-50 hover:bg-slate-50 flex gap-2.5"
              onClick={() => { setOpen(false); if (a.link) router.push(a.link); }}>
              {icon[a.level] || icon.info}
              <div className="min-w-0">
                <div className="text-sm font-medium text-slate-800">{a.title}</div>
                {a.samples?.map((s, i) => <div key={i} className="text-[11px] text-slate-500 truncate">• {s}</div>)}
              </div>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
