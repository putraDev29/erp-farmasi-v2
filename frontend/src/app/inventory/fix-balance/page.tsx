"use client";

import React, { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { RefreshCw } from "lucide-react";
import { api } from "@/lib/api";
import { useAccess } from "@/lib/access";
import { btn, Card, errMsg, Field, inputCls, Notice, num, Page, Table, useWarehouses } from "@/components/pharma-ui";

export default function FixBalancePage() {
  const qc = useQueryClient();
  const { can } = useAccess();
  const warehouses = useWarehouses();
  const [warehouseId, setWarehouseId] = useState("all");
  const [picked, setPicked] = useState<string[]>([]);
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const { data: rows = [], isFetching, error, refetch } = useQuery<any[]>({
    queryKey: ["balance-check", warehouseId],
    queryFn: async () => (await api.get("/inventory/balance-check", { params: { warehouse_id: warehouseId } })).data?.data || [],
  });
  const fixable = rows.filter((r) => r.card_diff);
  const ids = picked.filter((id) => fixable.some((r) => r.id === id));
  const fix = async () => {
    setBusy(true);
    try {
      const res = await api.post("/inventory/fix-balances", { ids, reason });
      setMsg({ kind: "ok", text: res.data.message });
      setPicked([]);
      setReason("");
      qc.invalidateQueries({ queryKey: ["balance-check"] });
    } catch (e) {
      setMsg({ kind: "err", text: errMsg(e) });
    } finally {
      setBusy(false);
    }
  };
  return (
    <Page title="Pemeriksaan & Perbaikan Saldo" subtitle="Mencari obat yang saldo stok, kartu stok, dan jumlah batch-nya tidak sama."
      actions={<button className={btn.ghost} onClick={() => refetch()}><RefreshCw className={"w-4 h-4 " + (isFetching ? "animate-spin" : "")} /> Periksa Ulang</button>}>
      {msg && <Notice kind={msg.kind} text={msg.text} onClose={() => setMsg(null)} />}
      {error && <Notice kind="err" text={errMsg(error)} onClose={() => {}} />}
      <Card className="p-4 text-sm text-slate-600 space-y-1">
        <div><b>Kartu stok tidak lengkap:</b> pilih lalu tekan Lengkapi Kartu Stok. Satu baris penyesuaian ditambahkan ke kartu; jumlah stok dan jurnal tidak berubah.</div>
        <div><b>Jumlah stoknya yang salah</b> atau <b>batch melebihi saldo:</b> hitung fisik lewat Stock Opname.</div>
      </Card>
      <Card className="p-3 flex flex-wrap items-end gap-3">
        <Field label="Gudang">
          <select className={inputCls} value={warehouseId} onChange={(e) => setWarehouseId(e.target.value)}>
            <option value="all">Semua gudang</option>
            {warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
          </select>
        </Field>
        {can("Proses Perbaikan Saldo") && fixable.length > 0 && <>
          <Field label="Alasan *" className="flex-1 max-w-md"><input className={inputCls} value={reason} maxLength={200} onChange={(e) => setReason(e.target.value)} placeholder="Minimal 5 huruf" /></Field>
          <button className={btn.primary} disabled={busy || !ids.length || reason.trim().length < 5} onClick={fix}>{busy ? "Memproses…" : `Lengkapi Kartu Stok (${ids.length})`}</button>
        </>}
      </Card>
      <Card>
        <Table head={[<input key="a" type="checkbox" checked={fixable.length > 0 && ids.length === fixable.length} onChange={(e) => setPicked(e.target.checked ? fixable.map((r) => r.id) : [])} />, "Obat", "Gudang", "Saldo stok", "Menurut kartu", "Jumlah batch", "Keterangan"]}
          align={["left", "left", "left", "right", "right", "right", "left"]} empty={!rows.length} emptyText={isFetching ? "Memeriksa…" : "Semua saldo cocok"}>
          {rows.map((r) => (
            <tr key={r.id}>
              <td className="px-3 py-2">{r.card_diff && <input type="checkbox" checked={ids.includes(r.id)} onChange={(e) => setPicked((p) => (e.target.checked ? [...p, r.id] : p.filter((x) => x !== r.id)))} />}</td>
              <td className="px-3 py-2">{r.product_name}<div className="text-[11px] text-slate-400">{r.product_code}</div></td>
              <td className="px-3 py-2">{r.warehouse_name}</td>
              <td className="px-3 py-2 text-right font-semibold">{num(r.balance, 4)}</td>
              <td className={"px-3 py-2 text-right " + (r.card_diff ? "text-rose-700 font-semibold" : "")}>{num(r.card, 4)}</td>
              <td className={"px-3 py-2 text-right " + (r.batch_over ? "text-rose-700 font-semibold" : "")}>{num(r.batched, 4)}</td>
              <td className="px-3 py-2 text-xs">{[r.card_diff && "Kartu stok tidak lengkap", r.batch_over && "Batch melebihi saldo, perlu Stock Opname"].filter(Boolean).join(". ")}</td>
            </tr>
          ))}
        </Table>
      </Card>
    </Page>
  );
}
