"use client";

import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { btn, dt, errMsg, inputCls, Modal, num } from "@/components/pharma-ui";

export interface StockBatch { batch_number: string; expired_date: string; current_qty: number; quarantine_qty?: number }

/** null = otomatis FEFO, "" = stok lama tanpa batch, selain itu nomor batch. */
export type BatchChoice = string | null;

/** Pilihan batch satu obat di satu gudang, lengkap dengan ED & sisa stok. */
export const BatchSelect: React.FC<{ productId: string; warehouseId: string; value: BatchChoice; onChange: (v: BatchChoice) => void; className?: string }> = ({ productId, warehouseId, value, onChange, className }) => {
  const { data = [] } = useQuery<StockBatch[]>({
    queryKey: ["stock-doc-batches", warehouseId, productId],
    enabled: !!productId && !!warehouseId,
    queryFn: async () => (await api.get("/purchases/product-batches", { params: { product_id: productId, warehouse_id: warehouseId } })).data?.data || [],
  });
  return (
    <select
      className={className || inputCls}
      value={value === null ? "auto" : "b:" + value}
      onChange={(e) => onChange(e.target.value === "auto" ? null : e.target.value.slice(2))}
      onClick={(e) => e.stopPropagation()}
    >
      <option value="auto">Otomatis (FEFO)</option>
      {data.map((b) => (
        <option key={b.batch_number} value={"b:" + b.batch_number}>
          {b.batch_number} · ED {dt(b.expired_date)} · sisa {num(b.current_qty, 2)}{b.quarantine_qty ? ` (karantina ${num(b.quarantine_qty, 2)})` : ""}
        </option>
      ))}
      {value && !data.some((b) => b.batch_number === value) && <option value={"b:" + value}>{value}</option>}
      <option value="b:">Stok lama tanpa batch</option>
    </select>
  );
};

/** Dialog pembatalan dokumen stok: data tidak dihapus, stok dikembalikan, alasan wajib. */
export const CancelDocModal: React.FC<{ title: string; text: string; url: string; onClose: () => void; onDone: (msg: string) => void }> = ({ title, text, url, onClose, onDone }) => {
  const [reason, setReason] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    setBusy(true);
    setErr("");
    try {
      const res = await api.delete(url, { params: { reason: reason.trim() } });
      onDone(res.data?.message || "Dibatalkan");
    } catch (e) {
      setErr(errMsg(e));
      setBusy(false);
    }
  };
  return (
    <Modal title={title} onClose={onClose}>
      <div className="space-y-3 text-sm">
        <p className="text-slate-600">{text}</p>
        <label className="block">
          <span className="block text-xs font-semibold text-slate-600 mb-1">Alasan pembatalan *</span>
          <input autoFocus className={inputCls} maxLength={200} value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Minimal 5 huruf" />
        </label>
        {err && <div className="px-3 py-2 rounded-lg bg-rose-50 border border-rose-200 text-rose-700">{err}</div>}
        <div className="flex justify-end gap-2">
          <button className={btn.ghost} onClick={onClose}>Kembali</button>
          <button className={btn.danger} disabled={busy || reason.trim().length < 5} onClick={submit}>{busy ? "Memproses…" : "Batalkan Dokumen"}</button>
        </div>
      </div>
    </Modal>
  );
};
