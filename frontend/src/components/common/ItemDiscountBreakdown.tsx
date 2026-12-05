"use client";

import React from "react";
import { formatCurrency } from "@/lib/api";

interface ItemDiscountBreakdownProps {
  qty: number;
  unitPrice: number;
  /** Pot % per item (kolom Pot % di tabel) */
  discountPercent: number;
  /** Total baris setelah potongan item */
  lineTotal: number;
  /** Sub total semua baris (dasar perhitungan Pot % / Pot Nota %) */
  subtotal: number;
  /** Potongan nota total (Pot % + Pot Nota % atau Nom Potongan) */
  notaDiscount: number;
  notaDiscountPercent?: number;
  notaPotPercent?: number;
  unitName?: string;
}

/**
 * Rincian potongan untuk item terpilih di panel "Detail Item Terpilih":
 * potongan per item, bagian potongan nota (dibagi proporsional ke tiap baris)
 * dan harga netto per satuan.
 */
export const ItemDiscountBreakdown: React.FC<ItemDiscountBreakdownProps> = ({
  qty,
  unitPrice,
  discountPercent,
  lineTotal,
  subtotal,
  notaDiscount,
  notaDiscountPercent = 0,
  notaPotPercent = 0,
  unitName,
}) => {
  const q = Number(qty) || 0;
  const price = Number(unitPrice) || 0;
  const gross = q * price;
  const itemPct = Number(discountPercent) || 0;
  const line = Number(lineTotal) || Math.max(0, gross - (gross * itemPct) / 100);
  const itemDisc = Math.max(0, gross - line);
  const base = Number(subtotal) || 0;
  const notaTotal = Number(notaDiscount) || 0;
  const notaShare = base > 0 && notaTotal > 0 ? (line / base) * notaTotal : 0;
  const net = Math.max(0, line - notaShare);
  const netPerUnit = q > 0 ? net / q : 0;

  const notaLabel = [notaPotPercent, notaDiscountPercent]
    .map((v, i) => (Number(v) > 0 ? `${i === 0 ? "Pot" : "Nota"} ${Number(v)}%` : ""))
    .filter(Boolean)
    .join(" + ");

  const Row = ({ label, value, className = "" }: { label: string; value: string; className?: string }) => (
    <div className="flex justify-between gap-2">
      <span className="text-slate-500">{label}</span>
      <span className={`font-mono font-medium text-right ${className}`}>{value}</span>
    </div>
  );

  return (
    <div className="mt-1 pt-1 border-t border-dashed border-slate-200 space-y-0.5 text-[10.5px]">
      <div className="text-[9.5px] font-bold text-slate-400 uppercase tracking-wide">Potongan Item</div>
      <Row label="Bruto:" value={`${q.toLocaleString("id-ID")} × ${formatCurrency(price)}`} className="text-slate-700" />
      <Row
        label={`Pot Item (${itemPct.toLocaleString("id-ID", { maximumFractionDigits: 2 })}%):`}
        value={itemDisc > 0 ? `-${formatCurrency(itemDisc)}` : formatCurrency(0)}
        className={itemDisc > 0 ? "text-rose-600" : "text-slate-500"}
      />
      {notaShare > 0 && (
        <Row
          label={`Bagian Pot Nota${notaLabel ? ` (${notaLabel})` : ""}:`}
          value={`-${formatCurrency(notaShare)}`}
          className="text-rose-600"
        />
      )}
      <Row label="Total Netto:" value={formatCurrency(net)} className="text-slate-800 font-bold" />
      <Row label={`Netto / ${unitName || "Satuan"}:`} value={formatCurrency(netPerUnit)} className="text-emerald-700 font-bold" />
    </div>
  );
};

export default ItemDiscountBreakdown;
