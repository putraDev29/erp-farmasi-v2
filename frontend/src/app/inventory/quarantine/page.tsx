"use client";

import React, { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Unlock } from "lucide-react";
import { api } from "@/lib/api";
import { useAccess } from "@/lib/access";
import { HoldModal, QUARANTINE_REASONS } from "@/components/inventory/HoldModal";
import { btn, Card, dt, errMsg, Field, inputCls, Modal, Notice, num, Page, rp, Stat, Table, useWarehouses } from "@/components/pharma-ui";

const KIND: Record<string, [string, string]> = { HOLD: ["Dikarantina", "text-amber-700"], RELEASE: ["Dilepas", "text-emerald-700"], OUT: ["Keluar gudang", "text-slate-600"] };

export default function QuarantinePage() {
  const qc = useQueryClient();
  const { can } = useAccess();
  const warehouses = useWarehouses();
  const [tab, setTab] = useState<"now" | "log">("now");
  const [f, setF] = useState({ warehouse_id: "all", search: "" });
  const [show, setShow] = useState(false);
  const [release, setRelease] = useState<any>(null);
  const [msg, setMsg] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const { data: rows = [], error, isLoading } = useQuery<any[]>({ queryKey: ["quarantine", f], queryFn: async () => (await api.get("/inventory/quarantine", { params: f })).data?.data || [] });
  const { data: logs = [] } = useQuery<any[]>({ queryKey: ["quarantine-logs"], enabled: tab === "log", queryFn: async () => (await api.get("/inventory/quarantine/logs")).data?.data || [] });
  const done = (text: string) => {
    setShow(false);
    setRelease(null);
    setMsg({ kind: "ok", text });
    qc.invalidateQueries({ queryKey: ["quarantine"] });
    qc.invalidateQueries({ queryKey: ["quarantine-logs"] });
    qc.invalidateQueries({ queryKey: ["batches"] });
  };

  return (
    <Page title="Karantina Stok" subtitle="Stok rusak, recall, atau sedang diperiksa ditahan di sini: tidak bisa dijual maupun ditransfer sampai dilepas, diretur, atau dimusnahkan."
      actions={can("Karantina Stok", "create") && <button className={btn.primary} onClick={() => setShow(true)}><Plus className="w-4 h-4" /> Karantina Stok</button>}>
      {msg && <Notice kind={msg.kind} text={msg.text} onClose={() => setMsg(null)} />}
      {error && <Notice kind="err" text={errMsg(error)} onClose={() => {}} />}
      <div className="grid grid-cols-2 gap-3 max-w-lg">
        <Stat label="Batch dikarantina" value={num(rows.length)} tone={rows.length ? "warn" : "good"} />
        <Stat label="Nilai (HPP)" value={rp(rows.reduce((s, r) => s + r.quarantine_qty * r.cost, 0))} />
      </div>
      <Card className="p-3 flex flex-wrap gap-3 items-end">
        {([["now", "Sedang dikarantina"], ["log", "Riwayat"]] as const).map(([k, l]) => (
          <button key={k} className={"px-3 py-2 rounded-lg text-sm font-medium " + (tab === k ? "bg-slate-800 text-white" : "bg-slate-100 text-slate-700")} onClick={() => setTab(k)}>{l}</button>
        ))}
        {tab === "now" && <>
          <select className={inputCls + " max-w-[220px]"} value={f.warehouse_id} onChange={(e) => setF({ ...f, warehouse_id: e.target.value })}>
            <option value="all">Semua gudang</option>
            {warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
          </select>
          <input className={inputCls + " max-w-xs"} placeholder="Cari obat / batch…" value={f.search} onChange={(e) => setF({ ...f, search: e.target.value })} />
        </>}
      </Card>
      <Card>
        {tab === "now" ? (
          <Table head={["Obat", "Batch", "ED", "Gudang", "Dikarantina", "Stok batch", "Nilai", "Alasan", "Sejak", ""]} align={["left", "left", "left", "left", "right", "right", "right", "left", "left", "right"]} empty={!rows.length} emptyText={isLoading ? "Memuat data…" : "Tidak ada stok yang dikarantina"}>
            {rows.map((r) => (
              <tr key={r.id}>
                <td className="px-3 py-2">{r.product_name}<div className="text-[11px] text-slate-400">{r.product_code}</div></td>
                <td className="px-3 py-2">{r.batch_number}</td>
                <td className="px-3 py-2">{dt(r.expired_date)}</td>
                <td className="px-3 py-2">{r.warehouse_name}</td>
                <td className="px-3 py-2 text-right font-semibold text-amber-700">{num(r.quarantine_qty, 4)} {r.unit_name}</td>
                <td className="px-3 py-2 text-right">{num(r.current_qty, 4)}</td>
                <td className="px-3 py-2 text-right">{rp(r.quarantine_qty * r.cost)}</td>
                <td className="px-3 py-2">{QUARANTINE_REASONS[r.hold_reason] || "-"}{r.hold_notes && <div className="text-xs text-slate-500">{r.hold_notes}</div>}</td>
                <td className="px-3 py-2 text-xs">{dt(r.hold_at, true)}<div className="text-slate-400">{r.hold_by}</div></td>
                <td className="px-3 py-2 text-right">{can("Karantina Stok", "edit") && <button className={btn.ghost} onClick={() => setRelease(r)}><Unlock className="w-4 h-4" /> Lepas</button>}</td>
              </tr>
            ))}
          </Table>
        ) : (
          <Table head={["Waktu", "No.", "Jenis", "Obat", "Batch", "Gudang", "Jumlah", "Sisa karantina", "Keterangan", "Oleh"]} align={["left", "left", "left", "left", "left", "left", "right", "right", "left", "left"]} empty={!logs.length}>
            {logs.map((l) => (
              <tr key={l.id}>
                <td className="px-3 py-2 whitespace-nowrap">{dt(l.created_at, true)}</td>
                <td className="px-3 py-2">{l.doc_no}</td>
                <td className={"px-3 py-2 font-semibold " + KIND[l.kind]?.[1]}>{KIND[l.kind]?.[0]}</td>
                <td className="px-3 py-2">{l.product?.name}</td>
                <td className="px-3 py-2">{l.batch_number}</td>
                <td className="px-3 py-2">{l.warehouse?.name}</td>
                <td className="px-3 py-2 text-right">{num(l.qty, 4)}</td>
                <td className="px-3 py-2 text-right">{num(l.balance_after, 4)}</td>
                <td className="px-3 py-2 text-xs">{[QUARANTINE_REASONS[l.reason], l.notes].filter(Boolean).join(": ")}</td>
                <td className="px-3 py-2">{l.created_by_name}</td>
              </tr>
            ))}
          </Table>
        )}
      </Card>
      {show && <HoldModal onClose={() => setShow(false)} onDone={done} />}
      {release && <ReleaseModal row={release} onClose={() => setRelease(null)} onDone={done} />}
    </Page>
  );
}

function ReleaseModal({ row, onClose, onDone }: { row: any; onClose: () => void; onDone: (m: string) => void }) {
  const [qty, setQty] = useState(String(row.quarantine_qty));
  const [notes, setNotes] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const save = async () => {
    if (!(Number(qty) > 0)) return setErr("Jumlah harus lebih dari 0");
    setBusy(true);
    try {
      onDone((await api.post("/inventory/quarantine/release", { items: [{ batch_id: row.id, qty: Number(qty) }], notes })).data.message);
    } catch (e) {
      setErr(errMsg(e));
      setBusy(false);
    }
  };
  return (
    <Modal title="Lepas dari Karantina" onClose={onClose}>
      <div className="space-y-3 text-sm">
        <p className="text-slate-700">{row.product_name}, batch <b>{row.batch_number}</b> di {row.warehouse_name}. Stok yang dilepas bisa dijual lagi (kecuali sudah lewat ED).</p>
        <Field label={`Jumlah (maks. ${num(row.quarantine_qty, 4)} ${row.unit_name})`}><input type="number" min={0} step="any" className={inputCls} value={qty} onChange={(e) => setQty(e.target.value)} /></Field>
        <Field label="Hasil pemeriksaan / alasan *"><input className={inputCls} value={notes} maxLength={200} onChange={(e) => setNotes(e.target.value)} placeholder="Minimal 5 huruf" /></Field>
        {err && <div className="px-3 py-2 rounded-lg bg-rose-50 border border-rose-200 text-rose-700">{err}</div>}
        <div className="flex justify-end gap-2"><button className={btn.ghost} onClick={onClose}>Batal</button><button className={btn.primary} disabled={busy || notes.trim().length < 5} onClick={save}>Lepas</button></div>
      </div>
    </Modal>
  );
}
