"use client";

import React, { useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { AlertTriangle, FileSpreadsheet, FileText, Info, Loader2, Printer, Search } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { downloadCSV, downloadExcel } from "@/lib/reportExport";
import { useUnitProfile } from "@/lib/unitProfile";
import { usePersistedState } from "@/lib/navigation";

// Daftar laporan, filter, dan hitungannya ada di server (backend/handlers/report_menu_catalog.go).
interface Report {
  id: string;
  tab: string;
  title: string;
  description: string;
  href?: string;
  filters: string[];
  range: "" | "quarter" | "year";
  subs: { name: string; chart: boolean }[];
}

type Cell = string | number | null;

interface ReportData {
  headers: string[];
  kinds: ("text" | "number")[];
  rows: Cell[][];
  totals: Cell[] | null;
  note: string;
  start_date: string;
  end_date: string;
  company: string;
  branches: string;
}

type Filters = Record<string, string>;

const MAX_PREVIEW = 500;
const pad = (n: number) => String(n).padStart(2, "0");
const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
const dmy = (s: string) => s.split("-").reverse().join("/");
const fmt = (v: Cell) => (v === null || v === undefined ? "-" : typeof v === "number" ? v.toLocaleString("id-ID", { maximumFractionDigits: 2 }) : v);
const inputCls = "w-full h-7 px-2 text-xs bg-white border border-slate-300 rounded text-slate-800 focus:outline-none focus:border-emerald-500";

const TEXT_FILTERS: [string, string, string][] = [
  ["supplier", "Supplier", "Nama atau kode"],
  ["customer", "Pelanggan", "Nama atau kode"],
  ["rep", "Sales", "Nama atau kode"],
  ["item", "Item", "Nama, kode, atau barcode"],
  ["category", "Kategori", "Nama kategori"],
];

function initialFilters(r: Report): Filters {
  const now = new Date();
  const start = r.range === "year" ? new Date(now.getFullYear(), 0, 1) : r.range === "quarter" ? new Date(now.getFullYear(), now.getMonth() - 2, 1) : new Date(now.getFullYear(), now.getMonth(), 1);
  return { start_date: ymd(start), end_date: ymd(now) };
}

const errorText = (e: unknown) => (e as { response?: { data?: { message?: string } } })?.response?.data?.message || "Laporan gagal dimuat. Coba lagi.";

export default function MenuLaporanPage() {
  const router = useRouter();
  const unit = useUnitProfile();
  const [lastId, setLastId] = usePersistedState("reports:menu:id", "");
  const [report, setReport] = useState<Report | null>(null);
  const [linkTab, setLinkTab] = useState("");
  const [sub, setSub] = useState(0);
  const [form, setForm] = useState<Filters>({});
  const [applied, setApplied] = useState<Filters>({});

  const menu = useQuery({
    queryKey: ["report-menu", unit.company?.id],
    queryFn: async () => (await api.get("/reports/menu")).data.data as { tabs: string[]; reports: Report[] },
  });
  const tabs = useMemo(() => (menu.data?.tabs || []).filter((t) => menu.data!.reports.some((r) => r.tab === t)), [menu.data]);

  const { data: warehouses = [] } = useQuery({
    queryKey: ["warehouses-report-filter", unit.company?.id],
    queryFn: async () => ((await api.get("/warehouses")).data?.data || []) as { id: string; name: string }[],
    enabled: !!report?.filters.includes("warehouse"),
  });

  const result = useQuery({
    queryKey: ["report-data", unit.company?.id, report?.id, sub, applied],
    queryFn: async () => (await api.get(`/reports/menu/${report!.id}`, { params: { ...applied, sub } })).data.data as ReportData,
    enabled: !!report,
    retry: false,
  });
  const data = result.data;

  // Laporan yang tampil: pilihan terakhir, atau laporan pertama yang berisi daftar
  const reports = menu.data?.reports;
  const wanted = reports?.find((r) => r.id === lastId && !r.href) || tabs.flatMap((t) => reports!.filter((r) => r.tab === t)).find((r) => !r.href) || null;
  useEffect(() => {
    if (!wanted || wanted.id === report?.id) return;
    const f = initialFilters(wanted);
    setReport(wanted);
    setSub(0);
    setForm(f);
    setApplied(f);
  }, [wanted, report?.id]);

  // Tab aktif mengikuti laporan yang tampil; pindah tab membuka laporan pertama di tab itu
  const activeTab = wanted?.tab || tabs[0];
  const openTab = (t: string) => {
    const first = reports!.find((r) => r.tab === t && !r.href);
    if (first) setLastId(first.id);
    setLinkTab(first ? "" : t);
  };
  const shownTab = linkTab || activeTab;

  const choose = (id: string) => {
    const r = reports?.find((x) => x.id === id);
    if (r?.href) router.push(r.href);
    else if (r) {
      setLastId(r.id);
      setLinkTab("");
    }
  };

  const set = (key: string, value: string) => setForm((p) => ({ ...p, [key]: value }));
  const has = (f: string) => !!report?.filters.includes(f);
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const next = Object.fromEntries(Object.entries(form).filter(([, v]) => v.trim() !== ""));
    if (JSON.stringify(next) === JSON.stringify(applied)) result.refetch();
    else setApplied(next);
  };

  const active = report?.subs[sub];
  const period = !data || !report ? "" : has("date") ? `Periode ${dmy(data.start_date)} s/d ${dmy(data.end_date)}` : has("asof") ? `Per tanggal ${dmy(data.end_date)}` : `Dicetak ${dmy(ymd(new Date()))}`;

  const exportRows = (): (string | number)[][] => {
    const rows = data!.rows.map((r) => r.map((v) => v ?? ""));
    if (data!.totals) rows.push(data!.totals.map((v, i) => v ?? (i === 0 ? "TOTAL" : "")));
    return rows;
  };
  const fileName = () => `${active!.name} ${has("date") ? `${data!.start_date} sd ${data!.end_date}` : data!.end_date}`.replace(/[^A-Za-z0-9-]+/g, "_");

  const print = () => {
    const esc = (v: unknown) => String(v ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
    const d = data!;
    const line = (cells: Cell[], tag: string, blank = false) =>
      cells.map((v, i) => `<${tag} class="${d.kinds[i]}">${v === null && blank ? (i === 0 ? "TOTAL" : "") : esc(fmt(v))}</${tag}>`).join("");
    const w = window.open("", "_blank");
    if (!w) return alert("Jendela cetak diblokir browser. Izinkan pop-up untuk halaman ini lalu coba lagi.");
    w.document.write(`<!doctype html><html><head><meta charset="utf-8"><title>${esc(active!.name)}</title><style>
      @page{size:A4 ${d.headers.length > 7 ? "landscape" : "portrait"};margin:10mm}
      body{font:10px Arial,sans-serif;color:#000;margin:0}h1{font-size:14px;margin:0}h2{font-size:12px;margin:8px 0 2px}p{margin:1px 0}
      table{width:100%;border-collapse:collapse;margin-top:8px}th,td{border:1px solid #888;padding:2px 4px;text-align:left;vertical-align:top}
      th{background:#eee}.number{text-align:right;white-space:nowrap}thead{display:table-header-group}tr{break-inside:avoid}.total td{font-weight:bold;background:#f5f5f5}
    </style></head><body><h1>${esc(unit.name || d.company)}</h1><p>${esc(unit.address || "")}</p><h2>${esc(active!.name)}</h2><p>${esc(period)} | Cabang: ${esc(d.branches)}</p>
      <table><thead><tr><th>No</th>${line(d.headers, "th")}</tr></thead><tbody>
      ${d.rows.map((r, i) => `<tr><td>${i + 1}</td>${line(r, "td")}</tr>`).join("")}
      ${d.totals ? `<tr class="total"><td></td>${line(d.totals, "td", true)}</tr>` : ""}</tbody></table>
      ${d.note ? `<p style="margin-top:6px">${esc(d.note)}</p>` : ""}</body></html>`);
    w.document.close();
    w.focus();
    w.print();
  };

  const ready = !!data && !result.isFetching && data.rows.length > 0;
  const btn = "h-7 px-2.5 rounded font-semibold flex items-center gap-1.5 whitespace-nowrap disabled:opacity-40 disabled:cursor-not-allowed";
  const select = "h-7 px-2 text-xs bg-white border border-slate-300 rounded text-slate-800 focus:outline-none focus:border-emerald-500";
  return (
    <div className="flex flex-col h-full min-h-0 bg-white text-slate-800 text-xs overflow-y-auto p-2 gap-1.5">
      {tabs.length > 0 && (
        <div className="shrink-0 flex overflow-x-auto overflow-y-hidden border-b border-slate-300">
          {tabs.map((t) => (
            <button key={t} type="button" onClick={() => openTab(t)} className={`px-2.5 py-1 whitespace-nowrap border-b-2 ${shownTab === t ? "border-emerald-600 text-emerald-700 font-bold" : "border-transparent text-slate-600 font-medium hover:text-slate-900"}`}>
              {t}
            </button>
          ))}
        </div>
      )}

      {/* Pilih laporan di tab yang aktif */}
      <div className="flex flex-wrap items-center gap-2">
        <select aria-label="Pilih laporan" value={linkTab ? "" : report?.id || ""} onChange={(e) => choose(e.target.value)} className={`${select} font-semibold min-w-[240px] max-w-full`}>
          {(linkTab || !report) && <option value="">{menu.isLoading ? "Memuat daftar laporan..." : "Pilih laporan"}</option>}
          {reports?.filter((r) => r.tab === shownTab).map((r) => <option key={r.id} value={r.id}>{r.title}{r.href ? " ↗" : ""}</option>)}
        </select>
        {!linkTab && report && report.subs.length > 1 && (
          <select aria-label="Jenis laporan" value={sub} onChange={(e) => setSub(Number(e.target.value))} className={`${select} min-w-[200px] max-w-full`}>
            {report.subs.map((x, i) => <option key={x.name} value={i}>{x.name}</option>)}
          </select>
        )}
        <div className="ml-auto flex items-center gap-1.5">
          <button disabled={!ready || !!linkTab} onClick={print} className={`${btn} border border-slate-300 hover:bg-slate-50`}><Printer className="w-3.5 h-3.5" /> Cetak</button>
          <button disabled={!ready || !!linkTab} onClick={() => downloadExcel(fileName(), active!.name.replace(/[\\/?*[\]:]/g, " ").slice(0, 30), data!.headers, exportRows())} className={`${btn} border border-slate-300 hover:bg-slate-50`}><FileSpreadsheet className="w-3.5 h-3.5 text-emerald-600" /> Excel</button>
          <button disabled={!ready || !!linkTab} onClick={() => downloadCSV(fileName(), data!.headers, exportRows())} className={`${btn} border border-slate-300 hover:bg-slate-50`}><FileText className="w-3.5 h-3.5 text-sky-600" /> CSV</button>
        </div>
      </div>
      {menu.isError && <p className="text-rose-600">{errorText(menu.error)}</p>}
      {menu.data && !tabs.length && <p className="text-slate-500">Belum ada laporan yang boleh Anda buka. Minta Admin mengaturnya di Kelompok Akses User.</p>}

      {!linkTab && (
        <>
      {/* Filter satu baris */}
      {report && report.filters.length > 0 && (
        <form onSubmit={submit} className="border border-slate-200 bg-slate-50/60 rounded px-2 py-1 flex flex-wrap items-end gap-2">
          {has("date") && <Field label="Dari"><input type="date" required className={inputCls} value={form.start_date || ""} onChange={(e) => set("start_date", e.target.value)} /></Field>}
          {has("date") && <Field label="Sampai"><input type="date" required className={inputCls} value={form.end_date || ""} onChange={(e) => set("end_date", e.target.value)} /></Field>}
          {has("asof") && <Field label="Per tanggal"><input type="date" required className={inputCls} value={form.end_date || ""} onChange={(e) => set("end_date", e.target.value)} /></Field>}
          {has("warehouse") && (
            <Field label="Gudang">
              <select className={inputCls} value={form.warehouse_id || ""} onChange={(e) => set("warehouse_id", e.target.value)}>
                <option value="">Semua gudang</option>
                {warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
              </select>
            </Field>
          )}
          {TEXT_FILTERS.filter(([k]) => has(k)).map(([k, label, hint]) => (
            <Field key={k} label={label}><input className={inputCls} placeholder={hint} value={form[k] || ""} onChange={(e) => set(k, e.target.value)} /></Field>
          ))}
          {has("doc") && <Field label="Dari nomor"><input className={inputCls} value={form.from_no || ""} onChange={(e) => set("from_no", e.target.value)} /></Field>}
          {has("doc") && <Field label="Sampai nomor"><input className={inputCls} value={form.to_no || ""} onChange={(e) => set("to_no", e.target.value)} /></Field>}
          {has("taxed") && <Check label="Hanya kena PPN" checked={form.taxed === "1"} onChange={(v) => set("taxed", v ? "1" : "")} />}
          {has("in_stock") && <Check label="Hanya ada stok" checked={form.in_stock === "1"} onChange={(v) => set("in_stock", v ? "1" : "")} />}
          <button type="submit" className={`${btn} bg-emerald-600 hover:bg-emerald-700 text-white`}><Search className="w-3.5 h-3.5" /> Tampilkan</button>
        </form>
      )}

      {data && (
        <p className="flex items-center gap-1.5 text-[11px] text-slate-500 min-w-0">
          <span className="whitespace-nowrap">{period} · Cabang {data.branches} · {data.rows.length.toLocaleString("id-ID")} baris</span>
          {data.note && <span className="flex items-center gap-1 min-w-0 cursor-help" title={data.note}><Info className="w-3.5 h-3.5 shrink-0" /><span className="truncate">{data.note}</span></span>}
        </p>
      )}

      {result.isFetching && <p className="flex items-center gap-2 text-slate-500"><Loader2 className="w-4 h-4 animate-spin" /> Menghitung laporan...</p>}
      {result.isError && !result.isFetching && <p className="flex items-center gap-2 text-rose-600"><AlertTriangle className="w-4 h-4" /> {errorText(result.error)}</p>}

      {data && !result.isFetching && !data.rows.length && <p className="py-10 text-center text-slate-500 border border-slate-200 rounded">Tidak ada data pada filter ini.</p>}
      {ready && active?.chart && <Bars data={data} />}
      {ready && (
        <div className="border border-slate-300 rounded overflow-auto min-h-[14rem] flex-1">
          <table className="w-full text-[11px] border-collapse whitespace-nowrap">
            <thead className="bg-slate-50 sticky top-0 shadow-sm">
              <tr>
                <th className="py-2 px-3 w-10 text-center">No</th>
                {data.headers.map((h, i) => <th key={i} className={`py-2 px-3 ${data.kinds[i] === "number" ? "text-right" : "text-left"}`}>{h}</th>)}
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200">
              {data.rows.slice(0, MAX_PREVIEW).map((row, r) => (
                <tr key={r} className="hover:bg-slate-50">
                  <td className="py-1.5 px-3 text-center text-slate-500">{r + 1}</td>
                  {row.map((v, i) => <td key={i} className={`py-1.5 px-3 ${data.kinds[i] === "number" ? "text-right tabular-nums" : "max-w-xs truncate"}`} title={data.kinds[i] === "text" ? String(v ?? "") : undefined}>{fmt(v)}</td>)}
                </tr>
              ))}
            </tbody>
            {data.totals && (
              <tfoot className="bg-slate-100 font-bold sticky bottom-0">
                <tr>
                  <td />
                  {data.totals.map((v, i) => <td key={i} className={`py-2 px-3 ${v === null ? "text-left" : "text-right tabular-nums"}`}>{v === null ? (i === 0 ? "TOTAL" : "") : fmt(v)}</td>)}
                </tr>
              </tfoot>
            )}
          </table>
        </div>
      )}
      {ready && data.rows.length > MAX_PREVIEW && <p className="text-[11px] text-slate-500">Layar menampilkan {MAX_PREVIEW} baris pertama. Total, cetak, Excel, dan CSV memuat semua {data.rows.length.toLocaleString("id-ID")} baris.</p>}
        </>
      )}
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return <label className="block w-36"><span className="block text-[11px] text-slate-600 mb-0.5">{label}</span>{children}</label>;
}

function Check({ label, checked, onChange }: { label: string; checked: boolean; onChange: (v: boolean) => void }) {
  return <label className="flex items-center gap-1.5 h-7 cursor-pointer"><input type="checkbox" className="w-4 h-4 accent-emerald-600" checked={checked} onChange={(e) => onChange(e.target.checked)} /> {label}</label>;
}

// Grafik batang satu seri: kolom pertama = label, kolom terakhir = nilai.
function Bars({ data }: { data: ReportData }) {
  const last = data.headers.length - 1;
  const max = Math.max(...data.rows.map((r) => Number(r[last]) || 0), 1);
  return (
    <div className="border border-slate-300 rounded p-2 shrink-0">
      <p className="font-semibold mb-2">{data.headers[last]}</p>
      <div className="grid grid-cols-[minmax(5rem,auto)_1fr] gap-x-3 gap-y-0.5 items-center max-h-44 overflow-y-auto">
        {data.rows.map((r, i) => (
          <React.Fragment key={i}>
            <span className="text-right text-slate-600 max-w-[16rem] truncate" title={String(r[0])}>{r[0]}</span>
            <div className="flex items-center gap-2 h-5 border-l border-slate-300">
              <div className="h-3.5 bg-emerald-600 rounded-r shrink-0" style={{ width: `${Math.max((Number(r[last]) || 0) / max, 0) * 80}%` }} />
              <span className="text-slate-700 tabular-nums">{fmt(r[last])}</span>
            </div>
          </React.Fragment>
        ))}
      </div>
    </div>
  );
}
