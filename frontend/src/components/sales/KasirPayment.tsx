"use client";

import React from "react";
import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, Banknote, CreditCard, Plus, QrCode, Trash2 } from "lucide-react";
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

/** Satu baris pembayaran kasir. Satu transaksi bisa punya beberapa baris (mis. tunai + QRIS). */
export interface KasirPay {
  key: string;
  method: KasirMethod;
  amount: number;
  e_money_id: string;
  reference_no: string;
  /** Kosong = akun bawaan sesuai metode. */
  account_id: string;
}

let paySeq = 0;
export const newKasirPay = (method: KasirMethod = "CASH", amount = 0): KasirPay => ({
  key: `pay-${++paySeq}`,
  method,
  amount,
  e_money_id: "",
  reference_no: "",
  account_id: "",
});

const round2 = (v: number) => Math.round(v * 100) / 100;

export const kasirPaysTotal = (pays: KasirPay[]) => round2(pays.reduce((s, p) => s + (Number(p.amount) || 0), 0));

export function kasirPaysFromSale(payments: any[]): KasirPay[] {
  return payments.map((p) => ({
    ...newKasirPay(kasirMethodFromPayment(p), Number(p.amount) || 0),
    e_money_id: p.e_money_id || "",
    reference_no: p.reference_no && p.reference_no !== "TUNAI" ? p.reference_no : "",
    account_id: p.account_id || "",
  }));
}

/** Samakan jumlah semua baris dengan total: baris terakhir menampung selisih, baris yang tidak terpakai dibuang. */
export function fitKasirPays(pays: KasirPay[], total: number): KasirPay[] {
  let left = round2(total);
  const out: KasirPay[] = [];
  pays.forEach((p, i) => {
    const amount = i === pays.length - 1 ? left : Math.min(Number(p.amount) || 0, left);
    left = round2(left - amount);
    if (amount > 0) out.push({ ...p, amount });
  });
  return out.length > 0 ? out : [{ ...pays[0], amount: round2(total) }];
}

/** Akun kas/bank bawaan: tunai ke kas laci, kartu & QRIS ke akun QRIS/bank. */
export function defaultKasirAccountId(method: KasirMethod, accounts: any[]): string {
  const code = (c: string) => accounts.find((a) => a.code === c);
  const name = (n: string) => accounts.find((a) => String(a.name || "").toUpperCase().includes(n));
  const acc =
    method === "CASH"
      ? code("1-1110") || name("KAS KECIL") || accounts[0]
      : code("1-1132") || name("QRIS") || code("1-1120") || name("BANK");
  return acc?.id || "";
}

/** Pesan kesalahan selain selisih nominal; kosong bila semua baris lengkap. */
export function kasirPaysError(pays: KasirPay[]): string {
  if (pays.some((p) => p.method === "EMONEY" && !p.e_money_id)) return "Pilih jenis E-Money / QRIS terlebih dahulu.";
  if (pays.some((p) => !(Number(p.amount) > 0))) return "Nominal setiap metode bayar harus lebih dari 0.";
  return "";
}

export function kasirPaysPayload(pays: KasirPay[], accounts: any[]) {
  return pays.map((p) => ({
    method: p.method,
    amount: Number(p.amount) || 0,
    e_money_id: p.method === "EMONEY" ? p.e_money_id : undefined,
    reference_no: p.method === "CASH" ? "TUNAI" : p.reference_no,
    account_id: p.account_id || defaultKasirAccountId(p.method, accounts) || undefined,
  }));
}

/** Nama metode dari pembayaran tersimpan, mis. "Tunai" atau kode e-money-nya. */
export function kasirPaymentName(p: any): string {
  const m = kasirMethodFromPayment(p);
  if (m === "EMONEY" && p.e_money) return p.e_money.code;
  return m === "CARD" ? "Kartu" : KASIR_METHOD_LABEL[m];
}

