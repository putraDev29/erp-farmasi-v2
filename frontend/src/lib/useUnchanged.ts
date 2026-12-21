"use client";

import { useEffect, useRef } from "react";

/**
 * true = sedang membuka data tersimpan dan isiannya belum berubah, jadi tombol Simpan dimatikan.
 * Data baru (recordKey kosong) selalu false.
 *
 * Nilai awal terus mengikuti isian sampai pengguna mengetik / mengklik, sehingga data yang dimuat
 * atau dihitung otomatis setelah form terbuka tidak dianggap perubahan. Kalau isian dikembalikan
 * ke nilai semula, hasilnya true lagi.
 *
 * recordKey: id data yang dibuka. Sertakan updated_at bila form tetap terbuka setelah disimpan.
 */
export function useUnchanged(values: unknown, recordKey: string | false | null | undefined): boolean {
  const json = JSON.stringify(values) ?? "";
  const key = recordKey || "";
  const ref = useRef({ key: "", base: "", touched: false });
  const s = ref.current;
  if (s.key !== key) {
    s.key = key;
    s.touched = false;
  }
  if (!s.touched) s.base = json;

  useEffect(() => {
    if (!key) return;
    const mark = () => {
      ref.current.touched = true;
    };
    const events = ["pointerdown", "keydown", "paste", "drop"];
    events.forEach((e) => window.addEventListener(e, mark, true));
    return () => events.forEach((e) => window.removeEventListener(e, mark, true));
  }, [key]);

  return !!key && json === s.base;
}
