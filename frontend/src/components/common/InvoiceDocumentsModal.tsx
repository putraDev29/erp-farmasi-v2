"use client";

import React, { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { FolderOpen, X, FileText, Wallet, Printer } from "lucide-react";
import { api, formatCurrency, formatDate } from "@/lib/api";
import { LogoBerkatJayaPharma, DokumenSPViewer } from "@/components/purchasing/DokumenSPModal";
import { UploadedDocumentsPanel, type DocumentEntityRef } from "@/components/common/PaymentDocumentsModal";
import { printElement } from "@/components/common/printElement";

export type InvoiceDocMode = "purchase" | "sales";

const CFG = {
  purchase: {
    historyEndpoint: (id: string) => `/purchases/${id}/payment-history`,
    historyKey: "purchase" as const,
    partyLabel: "Supplier",
    debtLabel: "Hutang",
    docLabel: "Dokumen Pembelian",
    refLabel: "No. Faktur Supplier",
  },
  sales: {
    historyEndpoint: (id: string) => `/sales/${id}/payment-history`,
    historyKey: "sale" as const,
    partyLabel: "Pelanggan",
    debtLabel: "Piutang",
    docLabel: "Dokumen Penjualan",
    refLabel: "No. SP Pelanggan",
  },
};

type Tab = "sp" | "docs" | "history";

/**
 * Modal "Dokumen" untuk detail Pembelian / Penjualan. Tab:
 *  - Surat Pesanan (SP);
 *  - Dokumen Pembelian / Penjualan — berkas upload faktur & pesanan asalnya;
 *  - Riwayat Pembayaran Hutang / Piutang — dokumen riwayat pembayaran faktur ini.
 */
export function InvoiceDocumentsModal({
  isOpen,
  onClose,
  mode,
  invoice,
}: {
  isOpen: boolean;
  onClose: () => void;
  mode: InvoiceDocMode;
  invoice: any | null;
}) {
  const cfg = CFG[mode];
  const isPurchase = mode === "purchase";
  const [tab, setTab] = useState<Tab>("sp");
  const historyRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!isOpen) return;
    setTab("sp");
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [isOpen, onClose]);

  if (!isOpen || !invoice?.id) return null;

  const party = isPurchase ? invoice.supplier : invoice.customer;
  const order = isPurchase ? invoice.purchase_order : invoice.sales_order;
  const orderId = isPurchase ? invoice.purchase_order_id : invoice.sales_order_id;

  const entities: DocumentEntityRef[] = [
    {
      entityType: isPurchase ? "purchase" : "sale",
      entityId: invoice.id,
      label: invoice.invoice_no,
      sublabel: [isPurchase ? invoice.pbf_invoice_no : invoice.customer_sp_number, invoice.date ? formatDate(invoice.date) : ""]
        .filter(Boolean)
        .join(" • "),
    },
    ...(orderId
      ? [
          {
            entityType: (isPurchase ? "purchase_order" : "sales_order") as DocumentEntityRef["entityType"],
            entityId: orderId,
            label: order?.order_no || (isPurchase ? "Pesanan Pembelian" : "Pesanan Penjualan"),
            sublabel: order?.date ? formatDate(order.date) : undefined,
          },
        ]
      : []),
  ];

  // Data SP (format sama seperti tab Dokumen di Alur Pembelian).
  // Penjualan: pihak "Kepada Yth." = pelanggan, No. SP = No SP Pelanggan / No pesanan / No faktur.
  const spParty = isPurchase ? invoice.supplier : invoice.customer;
  const spPartyId = isPurchase ? invoice.supplier_id : invoice.customer_id;
  const poData = {
    id: orderId || invoice.id,
    order_no: order?.order_no || invoice.invoice_no,
    sp_number: isPurchase
      ? invoice.purchase_order?.sp_number || invoice.sp_number || invoice.pbf_invoice_no || invoice.invoice_no
      : invoice.customer_sp_number || order?.customer_sp_number || order?.order_no || invoice.invoice_no,
    sp_type: isPurchase
      ? invoice.purchase_order?.sp_type || invoice.sp_type || "REGULER"
      : invoice.customer_sp_type || order?.customer_sp_type || "REGULER",
    date: order?.date || invoice.date,
    supplier: spParty,
    supplier_id: spPartyId,
    items: (invoice.items || []).map((it: any) => ({
      id: it.id,
      product_id: it.product_id,
      product: it.product,
      name: it.product?.name,
      unit_id: it.unit_id,
      unit: it.unit,
      qty: it.qty,
      unit_price: it.unit_price,
      total_amount: it.total_amount,
      // SP dikelompokkan per pihak; penjualan selalu satu pelanggan
      supplier_id: isPurchase ? it.supplier_id || spPartyId : spPartyId,
      supplier: isPurchase ? it.supplier || spParty : spParty,
    })),
    notes: invoice.notes,
  };

  const tabs: { key: Tab; label: string; icon: any }[] = [
    { key: "sp", label: "Surat Pesanan (SP)", icon: FileText },
    { key: "docs", label: cfg.docLabel, icon: FolderOpen },
    { key: "history", label: `Riwayat Pembayaran ${cfg.debtLabel}`, icon: Wallet },
  ];

  return (
    <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/50 p-2 sm:p-4" onMouseDown={onClose}>
      <div
        onMouseDown={(e) => e.stopPropagation()}
        className="bg-white rounded-xl shadow-2xl border-2 border-slate-400 w-full max-w-4xl flex flex-col h-[90vh] text-slate-900 overflow-hidden text-xs"
      >
        {/* Header */}
        <div className="flex items-center justify-between px-4 py-2.5 bg-slate-50 border-b border-slate-200 shrink-0">
          <div className="flex items-center gap-2 min-w-0">
            <FolderOpen className="w-4 h-4 text-emerald-600 shrink-0" />
            <div className="min-w-0">
              <div className="font-bold text-xs text-slate-800 truncate">
                {cfg.docLabel} — {invoice.invoice_no}
              </div>
              {party && (
                <div className="text-[10.5px] text-slate-500 truncate">
                  {cfg.partyLabel}: {party.name}
                </div>
              )}
            </div>
          </div>
          <button type="button" onClick={onClose} className="p-1 hover:bg-slate-200 text-slate-600 rounded transition" title="Tutup">
            <X className="w-4 h-4" />
          </button>
        </div>

        {/* Tabs */}
        <div className="shrink-0 flex gap-1 px-3 pt-2 border-b border-slate-300 bg-white text-[11px] font-semibold">
          {tabs.map((t) => {
            const Icon = t.icon;
            const active = tab === t.key;
            return (
              <button
                key={t.key}
                type="button"
                onClick={() => setTab(t.key)}
                className={`px-3 py-1.5 rounded-t-md border border-b-0 inline-flex items-center gap-1 -mb-px transition ${
                  active
                    ? "bg-white border-slate-300 text-emerald-700"
                    : "bg-slate-100 border-transparent text-slate-500 hover:text-slate-700 hover:bg-slate-200"
                }`}
              >
                <Icon className="w-3.5 h-3.5" />
                {t.label}
              </button>
            );
          })}
        </div>

        {/* Body */}
        {tab === "sp" ? (
          <div className="flex-1 min-h-0 flex flex-col overflow-hidden">
            <DokumenSPViewer orderId={poData.id} poData={poData} />
          </div>
        ) : tab === "docs" ? (
          <UploadedDocumentsPanel key="docs" entities={entities} emptyText="Transaksi ini belum memiliki dokumen." />
        ) : (
          <div className="flex-1 min-h-0 overflow-y-auto p-4 bg-slate-50">
            <div ref={historyRef} className="bg-white border border-slate-200 rounded-xl p-6">
              <InvoicePaymentHistorySheet mode={mode} invoiceId={invoice.id} />
            </div>
          </div>
        )}

        {/* Footer */}
        <div className="bg-slate-50 border-t border-slate-200 px-4 py-2 flex items-center justify-end gap-2 shrink-0">
          {tab === "history" && (
            <button
              type="button"
              onClick={() => printElement(historyRef.current, `Riwayat Pembayaran ${invoice.invoice_no}`)}
              className="h-7 px-3 bg-emerald-600 hover:bg-emerald-700 text-white rounded font-bold text-[11px] inline-flex items-center gap-1.5 shadow-sm"
            >
              <Printer className="w-3.5 h-3.5" />
              Cetak Dokumen
            </button>
          )}
          <button
            type="button"
            onClick={onClose}
            className="h-7 px-3 border border-slate-300 rounded text-[11px] font-semibold text-slate-600 bg-white hover:bg-slate-100"
          >
            Tutup
          </button>
        </div>
      </div>
    </div>
  );
}

