"use client";

import React, { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Printer, Trash2 } from "lucide-react";
import { api } from "@/lib/api";
import { withBusy } from "@/lib/busy";
import { btn, Card, dt, errMsg, esc, Field, inputCls, Modal, Notice, num, Page, printHTML, ProductLite, ProductPicker, rp, Table, today, useWarehouses } from "@/components/pharma-ui";

const REASONS: Record<string, string> = { KEDALUWARSA: "Kedaluwarsa", RUSAK: "Rusak", RECALL: "Penarikan (recall)", LAINNYA: "Lainnya" };

interface Batch { batch_number: string; expired_date: string; current_qty: number }
interface Line { product: ProductLite; batch_number: string; expired_date?: string; qty: number; batches: Batch[] }

export default function DestructionsPage() {
  const qc = useQueryClient();
  const warehouses = useWarehouses();
  const [show, setShow] = useState(false);
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const { data: rows = [] } = useQuery<any[]>({
    queryKey: ["destructions"],
    queryFn: async () => (await api.get("/inventory/destructions")).data?.data || [],
  });

  const print = async (id: string) => withBusy("Menyiapkan cetakan...", async () => {
    try {
      const d = (await api.get(`/inventory/destructions/${id}`)).data.data;
      printBA(d.destruction, d.company, d.branch);
    } catch (e) {
      setNotice({ kind: "err", text: errMsg(e) });
    }
  });

  return (
    <Page
      title="Pemusnahan Obat & Berita Acara"
      subtitle="Obat rusak / kedaluwarsa / recall dimusnahkan dengan saksi. Stok batch dikurangi & dijurnal sebagai beban, berita acara siap cetak."
      actions={<button className={btn.primary} onClick={() => setShow(true)}><Plus className="w-4 h-4" /> Pemusnahan Baru</button>}
    >
      {notice && <Notice kind={notice.kind} text={notice.text} onClose={() => setNotice(null)} />}
      <Card>
        <Table head={["No. BA", "Tanggal", "Gudang", "Alasan", "Metode", "Apoteker", "Saksi", "Item", "Nilai", ""]} empty={rows.length === 0}>
          {rows.map((r) => (
            <tr key={r.id} className="hover:bg-slate-50">
              <td className="px-3 py-2 font-semibold">{r.doc_no}</td>
              <td className="px-3 py-2">{dt(r.date)}</td>
              <td className="px-3 py-2">{r.warehouse?.name}</td>
              <td className="px-3 py-2">{REASONS[r.reason] || r.reason}</td>
              <td className="px-3 py-2">{r.method}</td>
              <td className="px-3 py-2">{r.pharmacist}</td>
              <td className="px-3 py-2 text-xs">{[r.witness1, r.witness2].filter(Boolean).join(", ")}</td>
              <td className="px-3 py-2">{r.items?.length || 0}</td>
              <td className="px-3 py-2 text-right">{rp(r.total_value)}</td>
              <td className="px-3 py-2"><button className="p-1.5 rounded hover:bg-slate-100" title="Cetak berita acara" onClick={() => print(r.id)}><Printer className="w-4 h-4 text-slate-600" /></button></td>
            </tr>
          ))}
        </Table>
      </Card>
      {show && (
        <DestructionForm warehouses={warehouses} onClose={() => setShow(false)} onSaved={(d) => {
          setShow(false);
          setNotice({ kind: "ok", text: `Berita acara ${d.doc_no} tersimpan, stok sudah dikurangi.` });
          qc.invalidateQueries({ queryKey: ["destructions"] });
          print(d.id);
        }} />
      )}
    </Page>
  );
}

