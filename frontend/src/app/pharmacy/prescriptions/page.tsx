"use client";

import React, { useEffect, useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Ban, FileText, Paperclip, Plus, Printer, Repeat, Search, Tag, Trash2 } from "lucide-react";
import { api } from "@/lib/api";
import { withBusy } from "@/lib/busy";
import { useAuthStore } from "@/lib/auth-store";
import { useAccess } from "@/lib/access";
import { isObatKeras, needsResep, newUUID, ResepFiles, ResepPanel, useResep } from "@/components/sales/ResepUpload";
import {
  btn, Card, dt, errMsg, esc, Field, inputCls, Modal, monthStart, Notice, Page, printHTML, ProductLite, ProductPicker, rp, Table, today, useWarehouses,
} from "@/components/pharma-ui";

interface RxItem {
  key: string;
  r_no: number;
  is_compound: boolean;
  compound_name: string;
  compound_form: string;
  compound_qty: number;
  product: ProductLite;
  qty: number;
  unit_price: number;
  signa: string;
  label_type: "PUTIH" | "BIRU";
}

interface Prescription {
  id: string;
  prescription_no: string;
  date: string;
  prescribed_date?: string;
  doctor_name: string;
  doctor_sip: string;
  doctor_address: string;
  patient_name: string;
  patient_age: string;
  patient_gender: string;
  patient_address: string;
  patient_phone: string;
  iter_count: number;
  iter_used: number;
  original_id?: string;
  subtotal: number;
  tuslah: number;
  embalase: number;
  discount: number;
  total_amount: number;
  payment_type: string;
  guarantor: string;
  pharmacist: string;
  notes: string;
  status: string;
  sale?: { invoice_no: string; payment_status: string; remaining_amount: number };
  items?: any[];
}

const FORMS = ["PUYER", "KAPSUL", "SALEP", "KRIM", "SIRUP", "LAINNYA"];
const SIGNA = ["1 dd 1", "2 dd 1", "3 dd 1", "4 dd 1", "3 dd 1 pc (sesudah makan)", "3 dd 1 ac (sebelum makan)", "prn (bila perlu)", "ue (pemakaian luar)"];
let seq = 0;
const newKey = () => `k${++seq}`;

