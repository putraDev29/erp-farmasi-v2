"use client";

import React, { useEffect, useRef, useState } from "react";
import { X } from "lucide-react";
import { api } from "@/lib/api";

export const inputCls =
  "w-full px-3 py-2 rounded-lg border border-slate-200 text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500/30 focus:border-emerald-500 disabled:bg-slate-100 disabled:text-slate-500";

export const btn = {
  primary: "inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-emerald-600 text-white text-sm font-semibold hover:bg-emerald-700 disabled:opacity-50",
  ghost: "inline-flex items-center gap-1.5 px-3 py-2 rounded-lg border border-slate-200 text-slate-700 text-sm font-medium hover:bg-slate-50 disabled:opacity-50",
  danger: "inline-flex items-center gap-1.5 px-3 py-2 rounded-lg bg-rose-600 text-white text-sm font-semibold hover:bg-rose-700 disabled:opacity-50",
};

export const rp = (v: number | undefined | null) =>
  "Rp " + Math.round(Number(v || 0)).toLocaleString("id-ID");
export const num = (v: number | undefined | null, d = 0) =>
  Number(v || 0).toLocaleString("id-ID", { maximumFractionDigits: d });
export const dt = (v?: string | null, withTime = false) => {
  if (!v) return "-";
  const d = new Date(v);
  if (isNaN(d.getTime()) || d.getFullYear() < 1900) return "-";
  return d.toLocaleDateString("id-ID", { day: "2-digit", month: "2-digit", year: "numeric", ...(withTime ? { hour: "2-digit", minute: "2-digit" } : {}) });
};
export const today = () => new Date().toLocaleDateString("en-CA");
export const monthStart = () => today().slice(0, 8) + "01";
export const errMsg = (e: any) => e?.response?.data?.message || e?.message || "Terjadi kesalahan";

export const Field: React.FC<{ label: string; children: React.ReactNode; hint?: string; className?: string }> = ({ label, children, hint, className }) => (
  <label className={"block " + (className || "")}>
    <span className="block text-xs font-semibold text-slate-600 mb-1">{label}</span>
    {children}
    {hint && <span className="block text-[11px] text-slate-400 mt-1">{hint}</span>}
  </label>
);

export const Modal: React.FC<{ title: string; onClose: () => void; children: React.ReactNode; wide?: boolean }> = ({ title, onClose, children, wide }) => (
  <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4">
    <div className={"bg-white rounded-2xl shadow-2xl w-full max-h-[92vh] overflow-y-auto " + (wide ? "max-w-5xl" : "max-w-lg")}>
      <div className="sticky top-0 bg-white flex items-center justify-between px-5 py-3.5 border-b border-slate-100 z-10">
        <h3 className="font-bold text-slate-800">{title}</h3>
        <button onClick={onClose} className="p-1 rounded hover:bg-slate-100 text-slate-500">
          <X className="w-4 h-4" />
        </button>
      </div>
      <div className="p-5">{children}</div>
    </div>
  </div>
);

