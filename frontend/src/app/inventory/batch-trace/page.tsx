"use client";

import React, { useEffect, useState } from "react";
import { Printer, Search } from "lucide-react";
import { useSearchParams } from "next/navigation";
import { api } from "@/lib/api";
import { useAccess } from "@/lib/access";
import { HoldModal } from "@/components/inventory/HoldModal";
import { btn, Card, dt, errMsg, esc, Field, inputCls, Notice, num, Page, printHTML, ProductLite, ProductPicker, Stat, Table } from "@/components/pharma-ui";

export default function BatchTracePage() {
  const [product, setProduct] = useState<ProductLite | null>(null);
  const [batches, setBatches] = useState<string[]>([]);
  const [batch, setBatch] = useState("");
  const [data, setData] = useState<any>(null);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  const pick = async (p: ProductLite) => {
    setProduct(p);
    setData(null);
    setBatch("");
    try {
      // daftar batch pernah ada (termasuk yang stoknya habis) diambil dari kartu stok
      const res = await api.get(`/inventory/stock-card?product_id=${p.id}`);
      const d = res.data?.data;
      const moves: any[] = Array.isArray(d) ? d : d?.movements || d?.items || [];
      setBatches(Array.from(new Set(moves.map((m) => m.batch_number).filter(Boolean))));
    } catch {
      setBatches([]);
    }
  };

  const { can } = useAccess();
  const sp = useSearchParams();
  const [hold, setHold] = useState(false);
  const [ok, setOk] = useState("");
  // Dibuka dari Riwayat Batch (?product_id=&batch=)
  useEffect(() => {
    const id = sp.get("product_id"), b = sp.get("batch");
    if (!id || !b) return;
    setBatch(b);
    trace(id, b);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const trace = async (id = product?.id, no = batch.trim()) => {
    if (!id || !no) return;
    setBusy(true);
    setErr("");
    try {
      const res = await api.get(`/inventory/batch-trace?product_id=${id}&batch=${encodeURIComponent(no)}`);
      setData(res.data.data);
      setProduct(res.data.data.product);
    } catch (e) {
      setErr(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const print = () => {
    if (!data) return;
    const rows = (data.distributions || []).map((d: any, i: number) => `<tr><td class="c">${i + 1}</td><td>${esc(d.customer_name)}</td><td>${esc(d.pharmacy_type)}</td><td>${esc(d.address)}</td><td>${esc(d.phone)}</td>
      <td>${esc(d.invoice_no)}</td><td>${new Date(d.date).toLocaleDateString("id-ID")}</td><td class="r">${num(d.qty, 2)}</td><td></td></tr>`).join("");
    printHTML("Recall " + data.batch, `<h3 class="c">DAFTAR PENYALURAN UNTUK PENARIKAN (RECALL)</h3>
      <div>Obat: <b>${esc(data.product?.name)}</b> · NIE: ${esc(data.product?.bpom_number || "-")} · Batch: <b>${esc(data.batch)}</b></div>
      <div>Total tersalur: ${num(data.total_distributed, 2)} · Sisa stok: ${num(data.total_stock, 2)} · Pelanggan: ${data.customer_count}</div><br/>
      <table><tr><th>No</th><th>Pelanggan</th><th>Sarana</th><th>Alamat</th><th>Telepon</th><th>Faktur</th><th>Tanggal</th><th>Jumlah</th><th>Jumlah ditarik</th></tr>${rows}</table>`);
  };

  return (
    <Page title="Penelusuran Batch & Recall" subtitle="Saat BPOM / industri menarik suatu batch: lihat dari mana batch diterima, ke pelanggan mana tersalur, dan sisa stoknya.">
      <Card className="p-3 grid md:grid-cols-3 gap-3 items-end">
        <Field label="Obat">
          <ProductPicker onPick={pick} />
          {product && <div className="text-xs text-emerald-700 mt-1 font-semibold">{product.name}</div>}
        </Field>
        <Field label="No. batch">
          <input className={inputCls} list="batch-list" value={batch} onChange={(e) => setBatch(e.target.value)} placeholder="ketik / pilih batch" />
          <datalist id="batch-list">{batches.map((b) => <option key={b} value={b} />)}</datalist>
        </Field>
        <div className="flex gap-2">
          <button className={btn.primary} disabled={!product || !batch || busy} onClick={() => trace()}><Search className="w-4 h-4" /> Telusuri</button>
          {data?.stocks?.some((s: any) => s.current_qty > s.quarantine_qty) && can("Karantina Stok", "create") && <button className={btn.danger} onClick={() => setHold(true)}>Karantina semua sisa</button>}
          {data && <button className={btn.ghost} onClick={print}><Printer className="w-4 h-4" /> Cetak daftar recall</button>}
        </div>
      </Card>
      {ok && <Notice kind="ok" text={ok} onClose={() => setOk("")} />}
      {hold && data && (
        <HoldModal reason="RECALL" batches={data.stocks.filter((s: any) => s.current_qty > s.quarantine_qty).map((s: any) => ({ id: s.id, label: `${s.warehouse} · ED ${dt(s.expired_date)}`, free: s.current_qty - s.quarantine_qty }))}
          onClose={() => setHold(false)} onDone={(m) => { setHold(false); setOk(m); trace(data.product.id, data.batch); }} />
      )}
      {err && <Notice kind="err" text={err} onClose={() => setErr("")} />}
      {data && (
        <>
          <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
            <Stat label="Diterima (masuk)" value={num((data.sources || []).reduce((s: number, x: any) => s + Number(x.qty), 0), 2)} />
            <Stat label="Tersalur ke pelanggan" value={num(data.total_distributed, 2)} tone="warn" />
            <Stat label="Jumlah pelanggan" value={data.customer_count} tone="warn" />
            <Stat label="Sisa stok di gudang" value={num(data.total_stock, 2)} tone={data.total_stock > 0 ? "bad" : "good"} />
          </div>
          <Card>
            <div className="px-4 pt-3 font-semibold text-slate-700">Penyaluran ke pelanggan</div>
            <Table head={["Pelanggan", "Sarana", "Alamat", "Telepon", "Faktur", "Tanggal", "Cabang", "Jumlah"]} empty={!data.distributions?.length} emptyText="Batch ini belum tersalur">
              {(data.distributions || []).map((d: any) => (
                <tr key={d.sale_id}>
                  <td className="px-3 py-2 font-medium">{d.customer_name}<div className="text-[11px] text-slate-400">{d.customer_code}</div></td>
                  <td className="px-3 py-2">{d.pharmacy_type}</td>
                  <td className="px-3 py-2 text-xs">{d.address}</td>
                  <td className="px-3 py-2">{d.phone}</td>
                  <td className="px-3 py-2">{d.invoice_no}</td>
                  <td className="px-3 py-2">{dt(d.date)}</td>
                  <td className="px-3 py-2">{d.branch_name}</td>
                  <td className="px-3 py-2 text-right font-semibold">{num(d.qty, 2)}</td>
                </tr>
              ))}
            </Table>
          </Card>
          <div className="grid md:grid-cols-2 gap-4">
            <Card>
              <div className="px-4 pt-3 font-semibold text-slate-700">Asal penerimaan</div>
              <Table head={["Dokumen", "Jenis", "Tanggal", "Supplier", "Gudang", "Jumlah"]} empty={!data.sources?.length}>
                {(data.sources || []).map((s: any, i: number) => (
                  <tr key={i}><td className="px-3 py-2">{s.doc_no}</td><td className="px-3 py-2 text-xs">{s.doc_type}</td><td className="px-3 py-2">{dt(s.date)}</td>
                    <td className="px-3 py-2">{s.supplier_name || "-"}</td><td className="px-3 py-2">{s.warehouse}</td><td className="px-3 py-2 text-right">{num(s.qty, 2)}</td></tr>
                ))}
              </Table>
            </Card>
            <Card>
              <div className="px-4 pt-3 font-semibold text-slate-700">Sisa stok batch</div>
              <Table head={["Gudang", "ED", "Karantina", "Sisa"]} empty={!data.stocks?.length}>
                {(data.stocks || []).map((s: any, i: number) => (
                  <tr key={i}><td className="px-3 py-2">{s.warehouse}</td><td className="px-3 py-2">{dt(s.expired_date)}</td><td className="px-3 py-2 text-amber-700">{num(s.quarantine_qty, 2)}</td><td className="px-3 py-2 text-right font-semibold">{num(s.current_qty, 2)}</td></tr>
                ))}
              </Table>
              {data.total_stock > 0 && <div className="px-4 pb-3 text-xs text-rose-700">Pisahkan fisiknya, lalu tekan Karantina semua sisa supaya tidak bisa dijual. Setelah dikembalikan ke industri / dimusnahkan, catat lewat Retur Pembelian atau Pemusnahan.</div>}
            </Card>
          </div>
        </>
      )}
    </Page>
  );
}
