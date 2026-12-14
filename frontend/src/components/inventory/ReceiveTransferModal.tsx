"use client";

import React, { useState } from "react";
import { api } from "@/lib/api";
import { btn, dt, errMsg, Field, inputCls, Modal, num, Table } from "@/components/pharma-ui";

/** Penerimaan transfer di gudang tujuan: cocokkan jumlah per batch, selisih wajib dijelaskan. */
export const ReceiveTransferModal: React.FC<{ transfer: any; onClose: () => void; onDone: (msg: string) => void }> = ({ transfer, onClose, onDone }) => {
  const items: any[] = transfer.items || [];
  const [qty, setQty] = useState<Record<string, string>>(() => Object.fromEntries(items.map((i) => [i.id, String(i.qty)])));
  const [action, setAction] = useState("");
  const [notes, setNotes] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const short = items.reduce((s, i) => s + Math.max(i.qty - Number(qty[i.id] || 0), 0), 0);
  const bad = items.some((i) => qty[i.id] === "" || !(Number(qty[i.id]) >= 0) || Number(qty[i.id]) > i.qty);
  const save = async () => {
    setBusy(true);
    setErr("");
    try {
      const res = await api.post(`/inventory/transfers/${transfer.id}/receive`, { items: items.map((i) => ({ id: i.id, received_qty: Number(qty[i.id]) })), shortage_action: short > 0 ? action : "", notes });
      onDone(res.data.message);
    } catch (e) {
      setErr(errMsg(e));
      setBusy(false);
    }
  };
  return (
    <Modal wide title={"Terima " + transfer.transfer_no} onClose={onClose}>
      <div className="space-y-3 text-sm">
        <div className="text-slate-600">{transfer.from_warehouse?.name} → <b>{transfer.to_warehouse?.name}</b>. Cocokkan barang, batch, dan ED dengan fisiknya.</div>
        <Table head={["Obat", "Batch", "ED", "Dikirim", "Diterima"]} align={["left", "left", "left", "right", "right"]} empty={!items.length}>
          {items.map((i) => (
            <tr key={i.id} className={Number(qty[i.id]) !== i.qty ? "bg-amber-50" : ""}>
              <td className="px-3 py-2">{i.product_name}<div className="text-[11px] text-slate-400">{i.product_code}</div></td>
              <td className="px-3 py-2">{i.batch_number || "-"}</td>
              <td className="px-3 py-2">{dt(i.expired_date)}</td>
              <td className="px-3 py-2 text-right">{num(i.qty, 4)} {i.unit_name}</td>
              <td className="px-3 py-2 w-32"><input type="number" min={0} max={i.qty} step="any" className={inputCls + " text-right"} value={qty[i.id]} onChange={(e) => setQty({ ...qty, [i.id]: e.target.value })} /></td>
            </tr>
          ))}
        </Table>
        {short > 0 && (
          <div className="grid md:grid-cols-2 gap-3 p-3 rounded-lg bg-amber-50 border border-amber-200">
            <Field label={`Selisih ${num(short, 4)} barang *`}>
              <select className={inputCls} value={action} onChange={(e) => setAction(e.target.value)}>
                <option value="">Pilih penyebab…</option>
                <option value="RETURN">Tidak jadi dikirim, kembali ke gudang asal</option>
                <option value="LOSS">Hilang / rusak di jalan, dicatat sebagai beban</option>
              </select>
            </Field>
            <Field label="Keterangan *"><input className={inputCls} maxLength={200} value={notes} onChange={(e) => setNotes(e.target.value)} placeholder="Minimal 5 huruf" /></Field>
          </div>
        )}
        <div className="text-xs text-slate-500">Barang yang diterima tetapi rusak: terima dulu, lalu masukkan ke menu Karantina Stok.</div>
        {err && <div className="px-3 py-2 rounded-lg bg-rose-50 border border-rose-200 text-rose-700">{err}</div>}
        <div className="flex justify-end gap-2"><button className={btn.ghost} onClick={onClose}>Batal</button><button className={btn.primary} disabled={busy || bad || (short > 0 && (!action || notes.trim().length < 5))} onClick={save}>{busy ? "Menyimpan…" : "Terima Barang"}</button></div>
      </div>
    </Modal>
  );
};