/** Lembar dokumen riwayat pembayaran satu faktur pembelian / penjualan. */
export function InvoicePaymentHistorySheet({ mode, invoiceId }: { mode: InvoiceDocMode; invoiceId: string }) {
  const cfg = CFG[mode];
  const isPurchase = mode === "purchase";
  const { data, isLoading } = useQuery({
    queryKey: [`${cfg.historyKey}-payment-history`, invoiceId],
    enabled: !!invoiceId,
    queryFn: async () => (await api.get(cfg.historyEndpoint(invoiceId))).data?.data,
  });

  const inv = data?.[cfg.historyKey];
  const items: any[] = data?.history || [];
  const party = isPurchase ? inv?.supplier : inv?.customer;
  const total = Number(inv?.total_amount) || 0;
  const remaining = Number(inv?.remaining_amount) || 0;
  const settled = Math.max(0, total - remaining);
  const lunas = remaining <= 0.01;
  const lowerDebt = cfg.debtLabel.toLowerCase();

  return (
    <div className="font-sans text-xs bg-white text-slate-900 select-text">
      {/* KOP */}
      <div className="flex items-center gap-3 pb-3 border-b-2 border-slate-900">
        <LogoBerkatJayaPharma className="w-14 h-14 shrink-0" />
        <div className="text-center flex-1">
          <h1 className="font-serif font-black text-base sm:text-lg tracking-wide text-slate-900 leading-tight">PT BERKAT JAYA PHARMA</h1>
          <p className="text-[10px] text-slate-800 font-medium leading-tight">Jl. Karya Baru No. 43 Pontianak Selatan</p>
          <p className="text-[9.5px] text-slate-700 leading-tight">Telp: 0561-572028/0561-8178650 Fax: 0561-572028</p>
          <p className="text-[9.5px] text-slate-700 leading-tight">NPWP: 83.957.195.7-701.000 Izin PBF: 81201151705760001</p>
          <p className="text-[9.5px] text-slate-700 leading-tight">E-mail: BerkatJP@gmail.com</p>
        </div>
      </div>

      {isLoading || !inv ? (
        <div className="py-16 text-center text-slate-400">{isLoading ? "Memuat riwayat pembayaran..." : "Data faktur tidak ditemukan."}</div>
      ) : (
        <>
          <div className="pt-4 pb-2 text-center">
            <h2 className="text-base sm:text-lg font-bold tracking-tight uppercase">Riwayat Pembayaran {cfg.debtLabel}</h2>
            <p className="text-[11px] text-slate-500 font-mono">{inv.invoice_no}</p>
          </div>

          <div className="grid grid-cols-2 gap-x-6 gap-y-1 text-[11.5px] border-y border-slate-200 py-2 my-2">
            <Info label={cfg.partyLabel} value={party ? `${party.name}${party.code ? ` (${party.code})` : ""}` : "-"} />
            <Info label="Tanggal Faktur" value={formatDate(inv.date)} />
            <Info label={cfg.refLabel} value={(isPurchase ? inv.pbf_invoice_no : inv.customer_sp_number) || "-"} />
            <Info label="Jatuh Tempo" value={inv.due_date ? formatDate(inv.due_date) : "-"} />
            {isPurchase && <Info label="No. Faktur Pajak" value={inv.tax_invoice_no || "-"} />}
            <Info label="Gudang" value={inv.warehouse?.name || "-"} />
          </div>

          <div className="mt-3 border border-slate-300 rounded-lg overflow-hidden">
            <div className="flex items-center justify-between gap-2 px-3 py-1.5 bg-slate-50 border-b border-slate-300">
              <span className="font-bold">Rincian Pembayaran</span>
              {lunas ? (
                <span className="px-2 py-0.5 rounded text-[10.5px] font-bold bg-[#ecfdf5] text-[#059669] border border-[#a7f3d0]">Lunas</span>
              ) : (
                <span className="px-2 py-0.5 rounded text-[10.5px] font-bold bg-[#fffbeb] text-[#d97706] border border-[#fde68a]">Belum Lunas</span>
              )}
            </div>
            <table className="w-full text-[11px] border-collapse">
              <thead className="bg-white text-slate-600">
                <tr className="border-b border-slate-200">
                  <th className="px-2 py-1 text-left w-8">No</th>
                  <th className="px-2 py-1 text-left">Tanggal</th>
                  <th className="px-2 py-1 text-left">No Transaksi</th>
                  <th className="px-2 py-1 text-left">Keterangan</th>
                  <th className="px-2 py-1 text-left">Cara Bayar / Akun</th>
                  <th className="px-2 py-1 text-right">Jumlah</th>
                </tr>
              </thead>
              <tbody>
                {items.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="px-2 py-3 text-center text-slate-400">Belum ada pembayaran tercatat.</td>
                  </tr>
                ) : (
                  items.map((it, i) => (
                    <tr key={it.id || i} className="border-b border-slate-100">
                      <td className="px-2 py-1">{i + 1}</td>
                      <td className="px-2 py-1">{formatDate(it.date)}</td>
                      <td className="px-2 py-1 font-mono">{it.trx_no}</td>
                      <td className="px-2 py-1">{it.category}</td>
                      <td className="px-2 py-1">{[it.payment_method, it.account_name].filter(Boolean).join(" • ") || "-"}</td>
                      <td className="px-2 py-1 text-right font-mono">{formatCurrency(Number(it.amount) || 0)}</td>
                    </tr>
                  ))
                )}
              </tbody>
              <tfoot className="text-[11.5px]">
                <tr className="border-t border-slate-300">
                  <td colSpan={5} className="px-2 py-1 text-right text-slate-600">Total faktur</td>
                  <td className="px-2 py-1 text-right font-mono">{formatCurrency(total)}</td>
                </tr>
                <tr>
                  <td colSpan={5} className="px-2 py-1 text-right text-slate-600">Total terbayar / dipotong</td>
                  <td className="px-2 py-1 text-right font-mono">{formatCurrency(settled)}</td>
                </tr>
                <tr className="font-bold">
                  <td colSpan={5} className="px-2 py-1 text-right">Sisa {lowerDebt}</td>
                  <td className={`px-2 py-1 text-right font-mono ${lunas ? "text-[#059669]" : "text-rose-600"}`}>{formatCurrency(remaining)}</td>
                </tr>
              </tfoot>
            </table>
          </div>

          <div className="mt-10 pt-4 border-t border-slate-200 grid grid-cols-3 gap-2 text-center text-[10px] text-slate-700 break-inside-avoid">
            <div>
              <p className="font-semibold text-slate-800">Admin / Pembuat</p>
              <div className="h-14" />
              <p className="font-bold text-slate-900 border-t border-slate-300 pt-1">
                ( {inv.user?.full_name || inv.user?.username || "...................."} )
              </p>
            </div>
            <div>
              <p className="font-semibold text-slate-800">Bagian Keuangan</p>
              <div className="h-14" />
              <p className="font-bold text-slate-900 border-t border-slate-300 pt-1">( .................... )</p>
            </div>
            <div>
              <p className="font-semibold text-slate-800">{cfg.partyLabel}</p>
              <div className="h-14" />
              <p className="font-bold text-slate-900 border-t border-slate-300 pt-1">( {party?.name || "...................."} )</p>
            </div>
          </div>
        </>
      )}
    </div>
  );
}

