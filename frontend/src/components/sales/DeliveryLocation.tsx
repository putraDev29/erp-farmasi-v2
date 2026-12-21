"use client";

import React, { useState } from "react";
import { MapPin } from "lucide-react";
import { api } from "@/lib/api";
import { FfModal, ffErrMsg } from "@/components/sales/FulfillmentShared";

export interface Destination {
  customer_id: string; customer_name: string; customer_address: string;
  customer_lat: number | null; customer_lng: number | null;
}

const mapsUrl = (d: Destination) => {
  const q = d.customer_lat != null && d.customer_lng != null ? `${d.customer_lat},${d.customer_lng}` : d.customer_address;
  return q ? `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(q)}` : "";
};

/** Link peta tujuan + (Admin / Gudang) isi titik lokasi pelanggan. Aman dipakai di dalam <label> baris centang. */
export function DeliveryLocation({ dest, canEdit, onSaved }: { dest: Destination; canEdit: boolean; onSaved: (msg: string) => void }) {
  const [open, setOpen] = useState(false);
  const url = mapsUrl(dest);
  const pinned = dest.customer_lat != null;
  return (
    <span className="inline-flex flex-wrap items-center gap-x-3">
      {url && (
        <a href={url} target="_blank" rel="noopener noreferrer" onClick={(e) => e.stopPropagation()} className="inline-flex items-center gap-1 text-sky-700 font-semibold hover:underline">
          <MapPin className="w-3.5 h-3.5" />{pinned ? "Buka peta" : "Cari alamat di peta"}
        </a>
      )}
      {canEdit && (
        <button type="button" onClick={(e) => { e.preventDefault(); setOpen(true); }} className={"font-semibold hover:underline " + (pinned ? "text-slate-500" : "text-amber-700")}>
          {pinned ? "Ubah titik" : "Atur titik lokasi"}
        </button>
      )}
      {open && <LocationModal dest={dest} onClose={() => setOpen(false)} onDone={(m) => { setOpen(false); onSaved(m); }} />}
    </span>
  );
}

function LocationModal({ dest, onClose, onDone }: { dest: Destination; onClose: () => void; onDone: (m: string) => void }) {
  const [text, setText] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    if (!text.trim()) return setErr("Tempel link Google Maps atau koordinatnya.");
    setBusy(true);
    try {
      const res = await api.post("/fulfillment/ship/location", { customer_id: dest.customer_id, location: text.trim() });
      onDone(res.data?.message || "Titik lokasi disimpan");
    } catch (e) {
      setErr(ffErrMsg(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <FfModal title={`Titik lokasi ${dest.customer_name}`} onClose={onClose}
      footer={<>
        <button type="button" onClick={onClose} className="h-9 px-3 rounded-md border border-slate-300 font-semibold text-slate-700">Tutup</button>
        <button type="button" onClick={submit} disabled={busy} className="h-9 px-4 rounded-md bg-emerald-600 text-white font-bold disabled:opacity-50">{busy ? "Menyimpan..." : "Simpan Titik"}</button>
      </>}>
      <p className="text-slate-600">{dest.customer_address || "Alamat belum diisi"}</p>
      <p className="text-slate-600">
        Cari tempatnya di <a href={mapsUrl(dest) || "https://www.google.com/maps"} target="_blank" rel="noopener noreferrer" className="text-sky-700 underline">Google Maps</a>,
        klik kanan pada titiknya, klik angka koordinat untuk menyalin, lalu tempel di sini.
      </p>
      <label className="block font-semibold">Koordinat atau link Google Maps
        <input autoFocus className="mt-1 w-full h-10 px-3 border border-slate-300 rounded-md text-sm" value={text} placeholder="-6.200000, 106.816666"
          onChange={(e) => setText(e.target.value)} onKeyDown={(e) => e.key === "Enter" && submit()} />
      </label>
      {err && <div className="px-3 py-2 rounded-md bg-rose-50 border border-rose-200 text-rose-700 font-semibold">{err}</div>}
    </FfModal>
  );
}
