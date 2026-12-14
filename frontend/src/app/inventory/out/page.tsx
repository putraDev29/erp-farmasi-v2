"use client";

import React, { useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Ban, Eye, Plus, Printer, Trash2 } from "lucide-react";
import { api } from "@/lib/api";
import { useAccess } from "@/lib/access";
import { BatchChoice, BatchSelect, CancelDocModal } from "@/components/inventory/StockDocParts";
import { btn, Card, dt, errMsg, esc, Field, inputCls, Modal, monthStart, Notice, num, Page, printHTML, ProductLite, ProductPicker, rp, Table, today, useWarehouses } from "@/components/pharma-ui";

const REASONS = ["Rusak", "Hilang", "Pemakaian sendiri", "Sampel / contoh", "Koreksi stok", "Lainnya"];
const reasonText = (r?: string) => (r === "PEMUSNAHAN" ? "Pemusnahan" : r || "-");

interface Line { product: ProductLite; qty: number; batch: BatchChoice }

export default function ItemOutPage() {
  const qc = useQueryClient();
  const { can } = useAccess();
  const warehouses = useWarehouses();
  const linked = useSearchParams().get("search") || "";
  // Dibuka dari kartu stok (?search=No. dokumen): jangan dibatasi bulan berjalan
  const [f, setF] = useState({ search: linked, warehouse_id: "all", start_date: linked ? "" : monthStart(), end_date: linked ? "" : today() });
  const [show, setShow] = useState(false);
  const [detail, setDetail] = useState<any>(null);
  const [cancel, setCancel] = useState<any>(null);
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);

  const { data: rows = [], isLoading, error } = useQuery<any[]>({
    queryKey: ["item-exits", f],
    queryFn: async () => (await api.get("/inventory/item-exits", { params: f })).data?.data || [],
  });
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["item-exits"] });
    qc.invalidateQueries({ queryKey: ["stock-doc-batches"] });
  };

  return (
    <Page
      title="Item Keluar"
      subtitle="Barang keluar selain penjualan, per batch. Stok berkurang dan dijurnal sebagai beban. Untuk memusnahkan obat, pakai menu Pemusnahan & Berita Acara."
      actions={can("Item Keluar", "create") && <button className={btn.primary} onClick={() => setShow(true)}><Plus className="w-4 h-4" /> Item Keluar Baru</button>}
    >
      {notice && <Notice kind={notice.kind} text={notice.text} onClose={() => setNotice(null)} />}
      {error && <div className="px-3 py-2 rounded-lg bg-rose-50 border border-rose-200 text-rose-700 text-sm">{errMsg(error)}</div>}
      <Card className="p-3 grid sm:grid-cols-2 md:grid-cols-4 gap-3">
        <Field label="Cari"><input className={inputCls} value={f.search} placeholder="No. transaksi / catatan" onChange={(e) => setF({ ...f, search: e.target.value })} /></Field>
        <Field label="Gudang">
          <select className={inputCls} value={f.warehouse_id} onChange={(e) => setF({ ...f, warehouse_id: e.target.value })}>
            <option value="all">Semua gudang</option>
            {warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
          </select>
        </Field>
        <Field label="Dari tanggal"><input type="date" className={inputCls} value={f.start_date} onChange={(e) => setF({ ...f, start_date: e.target.value })} /></Field>
        <Field label="Sampai tanggal"><input type="date" className={inputCls} value={f.end_date} onChange={(e) => setF({ ...f, end_date: e.target.value })} /></Field>
      </Card>
      <Card>
        <Table head={["No. Transaksi", "Tanggal", "Gudang", "Alasan", "Catatan", "Jumlah", "Nilai", "Dibuat oleh", "Status", ""]}
          align={["left", "left", "left", "left", "left", "right", "right", "left", "left", "right"]}
          empty={rows.length === 0} emptyText={isLoading ? "Memuat data…" : "Belum ada item keluar pada periode ini"}>
          {rows.map((r) => {
            const off = r.status === "CANCELLED";
            return (
              <tr key={r.id} className={off ? "bg-slate-50 text-slate-400" : "hover:bg-slate-50"}>
                <td className="px-3 py-2 font-semibold">{r.doc_no}</td>
                <td className="px-3 py-2">{dt(r.date)}</td>
                <td className="px-3 py-2">{r.warehouse?.name}</td>
                <td className="px-3 py-2">{reasonText(r.reason)}</td>
                <td className="px-3 py-2 text-xs">{r.notes || "-"}</td>
                <td className="px-3 py-2 text-right">{num(r.total_items, 2)}</td>
                <td className="px-3 py-2 text-right">{rp(r.total_value)}</td>
                <td className="px-3 py-2">{r.created_by_name}</td>
                <td className="px-3 py-2 text-xs">{off ? <span className="text-rose-600 font-semibold" title={r.cancel_reason}>Dibatalkan</span> : "Dibukukan"}</td>
                <td className="px-3 py-2 whitespace-nowrap text-right">
                  <button className="p-1.5 rounded hover:bg-slate-100" title="Lihat rincian" onClick={() => setDetail(r)}><Eye className="w-4 h-4 text-slate-600" /></button>
                  {!off && r.reason !== "PEMUSNAHAN" && can("Item Keluar", "delete") && (
                    <button className="p-1.5 rounded hover:bg-rose-50" title="Batalkan" onClick={() => setCancel(r)}><Ban className="w-4 h-4 text-rose-600" /></button>
                  )}
                </td>
              </tr>
            );
          })}
        </Table>
      </Card>
      {show && <ExitForm warehouses={warehouses} onClose={() => setShow(false)} onSaved={(text) => { setShow(false); setNotice({ kind: "ok", text }); refresh(); }} />}
      {detail && <ExitDetail doc={detail} onClose={() => setDetail(null)} />}
      {cancel && (
        <CancelDocModal title={"Batalkan " + cancel.doc_no} text="Stok kembali ke batch asalnya dan jurnal dibalik. Dokumen tetap tersimpan dengan status Dibatalkan."
          url={`/inventory/item-exits/${cancel.id}`} onClose={() => setCancel(null)} onDone={(text) => { setCancel(null); setNotice({ kind: "ok", text }); refresh(); }} />
      )}
    </Page>
  );
}

