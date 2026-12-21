"use client";

import { usePersistedState } from "@/lib/navigation";
import React, { useMemo, useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import {
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  Search,
  RotateCcw,
  FileSpreadsheet,
  FileCode2,
  FileDown,
  AlertTriangle,
} from "lucide-react";
import { api, formatCurrency } from "@/lib/api";
import { CORETAX_STATUS, type CoretaxStatus } from "@/components/purchasing/coretaxStatus";
import { TaxInputTabs } from "@/components/purchasing/TaxInputTabs";
import { SupplierDetailModal } from "@/components/purchasing/SupplierDetailModal";
import { buildXlsx, downloadBlob } from "@/lib/xlsxExport";
import { useAuthStore } from "@/lib/auth-store";
import {
  purchaseToMasukan,
  masukanXml,
  masukanTableRows,
  MASUKAN_TABLE_COLUMNS,
  MASUKAN_NUMERIC_COLUMNS,
  buildCsv,
  toNpwp16,
  isValidNpwp16,
  type MasukanDoc,
} from "@/lib/coretax";

type TaxFilter = "all" | "true" | "false";

const firstOfMonth = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-01`;
};
const today = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
};
const num = (v: any) => Number(v) || 0;
const fmtDate = (d: string) => (d ? d.split("-").reverse().join("/") : "-");
/** HPP pembelian = DPP + ongkos kirim (PPN Masukan tidak masuk HPP karena dapat dikreditkan). Hanya tampilan, tidak ikut export Coretax. */
const hppOf = (p: any) => Math.max(0, num(p.subtotal) - num(p.discount)) + num(p.shipping_fee);
/**
 * Rincian barang per faktur (hanya tampilan; format Coretax Pajak Masukan tidak memuat rincian barang).
 * Potongan nota, PPN dan ongkir dibagi proporsional ke tiap barang.
 */
function purchaseLines(p: any) {
  const items: any[] = (p.items || []).filter((it: any) => num(it.qty) > 0);
  const net = items.map((it) => Math.max(0, num(it.qty) * num(it.unit_price) - num(it.discount)));
  const sumNet = net.reduce((a, b) => a + b, 0);
  const notaDisc = Math.min(num(p.discount), sumNet);
  const dppTotal = Math.max(0, sumNet - notaDisc);
  return items.map((it, i) => {
    const ratio = sumNet > 0 ? net[i] / sumNet : 0;
    const notaShare = notaDisc * ratio;
    const dpp = net[i] - notaShare;
    const ppn = dppTotal > 0 ? (dpp / dppTotal) * num(p.tax_amount) : 0;
    const hpp = dpp + num(p.shipping_fee) * ratio;
    return {
      key: it.id || i,
      code: it.product?.code || "-",
      name: it.product?.name || "-",
      unit: it.unit?.name || it.product?.base_unit?.name || "",
      qty: num(it.qty),
      price: num(it.unit_price),
      itemDisc: num(it.discount),
      itemPct: num(it.qty) * num(it.unit_price) > 0 ? (num(it.discount) / (num(it.qty) * num(it.unit_price))) * 100 : 0,
      notaShare,
      dpp,
      ppn,
      hpp,
      hppUnit: num(it.qty) > 0 ? hpp / num(it.qty) : 0,
      batch: it.batch_number || "",
      ed: it.expired_date ? String(it.expired_date).substring(0, 10) : "",
    };
  });
}

const MONTHS = ["", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];

/** Faktur Pajak Masukan: daftar & export sesuai format impor Coretax (InputSpecialDocBulk). */
export default function PurchaseTaxInvoicesPage() {
  const user = useAuthStore((s) => s.user);

  const [search, setSearch] = useState("");
  const [startDate, setStartDate] = useState(firstOfMonth);
  const [endDate, setEndDate] = useState(today);
  const [taxFilter, setTaxFilter] = useState<TaxFilter>("all");
  const [ppnOnly, setPpnOnly] = useState(true);
  const initial = { search: "", startDate: firstOfMonth(), endDate: today(), taxFilter: "all" as TaxFilter, ppnOnly: true };
  const [applied, setApplied] = usePersistedState("purchasing/tax-invoices:applied", initial);
  const [page, setPage] = usePersistedState("purchasing/tax-invoices:page", 1);
  const [supplier, setSupplier] = useState<any>(null);
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  // Opsi format Coretax (diingat di browser)
  const [trxType, setTrxType] = usePersistedState("coretax:masukan:trxType", "01");
  const [trxCode, setTrxCode] = usePersistedState("coretax:masukan:trxCode", "01");
  const [trxDocument, setTrxDocument] = usePersistedState("coretax:masukan:trxDocument", "1");
  const pageSize = 50;

  const { data: companies = [] } = useQuery({
    queryKey: ["companies"],
    queryFn: async () => (await api.get("/companies")).data?.data || [],
  });
  const company = (companies as any[]).find((c) => c.id === user?.company_id) || (companies as any[])[0];
  const companyNpwp = company?.tax_number || "";

  const { data: rows = [], isLoading, isFetching } = useQuery({
    queryKey: ["purchase-tax-invoices", applied],
    queryFn: async () => {
      // Hanya faktur yang barangnya sudah diterima & diverifikasi (PPN Masukan yang sah)
      const params = new URLSearchParams({ sort_by: "date", sort_dir: "asc", is_verified: "true" });
      if (applied.search) params.append("search", applied.search);
      if (applied.startDate) params.append("start_date", applied.startDate);
      if (applied.endDate) params.append("end_date", applied.endDate);
      if (applied.taxFilter !== "all") params.append("has_tax_invoice", applied.taxFilter);
      const list: any[] = (await api.get(`/purchases?${params.toString()}`)).data?.data || [];
      return applied.ppnOnly ? list.filter((p) => num(p.tax_amount) > 0) : list;
    },
  });

  // Hasil cek dengan data impor Coretax
  const { data: coretax } = useQuery<Record<string, { status: CoretaxStatus; reviewed: boolean; issues: string[]; year: number; month: number }>>({
    queryKey: ["coretax-status", applied.startDate, applied.endDate],
    queryFn: async () => (await api.get("/purchases/coretax/status", { params: { start_date: applied.startDate, end_date: applied.endDate } })).data?.data || {},
    enabled: !!applied.startDate && !!applied.endDate,
  });

  const docs: (MasukanDoc & { purchase: any })[] = useMemo(
    () => (rows as any[]).map((p) => ({ ...purchaseToMasukan(p, { trxType, trxCode, trxDocument }), purchase: p })),
    [rows, trxType, trxCode, trxDocument]
  );

  const apply = (e?: React.FormEvent) => {
    e?.preventDefault();
    setApplied({ search: search.trim(), startDate, endDate, taxFilter, ppnOnly });
    setPage(1);
  };
  const reset = () => {
    setSearch("");
    setStartDate(firstOfMonth());
    setEndDate(today());
    setTaxFilter("all");
    setPpnOnly(true);
    setApplied(initial);
    setPage(1);
  };

  const totals = useMemo(
    () => ({
      taxBase: docs.reduce((a, d) => a + d.TotalTaxBase, 0),
      vat: docs.reduce((a, d) => a + d.TotalVAT, 0),
      hpp: docs.reduce((a, d) => a + hppOf(d.purchase), 0),
      stlg: docs.reduce((a, d) => a + d.TotalSTLG, 0),
      warn: docs.filter((d) => d.warnings.length > 0).length,
      withTaxNo: docs.filter((d) => (d.purchase.tax_invoice_no || "").trim() !== "").length,
    }),
    [docs]
  );

  // DPP pembelian ber-PPN: faktur pajaknya sudah terbit (No. Faktur Pajak sudah diinput) atau belum
  const dpp = useMemo(() => {
    const empty = () => ({ count: 0, base: 0, vat: 0 });
    const sum = { issued: empty(), pending: empty(), total: empty() };
    docs
      .filter((d) => num(d.purchase.tax_amount) > 0)
      .forEach((d) => {
        const issued = (d.purchase.tax_invoice_no || "").trim() !== "";
        [issued ? sum.issued : sum.pending, sum.total].forEach((t) => {
          t.count += 1;
          t.base += d.TotalTaxBase;
          t.vat += d.TotalVAT;
        });
      });
    return sum;
  }, [docs]);

  const totalPages = Math.max(1, Math.ceil(docs.length / pageSize));
  const pageRows = useMemo(() => docs.slice((page - 1) * pageSize, page * pageSize), [docs, page]);

  // ===== Export (format Coretax) =====
  const fileStamp = `${applied.startDate || "awal"}_sd_${applied.endDate || "akhir"}`;
  const confirmExport = () => {
    if (docs.length === 0) {
      alert("Tidak ada data untuk diexport.");
      return false;
    }
    if (!isValidNpwp16(toNpwp16(companyNpwp))) {
      alert("NPWP perusahaan belum diisi / tidak valid. Lengkapi di Pengaturan > Perusahaan sebelum export ke Coretax.");
      return false;
    }
    if (totals.warn > 0) {
      return confirm(
        `${totals.warn} dokumen memiliki peringatan (mis. NPWP supplier kosong / No. Faktur Pajak belum diinput). Coretax bisa menolak baris tersebut.\nTetap export?`
      );
    }
    return true;
  };
  const exportXml = () => {
    if (!confirmExport()) return;
    const xml = masukanXml(docs, companyNpwp);
    downloadBlob(new Blob([xml], { type: "application/xml;charset=utf-8" }), `coretax-pajak-masukan_${fileStamp}.xml`);
  };
  const exportCsv = () => {
    if (!confirmExport()) return;
    downloadBlob(buildCsv(MASUKAN_TABLE_COLUMNS, masukanTableRows(docs), MASUKAN_NUMERIC_COLUMNS), `coretax-pajak-masukan_${fileStamp}.csv`);
  };
  const exportXlsx = () => {
    if (!confirmExport()) return;
    const blob = buildXlsx(
      "SpecialDoc",
      MASUKAN_TABLE_COLUMNS.map((c) => ({
        header: c,
        type: MASUKAN_NUMERIC_COLUMNS.has(c) ? ("number" as const) : undefined,
        width: c === "SellerName" ? 32 : c === "SpecialDocNo" || c === "SellerTin" ? 24 : 14,
      })),
      masukanTableRows(docs)
    );
    downloadBlob(blob, `coretax-pajak-masukan_${fileStamp}.xlsx`);
  };

  const td = "py-0.5 px-2 border-r border-slate-100";
  const th = "py-1 px-2 border-r border-slate-200";

  return (
    <div className="bg-white border border-slate-200 rounded-lg p-1.5 sm:p-2 flex flex-col h-full min-h-0 text-xs gap-1.5 overflow-hidden">
      {/* Header */}
      <TaxInputTabs>
          <span className="text-[11px] text-slate-500 mr-1">
            NPWP Perusahaan: <span className="font-mono font-semibold text-slate-700">{toNpwp16(companyNpwp) || "-"}</span>
          </span>
          <button type="button" onClick={exportCsv} disabled={isLoading || docs.length === 0}
            className="h-6 px-2.5 bg-sky-600 hover:bg-sky-700 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 disabled:opacity-40"
            title="Export CSV (kolom sesuai tag Coretax)">
            <FileDown className="w-3.5 h-3.5" /> CSV
          </button>
          <button type="button" onClick={exportXlsx} disabled={isLoading || docs.length === 0}
            className="h-6 px-2.5 bg-emerald-600 hover:bg-emerald-700 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 disabled:opacity-40"
            title="Export Excel (kolom sesuai tag Coretax)">
            <FileSpreadsheet className="w-3.5 h-3.5" /> XLSX
          </button>
          <button type="button" onClick={exportXml} disabled={isLoading || docs.length === 0}
            className="h-6 px-2.5 bg-slate-700 hover:bg-slate-800 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 disabled:opacity-40"
            title="Export XML InputSpecialDocBulk untuk diunggah ke Coretax">
            <FileCode2 className="w-3.5 h-3.5" /> XML Coretax
          </button>
      </TaxInputTabs>

      {/* Filter */}
      <form onSubmit={apply} className="shrink-0 flex flex-wrap items-end gap-2 bg-slate-50/60 border border-slate-300 rounded p-1.5 text-[11px]">
        <div>
          <label className="block text-slate-600 font-semibold text-[10px] mb-0.5">Dari Tanggal :</label>
          <input type="date" value={startDate} onChange={(e) => setStartDate(e.target.value)} className="h-6 px-1.5 border border-slate-300 rounded bg-white focus:outline-none focus:border-sky-500" />
        </div>
        <div>
          <label className="block text-slate-600 font-semibold text-[10px] mb-0.5">Sampai :</label>
          <input type="date" value={endDate} onChange={(e) => setEndDate(e.target.value)} className="h-6 px-1.5 border border-slate-300 rounded bg-white focus:outline-none focus:border-sky-500" />
        </div>
        <div>
          <label className="block text-slate-600 font-semibold text-[10px] mb-0.5">No. Faktur Pajak :</label>
          <select value={taxFilter} onChange={(e) => setTaxFilter(e.target.value as TaxFilter)} className="h-6 px-1.5 border border-slate-300 rounded bg-white focus:outline-none focus:border-sky-500">
            <option value="all">Semua</option>
            <option value="true">Sudah diinput</option>
            <option value="false">Belum diinput</option>
          </select>
        </div>
        <label className="h-6 inline-flex items-center gap-1 text-slate-700 font-semibold cursor-pointer">
          <input type="checkbox" checked={ppnOnly} onChange={(e) => setPpnOnly(e.target.checked)} />
          Hanya ber-PPN
        </label>
        <div className="flex-1 min-w-[200px]">
          <label className="block text-slate-600 font-semibold text-[10px] mb-0.5">Cari :</label>
          <input type="text" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="No transaksi / supplier / no faktur supplier / no faktur pajak..."
            className="w-full h-6 px-2 border border-slate-300 rounded bg-white focus:outline-none focus:border-sky-500" />
        </div>
        <button type="submit" className="h-6 px-3 bg-[#0284c7] hover:bg-[#0369a1] text-white font-semibold rounded inline-flex items-center gap-1">
          <Search className="w-3.5 h-3.5" /> Proses
        </button>
        <button type="button" onClick={reset} className="h-6 px-2.5 border border-slate-300 bg-white hover:bg-slate-100 text-slate-600 font-semibold rounded inline-flex items-center gap-1">
          <RotateCcw className="w-3.5 h-3.5" /> Reset
        </button>
      </form>

      {/* Opsi format Coretax */}
      <div className="shrink-0 flex flex-wrap items-end gap-2 border border-amber-200 bg-amber-50/40 rounded p-1.5 text-[11px]">
        <div>
          <label className="block text-amber-800 font-semibold text-[10px] mb-0.5">TrxType :</label>
          <input value={trxType} onChange={(e) => setTrxType(e.target.value.trim())} className="h-6 w-14 px-1.5 border border-slate-300 rounded bg-white font-mono focus:outline-none focus:border-sky-500" />
        </div>
        <div>
          <label className="block text-amber-800 font-semibold text-[10px] mb-0.5">TrxCode :</label>
          <input value={trxCode} onChange={(e) => setTrxCode(e.target.value.trim())} className="h-6 w-14 px-1.5 border border-slate-300 rounded bg-white font-mono focus:outline-none focus:border-sky-500" />
        </div>
        <div>
          <label className="block text-amber-800 font-semibold text-[10px] mb-0.5">TrxDocument :</label>
          <input value={trxDocument} onChange={(e) => setTrxDocument(e.target.value.trim())} className="h-6 w-14 px-1.5 border border-slate-300 rounded bg-white font-mono focus:outline-none focus:border-sky-500" />
        </div>
        <div className="flex-1 text-[10px] text-amber-900/80 leading-snug min-w-[260px]">
          Satu dokumen per faktur pembelian. <b>SpecialDocNo</b> = No. Faktur Pajak (bila kosong dipakai No. Faktur Supplier),
          <b> TotalTaxBase</b> = Subtotal − Potongan, <b>TotalVAT</b> = PPN, masa pajak dari tanggal faktur. NPWP 15 digit otomatis
          diubah ke 16 digit. Nilai TrxType/TrxCode/TrxDocument mengikuti contoh Coretax — sesuaikan bila jenis dokumennya berbeda.
        </div>
      </div>

      {/* Table */}
      <div className="flex-1 min-h-0 overflow-auto border border-slate-300 rounded">
        <table className="w-full text-[11px] text-left border-collapse whitespace-nowrap">
          <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 shadow-sm text-[10.5px]">
            <tr>
              <th className={`${th} w-8 text-center`}>No</th>
              <th className={th}>No. Dokumen (SpecialDocNo)</th>
              <th className={th} title="Hasil pencocokan dengan data impor Coretax">Hasil Coretax</th>
              <th className={th}>Tgl Dokumen</th>
              <th className={`${th} text-center`}>Masa Pajak</th>
              <th className={`${th} text-center`}>Type / Code / Dok</th>
              <th className={th}>NPWP Penjual</th>
              <th className={th}>Nama Penjual</th>
              <th className={th}>No Transaksi</th>
              <th className={`${th} text-right`}>DPP (TotalTaxBase)</th>
              <th className={`${th} text-right`}>PPN (TotalVAT)</th>
              <th className={`${th} text-right bg-indigo-50/60`} title="Harga Pokok Pembelian = DPP + ongkos kirim (tanpa PPN). Hanya informasi, tidak ikut export Coretax.">HPP</th>
              <th className={`${th} text-right`}>PPnBM</th>
              <th className={th}>Cek</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100 text-slate-700">
            {isLoading ? (
              <tr><td colSpan={14} className="py-8 text-center text-slate-400">Memuat transaksi...</td></tr>
            ) : pageRows.length === 0 ? (
              <tr><td colSpan={14} className="py-8 text-center text-slate-400">Tidak ada transaksi pembelian pada filter ini.</td></tr>
            ) : (
              pageRows.map((d, i) => {
                const p = d.purchase;
                const fromTaxNo = (p.tax_invoice_no || "").trim() !== "";
                const open = !!expanded[d.purchaseId];
                return (
                  <React.Fragment key={d.purchaseId}>
                  <tr className={`hover:bg-sky-50/40 ${open ? "bg-sky-50/60" : ""}`}>
                    <td className={`${td} text-center text-slate-400`}>
                      <button type="button" onClick={() => setExpanded((e) => ({ ...e, [d.purchaseId]: !open }))} className="inline-flex items-center gap-0.5 hover:text-sky-700" title="Lihat rincian barang">
                        {open ? <ChevronDown className="w-3 h-3" /> : <ChevronRight className="w-3 h-3" />}
                        {(page - 1) * pageSize + i + 1}
                      </button>
                    </td>
                    <td className={`${td} font-mono`}>
                      <span className={fromTaxNo ? "font-semibold text-slate-900" : "text-amber-700"} title={fromTaxNo ? "No. Faktur Pajak" : "No. Faktur Pajak belum diinput — memakai No. Faktur Supplier"}>
                        {d.SpecialDocNo || "-"}
                      </span>
                    </td>
                    <td className={td}>
                      {coretax?.[p.id] ? (
                        <Link href={`/purchasing/tax-invoices/compare?year=${coretax[p.id].year}&month=${coretax[p.id].month}&cari=${encodeURIComponent(p.invoice_no)}`}
                          title={coretax[p.id].issues.join("\n") || "Nomor dan nilainya sama dengan Coretax"}
                          className={`inline-block px-1.5 rounded border font-semibold hover:underline ${CORETAX_STATUS[coretax[p.id].reviewed ? "SESUAI" : coretax[p.id].status].cls}`}>
                          {coretax[p.id].reviewed ? "Sudah dicek" : CORETAX_STATUS[coretax[p.id].status].label}
                        </Link>
                      ) : coretax ? (
                        <span className="text-slate-400">{fromTaxNo ? "Data bulan ini belum diimpor" : "No. faktur pajak belum diinput"}</span>
                      ) : null}
                    </td>
                    <td className={td}>{fmtDate(d.SpecialDocDate)}</td>
                    <td className={`${td} text-center`}>{MONTHS[d.TaxPeriodMonth] || d.TaxPeriodMonth} {d.TaxPeriodYear}</td>
                    <td className={`${td} text-center font-mono`}>{d.TrxType} / {d.TrxCode} / {d.TrxDocument}</td>
                    <td className={`${td} font-mono text-slate-600`}>{d.SellerTin || "-"}</td>
                    <td className={`${td} max-w-[200px] truncate`}>
                      {p.supplier ? (
                        <button type="button" onClick={() => setSupplier(p.supplier)} className="font-semibold text-sky-700 hover:text-sky-900 hover:underline text-left truncate max-w-full" title="Lihat detail supplier">
                          {d.SellerName}
                        </button>
                      ) : (
                        "-"
                      )}
                    </td>
                    <td className={`${td} font-mono`}>
                      <Link href={`/purchasing/invoices/${p.id}`} className="text-sky-700 hover:text-sky-900 hover:underline" title="Buka detail pembelian">
                        {d.invoiceNo}
                      </Link>
                    </td>
                    <td className={`${td} text-right font-mono`}>{formatCurrency(d.TotalTaxBase)}</td>
                    <td className={`${td} text-right font-mono font-semibold`}>{formatCurrency(d.TotalVAT)}</td>
                    <td className={`${td} text-right font-mono text-indigo-700 bg-indigo-50/30`}>{formatCurrency(hppOf(p))}</td>
                    <td className={`${td} text-right font-mono text-slate-500`}>{formatCurrency(d.TotalSTLG)}</td>
                    <td className={td}>
                      {d.warnings.length ? (
                        <span className="inline-flex items-center gap-1 text-amber-700" title={d.warnings.join("\n")}>
                          <AlertTriangle className="w-3.5 h-3.5" /> {d.warnings[0]}
                        </span>
                      ) : (
                        <span className="text-emerald-700 font-semibold">OK</span>
                      )}
                    </td>
                  </tr>
                  {open && (
                    <tr className="bg-slate-50/70">
                      <td />
                      <td colSpan={13} className="py-1 px-2">
                        <table className="w-full text-[10.5px] border border-slate-200 bg-white">
                          <thead className="bg-slate-100 text-slate-600">
                            <tr>
                              {["Kode", "Nama Barang", "Batch", "ED", "Qty", "Harga", "Pot Item", "Bagian Pot Nota", "DPP", "PPN", "HPP", "HPP / Satuan"].map((h, hi) => (
                                <th key={h} className={`py-0.5 px-1.5 border-r border-slate-200 ${hi < 4 ? "text-left" : "text-right"} ${h.startsWith("HPP") ? "bg-indigo-50 text-indigo-800" : ""}`}>{h}</th>
                              ))}
                            </tr>
                          </thead>
                          <tbody>
                            {purchaseLines(p).length === 0 ? (
                              <tr><td colSpan={12} className="py-2 text-center text-slate-400">Tidak ada rincian barang.</td></tr>
                            ) : (
                              purchaseLines(p).map((l) => (
                                <tr key={l.key} className="border-t border-slate-100">
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 font-mono">{l.code}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100">{l.name}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 font-mono">{l.batch || "-"}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100">{l.ed ? fmtDate(l.ed) : "-"}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono">{l.qty} {l.unit}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono">{formatCurrency(l.price)}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono text-rose-600">
                                    {l.itemDisc > 0 ? `${formatCurrency(l.itemDisc)} (${l.itemPct.toLocaleString("id-ID", { maximumFractionDigits: 2 })}%)` : "-"}
                                  </td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono text-rose-600">{l.notaShare > 0 ? formatCurrency(l.notaShare) : "-"}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono">{formatCurrency(l.dpp)}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono font-semibold">{formatCurrency(l.ppn)}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono text-indigo-700">{formatCurrency(l.hpp)}</td>
                                  <td className="py-0.5 px-1.5 text-right font-mono text-indigo-700 font-semibold">{formatCurrency(l.hppUnit)}</td>
                                </tr>
                              ))
                            )}
                          </tbody>
                        </table>
                        <div className="mt-0.5 text-[10px] text-slate-500">
                          Rincian hanya untuk pengecekan — format Coretax Pajak Masukan (InputSpecialDocBulk) hanya memuat total per dokumen, jadi rincian ini tidak ikut export.
                        </div>
                      </td>
                    </tr>
                  )}
                  </React.Fragment>
                );
              })
            )}
          </tbody>
          {docs.length > 0 && (
            <tfoot className="bg-slate-50 font-bold border-t-2 border-slate-300 text-[10.5px] sticky bottom-0">
              <tr>
                <td colSpan={9} className="py-1 px-2 text-right text-slate-600">
                  Total {docs.length} dokumen · {totals.withTaxNo} sudah ber-No. Faktur Pajak
                </td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(totals.taxBase)}</td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(totals.vat)}</td>
                <td className="py-1 px-2 text-right font-mono text-indigo-700">{formatCurrency(totals.hpp)}</td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(totals.stlg)}</td>
                <td className={`py-1 px-2 ${totals.warn ? "text-amber-700" : "text-emerald-700"}`}>{totals.warn ? `${totals.warn} perlu dicek` : "Semua OK"}</td>
              </tr>
            </tfoot>
          )}
        </table>
      </div>

      {/* Total DPP pembelian ber-PPN */}
      <div className="shrink-0 grid grid-cols-1 sm:grid-cols-3 gap-1.5">
        {[
          { label: "DPP Faktur Pajak Sudah Terbit", t: dpp.issued, cls: "border-emerald-200 bg-emerald-50/60 text-emerald-800" },
          { label: "DPP Faktur Pajak Belum Terbit", t: dpp.pending, cls: "border-amber-200 bg-amber-50/60 text-amber-800" },
          { label: "Total DPP Pembelian ber-PPN", t: dpp.total, cls: "border-slate-300 bg-slate-50 text-slate-800" },
        ].map((c) => (
          <div key={c.label} className={`border rounded px-2 py-1 ${c.cls}`}>
            <div className="text-[10px] font-semibold">{c.label}</div>
            <div className="text-sm font-bold font-mono">{isLoading ? "..." : formatCurrency(c.t.base)}</div>
            <div className="text-[10px] opacity-80">{c.t.count} dokumen · PPN {formatCurrency(c.t.vat)}</div>
          </div>
        ))}
      </div>

      {/* Pagination */}
      <div className="shrink-0 flex items-center justify-between text-[11px] text-slate-600">
        <span>{isFetching && !isLoading ? "Memperbarui..." : `Halaman ${page} dari ${totalPages}`}</span>
        <div className="flex gap-1">
          <button type="button" disabled={page <= 1} onClick={() => setPage((p) => p - 1)} className="h-6 w-6 border border-slate-300 rounded bg-white hover:bg-slate-100 flex items-center justify-center disabled:opacity-40">
            <ChevronLeft className="w-3.5 h-3.5" />
          </button>
          <button type="button" disabled={page >= totalPages} onClick={() => setPage((p) => p + 1)} className="h-6 w-6 border border-slate-300 rounded bg-white hover:bg-slate-100 flex items-center justify-center disabled:opacity-40">
            <ChevronRight className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      <SupplierDetailModal supplier={supplier} onClose={() => setSupplier(null)} />
    </div>
  );
}