function Info({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex gap-2 min-w-0">
      <span className="text-slate-500 w-32 shrink-0">{label}</span>
      <span className="font-semibold text-slate-900 truncate">: {value}</span>
    </div>
  );
}

/**
 * Ringkasan potongan atas faktur (potong retur & potongan/keringanan saat Bayar Hutang/Piutang).
 * Tidak dirender bila faktur tidak punya potongan.
 */
export function InvoiceDeductionsPanel({ mode, invoiceId }: { mode: InvoiceDocMode; invoiceId: string }) {
  const cfg = CFG[mode];
  const isPurchase = mode === "purchase";
  const { data } = useQuery({
    queryKey: [`${cfg.historyKey}-payment-history`, invoiceId],
    enabled: !!invoiceId,
    queryFn: async () => (await api.get(cfg.historyEndpoint(invoiceId))).data?.data,
  });

  const rows: any[] = (data?.history || []).filter(
    (h: any) => (h.payment_method === "RETUR" || h.payment_method === "POTONGAN") && Number(h.amount) > 0
  );
  if (rows.length === 0) return null;

  const totalRetur = rows.filter((r) => r.payment_method === "RETUR").reduce((t, r) => t + Number(r.amount), 0);
  const totalDisc = rows.filter((r) => r.payment_method === "POTONGAN").reduce((t, r) => t + Number(r.amount), 0);
  const returnHref = (id: string) => (isPurchase ? `/purchasing/returns/${id}` : `/sales/returns/${id}`);

  return (
    <div className="shrink-0 border border-amber-300 rounded bg-amber-50/70 text-[11px] overflow-hidden">
      <div className="flex flex-wrap items-center justify-between gap-2 px-2 py-0.5 bg-amber-100 border-b border-amber-200 font-bold text-amber-900">
        <span>Potongan {cfg.debtLabel}</span>
        <span className="flex flex-wrap gap-3 font-semibold">
          {totalRetur > 0 && (
            <span>
              Retur: <b className="font-mono">{formatCurrency(totalRetur)}</b>
            </span>
          )}
          {totalDisc > 0 && (
            <span>
              Potongan Bayar: <b className="font-mono">{formatCurrency(totalDisc)}</b>
            </span>
          )}
          <span>
            Total Potongan: <b className="font-mono text-rose-700">{formatCurrency(totalRetur + totalDisc)}</b>
          </span>
        </span>
      </div>
      <div className="max-h-24 overflow-auto">
        <table className="w-full text-left whitespace-nowrap">
          <thead className="text-[10px] text-amber-800 bg-amber-50 sticky top-0">
            <tr>
              <th className="py-0.5 px-2 w-6 text-center">No</th>
              <th className="py-0.5 px-2">Jenis</th>
              <th className="py-0.5 px-2">No. Retur</th>
              <th className="py-0.5 px-2">No. Bayar {cfg.debtLabel}</th>
              <th className="py-0.5 px-2">Tanggal</th>
              <th className="py-0.5 px-2">Keterangan</th>
              <th className="py-0.5 px-2 text-right">Nilai</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-amber-100 text-slate-700">
            {rows.map((r, i) => {
              const isRetur = r.payment_method === "RETUR";
              const returnNo = isRetur ? String(r.category || "").replace(/^Potong Retur\s*/, "") : "";
              const payNo = r.trx_no && r.trx_no !== returnNo ? r.trx_no : "-";
              return (
                <tr key={`${r.id || "x"}-${i}`}>
                  <td className="py-0.5 px-2 text-center text-slate-400">{i + 1}</td>
                  <td className="py-0.5 px-2">
                    <span
                      className={`px-1.5 rounded text-[10px] font-semibold ${
                        isRetur ? "bg-amber-200 text-amber-900" : "bg-emerald-100 text-emerald-800"
                      }`}
                    >
                      {isRetur ? "Potong Retur" : `Potongan ${cfg.debtLabel}`}
                    </span>
                  </td>
                  <td className="py-0.5 px-2 font-mono font-semibold">
                    {isRetur && r.id ? (
                      <Link href={returnHref(r.id)} className="text-sky-700 hover:underline">
                        {returnNo}
                      </Link>
                    ) : (
                      "-"
                    )}
                  </td>
                  <td className="py-0.5 px-2 font-mono">{payNo}</td>
                  <td className="py-0.5 px-2 text-slate-600">{formatDate(r.date)}</td>
                  <td className="py-0.5 px-2 text-slate-500 max-w-[260px] truncate" title={r.notes || ""}>
                    {r.notes || "-"}
                  </td>
                  <td className="py-0.5 px-2 text-right font-mono font-bold text-rose-700">{formatCurrency(Number(r.amount))}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
