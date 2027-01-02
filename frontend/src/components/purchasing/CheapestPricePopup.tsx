"use client";

import React, { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Search, TrendingDown, X } from "lucide-react";
import { api, formatCurrency, formatDate } from "@/lib/api";
import { isNavDownKey, isNavUpKey } from "@/components/common/useModalKeyboardNav";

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

const MONTHS = ["Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"];
const NO_ROWS: CheapestRow[] = [];

/**
 * Popup harga beli terakhir per supplier (termurah di atas) saat memilih item di Pesanan Pembelian.
 * Filter bulan / tahun dihitung server: harga terakhir tiap supplier di dalam periode itu.
 * Keyboard: ↑/↓ pindah baris, Enter = pakai baris yang disorot, Esc = tutup.
 */
export function CheapestPricePopup({
  productId,
  unitId,
  productName,
  rows: initialRows,
  currentSupplierId,
  onUse,
  onClose,
  defaultPrice,
  defaultUnit,
  onUseDefault,
}: {
  productId: string;
  unitId?: string;
  defaultPrice?: number;
  defaultUnit?: string;
  onUseDefault?: () => void;
  productName: string;
  rows: CheapestRow[];
  currentSupplierId: string;
  onUse: (row: CheapestRow) => void;
  onClose: () => void;
}) {
  const [keyword, setKeyword] = useState("");
  const [month, setMonth] = useState("");
  const [year, setYear] = useState("");
  // Baris yang disorot: -1 = harga default, 0.. = daftar supplier
  const [active, setActive] = useState(initialRows.length > 0 ? 0 : -1);

  const { data, isFetching, isError } = useQuery({
    queryKey: ["cheapest-price", productId, unitId || "", month, year],
    queryFn: async () => {
      const p = new URLSearchParams({ product_id: productId, unit_id: unitId || "", month, year });
      return (await api.get(`/purchases/cheapest-price?${p}`)).data?.data as { rows?: CheapestRow[]; years?: number[] };
    },
    enabled: !!productId,
    staleTime: 0,
  });
  const [years, setYears] = useState<number[]>([]);
  useEffect(() => {
    if (data?.years) setYears(data.years);
  }, [data]);

  const filtered = !!(month || year);
  const rows: CheapestRow[] = data ? data.rows || NO_ROWS : filtered ? NO_ROWS : initialRows;
  const price = (r: CheapestRow) => r.unit_price ?? r.base_price;
  const cheapest = rows[0];
  const current = rows.find((r) => r.supplier_id === currentSupplierId);
  const everSold = initialRows.some((r) => r.supplier_id === currentSupplierId);
  const unit = cheapest?.unit_name || cheapest?.base_unit || defaultUnit || "satuan";
  const diff = current && cheapest && current.supplier_id !== cheapest.supplier_id ? price(current) - price(cheapest) : 0;

  const q = keyword.trim().toLowerCase();
  const shown = q ? rows.filter((r) => `${r.supplier_name} ${r.supplier_code} ${r.invoice_no}`.toLowerCase().includes(q)) : rows;
  const minActive = onUseDefault ? -1 : 0;
  const sel = Math.min(active, shown.length - 1);

  const resetTo = (fn: () => void) => {
    fn();
    setActive(0);
  };

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (e.key === "Escape") {
        e.preventDefault();
        onClose();
      } else if ((isNavDownKey(e) || isNavUpKey(e)) && tag !== "SELECT") {
        e.preventDefault();
        const isDown = isNavDownKey(e);
        const next = isDown ? Math.min(shown.length - 1, sel + 1) : Math.max(minActive, sel - 1);
        setActive(next);
        document.querySelector(`[data-cheapest-row="${next}"]`)?.scrollIntoView({ block: "nearest" });
      } else if (e.key === "Enter" && tag !== "SELECT" && tag !== "BUTTON") {
        e.preventDefault();
        // e.repeat: Enter yang masih ditahan dari pilih item tidak boleh langsung memilih harga
        if (e.repeat || isFetching) return;
        if (sel >= 0 && shown[sel]) onUse(shown[sel]);
        else if (sel === -1 && active === -1 && onUseDefault) onUseDefault();
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  });

  const field = "h-8 rounded-md border border-slate-300 bg-white px-2 text-sm text-slate-800 focus:border-emerald-500 focus:outline-none";

  return (
    <div className="fixed inset-0 z-[70] flex items-center justify-center bg-black/40 p-4" onClick={onClose}>
      <div className="flex max-h-[92vh] w-full max-w-2xl flex-col rounded-xl bg-white shadow-2xl" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between border-b border-slate-200 px-5 py-3">
          <div>
            <h3 className="flex items-center gap-2 text-base font-bold text-slate-800">
              <TrendingDown className="h-5 w-5 text-emerald-600" /> Harga Beli Termurah
            </h3>
            <p className="text-xs text-slate-500">{productName}</p>
          </div>
          <button type="button" onClick={onClose} aria-label="Tutup" className="rounded p-1 text-slate-400 hover:bg-slate-100">
            <X className="h-5 w-5" />
          </button>
        </div>

        <div className="space-y-3 overflow-y-auto px-5 py-4">
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-[180px] flex-1">
              <Search className="pointer-events-none absolute left-2 top-2 h-4 w-4 text-slate-400" />
              <input
                autoFocus
                value={keyword}
                onChange={(e) => resetTo(() => setKeyword(e.target.value))}
                placeholder="Cari supplier / no. faktur..."
                className={`${field} w-full pl-8`}
              />
            </div>
            <select aria-label="Bulan" value={month} onChange={(e) => resetTo(() => setMonth(e.target.value))} className={field}>
              <option value="">Semua bulan</option>
              {MONTHS.map((m, i) => (
                <option key={m} value={i + 1}>{m}</option>
              ))}
            </select>
            <select aria-label="Tahun" value={year} onChange={(e) => resetTo(() => setYear(e.target.value))} className={field}>
              <option value="">Semua tahun</option>
              {years.map((y) => (
                <option key={y} value={y}>{y}</option>
              ))}
            </select>
          </div>

          {onUseDefault && (
            <div
              data-cheapest-row={-1}
              className={`flex items-center justify-between gap-3 rounded-lg border bg-slate-50 px-3 py-2 ${active === -1 ? "border-emerald-500 ring-2 ring-emerald-200" : "border-slate-200"}`}
            >
              <div className="text-sm text-slate-700">
                Harga default (master barang): <b>{formatCurrency(defaultPrice || 0)}</b> / {defaultUnit || unit}
                {cheapest && (defaultPrice || 0) > price(cheapest) && (
                  <span className="ml-2 text-xs font-semibold text-amber-700">lebih mahal {formatCurrency((defaultPrice || 0) - price(cheapest))} dari termurah</span>
                )}
              </div>
              <button type="button" onClick={onUseDefault} className="whitespace-nowrap rounded-md border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100">
                Pakai harga default
              </button>
            </div>
          )}
          {shown.length === 0 && (
            <div className="rounded-lg border border-slate-200 px-3 py-6 text-center text-sm text-slate-500">
              {isFetching
                ? "Memuat harga..."
                : isError
                  ? "Gagal mengambil harga. Coba ganti filter atau buka ulang."
                  : filtered || q
                    ? "Tidak ada pembelian yang cocok dengan pencarian / periode ini."
                    : "Barang ini belum pernah dibeli dari supplier mana pun (belum ada faktur pembelian terverifikasi)."}
            </div>
          )}
          {diff > 0 && (
            <div className="rounded-lg border border-amber-300 bg-amber-50 px-3 py-2 text-sm text-amber-800">
              Supplier item ini lebih mahal <b>{formatCurrency(diff)}</b> per {unit} dibanding <b>{cheapest.supplier_name}</b>.
            </div>
          )}
          {!everSold && currentSupplierId && (
            <div className="rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-xs text-slate-600">
              Supplier item ini belum pernah menjual barang ini.
            </div>
          )}
          {shown.length > 0 && <div className={`overflow-x-auto rounded-lg border border-slate-200 ${isFetching && filtered ? "opacity-60" : ""}`}>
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
                {shown.map((r, i) => {
                  const isCheapest = r === cheapest;
                  return (
                    <tr
                      key={r.supplier_id}
                      data-cheapest-row={i}
                      onClick={() => setActive(i)}
                      onDoubleClick={() => onUse(r)}
                      className={`cursor-pointer ${isCheapest ? "bg-emerald-50" : r.supplier_id === currentSupplierId ? "bg-blue-50" : ""} ${i === sel ? "outline outline-2 -outline-offset-2 outline-emerald-500" : ""}`}
                    >
                      <td className="px-3 py-2">
                        <div className="font-semibold text-slate-800">
                          {r.supplier_name}
                          {isCheapest && <span className="ml-2 rounded bg-emerald-600 px-1.5 py-0.5 text-[10px] font-bold text-white">TERMURAH</span>}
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
                          type="button"
                          onClick={() => onUse(r)}
                          className={`whitespace-nowrap rounded-md px-3 py-1.5 text-xs font-semibold text-white ${isCheapest ? "bg-emerald-600 hover:bg-emerald-700" : "bg-slate-600 hover:bg-slate-700"}`}
                        >
                          {r.supplier_id === currentSupplierId ? "Pakai harga ini" : "Pakai supplier & harga"}
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>}
          <p className="text-[11px] text-slate-500">
            Harga dari faktur pembelian terakhir tiap supplier{filtered ? " pada periode yang dipilih" : ""} yang sudah diverifikasi, setelah potongan, sebelum PPN.
          </p>
        </div>
        <div className="flex items-center justify-between border-t border-slate-200 px-5 py-3">
          <span className="text-xs text-slate-500">↑ ↓ pindah baris, Enter pilih, Esc tutup</span>
          <button type="button" onClick={onClose} className="rounded-md border border-slate-300 px-4 py-1.5 text-sm text-slate-700 hover:bg-slate-50">
            Tutup
          </button>
        </div>
      </div>
    </div>
  );
}
