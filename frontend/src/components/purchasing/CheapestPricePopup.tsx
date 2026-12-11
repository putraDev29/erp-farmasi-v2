"use client";

import { TrendingDown, X } from "lucide-react";
import { formatCurrency, formatDate } from "@/lib/api";

export type CheapestRow = {
  supplier_id: string;
  supplier_code: string;
  supplier_name: string;
  invoice_no: string;
  date: string;
  base_price: number;
  base_unit: string;
  buy_count: number;
  unit_price?: number;
  unit_name?: string;
};

/** Popup harga beli terakhir per supplier (termurah di atas) saat memilih item di Pesanan Pembelian. */
export function CheapestPricePopup({
  productName,
  rows,
  currentSupplierId,
  onUse,
  onClose,
  defaultPrice,
  defaultUnit,
  onUseDefault,
}: {
  defaultPrice?: number;
  defaultUnit?: string;
  onUseDefault?: () => void;
  productName: string;
  rows: CheapestRow[];
  currentSupplierId: string;
  onUse: (row: CheapestRow) => void;
  onClose: () => void;
}) {
  const cheapest = rows[0];
  const current = rows.find((r) => r.supplier_id === currentSupplierId);
  const price = (r: CheapestRow) => r.unit_price ?? r.base_price;
  const unit = cheapest?.unit_name || cheapest?.base_unit || defaultUnit || "satuan";
  const diff = current && cheapest && current.supplier_id !== cheapest.supplier_id ? price(current) - price(cheapest) : 0;
  return (
    <div className="fixed inset-0 z-[70] flex items-center justify-center bg-black/40 p-4" onClick={onClose}>
      <div className="w-full max-w-2xl rounded-xl bg-white shadow-2xl" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between border-b border-slate-200 px-5 py-3">
          <div>
            <h3 className="flex items-center gap-2 text-base font-bold text-slate-800">
              <TrendingDown className="h-5 w-5 text-emerald-600" /> Harga Beli Termurah
            </h3>
            <p className="text-xs text-slate-500">{productName}</p>
          </div>
          <button onClick={onClose} className="rounded p-1 text-slate-400 hover:bg-slate-100">
            <X className="h-5 w-5" />
          </button>
        </div>

        <div className="space-y-3 px-5 py-4">
          {onUseDefault && (
            <div className="flex items-center justify-between gap-3 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2">
              <div className="text-sm text-slate-700">
                Harga default (master barang): <b>{formatCurrency(defaultPrice || 0)}</b> / {defaultUnit || unit}
                {cheapest && (defaultPrice || 0) > price(cheapest) && (
                  <span className="ml-2 text-xs font-semibold text-amber-700">lebih mahal {formatCurrency((defaultPrice || 0) - price(cheapest))} dari termurah</span>
                )}
              </div>
              <button onClick={onUseDefault} className="whitespace-nowrap rounded-md border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100">
                Pakai harga default
              </button>
            </div>
          )}
          {rows.length === 0 && (
            <div className="rounded-lg border border-slate-200 px-3 py-6 text-center text-sm text-slate-500">
              Barang ini belum pernah dibeli dari supplier mana pun (belum ada faktur pembelian terverifikasi).
            </div>
          )}
          {diff > 0 && (
            <div className="rounded-lg border border-amber-300 bg-amber-50 px-3 py-2 text-sm text-amber-800">
              Supplier item ini lebih mahal <b>{formatCurrency(diff)}</b> per {unit} dibanding <b>{cheapest.supplier_name}</b>.
            </div>
          )}
          {!current && currentSupplierId && (
            <div className="rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-xs text-slate-600">
              Supplier item ini belum pernah menjual barang ini.
            </div>
          )}
          {rows.length > 0 && <div className="overflow-x-auto rounded-lg border border-slate-200">
            <table className="w-full text-left text-sm">
              <thead className="bg-slate-100 text-xs font-semibold text-slate-600">
                <tr>
                  <th className="px-3 py-2">Supplier</th>
                  <th className="px-3 py-2 text-right">Harga / {unit}</th>
                  <th className="px-3 py-2">Beli Terakhir</th>
                  <th className="px-3 py-2"></th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {rows.map((r, i) => (
                  <tr key={r.supplier_id} className={i === 0 ? "bg-emerald-50" : r.supplier_id === currentSupplierId ? "bg-blue-50" : ""}>
                    <td className="px-3 py-2">
                      <div className="font-semibold text-slate-800">
                        {r.supplier_name}
                        {i === 0 && <span className="ml-2 rounded bg-emerald-600 px-1.5 py-0.5 text-[10px] font-bold text-white">TERMURAH</span>}
                        {r.supplier_id === currentSupplierId && (
                          <span className="ml-2 rounded bg-blue-600 px-1.5 py-0.5 text-[10px] font-bold text-white">SUPPLIER ITEM</span>
                        )}
                      </div>
                      <div className="text-[11px] text-slate-500">{r.supplier_code}</div>
                    </td>
                    <td className="px-3 py-2 text-right font-bold text-slate-800">{formatCurrency(price(r))}</td>
                    <td className="px-3 py-2 text-xs text-slate-600">
                      {formatDate(r.date)}
                      <div className="text-[11px] text-slate-400">
                        {r.invoice_no} • {r.buy_count}x beli
                      </div>
                    </td>
                    <td className="px-3 py-2 text-right">
                      <button
                        onClick={() => onUse(r)}
                        className={`whitespace-nowrap rounded-md px-3 py-1.5 text-xs font-semibold text-white ${i === 0 ? "bg-emerald-600 hover:bg-emerald-700" : "bg-slate-600 hover:bg-slate-700"}`}
                      >
                        {r.supplier_id === currentSupplierId ? "Pakai harga ini" : "Pakai supplier & harga"}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>}
          <p className="text-[11px] text-slate-500">
            Harga dari faktur pembelian terakhir yang sudah diverifikasi, setelah potongan, sebelum PPN.
          </p>
        </div>
        <div className="flex justify-end border-t border-slate-200 px-5 py-3">
          <button onClick={onClose} className="rounded-md border border-slate-300 px-4 py-1.5 text-sm text-slate-700 hover:bg-slate-50">
            Tutup
          </button>
        </div>
      </div>
    </div>
  );
}
