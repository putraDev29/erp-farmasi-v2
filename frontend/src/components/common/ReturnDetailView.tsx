"use client";

import React, { useRef, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { ChevronLeft, FolderOpen, Undo2, History, Wallet, X, FileText, Printer } from "lucide-react";
import { api, formatCurrency, formatDate } from "@/lib/api";
import { UploadedDocumentsPanel, type DocumentEntityRef } from "@/components/common/PaymentDocumentsModal";
import { ReturnItemsTable, type ReturnMode } from "@/components/common/ReturnItemsModal";
import { ReturnSlipDocument } from "@/components/common/ReturnSlipDocument";
import { printElement } from "@/components/common/printElement";
import { PaymentHistorySheet } from "@/components/common/PaymentHistoryDocModal";


const CFG = {
  purchase: {
    endpoint: (id: string) => `/purchases/returns/${id}`,
    crumb: "PEMBELIAN · RETUR",
    title: "Detail Retur Pembelian",
    partyLabel: "Supplier",
    debtLabel: "Hutang",
    invoiceDocLabel: "Dokumen Pembelian",
    invoiceEntityType: "purchase" as const,
    returnEntityType: "purchase_return" as const,
    paymentDocLabel: "Bayar Hutang",
  },
  sales: {
    endpoint: (id: string) => `/sales/returns/${id}`,
    crumb: "PENJUALAN · RETUR",
    title: "Detail Retur Penjualan",
    partyLabel: "Pelanggan",
    debtLabel: "Piutang",
    invoiceDocLabel: "Dokumen Penjualan",
    invoiceEntityType: "sale" as const,
    returnEntityType: "sales_return" as const,
    paymentDocLabel: "Bayar Piutang",
  },
};

const STATUS_LABEL: Record<string, string> = {
  DRAFT: "Draft",
  VERIFIKASI_GUDANG: "Verifikasi Gudang",
  DISETUJUI_ADMIN: "Disetujui Admin",
  DALAM_PENGIRIMAN: "Dalam Pengiriman",
  MENUNGGU_KONFIRMASI_PBF: "Menunggu Konfirmasi PBF",
  BARANG_DITERIMA: "Barang Diterima",
  SELESAI: "Selesai",
  DITOLAK: "Ditolak",
  CANCELLED: "Dibatalkan",
};
const label = (s?: string) => (s ? STATUS_LABEL[s] || s.replace(/_/g, " ") : "-");

type Overlay = "docs" | "history" | null;
type DocTab = "slip" | "returnDocs" | "invoiceDocs" | "payHistory";

/** Halaman detail retur pembelian / penjualan: header, item retur, penyelesaian & dokumen terkait. */
export function ReturnDetailView({ mode, id }: { mode: ReturnMode; id: string }) {
  const cfg = CFG[mode];
  const router = useRouter();
  const [overlay, setOverlay] = useState<Overlay>(null);
  const [docTab, setDocTab] = useState<DocTab>("slip");
  const slipRef = useRef<HTMLDivElement>(null);
  const payHistRef = useRef<HTMLDivElement>(null);

  const { data: ret, isLoading } = useQuery({
    queryKey: ["return-detail", mode, id],
    enabled: !!id,
    queryFn: async () => (await api.get(cfg.endpoint(id))).data?.data,
  });

  const goBack = () => {
    if (typeof window !== "undefined" && window.history.length > 1) router.back();
    else router.push(mode === "purchase" ? "/purchasing/returns" : "/sales/returns");
  };

  const BackChevron = (
    <button
      type="button"
      onClick={goBack}
      className="p-1 -ml-1 hover:bg-slate-200 rounded text-slate-600 transition shrink-0"
      title="Kembali"
    >
      <ChevronLeft className="w-4 h-4" />
    </button>
  );

  const BackBtn = (
    <button
      type="button"
      onClick={goBack}
      className="h-7 px-3 bg-white hover:bg-slate-200 text-slate-600 border border-slate-300 rounded text-[11px] font-semibold inline-flex items-center gap-1 transition cursor-pointer"
    >
      <ChevronLeft className="w-3.5 h-3.5" />
      Kembali
    </button>
  );

  if (isLoading || !ret) {
    return (
      <div className="flex flex-col h-full min-h-0 bg-white text-slate-900">
        <div className="shrink-0 flex items-center justify-between px-4 py-2 bg-slate-100 border-b border-slate-300">
          <div className="flex items-center gap-1.5">
            {BackChevron}
            <div>
              <div className="text-[9.5px] text-slate-400 font-semibold uppercase tracking-widest">{cfg.crumb}</div>
              <div className="font-bold text-sm text-slate-800">{cfg.title}</div>
            </div>
          </div>
          {BackBtn}
        </div>
        <div className="flex-1 flex items-center justify-center text-sm text-slate-500 py-16">
          {isLoading ? "Memuat detail retur..." : "Data retur tidak ditemukan."}
        </div>
      </div>
    );
  }

  const isPurchase = mode === "purchase";
  const party = isPurchase ? ret.supplier : ret.customer;
  const source = isPurchase ? ret.purchase : ret.sale;
  const sourceRef = isPurchase ? source?.pbf_invoice_no : source?.pbf_origin_invoice_no;
  const items: any[] = ret.items || [];
  const logs: any[] = [...(ret.status_logs || [])].sort(
    (a, b) => new Date(a.created_at).getTime() - new Date(b.created_at).getTime()
  );
  const payment = isPurchase ? ret.supplier_payment : ret.customer_payment;
  const paymentId: string | null =
    (isPurchase ? ret.supplier_payment_id : ret.customer_payment_id) || payment?.id || null;

  // Rincian potong hutang/piutang (data lama: satu faktur lewat settled_*_id)
  const cutKey = isPurchase ? "purchase" : "sale";
  type Cut = { id: string; invoiceNo: string; refNo: string; date: string; amount: number; payNo: string; at: string };
  let cuts: Cut[] = (ret.debt_cuts || []).map((c: any) => ({
    id: String(c[`${cutKey}_id`]),
    invoiceNo: c[cutKey]?.invoice_no || "",
    refNo: (isPurchase ? c[cutKey]?.pbf_invoice_no : c[cutKey]?.customer_sp_number) || "",
    date: c[cutKey]?.date || "",
    amount: Number(c.amount) || 0,
    payNo: c.payment_no || "",
    at: c.created_at || "",
  }));
  const legacyId = isPurchase ? ret.settled_purchase_id : ret.settled_sale_id;
  const settledInv = isPurchase ? ret.settled_purchase : ret.settled_sale;
  const isCut = ret.settlement_type === (isPurchase ? "POTONG_HUTANG" : "POTONG_PIUTANG");
  if (cuts.length === 0 && isCut && legacyId) {
    const inv = settledInv || (String(legacyId) === String(source?.id) ? source : null);
    cuts = [
      {
        id: String(legacyId),
        invoiceNo: inv?.invoice_no || "",
        refNo: (isPurchase ? inv?.pbf_invoice_no : "") || "",
        date: inv?.date || "",
        amount: Number(ret.debt_deduction_amount) || Number(ret.total_amount) || 0,
        payNo: "",
        at: "",
      },
    ];
  }
  const cutHref = (cid: string) => (isPurchase ? `/purchasing/invoices/${cid}` : `/sales/invoices/${cid}/edit`);
  const isSettled = ret.settlement_status === "SETTLED";
  const isPartial = ret.settlement_status === "PARTIAL";
  const hasSettlement = isSettled || isPartial;
  const settleRemaining = Number(ret.settle_remaining) || 0;
  const refundAmt = Number(ret.refund_amount) || 0;
  const cashLabel = ret.cash_account ? `${ret.cash_account.code} - ${ret.cash_account.name}` : "";

  // Dokumen faktur: faktur asal + faktur yang dipotong
  const invoiceEntities: DocumentEntityRef[] = [];
  const seen = new Set<string>();
  const pushInvoice = (eid: string | undefined, no: string, sub?: string) => {
    if (!eid || seen.has(eid)) return;
    seen.add(eid);
    invoiceEntities.push({ entityType: cfg.invoiceEntityType, entityId: eid, label: no, sublabel: sub });
  };
  if (source?.id) pushInvoice(String(source.id), source.invoice_no, ["Faktur asal", sourceRef].filter(Boolean).join(" • "));
  cuts.forEach((c) => pushInvoice(c.id, c.invoiceNo, `Dipotong retur ${formatCurrency(c.amount)}`));

  const returnEntities: DocumentEntityRef[] = [
    {
      entityType: cfg.returnEntityType,
      entityId: String(ret.id),
      label: ret.return_no,
      sublabel: `${formatCurrency(Number(ret.total_amount) || 0)} • ${formatDate(ret.date)}`,
    },
  ];

  return (
    <div className="flex flex-col h-full min-h-0 bg-white text-slate-900 text-xs">
      {/* Header */}
      <div className="shrink-0 flex items-center justify-between px-4 py-2 bg-slate-100 border-b border-slate-300">
        <div className="flex items-center gap-1.5">
          {BackChevron}
          <div>
            <div className="text-[9.5px] text-slate-400 font-semibold uppercase tracking-widest">{cfg.crumb}</div>
            <div className="font-bold text-sm text-slate-800 flex items-center gap-2">
              {cfg.title}
              <span className="font-mono text-emerald-700 text-sm">{ret.return_no}</span>
            </div>
          </div>
        </div>
        {BackBtn}
      </div>

      {/* Field header */}
      <div className="shrink-0 grid grid-cols-2 md:grid-cols-4 gap-x-4 gap-y-1.5 px-4 py-2.5 border-b border-slate-200 bg-white text-[11px]">
        <FieldBox label="No Retur" value={ret.return_no} mono />
        <FieldBox label="Tanggal" value={formatDate(ret.date)} />
        <FieldBox label={cfg.partyLabel} value={party ? `${party.code ? party.code + " - " : ""}${party.name}` : "-"} />
        <FieldBox label="Faktur Asal" value={source?.invoice_no || "-"} mono />
        <FieldBox label="Gudang" value={ret.warehouse?.name || "-"} />
        <FieldBox label="Status Retur" value={label(ret.status)} />
        <FieldBox
          label="Status Keuangan"
          value={
            isSettled
              ? "Sudah Diselesaikan"
              : isPartial
              ? `Terpakai Sebagian (Sisa ${formatCurrency(settleRemaining)})`
              : "Menunggu Penyelesaian"
          }
        />
        <FieldBox label={`No. ${cfg.paymentDocLabel}`} value={payment?.payment_no || "-"} mono />
        <div className="col-span-2 md:col-span-4">
          <FieldBox label="Alasan / Keterangan" value={ret.reason || "-"} />
        </div>
      </div>

      {/* Tabel */}
      <div className="flex-1 min-h-0 overflow-auto">
        <ReturnItemsTable items={items} sourceMode={mode} />

        {/* Penyelesaian */}
        <div className="border-t-2 border-amber-400">
          <div className="bg-amber-50 border-b border-amber-200 px-3 py-1 font-bold text-[11px] text-amber-900 flex items-center gap-1.5">
            <Wallet className="w-3 h-3" />
            Penyelesaian Keuangan Retur
          </div>
          {!hasSettlement ? (
            <div className="px-3 py-2 text-[11px] text-slate-500">
              Retur belum diselesaikan. Selesaikan lewat menu {cfg.paymentDocLabel} (potong {cfg.debtLabel.toLowerCase()} atau
              kas).
            </div>
          ) : (
            <table className="w-full text-[11px] text-left border-collapse whitespace-nowrap">
              <thead className="bg-[#fffbeb] text-amber-800 font-bold border-b border-amber-200 text-[10.5px]">
                <tr>
                  <th className="py-1 px-2 border-r border-amber-100 w-8 text-center">No</th>
                  <th className="py-1 px-2 border-r border-amber-100">Cara Penyelesaian</th>
                  <th className="py-1 px-2 border-r border-amber-100">
                    {isPurchase ? "No Transaksi Hutang Dipotong" : "No Transaksi Piutang Dipotong"}
                  </th>
                  <th className="py-1 px-2 border-r border-amber-100">No. {cfg.paymentDocLabel}</th>
                  <th className="py-1 px-2 border-r border-amber-100">Tanggal</th>
                  <th className="py-1 px-2 text-right">Nilai</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-amber-50 text-slate-700">
                {cuts.length > 0 ? (
                  cuts.map((c, i) => (
                    <tr key={c.id + i} className="hover:bg-amber-50/60">
                      <td className="py-0.5 px-2 border-r border-amber-100 text-center text-slate-400">{i + 1}</td>
                      <td className="py-0.5 px-2 border-r border-amber-100">
                        <span className="px-1.5 py-0.5 rounded bg-emerald-100 text-emerald-800 font-semibold text-[10px]">
                          Potong {cfg.debtLabel}
                        </span>
                      </td>
                      <td className="py-0.5 px-2 border-r border-amber-100 font-mono font-semibold">
                        {c.id && c.invoiceNo ? (
                          <Link
                            href={cutHref(c.id)}
                            className="text-sky-700 hover:text-sky-900 hover:underline"
                            title={[c.refNo && `Ref: ${c.refNo}`, c.date && `Tgl: ${formatDate(c.date)}`]
                              .filter(Boolean)
                              .join(" • ") || "Buka detail transaksi"}
                          >
                            {c.invoiceNo}
                          </Link>
                        ) : (
                          <span className="text-slate-400 font-sans font-normal italic">Tidak ditemukan</span>
                        )}
                        {c.refNo && <span className="ml-1.5 text-slate-500 font-normal">({c.refNo})</span>}
                      </td>
                      <td className="py-0.5 px-2 border-r border-amber-100 font-mono text-slate-700">
                        {c.payNo || payment?.payment_no || "-"}
                      </td>
                      <td className="py-0.5 px-2 border-r border-amber-100 text-slate-600">
                        {formatDate(c.at || ret.settled_at || "")}
                      </td>
                      <td className="py-0.5 px-2 text-right font-mono font-bold text-amber-800">{formatCurrency(c.amount)}</td>
                    </tr>
                  ))
                ) : null}
                {cuts.length > 0 && refundAmt > 0.01 && (
                  <tr>
                    <td className="py-0.5 px-2 border-r border-amber-100 text-center text-slate-400">{cuts.length + 1}</td>
                    <td className="py-0.5 px-2 border-r border-amber-100">
                      <span className="px-1.5 py-0.5 rounded bg-sky-100 text-sky-800 font-semibold text-[10px]">
                        {isPurchase ? "Kas Masuk" : "Kas Keluar"} {cashLabel}
                      </span>
                    </td>
                    <td className="py-0.5 px-2 border-r border-amber-100 text-slate-400">-</td>
                    <td className="py-0.5 px-2 border-r border-amber-100 font-mono text-slate-700">{payment?.payment_no || "-"}</td>
                    <td className="py-0.5 px-2 border-r border-amber-100 text-slate-600">{formatDate(ret.settled_at || "")}</td>
                    <td className="py-0.5 px-2 text-right font-mono font-bold text-amber-800">{formatCurrency(refundAmt)}</td>
                  </tr>
                )}
                {cuts.length > 0 ? null : (
                  <tr>
                    <td className="py-0.5 px-2 border-r border-amber-100 text-center text-slate-400">1</td>
                    <td className="py-0.5 px-2 border-r border-amber-100">
                      <span className="px-1.5 py-0.5 rounded bg-sky-100 text-sky-800 font-semibold text-[10px]">
                        {isPurchase ? "Kas Masuk" : "Kas Keluar"} {cashLabel}
                      </span>
                    </td>
                    <td className="py-0.5 px-2 border-r border-amber-100 text-slate-400">-</td>
                    <td className="py-0.5 px-2 border-r border-amber-100 font-mono text-slate-700">{payment?.payment_no || "-"}</td>
                    <td className="py-0.5 px-2 border-r border-amber-100 text-slate-600">{formatDate(ret.settled_at || "")}</td>
                    <td className="py-0.5 px-2 text-right font-mono font-bold text-amber-800">
                      {formatCurrency(refundAmt || Number(ret.total_amount) || 0)}
                    </td>
                  </tr>
                )}
                {isPartial && settleRemaining > 0.01 && (
                  <tr className="bg-amber-50/70">
                    <td className="py-0.5 px-2 border-r border-amber-100" />
                    <td colSpan={4} className="py-0.5 px-2 border-r border-amber-100 text-amber-800 font-semibold">
                      Sisa nilai retur belum terpakai — tetap muncul di menu {cfg.paymentDocLabel} untuk pembayaran berikutnya
                    </td>
                    <td className="py-0.5 px-2 text-right font-mono font-bold text-amber-700">{formatCurrency(settleRemaining)}</td>
                  </tr>
                )}
              </tbody>
            </table>
          )}
        </div>
      </div>

      {/* Footer */}
      <div className="shrink-0 border-t border-slate-200 bg-[#f8fafc] px-3 py-1.5 flex flex-wrap items-center justify-between gap-2 text-[11px]">
        <div className="flex flex-wrap items-center gap-1">
          <button
            type="button"
            onClick={() => {
              setDocTab("slip");
              setOverlay("docs");
            }}
            className="h-6 px-2.5 bg-emerald-600 hover:bg-emerald-700 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-xs transition active:scale-95"
          >
            <FolderOpen className="w-3.5 h-3.5" />
            Dokumen
          </button>
          <button
            type="button"
            onClick={() => setOverlay("history")}
            className="h-6 px-2.5 bg-[#0284c7] hover:bg-[#0369a1] text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-xs transition active:scale-95"
          >
            <History className="w-3.5 h-3.5" />
            Riwayat Retur
          </button>
        </div>
        <div className="flex flex-wrap items-center gap-3 text-[11px]">
          <span>
            Jumlah Item: <b className="font-mono text-slate-700">{items.length}</b>
          </span>
          <span className="px-2 py-0.5 rounded bg-amber-50 border border-amber-200 text-amber-900 font-semibold">
            Nilai Retur: <b className="font-mono">{formatCurrency(Number(ret.total_amount) || 0)}</b>
          </span>
          <button
            type="button"
            onClick={goBack}
            className="h-6 px-3 border border-slate-300 rounded text-[11px] font-semibold text-slate-600 bg-white hover:bg-slate-100"
          >
            Tutup
          </button>
        </div>
      </div>

      {overlay === "docs" && (
        <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/50 p-2 sm:p-4" onMouseDown={() => setOverlay(null)}>
          <div
            onMouseDown={(e) => e.stopPropagation()}
            className="bg-white rounded-xl shadow-2xl border-2 border-slate-400 w-full max-w-4xl flex flex-col h-[90vh] text-slate-900 overflow-hidden"
          >
            {/* Header */}
            <div className="flex items-center justify-between px-4 py-2.5 bg-slate-50 border-b border-slate-200 shrink-0">
              <div className="flex items-center gap-2 min-w-0">
                <FolderOpen className="w-4 h-4 text-emerald-600 shrink-0" />
                <div className="min-w-0">
                  <div className="font-bold text-xs text-slate-800 truncate">Dokumen Retur — {ret.return_no}</div>
                  {party && (
                    <div className="text-[10.5px] text-slate-500 truncate">
                      {cfg.partyLabel}: {party.name}
                    </div>
                  )}
                </div>
              </div>
              <button
                type="button"
                onClick={() => setOverlay(null)}
                className="p-1 hover:bg-slate-200 text-slate-600 rounded transition cursor-pointer"
                title="Tutup"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            {/* Tabs */}
            <div className="shrink-0 flex gap-1 px-3 pt-2 border-b border-slate-300 bg-white text-[11px] font-semibold">
              {(
                [
                  { key: "slip", label: "Bukti Retur", icon: FileText },
                  { key: "returnDocs", label: "Dokumen Retur", icon: Undo2 },
                  { key: "invoiceDocs", label: cfg.invoiceDocLabel, icon: FolderOpen },
                  { key: "payHistory", label: `Riwayat Pembayaran ${cfg.debtLabel}`, icon: Wallet },
                ] as const
              ).map((t) => {
                const Icon = t.icon;
                const active = docTab === t.key;
                return (
                  <button
                    key={t.key}
                    type="button"
                    onClick={() => setDocTab(t.key)}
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
            {docTab === "slip" ? (
              <div className="flex-1 min-h-0 overflow-y-auto p-4 bg-slate-50">
                <div ref={slipRef}>
                  <ReturnSlipDocument mode={mode} ret={ret} />
                </div>
              </div>
            ) : docTab === "payHistory" ? (
              <div className="flex-1 min-h-0 overflow-y-auto p-4 bg-slate-50">
                {paymentId ? (
                  <div ref={payHistRef} className="bg-white border border-slate-200 rounded-xl p-6">
                    <PaymentHistorySheet mode={mode} paymentId={paymentId} />
                  </div>
                ) : (
                  <div className="py-16 text-center text-slate-500 text-xs">
                    Retur ini belum diselesaikan lewat transaksi {cfg.paymentDocLabel}, jadi belum ada dokumen riwayat
                    pembayaran.
                  </div>
                )}
              </div>
            ) : docTab === "returnDocs" ? (
              <UploadedDocumentsPanel key="returnDocs" entities={returnEntities} />
            ) : (
              <UploadedDocumentsPanel
                key="invoiceDocs"
                entities={invoiceEntities}
                emptyText="Retur ini tidak memiliki faktur terkait."
              />
            )}

            {/* Footer */}
            <div className="bg-slate-50 border-t border-slate-200 px-4 py-2 flex items-center justify-end gap-2 shrink-0">
              {docTab === "slip" && (
                <button
                  type="button"
                  onClick={() => printElement(slipRef.current, `Bukti Retur ${ret.return_no}`)}
                  className="h-7 px-3 bg-rose-600 hover:bg-rose-700 text-white rounded font-bold text-[11px] inline-flex items-center gap-1.5 shadow-sm"
                >
                  <Printer className="w-3.5 h-3.5" />
                  Cetak Dokumen Retur
                </button>
              )}
              {docTab === "payHistory" && paymentId && (
                <button
                  type="button"
                  onClick={() => printElement(payHistRef.current, `Riwayat Pembayaran ${payment?.payment_no || ""}`)}
                  className="h-7 px-3 bg-emerald-600 hover:bg-emerald-700 text-white rounded font-bold text-[11px] inline-flex items-center gap-1.5 shadow-sm"
                >
                  <Printer className="w-3.5 h-3.5" />
                  Cetak Dokumen
                </button>
              )}
              <button
                type="button"
                onClick={() => setOverlay(null)}
                className="h-7 px-3 border border-slate-300 rounded text-[11px] font-semibold text-slate-600 bg-white hover:bg-slate-100"
              >
                Tutup
              </button>
            </div>
          </div>
        </div>
      )}
      {overlay === "history" && (
        <div className="fixed inset-0 z-[70] flex items-center justify-center bg-black/50 p-4" onMouseDown={() => setOverlay(null)}>
          <div
            onMouseDown={(e) => e.stopPropagation()}
            className="w-[720px] max-w-full max-h-[80vh] flex flex-col bg-white rounded-lg shadow-2xl border-2 border-slate-500 overflow-hidden text-xs"
          >
            <div className="shrink-0 flex items-center justify-between px-4 py-2 bg-[#0284c7] text-white">
              <div className="font-bold text-sm flex items-center gap-1.5">
                <History className="w-4 h-4" />
                Riwayat Retur — <span className="font-mono">{ret.return_no}</span>
              </div>
              <button type="button" onClick={() => setOverlay(null)} className="p-1 rounded hover:bg-white/20">
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="flex-1 min-h-0 overflow-auto">
              <table className="w-full text-[11px] text-left border-collapse">
                <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 text-[10.5px]">
                  <tr>
                    <th className="py-1 px-2 border-r border-slate-200 whitespace-nowrap">Waktu</th>
                    <th className="py-1 px-2 border-r border-slate-200">Aksi</th>
                    <th className="py-1 px-2 border-r border-slate-200">Status</th>
                    <th className="py-1 px-2 border-r border-slate-200">Oleh</th>
                    <th className="py-1 px-2">Catatan</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 text-slate-700">
                  {logs.length === 0 ? (
                    <tr>
                      <td colSpan={5} className="py-6 text-center text-slate-400">
                        Belum ada riwayat.
                      </td>
                    </tr>
                  ) : (
                    logs.map((l, i) => (
                      <tr key={l.id || i} className="align-top">
                        <td className="py-1 px-2 border-r border-slate-100 whitespace-nowrap text-slate-600">{formatDate(l.created_at)}</td>
                        <td className="py-1 px-2 border-r border-slate-100 font-semibold">{(l.action || "-").replace(/_/g, " ")}</td>
                        <td className="py-1 px-2 border-r border-slate-100">{label(l.status)}</td>
                        <td className="py-1 px-2 border-r border-slate-100">{l.user?.full_name || l.user?.username || "-"}</td>
                        <td className="py-1 px-2 text-slate-600">{l.notes || "-"}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
            <div className="shrink-0 flex justify-end px-4 py-2 border-t border-slate-200 bg-[#f8fafc]">
              <button
                type="button"
                onClick={() => setOverlay(null)}
                className="h-7 px-3 border border-slate-300 rounded text-[11px] font-semibold text-slate-600 bg-white hover:bg-slate-100"
              >
                Tutup
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function FieldBox({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div>
      <div className="text-[9.5px] text-slate-500 font-semibold mb-0.5 uppercase tracking-wide">{label}</div>
      <div
        className={`bg-slate-50 border border-slate-200 rounded px-2 py-0.5 text-slate-800 font-semibold truncate ${mono ? "font-mono" : ""}`}
        title={value}
      >
        {value}
      </div>
    </div>
  );
}
