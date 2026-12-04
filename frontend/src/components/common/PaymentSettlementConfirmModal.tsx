"use client";

import React from "react";
import { X, CheckCircle2, Loader2, AlertTriangle, RotateCcw, Wallet, ArrowRight } from "lucide-react";
import { formatCurrency } from "@/lib/api";

export interface ConfirmDebtLine {
  invoice_no: string;
  ref_no?: string;
  remaining: number;
  return_cut: number;
  return_nos: string[];
  discount: number;
  pay: number;
}

export interface ConfirmReturnLine {
  return_no: string;
  amount: number;
  /** Sisa nilai retur setelah pembayaran ini (tetap muncul di list retur untuk pembayaran berikutnya) */
  remaining_after?: number;
  /** Faktur yang dipotong; kosong = lewat akun kas */
  target_invoice_no?: string;
  cash_account_label?: string;
  /** true bila user tidak memasangkan retur ke faktur mana pun */
  unassigned?: boolean;
}

interface Props {
  isOpen: boolean;
  mode: "HUTANG" | "PIUTANG";
  partyName?: string;
  debtLines: ConfirmDebtLine[];
  returnLines: ConfirmReturnLine[];
  payAccountLabel?: string;
  isPending: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}

export function PaymentSettlementConfirmModal({
  isOpen,
  mode,
  partyName,
  debtLines,
  returnLines,
  payAccountLabel,
  isPending,
  onCancel,
  onConfirm,
}: Props) {
  if (!isOpen) return null;

  const word = mode === "HUTANG" ? "Hutang" : "Piutang";
  const cashWord = mode === "HUTANG" ? "Masuk ke" : "Keluar dari";
  const totalCut = debtLines.reduce((s, d) => s + d.return_cut, 0);
  const totalDisc = debtLines.reduce((s, d) => s + d.discount, 0);
  const totalPay = debtLines.reduce((s, d) => s + d.pay, 0);
  const totalBefore = debtLines.reduce((s, d) => s + d.remaining, 0);
  const totalAfter = Math.max(0, totalBefore - totalCut - totalDisc - totalPay);
  const cashReturns = returnLines.filter((r) => !r.target_invoice_no);

  return (
    <div className="fixed inset-0 z-[70] bg-slate-900/60 flex items-center justify-center p-3 sm:p-4">
      <div className="bg-white rounded-xl shadow-2xl border border-slate-200 w-full max-w-3xl overflow-hidden flex flex-col max-h-[92vh] text-xs">
        <div className="bg-slate-800 text-white px-4 py-2.5 flex items-center justify-between shrink-0">
          <div className="flex items-center gap-2">
            <CheckCircle2 className="w-4 h-4 text-emerald-400" />
            <div>
              <h4 className="font-bold text-sm leading-tight">Konfirmasi Pembayaran {word}</h4>
              {partyName && <p className="text-[11px] text-slate-300">{partyName}</p>}
            </div>
          </div>
          <button
            type="button"
            disabled={isPending}
            onClick={onCancel}
            className="p-1 rounded hover:bg-slate-700 text-slate-300 hover:text-white cursor-pointer"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="p-3 space-y-3 overflow-y-auto">
          {/* Hutang / piutang yang berkurang */}
          {debtLines.length > 0 && (
            <div>
              <div className="font-bold text-slate-800 mb-1">{word} yang akan berkurang</div>
              <div className="border border-slate-200 rounded-lg overflow-x-auto">
                <table className="w-full text-[11px] border-collapse whitespace-nowrap">
                  <thead className="bg-slate-100 text-slate-700 font-bold">
                    <tr>
                      <th className="p-1.5 text-left border-r border-slate-200">No Faktur</th>
                      <th className="p-1.5 text-right border-r border-slate-200">Sisa Awal</th>
                      <th className="p-1.5 text-right border-r border-slate-200">Potong Retur</th>
                      <th className="p-1.5 text-right border-r border-slate-200">Potongan</th>
                      <th className="p-1.5 text-right border-r border-slate-200">Bayar Kas</th>
                      <th className="p-1.5 text-right">Sisa Akhir</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {debtLines.map((d) => {
                      const after = Math.max(0, d.remaining - d.return_cut - d.discount - d.pay);
                      return (
                        <tr key={d.invoice_no}>
                          <td className="p-1.5 border-r border-slate-100">
                            <div className="font-mono font-bold text-slate-800">{d.invoice_no}</div>
                            {d.ref_no && d.ref_no !== "-" && (
                              <div className="text-[10px] text-slate-500 font-mono">{d.ref_no}</div>
                            )}
                          </td>
                          <td className="p-1.5 text-right font-mono border-r border-slate-100">
                            {formatCurrency(d.remaining)}
                          </td>
                          <td className="p-1.5 text-right font-mono border-r border-slate-100 text-amber-700">
                            {d.return_cut > 0 ? (
                              <>
                                − {formatCurrency(d.return_cut)}
                                <div className="text-[9.5px] text-amber-600">{d.return_nos.join(", ")}</div>
                              </>
                            ) : (
                              <span className="text-slate-300">-</span>
                            )}
                          </td>
                          <td className="p-1.5 text-right font-mono border-r border-slate-100">
                            {d.discount > 0 ? `− ${formatCurrency(d.discount)}` : <span className="text-slate-300">-</span>}
                          </td>
                          <td className="p-1.5 text-right font-mono border-r border-slate-100 text-emerald-700">
                            {d.pay > 0 ? `− ${formatCurrency(d.pay)}` : <span className="text-slate-300">-</span>}
                          </td>
                          <td className="p-1.5 text-right font-mono font-bold">
                            <div className="flex items-center justify-end gap-1">
                              <span className="text-rose-600 line-through decoration-1 font-normal text-[10px]">
                                {formatCurrency(d.remaining)}
                              </span>
                              <ArrowRight className="w-3 h-3 text-slate-400" />
                              {after <= 0.01 ? (
                                <span className="px-1.5 rounded bg-emerald-100 text-emerald-800 border border-emerald-300">
                                  Lunas
                                </span>
                              ) : (
                                <span className="text-slate-900">{formatCurrency(after)}</span>
                              )}
                            </div>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                  <tfoot className="bg-slate-50 font-bold border-t border-slate-200">
                    <tr>
                      <td className="p-1.5 border-r border-slate-200">Total</td>
                      <td className="p-1.5 text-right font-mono border-r border-slate-200">{formatCurrency(totalBefore)}</td>
                      <td className="p-1.5 text-right font-mono border-r border-slate-200 text-amber-700">
                        {totalCut > 0 ? `− ${formatCurrency(totalCut)}` : "-"}
                      </td>
                      <td className="p-1.5 text-right font-mono border-r border-slate-200">
                        {totalDisc > 0 ? `− ${formatCurrency(totalDisc)}` : "-"}
                      </td>
                      <td className="p-1.5 text-right font-mono border-r border-slate-200 text-emerald-700">
                        {totalPay > 0 ? `− ${formatCurrency(totalPay)}` : "-"}
                      </td>
                      <td className="p-1.5 text-right font-mono">{formatCurrency(totalAfter)}</td>
                    </tr>
                  </tfoot>
                </table>
              </div>
              {totalPay > 0 && (
                <div className="mt-1 text-[11px] text-slate-600">
                  Bayar kas {formatCurrency(totalPay)} {mode === "HUTANG" ? "dari" : "ke"} akun:{" "}
                  <strong className="text-slate-800">{payAccountLabel || "-"}</strong>
                </div>
              )}
            </div>
          )}

          {/* Retur */}
          {returnLines.length > 0 && (
            <div>
              <div className="font-bold text-slate-800 mb-1">Retur yang diselesaikan</div>
              <div className="border border-slate-200 rounded-lg divide-y divide-slate-100">
                {returnLines.map((r) => (
                  <div key={r.return_no} className="flex items-center justify-between gap-2 px-2 py-1.5">
                    <div className="flex items-center gap-1.5 min-w-0">
                      <RotateCcw className="w-3.5 h-3.5 text-amber-600 shrink-0" />
                      <span className="font-mono font-bold text-slate-800">{r.return_no}</span>
                      <span className="font-mono text-amber-800">{formatCurrency(r.amount)}</span>
                      {(r.remaining_after || 0) > 0.01 && (
                        <span className="text-[10.5px] text-slate-500 whitespace-nowrap">
                          • sisa retur <b className="font-mono text-amber-700">{formatCurrency(r.remaining_after || 0)}</b> tetap di list retur
                        </span>
                      )}
                    </div>
                    {r.target_invoice_no ? (
                      <span className="px-1.5 py-0.5 rounded text-[10.5px] font-bold bg-emerald-50 text-emerald-800 border border-emerald-300">
                        Potong {word} <span className="font-mono">{r.target_invoice_no}</span>
                      </span>
                    ) : (
                      <span className="px-1.5 py-0.5 rounded text-[10.5px] font-bold bg-sky-50 text-sky-800 border border-sky-300 flex items-center gap-1 truncate">
                        <Wallet className="w-3 h-3 shrink-0" />
                        {cashWord} Kas: {r.cash_account_label || "-"}
                      </span>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}

          {cashReturns.some((r) => r.unassigned) && (
            <div className="flex items-start gap-1.5 text-[11px] text-amber-800 bg-amber-50 border border-amber-200 rounded-md p-2">
              <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
              <span>
                Ada retur yang tidak dipasangkan ke {word.toLowerCase()} mana pun, sehingga dananya diproses lewat
                akun kas. Batalkan bila ingin memilih faktur {word.toLowerCase()} terlebih dahulu.
              </span>
            </div>
          )}

          <p className="text-[11px] text-slate-500">
            Setelah disetujui, sisa {word.toLowerCase()} faktur di atas langsung berkurang dan jurnal keuangan
            dicatat otomatis.
          </p>
        </div>

        <div className="bg-slate-50 px-4 py-2.5 border-t border-slate-200 flex items-center justify-end gap-2 shrink-0">
          <button
            type="button"
            disabled={isPending}
            onClick={onCancel}
            className="px-3.5 py-1.5 rounded-lg border border-slate-300 bg-white hover:bg-slate-100 text-slate-700 font-semibold cursor-pointer"
          >
            Batal
          </button>
          <button
            type="button"
            disabled={isPending}
            onClick={onConfirm}
            className="px-4 py-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white font-bold flex items-center gap-1.5 disabled:opacity-50 cursor-pointer"
          >
            {isPending ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <CheckCircle2 className="w-3.5 h-3.5" />}
            <span>Ya, Setujui &amp; Proses</span>
          </button>
        </div>
      </div>
    </div>
  );
}
