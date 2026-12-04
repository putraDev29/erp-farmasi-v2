"use client";

import React from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { returnDetailHref } from "@/components/common/ReturnItemsModal";
import { ChevronLeft, Undo2, History } from "lucide-react";
import { api, formatCurrency, formatDate } from "@/lib/api";
import {
  PAYMENT_MODE_CONFIG,
  methodLabel,
  normalizePayment,
  type NormalizedPayment,
  type PaymentLine,
  type PaymentMode,
} from "@/components/common/paymentDocs";
import { PaymentHistoryDocModal } from "@/components/common/PaymentHistoryDocModal";

export type PaymentOverlay = "history" | null;

/** Link ke halaman detail faktur / pesanan asal sebuah baris pembayaran. */
const lineHref = (l: PaymentLine): string | null => {
  if (!l.entityId) return null;
  switch (l.entityType) {
    case "purchase":
      return `/purchasing/invoices/${l.entityId}`;
    case "purchase_order":
      return `/purchasing/orders/${l.entityId}/edit`;
    case "sale":
      return `/sales/invoices/${l.entityId}/edit`;
    case "sales_order":
      return `/sales/orders/${l.entityId}/edit`;
    default:
      return null;
  }
};

export function usePaymentDetail(mode: PaymentMode, paymentId: string | null, enabled: boolean) {
  const cfg = PAYMENT_MODE_CONFIG[mode];
  const query = useQuery({
    queryKey: ["payment-detail", mode, paymentId],
    enabled: enabled && !!paymentId,
    queryFn: async () => (await api.get(cfg.detailEndpoint(paymentId!))).data?.data,
  });
  return { ...query, payment: normalizePayment(mode, query.data) };
}

interface PaymentViewerProps {
  mode: PaymentMode;
  paymentId: string | null;
  detailOpen: boolean;
  overlay: PaymentOverlay;
  onCloseDetail: () => void;
  onOpenOverlay: (o: Exclude<PaymentOverlay, null>) => void;
  onCloseOverlay: () => void;
}

export function PaymentViewer({
  mode,
  paymentId,
  detailOpen,
  overlay,
  onCloseDetail,
  onOpenOverlay,
  onCloseOverlay,
}: PaymentViewerProps) {
  const { payment, isLoading } = usePaymentDetail(mode, paymentId, detailOpen || overlay !== null);

  return (
    <>
      {detailOpen && (
        <PaymentDetailBody
          mode={mode}
          payment={payment}
          isLoading={isLoading}
          onClose={onCloseDetail}
          onOpenOverlay={onOpenOverlay}
        />
      )}

      <PaymentHistoryDocModal
        isOpen={overlay === "history"}
        onClose={onCloseOverlay}
        mode={mode}
        paymentId={paymentId}
      />
    </>
  );
}