function DestructionForm({ warehouses, onClose, onSaved }: { warehouses: { id: string; name: string }[]; onClose: () => void; onSaved: (d: any) => void }) {
  const [h, setH] = useState({ warehouse_id: "", date: today(), reason: "KEDALUWARSA", method: "Dibakar (insinerator)", location: "", pharmacist: "", witness1: "", witness2: "", notes: "" });
  const [lines, setLines] = useState<Line[]>([]);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!h.warehouse_id && warehouses.length) setH((p) => ({ ...p, warehouse_id: warehouses[0].id }));
  }, [warehouses, h.warehouse_id]);

  const add = async (p: ProductLite) => {
    let batches: Batch[] = [];
    try {
      const res = await api.get(`/purchases/product-batches?product_id=${p.id}&warehouse_id=${h.warehouse_id}`);
      batches = (res.data?.data || []).filter((b: any) => Number(b.current_qty) > 0);
    } catch {}
    const b = batches[0];
    setLines((prev) => [...prev, { product: p, batches, batch_number: b?.batch_number || "", expired_date: b?.expired_date, qty: b ? Number(b.current_qty) : 1 }]);
  };
  const upd = (i: number, patch: Partial<Line>) => setLines((prev) => prev.map((l, k) => (k === i ? { ...l, ...patch } : l)));

  const save = async () => {
    setErr("");
    if (!lines.length) return setErr("Tambahkan obat yang dimusnahkan");
    if (!h.pharmacist.trim() || !h.witness1.trim()) return setErr("Apoteker penanggung jawab dan saksi 1 wajib diisi");
    setBusy(true);
    try {
      const res = await api.post("/inventory/destructions", {
        ...h, date: new Date(h.date).toISOString(),
        items: lines.map((l) => ({ product_id: l.product.id, batch_number: l.batch_number, expired_date: l.expired_date || null, qty: Number(l.qty) })),
      });
      onSaved(res.data.data);
    } catch (e) {
      setErr(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal wide title="Pemusnahan Obat" onClose={onClose}>
      <div className="space-y-4">
        <div className="grid md:grid-cols-4 gap-3">
          <Field label="Gudang">
            <select className={inputCls} value={h.warehouse_id} onChange={(e) => { setH({ ...h, warehouse_id: e.target.value }); setLines([]); }}>
              {warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
            </select>
          </Field>
          <Field label="Tanggal"><input type="date" className={inputCls} value={h.date} onChange={(e) => setH({ ...h, date: e.target.value })} /></Field>
          <Field label="Alasan">
            <select className={inputCls} value={h.reason} onChange={(e) => setH({ ...h, reason: e.target.value })}>
              {Object.entries(REASONS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
            </select>
          </Field>
          <Field label="Metode pemusnahan"><input className={inputCls} value={h.method} onChange={(e) => setH({ ...h, method: e.target.value })} /></Field>
          <Field label="Lokasi"><input className={inputCls} value={h.location} onChange={(e) => setH({ ...h, location: e.target.value })} /></Field>
          <Field label="Apoteker penanggung jawab *"><input className={inputCls} value={h.pharmacist} onChange={(e) => setH({ ...h, pharmacist: e.target.value })} /></Field>
          <Field label="Saksi 1 *"><input className={inputCls} value={h.witness1} onChange={(e) => setH({ ...h, witness1: e.target.value })} /></Field>
          <Field label="Saksi 2"><input className={inputCls} value={h.witness2} onChange={(e) => setH({ ...h, witness2: e.target.value })} /></Field>
        </div>
        <ProductPicker onPick={add} placeholder="Tambah obat yang dimusnahkan…" />
        <Table head={["Obat", "Batch", "ED", "Jumlah", ""]} empty={lines.length === 0} emptyText="Belum ada obat">
          {lines.map((l, i) => (
            <tr key={i}>
              <td className="px-3 py-2">{l.product.name}<div className="text-[11px] text-slate-400">{l.product.base_unit?.name}</div></td>
              <td className="px-3 py-2">
                {l.batches.length ? (
                  <select className={inputCls} value={l.batch_number} onChange={(e) => {
                    const b = l.batches.find((x) => x.batch_number === e.target.value);
                    upd(i, { batch_number: e.target.value, expired_date: b?.expired_date, qty: b ? Number(b.current_qty) : l.qty });
                  }}>
                    {l.batches.map((b) => <option key={b.batch_number} value={b.batch_number}>{b.batch_number} (stok {num(b.current_qty)})</option>)}
                  </select>
                ) : <input className={inputCls} placeholder="tanpa batch" value={l.batch_number} onChange={(e) => upd(i, { batch_number: e.target.value })} />}
              </td>
              <td className="px-3 py-2">{dt(l.expired_date)}</td>
              <td className="px-3 py-2 w-28"><input type="number" className={inputCls} value={l.qty} onChange={(e) => upd(i, { qty: Number(e.target.value) })} /></td>
              <td className="px-3 py-2"><button className="p-1.5 rounded hover:bg-rose-50" onClick={() => setLines((p) => p.filter((_, k) => k !== i))}><Trash2 className="w-4 h-4 text-rose-600" /></button></td>
            </tr>
          ))}
        </Table>
        <Field label="Catatan"><input className={inputCls} value={h.notes} onChange={(e) => setH({ ...h, notes: e.target.value })} /></Field>
        {err && <div className="px-3 py-2 rounded-lg bg-rose-50 border border-rose-200 text-rose-700 text-sm">{err}</div>}
        <div className="flex justify-end gap-2">
          <button className={btn.ghost} onClick={onClose}>Batal</button>
          <button className={btn.danger} disabled={busy} onClick={save}>Simpan & Kurangi Stok</button>
        </div>
      </div>
    </Modal>
  );
}

function printBA(d: any, company: any, branch: any) {
  const date = new Date(d.date);
  const hari = date.toLocaleDateString("id-ID", { weekday: "long" });
  const rows = (d.items || []).map((i: any, k: number) => `<tr><td class="c">${k + 1}</td><td>${esc(i.product?.name)}</td><td>${esc(i.batch_number || "-")}</td>
    <td>${i.expired_date ? new Date(i.expired_date).toLocaleDateString("id-ID") : "-"}</td><td class="r">${num(i.qty, 2)}</td><td>${esc(i.product?.base_unit?.name || "")}</td>
    <td class="r">${Math.round(i.qty * i.unit_cost).toLocaleString("id-ID")}</td></tr>`).join("");
  printHTML("Berita Acara " + d.doc_no, `<div class="c"><h3>${esc(company?.name)}</h3><div>${esc(branch?.address || company?.address || "")}</div></div><hr/>
    <h3 class="c"><u>BERITA ACARA PEMUSNAHAN OBAT</u></h3><div class="c">Nomor: ${esc(d.doc_no)}</div><br/>
    <p>Pada hari ini ${hari}, tanggal ${date.toLocaleDateString("id-ID", { day: "numeric", month: "long", year: "numeric" })}, bertempat di ${esc(d.location || branch?.name || "-")},
    telah dilakukan pemusnahan obat dengan alasan <b>${esc(REASONS[d.reason] || d.reason)}</b> menggunakan metode <b>${esc(d.method || "-")}</b>,
    dengan rincian sebagai berikut:</p>
    <table><tr><th>No</th><th>Nama Obat</th><th>No. Batch</th><th>ED</th><th>Jumlah</th><th>Satuan</th><th>Nilai (Rp)</th></tr>${rows}
    <tr><th colspan="6" class="r">Total nilai</th><th class="r">${Math.round(d.total_value).toLocaleString("id-ID")}</th></tr></table>
    <p>${esc(d.notes || "")}</p>
    <p>Demikian berita acara ini dibuat dengan sebenarnya untuk dapat dipergunakan sebagaimana mestinya.</p><br/>
    <table class="nb"><tr>
      <td class="c">Apoteker Penanggung Jawab<br/><br/><br/><br/>( ${esc(d.pharmacist)} )<br/>${branch?.pharmacist_sipa ? "SIPA " + esc(branch.pharmacist_sipa) : ""}</td>
      <td class="c">Saksi 1<br/><br/><br/><br/>( ${esc(d.witness1)} )</td>
      <td class="c">Saksi 2<br/><br/><br/><br/>( ${esc(d.witness2 || "....................")} )</td>
    </tr></table>
    <p style="font-size:10px;margin-top:20px">Tembusan: Dinas Kesehatan Kab/Kota, Balai POM setempat, arsip.</p>`);
}
