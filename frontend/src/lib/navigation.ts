"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";

/**
 * Kembali ke halaman terakhir yang dibuka (riwayat browser), sehingga daftar
 * kembali ke filter / halaman / pencarian sebelumnya. Bila halaman dibuka
 * langsung (tab baru, link, refresh tanpa riwayat), pindah ke `fallback`.
 */
export function useGoBack(fallback: string) {
  const router = useRouter();
  return useCallback(() => {
    if (typeof window !== "undefined" && window.history.length > 1) {
      router.back();
    } else {
      router.push(fallback);
    }
  }, [router, fallback]);
}

// Setelah aplikasi selesai hydrate, state boleh langsung dibaca dari sessionStorage
// tanpa risiko beda tampilan server vs client.
let appHydrated = false;
const PREFIX = "ps:";

/** Hapus semua filter daftar yang diingat (dipanggil saat pindah unit / cabang / logout). */
export function clearPersistedFilters() {
  if (typeof window === "undefined") return;
  try {
    Object.keys(window.sessionStorage).filter((k) => k.startsWith(PREFIX)).forEach((k) => window.sessionStorage.removeItem(k));
  } catch {
    /* abaikan */
  }
}

function readStored<T>(key: string): { ok: boolean; value?: T } {
  if (typeof window === "undefined") return { ok: false };
  try {
    const raw = window.sessionStorage.getItem(PREFIX + key);
    if (raw === null) return { ok: false };
    return { ok: true, value: JSON.parse(raw) as T };
  } catch {
    return { ok: false };
  }
}

function writeStored<T>(key: string, value: T) {
  if (typeof window === "undefined") return;
  try {
    window.sessionStorage.setItem(PREFIX + key, JSON.stringify(value));
  } catch {
    /* storage penuh / diblokir: abaikan */
  }
}

/**
 * useState yang diingat selama tab browser terbuka (sessionStorage).
 * Dipakai untuk filter, pencarian, urutan dan nomor halaman di halaman daftar,
 * supaya saat kembali dari halaman detail data yang tampil sama seperti sebelumnya.
 */
export function usePersistedState<T>(key: string, initial: T | (() => T)) {
  const fromStorageRef = useRef(false);
  const [state, setState] = useState<T>(() => {
    if (appHydrated) {
      const s = readStored<T>(key);
      if (s.ok) {
        fromStorageRef.current = true;
        return s.value as T;
      }
    }
    return typeof initial === "function" ? (initial as () => T)() : initial;
  });

  // Muat awal halaman (setelah refresh): ambil nilai tersimpan setelah hydrate
  useEffect(() => {
    appHydrated = true;
    if (!fromStorageRef.current) {
      const s = readStored<T>(key);
      if (s.ok) setState(s.value as T);
      fromStorageRef.current = true;
    }
  }, [key]);

  const setPersisted = useCallback(
    (value: T | ((prev: T) => T)) => {
      setState((prev) => {
        const next = typeof value === "function" ? (value as (p: T) => T)(prev) : value;
        writeStored(key, next);
        return next;
      });
    },
    [key]
  );

  return [state, setPersisted] as const;
}