interface EditorProps {
  pays: KasirPay[];
  onChange: (pays: KasirPay[]) => void;
  total: number;
  accounts: any[];
}

const METHODS: { value: KasirMethod; icon: React.ReactNode }[] = [
  { value: "CASH", icon: <Banknote className="w-4 h-4" /> },
  { value: "CARD", icon: <CreditCard className="w-4 h-4" /> },
  { value: "EMONEY", icon: <QrCode className="w-4 h-4" /> },
];

/** Pembayaran kasir: satu atau beberapa metode, jumlahnya harus sama dengan total tagihan. */
export const KasirPaymentsEditor: React.FC<EditorProps> = ({ pays, onChange, total, accounts }) => {
  const { data: eMoneys = [] } = useQuery<any[]>({
    queryKey: ["e-moneys", ""],
    queryFn: async () => {
      const res = await api.get("/e-moneys?search=");
      return res.data?.data || [];
    },
  });

  const multi = pays.length > 1;
  const update = (i: number, patch: Partial<KasirPay>) =>
    onChange(pays.map((p, x) => (x === i ? { ...p, ...patch } : p)));

  // Kekurangan tagihan otomatis masuk ke metode berikutnya. Bila jumlahnya jadi lebih,
  // baris lain dikurangi mulai dari yang paling bawah.
  const setAmount = (i: number, amount: number) => {
    const next = pays.map((p, x) => (x === i ? { ...p, amount } : p));
    if (i + 1 < next.length) {
      const others = kasirPaysTotal(next.filter((_, x) => x !== i + 1));
      next[i + 1] = { ...next[i + 1], amount: Math.max(0, round2(total - others)) };
    }
    let over = round2(kasirPaysTotal(next) - total);
    for (let x = next.length - 1; x >= 0 && over > 0; x--) {
      if (x === i) continue;
      const cut = Math.min(Number(next[x].amount) || 0, over);
      next[x] = { ...next[x], amount: round2(next[x].amount - cut) };
      over = round2(over - cut);
    }
    onChange(next);
  };

  const add = () => {
    const unused = (["CASH", "EMONEY", "CARD"] as KasirMethod[]).find((m) => !pays.some((p) => p.method === m));
    onChange([...pays, newKasirPay(unused || "EMONEY", Math.max(0, round2(total - kasirPaysTotal(pays))))]);
  };

  /** Selesai mengisi baris terakhir tapi masih kurang: munculkan metode berikutnya berisi kekurangannya. */
  const addIfShort = (i: number): boolean => {
    if (i !== pays.length - 1 || !(pays[i].amount > 0) || total - kasirPaysTotal(pays) <= 0.5) return false;
    add();
    return true;
  };

  const remove = (i: number) => onChange(fitKasirPays(pays.filter((_, x) => x !== i), total));

  const label = "w-28 text-right font-medium text-slate-700 shrink-0";
  return (
    <div className="space-y-2">
      {pays.map((p, i) => (
        <div key={p.key} className={multi ? "border border-slate-200 rounded-lg p-2 space-y-1.5 bg-slate-50/60" : "space-y-1.5"}>
          {multi && (
            <div className="flex items-center justify-between">
              <span className="font-bold text-slate-700">Pembayaran {i + 1}</span>
              <button
                type="button"
                onClick={() => remove(i)}
                className="p-0.5 text-rose-500 hover:text-rose-700"
                title="Hapus metode bayar ini"
              >
                <Trash2 className="w-3.5 h-3.5" />
              </button>
            </div>
          )}

          <div className="flex items-center gap-2">
            <label className={label}>Metode Bayar :</label>
            <div className="flex-1 grid grid-cols-3 gap-1.5">
              {METHODS.map((o) => (
                <button
                  key={o.value}
                  type="button"
                  onClick={() => p.method !== o.value && update(i, { method: o.value, account_id: "", reference_no: "" })}
                  className={`h-9 px-1.5 rounded border flex flex-col items-center justify-center gap-0.5 text-[10.5px] font-semibold transition ${
                    p.method === o.value
                      ? "bg-emerald-600 border-emerald-700 text-white shadow-sm"
                      : "bg-white border-slate-300 text-slate-700 hover:bg-emerald-50 hover:border-emerald-400"
                  }`}
                >
                  {o.icon}
                  <span className="leading-none">{KASIR_METHOD_LABEL[o.value]}</span>
                </button>
              ))}
            </div>
          </div>

          {p.method === "EMONEY" && (
            <div className="flex items-center gap-2">
              <label className={label}>
                E-Money <span className="text-rose-500">*</span> :
              </label>
              <select
                value={p.e_money_id}
                onChange={(e) => update(i, { e_money_id: e.target.value })}
                className={`flex-1 min-w-0 h-7 px-2 border rounded text-xs font-semibold bg-white focus:outline-none focus:border-sky-500 ${
                  p.e_money_id ? "border-slate-300" : "border-amber-400"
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

          {p.method !== "CASH" && (
            <div className="flex items-center gap-2">
              <label className={label}>No. Referensi :</label>
              <input
                value={p.reference_no}
                onChange={(e) => update(i, { reference_no: e.target.value })}
                placeholder={p.method === "CARD" ? "No. approval / 4 digit kartu" : "No. referensi transaksi"}
                className="flex-1 min-w-0 h-7 px-2 border border-slate-300 rounded text-xs font-mono bg-white focus:outline-none focus:border-sky-500"
              />
            </div>
          )}

          <div className="flex items-center gap-2">
            <label className={label}>Kas / Bank :</label>
            <select
              value={p.account_id || defaultKasirAccountId(p.method, accounts)}
              onChange={(e) => update(i, { account_id: e.target.value })}
              className="flex-1 min-w-0 h-7 px-2 border border-slate-300 rounded text-xs bg-white focus:outline-none focus:border-sky-500"
            >
              <option value="">-- Pilih Akun Kas / Bank --</option>
              {accounts.map((a: any) => (
                <option key={a.id} value={a.id}>
                  {a.code} — {a.name}
                </option>
              ))}
            </select>
          </div>

          <div className="flex items-center gap-2">
            <label className={label}>Nominal :</label>
            <input
              type="number"
              step="any"
              min="0"
              autoFocus={i === 0}
              value={p.amount === 0 ? "" : p.amount}
              placeholder="0"
              onChange={(e) => setAmount(i, parseFloat(e.target.value) || 0)}
              onFocus={(e) => e.target.select()}
              onKeyDown={(e) => {
                if ((e.key === "Enter" || (e.key === "Tab" && !e.shiftKey)) && addIfShort(i)) e.preventDefault();
              }}
              onBlur={(e) => {
                // Klik tombol (Simpan, Tambah, dll.) ditangani tombolnya sendiri
                if (!(e.relatedTarget instanceof HTMLButtonElement)) addIfShort(i);
              }}
              className="flex-1 min-w-0 h-7 px-2.5 text-right font-mono font-bold text-xs border border-slate-300 rounded focus:border-sky-500 focus:outline-none bg-white"
            />
          </div>
        </div>
      ))}

      <div className="flex flex-wrap items-center justify-end gap-1.5">
        <button
          type="button"
          onClick={add}
          className="px-2 py-1 bg-white hover:bg-sky-50 border border-sky-400 text-sky-700 rounded text-[10.5px] font-bold inline-flex items-center gap-1"
        >
          <Plus className="w-3 h-3" /> Tambah Metode Bayar
        </button>
        <button
          type="button"
          onClick={() => onChange(fitKasirPays(pays, total))}
          className="px-2 py-1 bg-emerald-100 hover:bg-emerald-200 border border-emerald-400 text-emerald-900 rounded text-[10.5px] font-bold"
        >
          Uang Pas
        </button>
      </div>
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