export default function PrescriptionsPage() {
  const qc = useQueryClient();
  const { user } = useAuthStore();
  const access = useAccess();
  const isApotek = user?.company?.business_type === "APOTEK";
  const [start, setStart] = useState(monthStart());
  const [end, setEnd] = useState(today());
  const [search, setSearch] = useState("");
  const [showForm, setShowForm] = useState(false);
  const [iterFrom, setIterFrom] = useState<Prescription | null>(null);
  const [viewRx, setViewRx] = useState<Prescription | null>(null);
  const [cancelRx, setCancelRx] = useState<Prescription | null>(null);
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);

  const { data: rows = [], isLoading } = useQuery<Prescription[]>({
    queryKey: ["prescriptions", start, end, search],
    queryFn: async () => (await api.get(`/prescriptions?start_date=${start}&end_date=${end}&search=${encodeURIComponent(search)}`)).data?.data || [],
  });

  const active = rows.filter((r) => r.status !== "BATAL");
  const total = active.reduce((s, r) => s + Number(r.total_amount || 0), 0);

  const openPrint = async (id: string, kind: "copy" | "etiket" | "struk") => withBusy("Menyiapkan cetakan...", async () => {
    try {
      const d = (await api.get(`/prescriptions/${id}`)).data.data;
      printPrescription(kind, d.prescription, d.company, d.branch);
    } catch (e) {
      setNotice({ kind: "err", text: errMsg(e) });
    }
  });

  const startIter = async (r: Prescription) => {
    try {
      const d = (await api.get(`/prescriptions/${r.id}`)).data.data;
      setIterFrom(d.prescription);
      setShowForm(true);
    } catch (e) {
      setNotice({ kind: "err", text: errMsg(e) });
    }
  };

  if (!isApotek) {
    return (
      <Page title="Resep">
        <Card className="p-8 text-center text-slate-500">Menu Resep hanya tersedia untuk unit usaha <b>Apotek</b>. Pindah ke unit apotek lewat pilihan unit di header.</Card>
      </Page>
    );
  }

  return (
    <Page
      title="Resep Dokter"
      subtitle="Penerimaan resep, racikan, iter, etiket & copy resep. Stok berkurang (FEFO) dan penjualan tercatat otomatis."
      actions={<button className={btn.primary} onClick={() => { setIterFrom(null); setShowForm(true); }}><Plus className="w-4 h-4" /> Resep Baru</button>}
    >
      {notice && <Notice kind={notice.kind} text={notice.text} onClose={() => setNotice(null)} />}
      <Card className="p-3 flex flex-wrap items-end gap-3">
        <Field label="Dari"><input type="date" className={inputCls} value={start} onChange={(e) => setStart(e.target.value)} /></Field>
        <Field label="Sampai"><input type="date" className={inputCls} value={end} onChange={(e) => setEnd(e.target.value)} /></Field>
        <Field label="Cari" className="flex-1 min-w-[220px]">
          <div className="relative">
            <Search className="w-4 h-4 absolute left-2.5 top-2.5 text-slate-400" />
            <input className={inputCls + " pl-8"} placeholder="No. resep / pasien / dokter" value={search} onChange={(e) => setSearch(e.target.value)} />
          </div>
        </Field>
        <div className="text-sm text-slate-600 pb-2">{active.length} resep · <b>{rp(total)}</b></div>
      </Card>
      <Card>
        <Table head={["No. Resep", "Tanggal", "Dokter", "Pasien", "Iter", "Bayar", "Total", "Faktur", ""]} empty={!isLoading && rows.length === 0}>
          {rows.map((r) => (
            <tr key={r.id} className={"hover:bg-slate-50" + (r.status === "BATAL" ? " opacity-60" : "")}>
              <td className="px-3 py-2 font-semibold text-slate-800 whitespace-nowrap">
                {r.prescription_no}
                {r.original_id && <span className="ml-1 text-[10px] px-1.5 py-0.5 rounded bg-sky-50 text-sky-700 border border-sky-200">ITER</span>}
                {r.status === "BATAL" && <span className="ml-1 text-[10px] px-1.5 py-0.5 rounded bg-rose-50 text-rose-700 border border-rose-200">BATAL</span>}
              </td>
              <td className="px-3 py-2 whitespace-nowrap">{dt(r.date, true)}</td>
              <td className="px-3 py-2">{r.doctor_name}<div className="text-[11px] text-slate-400">{r.doctor_sip}</div></td>
              <td className="px-3 py-2">{r.patient_name}<div className="text-[11px] text-slate-400">{[r.patient_age, r.patient_gender].filter(Boolean).join(" · ")}</div></td>
              <td className="px-3 py-2">{r.iter_count > 0 ? `${r.iter_used}/${r.iter_count}` : "-"}</td>
              <td className="px-3 py-2">{r.payment_type}</td>
              <td className="px-3 py-2 text-right font-semibold">{rp(r.total_amount)}</td>
              <td className="px-3 py-2 text-xs">{r.sale?.invoice_no || "-"}</td>
              <td className="px-3 py-2">
                <div className="flex gap-1 justify-end">
                  <button title="Lihat berkas resep" className="p-1.5 rounded hover:bg-slate-100" onClick={() => setViewRx(r)}><Paperclip className="w-4 h-4 text-slate-600" /></button>
                  <button title="Etiket" className="p-1.5 rounded hover:bg-slate-100" onClick={() => openPrint(r.id, "etiket")}><Tag className="w-4 h-4 text-slate-600" /></button>
                  <button title="Copy resep" className="p-1.5 rounded hover:bg-slate-100" onClick={() => openPrint(r.id, "copy")}><FileText className="w-4 h-4 text-slate-600" /></button>
                  <button title="Struk / kuitansi" className="p-1.5 rounded hover:bg-slate-100" onClick={() => openPrint(r.id, "struk")}><Printer className="w-4 h-4 text-slate-600" /></button>
                  {r.status !== "BATAL" && r.iter_count > r.iter_used && !r.original_id && (
                    <button title="Tebus iter" className="p-1.5 rounded hover:bg-sky-50" onClick={() => startIter(r)}><Repeat className="w-4 h-4 text-sky-600" /></button>
                  )}
                  {r.status !== "BATAL" && access.can("Resep Dokter", "edit") && (
                    <button title="Batalkan resep" className="p-1.5 rounded hover:bg-rose-50" onClick={() => setCancelRx(r)}><Ban className="w-4 h-4 text-rose-600" /></button>
                  )}
                </div>
              </td>
            </tr>
          ))}
        </Table>
      </Card>
      {viewRx && (
        <Modal title={`Berkas resep ${viewRx.prescription_no}`} onClose={() => setViewRx(null)}>
          <div className="text-sm"><ResepFiles type="prescription" id={viewRx.original_id || viewRx.id} /></div>
        </Modal>
      )}
      {cancelRx && (
        <CancelModal
          rx={cancelRx}
          onClose={() => setCancelRx(null)}
          onDone={(text) => {
            setCancelRx(null);
            setNotice({ kind: "ok", text });
            qc.invalidateQueries({ queryKey: ["prescriptions"] });
          }}
        />
      )}
      {showForm && (
        <PrescriptionForm
          iterFrom={iterFrom}
          onClose={() => setShowForm(false)}
          onSaved={(rx) => {
            setShowForm(false);
            setNotice({ kind: "ok", text: `Resep ${rx.prescription_no} tersimpan (faktur ${rx.sale?.invoice_no || "-"}).` });
            qc.invalidateQueries({ queryKey: ["prescriptions"] });
            openPrint(rx.id, "etiket");
          }}
        />
      )}
    </Page>
  );
}