function ExitForm({ warehouses, onClose, onSaved }: { warehouses: { id: string; name: string }[]; onClose: () => void; onSaved: (msg: string) => void }) {
  const [h, setH] = useState({ warehouse_id: "", date: today(), reason: REASONS[0], notes: "" });
  const [lines, setLines] = useState<Line[]>([]);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!h.warehouse_id && warehouses.length) setH((p) => ({ ...p, warehouse_id: warehouses[0].id }));
  }, [warehouses, h.warehouse_id]);
  const upd = (i: number, patch: Partial<Line>) => setLines((prev) => prev.map((l, k) => (k === i ? { ...l, ...patch } : l)));

  const save = async () => {
    setErr("");
    if (!lines.length) return setErr("Tambahkan obat yang keluar");
    if (lines.some((l) => !(l.qty > 0))) return setErr("Jumlah harus lebih dari 0");
    if (h.reason === "Lainnya" && !h.notes.trim()) return setErr("Isi catatan untuk alasan Lainnya");
    setBusy(true);
    try {
      const res = await api.post("/inventory/item-exits", {
        ...h,
        items: lines.map((l) => ({ product_id: l.product.id, qty: l.qty, ...(l.batch === null ? {} : { batch_number: l.batch }) })),
      });
      onSaved(res.data?.message || "Item keluar disimpan");
    } catch (e) {
      setErr(errMsg(e));
      setBusy(false);
    }
  };

  return (
    <Modal wide title="Item Keluar Baru" onClose={onClose}>
      <div className="space-y-4">
        <div className="grid md:grid-cols-4 gap-3">
          <Field label="Gudang">
            <select className={inputCls} value={h.warehouse_id} onChange={(e) => { setH({ ...h, warehouse_id: e.target.value }); setLines((p) => p.map((l) => ({ ...l, batch: null }))); }}>
              {warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
            </select>
          </Field>
          <Field label="Tanggal"><input type="date" className={inputCls} value={h.date} onChange={(e) => setH({ ...h, date: e.target.value })} /></Field>
          <Field label="Alasan">
            <select className={inputCls} value={h.reason} onChange={(e) => setH({ ...h, reason: e.target.value })}>
              {REASONS.map((r) => <option key={r} value={r}>{r}</option>)}
            </select>
          </Field>
          <Field label="Catatan"><input className={inputCls} value={h.notes} onChange={(e) => setH({ ...h, notes: e.target.value })} /></Field>
        </div>
        <ProductPicker onPick={(product) => setLines((p) => [...p, { product, qty: 1, batch: null }])} placeholder="Tambah obat yang keluar…" />
        <Table head={["Obat", "Batch", "Jumlah", "Satuan", ""]} empty={lines.length === 0} emptyText="Belum ada obat">
          {lines.map((l, i) => (
            <tr key={i}>
              <td className="px-3 py-2">{l.product.name}<div className="text-[11px] text-slate-400">{l.product.code}</div></td>
              <td className="px-3 py-2"><BatchSelect productId={l.product.id} warehouseId={h.warehouse_id} value={l.batch} onChange={(batch) => upd(i, { batch })} /></td>
              <td className="px-3 py-2 w-28"><input type="number" min={0} step="any" className={inputCls} value={l.qty || ""} onChange={(e) => upd(i, { qty: Number(e.target.value) })} /></td>
              <td className="px-3 py-2">{l.product.base_unit?.name || "-"}</td>
              <td className="px-3 py-2"><button className="p-1.5 rounded hover:bg-rose-50" title="Hapus baris" onClick={() => setLines((p) => p.filter((_, k) => k !== i))}><Trash2 className="w-4 h-4 text-rose-600" /></button></td>
            </tr>
          ))}
        </Table>
        {err && <div className="px-3 py-2 rounded-lg bg-rose-50 border border-rose-200 text-rose-700 text-sm">{err}</div>}
        <div className="flex justify-end gap-2">
          <button className={btn.ghost} onClick={onClose}>Batal</button>
          <button className={btn.primary} disabled={busy} onClick={save}>{busy ? "Menyimpan…" : "Simpan & Kurangi Stok"}</button>
        </div>
      </div>
    </Modal>
  );
}

