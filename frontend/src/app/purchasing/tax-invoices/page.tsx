"use client";

import React, { useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, Search, FileText, RotateCcw, FileSpreadsheet, FileCode2 } from "lucide-react";
import { api, formatCurrency, formatDate } from "@/lib/api";
import { SupplierDetailModal } from "@/components/purchasing/SupplierDetailModal";
import { buildXlsx, downloadBlob, escapeXml } from "@/lib/xlsxExport";

type TaxFilter = "all" | "true" | "false";

const firstOfMonth = () => {
  const d = new Date();
  d.setDate(1);
  return d.toISOString().split("T")[0];
};
const today = () => new Date().toISOString().split("T")[0];

/** Daftar Faktur Pajak Masukan: transaksi pembelian beserta No. Faktur Pajak, DPP & PPN. */
export default function PurchaseTaxInvoicesPage() {
  const router = useRouter();
  const [search, setSearch] = useState("");
  const [startDate, setStartDate] = useState(firstOfMonth);
  const [endDate, setEndDate] = useState(today);
  const [taxFilter, setTaxFilter] = useState<TaxFilter>("all");
  const [applied, setApplied] = useState({ search: "", startDate: firstOfMonth(), endDate: today(), taxFilter: "all" as TaxFilter });
  const [page, setPage] = useState(1);
  const [supplier, setSupplier] = useState<any>(null);
  const pageSize = 50;

  const { data: rows = [], isLoading, isFetching } = useQuery({
    queryKey: ["purchase-tax-invoices", applied],
    queryFn: async () => {
      const params = new URLSearchParams({ sort_by: "date", sort_dir: "desc" });
      if (applied.search) params.append("search", applied.search);
      if (applied.startDate) params.append("start_date", applied.startDate);
      if (applied.endDate) params.append("end_date", applied.endDate);
      if (applied.taxFilter !== "all") params.append("has_tax_invoice", applied.taxFilter);
      return (await api.get(`/purchases?${params.toString()}`)).data?.data || [];
    },
  });

  const apply = (e?: React.FormEvent) => {
    e?.preventDefault();
    setApplied({ search: search.trim(), startDate, endDate, taxFilter });
    setPage(1);
  };
  const reset = () => {
    setSearch("");
    setStartDate(firstOfMonth());
    setEndDate(today());
    setTaxFilter("all");
    setApplied({ search: "", startDate: firstOfMonth(), endDate: today(), taxFilter: "all" });
    setPage(1);
  };

  const dpp = (p: any) => Math.max(0, (Number(p.subtotal) || 0) - (Number(p.discount) || 0));
  // HPP pembelian = DPP + ongkos kirim (PPN Masukan tidak masuk HPP karena dapat dikreditkan)
  const hpp = (p: any) => dpp(p) + (Number(p.shipping_fee) || 0);
  const totals = useMemo(() => {
    const list: any[] = rows;
    return {
      dpp: list.reduce((s, p) => s + dpp(p), 0),
      hpp: list.reduce((s, p) => s + hpp(p), 0),
      ppn: list.reduce((s, p) => s + (Number(p.tax_amount) || 0), 0),
      total: list.reduce((s, p) => s + (Number(p.total_amount) || 0), 0),
      withTax: list.filter((p) => (p.tax_invoice_no || "").trim() !== "").length,
    };
  }, [rows]);

  const fileStamp = `${applied.startDate || "awal"}_sd_${applied.endDate || "akhir"}`;
  const dateOnly = (d: any) => (d ? String(d).substring(0, 10) : "");
  const exportRows = () =>
    (rows as any[]).map((p) => ({
      invoice_no: p.invoice_no || "",
      date: dateOnly(p.date),
      supplier: p.supplier?.name || "",
      npwp: p.supplier?.npwp || "",
      pbf_invoice_no: p.pbf_invoice_no || "",
      order_no: p.purchase_order?.order_no || "",
      tax_invoice_no: (p.tax_invoice_no || "").trim(),
      dpp: dpp(p),
      hpp: hpp(p),
      ppn: Number(p.tax_amount) || 0,
      total: Number(p.total_amount) || 0,
      remaining: Number(p.remaining_amount) || 0,
    }));

  const exportXlsx = () => {
    if (rows.length === 0) return alert("Tidak ada data untuk diexport.");
    const data = exportRows();
    const blob = buildXlsx(
      "Faktur Pajak Masukan",
      [
        { header: "No", type: "number", width: 6 },
        { header: "No Transaksi", width: 20 },
        { header: "Tanggal", width: 12 },
        { header: "Supplier", width: 32 },
        { header: "NPWP Supplier", width: 22 },
        { header: "No. Faktur Supplier", width: 22 },
        { header: "No. Pesanan", width: 20 },
        { header: "No. Faktur Pajak", width: 24 },
        { header: "DPP", type: "number" },
        { header: "HPP", type: "number" },
        { header: "PPN", type: "number" },
        { header: "Total", type: "number" },
        { header: "Sisa Hutang", type: "number" },
        { header: "Status Bayar", width: 12 },
      ],
      [
        ...data.map((d, i) => [
          i + 1, d.invoice_no, d.date, d.supplier, d.npwp, d.pbf_invoice_no, d.order_no,
          d.tax_invoice_no || "Belum diinput", d.dpp, d.hpp, d.ppn, d.total, d.remaining,
          d.remaining > 0.01 ? "Belum Lunas" : "Lunas",
        ]),
        ["", "TOTAL", "", "", "", "", "", "", totals.dpp, totals.hpp, totals.ppn, totals.total, "", ""],
      ],
      `Faktur Pajak Masukan periode ${applied.startDate || "-"} s/d ${applied.endDate || "-"}`
    );
    downloadBlob(blob, `faktur-pajak-masukan_${fileStamp}.xlsx`);
  };

  const exportXml = () => {
    if (rows.length === 0) return alert("Tidak ada data untuk diexport.");
    const x = (v: any) => escapeXml(String(v ?? ""));
    const n = (v: number) => (Math.round(v * 100) / 100).toFixed(2);
    const items = exportRows()
      .map(
        (d) => `  <Faktur>
    <NoTransaksi>${x(d.invoice_no)}</NoTransaksi>
    <Tanggal>${x(d.date)}</Tanggal>
    <Supplier>
      <Nama>${x(d.supplier)}</Nama>
      <NPWP>${x(d.npwp)}</NPWP>
    </Supplier>
    <NoFakturSupplier>${x(d.pbf_invoice_no)}</NoFakturSupplier>
    <NoPesanan>${x(d.order_no)}</NoPesanan>
    <NoFakturPajak>${x(d.tax_invoice_no)}</NoFakturPajak>
    <DPP>${n(d.dpp)}</DPP>
    <HPP>${n(d.hpp)}</HPP>
    <PPN>${n(d.ppn)}</PPN>
    <Total>${n(d.total)}</Total>
    <SisaHutang>${n(d.remaining)}</SisaHutang>
  </Faktur>`
      )
      .join("\n");
    const xml = `<?xml version="1.0" encoding="UTF-8"?>
<FakturPajakMasukan periodeAwal="${x(applied.startDate)}" periodeAkhir="${x(applied.endDate)}" jumlahFaktur="${rows.length}" dibuat="${new Date().toISOString()}">
${items}
  <Ringkasan>
    <TotalDPP>${n(totals.dpp)}</TotalDPP>
    <TotalHPP>${n(totals.hpp)}</TotalHPP>
    <TotalPPN>${n(totals.ppn)}</TotalPPN>
    <TotalNilai>${n(totals.total)}</TotalNilai>
  </Ringkasan>
</FakturPajakMasukan>
`;
    downloadBlob(new Blob([xml], { type: "application/xml;charset=utf-8" }), `faktur-pajak-masukan_${fileStamp}.xml`);
  };

  const totalPages = Math.max(1, Math.ceil(rows.length / pageSize));
  const pageRows = useMemo(() => rows.slice((page - 1) * pageSize, page * pageSize), [rows, page]);

  return (
    <div className="bg-white border border-slate-200 rounded-lg p-1.5 sm:p-2 flex flex-col h-full min-h-0 text-xs gap-1.5 overflow-hidden">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between border-b border-slate-200 pb-1 gap-1 shrink-0">
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => router.push("/purchasing/payments")}
            className="p-1 hover:bg-slate-100 rounded text-slate-600 transition"
            title="Kembali ke Bayar Hutang"
          >
            <ChevronLeft className="w-4 h-4" />
          </button>
          <FileText className="w-4 h-4 text-amber-600" />
          <h1 className="text-xs sm:text-sm font-semibold text-slate-800 tracking-tight">Faktur Pajak Masukan</h1>
        </div>
        <div className="flex items-center gap-2">
          <span className="text-[11px] text-slate-500">
            {totals.withTax} dari {rows.length} transaksi sudah ber-Faktur Pajak
          </span>
          <button
            type="button"
            onClick={exportXlsx}
            disabled={isLoading || rows.length === 0}
            className="h-6 px-2.5 bg-emerald-600 hover:bg-emerald-700 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 disabled:opacity-40"
            title="Export semua baris hasil filter ke Excel (.xlsx)"
          >
            <FileSpreadsheet className="w-3.5 h-3.5" />
            Export XLSX
          </button>
          <button
            type="button"
            onClick={exportXml}
            disabled={isLoading || rows.length === 0}
            className="h-6 px-2.5 bg-slate-700 hover:bg-slate-800 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 disabled:opacity-40"
            title="Export semua baris hasil filter ke XML"
          >
            <FileCode2 className="w-3.5 h-3.5" />
            Export XML
          </button>
        </div>
      </div>

      {/* Filter */}
      <form onSubmit={apply} className="shrink-0 flex flex-wrap items-end gap-2 bg-slate-50/60 border border-slate-300 rounded p-1.5 text-[11px]">
        <div>
          <label className="block text-slate-600 font-semibold text-[10px] mb-0.5">Dari Tanggal :</label>
          <input
            type="date"
            value={startDate}
            onChange={(e) => setStartDate(e.target.value)}
            className="h-6 px-1.5 border border-slate-300 rounded bg-white focus:outline-none focus:border-sky-500"
          />
        </div>
        <div>
          <label className="block text-slate-600 font-semibold text-[10px] mb-0.5">Sampai :</label>
          <input
            type="date"
            value={endDate}
            onChange={(e) => setEndDate(e.target.value)}
            className="h-6 px-1.5 border border-slate-300 rounded bg-white focus:outline-none focus:border-sky-500"
          />
        </div>
        <div>
          <label className="block text-slate-600 font-semibold text-[10px] mb-0.5">Faktur Pajak :</label>
          <select
            value={taxFilter}
            onChange={(e) => setTaxFilter(e.target.value as TaxFilter)}
            className="h-6 px-1.5 border border-slate-300 rounded bg-white focus:outline-none focus:border-sky-500"
          >
            <option value="all">Semua</option>
            <option value="true">Sudah ada No. Faktur Pajak</option>
            <option value="false">Belum ada No. Faktur Pajak</option>
          </select>
        </div>
        <div className="flex-1 min-w-[220px]">
          <label className="block text-slate-600 font-semibold text-[10px] mb-0.5">Cari :</label>
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="No transaksi / supplier / no faktur supplier / no faktur pajak..."
            className="w-full h-6 px-2 border border-slate-300 rounded bg-white focus:outline-none focus:border-sky-500"
          />
        </div>
        <button
          type="submit"
          className="h-6 px-3 bg-[#0284c7] hover:bg-[#0369a1] text-white font-semibold rounded inline-flex items-center gap-1"
        >
          <Search className="w-3.5 h-3.5" />
          Proses
        </button>
        <button
          type="button"
          onClick={reset}
          className="h-6 px-2.5 border border-slate-300 bg-white hover:bg-slate-100 text-slate-600 font-semibold rounded inline-flex items-center gap-1"
        >
          <RotateCcw className="w-3.5 h-3.5" />
          Reset
        </button>
      </form>

      {/* Table */}
      <div className="flex-1 min-h-0 overflow-auto border border-slate-300 rounded">
        <table className="w-full text-[11px] text-left border-collapse whitespace-nowrap">
          <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 shadow-sm text-[10.5px]">
            <tr>
              <th className="py-1 px-2 border-r border-slate-200 w-8 text-center">No</th>
              <th className="py-1 px-2 border-r border-slate-200">No Transaksi</th>
              <th className="py-1 px-2 border-r border-slate-200">Tanggal</th>
              <th className="py-1 px-2 border-r border-slate-200">Supplier</th>
              <th className="py-1 px-2 border-r border-slate-200">No. Faktur Supplier</th>
              <th className="py-1 px-2 border-r border-slate-200">No. Pesanan</th>
              <th className="py-1 px-2 border-r border-slate-200">No. Faktur Pajak</th>
              <th className="py-1 px-2 border-r border-slate-200 text-right">DPP</th>
              <th className="py-1 px-2 border-r border-slate-200 text-right" title="Harga Pokok Pembelian = DPP + ongkos kirim (tanpa PPN)">HPP</th>
              <th className="py-1 px-2 border-r border-slate-200 text-right">PPN</th>
              <th className="py-1 px-2 border-r border-slate-200 text-right">Total</th>
              <th className="py-1 px-2 text-right">Status Bayar</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100 text-slate-700">
            {isLoading ? (
              <tr>
                <td colSpan={12} className="py-8 text-center text-slate-400">Memuat transaksi...</td>
              </tr>
            ) : pageRows.length === 0 ? (
              <tr>
                <td colSpan={12} className="py-8 text-center text-slate-400">Tidak ada transaksi pembelian pada filter ini.</td>
              </tr>
            ) : (
              pageRows.map((p: any, i: number) => {
                const rem = Number(p.remaining_amount) || 0;
                const hasTax = (p.tax_invoice_no || "").trim() !== "";
                return (
                  <tr key={p.id} className="hover:bg-sky-50/40">
                    <td className="py-0.5 px-2 border-r border-slate-100 text-center text-slate-400">
                      {(page - 1) * pageSize + i + 1}
                    </td>
                    <td className="py-0.5 px-2 border-r border-slate-100 font-mono font-semibold">
                      <Link href={`/purchasing/invoices/${p.id}`} className="text-sky-700 hover:text-sky-900 hover:underline" title="Buka detail pembelian">
                        {p.invoice_no}
                      </Link>
                    </td>
                    <td className="py-0.5 px-2 border-r border-slate-100">{formatDate(p.date)}</td>
                    <td className="py-0.5 px-2 border-r border-slate-100 max-w-[220px] truncate">
                      {p.supplier ? (
                        <button
                          type="button"
                          onClick={() => setSupplier(p.supplier)}
                          className="font-semibold text-sky-700 hover:text-sky-900 hover:underline text-left truncate max-w-full"
                          title="Lihat detail supplier"
                        >
                          {p.supplier.name}
                        </button>
                      ) : (
                        "-"
                      )}
                    </td>
                    <td className="py-0.5 px-2 border-r border-slate-100 font-mono text-slate-600">{p.pbf_invoice_no || "-"}</td>
                    <td className="py-0.5 px-2 border-r border-slate-100 font-mono">
                      {p.purchase_order ? (
                        <Link
                          href={`/purchasing/orders/${p.purchase_order.id}/edit`}
                          className="text-sky-700 hover:text-sky-900 hover:underline"
                          title="Buka detail pesanan pembelian"
                        >
                          {p.purchase_order.order_no}
                        </Link>
                      ) : (
                        "-"
                      )}
                    </td>
                    <td className="py-0.5 px-2 border-r border-slate-100 font-mono">
                      {hasTax ? (
                        <span className="font-semibold text-slate-900">{p.tax_invoice_no}</span>
                      ) : (
                        <span className="px-1.5 py-0.5 rounded bg-amber-100 text-amber-800 text-[10px] font-semibold font-sans">Belum diinput</span>
                      )}
                    </td>
                    <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono">{formatCurrency(dpp(p))}</td>
                    <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono text-indigo-700">{formatCurrency(hpp(p))}</td>
                    <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono">{formatCurrency(p.tax_amount)}</td>
                    <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono font-semibold">{formatCurrency(p.total_amount)}</td>
                    <td className={`py-0.5 px-2 text-right font-mono font-semibold ${rem > 0.01 ? "text-rose-600" : "text-emerald-700"}`}>
                      {rem > 0.01 ? `Sisa ${formatCurrency(rem)}` : "Lunas"}
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
          {rows.length > 0 && (
            <tfoot className="bg-slate-50 font-bold border-t-2 border-slate-300 text-[10.5px] sticky bottom-0">
              <tr>
                <td colSpan={7} className="py-1 px-2 text-right text-slate-600">
                  Total {rows.length} transaksi
                </td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(totals.dpp)}</td>
                <td className="py-1 px-2 text-right font-mono text-indigo-700">{formatCurrency(totals.hpp)}</td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(totals.ppn)}</td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(totals.total)}</td>
                <td />
              </tr>
            </tfoot>
          )}
        </table>
      </div>

      {/* Pagination */}
      <div className="shrink-0 flex items-center justify-between text-[11px] text-slate-600">
        <span>{isFetching && !isLoading ? "Memperbarui..." : `Halaman ${page} dari ${totalPages}`}</span>
        <div className="flex gap-1">
          <button
            type="button"
            disabled={page <= 1}
            onClick={() => setPage((p) => p - 1)}
            className="h-6 w-6 border border-slate-300 rounded bg-white hover:bg-slate-100 flex items-center justify-center disabled:opacity-40"
          >
            <ChevronLeft className="w-3.5 h-3.5" />
          </button>
          <button
            type="button"
            disabled={page >= totalPages}
            onClick={() => setPage((p) => p + 1)}
            className="h-6 w-6 border border-slate-300 rounded bg-white hover:bg-slate-100 flex items-center justify-center disabled:opacity-40"
          >
            <ChevronRight className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      <SupplierDetailModal supplier={supplier} onClose={() => setSupplier(null)} />
    </div>
  );
}
