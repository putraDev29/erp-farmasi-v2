"use client";

import React from "react";
import { formatCurrency, formatDate, formatDateOnly } from "@/lib/api";

export type ReturnSlipMode = "purchase" | "sales";

/**
 * Lembar Bukti Retur (standar CDOB) untuk retur pembelian & retur penjualan.
 * Desain mengikuti modal "Cetak Bukti Retur Pembelian Obat" di daftar retur.
 */
export function ReturnSlipDocument({ mode, ret }: { mode: ReturnSlipMode; ret: any }) {
  const isPurchase = mode === "purchase";
  const party = isPurchase ? ret.supplier : ret.customer;
  const source = isPurchase ? ret.purchase : ret.sale;
  const items: any[] = ret.items || [];
  const subtotal = Number(ret.subtotal) || items.reduce((t, it) => t + (Number(it.total_amount) || 0), 0);
  const total = Number(ret.total_amount) || 0;
  const tax = Number(ret.tax_amount) || 0;
  const discount = Number(ret.discount) || 0;
  const otherCost = Number(ret.other_cost) || 0;

  const signatures = isPurchase
    ? [
        { title: "1. Dibuat Oleh (Admin),", name: ret.user?.full_name || ret.user?.username || "Admin Apotek", date: ret.date },
        { title: "2. Diperiksa Fisik (Gudang),", name: ret.warehouse_verifier?.full_name || "Petugas Gudang", date: ret.warehouse_verified_at },
        { title: "3. Disetujui (Apoteker/Pimpinan),", name: ret.admin_approver?.full_name || "Apoteker Penanggung Jawab", date: ret.admin_approved_at },
        { title: "4. Diterima Oleh (Distributor PBF),", name: null, note: "Cap / Tanda Tangan PBF" },
      ]
    : [
        { title: "1. Diserahkan Oleh (Pelanggan),", name: null, note: "Tanda Tangan Pelanggan" },
        { title: "2. Dibuat Oleh (Admin),", name: ret.user?.full_name || ret.user?.username || "Admin Apotek", date: ret.date },
        { title: "3. Diperiksa Fisik (Gudang),", name: ret.warehouse_verifier?.full_name || "Petugas Gudang", date: ret.warehouse_verified_at },
        { title: "4. Disetujui (Apoteker/Pimpinan),", name: ret.admin_approver?.full_name || "Apoteker Penanggung Jawab", date: ret.admin_approved_at },
      ];

  return (
    <div className="border border-slate-200 p-6 rounded-xl bg-white space-y-4 text-xs font-sans text-slate-800 print:border-none print:p-0">
      <div className="flex justify-between items-start border-b border-slate-300 pb-3">
        <div>
          <h2 className="text-base font-extrabold text-slate-900">PT FARMASI MEDIKA NUSANTARA</h2>
          <p className="text-[11px] text-slate-500">Jl. Farmasi Raya No. 128, Jakarta Pusat</p>
          <p className="text-[11px] text-slate-500">Izin PBF / SIA: 442/0129/SIA/DPMPTSP/2026 • Telp: (021) 555-8899</p>
        </div>
        <div className="text-right">
          <h3 className="text-sm font-bold text-rose-600">
            {isPurchase ? "SURAT PENGEMBALIAN BARANG (RETUR)" : "BUKTI PENERIMAAN RETUR PENJUALAN"}
          </h3>
          <p className="font-mono text-slate-800 font-bold text-xs">{ret.return_no}</p>
          <p className="text-slate-500 text-[11px]">{formatDate(ret.date)}</p>
          <span className="inline-block mt-1 px-2 py-0.5 rounded text-[10px] font-bold bg-slate-100 text-slate-700 border">
            Status: {ret.status || "DRAFT"}
          </span>
        </div>
      </div>

      <div className="grid grid-cols-2 gap-4">
        <div className="p-2.5 bg-slate-50 rounded-lg border border-slate-200">
          <p className="font-semibold text-slate-600 text-[10.5px]">
            {isPurchase ? "Distributor / Supplier PBF Tujuan :" : "Pelanggan Pengirim Retur :"}
          </p>
          <p className="font-bold text-slate-900 text-xs">{party?.name || "-"}</p>
          <p className="text-slate-500 text-[10.5px]">{party?.address || (isPurchase ? "Alamat Supplier" : "Alamat Pelanggan")}</p>
          <p className="text-slate-500 text-[10.5px]">Telp: {party?.phone || "-"}</p>
          {source?.invoice_no && (
            <p className="text-slate-500 text-[10.5px]">
              Faktur Asal: <strong className="font-mono text-slate-700">{source.invoice_no}</strong>
            </p>
          )}
        </div>
        <div className="p-2.5 bg-slate-50 rounded-lg border border-slate-200 text-right">
          <p className="font-semibold text-slate-600 text-[10.5px]">
            {isPurchase ? "Gudang Pengirim Apotek :" : "Gudang Penerima Apotek :"}
          </p>
          <p className="font-bold text-slate-900 text-xs">{ret.warehouse?.name || "Gudang Utama"}</p>
          <p className="text-slate-500 text-[10.5px]">
            Alasan Retur: <strong>{ret.reason || "-"}</strong>
          </p>
          {isPurchase && ret.pbf_return_doc_no && (
            <p className="text-emerald-700 text-[10.5px] font-bold">No Nota Retur PBF: {ret.pbf_return_doc_no}</p>
          )}
        </div>
      </div>

      <table className="w-full border-collapse border border-slate-300 text-left mt-2 text-[10.5px]">
        <thead className="bg-slate-100 font-semibold text-slate-700">
          <tr>
            <th className="border border-slate-300 p-1.5 text-center w-8">No</th>
            <th className="border border-slate-300 p-1.5">Kode & Nama Obat</th>
            <th className="border border-slate-300 p-1.5 text-center">Batch & ED</th>
            <th className="border border-slate-300 p-1.5 text-center">Kondisi</th>
            <th className="border border-slate-300 p-1.5 text-right w-16">Qty Retur</th>
            <th className="border border-slate-300 p-1.5 text-right w-20">{isPurchase ? "Harga Pokok" : "Harga Jual"}</th>
            <th className="border border-slate-300 p-1.5 text-right w-24">Total</th>
          </tr>
        </thead>
        <tbody>
          {items.map((it, i) => (
            <tr key={it.id || i}>
              <td className="border border-slate-300 p-1.5 text-center">{i + 1}</td>
              <td className="border border-slate-300 p-1.5">
                <strong className="block text-slate-900">{it.product?.name}</strong>
                <span className="font-mono text-[9.5px] text-slate-500">{it.product?.code}</span>
              </td>
              <td className="border border-slate-300 p-1.5 text-center font-mono">
                <div>{it.batch_number || "-"}</div>
                <div className="text-slate-500">{formatDateOnly(it.expired_date)}</div>
              </td>
              <td className="border border-slate-300 p-1.5 text-center">
                <span className="px-1 py-0.2 bg-slate-100 rounded text-[9.5px]">
                  {it.item_condition || it.condition || "BAIK"}
                </span>
              </td>
              <td className="border border-slate-300 p-1.5 text-right font-bold text-rose-700">
                {it.qty} {it.unit?.name || "PCS"}
              </td>
              <td className="border border-slate-300 p-1.5 text-right font-mono">{formatCurrency(it.unit_price)}</td>
              <td className="border border-slate-300 p-1.5 text-right font-semibold font-mono">
                {formatCurrency(it.total_amount)}
              </td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr>
            <td colSpan={6} className="border border-slate-300 p-1.5 text-right font-bold">
              Subtotal Nilai Retur :
            </td>
            <td className="border border-slate-300 p-1.5 text-right font-bold font-mono">{formatCurrency(subtotal || total)}</td>
          </tr>
          {discount > 0 && (
            <tr>
              <td colSpan={6} className="border border-slate-300 p-1.5 text-right font-bold">
                Diskon :
              </td>
              <td className="border border-slate-300 p-1.5 text-right font-bold font-mono">- {formatCurrency(discount)}</td>
            </tr>
          )}
          {tax > 0 && (
            <tr>
              <td colSpan={6} className="border border-slate-300 p-1.5 text-right font-bold">
                Pajak (PPN) :
              </td>
              <td className="border border-slate-300 p-1.5 text-right font-bold font-mono">{formatCurrency(tax)}</td>
            </tr>
          )}
          {otherCost > 0 && (
            <tr>
              <td colSpan={6} className="border border-slate-300 p-1.5 text-right font-bold">
                Biaya Lain :
              </td>
              <td className="border border-slate-300 p-1.5 text-right font-bold font-mono">{formatCurrency(otherCost)}</td>
            </tr>
          )}
          <tr>
            <td colSpan={6} className="border border-slate-300 p-1.5 text-right font-bold text-rose-700">
              {isPurchase ? "Total Nilai Retur Pembelian :" : "Total Nilai Retur Penjualan :"}
            </td>
            <td className="border border-slate-300 p-1.5 text-right font-bold font-mono text-rose-700">
              {formatCurrency(total)}
            </td>
          </tr>
        </tfoot>
      </table>

      {/* 4 SIGNATURE BOXES (STANDAR CDOB BPOM) */}
      <div className="grid grid-cols-4 gap-2 pt-6 text-center text-[10px]">
        {signatures.map((s, i) => (
          <div key={i} className="border border-slate-200 p-2 rounded">
            <p className="text-slate-600 mb-12">{s.title}</p>
            <p className="font-bold underline">
              {s.name || "( ".padEnd(32, " ") + ")"}
            </p>
            <p className="text-slate-400">
              {s.name ? (s.date ? formatDate(s.date) : "(               )") : s.note}
            </p>
          </div>
        ))}
      </div>
    </div>
  );
}
