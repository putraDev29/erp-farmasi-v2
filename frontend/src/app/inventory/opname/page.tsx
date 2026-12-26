"use client";

import { useAuthStore } from "@/lib/auth-store";
import React, { useEffect, useMemo, useRef, useState } from "react";
import { useSearchParams } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Ban, Check, Download, Plus, Printer, RotateCcw, Send, Upload } from "lucide-react";
import { api } from "@/lib/api";
import { useAccess } from "@/lib/access";
import { CancelDocModal } from "@/components/inventory/StockDocParts";
import { SearchableAccountSelect } from "@/components/common/SearchableAccountSelect";
import { btn, Card, dt, errMsg, esc, Field, inputCls, Modal, Notice, num, Page, printHTML, ProductLite, ProductPicker, rp, Stat, Table, today, useWarehouses } from "@/components/pharma-ui";

const STATUS: Record<string, [string, string]> = {
  DRAFT: ["Sedang dihitung", "bg-sky-100 text-sky-800"],
  MENUNGGU_PERSETUJUAN: ["Menunggu persetujuan", "bg-amber-100 text-amber-800"],
  COMPLETED: ["Selesai", "bg-emerald-100 text-emerald-800"],
  CANCELLED: ["Dibatalkan", "bg-slate-200 text-slate-600"],
};
const StatusBadge = ({ s }: { s: string }) => <span className={"px-2 py-0.5 rounded-full text-xs font-semibold whitespace-nowrap " + (STATUS[s]?.[1] || "")}>{STATUS[s]?.[0] || s}</span>;

type Msg = { kind: "ok" | "err"; text: string } | null;

interface Row {
  id: string; product_code: string; product_name: string; rack: string; unit_name: string; batch_number: string; expired_date: string | null;
  system_qty: number; physical_qty: number; difference_qty: number; cost_per_unit: number; total_variance: number; uncounted: boolean; needs_recount: boolean; notes: string;
  counted_by_name: string; current_qty: number; picked_qty: number;
}

