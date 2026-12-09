"use client";

import React, { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { AlertTriangle, Bell, CheckCircle2, Info, PackageSearch, XCircle } from "lucide-react";
import { api } from "@/lib/api";
import {
  clearFulfillmentNotifs,
  FulfillmentWebNotif,
  loadFulfillmentNotifs,
  markFulfillmentNotifsRead,
  onFulfillmentNotifsChanged,
} from "@/lib/fulfillmentNotify";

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

const ffIcon = {
  success: <CheckCircle2 className="w-4 h-4 text-emerald-600 shrink-0 mt-0.5" />,
  warning: <AlertTriangle className="w-4 h-4 text-amber-500 shrink-0 mt-0.5" />,
  info: <PackageSearch className="w-4 h-4 text-sky-500 shrink-0 mt-0.5" />,
};

const timeAgo = (iso: string) => {
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 60) return "baru saja";
  if (s < 3600) return `${Math.floor(s / 60)} mnt lalu`;
  if (s < 86400) return `${Math.floor(s / 3600)} jam lalu`;
  return new Date(iso).toLocaleDateString("id-ID", { day: "2-digit", month: "short" });
};

/** Lonceng: aktivitas picking & cek dari HP, serta peringatan (stok minimum, ED, izin pelanggan, suhu, shift, jatuh tempo) */
export default function AlertBell() {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [ff, setFf] = useState<FulfillmentWebNotif[]>([]);
  const [perm, setPerm] = useState<string>("unsupported");
  const box = useRef<HTMLDivElement>(null);
  const { data: alerts = [] } = useQuery<Alert[]>({
    queryKey: ["dashboard-alerts"],
    queryFn: async () => (await api.get("/dashboard/alerts")).data?.data || [],
    refetchInterval: 5 * 60 * 1000,
    staleTime: 60 * 1000,
  });
  useEffect(() => {
    const h = (e: MouseEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) {
        setOpen((o) => { if (o) markFulfillmentNotifsRead(); return false; });
      }
    };
    document.addEventListener("mousedown", h);
    return () => document.removeEventListener("mousedown", h);
  }, []);
  useEffect(() => {
    setFf(loadFulfillmentNotifs());
    if (typeof Notification !== "undefined") setPerm(Notification.permission);
    return onFulfillmentNotifsChanged(() => setFf(loadFulfillmentNotifs()));
  }, []);

  const unread = ff.filter((n) => !n.read).length;
  const important = alerts.filter((a) => a.level !== "info").length;
  const badge = alerts.length + unread;

  const toggle = () => {
    const next = !open;
    setOpen(next);
    if (!next) markFulfillmentNotifsRead();
  };

  return (
    <div className="relative" ref={box}>
      <button onClick={toggle} className="relative p-1.5 rounded-lg hover:bg-slate-100 text-slate-600 hover:text-slate-900 transition" title="Notifikasi & Peringatan">
        <Bell className="w-4 h-4" />
        {badge > 0 && (
          <span className={"absolute -top-0.5 -right-0.5 min-w-[16px] h-4 px-1 rounded-full text-[10px] font-bold text-white flex items-center justify-center ring-2 ring-white " + (unread ? "bg-indigo-600" : important ? "bg-rose-500" : "bg-sky-500")}>
            {badge}
          </span>
        )}
      </button>
      {open && (
        <div className="absolute right-0 mt-4 w-[380px] max-h-[70vh] overflow-y-auto bg-white rounded-xl shadow-2xl border border-slate-200 z-50">
          {ff.length > 0 && (
            <>
              <div className="px-4 py-2.5 border-b border-slate-100 font-semibold text-slate-800 text-sm flex items-center justify-between">
                <span>Aktivitas Terbaru</span>
                <button className="text-[11px] font-normal text-slate-400 hover:text-rose-600" onClick={() => clearFulfillmentNotifs()}>Hapus</button>
              </div>
              {perm === "default" && (
                <button
                  className="w-full text-left px-4 py-2 text-[11px] bg-indigo-50 text-indigo-700 hover:bg-indigo-100 border-b border-indigo-100"
                  onClick={async () => setPerm(await Notification.requestPermission())}
                >
                  🔔 Aktifkan notifikasi browser (muncul walau tab ERP tidak sedang dibuka)
                </button>
              )}
              {ff.slice(0, 15).map((n) => (
                <button key={n.id} className={"w-full text-left px-4 py-2.5 border-b border-slate-50 hover:bg-slate-50 flex gap-2.5 " + (n.read ? "" : "bg-indigo-50/50")}
                  onClick={() => { setOpen(false); markFulfillmentNotifsRead(); router.push(n.href || "/sales/fulfillment"); }}>
                  {ffIcon[n.level] || ffIcon.info}
                  <div className="min-w-0 flex-1">
                    <div className="text-sm font-medium text-slate-800 flex justify-between gap-2">
                      <span className="truncate">{n.title}</span>
                      <span className="text-[10px] font-normal text-slate-400 shrink-0">{timeAgo(n.at)}</span>
                    </div>
                    <div className="text-[11px] text-slate-500">{n.body}</div>
                  </div>
                </button>
              ))}
            </>
          )}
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
