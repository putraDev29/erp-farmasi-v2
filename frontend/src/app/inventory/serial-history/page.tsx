"use client";

import React, { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { Card, dt, errMsg, Field, inputCls, Notice, num, Page, Table, useWarehouses } from "@/components/pharma-ui";

/** Riwayat Batch: semua batch yang pernah masuk, termasuk yang sudah habis. */
export default function BatchHistoryPage() {
  const warehouses = useWarehouses();
  const [f, setF] = useState({ search: "", warehouse_id: "all", status: "all" });
  const { data, error, isLoading } = useQuery<any>({ queryKey: ["batches", f], queryFn: async () => (await api.get("/inventory/batches", { params: f })).data?.data });
  const rows: any[] = data?.items || [];
  return (
    <Page title="Riwayat Batch" subtitle="Semua batch yang pernah masuk, termasuk yang sudah habis. Tekan Telusuri untuk melihat asal dan pelanggan penerimanya.">
      {error && <Notice kind="err" text={errMsg(error)} onClose={() => {}} />}
      <Card className="p-3 grid sm:grid-cols-3 gap-3">
        <Field label="Cari"><input className={inputCls} placeholder="Nama obat, kode, barcode, batch" value={f.search} onChange={(e) => setF({ ...f, search: e.target.value })} /></Field>
        <Field label="Gudang"><select className={inputCls} value={f.warehouse_id} onChange={(e) => setF({ ...f, warehouse_id: e.target.value })}><option value="all">Semua gudang</option>{warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}</select></Field>
        <Field label="Status"><select className={inputCls} value={f.status} onChange={(e) => setF({ ...f, status: e.target.value })}><option value="all">Semua</option><option value="stock">Ada stok</option><option value="quarantine">Dikarantina</option><option value="empty">Sudah habis</option></select></Field>
      </Card>
      <Card>
        <Table head={["Obat", "Batch", "ED", "Gudang", "Masuk pertama", "Dokumen", "Total masuk", "Sisa", "Karantina", ""]} align={["left", "left", "left", "left", "left", "left", "right", "right", "right", "right"]} empty={!rows.length} emptyText={isLoading ? "Memuat data…" : "Tidak ada batch"}>
          {rows.map((r) => (
            <tr key={r.id} className={r.current_qty <= 0 ? "text-slate-400" : ""}>
              <td className="px-3 py-2">{r.product_name}<div className="text-[11px] text-slate-400">{r.product_code}</div></td>
              <td className="px-3 py-2 font-medium">{r.batch_number}</td>
              <td className={"px-3 py-2 " + (r.current_qty > 0 && new Date(r.expired_date).toLocaleDateString("en-CA") < new Date().toLocaleDateString("en-CA") ? "text-rose-700 font-semibold" : "")}>{dt(r.expired_date)}</td>
              <td className="px-3 py-2">{r.warehouse_name}</td>
              <td className="px-3 py-2">{dt(r.created_at)}</td>
              <td className="px-3 py-2 text-xs">{r.doc_no || "-"}{r.supplier_name && <div>{r.supplier_name}</div>}</td>
              <td className="px-3 py-2 text-right">{num(r.initial_qty, 4)}</td>
              <td className="px-3 py-2 text-right font-semibold">{num(r.current_qty, 4)} {r.unit_name}</td>
              <td className="px-3 py-2 text-right text-amber-700">{r.quarantine_qty ? num(r.quarantine_qty, 4) : "-"}</td>
              <td className="px-3 py-2 text-right"><Link className="text-emerald-700 font-semibold text-xs" href={`/inventory/batch-trace?product_id=${r.product_id}&batch=${encodeURIComponent(r.batch_number)}`}>Telusuri</Link></td>
            </tr>
          ))}
        </Table>
        {data?.more && <div className="p-3 text-xs text-amber-700">Hanya 500 batch pertama yang tampil. Persempit pencarian.</div>}
      </Card>
    </Page>
  );
}
