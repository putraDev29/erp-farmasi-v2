"use client";

import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

/** Bagian nilai retur yang memotong satu faktur hutang/piutang. */
export interface ReturnAlloc {
  target_id: string;
  amount: number;
}

/**
 * Status checklist satu baris retur di form Bayar Hutang / Bayar Piutang.
 * Nilai retur boleh dibagi ke beberapa faktur (allocs).
 * - allocs kosong => dana retur lewat akun kas (Kode Akun di header)
 * - jumlah allocs < nilai retur => masih menunggu faktur lain dicentang
 */
export interface ReturnSettleChoice {
  checked: boolean;
  allocs: ReturnAlloc[];
}

export const EMPTY_RETURN_CHOICE: ReturnSettleChoice = { checked: false, allocs: [] };
export const RETURN_EPS = 0.001;

export const sumAllocs = (s?: ReturnSettleChoice) => (s?.allocs || []).reduce((t, a) => t + a.amount, 0);

/** Tambahkan potongan ke allocs (gabung bila faktur sama). */
export const addAlloc = (allocs: ReturnAlloc[], target_id: string, amount: number): ReturnAlloc[] =>
  allocs.some((a) => a.target_id === target_id)
    ? allocs.map((a) => (a.target_id === target_id ? { ...a, amount: a.amount + amount } : a))
    : [...allocs, { target_id, amount }];

// ---------------------------------------------------------------------------
// Tooltip teks (hover) — tidak interaktif
// ---------------------------------------------------------------------------

export function useHoverTooltip() {
  const [state, setState] = useState<{ key: string; anchor: HTMLElement } | null>(null);
  const show = useCallback((key: string, anchor: HTMLElement) => {
    setState((prev) => (prev && prev.key === key && prev.anchor === anchor ? prev : { key, anchor }));
  }, []);
  const hide = useCallback(() => setState(null), []);
  return { state, show, hide };
}

interface HoverTextTooltipProps {
  anchor: HTMLElement;
  children: React.ReactNode;
}

export function HoverTextTooltip({ anchor, children }: HoverTextTooltipProps) {
  const ref = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState<{ top: number; left: number } | null>(null);

  const updatePos = useCallback(() => {
    if (!ref.current) return;
    const r = anchor.getBoundingClientRect();
    const h = ref.current.offsetHeight;
    const w = ref.current.offsetWidth;
    let top = r.bottom + 4;
    if (top + h > window.innerHeight - 8) top = Math.max(8, r.top - h - 4);
    const left = Math.min(Math.max(8, r.left + 24), Math.max(8, window.innerWidth - w - 8));
    setPos((prev) => (prev && prev.top === top && prev.left === left ? prev : { top, left }));
  }, [anchor]);

  useLayoutEffect(() => {
    updatePos();
  });

  useEffect(() => {
    window.addEventListener("scroll", updatePos, true);
    window.addEventListener("resize", updatePos);
    return () => {
      window.removeEventListener("scroll", updatePos, true);
      window.removeEventListener("resize", updatePos);
    };
  }, [updatePos]);

  if (typeof document === "undefined") return null;

  return createPortal(
    <div
      ref={ref}
      role="tooltip"
      style={{
        position: "fixed",
        top: pos?.top ?? -9999,
        left: pos?.left ?? -9999,
        visibility: pos ? "visible" : "hidden",
      }}
      className="z-[60] pointer-events-none max-w-[360px] bg-slate-800 text-white text-[11px] leading-snug rounded-md shadow-lg px-2.5 py-1.5 space-y-0.5"
    >
      {children}
    </div>,
    document.body
  );
}

