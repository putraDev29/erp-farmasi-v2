"use client";

import React, { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { useAccess } from "@/lib/access";
import { btn, Card, dt, errMsg, Field, inputCls, Notice, num, Page, ProductLite, ProductPicker, rp, Table, useWarehouses } from "@/components/pharma-ui";

export default function CostCorrectionPage() {
  const qc = useQueryClient();
  const { can } = useAccess();
  const warehouses = useWarehouses();
  const [warehouseId, setWarehouseId] = useState("");
  const [product, setProduct] = useState<ProductLite | null>(null);
  const [cost, setCost] = useState("");
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  useEffect(() => {
    if (!warehouseId && warehouses.length) setWarehouseId(warehouses[0].id);
  }, [warehouses, warehouseId]);
  const { data: balances = [] } = useQuery<any[]>({
    queryKey: ["cost-balance", warehouseId],
    enabled: !!warehouseId && !!product,
    queryFn: async () => (await api.get("/inventory/balances", { params: { warehouse_id: warehouseId } })).data?.data || [],
  });
  const { data: rows = [] } = useQuery<any[]>({ queryKey: ["cost-corrections"], queryFn: async () => (await api.get("/inventory/cost-corrections")).data?.data || [] });
  const bal = product && balances.find((b) => b.product_id === product.id);
  const diff = bal && Number(cost) > 0 ? bal.qty * (Number(cost) - bal.avg_cost) : 0;
  const save = async () => {
    setBusy(true);
    try {
      const res = await api.post("/inventory/cost-corrections", { warehouse_id: warehouseId, product_id: product!.id, old_cost: bal.avg_cost, new_cost: Number(cost), reason });
      setMsg({ kind: "ok", text: res.data.message });
      setProduct(null);
      setCost("");
      setReason("");
      qc.invalidateQueries({ queryKey: ["cost-corrections"] });
    } catch (e) {
      setMsg({ kind: "err", text: errMsg(e) });
    } finally {
      qc.invalidateQueries({ queryKey: ["cost-balance"] });
      setBusy(false);
    }
  };
  return (
    <Page title="Koreksi Nilai Persediaan" subtitle="Memperbaiki HPP rata-rata stok yang ada. Jumlah stok tetap; selisih nilainya langsung dijurnal.">
      {msg && <Notice kind={msg.kind} text={msg.text} onClose={() => setMsg(null)} />}
      {can("Koreksi Nilai Persediaan", "create") && (
        <Card className="p-4 space-y-3">
          <div className="grid md:grid-cols-2 gap-3">
            <Field label="Gudang">
              <select className={inputCls} value={warehouseId} onChange={(e) => setWarehouseId(e.target.value)}>{warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}</select>
            </Field>
            <Field label="Obat"><ProductPicker onPick={(p) => { setProduct(p); setCost(""); }} />{product && <div className="text-sm text-emerald-700 mt-1 font-semibold">{product.name}</div>}</Field>
          </div>
          {product && (bal && bal.qty > 0 ? (
            <>
              <div className="grid grid-cols-2 md:grid-cols-4 gap-3 text-sm">
                <div><div className="text-xs text-slate-500">Stok</div><b>{num(bal.qty, 4)} {product.base_unit?.name}</b></div>
                <div><div className="text-xs text-slate-500">HPP sekarang</div><b>Rp {num(bal.avg_cost, 4)}</b></div>
                <div><div className="text-xs text-slate-500">Nilai sekarang</div><b>{rp(bal.qty * bal.avg_cost)}</b></div>
                <div><div className="text-xs text-slate-500">Selisih nilai</div><b className={diff < 0 ? "text-rose-700" : "text-emerald-700"}>{rp(diff)}</b></div>
              </div>
              <div className="grid md:grid-cols-[200px_1fr_auto] gap-3 items-end">
                <Field label="HPP baru per satuan *"><input type="number" min={0} step="any" className={inputCls} value={cost} onChange={(e) => setCost(e.target.value)} /></Field>
                <Field label="Alasan *"><input className={inputCls} maxLength={200} value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Minimal 5 huruf" /></Field>
                <button className={btn.primary} disabled={busy || !(Number(cost) > 0) || reason.trim().length < 5} onClick={save}>{busy ? "Menyimpan…" : "Simpan Koreksi"}</button>
              </div>
            </>
          ) : <div className="text-sm text-slate-500">Tidak ada stok obat ini di gudang yang dipilih.</div>)}
        </Card>
      )}
      <Card>
        <div className="px-4 pt-3 font-semibold text-slate-700">Riwayat koreksi</div>
        <Table head={["No.", "Tanggal", "Obat", "Gudang", "Stok", "HPP lama", "HPP baru", "Selisih nilai", "Alasan", "Oleh"]} align={["left", "left", "left", "left", "right", "right", "right", "right", "left", "left"]} empty={!rows.length}>
          {rows.map((r) => (
            <tr key={r.id}>
              <td className="px-3 py-2 font-semibold">{r.doc_no}</td>
              <td className="px-3 py-2">{dt(r.created_at, true)}</td>
              <td className="px-3 py-2">{r.product?.name}</td>
              <td className="px-3 py-2">{r.warehouse?.name}</td>
              <td className="px-3 py-2 text-right">{num(r.qty, 4)}</td>
              <td className="px-3 py-2 text-right">{num(r.old_cost, 4)}</td>
              <td className="px-3 py-2 text-right">{num(r.new_cost, 4)}</td>
              <td className={"px-3 py-2 text-right font-semibold " + (r.diff_value < 0 ? "text-rose-700" : "text-emerald-700")}>{rp(r.diff_value)}</td>
              <td className="px-3 py-2 text-xs">{r.reason}</td>
              <td className="px-3 py-2">{r.created_by_name}</td>
            </tr>
          ))}
        </Table>
      </Card>
    </Page>
  );
}