function ExitDetail({ doc, onClose }: { doc: any; onClose: () => void }) {
  const items: any[] = doc.items || [];
  const print = () => {
    const rows = items.map((i, k) => `<tr><td class="c">${k + 1}</td><td>${esc(i.product_code)}</td><td>${esc(i.product_name)}</td><td>${esc(i.batch_number || "-")}</td><td>${dt(i.expired_date)}</td>
      <td class="r">${num(i.qty, 2)}</td><td>${esc(i.unit_name)}</td><td class="r">${rp(i.qty * i.unit_cost)}</td></tr>`).join("");
    printHTML("Item Keluar " + doc.doc_no, `<h3 class="c">BUKTI BARANG KELUAR</h3>${doc.status === "CANCELLED" ? `<div class="c"><b>DIBATALKAN</b>: ${esc(doc.cancel_reason)}</div>` : ""}
      <div>No: <b>${esc(doc.doc_no)}</b> · Tanggal: ${dt(doc.date)} · Gudang: ${esc(doc.warehouse?.name)}</div><div>Alasan: ${esc(reasonText(doc.reason))} ${esc(doc.notes)}</div><br/>
      <table><tr><th>No</th><th>Kode</th><th>Obat</th><th>Batch</th><th>ED</th><th>Jumlah</th><th>Satuan</th><th>Nilai</th></tr>${rows}<tr><th colspan="7" class="r">Total</th><th class="r">${rp(doc.total_value)}</th></tr></table><br/>
      <table class="nb"><tr><td class="c">Dibuat oleh<br/><br/><br/><br/>( ${esc(doc.created_by_name)} )</td><td class="c">Mengetahui<br/><br/><br/><br/>( .................... )</td></tr></table>`);
  };
  return (
    <Modal wide title={"Item Keluar " + doc.doc_no} onClose={onClose}>
      <div className="space-y-3 text-sm">
        <div className="text-slate-600">{dt(doc.date)} · {doc.warehouse?.name} · {reasonText(doc.reason)}{doc.notes ? " · " + doc.notes : ""}</div>
        {doc.status === "CANCELLED" && <div className="px-3 py-2 rounded-lg bg-rose-50 border border-rose-200 text-rose-700">Dibatalkan {dt(doc.cancelled_at, true)} oleh {doc.cancelled_by_name}: {doc.cancel_reason}</div>}
        <Table head={["Obat", "Batch", "ED", "Jumlah", "Nilai"]} align={["left", "left", "left", "right", "right"]} empty={!items.length}>
          {items.map((i) => (
            <tr key={i.id}>
              <td className="px-3 py-2">{i.product_name}<div className="text-[11px] text-slate-400">{i.product_code}</div></td>
              <td className="px-3 py-2">{i.batch_number || "-"}</td>
              <td className="px-3 py-2">{dt(i.expired_date)}</td>
              <td className="px-3 py-2 text-right">{num(i.qty, 2)} {i.unit_name}</td>
              <td className="px-3 py-2 text-right">{rp(i.qty * i.unit_cost)}</td>
            </tr>
          ))}
        </Table>
        <div className="flex justify-end"><button className={btn.ghost} onClick={print}><Printer className="w-4 h-4" /> Cetak</button></div>
      </div>
    </Modal>
  );
}
