"use client";

import { useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";

/**
 * Saat dicetak (tombol Cetak maupun Ctrl+P), daftar berhalaman harus keluar utuh.
 * Selama cetak: nilai true dan halaman dipindah ke 1 agar nomor urut tetap benar.
 */
export function usePrintAll(page: number, setPage: (p: number) => void) {
  const [printing, setPrinting] = useState(false);
  const pageRef = useRef(page);
  const saved = useRef<number | null>(null);
  pageRef.current = page;

  useEffect(() => {
    const before = () => {
      saved.current = pageRef.current;
      flushSync(() => {
        setPrinting(true);
        setPage(1);
      });
    };
    const after = () => {
      setPrinting(false);
      if (saved.current !== null) setPage(saved.current);
      saved.current = null;
    };
    window.addEventListener("beforeprint", before);
    window.addEventListener("afterprint", after);
    return () => {
      window.removeEventListener("beforeprint", before);
      window.removeEventListener("afterprint", after);
    };
  }, [setPage]);

  return printing;
}