export const Page: React.FC<{ title: string; subtitle?: string; actions?: React.ReactNode; children: React.ReactNode }> = ({ title, subtitle, actions, children }) => (
  <div className="flex-1 min-h-0 h-full overflow-y-auto"><div className="p-4 md:p-6 space-y-4 w-full">
    <div className="flex flex-wrap items-end justify-between gap-3">
      <div>
        <h1 className="text-xl font-bold text-slate-800">{title}</h1>
        {subtitle && <p className="text-sm text-slate-500 mt-0.5">{subtitle}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
    {children}
  </div></div>
);

export const Card: React.FC<{ children: React.ReactNode; className?: string }> = ({ children, className }) => (
  <div className={"bg-white rounded-xl border border-slate-200 shadow-sm " + (className || "")}>{children}</div>
);

export const Stat: React.FC<{ label: string; value: React.ReactNode; tone?: "default" | "good" | "bad" | "warn" }> = ({ label, value, tone = "default" }) => {
  const c = { default: "text-slate-800", good: "text-emerald-700", bad: "text-rose-700", warn: "text-amber-700" }[tone];
  return (
    <Card className="px-4 py-3">
      <div className="text-xs text-slate-500">{label}</div>
      <div className={"text-lg font-bold mt-0.5 " + c}>{value}</div>
    </Card>
  );
};

export const Notice: React.FC<{ kind: "ok" | "err"; text: string; onClose: () => void }> = ({ kind, text, onClose }) => (
  <div className={"flex items-start justify-between gap-3 px-4 py-2.5 rounded-lg text-sm border " + (kind === "ok" ? "bg-emerald-50 border-emerald-200 text-emerald-800" : "bg-rose-50 border-rose-200 text-rose-800")}>
    <span>{text}</span>
    <button onClick={onClose}><X className="w-4 h-4" /></button>
  </div>
);

export const Table: React.FC<{ head: React.ReactNode[]; children: React.ReactNode; empty?: boolean; emptyText?: string; centerHead?: boolean; align?: ("left" | "center" | "right")[] }> = ({ head, children, empty, emptyText, centerHead, align }) => (
  <div className="overflow-x-auto">
    <table className="w-full text-sm">
      <thead className="bg-slate-50 text-slate-600 text-xs uppercase sticky top-0 z-[1]">
        <tr>{head.map((h, i) => <th key={i} className={"px-3 py-2.5 font-semibold whitespace-nowrap " + ({ left: "text-left", center: "text-center", right: "text-right" }[align?.[i] || (centerHead ? "center" : "left")])}>{h}</th>)}</tr>
      </thead>
      <tbody className="divide-y divide-slate-100">
        {empty ? (
          <tr><td colSpan={head.length} className="px-3 py-10 text-center text-slate-400">{emptyText || "Belum ada data"}</td></tr>
        ) : children}
      </tbody>
    </table>
  </div>
);

export interface ProductLite {
  id: string;
  code: string;
  name: string;
  selling_price: number;
  purchase_price?: number;
  base_unit_id: string;
  base_unit?: { id: string; name: string };
  drug_classification?: string;
}

/** Kotak cari obat dengan dropdown hasil */
export const ProductPicker: React.FC<{ onPick: (p: ProductLite) => void; placeholder?: string }> = ({ onPick, placeholder }) => {
  const [q, setQ] = useState("");
  const [list, setList] = useState<ProductLite[]>([]);
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (q.trim().length < 2) { setList([]); return; }
    const t = setTimeout(async () => {
      try {
        const res = await api.get(`/products?search=${encodeURIComponent(q)}&limit=20`);
        const d = res.data?.data;
        setList(Array.isArray(d) ? d : d?.items || []);
        setOpen(true);
      } catch { setList([]); }
    }, 250);
    return () => clearTimeout(t);
  }, [q]);
  useEffect(() => {
    const h = (e: MouseEvent) => { if (box.current && !box.current.contains(e.target as Node)) setOpen(false); };
    document.addEventListener("mousedown", h);
    return () => document.removeEventListener("mousedown", h);
  }, []);
  return (
    <div className="relative" ref={box}>
      <input className={inputCls} value={q} placeholder={placeholder || "Cari obat (min. 2 huruf)…"} onChange={(e) => setQ(e.target.value)} onFocus={() => list.length && setOpen(true)} />
      {open && list.length > 0 && (
        <div className="absolute z-30 mt-1 w-full max-h-72 overflow-y-auto bg-white border border-slate-200 rounded-lg shadow-xl">
          {list.map((p) => (
            <button key={p.id} type="button" className="w-full text-left px-3 py-2 hover:bg-emerald-50 text-sm border-b border-slate-50"
              onClick={() => { onPick(p); setQ(""); setList([]); setOpen(false); }}>
              <div className="font-medium text-slate-800">{p.name}</div>
              <div className="text-[11px] text-slate-500">{p.code} · {p.drug_classification || "-"} · {rp(p.selling_price)} / {p.base_unit?.name || "satuan"}</div>
            </button>
          ))}
        </div>
      )}
    </div>
  );
};

export function useWarehouses() {
  const [list, setList] = useState<{ id: string; code: string; name: string; branch_id: string }[]>([]);
  useEffect(() => {
    api.get("/warehouses").then((r) => setList(r.data?.data || [])).catch(() => setList([]));
  }, []);
  return list;
}

export function printHTML(title: string, body: string, css = "") {
  const w = window.open("", "_blank", "width=900,height=700");
  if (!w) return;
  w.document.write(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>${esc(title)}</title><style>
    body{font-family:Arial,Helvetica,sans-serif;font-size:12px;color:#111;margin:16px}
    table{border-collapse:collapse;width:100%} th,td{border:1px solid #444;padding:4px 6px;text-align:left}
    h2,h3{margin:4px 0} .c{text-align:center} .r{text-align:right} .nb td,.nb th{border:none}
    @media print{.noprint{display:none}} ${css}</style></head><body>
    <div class="noprint" style="margin-bottom:10px"><button onclick="window.print()">Cetak</button></div>${body}</body></html>`);
  w.document.close();
}

export const esc = (s: any) =>
  String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c] as string));
