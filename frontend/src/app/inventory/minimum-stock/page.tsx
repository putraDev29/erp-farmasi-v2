"use client";

import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Printer } from "lucide-react";
import { api } from "@/lib/api";
import { btn, Card, dt, errMsg, esc, Field, inputCls, Notice, num, Page, printHTML, rp, Stat, Table, useWarehouses } from "@/components/pharma-ui";

const uniq = (rows: any[], k: string) => Array.from(new Set(rows.map((r) => r[k]))).filter((x) => x && x !== "-").sort();

export default function MinimumStockPage() {
  const warehouses = useWarehouses();
  const [f, setF] = useState({ warehouse_id: "all", show: "low" });
  const [q, setQ] = useState({ search: "", category_name: "", brand_name: "", supplier_name: "" });
  const { data, error, isLoading } = useQuery<any>({ queryKey: ["minimum-stock", f], queryFn: async () => (await api.get("/inventory/minimum-stock", { params: f })).data?.data });
  const all: any[] = data?.items || [];
  const t = q.search.trim().toLowerCase();
  const rows = all.filter((r) => (!t || (r.name + " " + r.code).toLowerCase().includes(t)) && (["category_name", "brand_name", "supplier_name"] as const).every((k) => !q[k] || r[k] === q[k]));
  const wh = warehouses.find((w) => w.id === f.warehouse_id)?.name || "Semua gudang";
  const print = () => printHTML("Stok Minimum", `<h3 class="c">STOK DI BAWAH MINIMUM</h3><div>Gudang: ${esc(wh)} · ${dt(new Date().toISOString())}</div><br/>
    <table><tr><th>No</th><th>Kode</th><th>Obat</th><th>Supplier</th><th>Satuan</th><th>Bisa dijual</th><th>Minimum</th><th>Saran pesan</th></tr>${rows.map((r, i) => `<tr><td class="c">${i + 1}</td><td>${esc(r.code)}</td><td>${esc(r.name)}</td><td>${esc(r.supplier_name)}</td><td>${esc(r.unit_name)}</td><td class="r">${num(r.available, 2)}</td><td class="r">${num(r.min_stock, 2)}</td><td class="r">${num(r.suggest, 2)}</td></tr>`).join("")}</table>`);
  return (
    <Page title="Stok Minimum" subtitle="Obat yang stok layak jualnya sudah sama dengan atau di bawah batas minimum. Stok kedaluwarsa, karantina, dan yang ditahan nota tidak dihitung."
      actions={<button className={btn.ghost} onClick={print}><Printer className="w-4 h-4" /> Cetak</button>}>
      {error && <Notice kind="err" text={errMsg(error)} onClose={() => {}} />}
      <div className="grid grid-cols-2 md:grid-cols-3 gap-3">
        <Stat label="Perlu dipesan" value={num(data?.low_count)} tone={data?.low_count ? "bad" : "good"} />
        <Stat label="Perkiraan nilai pesanan" value={rp(rows.reduce((s, r) => s + r.suggest * r.price, 0))} />
        <Stat label="Obat tanpa batas minimum" value={num(data?.without_min)} tone={data?.without_min ? "warn" : "good"} />
      </div>
      {data?.without_min > 0 && <div className="text-xs text-slate-500">Obat tanpa batas minimum tidak dipantau. Isi Stok Minimum di Daftar Item.</div>}
      <Card className="p-3 grid sm:grid-cols-3 lg:grid-cols-6 gap-3">
        <Field label="Gudang">
          <select className={inputCls} value={f.warehouse_id} onChange={(e) => setF({ ...f, warehouse_id: e.target.value })}><option value="all">Semua gudang</option>{warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}</select>
        </Field>
        <Field label="Tampilkan">
          <select className={inputCls} value={f.show} onChange={(e) => setF({ ...f, show: e.target.value })}><option value="low">Di bawah minimum</option><option value="all">Semua yang dipantau</option></select>
        </Field>
        <Field label="Cari"><input className={inputCls} value={q.search} placeholder="Nama / kode" onChange={(e) => setQ({ ...q, search: e.target.value })} /></Field>
        {([["category_name", "Kategori"], ["brand_name", "Merek"], ["supplier_name", "Supplier"]] as const).map(([k, l]) => (
          <Field key={k} label={l}><select className={inputCls} value={q[k]} onChange={(e) => setQ({ ...q, [k]: e.target.value })}><option value="">Semua</option>{uniq(all, k).map((x) => <option key={x}>{x}</option>)}</select></Field>
        ))}
      </Card>
      <Card>
        <Table head={["Obat", "Kategori", "Supplier", "Rak", "Stok", "Ditahan", "ED / karantina", "Bisa dijual", "Minimum", "Saran pesan"]} align={["left", "left", "left", "left", "right", "right", "right", "right", "right", "right"]}
          empty={!rows.length} emptyText={isLoading ? "Memuat data…" : "Tidak ada obat di bawah minimum"}>
          {rows.map((r) => (
            <tr key={r.product_id}>
              <td className="px-3 py-2">{r.name}<div className="text-[11px] text-slate-400">{r.code} · {r.brand_name}</div></td>
              <td className="px-3 py-2">{r.category_name}</td>
              <td className="px-3 py-2">{r.supplier_name}</td>
              <td className="px-3 py-2">{r.rack || "-"}</td>
              <td className="px-3 py-2 text-right">{num(r.stock, 2)}</td>
              <td className="px-3 py-2 text-right">{num(r.held, 2)}</td>
              <td className="px-3 py-2 text-right">{num(r.blocked, 2)}</td>
              <td className={"px-3 py-2 text-right font-semibold " + (r.available <= r.min_stock ? "text-rose-700" : "")}>{num(r.available, 2)} {r.unit_name}</td>
              <td className="px-3 py-2 text-right">{num(r.min_stock, 2)}</td>
              <td className="px-3 py-2 text-right font-semibold text-emerald-700">{r.suggest ? num(r.suggest, 2) : "-"}</td>
            </tr>
          ))}
        </Table>
      </Card>
    </Page>
  );
}
