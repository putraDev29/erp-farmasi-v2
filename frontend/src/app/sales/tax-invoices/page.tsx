"use client";

import { useGoBack, usePersistedState } from "@/lib/navigation";
import React, { useMemo, useState } from "react";
import Link from "next/link";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  Search,
  FileText,
  RotateCcw,
  FileSpreadsheet,
  FileCode2,
  FileDown,
  Pencil,
  X,
  Save,
  AlertTriangle,
} from "lucide-react";
import { api, formatCurrency } from "@/lib/api";
import { buildXlsx, downloadBlob } from "@/lib/xlsxExport";
import { useAuthStore } from "@/lib/auth-store";
import {
  saleToKeluaran,
  keluaranXml,
  keluaranTableRows,
  KELUARAN_TABLE_COLUMNS,
  KELUARAN_NUMERIC_COLUMNS,
  buildCsv,
  toNpwp16,
  isValidNpwp16,
  type KeluaranInvoice,
} from "@/lib/coretax";
import { useUnchanged } from "@/lib/useUnchanged";

type TaxFilter = "all" | "true" | "false";
type TypeFilter = "all" | "BACKOFFICE" | "POS";

const firstOfMonth = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-01`;
};
const today = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
};
const num = (v: any) => Number(v) || 0;
const saleHref = (s: any) => (s.type === "POS" ? `/sales/cashier/${s.id}/edit` : `/sales/invoices/${s.id}/edit`);
const fmtDate = (d: string) => (d ? d.split("-").reverse().join("/") : "-");

/** Kode transaksi Faktur Pajak Keluaran Coretax */
const TRX_CODES = [
  { v: "04", l: "04 - DPP Nilai Lain (11/12 × DPP, tarif 12%)" },
  { v: "01", l: "01 - Kepada pihak lain (DPP penuh)" },
  { v: "02", l: "02 - Kepada pemungut bendaharawan" },
  { v: "03", l: "03 - Kepada pemungut selain bendaharawan" },
  { v: "05", l: "05 - Besaran tertentu" },
  { v: "06", l: "06 - Kepada turis asing" },
  { v: "07", l: "07 - PPN tidak dipungut" },
  { v: "08", l: "08 - PPN dibebaskan" },
  { v: "09", l: "09 - Penyerahan aktiva" },
  { v: "10", l: "10 - Penyerahan lainnya" },
];

/** Faktur Pajak Keluaran: daftar & export sesuai format impor Coretax (TaxInvoiceBulk). */
export default function SalesTaxInvoicesPage() {
  const goBack = useGoBack("/sales/invoices");
  const queryClient = useQueryClient();
  const user = useAuthStore((s) => s.user);

  const [search, setSearch] = useState("");
  const [startDate, setStartDate] = useState(firstOfMonth);
  const [endDate, setEndDate] = useState(today);
  const [taxFilter, setTaxFilter] = useState<TaxFilter>("all");
  const [typeFilter, setTypeFilter] = useState<TypeFilter>("all");
  const [ppnOnly, setPpnOnly] = useState(true);
  const initial = { search: "", startDate: firstOfMonth(), endDate: today(), taxFilter: "all" as TaxFilter, typeFilter: "all" as TypeFilter, ppnOnly: true };
  const [applied, setApplied] = usePersistedState("sales/tax-invoices:applied", initial);
  const [page, setPage] = usePersistedState("sales/tax-invoices:page", 1);
  const [editing, setEditing] = useState<any>(null);
  const [editNo, setEditNo] = useState("");
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  // Opsi format Coretax (diingat di browser)
  const [trxCode, setTrxCode] = usePersistedState("coretax:keluaran:trxCode", "04");
  const [unitCode, setUnitCode] = usePersistedState("coretax:keluaran:unitCode", "UM.0018");
  const [goodsCode, setGoodsCode] = usePersistedState("coretax:keluaran:goodsCode", "000000");
  const pageSize = 50;

  const { data: companies = [] } = useQuery({
    queryKey: ["companies"],
    queryFn: async () => (await api.get("/companies")).data?.data || [],
  });
  const company = (companies as any[]).find((c) => c.id === user?.company_id) || (companies as any[])[0];
  const sellerNpwp = company?.tax_number || "";

  const { data: rows = [], isLoading, isFetching } = useQuery({
    queryKey: ["sales-tax-invoices", applied],
    queryFn: async () => {
      const params = new URLSearchParams({ sort_by: "date", sort_dir: "asc", exclude_cancelled: "true" });
      if (applied.search) params.append("search", applied.search);
      if (applied.startDate) params.append("start_date", applied.startDate);
      if (applied.endDate) params.append("end_date", applied.endDate);
      if (applied.taxFilter !== "all") params.append("has_tax_invoice", applied.taxFilter);
      if (applied.typeFilter !== "all") params.append("type", applied.typeFilter);
      const list: any[] = (await api.get(`/sales?${params.toString()}`)).data?.data || [];
      return applied.ppnOnly ? list.filter((s) => num(s.tax_amount) > 0) : list;
    },
  });

  const invoices: (KeluaranInvoice & { sale: any })[] = useMemo(
    () => (rows as any[]).map((s) => ({ ...saleToKeluaran(s, sellerNpwp, { trxCode, unitCode, goodsCode }), sale: s })),
    [rows, sellerNpwp, trxCode, unitCode, goodsCode]
  );

  const saveTaxNo = useMutation({
    mutationFn: async () => api.patch(`/sales/${editing.id}/tax-invoice`, { tax_invoice_no: editNo.trim() }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["sales-tax-invoices"] });
      setEditing(null);
    },
    onError: (err: any) => alert(err?.response?.data?.message || "Gagal menyimpan No. Faktur Pajak"),
  });

  const apply = (e?: React.FormEvent) => {
    e?.preventDefault();
    setApplied({ search: search.trim(), startDate, endDate, taxFilter, typeFilter, ppnOnly });
    setPage(1);
  };
  const reset = () => {
    setSearch("");
    setStartDate(firstOfMonth());
    setEndDate(today());
    setTaxFilter("all");
    setTypeFilter("all");
    setPpnOnly(true);
    setApplied(initial);
    setPage(1);
  };

  const totals = useMemo(
    () => ({
      taxBase: invoices.reduce((a, i) => a + i.totalTaxBase, 0),
      otherTaxBase: invoices.reduce((a, i) => a + i.totalOtherTaxBase, 0),
      vat: invoices.reduce((a, i) => a + i.totalVAT, 0),
      goods: invoices.reduce((a, i) => a + i.goods.length, 0),
      warn: invoices.filter((i) => i.warnings.length > 0).length,
      withTaxNo: invoices.filter((i) => (i.sale.tax_invoice_no || "").trim() !== "").length,
    }),
    [invoices]
  );

  const totalPages = Math.max(1, Math.ceil(invoices.length / pageSize));
  const pageRows = useMemo(() => invoices.slice((page - 1) * pageSize, page * pageSize), [invoices, page]);

  // ===== Export (format Coretax) =====
  const fileStamp = `${applied.startDate || "awal"}_sd_${applied.endDate || "akhir"}`;
  const confirmExport = () => {
    if (invoices.length === 0) {
      alert("Tidak ada data untuk diexport.");
      return false;
    }
    if (!isValidNpwp16(toNpwp16(sellerNpwp))) {
      alert("NPWP perusahaan belum diisi / tidak valid. Lengkapi di Pengaturan > Perusahaan sebelum export ke Coretax.");
      return false;
    }
    if (totals.warn > 0) {
      return confirm(
        `${totals.warn} faktur memiliki peringatan (mis. NPWP pembeli kosong). Coretax bisa menolak baris tersebut.\nTetap export?`
      );
    }
    return true;
  };
  const exportXml = () => {
    if (!confirmExport()) return;
    const xml = keluaranXml(invoices, sellerNpwp);
    downloadBlob(new Blob([xml], { type: "application/xml;charset=utf-8" }), `coretax-faktur-keluaran_${fileStamp}.xml`);
  };
  const exportCsv = () => {
    if (!confirmExport()) return;
    downloadBlob(buildCsv(KELUARAN_TABLE_COLUMNS, keluaranTableRows(invoices), KELUARAN_NUMERIC_COLUMNS), `coretax-faktur-keluaran_${fileStamp}.csv`);
  };
  const exportXlsx = () => {
    if (!confirmExport()) return;
    const blob = buildXlsx(
      "Faktur",
      KELUARAN_TABLE_COLUMNS.map((c) => ({
        header: c,
        type: KELUARAN_NUMERIC_COLUMNS.has(c) ? ("number" as const) : undefined,
        width: c === "Name" || c === "BuyerName" || c === "BuyerAdress" ? 32 : c.endsWith("IDTKU") || c.endsWith("Tin") ? 24 : 14,
      })),
      keluaranTableRows(invoices)
    );
    downloadBlob(blob, `coretax-faktur-keluaran_${fileStamp}.xlsx`);
  };

  const td = "py-0.5 px-2 border-r border-slate-100";
  const th = "py-1 px-2 border-r border-slate-200";

  const unchanged = useUnchanged(editNo, editing?.tax_invoice_no && editing.id);
  return (
    <div className="bg-white border border-slate-200 rounded-lg p-1.5 sm:p-2 flex flex-col h-full min-h-0 text-xs gap-1.5 overflow-hidden">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between border-b border-slate-200 pb-1 gap-1 shrink-0">
        <div className="flex items-center gap-1.5">
          <button type="button" onClick={goBack} className="p-1 hover:bg-slate-100 rounded text-slate-600 transition" title="Kembali">
            <ChevronLeft className="w-4 h-4" />
          </button>
          <FileText className="w-4 h-4 text-emerald-600" />
          <h1 className="text-xs sm:text-sm font-semibold text-slate-800 tracking-tight">Faktur Pajak Keluaran</h1>
          <span className="px-1.5 py-0.5 rounded bg-emerald-50 text-emerald-700 border border-emerald-200 text-[10px] font-semibold">Format Coretax</span>
        </div>
        <div className="flex items-center gap-1.5 flex-wrap">
          <span className="text-[11px] text-slate-500 mr-1">
            NPWP Penjual: <span className="font-mono font-semibold text-slate-700">{toNpwp16(sellerNpwp) || "-"}</span>
          </span>
          <button type="button" onClick={exportCsv} disabled={isLoading || invoices.length === 0}
            className="h-6 px-2.5 bg-sky-600 hover:bg-sky-700 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 disabled:opacity-40"
            title="Export CSV (1 baris per barang, kolom sesuai tag Coretax)">
            <FileDown className="w-3.5 h-3.5" /> CSV
          </button>
          <button type="button" onClick={exportXlsx} disabled={isLoading || invoices.length === 0}
            className="h-6 px-2.5 bg-emerald-600 hover:bg-emerald-700 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 disabled:opacity-40"
            title="Export Excel (1 baris per barang, kolom sesuai tag Coretax)">
            <FileSpreadsheet className="w-3.5 h-3.5" /> XLSX
          </button>
          <button type="button" onClick={exportXml} disabled={isLoading || invoices.length === 0}
            className="h-6 px-2.5 bg-slate-700 hover:bg-slate-800 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 disabled:opacity-40"
            title="Export XML TaxInvoiceBulk untuk diunggah ke Coretax">
            <FileCode2 className="w-3.5 h-3.5" /> XML Coretax
          </button>
        </div>
      </div>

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
          <label className="block text-slate-600 font-semibold text-[10px] mb-0.5">Jenis :</label>
          <select value={typeFilter} onChange={(e) => setTypeFilter(e.target.value as TypeFilter)} className="h-6 px-1.5 border border-slate-300 rounded bg-white focus:outline-none focus:border-sky-500">
            <option value="all">Semua</option>
            <option value="BACKOFFICE">Penjualan</option>
            <option value="POS">Kasir</option>
          </select>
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
          <input type="text" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="No transaksi / pelanggan / no faktur pajak..."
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
      <div className="shrink-0 flex flex-wrap items-end gap-2 border border-emerald-200 bg-emerald-50/40 rounded p-1.5 text-[11px]">
        <div>
          <label className="block text-emerald-800 font-semibold text-[10px] mb-0.5">Kode Transaksi (TrxCode) :</label>
          <select value={trxCode} onChange={(e) => setTrxCode(e.target.value)} className="h-6 px-1.5 border border-slate-300 rounded bg-white focus:outline-none focus:border-sky-500">
            {TRX_CODES.map((t) => (
              <option key={t.v} value={t.v}>{t.l}</option>
            ))}
          </select>
        </div>
        <div>
          <label className="block text-emerald-800 font-semibold text-[10px] mb-0.5">Kode Satuan (Unit) :</label>
          <input value={unitCode} onChange={(e) => setUnitCode(e.target.value.trim())} className="h-6 w-24 px-1.5 border border-slate-300 rounded bg-white font-mono focus:outline-none focus:border-sky-500" />
        </div>
        <div>
          <label className="block text-emerald-800 font-semibold text-[10px] mb-0.5">Kode Barang (Code) :</label>
          <input value={goodsCode} onChange={(e) => setGoodsCode(e.target.value.trim())} className="h-6 w-20 px-1.5 border border-slate-300 rounded bg-white font-mono focus:outline-none focus:border-sky-500" />
        </div>
        <div className="flex-1 text-[10px] text-emerald-900/80 leading-snug min-w-[260px]">
          Satu faktur per transaksi, rincian per barang. Potongan nota (Pot %, Pot Nota, promo, point) dibagi proporsional ke
          <b> TotalDiscount</b> tiap barang. NPWP 15 digit otomatis diubah ke 16 digit; ID TKU = NPWP + 000000.
          Pembeli tanpa NPWP dikirim sebagai <b>Other ID</b>.
        </div>
      </div>

      {/* Table */}
      <div className="flex-1 min-h-0 overflow-auto border border-slate-300 rounded">
        <table className="w-full text-[11px] text-left border-collapse whitespace-nowrap">
          <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 shadow-sm text-[10.5px]">
            <tr>
              <th className={`${th} w-8 text-center`}>No</th>
              <th className={th}>Tgl Faktur</th>
              <th className={th}>Referensi (RefDesc)</th>
              <th className={`${th} text-center`}>Kode Trx</th>
              <th className={th}>Jenis ID</th>
              <th className={th}>NPWP / ID Pembeli</th>
              <th className={th}>Nama Pembeli</th>
              <th className={th}>No. Faktur Pajak</th>
              <th className={`${th} text-center`}>Brg</th>
              <th className={`${th} text-right`}>DPP (TaxBase)</th>
              <th className={`${th} text-right`}>DPP Nilai Lain</th>
              <th className={`${th} text-right`}>PPN (VAT)</th>
              <th className="py-1 px-2">Cek</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100 text-slate-700">
            {isLoading ? (
              <tr><td colSpan={13} className="py-8 text-center text-slate-400">Memuat transaksi...</td></tr>
            ) : pageRows.length === 0 ? (
              <tr><td colSpan={13} className="py-8 text-center text-slate-400">Tidak ada transaksi penjualan pada filter ini.</td></tr>
            ) : (
              pageRows.map((inv, i) => {
                const s = inv.sale;
                const open = !!expanded[inv.saleId];
                const hasTaxNo = (s.tax_invoice_no || "").trim() !== "";
                return (
                  <React.Fragment key={inv.saleId}>
                    <tr className={`hover:bg-sky-50/40 ${open ? "bg-sky-50/60" : ""}`}>
                      <td className={`${td} text-center text-slate-400`}>
                        <button type="button" onClick={() => setExpanded((e) => ({ ...e, [inv.saleId]: !open }))} className="inline-flex items-center gap-0.5 hover:text-sky-700" title="Lihat rincian barang">
                          {open ? <ChevronDown className="w-3 h-3" /> : <ChevronRight className="w-3 h-3" />}
                          {(page - 1) * pageSize + i + 1}
                        </button>
                      </td>
                      <td className={td}>{fmtDate(inv.TaxInvoiceDate)}</td>
                      <td className={`${td} font-mono font-semibold`}>
                        <Link href={saleHref(s)} className="text-sky-700 hover:text-sky-900 hover:underline">{inv.RefDesc}</Link>
                      </td>
                      <td className={`${td} text-center font-mono`}>{inv.TrxCode}</td>
                      <td className={td}>
                        <span className={`px-1.5 py-0.5 rounded text-[10px] font-semibold ${inv.BuyerDocument === "TIN" ? "bg-emerald-100 text-emerald-800" : "bg-amber-100 text-amber-800"}`}>{inv.BuyerDocument}</span>
                      </td>
                      <td className={`${td} font-mono text-slate-600`}>{inv.BuyerDocument === "TIN" ? inv.BuyerTin : inv.BuyerDocumentNumber}</td>
                      <td className={`${td} max-w-[200px] truncate font-semibold`} title={inv.BuyerAdress}>{inv.BuyerName || "-"}</td>
                      <td className={`${td} font-mono`}>
                        <div className="flex items-center gap-1">
                          {hasTaxNo ? (
                            <span className="font-semibold text-slate-900">{s.tax_invoice_no}</span>
                          ) : (
                            <span className="px-1.5 py-0.5 rounded bg-slate-100 text-slate-500 text-[10px] font-sans">Belum ada</span>
                          )}
                          <button type="button" onClick={() => { setEditing(s); setEditNo(s.tax_invoice_no || ""); }} className="p-0.5 text-sky-600 hover:text-sky-800" title="Input / ubah No. Faktur Pajak dari Coretax">
                            <Pencil className="w-3 h-3" />
                          </button>
                        </div>
                      </td>
                      <td className={`${td} text-center`}>{inv.goods.length}</td>
                      <td className={`${td} text-right font-mono`}>{formatCurrency(inv.totalTaxBase)}</td>
                      <td className={`${td} text-right font-mono text-slate-500`}>{formatCurrency(inv.totalOtherTaxBase)}</td>
                      <td className={`${td} text-right font-mono font-semibold`}>{formatCurrency(inv.totalVAT)}</td>
                      <td className="py-0.5 px-2">
                        {inv.warnings.length ? (
                          <span className="inline-flex items-center gap-1 text-amber-700" title={inv.warnings.join("\n")}>
                            <AlertTriangle className="w-3.5 h-3.5" /> {inv.warnings[0]}
                          </span>
                        ) : (
                          <span className="text-emerald-700 font-semibold">OK</span>
                        )}
                      </td>
                    </tr>
                    {open && (
                      <tr className="bg-slate-50/70">
                        <td />
                        <td colSpan={12} className="py-1 px-2">
                          <table className="w-full text-[10.5px] border border-slate-200 bg-white">
                            <thead className="bg-slate-100 text-slate-600">
                              <tr>
                                {["Opt", "Code", "Name", "Unit", "Price", "Qty", "TotalDiscount", "TaxBase", "OtherTaxBase", "VATRate", "VAT", "STLGRate", "STLG"].map((h) => (
                                  <th key={h} className={`py-0.5 px-1.5 border-r border-slate-200 ${["Opt", "Code", "Name", "Unit"].includes(h) ? "text-left" : "text-right"}`}>{h}</th>
                                ))}
                              </tr>
                            </thead>
                            <tbody>
                              {inv.goods.map((g, gi) => (
                                <tr key={gi} className="border-t border-slate-100">
                                  <td className="py-0.5 px-1.5 border-r border-slate-100">{g.Opt}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 font-mono">{g.Code}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100">{g.Name}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 font-mono">{g.Unit}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono">{formatCurrency(g.Price)}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono">{g.Qty}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono text-rose-600">{formatCurrency(g.TotalDiscount)}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono">{formatCurrency(g.TaxBase)}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono">{formatCurrency(g.OtherTaxBase)}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono">{g.VATRate}%</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono font-semibold">{formatCurrency(g.VAT)}</td>
                                  <td className="py-0.5 px-1.5 border-r border-slate-100 text-right font-mono">{g.STLGRate}%</td>
                                  <td className="py-0.5 px-1.5 text-right font-mono">{formatCurrency(g.STLG)}</td>
                                </tr>
                              ))}
                            </tbody>
                          </table>
                          {num(s.tax_amount) > 0 && Math.abs(num(s.tax_amount) - inv.totalVAT) > 1 && (
                            <div className="mt-1 text-[10px] text-amber-700">
                              PPN di transaksi {formatCurrency(s.tax_amount)} berbeda dengan PPN hitungan Coretax {formatCurrency(inv.totalVAT)} — periksa Kode Transaksi / tarif.
                            </div>
                          )}
                        </td>
                      </tr>
                    )}
                  </React.Fragment>
                );
              })
            )}
          </tbody>
          {invoices.length > 0 && (
            <tfoot className="bg-slate-50 font-bold border-t-2 border-slate-300 text-[10.5px] sticky bottom-0">
              <tr>
                <td colSpan={8} className="py-1 px-2 text-right text-slate-600">
                  Total {invoices.length} faktur · {totals.withTaxNo} sudah ber-No. Faktur Pajak
                </td>
                <td className="py-1 px-2 text-center">{totals.goods}</td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(totals.taxBase)}</td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(totals.otherTaxBase)}</td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(totals.vat)}</td>
                <td className={`py-1 px-2 ${totals.warn ? "text-amber-700" : "text-emerald-700"}`}>{totals.warn ? `${totals.warn} perlu dicek` : "Semua OK"}</td>
              </tr>
            </tfoot>
          )}
        </table>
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

      {/* Modal input No. Faktur Pajak */}
      {editing && (
        <div className="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4" onClick={() => !saveTaxNo.isPending && setEditing(null)}>
          <div className="bg-white rounded-lg shadow-xl w-full max-w-md text-xs" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between px-3 py-2 border-b border-slate-200">
              <h2 className="font-semibold text-slate-800">No. Faktur Pajak — {editing.invoice_no}</h2>
              <button type="button" onClick={() => setEditing(null)} className="p-1 hover:bg-slate-100 rounded">
                <X className="w-4 h-4" />
              </button>
            </div>
            <form onSubmit={(e) => { e.preventDefault(); saveTaxNo.mutate(); }} className="p-3 space-y-2">
              <div className="text-slate-600">
                Pelanggan: <span className="font-semibold text-slate-800">{editing.customer?.name || "-"}</span> · PPN{" "}
                <span className="font-mono font-semibold">{formatCurrency(editing.tax_amount)}</span>
              </div>
              <input autoFocus type="text" value={editNo} onChange={(e) => setEditNo(e.target.value)} placeholder="No. faktur dari Coretax, mis. 04002600000000001"
                className="w-full h-8 px-2 border border-slate-300 rounded font-mono focus:outline-none focus:border-sky-500" />
              <p className="text-[10px] text-slate-500">Isi setelah faktur di-upload & disetujui di Coretax. Kosongkan lalu simpan untuk menghapus.</p>
              <div className="flex justify-end gap-2 pt-1">
                <button type="button" onClick={() => setEditing(null)} className="h-7 px-3 border border-slate-300 rounded hover:bg-slate-50">Batal</button>
                <button type="submit" disabled={saveTaxNo.isPending || unchanged} className="h-7 px-3 bg-[#0284c7] hover:bg-[#0369a1] text-white font-semibold rounded inline-flex items-center gap-1 disabled:opacity-50 disabled:cursor-not-allowed">
                  <Save className="w-3.5 h-3.5" />
                  {saveTaxNo.isPending ? "Menyimpan..." : "Simpan"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
