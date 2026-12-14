"use client";

import React, { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { btn, dt, errMsg, Field, inputCls, Modal, num, ProductLite, ProductPicker } from "@/components/pharma-ui";

export const QUARANTINE_REASONS: Record<string, string> = { RUSAK: "Rusak", RECALL: "Penarikan (recall)", KEDALUWARSA: "Kedaluwarsa", RETUR: "Menunggu retur ke supplier", PEMERIKSAAN: "Menunggu pemeriksaan", LAINNYA: "Lainnya" };

/** Dialog karantina. Tanpa `batches`: pilih obat dulu. Dengan `batches` (dari penelusuran recall): semua gudang sekaligus. */
export const HoldModal: React.FC<{ batches?: { id: string; label: string; free: number }[]; reason?: string; onClose: () => void; onDone: (msg: string) => void }> = ({ batches, reason, onClose, onDone }) => {
  const [product, setProduct] = useState<ProductLite | null>(null);
  const [rows, setRows] = useState(batches || []);
  const [qty, setQty] = useState<Record<string, string>>({});
  const [f, setF] = useState({ reason: reason || "RUSAK", notes: "" });
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (batches) setQty(Object.fromEntries(batches.map((b) => [b.id, String(b.free)])));
  }, [batches]);
  const pick = async (p: ProductLite) => {
    setProduct(p);
    setQty({});
    setErr("");
    try {
      const d: any[] = (await api.get("/inventory/batches", { params: { search: p.code, status: "stock" } })).data.data.items;
      setRows(d.filter((b) => b.product_id === p.id && b.current_qty > b.quarantine_qty).map((b) => ({ id: b.id, label: `${b.batch_number} · ED ${dt(b.expired_date)} · ${b.warehouse_name}`, free: b.current_qty - b.quarantine_qty })));
    } catch (e) {
      setErr(errMsg(e));
    }
  };
  const save = async () => {
    const items = rows.filter((r) => Number(qty[r.id]) > 0).map((r) => ({ batch_id: r.id, qty: Number(qty[r.id]) }));
    if (!items.length) return setErr("Isi jumlah pada batch yang dikarantina");
    setBusy(true);
    setErr("");
    try {
      onDone((await api.post("/inventory/quarantine", { items, ...f })).data.message);
    } catch (e) {
      setErr(errMsg(e));
      setBusy(false);
    }
  };
  return (
    <Modal title="Karantina Stok" onClose={onClose}>
      <div className="space-y-3 text-sm">
        {!batches && <ProductPicker onPick={pick} />}
        {product && <div className="font-semibold text-emerald-700">{product.name} <span className="text-slate-500 font-normal">(dalam {product.base_unit?.name || "satuan terkecil"})</span></div>}
        {rows.map((r) => (
          <div key={r.id} className="flex items-center gap-3 border border-slate-200 rounded-lg px-3 py-2">
            <div className="flex-1">{r.label}<div className="text-xs text-slate-500">Bisa dikarantina {num(r.free, 4)}</div></div>
            <input type="number" min={0} max={r.free} step="any" className={inputCls + " !w-28 text-right"} placeholder="0" value={qty[r.id] ?? ""} onChange={(e) => setQty({ ...qty, [r.id]: e.target.value })} />
            <button className="text-xs font-semibold text-emerald-700" onClick={() => setQty({ ...qty, [r.id]: String(r.free) })}>Semua</button>
          </div>
        ))}
        {(product || batches) && !rows.length && <div className="text-slate-500">Tidak ada batch yang bisa dikarantina. Bila stoknya belum punya batch, lengkapi dulu di menu Obat Kadaluarsa (ED), tab Belum Ada Batch.</div>}
        <div className="grid grid-cols-2 gap-3">
          <Field label="Alasan *">
            <select className={inputCls} value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })}>{Object.entries(QUARANTINE_REASONS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select>
          </Field>
          <Field label={"Keterangan" + (f.reason === "LAINNYA" ? " *" : "")}><input className={inputCls} value={f.notes} maxLength={200} onChange={(e) => setF({ ...f, notes: e.target.value })} /></Field>
        </div>
        {err && <div className="px-3 py-2 rounded-lg bg-rose-50 border border-rose-200 text-rose-700">{err}</div>}
        <div className="flex justify-end gap-2"><button className={btn.ghost} onClick={onClose}>Batal</button><button className={btn.primary} disabled={busy || !rows.length} onClick={save}>{busy ? "Menyimpan…" : "Karantina"}</button></div>
      </div>
    </Modal>
  );
};
