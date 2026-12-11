"use client";

import React, { useCallback, useEffect, useRef, useState } from "react";

/**
 * Draft otomatis untuk form transaksi. Isian disimpan di localStorage browser setiap kali berubah
 * (jeda 1 detik), jadi tetap ada walau jaringan putus, browser ditutup, PC mati, atau otomatis logout.
 * Saat form dibuka lagi muncul pilihan Pulihkan / Buang. Draft dihapus setelah transaksi berhasil disimpan.
 *
 * Simpan baru dimulai setelah pengguna mulai mengisi (ketik / klik), sehingga data yang baru dimuat
 * dari server pada mode ubah tidak dianggap draft.
 */
const PREFIX = "draft:";
export const FLUSH_DRAFTS_EVENT = "erp:flush-drafts";

type Stored<T> = { at: number; data: T };

function userKey(): string {
  try {
    const u = JSON.parse(localStorage.getItem("user") || "{}");
    return `${u.company_id || "-"}:${u.id || "-"}`;
  } catch {
    return "-";
  }
}

/** Daftar draft milik pengguna ini (untuk info). */
export function listDrafts(): { key: string; at: number }[] {
  if (typeof window === "undefined") return [];
  const p = PREFIX + userKey() + ":";
  return Object.keys(localStorage)
    .filter((k) => k.startsWith(p))
    .map((k) => {
      try {
        return { key: k.slice(p.length), at: (JSON.parse(localStorage.getItem(k) || "{}") as Stored<unknown>).at || 0 };
      } catch {
        return { key: k.slice(p.length), at: 0 };
      }
    });
}

export function useFormDraft<T extends object>(opts: {
  key: string; // mis. "so:new" atau "so:<id>"
  label: string; // nama form untuk banner
  data: T;
  apply: (d: T) => void;
  ready: boolean; // data form sudah selesai dimuat (mode ubah)
  hasContent: boolean; // ada isian yang layak disimpan
}) {
  const { key, label, data, apply, ready, hasContent } = opts;
  const storageKey = typeof window === "undefined" ? "" : PREFIX + userKey() + ":" + key;
  const json = JSON.stringify(data);
  const [pending, setPending] = useState<Stored<T> | null>(null);
  const [savedAt, setSavedAt] = useState<number | null>(null);
  const interacted = useRef(false);
  const baseline = useRef<string | null>(null);
  const decided = useRef(false);
  const latest = useRef({ json, hasContent });
  latest.current = { json, hasContent };

  // Draft lama saat form dibuka
  useEffect(() => {
    if (!storageKey) return;
    try {
      const raw = localStorage.getItem(storageKey);
      if (raw) {
        const s = JSON.parse(raw) as Stored<T>;
        if (s && s.data) {
          setPending(s);
          return;
        }
      }
    } catch {
      /* abaikan */
    }
    decided.current = true;
  }, [storageKey]);

  // Mulai menyimpan hanya setelah pengguna benar-benar mengisi
  useEffect(() => {
    const mark = () => {
      interacted.current = true;
    };
    window.addEventListener("keydown", mark, true);
    window.addEventListener("pointerdown", mark, true);
    window.addEventListener("paste", mark, true);
    return () => {
      window.removeEventListener("keydown", mark, true);
      window.removeEventListener("pointerdown", mark, true);
      window.removeEventListener("paste", mark, true);
    };
  }, []);

  const write = useCallback(() => {
    if (!storageKey || !decided.current || !interacted.current) return;
    const { json: j, hasContent: c } = latest.current;
    try {
      if (!c || j === baseline.current) {
        localStorage.removeItem(storageKey);
        setSavedAt(null);
        return;
      }
      const at = Date.now();
      localStorage.setItem(storageKey, JSON.stringify({ at, data: JSON.parse(j) }));
      setSavedAt(at);
    } catch {
      /* storage penuh: abaikan */
    }
  }, [storageKey]);

  useEffect(() => {
    if (!ready) return;
    if (!interacted.current) {
      baseline.current = json; // data awal dari server / form kosong
      return;
    }
    const t = setTimeout(write, 1000);
    return () => clearTimeout(t);
  }, [json, ready, write]);

  // Simpan seketika saat tab ditutup / disembunyikan / akan logout otomatis
  useEffect(() => {
    const flush = () => write();
    const vis = () => document.visibilityState === "hidden" && write();
    window.addEventListener("beforeunload", flush);
    window.addEventListener("pagehide", flush);
    window.addEventListener(FLUSH_DRAFTS_EVENT, flush);
    document.addEventListener("visibilitychange", vis);
    return () => {
      window.removeEventListener("beforeunload", flush);
      window.removeEventListener("pagehide", flush);
      window.removeEventListener(FLUSH_DRAFTS_EVENT, flush);
      document.removeEventListener("visibilitychange", vis);
    };
  }, [write]);

  const restore = () => {
    if (!pending) return;
    interacted.current = true;
    decided.current = true;
    apply(pending.data);
    setPending(null);
  };
  const discard = () => {
    try {
      localStorage.removeItem(storageKey);
    } catch {
      /* abaikan */
    }
    decided.current = true;
    setPending(null);
  };
  /** Panggil setelah transaksi berhasil disimpan ke server. */
  const clear = useCallback(() => {
    interacted.current = false; // isian berikutnya (mis. kasir transaksi baru) mulai dari awal lagi
    baseline.current = null;
    try {
      localStorage.removeItem(storageKey);
    } catch {
      /* abaikan */
    }
    setSavedAt(null);
  }, [storageKey]);

  const fmt = (t: number) =>
    new Date(t).toLocaleString("id-ID", { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit" });

  const banner = pending ? (
    <div className="shrink-0 mb-1 flex flex-wrap items-center gap-2 rounded-md border border-amber-300 bg-amber-50 px-3 py-2 text-xs text-amber-900">
      <span className="font-bold">Ada draft {label} yang belum disimpan</span>
      <span>(terakhir diisi {fmt(pending.at)}).</span>
      <span className="text-amber-700">Draft tersimpan otomatis bila jaringan putus, PC mati, atau logout otomatis.</span>
      <span className="ml-auto flex gap-2">
        <button
          type="button"
          onClick={restore}
          disabled={!ready}
          className="rounded bg-amber-600 px-3 py-1 font-bold text-white hover:bg-amber-700 disabled:opacity-50"
        >
          {ready ? "Pulihkan Draft" : "Memuat..."}
        </button>
        <button type="button" onClick={discard} className="rounded border border-amber-400 bg-white px-3 py-1 font-semibold hover:bg-amber-100">
          Buang
        </button>
      </span>
    </div>
  ) : savedAt ? (
    <div className="shrink-0 -mt-1 text-right text-[10px] text-slate-400">Draft tersimpan otomatis {fmt(savedAt)}</div>
  ) : null;

  return { banner, clear };
}
