"use client";

import React from "react";
import { useQuery, useQueries } from "@tanstack/react-query";
import { X, Printer, Receipt } from "lucide-react";
import { api, formatCurrency, formatDate } from "@/lib/api";
import { LogoBerkatJayaPharma } from "@/components/purchasing/DokumenSPModal";
import {
  PAYMENT_MODE_CONFIG,
  methodLabel,
  normalizePayment,
  type PaymentMode,
} from "@/components/common/paymentDocs";

interface PaymentHistoryDocModalProps {
  isOpen: boolean;
  onClose: () => void;
  mode: PaymentMode;
  paymentId: string | null;
}

/**
 * Dokumen Riwayat Pembayaran Hutang / Piutang untuk satu transaksi pembayaran:
 * ringkasan transaksi (bayar kas, potongan, retur) + riwayat lengkap setiap faktur
 * yang dibayar sehingga sisa hutang/piutang dapat dipantau. Format mengikuti
 * dokumen "Faktur Pembayaran & Riwayat" yang sudah ada (kop, ringkasan, tanda tangan).
 */
export function PaymentHistoryDocModal({ isOpen, onClose, mode, paymentId }: PaymentHistoryDocModalProps) {
  const cfg = PAYMENT_MODE_CONFIG[mode];

  if (!isOpen) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-xs p-2 sm:p-4 overflow-y-auto print:p-0 print:bg-white print:static">
      <div className="bg-white rounded-xl shadow-2xl border border-slate-300 w-full max-w-3xl flex flex-col max-h-[95vh] print:max-h-none print:border-none print:shadow-none text-slate-900 animate-in fade-in zoom-in-95 duration-150">
        {/* Top Control Bar */}
        <div className="flex items-center justify-between px-4 py-2.5 bg-slate-50 border-b border-slate-200 rounded-t-xl print:hidden shrink-0">
          <div className="flex items-center gap-2">
            <Receipt className="w-4 h-4 text-emerald-600" />
            <span className="font-bold text-xs text-slate-800">Dokumen Riwayat Pembayaran {cfg.debtLabel}</span>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => window.print()}
              disabled={!paymentId}
              className="h-7 px-3 bg-emerald-600 hover:bg-emerald-700 text-white font-bold rounded text-xs flex items-center gap-1.5 shadow-xs transition active:scale-95 cursor-pointer disabled:opacity-50"
            >
              <Printer className="w-3.5 h-3.5" />
              <span>Cetak Dokumen</span>
            </button>
            <button
              type="button"
              onClick={onClose}
              className="p-1 hover:bg-slate-200 text-slate-600 rounded transition cursor-pointer"
              title="Tutup"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>

        {/* Printable Sheet */}
        <div className="p-6 sm:p-8 overflow-y-auto print:overflow-visible print:p-0 bg-white">
          <PaymentHistorySheet mode={mode} paymentId={paymentId} />
        </div>
      </div>
    </div>
  );
}

