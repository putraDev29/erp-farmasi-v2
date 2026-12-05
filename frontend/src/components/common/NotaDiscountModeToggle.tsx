"use client";

import React from "react";

export type NotaDiscountMode = "PERSEN" | "NOMINAL";

/** Mode awal dari data tersimpan: ada Pot % / Pot Nota % → persen, hanya nominal → nominal. */
export function inferNotaDiscountMode(discountPercent: number, notaDiscountPercent: number, nominal: number): NotaDiscountMode {
  if ((Number(discountPercent) || 0) > 0 || (Number(notaDiscountPercent) || 0) > 0) return "PERSEN";
  return (Number(nominal) || 0) > 0 ? "NOMINAL" : "PERSEN";
}

interface Props {
  mode: NotaDiscountMode;
  onChange: (mode: NotaDiscountMode) => void;
  disabled?: boolean;
}

/** Checklist pilihan potongan nota: Persen (Pot % + Pot Nota %) atau Nominal (Nom Potongan). */
export const NotaDiscountModeToggle: React.FC<Props> = ({ mode, onChange, disabled }) => {
  const box = (value: NotaDiscountMode, label: string) => (
    <label
      className={`flex items-center gap-1 ${disabled ? "cursor-not-allowed opacity-60" : "cursor-pointer"}`}
      title={value === "PERSEN" ? "Potongan dihitung dari Pot % dan Pot Nota %" : "Potongan diisi langsung dalam rupiah"}
    >
      <input
        type="checkbox"
        className="w-3 h-3 accent-sky-600"
        checked={mode === value}
        disabled={disabled}
        onChange={() => onChange(value)}
      />
      <span className={mode === value ? "font-semibold text-sky-800" : "text-slate-600"}>{label}</span>
    </label>
  );
  return (
    <div className="h-6 px-1.5 flex items-center gap-2.5 border border-slate-300 rounded bg-white text-[11px]">
      {box("PERSEN", "%")}
      {box("NOMINAL", "Nominal")}
    </div>
  );
};

export default NotaDiscountModeToggle;