function CancelModal({ rx, onClose, onDone }: { rx: Prescription; onClose: () => void; onDone: (msg: string) => void }) {
  const [reason, setReason] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    setErr("");
    setBusy(true);
    try {
      const res = await api.post(`/prescriptions/${rx.id}/cancel`, { reason: reason.trim() });
      onDone(res.data?.message || "Resep dibatalkan");
    } catch (e) {
      setErr(errMsg(e));
      setBusy(false);
    }
  };
  return (
    <Modal title={`Batalkan resep ${rx.prescription_no}`} onClose={onClose}>
      <div className="space-y-3 text-sm text-slate-700">
        <p>{rx.patient_name} · <b>{rp(rx.total_amount)}</b>. Stok kembali, dan jurnal serta kas dibalik. Resep tetap tersimpan dengan status batal.</p>
        <p className="rounded border border-amber-200 bg-amber-50 p-2 text-xs text-amber-800">Obat yang sudah dibawa pasien jangan dijual lagi. Setelah dibatalkan, tahan batch-nya di menu Karantina Stok.</p>
        <Field label="Alasan *"><input autoFocus className={inputCls} value={reason} maxLength={200} onChange={(e) => setReason(e.target.value)} placeholder="Minimal 5 huruf" /></Field>
        {err && <p className="text-xs text-rose-600">{err}</p>}
        <div className="flex justify-end gap-2">
          <button className={btn.ghost} onClick={onClose} disabled={busy}>Tutup</button>
          <button className={btn.primary} onClick={submit} disabled={busy || reason.trim().length < 5}>{busy ? "Memproses..." : "Batalkan Resep"}</button>
        </div>
      </div>
    </Modal>
  );
}

