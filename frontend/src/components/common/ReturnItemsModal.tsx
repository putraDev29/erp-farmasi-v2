"use client";

import React, { useEffect } from "react";
import Link from "next/link";
import { createPortal } from "react-dom";
import { ExternalLink, Undo2, X } from "lucide-react";

export type ReturnMode = "purchase" | "sales";

/** Halaman detail retur pembelian / penjualan. */
export const returnDetailHref = (mode: ReturnMode, id: string) =>
  mode === "purchase" ? `/purchasing/returns/${id}` : `/sales/returns/${id}`;

const fmtNum = (v: any) => Math.round(Number(v) || 0).toLocaleString("id-ID");
const fmtQty = (v: any) => (Number(v) || 0).toLocaleString("id-ID", { maximumFractionDigits: 4 });
export const fmtReturnDate = (v: any) => {
  if (!v) return "-";
  const d = new Date(v);
  return isNaN(d.getTime())
    ? "-"
    : d.toLocaleDateString("id-ID", { day: "2-digit", month: "short", year: "numeric" });
};

/** Tabel item retur (dipakai di modal & halaman detail retur). */
/** Link ke detail faktur asal item retur. */
export const sourceInvoiceHref = (mode: ReturnMode, id: string) =>
  mode === "purchase" ? `/purchasing/invoices/${id}` : `/sales/invoices/${id}/edit`;

export function ReturnItemsTable({
  items,
  maxHeightClass,
  sourceMode,
}: {
  items: any[];
  maxHeightClass?: string;
  /** Bila diisi, tampilkan kolom No Transaksi (faktur pembelian / penjualan asal) per item. */
  sourceMode?: ReturnMode;
}) {
  const extra = sourceMode ? 1 : 0;
  const total = items.reduce((t, it) => t + (Number(it.total_amount) || 0), 0);
  return (
    <div className={`overflow-auto ${maxHeightClass || ""}`}>
      <table className="w-full text-[11px] text-left border-collapse whitespace-nowrap">
        <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 text-[10.5px]">
          <tr>
            <th className="py-1 px-2 border-r border-slate-200 w-8 text-center">No</th>
            {sourceMode && (
              <th className="py-1 px-2 border-r border-slate-200">
                {sourceMode === "purchase" ? "No Transaksi Pembelian" : "No Transaksi Penjualan"}
              </th>
            )}
            <th className="py-1 px-2 border-r border-slate-200">Kode</th>
            <th className="py-1 px-2 border-r border-slate-200">Nama Barang</th>
            <th className="py-1 px-2 border-r border-slate-200">Batch</th>
            <th className="py-1 px-2 border-r border-slate-200">ED</th>
            <th className="py-1 px-2 border-r border-slate-200 text-right">Qty</th>
            <th className="py-1 px-2 border-r border-slate-200">Satuan</th>
            <th className="py-1 px-2 border-r border-slate-200 text-right">Harga</th>
            <th className="py-1 px-2 border-r border-slate-200 text-right">Disc</th>
            <th className="py-1 px-2 border-r border-slate-200 text-right">Subtotal</th>
            <th className="py-1 px-2">Kondisi / Alasan</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-slate-100 text-slate-700">
          {items.length === 0 ? (
            <tr>
              <td colSpan={11 + extra} className="py-6 text-center text-slate-400">
                Detail item retur tidak tersedia.
              </td>
            </tr>
          ) : (
            items.map((it, i) => {
              const condition = it.item_condition || it.condition || "";
              return (
                <tr key={it.id || i} className="hover:bg-sky-50/40">
                  <td className="py-0.5 px-2 border-r border-slate-100 text-center text-slate-400">{i + 1}</td>
                  {sourceMode && (
                    <td className="py-0.5 px-2 border-r border-slate-100 font-mono font-semibold">
                      {it.source_invoice?.id ? (
                        <Link
                          href={sourceInvoiceHref(sourceMode, it.source_invoice.id)}
                          className="text-sky-700 hover:text-sky-900 hover:underline"
                          title={[
                            it.source_invoice.ref_no && `Ref: ${it.source_invoice.ref_no}`,
                            it.source_invoice.date && `Tgl: ${fmtReturnDate(it.source_invoice.date)}`,
                            it.source_invoice.inferred &&
                              "Faktur asal tidak tercatat di retur; ditelusuri dari riwayat transaksi produk ini",
                          ]
                            .filter(Boolean)
                            .join(" • ") || "Buka detail transaksi"}
                        >
                          {it.source_invoice.invoice_no}
                          {it.source_invoice.inferred && (
                            <span className="ml-1 px-1 rounded bg-amber-100 text-amber-800 text-[9px] font-sans font-semibold no-underline">
                              riwayat
                            </span>
                          )}
                        </Link>
                      ) : (
                        <span
                          className="text-slate-400 font-sans font-normal italic"
                          title="Faktur asal tidak ditemukan pada riwayat transaksi"
                        >
                          {it.original_invoice_no || "Tidak ditemukan"}
                        </span>
                      )}
                    </td>
                  )}
                  <td className="py-0.5 px-2 border-r border-slate-100 font-mono text-slate-600">{it.product?.code || "-"}</td>
                  <td className="py-0.5 px-2 border-r border-slate-100 font-semibold text-slate-800">{it.product?.name || "-"}</td>
                  <td className="py-0.5 px-2 border-r border-slate-100 font-mono">{it.batch_number || "-"}</td>
                  <td className="py-0.5 px-2 border-r border-slate-100 text-slate-600">{fmtReturnDate(it.expired_date)}</td>
                  <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono">{fmtQty(it.qty)}</td>
                  <td className="py-0.5 px-2 border-r border-slate-100">{it.unit?.name || "-"}</td>
                  <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono">{fmtNum(it.unit_price)}</td>
                  <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono">
                    {Number(it.discount_percent) > 0 ? `${fmtQty(it.discount_percent)}%` : "-"}
                  </td>
                  <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono font-bold text-amber-800">
                    {fmtNum(it.total_amount)}
                  </td>
                  <td className="py-0.5 px-2 max-w-[220px] truncate" title={it.reason || ""}>
                    {condition ? <b>{String(condition).replace(/_/g, " ")}</b> : null}
                    {condition && it.reason ? " — " : ""}
                    {it.reason || (!condition ? "-" : "")}
                  </td>
                </tr>
              );
            })
          )}
        </tbody>
        {items.length > 0 && (
          <tfoot className="bg-slate-50 font-bold border-t-2 border-slate-300 text-[10.5px]">
            <tr>
              <td colSpan={9 + extra} className="py-1 px-2 text-right text-slate-600">
                Total {items.length} item
              </td>
              <td className="py-1 px-2 text-right font-mono text-amber-800">{fmtNum(total)}</td>
              <td />
            </tr>
          </tfoot>
        )}
      </table>
    </div>
  );
}

