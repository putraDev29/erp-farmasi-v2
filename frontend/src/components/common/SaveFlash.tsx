"use client";

import { useEffect } from "react";
import { useQueryClient } from "@tanstack/react-query";

// Umpan balik "sudah tersimpan" untuk semua tombol Simpan / Ubah di aplikasi, tanpa mengubah tiap form:
// tombol yang terakhir diklik berubah hijau + "✓ Tersimpan" sebentar setelah permintaan simpan (mutasi) berhasil.
// Gaya ada di globals.css (.save-flash).
const SAVE_LABEL = /^\s*(simpan|update|save|perbarui)\b/i;
const WINDOW_MS = 15000;
const SHOW_MS = 3000;

function isSaveButton(btn: HTMLButtonElement): boolean {
  if (btn.disabled || btn.dataset.noSaveFlash !== undefined) return false;
  if (btn.querySelector("svg.lucide-save")) return true;
  return SAVE_LABEL.test(btn.textContent || "");
}

// Pesan melayang: tetap tampil walau form langsung pindah halaman dan tombolnya sudah hilang
function showSavedToast() {
  const old = document.getElementById("save-toast");
  if (old) old.remove();
  const el = document.createElement("div");
  el.id = "save-toast";
  el.setAttribute("role", "status");
  el.textContent = "✓ Tersimpan";
  document.body.appendChild(el);
  window.setTimeout(() => el.classList.add("save-toast-out"), 2200);
  window.setTimeout(() => el.remove(), 2700);
}

export function SaveFlash() {
  const queryClient = useQueryClient();

  useEffect(() => {
    let last: { el: HTMLButtonElement; at: number } | null = null;

    const onClick = (e: MouseEvent) => {
      const btn = (e.target as HTMLElement | null)?.closest?.("button") as HTMLButtonElement | null;
      last = btn && isSaveButton(btn) ? { el: btn, at: Date.now() } : null;
    };
    document.addEventListener("click", onClick, true);

    const unsub = queryClient.getMutationCache().subscribe((event) => {
      if (event.type !== "updated" || event.action.type !== "success") return;
      if (!last || Date.now() - last.at > WINDOW_MS) return;
      const el = last.el;
      last = null;
      showSavedToast();
      if (!el.isConnected) return;
      el.classList.add("save-flash");
      if (!(el.textContent || "").trim()) el.classList.add("save-flash-icon"); // tombol ikon saja: hanya warna
      window.setTimeout(() => { el.classList.remove("save-flash", "save-flash-icon"); }, SHOW_MS);
    });

    return () => {
      document.removeEventListener("click", onClick, true);
      unsub();
    };
  }, [queryClient]);

  return null;
}
