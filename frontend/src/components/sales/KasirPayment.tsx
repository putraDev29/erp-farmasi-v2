"use client";

import React from "react";
import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, Banknote, CreditCard, QrCode } from "lucide-react";
import { api } from "@/lib/api";

export type KasirMethod = "CASH" | "CARD" | "EMONEY";

export const KASIR_METHOD_LABEL: Record<KasirMethod, string> = {
  CASH: "Tunai",
  CARD: "Kartu Kredit / Debit",
  EMONEY: "E-Money / QRIS",
};

/** Metode bayar kasir dari data pembayaran tersimpan. */
export function kasirMethodFromPayment(p: any): KasirMethod {
  const m = String(p?.method || "").toUpperCase();
  if (m === "CARD" || m === "KARTU" || m === "CREDIT_CARD") return "CARD";
  if (m === "EMONEY" || m === "QRIS" || p?.e_money_id) return "EMONEY";
  return "CASH";
}

interface PickerProps {
  method: KasirMethod;
  onMethodChange: (m: KasirMethod) => void;
  eMoneyId: string;
  onEMoneyChange: (id: string) => void;
  refNo: string;
  onRefNoChange: (v: string) => void;
}

/** Pilihan metode bayar kasir: Tunai, Kartu Kredit, E-Money (QRIS, bank, dll dari master E-Money). */
export const KasirPaymentMethodPicker: React.FC<PickerProps> = ({
  method,
  onMethodChange,
  eMoneyId,
  onEMoneyChange,
  refNo,
  onRefNoChange,
}) => {
  const { data: eMoneys = [] } = useQuery<any[]>({
    queryKey: ["e-moneys", ""],
    queryFn: async () => {
      const res = await api.get("/e-moneys?search=");
      return res.data?.data || [];
    },
  });

  const opts: { value: KasirMethod; icon: React.ReactNode }[] = [
    { value: "CASH", icon: <Banknote className="w-4 h-4" /> },
    { value: "CARD", icon: <CreditCard className="w-4 h-4" /> },
    { value: "EMONEY", icon: <QrCode className="w-4 h-4" /> },
  ];

  return (
    <div className="space-y-1.5">
      <div className="flex items-start gap-2">
        <label className="w-32 text-right font-medium text-slate-700 shrink-0 pt-1.5">Metode Bayar :</label>
        <div className="flex-1 grid grid-cols-3 gap-1.5">
          {opts.map((o) => {
            const active = method === o.value;
            return (
              <button
                key={o.value}
                type="button"
                onClick={() => onMethodChange(o.value)}
                className={`h-9 px-1.5 rounded border flex flex-col items-center justify-center gap-0.5 text-[10.5px] font-semibold transition ${
                  active
                    ? "bg-emerald-600 border-emerald-700 text-white shadow-sm"
                    : "bg-white border-slate-300 text-slate-700 hover:bg-emerald-50 hover:border-emerald-400"
                }`}
              >
                {o.icon}
                <span className="leading-none">{KASIR_METHOD_LABEL[o.value]}</span>
              </button>
            );
          })}
        </div>
      </div>

      {method === "EMONEY" && (
        <div className="flex items-center gap-2">
          <label className="w-32 text-right font-medium text-slate-700 shrink-0">
            E-Money <span className="text-rose-500">*</span> :
          </label>
          <select
            value={eMoneyId}
            onChange={(e) => onEMoneyChange(e.target.value)}
            className={`flex-1 h-7 px-2 border rounded text-xs font-semibold bg-white focus:outline-none focus:border-sky-500 ${
              eMoneyId ? "border-slate-300" : "border-amber-400"
            }`}
          >
            <option value="">-- Pilih E-Money / QRIS / Bank --</option>
            {eMoneys.map((em: any) => (
              <option key={em.id} value={em.id}>
                {em.code} — {em.description || em.name}
              </option>
            ))}
          </select>
        </div>
      )}

      {method !== "CASH" && (
        <div className="flex items-center gap-2">
          <label className="w-32 text-right font-medium text-slate-700 shrink-0">No. Referensi :</label>
          <input
            value={refNo}
            onChange={(e) => onRefNoChange(e.target.value)}
            placeholder={method === "CARD" ? "No. approval / 4 digit kartu" : "No. referensi transaksi"}
            className="flex-1 h-7 px-2 border border-slate-300 rounded text-xs font-mono bg-white focus:outline-none focus:border-sky-500"
          />
        </div>
      )}
    </div>
  );
};

interface MismatchProps {
  isOpen: boolean;
  total: number;
  paid: number;
  onClose: () => void;
  /** Samakan nominal bayar dengan total. */
  onAdjust: () => void;
}

const rp = (v: number) => "Rp " + Math.round(v).toLocaleString("id-ID");

/** Modal peringatan: nominal bayar kasir harus pas, tidak boleh kurang atau lebih. */
export const KasirAmountMismatchModal: React.FC<MismatchProps> = ({ isOpen, total, paid, onClose, onAdjust }) => {
  if (!isOpen) return null;
  const diff = paid - total;
  const kurang = diff < 0;
  return (
    <div className="fixed inset-0 z-[70] bg-black/50 flex items-center justify-center p-4" onClick={onClose}>
      <div
        onClick={(e) => e.stopPropagation()}
        className="bg-white rounded-lg shadow-2xl max-w-sm w-full border border-amber-300 overflow-hidden text-xs"
      >
        <div className="flex items-center gap-2 px-4 py-2.5 bg-amber-50 border-b border-amber-200">
          <AlertTriangle className="w-5 h-5 text-amber-600" />
          <h3 className="text-sm font-bold text-amber-900">Pembayaran {kurang ? "Kurang" : "Lebih"}</h3>
        </div>
        <div className="p-4 space-y-1.5">
          <div className="flex justify-between">
            <span className="text-slate-600">Total Tagihan</span>
            <span className="font-mono font-bold">{rp(total)}</span>
          </div>
          <div className="flex justify-between">
            <span className="text-slate-600">Nominal Bayar</span>
            <span className="font-mono font-bold">{rp(paid)}</span>
          </div>
          <div
            className={`flex justify-between border-t border-slate-200 pt-1.5 font-bold ${
              kurang ? "text-rose-700" : "text-sky-700"
            }`}
          >
            <span>{kurang ? "Kurang" : "Lebih"}</span>
            <span className="font-mono">{rp(Math.abs(diff))}</span>
          </div>
          <p className="pt-1 text-slate-600">
            Nominal pembayaran di kasir harus <strong>sama persis</strong> dengan total tagihan, tidak boleh kurang
            maupun lebih.
          </p>
        </div>
        <div className="flex justify-end gap-2 px-4 py-2.5 bg-slate-50 border-t border-slate-200">
          <button type="button" onClick={onClose} className="px-3 py-1.5 border border-slate-300 rounded text-slate-700 hover:bg-white">
            Perbaiki Nominal
          </button>
          <button
            type="button"
            onClick={onAdjust}
            className="px-3 py-1.5 bg-emerald-600 hover:bg-emerald-700 text-white font-semibold rounded"
          >
            Samakan dengan Total ({rp(total)})
          </button>
        </div>
      </div>
    </div>
  );
};