export default function OpnamePage() {
  const { can } = useAccess();
  const linked = useSearchParams().get("search") || "";
  const warehouses = useWarehouses();
  const qc = useQueryClient();
  const [openId, setOpenId] = useState<string | null>(null);
  const [f, setF] = useState({ search: linked, warehouse_id: "all", status: "all" });
  const [show, setShow] = useState(false);
  const [msg, setMsg] = useState<Msg>(null);
  const { data: rows = [], isLoading, error } = useQuery<any[]>({
    queryKey: ["opnames", f],
    queryFn: async () => (await api.get("/inventory/opname", { params: f })).data?.data || [],
  });

  if (openId) return <Sheet id={openId} onBack={() => { setOpenId(null); qc.invalidateQueries({ queryKey: ["opnames"] }); }} />;
  return (
    <Page
      title="Stock Opname"
      subtitle="Hitung fisik per batch, lalu ajukan. Stok dan jurnal baru berubah setelah selisihnya disetujui."
      actions={can("Stok Opname", "create") && <button className={btn.primary} onClick={() => setShow(true)}><Plus className="w-4 h-4" /> Opname Baru</button>}
    >
      {msg && <Notice kind={msg.kind} text={msg.text} onClose={() => setMsg(null)} />}
      {error && <Notice kind="err" text={errMsg(error)} onClose={() => {}} />}
      <Card className="p-3 grid sm:grid-cols-3 gap-3">
        <Field label="Cari"><input className={inputCls} placeholder="No. opname / catatan" value={f.search} onChange={(e) => setF({ ...f, search: e.target.value })} /></Field>
        <Field label="Gudang">
          <select className={inputCls} value={f.warehouse_id} onChange={(e) => setF({ ...f, warehouse_id: e.target.value })}>
            <option value="all">Semua gudang</option>
            {warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
          </select>
        </Field>
        <Field label="Status">
          <select className={inputCls} value={f.status} onChange={(e) => setF({ ...f, status: e.target.value })}>
            <option value="all">Semua status</option>
            {Object.entries(STATUS).map(([k, v]) => <option key={k} value={k}>{v[0]}</option>)}
          </select>
        </Field>
      </Card>
      <Card>
        <Table head={["No. Opname", "Tanggal", "Gudang", "Cakupan", "Dihitung", "Selisih", "Nilai lebih", "Nilai kurang", "Dibuat oleh", "Status"]}
          align={["left", "left", "left", "left", "right", "right", "right", "right", "left", "left"]}
          empty={rows.length === 0} emptyText={isLoading ? "Memuat data…" : "Belum ada stock opname"}>
          {rows.map((r) => (
            <tr key={r.id} className="hover:bg-emerald-50/50 cursor-pointer" onClick={() => setOpenId(r.id)}>
              <td className="px-3 py-2 font-semibold text-emerald-700">{r.opname_no}</td>
              <td className="px-3 py-2">{dt(r.date)}</td>
              <td className="px-3 py-2">{r.warehouse_name}</td>
              <td className="px-3 py-2 text-xs">{r.scope || "-"}{r.notes ? <div className="text-slate-400">{r.notes}</div> : null}</td>
              <td className="px-3 py-2 text-right">{num(r.counted_count)} / {num(r.line_count)}</td>
              <td className="px-3 py-2 text-right">{num(r.diff_count)}</td>
              <td className="px-3 py-2 text-right">{r.status === "COMPLETED" ? rp(r.gain_value) : "-"}</td>
              <td className="px-3 py-2 text-right">{r.status === "COMPLETED" ? rp(r.loss_value) : "-"}</td>
              <td className="px-3 py-2">{r.created_by_name}</td>
              <td className="px-3 py-2"><StatusBadge s={r.status} /></td>
            </tr>
          ))}
        </Table>
      </Card>
      {show && <NewOpname warehouses={warehouses} onClose={() => setShow(false)} onSaved={(id) => { setShow(false); setOpenId(id); }} />}
    </Page>
  );
}

function NewOpname({ warehouses, onClose, onSaved }: { warehouses: { id: string; name: string }[]; onClose: () => void; onSaved: (id: string) => void }) {
  const [h, setH] = useState({ warehouse_id: "", date: today(), category_id: "", rack: "", notes: "", kind: "BIASA", freeze_stock: true });
  const [products, setProducts] = useState<ProductLite[]>([]);
  const isApotek = useAuthStore((s) => s.user)?.company?.business_type === "APOTEK"; // Apotek: stok tidak dibekukan
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!h.warehouse_id && warehouses.length) setH((p) => ({ ...p, warehouse_id: warehouses[0].id }));
  }, [warehouses, h.warehouse_id]);
  const { data: cats = [] } = useQuery<any[]>({ queryKey: ["categories"], queryFn: async () => (await api.get("/categories")).data?.data || [] });
  const save = async () => {
    setBusy(true);
    setErr("");
    try {
      const res = await api.post("/inventory/opname", { ...h, category_id: h.category_id || null, product_ids: products.map((p) => p.id) });
      onSaved(res.data.data.id);
    } catch (e) {
      setErr(errMsg(e));
      setBusy(false);
    }
  };
  return (
    <Modal title="Opname Baru" onClose={onClose}>
      <div className="space-y-3">
        <div className="grid grid-cols-2 gap-3">
          <Field label="Gudang">
            <select className={inputCls} value={h.warehouse_id} onChange={(e) => setH({ ...h, warehouse_id: e.target.value })}>
              {warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
            </select>
          </Field>
          <Field label="Tanggal"><input type="date" className={inputCls} value={h.date} onChange={(e) => setH({ ...h, date: e.target.value })} /></Field>
          <Field label="Kategori">
            <select className={inputCls} value={h.category_id} onChange={(e) => setH({ ...h, category_id: e.target.value })}>
              <option value="">Semua kategori</option>
              {cats.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
            </select>
          </Field>
          <Field label="Rak"><input className={inputCls} value={h.rack} placeholder="Semua rak" onChange={(e) => setH({ ...h, rack: e.target.value })} /></Field>
          <Field label="Jenis">
            <select className={inputCls} value={h.kind} onChange={(e) => setH({ ...h, kind: e.target.value })}>
              <option value="BIASA">Opname biasa (selisih = penyesuaian)</option>
              <option value="SALDO_AWAL">Saldo awal persediaan (lawan Modal)</option>
            </select>
          </Field>
          {!isApotek && (
            <label className="flex items-center gap-2 text-sm mt-6">
              <input type="checkbox" checked={h.freeze_stock} onChange={(e) => setH({ ...h, freeze_stock: e.target.checked })} />
              Bekukan stok obat di lembar ini
            </label>
          )}
        </div>
        <Field label="Hanya obat tertentu (opsional)">
          <ProductPicker onPick={(p) => setProducts((x) => (x.some((y) => y.id === p.id) ? x : [...x, p]))} />
        </Field>
        {products.length > 0 && (
          <div className="flex flex-wrap gap-1.5">
            {products.map((p) => <button key={p.id} className="px-2 py-1 rounded bg-slate-100 text-xs hover:bg-rose-100" title="Hapus dari pilihan" onClick={() => setProducts((x) => x.filter((y) => y.id !== p.id))}>{p.name} ×</button>)}
          </div>
        )}
        <Field label="Catatan"><input className={inputCls} value={h.notes} onChange={(e) => setH({ ...h, notes: e.target.value })} /></Field>
        {err && <div className="px-3 py-2 rounded-lg bg-rose-50 border border-rose-200 text-rose-700 text-sm">{err}</div>}
        <div className="flex justify-end gap-2">
          <button className={btn.ghost} onClick={onClose}>Batal</button>
          <button className={btn.primary} disabled={busy || !h.warehouse_id} onClick={save}>{busy ? "Membuat…" : "Buat Lembar"}</button>
        </div>
      </div>
    </Modal>
  );
}

const PAGE = 50;

function Sheet({ id, onBack }: { id: string; onBack: () => void }) {
  const { can } = useAccess();
  const qc = useQueryClient();
  const file = useRef<HTMLInputElement>(null);
  const [msg, setMsg] = useState<Msg>(null);
  const [q, setQ] = useState("");
  const [filter, setFilter] = useState("all");
  const [page, setPage] = useState(0);
  const [edit, setEdit] = useState<Record<string, { qty: string; notes: string }>>({});
  const [busy, setBusy] = useState(false);
  const [modal, setModal] = useState<"" | "cancel" | "add" | "submit" | "approve" | "reject">("");
  const { data, error } = useQuery<{ opname: any; rows: Row[] }>({ queryKey: ["opname", id], queryFn: async () => (await api.get(`/inventory/opname/${id}`)).data.data });
  const { data: acct } = useQuery<{ chosen: { id: string; code: string; name: string } | null; default: { id: string; code: string; name: string } | null; editable: boolean }>({ queryKey: ["opname-account", id], queryFn: async () => (await api.get(`/inventory/opname/${id}/account`)).data.data });
  const { data: accounts = [] } = useQuery<any[]>({ queryKey: ["accounts-all"], staleTime: 300000, queryFn: async () => (await api.get("/accounting/accounts")).data?.data || [] });

  const rows = data?.rows || [];
  const op = data?.opname;
  const draft = op?.status === "DRAFT" && can("Stok Opname", "edit");
  const sum = useMemo(() => {
    const c = rows.filter((r) => !r.uncounted);
    return {
      counted: c.length, recount: rows.filter((r) => r.needs_recount).length, diff: c.filter((r) => r.difference_qty !== 0).length,
      gain: c.reduce((s, r) => s + Math.max(r.total_variance, 0), 0), loss: c.reduce((s, r) => s + Math.max(-r.total_variance, 0), 0),
    };
  }, [rows]);
  const list = rows.filter((r) => {
    if (filter === "uncounted" && !r.uncounted) return false;
    if (filter === "diff" && (r.uncounted || r.difference_qty === 0)) return false;
    if (filter === "recount" && !r.needs_recount) return false;
    const t = q.trim().toLowerCase();
    return !t || [r.product_name, r.product_code, r.batch_number, r.rack].some((x) => (x || "").toLowerCase().includes(t));
  });
  const pages = Math.max(1, Math.ceil(list.length / PAGE));
  const shown = list.slice(Math.min(page, pages - 1) * PAGE, (Math.min(page, pages - 1) + 1) * PAGE);
  const dirty = Object.keys(edit).length;

  if (!op) return <Page title="Stock Opname" actions={<button className={btn.ghost} onClick={onBack}><ArrowLeft className="w-4 h-4" /> Kembali</button>}>{error ? <Notice kind="err" text={errMsg(error)} onClose={onBack} /> : <div className="text-slate-500">Memuat…</div>}</Page>;

  const val = (r: Row) => edit[r.id] || { qty: r.uncounted ? "" : String(r.physical_qty), notes: r.notes };
  const upd = (r: Row, patch: Partial<{ qty: string; notes: string }>) => setEdit((p) => ({ ...p, [r.id]: { ...val(r), ...patch } }));
  const run = async (fn: () => Promise<any>, keepEdits = false) => {
    setBusy(true);
    setMsg(null);
    try {
      const res = await fn();
      if (!keepEdits) setEdit({});
      setMsg({ kind: "ok", text: res.data?.message || "Berhasil" });
      setModal("");
      await qc.invalidateQueries({ queryKey: ["opname", id] });
      return true;
    } catch (e) {
      setMsg({ kind: "err", text: errMsg(e) });
      return false;
    } finally {
      setBusy(false);
    }
  };
  const setAccount = async (accountId: string) => {
    await run(() => api.put(`/inventory/opname/${id}/account`, { account_id: accountId || null }), true);
    await qc.invalidateQueries({ queryKey: ["opname-account", id] });
  };
  const markPas = async (ids: string[]) => {
    if (!ids.length) return;
    if (ids.length > 1 && !confirm(`${ids.length} baris yang belum dihitung akan ditandai stok pas (fisik = stok sistem, tanpa selisih). Lanjutkan?`)) return;
    await run(() => api.post(`/inventory/opname/${id}/pas`, { ids }), true);
  };
  const save = () => {
    const items = Object.entries(edit).map(([rid, v]) => ({ id: rid, physical_qty: v.qty.trim() === "" ? null : Number(v.qty), notes: v.notes }));
    if (items.some((i) => i.physical_qty !== null && !(i.physical_qty >= 0))) return setMsg({ kind: "err", text: "Jumlah fisik harus angka 0 atau lebih" });
    run(() => api.put(`/inventory/opname/${id}/items`, { items }));
  };
  const download = async () => {
    try {
      const res = await api.get(`/inventory/opname/${id}/excel`, { responseType: "blob" });
      const a = document.createElement("a");
      a.href = URL.createObjectURL(res.data);
      a.download = `opname-${op.opname_no.replace(/\//g, "-")}.xlsx`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 5000);
    } catch {
      setMsg({ kind: "err", text: "Gagal mengunduh Excel" });
    }
  };
  const upload = (f?: File) => {
    if (!f) return;
    const fd = new FormData();
    fd.append("file", f);
    run(() => api.post(`/inventory/opname/${id}/import`, fd, { headers: { "Content-Type": "multipart/form-data" } }));
    if (file.current) file.current.value = "";
  };
  const print = () => {
    const done = op.status === "COMPLETED" || op.status === "MENUNGGU_PERSETUJUAN";
    const body = rows.map((r, i) => `<tr><td class="c">${i + 1}</td><td>${esc(r.rack)}</td><td>${esc(r.product_code)}</td><td>${esc(r.product_name)}</td><td>${esc(r.batch_number || "Tanpa batch")}</td><td>${dt(r.expired_date)}</td><td>${esc(r.unit_name)}</td>
      ${done ? `<td class="r">${num(r.system_qty, 4)}</td><td class="r">${r.uncounted ? "tidak dihitung" : num(r.physical_qty, 4)}</td><td class="r">${r.uncounted ? "-" : num(r.difference_qty, 4)}</td><td class="r">${r.uncounted ? "-" : rp(r.total_variance)}</td>` : `<td style="width:90px"></td>`}<td>${esc(r.notes)}</td></tr>`).join("");
    printHTML("Opname " + op.opname_no, `<h3 class="c">${done ? "BERITA ACARA STOCK OPNAME" : "LEMBAR HITUNG STOCK OPNAME"}</h3>
      <div>No: <b>${esc(op.opname_no)}</b> · Tanggal: ${dt(op.date)} · Gudang: ${esc(op.warehouse?.name)} · Cakupan: ${esc(op.scope)}</div><br/>
      <table><tr><th>No</th><th>Rak</th><th>Kode</th><th>Obat</th><th>Batch</th><th>ED</th><th>Satuan</th>${done ? "<th>Sistem</th><th>Fisik</th><th>Selisih</th><th>Nilai</th>" : "<th>Fisik</th>"}<th>Catatan</th></tr>${body}</table>
      ${done ? `<p>Nilai lebih: <b>${rp(sum.gain)}</b> · Nilai kurang: <b>${rp(sum.loss)}</b></p>` : ""}
      <br/><table class="nb"><tr><td class="c">Penghitung<br/><br/><br/><br/>( ${esc(op.submitted_by_name || "....................")} )</td><td class="c">Saksi<br/><br/><br/><br/>( .................... )</td><td class="c">Penyetuju<br/><br/><br/><br/>( ${esc(op.approved_by_name || "....................")} )</td></tr></table>`);
  };

  const approver = op.status === "MENUNGGU_PERSETUJUAN" && can("Persetujuan Stok Opname", "edit");
  return (
    <Page
      title={op.opname_no}
      subtitle={`${op.warehouse?.name} · ${dt(op.date)} · ${op.scope}${op.notes ? " · " + op.notes : ""}`}
      actions={<>
        <button className={btn.ghost} onClick={() => (!dirty || confirm("Hitungan yang belum disimpan akan hilang. Kembali?")) && onBack()}><ArrowLeft className="w-4 h-4" /> Kembali</button>
        <button className={btn.ghost} onClick={print}><Printer className="w-4 h-4" /> Cetak</button>
        <button className={btn.ghost} onClick={download}><Download className="w-4 h-4" /> Unduh Excel</button>
        {draft && <>
          <button className={btn.ghost} disabled={busy || dirty > 0} title={dirty ? "Simpan hitungan dulu" : ""} onClick={() => file.current?.click()}><Upload className="w-4 h-4" /> Impor Excel</button>
          <input ref={file} type="file" accept=".xlsx" className="hidden" onChange={(e) => upload(e.target.files?.[0])} />
          <button className={btn.ghost} onClick={() => setModal("add")}><Plus className="w-4 h-4" /> Batch Lain</button>
        </>}
        {["DRAFT", "MENUNGGU_PERSETUJUAN"].includes(op.status) && can("Stok Opname", "delete") && <button className={btn.ghost} onClick={() => setModal("cancel")}><Ban className="w-4 h-4 text-rose-600" /> Batalkan</button>}
        {draft && <button className={btn.primary} disabled={busy || dirty > 0 || sum.counted === 0} title={dirty ? "Simpan hitungan dulu" : ""} onClick={() => setModal("submit")}><Send className="w-4 h-4" /> Ajukan</button>}
        {approver && <>
          <button className={btn.ghost} onClick={() => setModal("reject")}><RotateCcw className="w-4 h-4" /> Kembalikan</button>
          <button className={btn.primary} onClick={() => setModal("approve")}><Check className="w-4 h-4" /> Setujui Selisih</button>
        </>}
      </>}
    >
      {msg && <div className="whitespace-pre-line"><Notice kind={msg.kind} text={msg.text} onClose={() => setMsg(null)} /></div>}
      {op.reject_note && op.status === "DRAFT" && <div className="px-4 py-2.5 rounded-lg text-sm border bg-amber-50 border-amber-200 text-amber-800">Dikembalikan penyetuju: {op.reject_note}</div>}
      {op.status === "CANCELLED" && <div className="px-4 py-2.5 rounded-lg text-sm border bg-slate-100 border-slate-200 text-slate-700">Dibatalkan {dt(op.cancelled_at, true)} oleh {op.cancelled_by_name}: {op.cancel_reason}</div>}
      <div className="grid grid-cols-2 md:grid-cols-5 gap-3">
        <Stat label="Status" value={<StatusBadge s={op.status} />} />
        <Stat label="Sudah dihitung" value={`${num(sum.counted)} / ${num(rows.length)}`} tone={sum.counted === rows.length ? "good" : "warn"} />
        <Stat label="Baris selisih" value={num(sum.diff)} />
        <Stat label="Nilai lebih" value={rp(sum.gain)} tone="good" />
        <Stat label="Nilai kurang" value={rp(sum.loss)} tone="bad" />
      </div>
      <Card className="p-3 flex flex-wrap gap-3 items-center text-sm">
        <span className="font-semibold text-slate-700">Akun selisih (Pengaturan Stok):</span>
        <div className="w-72 max-w-full">
          {acct?.editable && (can("Stok Opname", "edit") || can("Persetujuan Stok Opname", "edit")) ? (
            <SearchableAccountSelect accounts={accounts} value={acct?.chosen?.id || ""} onChange={(v) => setAccount(v)} placeholder={acct?.default ? `Bawaan: ${acct.default.code} ${acct.default.name}` : "Bawaan: Pendapatan Lain-lain / Beban Item Keluar"} allowClear={true} />
          ) : (
            <span className="font-medium">{acct?.chosen ? `${acct.chosen.code} ${acct.chosen.name}` : acct?.default ? `${acct.default.code} ${acct.default.name}` : "Bawaan sistem"}</span>
          )}
        </div>
        <span className="text-xs text-slate-500">Selisih lebih masuk kredit, selisih kurang masuk debit di akun ini. Nilai memakai harga beli terakhir per satuan terkecil.</span>
      </Card>
      <Card className="p-3 flex flex-wrap gap-3 items-center">
        <input className={inputCls + " max-w-xs"} placeholder="Cari obat, kode, batch, rak…" value={q} onChange={(e) => { setQ(e.target.value); setPage(0); }} />
        {([["all", "Semua"], ["uncounted", "Belum dihitung"], ["diff", "Selisih"], ["recount", `Hitung ulang (${sum.recount})`]] as const).map(([k, l]) => (
          <button key={k} className={"px-3 py-1.5 rounded-lg text-sm font-medium " + (filter === k ? "bg-slate-800 text-white" : "bg-slate-100 text-slate-700 hover:bg-slate-200")} onClick={() => { setFilter(k); setPage(0); }}>{l}</button>
        ))}
        {draft && list.some((r) => r.uncounted) && <button className={btn.ghost} disabled={busy || dirty > 0} title={dirty ? "Simpan hitungan dulu" : "Isi fisik = stok sistem untuk semua baris yang belum dihitung"} onClick={() => markPas(list.filter((r) => r.uncounted).map((r) => r.id))}><Check className="w-4 h-4" /> Stok pas semua ({list.filter((r) => r.uncounted).length})</button>}
        {draft && <button className={btn.primary + " ml-auto"} disabled={busy || !dirty} onClick={save}>{busy ? "Menyimpan…" : `Simpan Hitungan${dirty ? ` (${dirty})` : ""}`}</button>}
      </Card>
      <Card>
        <Table head={["Rak", "Obat", "Batch", "ED", "Sistem", "Fisik", "Selisih", "Nilai", "Catatan"]} align={["left", "left", "left", "left", "right", "right", "right", "right", "left"]} empty={!shown.length}>
          {shown.map((r) => {
            const v = val(r);
            return (
              <tr key={r.id} className={r.needs_recount ? "bg-amber-50" : edit[r.id] ? "bg-sky-50" : r.uncounted ? "" : r.difference_qty !== 0 ? "bg-rose-50/60" : "bg-emerald-50/40"}>
                <td className="px-3 py-1.5">{r.rack || "-"}</td>
                <td className="px-3 py-1.5">{r.product_name}<div className="text-[11px] text-slate-400">{r.product_code}</div></td>
                <td className="px-3 py-1.5">{r.batch_number || <span className="text-purple-700">Tanpa batch</span>}</td>
                <td className="px-3 py-1.5 whitespace-nowrap">{dt(r.expired_date)}</td>
                <td className="px-3 py-1.5 text-right whitespace-nowrap">{num(r.system_qty, 4)} {r.unit_name}
                  {r.picked_qty > 0 && op.status === "DRAFT" && <div className="text-[11px] text-amber-700">{num(r.picked_qty, 4)} sudah diambil Picker, ikut dihitung</div>}
                  {r.needs_recount && <div className="text-[11px] text-amber-700">Stok bergerak, hitung ulang</div>}
                </td>
                <td className="px-3 py-1.5 text-right w-28">{draft ? <><input type="number" min={0} step="any" className={inputCls + " text-right !py-1"} value={v.qty} placeholder="-" onChange={(e) => upd(r, { qty: e.target.value })} onKeyDown={(e) => {
                  if (e.key !== "Enter") return;
                  if (!edit[r.id] && v.qty !== "") upd(r, {}); // Enter = hitungan sama, catat ulang
                  const all = Array.from(document.querySelectorAll<HTMLInputElement>("input[data-fisik]"));
                  all[all.indexOf(e.currentTarget) + 1]?.focus();
                }} data-fisik />{r.uncounted && !edit[r.id] && <button type="button" className="block ml-auto text-[11px] text-emerald-700 hover:underline" disabled={busy} onClick={() => markPas([r.id])}>Stok pas</button>}{!r.uncounted && !edit[r.id] && <button type="button" className="block ml-auto text-[11px] text-sky-700 hover:underline" disabled={busy} onClick={() => run(() => api.post(`/inventory/opname/${id}/items/${r.id}/recount`))}>Hitung ulang</button>}</> : r.uncounted ? <span className="text-slate-400">tidak dihitung</span> : num(r.physical_qty, 4)}</td>
                <td className={"px-3 py-1.5 text-right font-semibold " + (r.difference_qty < 0 ? "text-rose-700" : r.difference_qty > 0 ? "text-emerald-700" : "text-slate-400")}>{r.uncounted || edit[r.id] ? "-" : (r.difference_qty > 0 ? "+" : "") + num(r.difference_qty, 4)}</td>
                <td className="px-3 py-1.5 text-right whitespace-nowrap">{r.uncounted || edit[r.id] ? "-" : rp(r.total_variance)}{!r.uncounted && !edit[r.id] && r.cost_per_unit > 0 && <div className="text-[11px] text-slate-400">@ {rp(r.cost_per_unit)} / {r.unit_name}</div>}</td>
                <td className="px-3 py-1.5">{draft ? <input className={inputCls + " !py-1"} maxLength={200} value={v.notes} onChange={(e) => upd(r, { notes: e.target.value })} /> : r.notes || "-"}</td>
              </tr>
            );
          })}
        </Table>
        {pages > 1 && (
          <div className="flex items-center justify-end gap-2 p-3 text-sm">
            <button className={btn.ghost} disabled={page <= 0} onClick={() => setPage(page - 1)}>Sebelumnya</button>
            <span>{Math.min(page, pages - 1) + 1} / {pages}</span>
            <button className={btn.ghost} disabled={page >= pages - 1} onClick={() => setPage(page + 1)}>Berikutnya</button>
          </div>
        )}
      </Card>
      {modal === "cancel" && <CancelDocModal title={"Batalkan " + op.opname_no} text="Stok tidak berubah. Lembar tetap tersimpan dengan status Dibatalkan." url={`/inventory/opname/${id}`} onClose={() => setModal("")}
        onDone={(text) => { setModal(""); setEdit({}); setMsg({ kind: "ok", text }); qc.invalidateQueries({ queryKey: ["opname", id] }); }} />}
      {modal === "add" && <AddBatch onClose={() => setModal("")} busy={busy} error={msg?.kind === "err" ? msg.text : ""} onSave={(item) => run(() => api.put(`/inventory/opname/${id}/items`, { items: [item] }), true)} />}
      {modal === "submit" && (
        <Confirm title="Ajukan Persetujuan" ok="Ajukan" busy={busy} error={msg?.kind === "err" ? msg.text : ""} onClose={() => setModal("")} onOk={() => run(() => api.post(`/inventory/opname/${id}/submit`))}>
          {num(sum.counted)} baris dihitung, {num(sum.diff)} selisih.
          {rows.length > sum.counted && <div className="mt-2 text-amber-700">{num(rows.length - sum.counted)} baris belum dihitung dan stoknya tidak akan diubah. Isi 0 bila barangnya memang habis.</div>}
        </Confirm>
      )}
      {modal === "approve" && (
        <Confirm title="Setujui Selisih" ok="Setujui & Sesuaikan Stok" busy={busy} error={msg?.kind === "err" ? msg.text : ""} onClose={() => setModal("")} onOk={() => run(() => api.post(`/inventory/opname/${id}/approve`))}>
          {num(sum.diff)} batch disesuaikan. Nilai lebih {rp(sum.gain)}, nilai kurang {rp(sum.loss)}. Stok dan jurnal langsung berubah dan tidak bisa dibatalkan; koreksi berikutnya lewat opname baru.
        </Confirm>
      )}
      {modal === "reject" && <Reject busy={busy} error={msg?.kind === "err" ? msg.text : ""} onClose={() => setModal("")} onOk={(note) => run(() => api.post(`/inventory/opname/${id}/reject`, { note }))} />}
    </Page>
  );
}