function PaymentDetailBody({
  mode,
  payment,
  isLoading,
  onClose,
  onOpenOverlay,
}: {
  mode: PaymentMode;
  payment: NormalizedPayment | null;
  isLoading: boolean;
  onClose: () => void;
  onOpenOverlay: (o: Exclude<PaymentOverlay, null>) => void;
}) {
  const cfg = PAYMENT_MODE_CONFIG[mode];
  const isPurchase = mode === "purchase";

  if (isLoading || !payment) {
    return (
      <div className="flex flex-col h-full min-h-0 bg-white text-slate-900">
        <div className="shrink-0 flex items-center justify-between px-4 py-2 bg-slate-100 border-b border-slate-300">
          <div>
            <div className="text-[9.5px] text-slate-400 font-semibold uppercase tracking-widest">
              {isPurchase ? "PEMBELIAN · KEUANGAN" : "PENJUALAN · KEUANGAN"}
            </div>
            <div className="font-bold text-sm text-slate-800">
              {isPurchase ? "Detail Bayar Hutang" : "Detail Bayar Piutang"}
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="h-7 px-3 bg-white hover:bg-slate-200 text-slate-600 border border-slate-300 rounded text-[11px] font-semibold inline-flex items-center gap-1 transition cursor-pointer"
          >
            <ChevronLeft className="w-3.5 h-3.5" />
            Kembali
          </button>
        </div>
        <div className="flex-1 flex items-center justify-center text-sm text-slate-500">
          {isLoading ? "Memuat detail pembayaran..." : "Data pembayaran tidak ditemukan."}
        </div>
      </div>
    );
  }

  const sumPaid = payment.lines.reduce((s, l) => s + l.paid, 0);
  const sumDisc = payment.lines.reduce((s, l) => s + l.discount, 0);
  const sumRet  = payment.lines.reduce((s, l) => s + l.returnAmount, 0);
  const totalRetur = payment.returns.reduce((s, r) => s + r.amount, 0);

  return (
    <div className="flex flex-col h-full min-h-0 bg-white text-slate-900 text-xs">

      {/* ── Breadcrumb-style header ── */}
      <div className="shrink-0 flex items-center justify-between px-4 py-2 bg-slate-100 border-b border-slate-300">
        <div>
          <div className="text-[9.5px] text-slate-400 font-semibold uppercase tracking-widest">
            {isPurchase ? "PEMBELIAN · KEUANGAN" : "PENJUALAN · KEUANGAN"}
          </div>
          <div className="font-bold text-sm text-slate-800 flex items-center gap-2">
            {isPurchase ? "Detail Bayar Hutang" : "Detail Bayar Piutang"}
            <span className="font-mono text-emerald-700 text-sm">{payment.paymentNo}</span>
          </div>
        </div>
        <button
          type="button"
          onClick={onClose}
          className="h-7 px-3 bg-white hover:bg-slate-200 text-slate-600 border border-slate-300 rounded text-[11px] font-semibold inline-flex items-center gap-1 transition cursor-pointer"
          title="Kembali ke Daftar"
        >
          <ChevronLeft className="w-3.5 h-3.5" />
          Kembali
        </button>
      </div>

      {/* ── Form header fields ── */}
      <div className="shrink-0 grid grid-cols-2 md:grid-cols-4 gap-x-4 gap-y-1.5 px-4 py-2.5 border-b border-slate-200 bg-white text-[11px]">
        <FieldBox label="No Transaksi" value={payment.paymentNo} mono />
        <FieldBox label="Tanggal" value={formatDate(payment.date)} />
        <FieldBox
          label={cfg.partyLabel}
          value={`${payment.partyCode ? payment.partyCode + " - " : ""}${payment.partyName}`}
        />
        <FieldBox label="Nomor" value={payment.checkNo || "-"} mono />
        <FieldBox label="Cara Bayar" value={methodLabel(payment)} />
        <FieldBox label="Kode Akun" value={payment.accountLabel || "-"} />
        <div className="col-span-2">
          <FieldBox label="Keterangan" value={payment.notes || "-"} />
        </div>
      </div>

      {/* ── Scrollable table area ── */}
      <div className="flex-1 min-h-0 overflow-auto">

        {/* Invoice / faktur table */}
        <table className="w-full text-[11px] text-left border-collapse whitespace-nowrap">
          <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 shadow-sm text-[10.5px]">
            <tr>
              <th className="py-1 px-2 border-r border-slate-200 w-8 text-center">No</th>
              <th className="py-1 px-2 border-r border-slate-200">No Transaksi</th>
              <th className="py-1 px-2 border-r border-slate-200">
                {isPurchase ? "No. Faktur Supplier" : "No SP Pelanggan"}
              </th>
              <th className="py-1 px-2 border-r border-slate-200">Tanggal</th>
              <th className="py-1 px-2 border-r border-slate-200 text-right">Total Tagihan</th>
              <th className="py-1 px-2 border-r border-slate-200 text-right">Pot</th>
              <th className="py-1 px-2 border-r border-slate-200 text-right">Retur</th>
              <th className="py-1 px-2 border-r border-slate-200 text-right">Jml Bayar (Rp)</th>
              <th className="py-1 px-2 text-right">Status Pelunasan</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100 text-slate-700">
            {payment.lines.length === 0 ? (
              <tr>
                <td colSpan={9} className="py-6 text-center text-slate-400">
                  Tidak ada faktur {cfg.debtLabel.toLowerCase()} pada transaksi ini.
                </td>
              </tr>
            ) : (
              payment.lines.map((l, i) => (
                <tr key={l.key} className="hover:bg-sky-50/40 h-6.5">
                  <td className="py-0.5 px-2 border-r border-slate-100 text-center text-slate-400">{i + 1}</td>
                  <td className="py-0.5 px-2 border-r border-slate-100 font-mono font-semibold text-slate-800">
                    {lineHref(l) ? (
                      <Link
                        href={lineHref(l)!}
                        className="text-sky-700 hover:text-sky-900 hover:underline"
                        title="Buka detail transaksi"
                      >
                        {l.invoiceNo}
                      </Link>
                    ) : (
                      l.invoiceNo
                    )}
                  </td>
                  <td className="py-0.5 px-2 border-r border-slate-100 font-mono text-slate-600">{l.refNo || "-"}</td>
                  <td className="py-0.5 px-2 border-r border-slate-100 text-slate-600">{formatDate(l.date || "")}</td>
                  <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono">{formatCurrency(l.invoiceTotal)}</td>
                  <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono text-slate-600">
                    {l.discount ? formatCurrency(l.discount) : "-"}
                  </td>
                  <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono text-amber-700">
                    {l.returnAmount ? formatCurrency(l.returnAmount) : "-"}
                  </td>
                  <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono font-bold text-emerald-700">
                    {formatCurrency(l.paid)}
                  </td>
                  <td className={`py-0.5 px-2 text-right font-mono font-semibold ${l.remaining > 0.01 ? "text-rose-600" : "text-emerald-700"}`}>
                    {l.remaining > 0.01 ? formatCurrency(l.remaining) : "Lunas"}
                  </td>
                </tr>
              ))
            )}
          </tbody>
          {payment.lines.length > 0 && (
            <tfoot className="bg-slate-50 font-bold border-t-2 border-slate-300 text-[10.5px]">
              <tr>
                <td colSpan={5} className="py-1 px-2 text-right text-slate-600">Total</td>
                <td className="py-1 px-2 text-right font-mono text-slate-700">
                  {sumDisc ? formatCurrency(sumDisc) : "-"}
                </td>
                <td className="py-1 px-2 text-right font-mono text-amber-700">
                  {sumRet ? formatCurrency(sumRet) : "-"}
                </td>
                <td className="py-1 px-2 text-right font-mono text-emerald-700">{formatCurrency(sumPaid)}</td>
                <td />
              </tr>
            </tfoot>
          )}
        </table>

        {/* Retur section */}
        {payment.returns.length > 0 && (
          <div className="border-t-2 border-amber-400">
            <div className="bg-amber-50 border-b border-amber-200 px-3 py-1 font-bold text-[11px] text-amber-900 flex items-center gap-1.5">
              <Undo2 className="w-3 h-3" />
              Retur yang Diselesaikan pada Pembayaran Ini
            </div>
            <table className="w-full text-[11px] text-left border-collapse whitespace-nowrap">
              <thead className="bg-[#fffbeb] text-amber-800 font-bold border-b border-amber-200 text-[10.5px]">
                <tr>
                  <th className="py-1 px-2 border-r border-amber-100 w-8 text-center">No</th>
                  <th className="py-1 px-2 border-r border-amber-100">No Retur</th>
                  <th className="py-1 px-2 border-r border-amber-100">Tanggal</th>
                  <th className="py-1 px-2 border-r border-amber-100">Cara Penyelesaian</th>
                  <th className="py-1 px-2 text-right">Nilai Retur</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-amber-50 text-slate-700">
                {payment.returns.map((r, i) => (
                  <tr key={r.id} className="hover:bg-amber-50/60 h-6.5">
                    <td className="py-0.5 px-2 border-r border-amber-100 text-center text-slate-400">{i + 1}</td>
                    <td className="py-0.5 px-2 border-r border-amber-100 font-mono font-semibold">
                      <Link
                        href={returnDetailHref(mode, r.id)}
                        className="text-sky-700 hover:text-sky-900 hover:underline"
                        title="Buka detail retur"
                      >
                        {r.returnNo}
                      </Link>
                    </td>
                    <td className="py-0.5 px-2 border-r border-amber-100 text-slate-600">{formatDate(r.date || "")}</td>
                    <td className="py-0.5 px-2 border-r border-amber-100">
                      {r.type === "POTONG" ? (
                        <span className="px-1.5 py-0.5 rounded bg-emerald-100 text-emerald-800 font-semibold text-[10px]">
                          Potong {cfg.debtLabel} {r.targetInvoiceNo || ""}
                        </span>
                      ) : (
                        <span className="px-1.5 py-0.5 rounded bg-sky-100 text-sky-800 font-semibold text-[10px]">
                          {isPurchase ? "Kas Masuk" : "Kas Keluar"} {r.cashAccountLabel || ""}
                        </span>
                      )}
                    </td>
                    <td className="py-0.5 px-2 text-right font-mono font-bold text-amber-800">
                      {formatCurrency(r.amount)}
                    </td>
                  </tr>
                ))}
              </tbody>
              <tfoot className="bg-amber-50 font-bold border-t border-amber-200 text-[10.5px]">
                <tr>
                  <td colSpan={4} className="py-1 px-2 text-right text-amber-800">Total Retur</td>
                  <td className="py-1 px-2 text-right font-mono text-amber-800">{formatCurrency(totalRetur)}</td>
                </tr>
              </tfoot>
            </table>
          </div>
        )}
      </div>

      {/* ── Footer: dokumen buttons + totals ── */}
      <div className="shrink-0 border-t border-slate-200 bg-[#f8fafc] px-3 py-1.5 flex flex-wrap items-center justify-between gap-2 text-[11px]">
        <div className="flex flex-wrap items-center gap-1">
          <button
            type="button"
            onClick={() => onOpenOverlay("history")}
            className="h-6 px-2.5 bg-[#0284c7] hover:bg-[#0369a1] text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-xs transition active:scale-95"
          >
            <History className="w-3.5 h-3.5" />
            Riwayat Pembayaran
          </button>
        </div>

        <div className="flex flex-wrap items-center gap-3 text-[11px]">
          {sumDisc > 0 && (
            <span>
              Total Potongan: <b className="font-mono text-slate-700">{formatCurrency(sumDisc)}</b>
            </span>
          )}
          {payment.ret > 0 && (
            <span>
              Total Retur: <b className="font-mono text-amber-700">{formatCurrency(payment.ret)}</b>
            </span>
          )}
          <span className="px-2 py-0.5 rounded bg-sky-50 border border-sky-200 text-sky-900 font-semibold">
            Total Bayar: <b className="font-mono">{formatCurrency(payment.total)}</b>
          </span>
          <button
            type="button"
            onClick={onClose}
            className="h-6 px-3 border border-slate-300 rounded text-[11px] font-semibold text-slate-600 bg-white hover:bg-slate-100"
          >
            Tutup
          </button>
        </div>
      </div>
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
