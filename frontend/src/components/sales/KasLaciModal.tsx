"use client";

import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Wallet, X, RefreshCw } from "lucide-react";
import { api, formatCurrency } from "@/lib/api";

const todayIso = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
};

const methodLabel = (m: string) =>
  ({ CASH: "Tunai", TUNAI: "Tunai", TRANSFER: "Transfer", BANK: "Bank", QRIS: "QRIS", DEBIT: "Kartu Debit", CREDIT: "Kartu Kredit", EMONEY: "E-Money", "E-MONEY": "E-Money" } as Record<string, string>)[m] || m;

/** Kas laci kasir: saldo akun 1-1110 dari jurnal + ringkasan penjualan kasir pada tanggal yang dipilih. */
export function KasLaciModal({ onClose }: { onClose: () => void }) {
  const [date, setDate] = useState(todayIso());

  const { data, isLoading, isFetching, refetch, error } = useQuery({
    queryKey: ["cash-drawer", date],
    queryFn: async () => (await api.get(`/sales/cash-drawer?date=${date}`)).data?.data,
  });

  const row = (label: string, value: React.ReactNode, cls = "") => (
    <div className={`flex justify-between py-1 border-b border-slate-100 ${cls}`}>
      <span className="text-slate-600">{label}</span>
      <span className="font-mono font-semibold">{value}</span>
    </div>
  );

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
      <div className="bg-white rounded-xl shadow-xl w-full max-w-md text-xs">
        <div className="flex items-center justify-between border-b px-4 py-2.5">
          <h3 className="font-bold text-sm text-slate-800 flex items-center gap-1.5">
            <Wallet className="w-4 h-4 text-amber-600" />
            Kas Laci Kasir
          </h3>
          <button type="button" onClick={onClose} className="p-1 hover:bg-slate-100 rounded">
            <X className="w-4 h-4 text-slate-500" />
          </button>
        </div>

        <div className="p-4 space-y-3">
          <div className="flex items-center gap-2">
            <label className="text-slate-600 font-semibold">Tanggal</label>
            <input
              type="date"
              value={date}
              max={todayIso()}
              onChange={(e) => setDate(e.target.value || todayIso())}
              className="h-7 px-2 border border-slate-300 rounded"
            />
            <button
              type="button"
              onClick={() => refetch()}
              className="h-7 px-2 border border-slate-300 rounded hover:bg-slate-50 inline-flex items-center gap-1"
              title="Muat ulang"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${isFetching ? "animate-spin" : ""}`} />
            </button>
          </div>

          {isLoading ? (
            <div className="py-6 text-center text-slate-400">Memuat...</div>
          ) : error ? (
            <div className="py-3 text-rose-600 font-semibold">
              {(error as any)?.response?.data?.message || "Gagal memuat kas laci"}
            </div>
          ) : data ? (
            <>
              <div className="text-slate-500">
                Akun <b>{data.account_code} {data.account_name}</b> (dihitung dari jurnal)
              </div>
              <div>
                {row("Saldo awal hari", formatCurrency(data.opening_balance))}
                {row("Kas masuk", <span className="text-emerald-700">+{formatCurrency(data.cash_in)}</span>)}
                {row("Kas keluar", <span className="text-rose-600">-{formatCurrency(data.cash_out)}</span>)}
                {row("Saldo akhir / isi laci seharusnya", <span className="text-base">{formatCurrency(data.closing_balance)}</span>, "bg-amber-50 px-1")}
              </div>

              <div>
                <div className="font-semibold text-slate-700 mb-1">
                  Penjualan kasir: {data.pos_count} transaksi, {formatCurrency(data.pos_total)}
                </div>
                {(data.pos_payments || []).length === 0 ? (
                  <div className="text-slate-400">Belum ada penjualan kasir pada tanggal ini.</div>
                ) : (
                  (data.pos_payments as any[]).map((p) => (
                    <div key={p.method} className="flex justify-between py-0.5">
                      <span className="text-slate-600">
                        {methodLabel(p.method)} ({p.count} trx)
                      </span>
                      <span className="font-mono">{formatCurrency(p.amount)}</span>
                    </div>
                  ))
                )}
              </div>
              <p className="text-[10px] text-slate-400">
                Bandingkan "Saldo akhir" dengan uang fisik di laci saat tutup kasir. Selisih menandakan transaksi yang belum dicatat.
              </p>
            </>
          ) : null}
        </div>
      </div>
    </div>
  );
}

/** Tombol "Kas Laci" yang membuka modal kas laci sendiri. */
export function KasLaciButton({ label = "Kas Laci", className }: { label?: string; className?: string }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className={
          className ||
          "h-6 px-2.5 bg-white hover:bg-slate-50 border border-slate-300 text-slate-700 font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition"
        }
      >
        <Wallet className="w-3.5 h-3.5 text-amber-600" />
        <span>{label}</span>
      </button>
      {open && <KasLaciModal onClose={() => setOpen(false)} />}
    </>
  );
}
