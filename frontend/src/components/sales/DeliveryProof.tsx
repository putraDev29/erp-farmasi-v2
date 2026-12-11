"use client";

import React from "react";
import { resolveAssetUrl } from "@/lib/api";
import { FfModal } from "./FulfillmentShared";

export const deliveryTypeLabel = (t?: string) =>
  ({ EKSPEDISI: "Dikirim ke Ekspedisi", SOPIR: "Dikirim ke Pelanggan", SALES: "Dibawa Sales", DIAMBIL: "Diambil Pelanggan", APOTEK: "Kirim ke Apotek", RS: "Kirim ke RS" } as Record<string, string>)[t || ""] || t || "-";

/** Foto bukti pengiriman. urls = satu alamat berkas per baris. */
export function ProofModal({ title, urls, onClose }: { title: string; urls: string; onClose: () => void }) {
  return (
    <FfModal title={title} onClose={onClose}>
      {urls.split("\n").filter(Boolean).map((u) => (
        <a key={u} href={resolveAssetUrl(u)} target="_blank" rel="noreferrer" title="Buka ukuran penuh" className="block">
          {u.endsWith(".pdf")
            ? <span className="block px-3 py-4 rounded border border-slate-300 text-sky-700 font-semibold">Buka berkas PDF</span>
            : <img src={resolveAssetUrl(u)} alt="Bukti pengiriman" className="w-full rounded border border-slate-200" />}
        </a>
      ))}
    </FfModal>
  );
}