/** Lembar dokumen Riwayat Pembayaran (kop, ringkasan, retur, riwayat per faktur, tanda tangan). */
export function PaymentHistorySheet({ mode, paymentId }: { mode: PaymentMode; paymentId: string | null }) {
  const cfg = PAYMENT_MODE_CONFIG[mode];

  const { data: raw, isLoading } = useQuery({
    queryKey: ["payment-detail", mode, paymentId],
    enabled: !!paymentId,
    queryFn: async () => (await api.get(cfg.detailEndpoint(paymentId!))).data?.data,
  });
  const payment = normalizePayment(mode, raw);
  const invoiceLines = (payment?.lines || []).filter((l) => !!l.invoiceId);

  const histories = useQueries({
    queries: invoiceLines.map((l) => ({
      queryKey: [`${cfg.historyInvoiceKey}-payment-history`, l.invoiceId],
      enabled: !!l.invoiceId,
      queryFn: async () => (await api.get(cfg.historyEndpoint(l.invoiceId!))).data?.data,
    })),
  });

  const lowerDebt = cfg.debtLabel.toLowerCase();

  return (
        <div className="font-sans text-xs bg-white text-slate-900 select-text">
          {/* KOP */}
          <div className="flex items-center gap-3 pb-3 border-b-2 border-slate-900">
            <LogoBerkatJayaPharma className="w-14 h-14 shrink-0" />
            <div className="text-center flex-1">
              <h1 className="font-serif font-black text-base sm:text-lg tracking-wide text-slate-900 leading-tight">
                PT BERKAT JAYA PHARMA
              </h1>
              <p className="text-[10px] text-slate-800 font-medium leading-tight">Jl. Karya Baru No. 43 Pontianak Selatan</p>
              <p className="text-[9.5px] text-slate-700 leading-tight">Telp: 0561-572028/0561-8178650 Fax: 0561-572028</p>
              <p className="text-[9.5px] text-slate-700 leading-tight">NPWP: 83.957.195.7-701.000 Izin PBF: 81201151705760001</p>
              <p className="text-[9.5px] text-slate-700 leading-tight">E-mail: BerkatJP@gmail.com</p>
            </div>
          </div>

          {isLoading || !payment ? (
            <div className="py-16 text-center text-slate-400">
              {isLoading ? "Memuat riwayat pembayaran..." : "Data pembayaran tidak ditemukan."}
            </div>
          ) : (
            <>
              {/* Judul */}
              <div className="pt-4 pb-2 text-center">
                <h2 className="text-base sm:text-lg font-bold tracking-tight uppercase">
                  Riwayat Pembayaran {cfg.debtLabel}
                </h2>
                <p className="text-[11px] text-slate-500 font-mono">{payment.paymentNo}</p>
              </div>

              {/* Info transaksi */}
              <div className="grid grid-cols-2 gap-x-6 gap-y-1 text-[11.5px] border-y border-slate-200 py-2 my-2">
                <InfoRow label={cfg.partyLabel} value={`${payment.partyName}${payment.partyCode ? ` (${payment.partyCode})` : ""}`} />
                <InfoRow label="Tanggal Bayar" value={formatDate(payment.date)} />
                <InfoRow label="Cara Bayar" value={methodLabel(payment)} />
                <InfoRow label="Akun Kas / Bank" value={payment.accountLabel || "-"} />
                <InfoRow label="Keterangan" value={payment.notes || "-"} />
                <InfoRow label="Dibuat Oleh" value={payment.createdBy || "-"} />
              </div>

              {/* Ringkasan transaksi ini */}
              <div className="mt-3 rounded-lg border border-slate-200 overflow-hidden">
                <div className="px-3 py-1.5 bg-slate-50 font-bold text-[11.5px] border-b border-slate-200">
                  Ringkasan Transaksi Ini
                </div>
                <div className="p-3 space-y-1.5 text-[12px]">
                  <SumRow label="Bayar Kas / Bank" value={payment.cash} />
                  {payment.discount > 0 && <SumRow label={`Potongan ${lowerDebt}`} value={payment.discount} />}
                  {payment.ret > 0 && <SumRow label="Nilai retur diselesaikan" value={payment.ret} />}
                  <div className="border-t border-slate-200 pt-1.5 flex justify-between font-bold text-[13px]">
                    <span>Total Bayar</span>
                    <span className="font-mono text-[#059669]">{formatCurrency(payment.total)}</span>
                  </div>
                </div>
              </div>

              {/* Retur dalam transaksi ini */}
              {payment.returns.length > 0 && (
                <div className="mt-4">
                  <h3 className="font-bold text-sm mb-1.5">Retur yang Diselesaikan</h3>
                  <table className="w-full text-[11px] border border-slate-300 border-collapse">
                    <thead className="bg-slate-50">
                      <tr>
                        <th className="border border-slate-300 px-2 py-1 text-left">No Retur</th>
                        <th className="border border-slate-300 px-2 py-1 text-left">Tanggal</th>
                        <th className="border border-slate-300 px-2 py-1 text-left">Penyelesaian</th>
                        <th className="border border-slate-300 px-2 py-1 text-right">Nilai</th>
                      </tr>
                    </thead>
                    <tbody>
                      {payment.returns.map((r) => (
                        <tr key={r.id}>
                          <td className="border border-slate-300 px-2 py-1 font-mono">{r.returnNo}</td>
                          <td className="border border-slate-300 px-2 py-1">{formatDate(r.date || "")}</td>
                          <td className="border border-slate-300 px-2 py-1">
                            {r.type === "POTONG"
                              ? `Potong ${lowerDebt} ${r.targetInvoiceNo || ""}`
                              : `${mode === "purchase" ? "Dana masuk ke" : "Dana keluar dari"} ${r.cashAccountLabel || "akun kas"}`}
                          </td>
                          <td className="border border-slate-300 px-2 py-1 text-right font-mono">{formatCurrency(r.amount)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}

              {/* Riwayat per faktur */}
              <div className="mt-5 space-y-4">
                <h3 className="font-bold text-sm">Riwayat Pembayaran per Faktur</h3>
                {invoiceLines.length === 0 && (
                  <div className="p-3 bg-slate-50 border border-slate-200 rounded-lg text-slate-500 text-center">
                    Transaksi ini tidak terkait faktur {lowerDebt}.
                  </div>
                )}
                {invoiceLines.map((l, idx) => {
                  const h = histories[idx];
                  const inv = h?.data?.[cfg.historyInvoiceKey];
                  const items: any[] = h?.data?.history || [];
                  const total = Number(inv?.total_amount ?? l.invoiceTotal) || 0;
                  const remaining = Number(inv?.remaining_amount ?? l.remaining) || 0;
                  const settled = Math.max(0, total - remaining);
                  const lunas = remaining <= 0.01;
                  return (
                    <div key={l.key} className="border border-slate-300 rounded-lg overflow-hidden break-inside-avoid">
                      <div className="flex flex-wrap items-center justify-between gap-2 px-3 py-1.5 bg-slate-50 border-b border-slate-300">
                        <div>
                          <span className="font-bold font-mono">{l.invoiceNo}</span>
                          {l.refNo && <span className="text-slate-500 ml-1.5">({l.refNo})</span>}
                          <span className="text-slate-500 ml-1.5">• {formatDate(l.date || "")}</span>
                        </div>
                        {lunas ? (
                          <span className="px-2 py-0.5 rounded text-[10.5px] font-bold bg-[#ecfdf5] text-[#059669] border border-[#a7f3d0]">Lunas</span>
                        ) : (
                          <span className="px-2 py-0.5 rounded text-[10.5px] font-bold bg-[#fffbeb] text-[#d97706] border border-[#fde68a]">
                            Belum Lunas
                          </span>
                        )}
                      </div>
                      {h?.isLoading ? (
                        <div className="p-3 text-center text-slate-400">Memuat riwayat faktur...</div>
                      ) : (
                        <table className="w-full text-[11px] border-collapse">
                          <thead className="bg-white text-slate-600">
                            <tr className="border-b border-slate-200">
                              <th className="px-2 py-1 text-left w-8">No</th>
                              <th className="px-2 py-1 text-left">Tanggal</th>
                              <th className="px-2 py-1 text-left">No Transaksi</th>
                              <th className="px-2 py-1 text-left">Keterangan</th>
                              <th className="px-2 py-1 text-right">Jumlah</th>
                            </tr>
                          </thead>
                          <tbody>
                            {items.length === 0 ? (
                              <tr>
                                <td colSpan={5} className="px-2 py-2 text-center text-slate-400">
                                  Belum ada pembayaran tercatat.
                                </td>
                              </tr>
                            ) : (
                              items.map((it, i) => {
                                const isThis = it.trx_no === payment.paymentNo;
                                return (
                                  <tr
                                    key={it.id || i}
                                    className={`border-b border-slate-100 ${isThis ? "bg-emerald-50 font-semibold" : ""}`}
                                  >
                                    <td className="px-2 py-1">{i + 1}</td>
                                    <td className="px-2 py-1">{formatDate(it.date)}</td>
                                    <td className="px-2 py-1 font-mono">
                                      {it.trx_no}
                                      {isThis && (
                                        <span className="ml-1 text-[9.5px] text-emerald-700 font-bold print:hidden">(transaksi ini)</span>
                                      )}
                                    </td>
                                    <td className="px-2 py-1">{it.category}</td>
                                    <td className="px-2 py-1 text-right font-mono">{formatCurrency(Number(it.amount) || 0)}</td>
                                  </tr>
                                );
                              })
                            )}
                          </tbody>
                          <tfoot className="text-[11.5px]">
                            <tr className="border-t border-slate-300">
                              <td colSpan={4} className="px-2 py-1 text-right text-slate-600">Total faktur</td>
                              <td className="px-2 py-1 text-right font-mono">{formatCurrency(total)}</td>
                            </tr>
                            <tr>
                              <td colSpan={4} className="px-2 py-1 text-right text-slate-600">Total terbayar / dipotong</td>
                              <td className="px-2 py-1 text-right font-mono">{formatCurrency(settled)}</td>
                            </tr>
                            <tr className="font-bold">
                              <td colSpan={4} className="px-2 py-1 text-right">Sisa {lowerDebt}</td>
                              <td className={`px-2 py-1 text-right font-mono ${lunas ? "text-[#059669]" : "text-rose-600"}`}>
                                {formatCurrency(remaining)}
                              </td>
                            </tr>
                          </tfoot>
                        </table>
                      )}
                    </div>
                  );
                })}
              </div>

              {/* Tanda tangan */}
              <div className="mt-10 pt-4 border-t border-slate-200 grid grid-cols-3 gap-2 text-center text-[10px] text-slate-700 break-inside-avoid">
                <div>
                  <p className="font-semibold text-slate-800">Admin / Pembuat</p>
                  <div className="h-14" />
                  <p className="font-bold text-slate-900 border-t border-slate-300 pt-1">( {payment.createdBy || "...................."} )</p>
                </div>
                <div>
                  <p className="font-semibold text-slate-800">Bagian Keuangan</p>
                  <div className="h-14" />
                  <p className="font-bold text-slate-900 border-t border-slate-300 pt-1">( .................... )</p>
                </div>
                <div>
                  <p className="font-semibold text-slate-800">{cfg.partyLabel}</p>
                  <div className="h-14" />
                  <p className="font-bold text-slate-900 border-t border-slate-300 pt-1">( {payment.partyName} )</p>
                </div>
              </div>
            </>
          )}
        </div>
  );
}

function InfoRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex gap-2 min-w-0">
      <span className="text-slate-500 w-28 shrink-0">{label}</span>
      <span className="font-semibold text-slate-900 truncate">: {value}</span>
    </div>
  );
}

function SumRow({ label, value }: { label: string; value: number }) {
  return (
    <div className="flex justify-between text-slate-700">
      <span>{label}</span>
      <span className="font-mono font-semibold text-slate-900">{formatCurrency(value)}</span>
    </div>
  );
}
