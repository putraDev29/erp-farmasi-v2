"use client";

import { useEffect, useState } from "react";

/**
 * Navigasi keyboard standar untuk popup/modal tabel transaksi:
 * - ArrowUp / PageUp: pindah sorotan ke baris sebelumnya
 * - ArrowDown / PageDown: pindah sorotan ke baris berikutnya
 * - Enter: pilih / konfirmasi baris yang disorot
 * - Escape: tutup modal
 */
export function useModalKeyboardNav<T>({
  isOpen,
  items,
  onConfirm,
  onClose,
  rowAttr = "data-kbd-row",
  disabled = false,
  allowSelectTag = false,
}: {
  isOpen: boolean;
  items: T[];
  onConfirm: (item: T, index: number) => void;
  onClose: () => void;
  rowAttr?: string;
  disabled?: boolean;
  allowSelectTag?: boolean;
}) {
  const [activeIndex, setActiveIndex] = useState<number>(0);

  useEffect(() => {
    if (isOpen) {
      setActiveIndex(items.length > 0 ? 0 : -1);
    }
  }, [isOpen, items.length]);

  useEffect(() => {
    if (!isOpen || disabled) return;
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const tag = target?.tagName;
      if (e.key === "Escape") {
        e.preventDefault();
        onClose();
        return;
      }
      const isDown = e.key === "ArrowDown" || e.key === "PageDown";
      const isUp = e.key === "ArrowUp" || e.key === "PageUp";
      if (isDown || isUp) {
        if ((!allowSelectTag && tag === "SELECT") || items.length === 0) return;
        e.preventDefault();
        const next = isDown
          ? Math.min(items.length - 1, activeIndex < 0 ? 0 : activeIndex + 1)
          : Math.max(0, activeIndex < 0 ? 0 : activeIndex - 1);
        setActiveIndex(next);
        document
          .querySelector(`[${rowAttr}="${next}"]`)
          ?.scrollIntoView({ block: "nearest" });
        return;
      }
      if (e.key === "Enter") {
        if ((!allowSelectTag && tag === "SELECT") || tag === "BUTTON" || tag === "TEXTAREA") return;
        if (items.length === 0) return;
        e.preventDefault();
        const idx = activeIndex >= 0 && activeIndex < items.length ? activeIndex : 0;
        onConfirm(items[idx], idx);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [isOpen, disabled, items, activeIndex, onConfirm, onClose, rowAttr, allowSelectTag]);

  return { activeIndex, setActiveIndex };
}