interface ReturnItemsModalProps {
  isOpen: boolean;
  onClose: () => void;
  mode: ReturnMode;
  /** Data retur (dengan items[].product & items[].unit). */
  ret: any | null;
  partyLabel?: string;
  sourceInvoiceNo?: string;
  /** Keterangan status penyelesaian retur di form pembayaran. */
  footer?: React.ReactNode;
}

/** Modal tengah berisi daftar item retur. No. retur menuju halaman detail retur. */
export function ReturnItemsModal({ isOpen, onClose, mode, ret, partyLabel, sourceInvoiceNo, footer }: ReturnItemsModalProps) {
  useEffect(() => {
    if (!isOpen) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [isOpen, onClose]);

  if (!isOpen || !ret || typeof document === "undefined") return null;
  const items: any[] = Array.isArray(ret.items) ? ret.items : [];

  return createPortal(
    <div className="fixed inset-0 z-[70] flex items-center justify-center bg-black/50 p-4" onMouseDown={onClose}>
      <div
        role="dialog"
        aria-modal="true"
        aria-label={`Item retur ${ret.return_no || ""}`}
        onMouseDown={(e) => e.stopPropagation()}
        className="w-[900px] max-w-full max-h-[85vh] flex flex-col bg-white rounded-lg shadow-2xl border-2 border-slate-500 ring-4 ring-amber-200/60 overflow-hidden text-xs text-slate-800"
      >
        <div className="shrink-0 flex items-start justify-between gap-3 px-4 py-2.5 bg-amber-50 border-b-2 border-amber-400">
          <div>
            <div className="text-[9.5px] text-amber-700 font-semibold uppercase tracking-widest flex items-center gap-1">
              <Undo2 className="w-3 h-3" />
              {mode === "purchase" ? "Retur Pembelian" : "Retur Penjualan"}
            </div>
            <Link
              href={returnDetailHref(mode, ret.id)}
              className="font-mono font-bold text-sm text-emerald-700 hover:text-emerald-900 hover:underline inline-flex items-center gap-1"
              title="Buka halaman detail retur"
            >
              {ret.return_no}
              <ExternalLink className="w-3.5 h-3.5" />
            </Link>
            <div className="text-[11px] text-slate-600">
              {fmtReturnDate(ret.date)}
              {partyLabel ? ` • ${partyLabel}` : ""}
              {sourceInvoiceNo ? (
                <>
                  {" • Faktur asal "}
                  <span className="font-mono">{sourceInvoiceNo}</span>
                </>
              ) : null}
            </div>
          </div>
          <div className="flex items-start gap-3">
            <div className="text-right">
              <div className="text-[10px] text-slate-500">Nilai Retur</div>
              <div className="text-sm font-bold font-mono text-amber-900">Rp {fmtNum(ret.total_amount)}</div>
            </div>
            <button
              type="button"
              onClick={onClose}
              className="p-1 rounded border border-slate-300 bg-white hover:bg-slate-100 text-slate-600"
              title="Tutup (Esc)"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>

        <div className="flex-1 min-h-0 flex flex-col">
          <ReturnItemsTable items={items} maxHeightClass="flex-1 min-h-0" />
        </div>

        {footer && (
          <div className="shrink-0 px-4 py-2 bg-slate-800 text-white text-[11px] leading-snug space-y-0.5 border-t-2 border-slate-500">
            {footer}
          </div>
        )}

        <div className="shrink-0 flex items-center justify-between gap-2 px-4 py-2 bg-[#f8fafc] border-t border-slate-300">
          <span className="text-[10.5px] text-slate-500">Klik nomor retur untuk membuka detail & dokumen retur.</span>
          <div className="flex gap-2">
            <Link
              href={returnDetailHref(mode, ret.id)}
              className="h-7 px-3 bg-emerald-600 hover:bg-emerald-700 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1"
            >
              <ExternalLink className="w-3.5 h-3.5" />
              Detail Retur
            </Link>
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
    </div>,
    document.body
  );
}
