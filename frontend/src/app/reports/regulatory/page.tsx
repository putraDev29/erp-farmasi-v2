"use client";

import React, { Suspense, useEffect, useMemo, useState } from "react";
import { useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, Download, FileSpreadsheet, FileText, Info, Loader2, RefreshCw } from "lucide-react";
import { api } from "@/lib/api";
import { useAuthStore } from "@/lib/auth-store";
import { downloadCSV } from "@/lib/reportExport";

type PeriodMode = "MONTH" | "QUARTER" | "CUSTOM";

interface ReportDef {
  kind: string;
  title: string;
  description: string;
  period: PeriodMode;
  for: ("PBF" | "APOTEK")[];
  portal?: string;
  classFilter?: boolean;
}

const REPORTS: ReportDef[] = [
  {
    kind: "ereport",
    title: "e-Report PBF (Triwulan)",
    description: "Laporan pengelolaan obat ke Kemenkes: stok awal, penerimaan, penyaluran per jenis sarana, stok akhir.",
    period: "QUARTER",
    for: ["PBF"],
    portal: "pbf.kemkes.go.id",
    classFilter: true,
  },
  {
    kind: "ewas_in",
    title: "e-WAS Pemasukan (Bulanan)",
    description: "Laporan pemasukan obat ke BPOM per transaksi & batch (stok awal, penerimaan, retur, koreksi).",
    period: "MONTH",
    for: ["PBF"],
    portal: "e-was.pom.go.id",
    classFilter: true,
  },
  {
    kind: "ewas_out",
    title: "e-WAS Penyaluran (Bulanan)",
    description: "Laporan penyaluran obat ke BPOM per transaksi & batch beserta sarana tujuan.",
    period: "MONTH",
    for: ["PBF"],
    portal: "e-was.pom.go.id",
    classFilter: true,
  },
  {
    kind: "npp",
    title: "Laporan NPP (Bulanan)",
    description: "Narkotika, psikotropika & prekursor: mutasi per item dan penyaluran per jenis sarana.",
    period: "MONTH",
    for: ["PBF"],
    classFilter: true,
  },
  {
    kind: "sipnap",
    title: "SIPNAP Narkotika & Psikotropika (Bulanan)",
    description: "Laporan pemakaian narkotika & psikotropika apotek: stok awal, pemasukan, pengeluaran resep, stok akhir.",
    period: "MONTH",
    for: ["APOTEK"],
    portal: "sipnap.kemkes.go.id",
    classFilter: true,
  },
  {
    kind: "oot",
    title: "Laporan OOT & Prekursor",
    description: "Mutasi obat-obat tertentu dan prekursor per item untuk pengawasan.",
    period: "MONTH",
    for: ["PBF", "APOTEK"],
    classFilter: true,
  },
  {
    kind: "per_golongan",
    title: "Rekap per Golongan Obat",
    description: "Jumlah item, stok awal, masuk, keluar, stok akhir dan nilai persediaan per golongan obat.",
    period: "MONTH",
    for: ["PBF", "APOTEK"],
  },
  {
    kind: "mutasi",
    title: "Mutasi Persediaan per Item",
    description: "Stok awal, pembelian, retur, penjualan, pemusnahan dan stok akhir setiap item.",
    period: "MONTH",
    for: ["PBF", "APOTEK"],
    classFilter: true,
  },
  {
    kind: "per_cabang",
    title: "Rekap per Cabang",
    description: "Penjualan, retur, pembelian, piutang, hutang dan nilai persediaan setiap cabang.",
    period: "MONTH",
    for: ["PBF", "APOTEK"],
  },
];

const CLASSES = [
  ["NARKOTIKA", "Narkotika"],
  ["PSIKOTROPIKA", "Psikotropika"],
  ["PREKURSOR", "Prekursor"],
  ["OOT", "OOT"],
  ["OBAT_KERAS", "Obat Keras"],
  ["OBAT_BEBAS_TERBATAS", "Bebas Terbatas"],
  ["OBAT_BEBAS", "Obat Bebas"],
  ["OBAT_KHUSUS_RS", "Khusus RS"],
  ["ALKES", "Alkes"],
] as const;

const DEFAULT_CLASSES: Record<string, string[]> = {
  sipnap: ["NARKOTIKA", "PSIKOTROPIKA"],
  npp: ["NARKOTIKA", "PSIKOTROPIKA", "PREKURSOR"],
  oot: ["OOT", "PREKURSOR"],
};

