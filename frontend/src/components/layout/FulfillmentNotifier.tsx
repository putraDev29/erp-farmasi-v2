"use client";

// Menerima kabar realtime dari server (WebSocket) saat picker / checker di HP
// mengambil nota dan saat picking / pengecekan selesai, lalu menampilkan pop-up di web ERP.

import React, { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useRouter } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, CheckCircle2, KeyRound, PackageSearch, ShieldAlert, ShieldCheck, ShoppingCart, UserRoundCog, X } from "lucide-react";
import { API_BASE_URL } from "@/lib/api";
import { useAuthStore } from "@/lib/auth-store";
import { addFulfillmentNotif, FulfillmentWebNotif } from "@/lib/fulfillmentNotify";

const TOAST_MS = 9000;

export default function FulfillmentNotifier() {
  const router = useRouter();
  const qc = useQueryClient();
  const [toasts, setToasts] = useState<FulfillmentWebNotif[]>([]);
  const timers = useRef<Record<string, ReturnType<typeof setTimeout>>>({});

  const dismiss = (id: string) => {
    clearTimeout(timers.current[id]);
    delete timers.current[id];
    setToasts((t) => t.filter((x) => x.id !== id));
  };

  useEffect(() => {
    let ws: WebSocket | null = null;
    let stopped = false;
    let retry = 3;
    let reconnect: ReturnType<typeof setTimeout> | undefined;

    const handle = (raw: string) => {
      let d: any;
      try {
        d = JSON.parse(raw);
      } catch {
        return;
      }
      if (d?.type !== "fulfillment_web") return;
      // Pesanan baru dari Sales & perubahan data pelanggan hanya untuk Admin, bukan untuk akun Sales lain
      if ((d.event === "sales_order_new" || d.kind === "customer" || d.kind === "marketplace_order") && useAuthStore.getState().user?.roles?.some((r: any) => {
        const role = String(typeof r === "string" ? r : r?.name || "").toUpperCase();
        return role.includes("SALES") && !role.includes("ADMIN");
      })) return;
      const n: FulfillmentWebNotif = {
        id: `${d.event}|${d.sale_id}|${d.at}`,
        event: d.event,
        level: d.level || "info",
        sale_id: d.sale_id,
        invoice_no: d.invoice_no,
        title: d.title,
        body: d.body,
        at: d.at || new Date().toISOString(),
        href: d.href || "/sales/fulfillment",
      };
      addFulfillmentNotif(n);
      // Komponen yang sedang membuka nota ini (mis. modal Alur Penjualan) memuat ulang datanya
      window.dispatchEvent(new CustomEvent("ff-web-event", { detail: n }));
      setToasts((t) => [n, ...t.filter((x) => x.id !== n.id)].slice(0, 4));
      timers.current[n.id] = setTimeout(() => dismiss(n.id), TOAST_MS);
      if (n.event.startsWith("login_")) {
        ["login-activity", "login-sessions", "login-users-2fa"].forEach((k) => qc.invalidateQueries({ queryKey: [k] }));
      } else if (n.event.startsWith("approval_")) {
        ["approvals", "wa-status"].forEach((k) => qc.invalidateQueries({ queryKey: [k] }));
      } else {
        // Data di layar ikut segar tanpa perlu Refresh
        ["marketplace-orders", "customers", "documents", "sales-orders", "dashboard-alerts", "fulfillment-queue", "fulfillment-detail", "sale-detail-alur", "sales-invoices", "sales", "purchases", "purchase-detail-modal", "sales-returns", "purchase-returns", "sales-return-detail", "purchase-return-detail"].forEach((k) =>
          qc.invalidateQueries({ queryKey: [k] })
        );
      }
      // Tab tidak sedang dilihat → notifikasi browser (bila sudah diizinkan dari lonceng)
      if (typeof Notification !== "undefined" && Notification.permission === "granted" && document.hidden) {
        try {
          const bn = new Notification(n.title, { body: n.body, tag: n.sale_id });
          bn.onclick = () => {
            window.focus();
            router.push(n.href || "/sales/fulfillment");
          };
        } catch {
          /* browser menolak */
        }
      }
    };

    const connect = () => {
      if (stopped) return;
      const token = localStorage.getItem("token");
      if (!token) {
        reconnect = setTimeout(connect, 10000);
        return;
      }
      const url = `${API_BASE_URL.replace(/^http/, "ws")}/ws?client=web&token=${encodeURIComponent(token)}`;
      try {
        ws = new WebSocket(url);
      } catch {
        schedule();
        return;
      }
      ws.onopen = () => {
        retry = 3;
      };
      ws.onmessage = (e) => handle(typeof e.data === "string" ? e.data : "");
      ws.onclose = () => schedule();
    };
    const schedule = () => {
      if (stopped) return;
      clearTimeout(reconnect);
      reconnect = setTimeout(connect, retry * 1000);
      retry = Math.min(retry * 2, 30);
    };

    connect();
    return () => {
      stopped = true;
      clearTimeout(reconnect);
      if (ws) {
        ws.onclose = null;
        ws.close();
      }
      Object.values(timers.current).forEach(clearTimeout);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  if (toasts.length === 0) return null;

  // Dipasang langsung di <body>: header memakai backdrop-blur, sehingga "fixed" di dalamnya ikut posisi header, bukan layar
  return createPortal(
    <div className="fixed top-16 right-4 z-[100] flex flex-col gap-2 w-[360px] max-w-[calc(100vw-2rem)]">
      {toasts.map((t) => {
        const tone =
          t.level === "success"
            ? "border-emerald-300 bg-emerald-50"
            : t.level === "warning"
            ? "border-amber-300 bg-amber-50"
            : "border-sky-300 bg-white";
        const Icon = t.event.startsWith("approval_") ? KeyRound : t.event.startsWith("login_") ? (t.level === "warning" ? ShieldAlert : ShieldCheck) : t.level === "success" ? CheckCircle2 : t.event.startsWith("customer_") ? UserRoundCog : t.level === "warning" ? AlertTriangle : t.event === "sales_order_new" || t.event === "marketplace_order_new" ? ShoppingCart : PackageSearch;
        const iconColor = t.level === "success" ? "text-emerald-600" : t.level === "warning" ? "text-amber-600" : "text-sky-600";
        return (
          <div
            key={t.id}
            className={`rounded-xl border shadow-xl p-3 flex gap-2.5 cursor-pointer animate-in slide-in-from-right duration-200 ${tone}`}
            onClick={() => {
              dismiss(t.id);
              router.push(t.href || "/sales/fulfillment");
            }}
          >
            <Icon className={`w-5 h-5 shrink-0 mt-0.5 ${iconColor}`} />
            <div className="min-w-0 flex-1">
              <div className="text-sm font-semibold text-slate-800">{t.title}</div>
              <div className="text-xs text-slate-600 mt-0.5">{t.body}</div>
            </div>
            <button
              type="button"
              className="p-0.5 h-fit rounded hover:bg-black/5 text-slate-400 hover:text-slate-700"
              onClick={(e) => {
                e.stopPropagation();
                dismiss(t.id);
              }}
              title="Tutup"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        );
      })}
    </div>,
    document.body
  );
}
