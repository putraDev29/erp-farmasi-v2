"use client";

import React, { useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, Search, FileText, RotateCcw, FileSpreadsheet, FileCode2, Pencil, X, Save } from "lucide-react";
import { api, formatCurrency, formatDate } from "@/lib/api";
import { buildXlsx, downloadBlob, escapeXml } from "@/lib/xlsxExport";

type TaxFilter = "all" | "true" | "false";
type TypeFilter = "all" | "BACKOFFICE" | "POS";

const firstOfMonth = () => {
  const d = new Date();
  d.setDate(1);
  return d.toISOString().split("T")[0];
};
const today = () => new Date().toISOString().split("T")[0];

const num = (v: any) => Number(v) || 0;
/** DPP = subtotal − diskon faktur. */
const dpp = (s: any) => Math.max(0, num(s.subtotal) - num(s.discount));
/** HPP penjualan = Σ (harga pokok item × qty); fallback harga beli produk bila harga pokok belum tercatat. */
const hpp = (s: any) =>
  (s.items || []).reduce((sum: number, it: any) => {
    const cost = num(it.cost_price) > 0 ? num(it.cost_price) : num(it.product?.purchase_price);
    return sum + cost * num(it.qty);
  }, 0);
const saleHref = (s: any) => (s.type === "POS" ? `/sales/cashier/${s.id}/edit` : `/sales/invoices/${s.id}/edit`);
const typeLabel = (t: string) => (t === "POS" ? "Kasir" : "Penjualan");