const MONTHS = ["Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"];

const pad = (n: number) => String(n).padStart(2, "0");
const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

function RegulatoryReports() {
  const params = useSearchParams();
  const { user } = useAuthStore();
  const businessType: "PBF" | "APOTEK" = user?.company?.business_type === "APOTEK" ? "APOTEK" : "PBF";

  const now = new Date();
  const [kind, setKind] = useState<string>(params.get("kind") || (businessType === "APOTEK" ? "sipnap" : "ereport"));
  const def = REPORTS.find((r) => r.kind === kind) || REPORTS[0];
  const [mode, setMode] = useState<PeriodMode>(def.period);
  const [year, setYear] = useState(now.getFullYear());
  const [month, setMonth] = useState(now.getMonth()); // 0-11
  const [quarter, setQuarter] = useState(Math.floor(now.getMonth() / 3) + 1);
  const [customStart, setCustomStart] = useState(ymd(new Date(now.getFullYear(), now.getMonth(), 1)));
  const [customEnd, setCustomEnd] = useState(ymd(now));
  const [classes, setClasses] = useState<string[]>(DEFAULT_CLASSES[kind] || []);
  const [includeIdle, setIncludeIdle] = useState(true);
  const [downloading, setDownloading] = useState(false);

  useEffect(() => {
    setMode(def.period);
    setClasses(DEFAULT_CLASSES[kind] || []);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [kind]);

  const [start, end] = useMemo(() => {
    if (mode === "MONTH") return [ymd(new Date(year, month, 1)), ymd(new Date(year, month + 1, 0))];
    if (mode === "QUARTER") {
      const m0 = (quarter - 1) * 3;
      return [ymd(new Date(year, m0, 1)), ymd(new Date(year, m0 + 3, 0))];
    }
    return [customStart, customEnd];
  }, [mode, year, month, quarter, customStart, customEnd]);

  const query = useMemo(() => {
    const q = new URLSearchParams({ kind, start_date: start, end_date: end });
    if (classes.length > 0) q.set("classification", classes.join(","));
    if (!includeIdle) q.set("include_idle", "false");
    return q.toString();
  }, [kind, start, end, classes, includeIdle]);

  const { data: report, isFetching, error, refetch } = useQuery({
    queryKey: ["regulatory-report", query],
    queryFn: async () => (await api.get(`/reports/regulatory?${query}`)).data?.data,
  });

  const mainReports = REPORTS.filter((r) => r.for.includes(businessType));
  const otherReports = REPORTS.filter((r) => !r.for.includes(businessType));

  const exportXlsx = async () => {
    setDownloading(true);
    try {
      const res = await api.get(`/reports/regulatory/xlsx?${query}`, { responseType: "blob" });
      const url = URL.createObjectURL(res.data);
      const a = document.createElement("a");
      a.href = url;
      a.download = `${kind}_${start}_${end}.xlsx`;
      a.click();
      URL.revokeObjectURL(url);
    } catch {
      alert("Gagal mengunduh file Excel");
    } finally {
      setDownloading(false);
    }
  };

  const exportCsv = () => {
    if (!report) return;
    downloadCSV(`${kind}_${start}_${end}`, report.headers, report.rows);
  };

  const toggleClass = (c: string) =>
    setClasses((prev) => (prev.includes(c) ? prev.filter((x) => x !== c) : [...prev, c]));

  const years = Array.from({ length: 6 }, (_, i) => now.getFullYear() - 4 + i);
  const selectCls = "h-8 px-2 rounded-lg border border-slate-200 text-xs bg-white focus:outline-none focus:border-emerald-500";

  const ReportCard = ({ r }: { r: ReportDef }) => (
    <button
      onClick={() => setKind(r.kind)}
      className={`text-left rounded-xl border px-3 py-2.5 transition ${
        r.kind === kind ? "border-emerald-500 bg-emerald-50 ring-1 ring-emerald-500" : "border-slate-200 bg-white hover:bg-slate-50"
      }`}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="font-semibold text-slate-800 text-xs">{r.title}</span>
        {r.portal && <span className="text-[9px] font-bold text-sky-700 bg-sky-50 border border-sky-200 rounded px-1 py-0.5 shrink-0">UPLOAD</span>}
      </div>
      <p className="text-[11px] text-slate-500 mt-0.5 leading-snug">{r.description}</p>
    </button>
  );

  return (
    <div className="p-4 sm:p-6 space-y-4 w-full">
      {/* Pilihan laporan */}
      <section className="space-y-2">
        <h2 className="text-xs font-bold text-slate-500 uppercase tracking-wider">
          Laporan {businessType === "APOTEK" ? "Apotek" : "PBF"}
        </h2>
        <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-2">
          {mainReports.map((r) => (
            <ReportCard key={r.kind} r={r} />
          ))}
        </div>
        {otherReports.length > 0 && (
          <details className="text-xs">
            <summary className="cursor-pointer text-slate-500 font-semibold py-1">
              Laporan {businessType === "APOTEK" ? "PBF" : "Apotek"} lainnya
            </summary>
            <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-2 mt-2">
              {otherReports.map((r) => (
                <ReportCard key={r.kind} r={r} />
              ))}
            </div>
          </details>
        )}
      </section>

      {/* Filter */}
      <section className="rounded-xl border border-slate-200 bg-white p-3 flex flex-wrap items-end gap-3 text-xs">
        <div>
          <span className="block text-[11px] font-semibold text-slate-600 mb-1">Periode</span>
          <div className="flex rounded-lg border border-slate-200 overflow-hidden">
            {(["MONTH", "QUARTER", "CUSTOM"] as PeriodMode[]).map((m) => (
              <button
                key={m}
                onClick={() => setMode(m)}
                className={`px-3 h-8 font-semibold ${mode === m ? "bg-emerald-600 text-white" : "bg-white text-slate-600 hover:bg-slate-50"}`}
              >
                {m === "MONTH" ? "Bulanan" : m === "QUARTER" ? "Triwulan" : "Rentang"}
              </button>
            ))}
          </div>
        </div>
        {mode === "MONTH" && (
          <select className={selectCls} value={month} onChange={(e) => setMonth(Number(e.target.value))}>
            {MONTHS.map((m, i) => (
              <option key={m} value={i}>
                {m}
              </option>
            ))}
          </select>
        )}
        {mode === "QUARTER" && (
          <select className={selectCls} value={quarter} onChange={(e) => setQuarter(Number(e.target.value))}>
            <option value={1}>Triwulan I (Jan–Mar)</option>
            <option value={2}>Triwulan II (Apr–Jun)</option>
            <option value={3}>Triwulan III (Jul–Sep)</option>
            <option value={4}>Triwulan IV (Okt–Des)</option>
          </select>
        )}
        {mode !== "CUSTOM" && (
          <select className={selectCls} value={year} onChange={(e) => setYear(Number(e.target.value))}>
            {years.map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </select>
        )}
        {mode === "CUSTOM" && (
          <div className="flex items-center gap-1.5">
            <input type="date" className={selectCls} value={customStart} onChange={(e) => setCustomStart(e.target.value)} />
            <span className="text-slate-400">s/d</span>
            <input type="date" className={selectCls} value={customEnd} onChange={(e) => setCustomEnd(e.target.value)} />
          </div>
        )}

        {def.classFilter && (
          <div className="flex-1 min-w-[260px]">
            <span className="block text-[11px] font-semibold text-slate-600 mb-1">
              Golongan obat {classes.length === 0 && <span className="font-normal text-slate-400">(semua obat)</span>}
            </span>
            <div className="flex flex-wrap gap-1">
              {CLASSES.map(([k, label]) => (
                <button
                  key={k}
                  onClick={() => toggleClass(k)}
                  className={`px-2 h-7 rounded-full border text-[11px] font-semibold ${
                    classes.includes(k) ? "bg-emerald-600 border-emerald-600 text-white" : "bg-white border-slate-200 text-slate-600 hover:bg-slate-50"
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>
          </div>
        )}

        {kind !== "ewas_in" && kind !== "ewas_out" && kind !== "per_cabang" && (
          <label className="flex items-center gap-1.5 h-8 text-slate-600">
            <input type="checkbox" checked={includeIdle} onChange={(e) => setIncludeIdle(e.target.checked)} />
            Tampilkan item tanpa mutasi
          </label>
        )}

        <div className="flex items-center gap-2 ml-auto">
          <button onClick={() => refetch()} className="h-8 px-3 rounded-lg border border-slate-200 bg-white hover:bg-slate-50 flex items-center gap-1.5 font-semibold text-slate-600">
            <RefreshCw className={`w-3.5 h-3.5 ${isFetching ? "animate-spin" : ""}`} /> Muat
          </button>
          <button onClick={exportCsv} disabled={!report} className="h-8 px-3 rounded-lg border border-slate-200 bg-white hover:bg-slate-50 flex items-center gap-1.5 font-semibold text-slate-600 disabled:opacity-50">
            <FileText className="w-3.5 h-3.5" /> CSV
          </button>
          <button onClick={exportXlsx} disabled={!report || downloading} className="h-8 px-3 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white flex items-center gap-1.5 font-semibold disabled:opacity-60">
            {downloading ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <FileSpreadsheet className="w-3.5 h-3.5" />} Excel (.xlsx)
          </button>
        </div>
      </section>

      {/* Hasil */}
      <section className="rounded-xl border border-slate-200 bg-white">
        <div className="px-4 py-3 border-b border-slate-100 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="font-bold text-slate-800">{report?.title || def.title}</h3>
            <p className="text-[11px] text-slate-500">
              {report?.unit} {report?.branches && <>• Cabang: {report.branches}</>} • Periode {report?.period || `${start} s/d ${end}`}
            </p>
          </div>
          {def.portal && (
            <span className="flex items-center gap-1 text-[11px] text-sky-700 bg-sky-50 border border-sky-200 rounded-lg px-2 py-1">
              <Download className="w-3.5 h-3.5" /> Unduh Excel lalu upload / salin ke templat di <b>{def.portal}</b>
            </span>
          )}
        </div>

        {report?.notes?.length > 0 && (
          <ul className="mx-4 mt-3 p-3 rounded-lg bg-amber-50 border border-amber-200 text-[11px] text-amber-900 space-y-1">
            {report.notes.map((n: string, i: number) => (
              <li key={i} className="flex gap-1.5">
                {i === 0 && n.includes("NIHIL") ? <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-px" /> : <Info className="w-3.5 h-3.5 shrink-0 mt-px" />}
                <span>{n}</span>
              </li>
            ))}
          </ul>
        )}

        <div className="overflow-auto max-h-[60vh] mt-3">
          {error ? (
            <p className="p-6 text-center text-rose-600 text-sm">{(error as any)?.response?.data?.message || "Gagal memuat laporan"}</p>
          ) : isFetching && !report ? (
            <p className="p-6 text-center text-slate-400 text-sm flex items-center justify-center gap-2">
              <Loader2 className="w-4 h-4 animate-spin" /> Memuat laporan...
            </p>
          ) : (
            <table className="w-full text-[11px] whitespace-nowrap">
              <thead className="bg-slate-50 text-slate-600 sticky top-0">
                <tr>
                  {(report?.headers || []).map((h: string) => (
                    <th key={h} className="text-left font-semibold px-2.5 py-2 border-b border-slate-200">
                      {h}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {(report?.rows || []).length === 0 ? (
                  <tr>
                    <td colSpan={report?.headers?.length || 1} className="py-10 text-center text-slate-400">
                      Tidak ada data pada periode ini.
                    </td>
                  </tr>
                ) : (
                  report.rows.map((row: any[], i: number) => (
                    <tr key={i} className={`border-b border-slate-100 hover:bg-slate-50 ${row[0] === "TOTAL" || row[1] === "TOTAL" ? "font-bold bg-slate-50" : ""}`}>
                      {row.map((v, j) => (
                        <td key={j} className={`px-2.5 py-1.5 ${typeof v === "number" ? "text-right tabular-nums" : ""} ${typeof v === "number" && v < 0 ? "text-rose-600" : ""}`}>
                          {typeof v === "number" ? v.toLocaleString("id-ID", { maximumFractionDigits: 2 }) : v}
                        </td>
                      ))}
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          )}
        </div>
        <p className="px-4 py-2 text-[11px] text-slate-400 border-t border-slate-100">{report?.rows?.length || 0} baris</p>
      </section>
    </div>
  );
}

export default function RegulatoryReportsPage() {
  return (
    <Suspense fallback={null}>
      <RegulatoryReports />
    </Suspense>
  );
}