const ErrBox = ({ text }: { text: string }) => (text ? <div className="px-3 py-2 rounded-lg bg-rose-50 border border-rose-200 text-rose-700 whitespace-pre-line">{text}</div> : null);

function Confirm({ title, ok, busy, error, onClose, onOk, children }: { title: string; ok: string; busy: boolean; error: string; onClose: () => void; onOk: () => void; children: React.ReactNode }) {
  return (
    <Modal title={title} onClose={onClose}>
      <div className="space-y-4 text-sm text-slate-700">
        <div>{children}</div>
        <ErrBox text={error} />
        <div className="flex justify-end gap-2"><button className={btn.ghost} onClick={onClose}>Kembali</button><button className={btn.primary} disabled={busy} onClick={onOk}>{busy ? "Memproses…" : ok}</button></div>
      </div>
    </Modal>
  );
}

function Reject({ busy, error, onClose, onOk }: { busy: boolean; error: string; onClose: () => void; onOk: (note: string) => void }) {
  const [note, setNote] = useState("");
  return (
    <Modal title="Kembalikan untuk Dihitung Ulang" onClose={onClose}>
      <div className="space-y-3 text-sm">
        <Field label="Alasan *"><input autoFocus className={inputCls} maxLength={200} value={note} onChange={(e) => setNote(e.target.value)} placeholder="Minimal 5 huruf" /></Field>
        <ErrBox text={error} />
        <div className="flex justify-end gap-2"><button className={btn.ghost} onClick={onClose}>Batal</button><button className={btn.primary} disabled={busy || note.trim().length < 5} onClick={() => onOk(note)}>Kembalikan</button></div>
      </div>
    </Modal>
  );
}