/** Daftar Faktur Pajak Keluaran: transaksi penjualan beserta No. Faktur Pajak, DPP, HPP & PPN. */
export default function SalesTaxInvoicesPage() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [search, setSearch] = useState("");
  const [startDate, setStartDate] = useState(firstOfMonth);
  const [endDate, setEndDate] = useState(today);
  const [taxFilter, setTaxFilter] = useState<TaxFilter>("all");
  const [typeFilter, setTypeFilter] = useState<TypeFilter>("all");
  const initial = { search: "", startDate: firstOfMonth(), endDate: today(), taxFilter: "all" as TaxFilter, typeFilter: "all" as TypeFilter };
  const [applied, setApplied] = useState(initial);
  const [page, setPage] = useState(1);
  const [editing, setEditing] = useState<any>(null);
  const [editNo, setEditNo] = useState("");
  const pageSize = 50;

  const queryKey = ["sales-tax-invoices", applied];
  const { data: rows = [], isLoading, isFetching } = useQuery({
    queryKey,
    queryFn: async () => {
      const params = new URLSearchParams({ sort_by: "date", sort_dir: "desc", exclude_cancelled: "true" });
      if (applied.search) params.append("search", applied.search);
      if (applied.startDate) params.append("start_date", applied.startDate);
      // end_date inklusif sampai akhir hari
      if (applied.endDate) params.append("end_date", `${applied.endDate} 23:59:59`);
      if (applied.taxFilter !== "all") params.append("has_tax_invoice", applied.taxFilter);
      if (applied.typeFilter !== "all") params.append("type", applied.typeFilter);
      return (await api.get(`/sales?${params.toString()}`)).data?.data || [];
    },
  });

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
    setApplied({ search: search.trim(), startDate, endDate, taxFilter, typeFilter });
    setPage(1);
  };
  const reset = () => {
    setSearch("");
    setStartDate(firstOfMonth());
    setEndDate(today());
    setTaxFilter("all");
    setTypeFilter("all");
    setApplied(initial);
    setPage(1);
  };

  const totals = useMemo(() => {
    const list: any[] = rows;
    return {
      dpp: list.reduce((s, p) => s + dpp(p), 0),
      hpp: list.reduce((s, p) => s + hpp(p), 0),
      ppn: list.reduce((s, p) => s + num(p.tax_amount), 0),
      total: list.reduce((s, p) => s + num(p.total_amount), 0),
      withTax: list.filter((p) => (p.tax_invoice_no || "").trim() !== "").length,
    };
  }, [rows]);

  const totalPages = Math.max(1, Math.ceil(rows.length / pageSize));
  const pageRows = useMemo(() => rows.slice((page - 1) * pageSize, page * pageSize), [rows, page]);

  // ===== Export =====
  const fileStamp = `${applied.startDate || "awal"}_sd_${applied.endDate || "akhir"}`;
  const dateOnly = (d: any) => (d ? String(d).substring(0, 10) : "");
  const exportRows = () =>
    (rows as any[]).map((s) => ({
      invoice_no: s.invoice_no || "",
      date: dateOnly(s.date),
      type: typeLabel(s.type),
      customer: s.customer?.name || "",
      npwp: s.customer?.npwp || "",
      sp_no: s.customer_sp_number || s.sales_order?.order_no || "",
      tax_invoice_no: (s.tax_invoice_no || "").trim(),
      dpp: dpp(s),
      hpp: hpp(s),
      ppn: num(s.tax_amount),
      total: num(s.total_amount),
      remaining: num(s.remaining_amount),
    }));

  const exportXlsx = () => {
    if (rows.length === 0) return alert("Tidak ada data untuk diexport.");
    const data = exportRows();
    const blob = buildXlsx(
      "Faktur Pajak Keluaran",
      [
        { header: "No", type: "number", width: 6 },
        { header: "No Transaksi", width: 20 },
        { header: "Tanggal", width: 12 },
        { header: "Jenis", width: 11 },
        { header: "Pelanggan", width: 32 },
        { header: "NPWP Pelanggan", width: 22 },
        { header: "No. SP / Pesanan", width: 22 },
        { header: "No. Faktur Pajak", width: 24 },
        { header: "DPP", type: "number" },
        { header: "HPP", type: "number" },
        { header: "PPN", type: "number" },
        { header: "Total", type: "number" },
        { header: "Sisa Piutang", type: "number" },
        { header: "Status Bayar", width: 12 },
      ],
      [
        ...data.map((d, i) => [
          i + 1, d.invoice_no, d.date, d.type, d.customer, d.npwp, d.sp_no,
          d.tax_invoice_no || "Belum diinput", d.dpp, d.hpp, d.ppn, d.total, d.remaining,
          d.remaining > 0.01 ? "Belum Lunas" : "Lunas",
        ]),
        ["", "TOTAL", "", "", "", "", "", "", totals.dpp, totals.hpp, totals.ppn, totals.total, "", ""],
      ],
      `Faktur Pajak Keluaran periode ${applied.startDate || "-"} s/d ${applied.endDate || "-"}`
    );
    downloadBlob(blob, `faktur-pajak-keluaran_${fileStamp}.xlsx`);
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
    <Jenis>${x(d.type)}</Jenis>
    <Pelanggan>
      <Nama>${x(d.customer)}</Nama>
      <NPWP>${x(d.npwp)}</NPWP>
    </Pelanggan>
    <NoSP>${x(d.sp_no)}</NoSP>
    <NoFakturPajak>${x(d.tax_invoice_no)}</NoFakturPajak>
    <DPP>${n(d.dpp)}</DPP>
    <HPP>${n(d.hpp)}</HPP>
    <PPN>${n(d.ppn)}</PPN>
    <Total>${n(d.total)}</Total>
    <SisaPiutang>${n(d.remaining)}</SisaPiutang>
  </Faktur>`
      )
      .join("\n");
    const xml = `<?xml version="1.0" encoding="UTF-8"?>
<FakturPajakKeluaran periodeAwal="${x(applied.startDate)}" periodeAkhir="${x(applied.endDate)}" jumlahFaktur="${rows.length}" dibuat="${new Date().toISOString()}">
${items}
  <Ringkasan>
    <TotalDPP>${n(totals.dpp)}</TotalDPP>
    <TotalHPP>${n(totals.hpp)}</TotalHPP>
    <TotalPPN>${n(totals.ppn)}</TotalPPN>
    <TotalNilai>${n(totals.total)}</TotalNilai>
  </Ringkasan>
</FakturPajakKeluaran>
`;
    downloadBlob(new Blob([xml], { type: "application/xml;charset=utf-8" }), `faktur-pajak-keluaran_${fileStamp}.xml`);
  };

  return (
    <div className="bg-white border border-slate-200 rounded-lg p-1.5 sm:p-2 flex flex-col h-full min-h-0 text-xs gap-1.5 overflow-hidden">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between border-b border-slate-200 pb-1 gap-1 shrink-0">
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => router.push("/sales/invoices")}
            className="p-1 hover:bg-slate-100 rounded text-slate-600 transition"
            title="Kembali ke Penjualan"
          >
            <ChevronLeft className="w-4 h-4" />
          </button>
          <FileText className="w-4 h-4 text-emerald-600" />
          <h1 className="text-xs sm:text-sm font-semibold text-slate-800 tracking-tight">Faktur Pajak Keluaran</h1>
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
          <label className="block text-slate-600 font-semibold text-[10px] mb-0.5">Jenis :</label>
          <select
            value={typeFilter}
            onChange={(e) => setTypeFilter(e.target.value as TypeFilter)}
            className="h-6 px-1.5 border border-slate-300 rounded bg-white focus:outline-none focus:border-sky-500"
          >
            <option value="all">Semua</option>
            <option value="BACKOFFICE">Penjualan</option>
            <option value="POS">Kasir</option>
          </select>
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
            placeholder="No transaksi / pelanggan / no SP / no faktur pajak..."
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
              <th className="py-1 px-2 border-r border-slate-200">Jenis</th>
              <th className="py-1 px-2 border-r border-slate-200">Pelanggan</th>
              <th className="py-1 px-2 border-r border-slate-200">NPWP</th>
              <th className="py-1 px-2 border-r border-slate-200">No. SP / Pesanan</th>
              <th className="py-1 px-2 border-r border-slate-200">No. Faktur Pajak</th>
              <th className="py-1 px-2 border-r border-slate-200 text-right">DPP</th>
              <th className="py-1 px-2 border-r border-slate-200 text-right" title="Harga Pokok Penjualan = Σ harga pokok item × qty">HPP</th>
              <th className="py-1 px-2 border-r border-slate-200 text-right">PPN</th>
              <th className="py-1 px-2 border-r border-slate-200 text-right">Total</th>
              <th className="py-1 px-2 text-right">Status Bayar</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100 text-slate-700">
            {isLoading ? (
              <tr>
                <td colSpan={13} className="py-8 text-center text-slate-400">Memuat transaksi...</td>
              </tr>
            ) : pageRows.length === 0 ? (
              <tr>
                <td colSpan={13} className="py-8 text-center text-slate-400">Tidak ada transaksi penjualan pada filter ini.</td>
              </tr>
            ) : (
              pageRows.map((s: any, i: number) => {
                const rem = num(s.remaining_amount);
                const hasTax = (s.tax_invoice_no || "").trim() !== "";
                return (
                  <tr key={s.id} className="hover:bg-sky-50/40">
                    <td className="py-0.5 px-2 border-r border-slate-100 text-center text-slate-400">
                      {(page - 1) * pageSize + i + 1}
                    </td>
                    <td className="py-0.5 px-2 border-r border-slate-100 font-mono font-semibold">
                      <Link href={saleHref(s)} className="text-sky-700 hover:text-sky-900 hover:underline" title="Buka detail penjualan">
                        {s.invoice_no}
                      </Link>
                    </td>
                    <td className="py-0.5 px-2 border-r border-slate-100">{formatDate(s.date)}</td>
                    <td className="py-0.5 px-2 border-r border-slate-100">
                      <span className={`px-1.5 py-0.5 rounded text-[10px] font-semibold ${s.type === "POS" ? "bg-violet-100 text-violet-800" : "bg-sky-100 text-sky-800"}`}>
                        {typeLabel(s.type)}
                      </span>
                    </td>
                    <td className="py-0.5 px-2 border-r border-slate-100 max-w-[220px] truncate font-semibold">{s.customer?.name || "-"}</td>
                    <td className="py-0.5 px-2 border-r border-slate-100 font-mono text-slate-600">{s.customer?.npwp || "-"}</td>
                    <td className="py-0.5 px-2 border-r border-slate-100 font-mono text-slate-600">
                      {s.customer_sp_number || s.sales_order?.order_no || "-"}
                    </td>
                    <td className="py-0.5 px-2 border-r border-slate-100 font-mono">
                      <div className="flex items-center gap-1">
                        {hasTax ? (
                          <span className="font-semibold text-slate-900">{s.tax_invoice_no}</span>
                        ) : (
                          <span className="px-1.5 py-0.5 rounded bg-amber-100 text-amber-800 text-[10px] font-semibold font-sans">Belum diinput</span>
                        )}
                        <button
                          type="button"
                          onClick={() => {
                            setEditing(s);
                            setEditNo(s.tax_invoice_no || "");
                          }}
                          className="p-0.5 text-sky-600 hover:text-sky-800"
                          title={hasTax ? "Ubah No. Faktur Pajak" : "Input No. Faktur Pajak"}
                        >
                          <Pencil className="w-3 h-3" />
                        </button>
                      </div>
                    </td>
                    <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono">{formatCurrency(dpp(s))}</td>
                    <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono text-indigo-700">{formatCurrency(hpp(s))}</td>
                    <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono">{formatCurrency(s.tax_amount)}</td>
                    <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono font-semibold">{formatCurrency(s.total_amount)}</td>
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
                <td colSpan={8} className="py-1 px-2 text-right text-slate-600">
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
            <form
              onSubmit={(e) => {
                e.preventDefault();
                saveTaxNo.mutate();
              }}
              className="p-3 space-y-2"
            >
              <div className="text-slate-600">
                Pelanggan: <span className="font-semibold text-slate-800">{editing.customer?.name || "-"}</span> · PPN{" "}
                <span className="font-mono font-semibold">{formatCurrency(editing.tax_amount)}</span>
              </div>
              <input
                autoFocus
                type="text"
                value={editNo}
                onChange={(e) => setEditNo(e.target.value)}
                placeholder="Contoh: 04002600000000001"
                className="w-full h-8 px-2 border border-slate-300 rounded font-mono focus:outline-none focus:border-sky-500"
              />
              <p className="text-[10px] text-slate-500">Kosongkan lalu simpan untuk menghapus No. Faktur Pajak.</p>
              <div className="flex justify-end gap-2 pt-1">
                <button type="button" onClick={() => setEditing(null)} className="h-7 px-3 border border-slate-300 rounded hover:bg-slate-50">
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={saveTaxNo.isPending}
                  className="h-7 px-3 bg-[#0284c7] hover:bg-[#0369a1] text-white font-semibold rounded inline-flex items-center gap-1 disabled:opacity-50"
                >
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
