"use client";

import React, { useState, useEffect, useRef } from "react";
import { Search } from "lucide-react";
import { isNavDownKey } from "@/components/common/useModalKeyboardNav";

interface InlineItemSearchRowProps {
  rowNumber: number;
  leadingCells?: number;
  trailingCells: number;
  disabled?: boolean;
  placeholder?: string;
  onOpenModal: (initialKeyword: string) => void;
}

/** Fokus ke input cari item di baris kosong paling bawah. */
export function focusInlineItemSearch() {
  setTimeout(() => {
    const el = document.querySelector<HTMLInputElement>('[data-inline-item-search="true"]:not(:disabled)');
    if (el) {
      el.focus();
      el.select();
    }
  }, 40);
}

/** Fokus dan blok (select) kolom jumlah pada baris tertentu setelah item dipilih. */
export function focusRowQty(rowIdx: number) {
  setTimeout(() => {
    const el = document.querySelector<HTMLInputElement>(`[data-row-qty="${rowIdx}"]:not(:disabled)`);
    if (el) {
      el.focus();
      el.select();
    }
  }, 60);
}

/** Fokus ke kolom satuan pada baris tertentu; jika tidak ada dropdown satuan, langsung fokus ke baris item berikutnya. */
export function focusRowUnitOrNext(rowIdx: number) {
  const sel = document.querySelector<HTMLSelectElement>(`[data-row-unit="${rowIdx}"]:not(:disabled)`);
  if (sel) {
    sel.focus();
  } else {
    focusInlineItemSearch();
  }
}

export const InlineItemSearchRow: React.FC<InlineItemSearchRowProps> = ({
  rowNumber,
  leadingCells = 0,
  trailingCells,
  disabled = false,
  placeholder = "Ketik nama / kode item (jeda / Enter untuk cari)...",
  onOpenModal,
}) => {
  const [val, setVal] = useState("");
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current);
    };
  }, []);

  if (disabled) return null;

  const triggerOpen = (kw: string) => {
    if (timerRef.current) {
      clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    setVal("");
    onOpenModal(kw.trim());
  };

  return (
    <tr className="h-7 bg-emerald-50/35 hover:bg-emerald-50/60 border-b border-slate-200">
      {Array.from({ length: leadingCells }).map((_, i) => (
        <td key={`lead-${i}`} className="py-0.5 px-1.5 border-r border-slate-200" />
      ))}
      <td className="py-0.5 px-2 text-center text-slate-400 border-r border-slate-200 text-[10px]">
        {rowNumber}
      </td>
      <td className="py-0.5 px-2 font-mono text-slate-400 border-r border-slate-200 text-[10px]">
        <Search className="w-3 h-3 inline text-emerald-600" />
      </td>
      <td className="py-0.5 px-1.5 border-r border-slate-200 min-w-[210px]">
        <input
          type="text"
          data-inline-item-search="true"
          value={val}
          placeholder={placeholder}
          onClick={(e) => e.stopPropagation()}
          onChange={(e) => {
            const next = e.target.value;
            setVal(next);
            if (timerRef.current) clearTimeout(timerRef.current);
            if (next.trim().length > 0) {
              timerRef.current = setTimeout(() => {
                triggerOpen(next);
              }, 600);
            }
          }}
          onKeyDown={(e) => {
            if (e.key === "Enter" || isNavDownKey(e)) {
              e.preventDefault();
              triggerOpen(val);
            } else if (e.key === "Escape") {
              if (timerRef.current) clearTimeout(timerRef.current);
              setVal("");
            }
          }}
          autoComplete="off"
          className="w-full h-5 px-1.5 bg-white border border-emerald-300 rounded text-[11px] text-slate-900 placeholder:text-slate-400 focus:outline-none focus:border-emerald-600 focus:ring-1 focus:ring-emerald-500"
        />
      </td>
      {Array.from({ length: trailingCells }).map((_, i) => (
        <td key={`trail-${i}`} className="py-0.5 px-2 border-r border-slate-100 last:border-r-0" />
      ))}
    </tr>
  );
};