function AddBatch({ busy, error, onClose, onSave }: { busy: boolean; error: string; onClose: () => void; onSave: (item: any) => void }) {
  const [p, setP] = useState<ProductLite | null>(null);
  const [f, setF] = useState({ batch_number: "", expired_date: "", qty: "", notes: "" });
  return (
    <Modal title="Batch yang Tidak Ada di Lembar" onClose={onClose}>
      <div className="space-y-3 text-sm">
        <p className="text-slate-600">Untuk batch yang ditemukan di rak tetapi tidak tercatat di sistem.</p>
        <ProductPicker onPick={setP} />
        {p && <div className="font-semibold text-emerald-700">{p.name} ({p.base_unit?.name || "satuan terkecil"})</div>}
        <div className="grid grid-cols-3 gap-3">
          <Field label="No. Batch *"><input className={inputCls} value={f.batch_number} onChange={(e) => setF({ ...f, batch_number: e.target.value })} /></Field>
          <Field label="Tanggal ED *"><input type="date" className={inputCls} value={f.expired_date} onChange={(e) => setF({ ...f, expired_date: e.target.value })} /></Field>
          <Field label="Fisik *"><input type="number" min={0} step="any" className={inputCls} value={f.qty} onChange={(e) => setF({ ...f, qty: e.target.value })} /></Field>
        </div>
        <Field label="Catatan"><input className={inputCls} maxLength={200} value={f.notes} onChange={(e) => setF({ ...f, notes: e.target.value })} /></Field>
        <ErrBox text={error} />
        <div className="flex justify-end gap-2">
          <button className={btn.ghost} onClick={onClose}>Batal</button>
          <button className={btn.primary} disabled={busy || !p || !f.batch_number.trim() || !f.expired_date || f.qty === ""} onClick={() => onSave({ product_id: p!.id, batch_number: f.batch_number, expired_date: f.expired_date, physical_qty: Number(f.qty), notes: f.notes })}>Tambahkan</button>
        </div>
      </div>
    </Modal>
  );
}