function PrescriptionForm({ iterFrom, onClose, onSaved }: { iterFrom: Prescription | null; onClose: () => void; onSaved: (rx: any) => void }) {
  const warehouses = useWarehouses();
  const [warehouseId, setWarehouseId] = useState("");
  const [doctors, setDoctors] = useState<{ doctor_name: string; doctor_sip: string; doctor_address: string }[]>([]);
  const [h, setH] = useState({
    doctor_name: "", doctor_sip: "", doctor_address: "", prescribed_date: today(),
    patient_name: "", patient_age: "", patient_gender: "", patient_address: "", patient_phone: "",
    iter_count: 0, tuslah: 0, embalase: 0, discount: 0, payment_type: "TUNAI", pay_method: "CASH", paid: 0,
    customer_id: "", guarantor: "", pharmacist: "", notes: "",
  });
  const [items, setItems] = useState<RxItem[]>([]);
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState("");
  const [customers, setCustomers] = useState<{ id: string; code: string; name: string }[]>([]);
  const [rxId] = useState(newUUID);
  // Tebus iter memakai berkas resep asalnya
  const rxNames = iterFrom ? [] : items.filter((i) => needsResep(i.product) || isObatKeras(i.product?.drug_classification) || ["PREKURSOR", "OOT", "OBAT_KHUSUS_RS"].includes(i.product?.drug_classification || "")).map((i) => i.product.name);
  const resep = useResep("prescription", rxId, rxNames.length > 0);

  useEffect(() => {
    if (!warehouseId && warehouses.length) setWarehouseId(warehouses[0].id);
  }, [warehouses, warehouseId]);
  useEffect(() => {
    api.get("/prescriptions/doctors").then((r) => setDoctors(r.data?.data || [])).catch(() => {});
  }, []);
  useEffect(() => {
    if (h.payment_type === "BPJS" || h.payment_type === "ASURANSI") {
      api.get("/customers?limit=500").then((r) => {
        const d = r.data?.data;
        setCustomers(Array.isArray(d) ? d : d?.items || []);
      }).catch(() => {});
    }
  }, [h.payment_type]);
  useEffect(() => {
    if (!iterFrom) return;
    setH((p) => ({
      ...p, doctor_name: iterFrom.doctor_name, doctor_sip: iterFrom.doctor_sip, doctor_address: iterFrom.doctor_address,
      patient_name: iterFrom.patient_name, patient_age: iterFrom.patient_age, patient_gender: iterFrom.patient_gender,
      patient_address: iterFrom.patient_address, patient_phone: iterFrom.patient_phone, tuslah: iterFrom.tuslah, embalase: iterFrom.embalase,
    }));
    setItems((iterFrom.items || []).map((it: any) => ({
      key: newKey(), r_no: it.r_no, is_compound: it.is_compound, compound_name: it.compound_name, compound_form: it.compound_form || "PUYER",
      compound_qty: Number(it.compound_qty || 0), product: { ...it.product, base_unit: it.unit }, qty: Number(it.qty), unit_price: Number(it.unit_price),
      signa: it.signa, label_type: it.label_type === "BIRU" ? "BIRU" : "PUTIH",
    })));
  }, [iterFrom]);

  const set = (k: string, v: any) => setH((p) => ({ ...p, [k]: v }));
  const nextR = () => (items.length ? Math.max(...items.map((i) => i.r_no)) + 1 : 1);

  const addItem = (p: ProductLite, compoundOf?: RxItem) => {
    setItems((prev) => [
      ...prev,
      {
        key: newKey(), r_no: compoundOf ? compoundOf.r_no : nextR(), is_compound: !!compoundOf,
        compound_name: compoundOf?.compound_name || "", compound_form: compoundOf?.compound_form || "PUYER", compound_qty: compoundOf?.compound_qty || 10,
        product: p, qty: 1, unit_price: Number(p.selling_price || 0), signa: compoundOf?.signa || "", label_type: compoundOf?.label_type || "PUTIH",
      },
    ]);
  };
  const addCompound = () => {
    const r = nextR();
    setItems((prev) => [...prev, {
      key: newKey(), r_no: r, is_compound: true, compound_name: `Racikan R/${r}`, compound_form: "PUYER", compound_qty: 10,
      product: null as any, qty: 0, unit_price: 0, signa: "3 dd 1", label_type: "PUTIH",
    }]);
  };
  const upd = (key: string, patch: Partial<RxItem>) => setItems((prev) => prev.map((i) => (i.key === key ? { ...i, ...patch } : i)));
  // Ubah data racikan (nama, bentuk, jumlah, signa) untuk semua baris dalam R/ yang sama
  const updGroup = (r: number, patch: Partial<RxItem>) => setItems((prev) => prev.map((i) => (i.r_no === r && i.is_compound ? { ...i, ...patch } : i)));
  const del = (key: string) => setItems((prev) => prev.filter((i) => i.key !== key));

  const groups = useMemo(() => {
    const m = new Map<number, RxItem[]>();
    items.forEach((i) => m.set(i.r_no, [...(m.get(i.r_no) || []), i]));
    return Array.from(m.entries()).sort((a, b) => a[0] - b[0]);
  }, [items]);

  const valid = items.filter((i) => i.product && i.qty > 0);
  const subtotal = valid.reduce((s, i) => s + i.qty * i.unit_price, 0);
  const total = Math.max(0, subtotal + Number(h.tuslah || 0) + Number(h.embalase || 0) - Number(h.discount || 0));
  const isClaim = h.payment_type === "BPJS" || h.payment_type === "ASURANSI";
  const paid = isClaim ? Number(h.paid || 0) : Number(h.paid || 0) || total;
  const change = Math.max(0, paid - total);

  const save = async () => {
    setErr("");
    if (!h.doctor_name.trim() || !h.patient_name.trim()) return setErr("Nama dokter dan pasien wajib diisi");
    if (!valid.length) return setErr("Tambahkan minimal 1 obat");
    if (rxNames.length && !resep.ready) return setErr("Unggah foto atau PDF resep dokter dulu");
    if (!isClaim && paid < total) return setErr("Pembayaran kurang dari total");
    if (isClaim && !h.customer_id) return setErr("Pilih penjamin (pelanggan BPJS / asuransi)");
    setSaving(true);
    try {
      const payload = {
        id: rxId, warehouse_id: warehouseId, original_id: iterFrom?.id || null,
        prescribed_date: h.prescribed_date ? new Date(h.prescribed_date).toISOString() : null,
        doctor_name: h.doctor_name, doctor_sip: h.doctor_sip, doctor_address: h.doctor_address,
        patient_name: h.patient_name, patient_age: h.patient_age, patient_gender: h.patient_gender,
        patient_address: h.patient_address, patient_phone: h.patient_phone,
        iter_count: Number(h.iter_count || 0), tuslah: Number(h.tuslah || 0), embalase: Number(h.embalase || 0), discount: Number(h.discount || 0),
        payment_type: h.payment_type, customer_id: isClaim ? h.customer_id : null, guarantor: h.guarantor, pharmacist: h.pharmacist, notes: h.notes,
        payments: paid > 0 ? [{ method: h.payment_type === "NON_TUNAI" ? h.pay_method : "CASH", amount: paid, reference_no: h.payment_type }] : [],
        items: valid.map((i) => ({
          r_no: i.r_no, is_compound: i.is_compound, compound_name: i.compound_name, compound_form: i.compound_form, compound_qty: Number(i.compound_qty || 0),
          product_id: i.product.id, unit_id: i.product.base_unit_id, qty: Number(i.qty), unit_price: Number(i.unit_price), signa: i.signa, label_type: i.label_type,
        })),
      };
      if (rxNames.length) await resep.upload();
      const res = await api.post("/prescriptions", payload);
      onSaved(res.data.data);
    } catch (e) {
      setErr(errMsg(e));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal wide title={iterFrom ? `Tebus Iter dari ${iterFrom.prescription_no} (${iterFrom.iter_used + 1}/${iterFrom.iter_count})` : "Resep Baru"} onClose={onClose}>
      <div className="space-y-4">
        <div className="grid md:grid-cols-2 gap-4">
          <Card className="p-3 space-y-2">
            <div className="text-xs font-bold text-slate-500 uppercase">Dokter</div>
            <Field label="Nama dokter *">
              <input className={inputCls} list="doctor-list" value={h.doctor_name} disabled={!!iterFrom}
                onChange={(e) => {
                  const v = e.target.value;
                  const d = doctors.find((x) => x.doctor_name === v);
                  setH((p) => ({ ...p, doctor_name: v, ...(d ? { doctor_sip: d.doctor_sip, doctor_address: d.doctor_address } : {}) }));
                }} />
              <datalist id="doctor-list">{doctors.map((d) => <option key={d.doctor_name} value={d.doctor_name} />)}</datalist>
            </Field>
            <div className="grid grid-cols-2 gap-2">
              <Field label="No. SIP"><input className={inputCls} value={h.doctor_sip} disabled={!!iterFrom} onChange={(e) => set("doctor_sip", e.target.value)} /></Field>
              <Field label="Tgl resep"><input type="date" className={inputCls} value={h.prescribed_date} disabled={!!iterFrom} onChange={(e) => set("prescribed_date", e.target.value)} /></Field>
            </div>
            <Field label="Alamat praktik"><input className={inputCls} value={h.doctor_address} disabled={!!iterFrom} onChange={(e) => set("doctor_address", e.target.value)} /></Field>
          </Card>
          <Card className="p-3 space-y-2">
            <div className="text-xs font-bold text-slate-500 uppercase">Pasien</div>
            <Field label="Nama pasien *"><input className={inputCls} value={h.patient_name} onChange={(e) => set("patient_name", e.target.value)} /></Field>
            <div className="grid grid-cols-3 gap-2">
              <Field label="Umur"><input className={inputCls} placeholder="mis. 35 th" value={h.patient_age} onChange={(e) => set("patient_age", e.target.value)} /></Field>
              <Field label="L/P">
                <select className={inputCls} value={h.patient_gender} onChange={(e) => set("patient_gender", e.target.value)}>
                  <option value="">-</option><option value="L">L</option><option value="P">P</option>
                </select>
              </Field>
              <Field label="Telepon"><input className={inputCls} value={h.patient_phone} onChange={(e) => set("patient_phone", e.target.value)} /></Field>
            </div>
            <Field label="Alamat"><input className={inputCls} value={h.patient_address} onChange={(e) => set("patient_address", e.target.value)} /></Field>
          </Card>
        </div>

        <Card className="p-3 space-y-3">
          <div className="flex flex-wrap items-center gap-2 justify-between">
            <div className="text-xs font-bold text-slate-500 uppercase">Obat (R/)</div>
            <div className="flex items-center gap-2">
              <select className={inputCls + " w-44"} value={warehouseId} onChange={(e) => setWarehouseId(e.target.value)}>
                {warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
              </select>
              <button className={btn.ghost} onClick={addCompound}><Plus className="w-4 h-4" /> Racikan</button>
            </div>
          </div>
          <div className="w-full md:w-1/2"><ProductPicker placeholder="Tambah obat jadi (non racikan)…" onPick={(p) => addItem(p)} /></div>

          {groups.length === 0 && <div className="text-sm text-slate-400 py-4 text-center">Belum ada obat. Cari obat di atas atau tambah racikan.</div>}
          {groups.map(([r, list]) => {
            const head = list[0];
            if (head.is_compound) {
              const groupTotal = list.reduce((s, i) => s + (i.product ? i.qty * i.unit_price : 0), 0);
              return (
                <div key={r} className="border border-amber-200 bg-amber-50/40 rounded-lg p-3 space-y-2">
                  <div className="grid md:grid-cols-6 gap-2 items-end">
                    <div className="font-bold text-amber-800">R/{r} Racikan</div>
                    <Field label="Nama racikan"><input className={inputCls} value={head.compound_name} onChange={(e) => updGroup(r, { compound_name: e.target.value })} /></Field>
                    <Field label="Bentuk">
                      <select className={inputCls} value={head.compound_form} onChange={(e) => updGroup(r, { compound_form: e.target.value })}>{FORMS.map((f) => <option key={f}>{f}</option>)}</select>
                    </Field>
                    <Field label="Jumlah (bungkus/kapsul)"><input type="number" className={inputCls} value={head.compound_qty} onChange={(e) => updGroup(r, { compound_qty: Number(e.target.value) })} /></Field>
                    <Field label="Signa"><input className={inputCls} list="signa-list" value={head.signa} onChange={(e) => updGroup(r, { signa: e.target.value })} /></Field>
                    <Field label="Etiket">
                      <select className={inputCls} value={head.label_type} onChange={(e) => updGroup(r, { label_type: e.target.value as any })}><option value="PUTIH">Putih (oral)</option><option value="BIRU">Biru (luar)</option></select>
                    </Field>
                  </div>
                  {list.filter((i) => i.product).map((i) => (
                    <ItemRow key={i.key} i={i} upd={upd} del={del} />
                  ))}
                  <div className="flex items-center gap-2">
                    <div className="flex-1"><ProductPicker placeholder={`Tambah bahan ke R/${r}…`} onPick={(p) => {
                      const blank = list.find((x) => !x.product);
                      if (blank) upd(blank.key, { product: p, qty: 1, unit_price: Number(p.selling_price || 0) });
                      else addItem(p, head);
                    }} /></div>
                    <div className="text-sm text-slate-600 w-40 text-right">Subtotal {rp(groupTotal)}</div>
                    <button className="p-2 rounded hover:bg-rose-50" title="Hapus racikan" onClick={() => setItems((prev) => prev.filter((x) => x.r_no !== r))}><Trash2 className="w-4 h-4 text-rose-600" /></button>
                  </div>
                </div>
              );
            }
            return (
              <div key={r} className="border border-slate-200 rounded-lg p-3">
                {list.map((i) => <ItemRow key={i.key} i={i} upd={upd} del={del} showR />)}
              </div>
            );
          })}
          {rxNames.length > 0 && <ResepPanel resep={resep} names={rxNames} />}
          <datalist id="signa-list">{SIGNA.map((s) => <option key={s} value={s} />)}</datalist>
        </Card>

        <div className="grid md:grid-cols-2 gap-4">
          <Card className="p-3 space-y-2">
            <div className="grid grid-cols-3 gap-2">
              <Field label="Iter (ulang)" hint="0 = tidak ada iter"><input type="number" min={0} className={inputCls} value={h.iter_count} disabled={!!iterFrom} onChange={(e) => set("iter_count", Number(e.target.value))} /></Field>
              <Field label="Tuslah / jasa racik"><input type="number" className={inputCls} value={h.tuslah} onChange={(e) => set("tuslah", Number(e.target.value))} /></Field>
              <Field label="Embalase"><input type="number" className={inputCls} value={h.embalase} onChange={(e) => set("embalase", Number(e.target.value))} /></Field>
            </div>
            <div className="grid grid-cols-2 gap-2">
              <Field label="Apoteker yang menyerahkan"><input className={inputCls} value={h.pharmacist} onChange={(e) => set("pharmacist", e.target.value)} /></Field>
              <Field label="Diskon (Rp)"><input type="number" className={inputCls} value={h.discount} onChange={(e) => set("discount", Number(e.target.value))} /></Field>
            </div>
            <Field label="Catatan"><input className={inputCls} value={h.notes} onChange={(e) => set("notes", e.target.value)} /></Field>
          </Card>
          <Card className="p-3 space-y-2">
            <div className="grid grid-cols-2 gap-2">
              <Field label="Pembayaran">
                <select className={inputCls} value={h.payment_type} onChange={(e) => set("payment_type", e.target.value)}>
                  <option value="TUNAI">Tunai</option><option value="NON_TUNAI">Non tunai (QRIS / kartu / transfer)</option>
                  <option value="BPJS">BPJS (ditagihkan)</option><option value="ASURANSI">Asuransi (ditagihkan)</option>
                </select>
              </Field>
              {h.payment_type === "NON_TUNAI" && (
                <Field label="Metode">
                  <select className={inputCls} value={h.pay_method} onChange={(e) => set("pay_method", e.target.value)}>
                    <option value="QRIS">QRIS</option><option value="CARD">Kartu debit/kredit</option><option value="TRANSFER">Transfer</option>
                  </select>
                </Field>
              )}
              {isClaim && (
                <Field label="Penjamin (pelanggan)">
                  <select className={inputCls} value={h.customer_id} onChange={(e) => set("customer_id", e.target.value)}>
                    <option value="">- pilih -</option>
                    {customers.map((c) => <option key={c.id} value={c.id}>{c.code} · {c.name}</option>)}
                  </select>
                </Field>
              )}
            </div>
            {isClaim && <Field label="No. kartu / keterangan penjamin"><input className={inputCls} value={h.guarantor} onChange={(e) => set("guarantor", e.target.value)} /></Field>}
            <div className="text-sm space-y-1 pt-1">
              <Row l="Subtotal obat" v={rp(subtotal)} />
              <Row l="Tuslah + embalase" v={rp(Number(h.tuslah || 0) + Number(h.embalase || 0))} />
              {Number(h.discount) > 0 && <Row l="Diskon" v={"- " + rp(h.discount)} />}
              <Row l="TOTAL" v={rp(total)} bold />
            </div>
            <Field label={isClaim ? "Dibayar pasien (iur biaya, opsional)" : "Dibayar"}>
              <input type="number" className={inputCls} value={h.paid || ""} placeholder={isClaim ? "0" : String(Math.round(total))} onChange={(e) => set("paid", Number(e.target.value))} />
            </Field>
            {change > 0 && <Row l="Kembali" v={rp(change)} bold />}
          </Card>
        </div>

        {err && <div className="px-3 py-2 rounded-lg bg-rose-50 border border-rose-200 text-rose-700 text-sm">{err}</div>}
        <div className="flex justify-end gap-2">
          <button className={btn.ghost} onClick={onClose}>Batal</button>
          <button className={btn.primary} disabled={saving} onClick={save}>{saving ? "Menyimpan…" : "Simpan & Serahkan"}</button>
        </div>
      </div>
    </Modal>
  );
}

const Row = ({ l, v, bold }: { l: string; v: React.ReactNode; bold?: boolean }) => (
  <div className={"flex justify-between " + (bold ? "font-bold text-slate-900 text-base" : "text-slate-600")}><span>{l}</span><span>{v}</span></div>
);

function ItemRow({ i, upd, del, showR }: { i: RxItem; upd: (k: string, p: Partial<RxItem>) => void; del: (k: string) => void; showR?: boolean }) {
  return (
    <div className="grid grid-cols-12 gap-2 items-end py-1">
      <div className="col-span-12 md:col-span-4 text-sm">
        {showR && <span className="font-bold text-emerald-700 mr-1">R/{i.r_no}</span>}
        <span className="font-medium text-slate-800">{i.product?.name}</span>
        <div className="text-[11px] text-slate-400">{i.product?.drug_classification} · {i.product?.base_unit?.name || ""}</div>
      </div>
      <div className="col-span-3 md:col-span-1"><Field label="Jumlah"><input type="number" className={inputCls} value={i.qty} onChange={(e) => upd(i.key, { qty: Number(e.target.value) })} /></Field></div>
      <div className="col-span-4 md:col-span-2"><Field label="Harga"><input type="number" className={inputCls} value={i.unit_price} onChange={(e) => upd(i.key, { unit_price: Number(e.target.value) })} /></Field></div>
      {!i.is_compound ? (
        <>
          <div className="col-span-5 md:col-span-2"><Field label="Signa"><input className={inputCls} list="signa-list" value={i.signa} onChange={(e) => upd(i.key, { signa: e.target.value })} /></Field></div>
          <div className="col-span-5 md:col-span-1">
            <Field label="Etiket">
              <select className={inputCls} value={i.label_type} onChange={(e) => upd(i.key, { label_type: e.target.value as any })}><option value="PUTIH">Putih</option><option value="BIRU">Biru</option></select>
            </Field>
          </div>
        </>
      ) : <div className="hidden md:block md:col-span-3" />}
      <div className="col-span-5 md:col-span-1 text-right text-sm font-semibold pb-2">{rp(i.qty * i.unit_price)}</div>
      <div className="col-span-2 md:col-span-1 text-right pb-1"><button className="p-2 rounded hover:bg-rose-50" onClick={() => del(i.key)}><Trash2 className="w-4 h-4 text-rose-600" /></button></div>
    </div>
  );
}

// =====================================================================
// CETAK: etiket, copy resep, kuitansi
// =====================================================================
function printPrescription(kind: "copy" | "etiket" | "struk", rx: any, company: any, branch: any) {
  const items: any[] = rx.items || [];
  const groups = new Map<number, any[]>();
  items.forEach((i) => groups.set(i.r_no, [...(groups.get(i.r_no) || []), i]));
  const g = Array.from(groups.entries()).sort((a, b) => a[0] - b[0]);
  const header = `<div class="c"><h3>${esc(company?.name)}</h3><div>${esc(branch?.address || company?.address || "")}</div>
    <div>${branch?.license_no ? "SIA: " + esc(branch.license_no) + " · " : ""}${branch?.pharmacist_name ? "APA: " + esc(branch.pharmacist_name) : ""}${branch?.pharmacist_sipa ? " · SIPA: " + esc(branch.pharmacist_sipa) : ""}</div></div><hr/>`;

  if (kind === "etiket") {
    const labels = g.map(([r, list]) => {
      const h = list[0];
      const blue = h.label_type === "BIRU";
      const name = h.is_compound ? `${h.compound_name || "Racikan"} (${h.compound_form || ""} ${Number(h.compound_qty || 0)})` : `${h.product?.name} (${Number(h.qty)} ${h.unit?.name || ""})`;
      return `<div class="lbl ${blue ? "blue" : ""}">
        <div class="c b">${esc(company?.name)}</div><div class="c s">${esc(branch?.address || "")}</div>
        <div class="s">No. ${esc(rx.prescription_no)} · R/${r} · ${new Date(rx.date).toLocaleDateString("id-ID")}</div>
        <div class="b">${esc(rx.patient_name)}</div>
        <div class="big">${esc(h.signa || "")}</div>
        <div>${esc(name)}</div>
        <div class="c s">${blue ? "OBAT LUAR – TIDAK BOLEH DIMINUM" : "Diminum sesuai aturan"}</div>
      </div>`;
    }).join("");
    printHTML("Etiket " + rx.prescription_no, labels, `.lbl{width:7cm;border:2px solid #222;border-radius:6px;padding:6px;margin:6px;display:inline-block;vertical-align:top;background:#fff}
      .lbl.blue{border-color:#1d4ed8;background:#eff6ff}.b{font-weight:bold}.s{font-size:10px}.big{font-size:15px;font-weight:bold;margin:4px 0;text-align:center}`);
    return;
  }

  if (kind === "copy") {
    const body = g.map(([r, list]) => {
      const h = list[0];
      if (h.is_compound) {
        return `<div style="margin:6px 0"><b>R/</b> ${list.map((i) => `${esc(i.product?.name)} ${Number(i.qty)}`).join("<br/>&nbsp;&nbsp;&nbsp;&nbsp;")}<br/>
          &nbsp;&nbsp;&nbsp;&nbsp;m.f. ${esc(h.compound_form)} dtd No. ${Number(h.compound_qty || 0)}<br/>&nbsp;&nbsp;&nbsp;&nbsp;S ${esc(h.signa)}<br/><i>— det —</i></div>`;
      }
      return `<div style="margin:6px 0"><b>R/</b> ${esc(h.product?.name)} No. ${Number(h.qty)}<br/>&nbsp;&nbsp;&nbsp;&nbsp;S ${esc(h.signa)}<br/><i>— det —</i></div>`;
    }).join("");
    const iter = rx.iter_count > 0 ? `<div><b>Iter ${rx.iter_count}×</b> (sudah ditebus ${rx.iter_used}×)</div>` : "";
    printHTML("Copy Resep " + rx.prescription_no, `<div style="width:12cm">${header}
      <h3 class="c">SALINAN RESEP (APOGRAPH)</h3>
      <table class="nb"><tr><td>No. Resep</td><td>: ${esc(rx.prescription_no)}</td></tr>
      <tr><td>Dari dokter</td><td>: ${esc(rx.doctor_name)} ${rx.doctor_sip ? "(SIP " + esc(rx.doctor_sip) + ")" : ""}</td></tr>
      <tr><td>Tgl resep</td><td>: ${rx.prescribed_date ? new Date(rx.prescribed_date).toLocaleDateString("id-ID") : "-"}</td></tr>
      <tr><td>Pro</td><td>: ${esc(rx.patient_name)} ${rx.patient_age ? "(" + esc(rx.patient_age) + ")" : ""}</td></tr></table>
      <hr/>${body}${iter}<hr/>
      <div style="text-align:right;margin-top:20px">p.c.c.<br/><br/><br/>${esc(rx.pharmacist || branch?.pharmacist_name || "Apoteker")}<br/>${branch?.pharmacist_sipa ? "SIPA " + esc(branch.pharmacist_sipa) : ""}</div></div>`);
    return;
  }

  const lines = items.map((i) => `<tr><td>${esc(i.product?.name)}${i.is_compound ? ` <small>(R/${i.r_no})</small>` : ""}</td><td class="r">${Number(i.qty)}</td><td class="r">${Math.round(i.unit_price).toLocaleString("id-ID")}</td><td class="r">${Math.round(i.total_amount).toLocaleString("id-ID")}</td></tr>`).join("");
  printHTML("Kuitansi " + rx.prescription_no, `<div style="width:8cm">${header}
    <div>No: ${esc(rx.prescription_no)} · ${new Date(rx.date).toLocaleString("id-ID")}</div><div>Faktur: ${esc(rx.sale?.invoice_no || "-")}</div>
    <div>Pasien: ${esc(rx.patient_name)} · Dokter: ${esc(rx.doctor_name)}</div>
    <table style="margin-top:6px"><tr><th>Obat</th><th>Jml</th><th>Harga</th><th>Total</th></tr>${lines}
    <tr><td colspan="3">Tuslah</td><td class="r">${Math.round(rx.tuslah).toLocaleString("id-ID")}</td></tr>
    <tr><td colspan="3">Embalase</td><td class="r">${Math.round(rx.embalase).toLocaleString("id-ID")}</td></tr>
    ${rx.discount > 0 ? `<tr><td colspan="3">Diskon</td><td class="r">-${Math.round(rx.discount).toLocaleString("id-ID")}</td></tr>` : ""}
    <tr><th colspan="3">TOTAL</th><th class="r">${Math.round(rx.total_amount).toLocaleString("id-ID")}</th></tr></table>
    <div style="margin-top:6px">Pembayaran: ${esc(rx.payment_type)} ${rx.guarantor ? "· " + esc(rx.guarantor) : ""}</div>
    <div class="c" style="margin-top:10px">Semoga lekas sembuh</div></div>`);
}
