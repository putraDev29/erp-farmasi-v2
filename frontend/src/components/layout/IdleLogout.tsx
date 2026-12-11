"use client";

import React, { useEffect, useRef, useState } from "react";
import { usePathname } from "next/navigation";
import { useAuthStore } from "@/lib/auth-store";
import { FLUSH_DRAFTS_EVENT } from "@/lib/formDraft";

/**
 * Logout otomatis bila tidak ada aktivitas (mouse, keyboard, sentuh, gulir) selama IDLE_MIN menit.
 * Satu menit sebelumnya muncul peringatan dengan tombol "Tetap Masuk". Aktivitas di tab lain ikut dihitung.
 * Draft form disimpan dulu sebelum keluar. Halaman Stasiun Cetak dikecualikan (harus selalu menyala).
 */
const IDLE_MIN = 30;
const WARN_SEC = 60;
const KEY = "last_activity";
const EXCLUDED = ["/sales/print-station"];

export function IdleLogout() {
  const pathname = usePathname();
  const logout = useAuthStore((s) => s.logout);
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const [left, setLeft] = useState<number | null>(null);
  const lastWrite = useRef(0);
  const excluded = EXCLUDED.some((p) => pathname?.startsWith(p));

  useEffect(() => {
    if (!isAuthenticated || excluded) return;
    const touch = () => {
      const now = Date.now();
      if (now - lastWrite.current < 5000) return; // cukup tiap 5 detik
      lastWrite.current = now;
      try {
        localStorage.setItem(KEY, String(now));
      } catch {
        /* abaikan */
      }
    };
    lastWrite.current = 0;
    touch();
    const events = ["mousemove", "mousedown", "keydown", "touchstart", "wheel", "scroll"];
    events.forEach((e) => window.addEventListener(e, touch, { passive: true, capture: true }));

    const tick = setInterval(() => {
      const last = Number(localStorage.getItem(KEY)) || Date.now();
      const remain = Math.round((last + IDLE_MIN * 60000 - Date.now()) / 1000);
      if (remain <= 0) {
        window.dispatchEvent(new Event(FLUSH_DRAFTS_EVENT));
        try {
          sessionStorage.setItem("logout_reason", `Anda keluar otomatis karena tidak ada aktivitas selama ${IDLE_MIN} menit. Isian form tersimpan sebagai draft.`);
        } catch {
          /* abaikan */
        }
        logout();
      } else {
        setLeft(remain <= WARN_SEC ? remain : null);
      }
    }, 1000);
    return () => {
      events.forEach((e) => window.removeEventListener(e, touch, { capture: true } as EventListenerOptions));
      clearInterval(tick);
    };
  }, [isAuthenticated, excluded, logout]);

  if (left === null) return null;
  return (
    <div className="fixed inset-0 z-[200] flex items-center justify-center bg-black/50 p-4">
      <div className="w-full max-w-sm rounded-xl bg-white p-5 text-center shadow-2xl">
        <div className="text-lg font-bold text-slate-800">Tidak ada aktivitas</div>
        <p className="mt-1 text-sm text-slate-600">
          Anda akan keluar otomatis dalam <b className="text-rose-600">{left} detik</b>. Isian form yang belum disimpan tetap tersimpan sebagai draft.
        </p>
        <button
          onClick={() => {
            localStorage.setItem(KEY, String(Date.now()));
            setLeft(null);
          }}
          className="mt-4 w-full rounded-md bg-emerald-600 py-2 font-bold text-white hover:bg-emerald-700"
        >
          Tetap Masuk
        </button>
      </div>
    </div>
  );
}
