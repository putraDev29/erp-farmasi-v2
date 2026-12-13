"use client";

import React, { Suspense, useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, HelpCircle, Info, Loader2, Search, Trash2, Upload, X, XCircle } from "lucide-react";
import { api, formatCurrency } from "@/lib/api";
import { useAccess } from "@/lib/access";
import { CORETAX_STATUS, type CoretaxStatus } from "@/components/purchasing/coretaxStatus";
import { withBusy } from "@/lib/busy";
import { TaxInputTabs } from "@/components/purchasing/TaxInputTabs";

type Status = CoretaxStatus;

interface Check { field: string; erp: string | number; coretax: string | number; result: "ok" | "beda" | "info"; diff: number; note: string }
interface Row { key: string; status: Status; issues: string[]; match_by: string; reviewed: boolean; doc: any; purchase: any; checks: Check[] | null }
interface Data { year: number; month: number; tolerance: number; periods: { year: number; month: number; count: number; imported_at: string }[]; rows: Row[] }

const MONTHS = ["", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"];
const MODULE = "Faktur Pajak Masukan";

const STATUS = CORETAX_STATUS;
const ORDER: Status[] = ["BEDA", "PERLU_KONFIRMASI", "ISI_NOMOR", "BELUM_DI_CORETAX", "BELUM_DI_ERP", "SESUAI", "TIDAK_BERLAKU"];

const day = (d?: string) => (d ? String(d).substring(0, 10).split("-").reverse().join("/") : "-");
const errMsg = (e: any) => e?.response?.data?.message || "Terjadi kesalahan, coba lagi";
const dppOf = (p: any) => Math.max(0, (Number(p?.subtotal) || 0) - (Number(p?.discount) || 0));
const open = (r: Row) => r.status !== "SESUAI" && r.status !== "TIDAK_BERLAKU" && !r.reviewed;
const PAGE = 100;
const load = async (year: string | number, month: string | number): Promise<Data> => (await api.get("/purchases/coretax", { params: { year: year || undefined, month: month || undefined } })).data?.data;

function ResultIcon({ result }: { result: string }) {
  if (result === "ok" || result === "SESUAI") return <CheckCircle2 className="w-4 h-4 text-emerald-600" aria-label="Sesuai" />;
  if (result === "beda") return <XCircle className="w-4 h-4 text-rose-600" aria-label="Tidak sesuai" />;
  if (result === "DICEK") return <AlertTriangle className="w-4 h-4 text-amber-500" aria-label="Perlu dicek" />;
  if (result === "TIDAK_PASTI") return <HelpCircle className="w-4 h-4 text-slate-400" aria-label="Belum pasti" />;
  return <Info className="w-4 h-4 text-slate-400" aria-label="Informasi" />;
}

function ItemsTable({ row }: { row: Row }) {
  const p = row.purchase;
  const { data, isLoading, error } = useQuery({
    queryKey: ["coretax-items", p.id, row.doc?.id, row.doc?.updated_at, p.subtotal, p.tax_amount],
    queryFn: async () => (await api.get("/purchases/coretax/items", { params: { purchase_id: p.id, doc_id: row.doc?.id } })).data?.data,
    enabled: !!p.can_open,
  });
  if (!p.can_open) return <p className="text-slate-500">Rincian barang ada di cabang {p.branch_name}. Pindah ke cabang itu untuk melihatnya.</p>;
  if (isLoading) return <p className="text-slate-400">Memuat barang...</p>;
  if (error) return <p className="text-rose-600">{errMsg(error)}</p>;
  const items: any[] = data?.items || [];
  const same = row.doc && Math.abs(data.sum_dpp - row.doc.sale_price) <= 100;
  return (
    <div className="space-y-1.5">
      {(data?.hints || []).map((h: string) => (
        <p key={h} className="flex items-start gap-1.5 text-amber-900 bg-amber-50 border border-amber-200 rounded px-2 py-1 whitespace-normal">
          <AlertTriangle className="w-3.5 h-3.5 mt-px shrink-0 text-amber-500" /> <span><b>Dugaan penyebab:</b> {h}</span>
        </p>
      ))}
      <div className="overflow-x-auto border border-slate-200 rounded bg-white">
        <table className="w-full whitespace-nowrap">
          <thead className="bg-slate-100 text-slate-600">
            <tr>
              <th className="py-1 px-2 text-left">Barang</th>
              <th className="py-1 px-2 text-right">Qty</th>
              <th className="py-1 px-2 text-right">Harga</th>
              <th className="py-1 px-2 text-right">Harga PO</th>
              <th className="py-1 px-2 text-right">Potongan</th>
              <th className="py-1 px-2 text-right">DPP</th>
              <th className="py-1 px-2 text-right">PPN</th>
              <th className="py-1 px-2 text-left">Hasil cek</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {items.length === 0 && <tr><td colSpan={8} className="py-3 text-center text-slate-400">Tidak ada barang</td></tr>}
            {items.map((it) => (
              <tr key={it.id} className={it.result === "DICEK" ? "bg-amber-50/60" : ""}>
                <td className="py-1 px-2"><span className="font-medium text-slate-800">{it.name}</span> <span className="text-slate-400 font-mono">{it.code}</span></td>
                <td className="py-1 px-2 text-right font-mono">{it.qty} {it.unit}</td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(it.price)}</td>
                <td className="py-1 px-2 text-right font-mono text-slate-500">{it.po_price == null ? "-" : formatCurrency(it.po_price)}</td>
                <td className="py-1 px-2 text-right font-mono text-slate-500">{it.discount + it.nota_share > 0 ? formatCurrency(it.discount + it.nota_share) : "-"}</td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(it.dpp)}</td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(it.ppn)}</td>
                <td className="py-1 px-2">
                  <span className="flex items-center gap-1.5">
                    <ResultIcon result={it.result} />
                    <span className="whitespace-normal min-w-[160px]">
                      {it.notes.length ? it.notes.join(". ") : it.result === "SESUAI" ? "Sesuai" : "Belum bisa dipastikan"}
                    </span>
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
          {items.length > 0 && (
            <tfoot className="bg-slate-50 font-semibold border-t border-slate-200">
              <tr>
                <td colSpan={5} className="py-1 px-2 text-right">Jumlah DPP barang</td>
                <td className="py-1 px-2 text-right font-mono">{formatCurrency(data.sum_dpp)}</td>
                <td />
                <td className={`py-1 px-2 font-normal ${!row.doc ? "text-slate-500" : same ? "text-emerald-700" : "text-rose-700"}`}>
                  {row.doc ? `Coretax ${formatCurrency(row.doc.sale_price)}` : ""}
                </td>
              </tr>
            </tfoot>
          )}
        </table>
      </div>
      <p className="text-[10.5px] text-slate-500 whitespace-normal">
        File Coretax hanya berisi total per faktur, tanpa nama barang. Barang dinyatakan sesuai bila totalnya sama dengan Coretax
        {data?.po_no ? ` serta harga dan qty-nya sama dengan PO ${data.po_no}` : ""}.
      </p>
    </div>
  );
}

function PickPurchase({ row, onClose, onPick }: { row: Row; onClose: () => void; onPick: (id: string) => void }) {
  const [q, setQ] = useState("");
  const [term, setTerm] = useState("");
  useEffect(() => {
    const t = setTimeout(() => setTerm(q.trim()), 350);
    return () => clearTimeout(t);
  }, [q]);
  const d = row.doc;
  const range = useMemo(() => {
    const at = (n: number) => { const x = new Date(d.tax_date); x.setDate(x.getDate() + n); return x.toISOString().substring(0, 10); };
    return { start_date: at(-60), end_date: at(90) };
  }, [d.tax_date]);
  const { data = [], isLoading } = useQuery({
    queryKey: ["coretax-pick", term, range],
    queryFn: async () => ((await api.get("/purchases", { params: { ...range, is_verified: "true", search: term || undefined } })).data?.data || []) as any[],
  });
  // Nilai paling mendekati di atas
  const list = data.filter((p) => p.status !== "CANCELLED" && (Number(p.tax_amount) > 0 || p.tax_invoice_no)).sort((a, b) => Math.abs(dppOf(a) - d.sale_price) - Math.abs(dppOf(b) - d.sale_price)).slice(0, 50);
  return createPortal(
    <div className="fixed inset-0 z-50 bg-slate-900/40 flex items-center justify-center p-3" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div role="dialog" aria-modal="true" aria-label="Pilih pembelian" className="bg-white rounded-lg shadow-xl w-full max-w-2xl max-h-[85vh] flex flex-col text-xs">
        <div className="flex items-start justify-between gap-2 p-3 border-b border-slate-200">
          <div>
            <h2 className="font-semibold text-sm text-slate-800">Pilih pembelian untuk faktur ini</h2>
            <p className="text-slate-500 mt-0.5">{d.seller_name} • {d.reference || "tanpa referensi"} • DPP {formatCurrency(d.sale_price)} • PPN {formatCurrency(d.vat)}</p>
          </div>
          <button type="button" onClick={onClose} className="p-1 rounded hover:bg-slate-100" aria-label="Tutup"><X className="w-4 h-4" /></button>
        </div>
        <div className="p-3 pb-2">
          <input autoFocus value={q} onChange={(e) => setQ(e.target.value)} placeholder="Cari supplier, no transaksi, atau no invoice..."
            className="w-full h-8 px-2 border border-slate-300 rounded focus:outline-none focus:border-sky-500" />
        </div>
        <div className="overflow-y-auto px-3 pb-3 space-y-1">
          {isLoading && <p className="py-6 text-center text-slate-400">Memuat...</p>}
          {!isLoading && list.length === 0 && <p className="py-6 text-center text-slate-400">Tidak ada pembelian di sekitar tanggal faktur ini</p>}
          {list.map((p) => {
            const diff = dppOf(p) - d.sale_price;
            return (
              <button key={p.id} type="button" onClick={() => onPick(p.id)} className="w-full text-left border border-slate-200 rounded px-2.5 py-1.5 hover:border-sky-400 hover:bg-sky-50/50 flex justify-between gap-3">
                <span className="min-w-0">
                  <span className="font-semibold text-slate-800">{p.supplier?.name}</span>
                  <span className="block text-slate-500 truncate">{p.invoice_no} • {day(p.date)} • Invoice {p.pbf_invoice_no || "-"}</span>
                </span>
                <span className="text-right font-mono shrink-0">
                  {formatCurrency(dppOf(p))}
                  <span className={`block ${Math.abs(diff) <= 100 ? "text-emerald-700" : "text-slate-500"}`}>{Math.abs(diff) <= 100 ? "DPP sama" : `selisih ${formatCurrency(Math.abs(diff))}`}</span>
                </span>
              </button>
            );
          })}
        </div>
      </div>
    </div>,
    document.body
  );
}

function Detail({ row, canEdit, onChanged }: { row: Row; canEdit: boolean; onChanged: (msg: string) => void }) {
  const [busy, setBusy] = useState(false);
  const [pick, setPick] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [err, setErr] = useState("");
  const d = row.doc;
  const p = row.purchase;
  const run = async (path: string, body: any) => {
    setBusy(true);
    setErr("");
    try {
      const res = await api.post(`/purchases/coretax/${d.id}/${path}`, body);
      setPick(false);
      setNote(null);
      onChanged(res.data?.message || "Tersimpan");
    } catch (e) {
      setErr(errMsg(e));
      setPick(false);
    } finally {
      setBusy(false);
    }
  };
  const taxCheck = row.checks?.find((c) => c.field === "No. Faktur Pajak");
  const active = d && !["CANCELED", "CANCELLED", "AMENDED", "REJECTED", "DELETED"].includes(d.status);
  const btn = "h-7 px-2.5 rounded font-semibold disabled:opacity-50 inline-flex items-center";
  const ghost = `${btn} border border-slate-300 bg-white hover:bg-slate-100 text-slate-700`;
  const primary = `${btn} bg-sky-600 hover:bg-sky-700 text-white`;

  return (
    <div className="p-2.5 space-y-2.5 text-[11px]">
      {row.issues.length > 0 && (
        <ul className="space-y-0.5 whitespace-normal">
          {row.issues.map((s) => <li key={s} className="flex items-start gap-1.5 text-slate-700"><AlertTriangle className="w-3.5 h-3.5 mt-px text-amber-500 shrink-0" />{s}</li>)}
        </ul>
      )}
      {row.reviewed && (
        <p className="text-emerald-800 bg-emerald-50 border border-emerald-200 rounded px-2 py-1 whitespace-normal">Sudah dicek {day(d.reviewed_at)}: {d.review_note}</p>
      )}

      {row.checks && (
        <div className="overflow-x-auto border border-slate-200 rounded bg-white">
          <table className="w-full">
            <thead className="bg-slate-100 text-slate-600">
              <tr>
                <th className="py-1 px-2 text-left">Data</th>
                <th className="py-1 px-2 text-left">Di ERP{p ? <> (<Link href={`/purchasing/invoices/${p.id}`} className="text-sky-700 hover:underline">{p.invoice_no}</Link>)</> : null}</th>
                <th className="py-1 px-2 text-left">Di Coretax</th>
                <th className="py-1 px-2 text-left">Hasil</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {row.checks.map((c) => {
                const show = (v: string | number) => typeof v === "number" ? formatCurrency(v) : c.field === "Tanggal" ? day(v) : v || "-";
                return (
                  <tr key={c.field} className={c.result === "beda" ? "bg-rose-50/60" : ""}>
                    <td className="py-1 px-2 text-slate-600">{c.field}</td>
                    <td className="py-1 px-2 font-mono">{show(c.erp)}</td>
                    <td className="py-1 px-2 font-mono">{show(c.coretax)}</td>
                    <td className="py-1 px-2"><span className="flex items-center gap-1.5"><ResultIcon result={c.result} /><span className="whitespace-normal">{c.note || "Sesuai"}</span></span></td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}

      {p && <ItemsTable row={row} />}

      {err && <p className="text-rose-700" role="alert">{err}</p>}
      {canEdit && d && active && (
        <div className="flex flex-wrap items-center gap-1.5">
          {row.status === "PERLU_KONFIRMASI" && <button type="button" disabled={busy} onClick={() => run("link", { purchase_id: p.id })} className={primary}>Ya, ini pembeliannya</button>}
          {row.status !== "PERLU_KONFIRMASI" && taxCheck?.result === "beda" && p?.can_open && (
            <button type="button" disabled={busy} className={primary} onClick={() => {
              if (p.tax_invoice_no && !confirm(`Ganti No. Faktur Pajak di ${p.invoice_no}?\n\nLama: ${p.tax_invoice_no}\nBaru: ${d.tax_invoice_no}`)) return;
              run("apply-tax-no", {});
            }}>
              {p.tax_invoice_no ? "Ganti" : "Isi"} No. Faktur Pajak dari Coretax
            </button>
          )}
          <button type="button" disabled={busy} onClick={() => setPick(true)} className={ghost}>{p ? "Pilih pembelian lain" : "Pilih pembelian"}</button>
          {row.match_by === "MANUAL" && <button type="button" disabled={busy} onClick={() => run("link", { purchase_id: null })} className={ghost}>Lepas pasangan</button>}
          {row.reviewed ? (
            <button type="button" disabled={busy} onClick={() => run("review", { undo: true })} className={ghost}>Batalkan tanda dicek</button>
          ) : open(row) && note === null ? (
            <button type="button" disabled={busy} onClick={() => setNote("")} className={ghost}>Tandai sudah dicek</button>
          ) : null}
        </div>
      )}
      {canEdit && note !== null && (
        <form className="flex flex-wrap gap-1.5" onSubmit={(e) => { e.preventDefault(); if (note.trim()) run("review", { note }); }}>
          <input autoFocus value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} placeholder="Alasan, mis. ongkir ditagih terpisah" className="h-7 px-2 border border-slate-300 rounded flex-1 min-w-[200px] focus:outline-none focus:border-sky-500" />
          <button type="submit" disabled={busy || !note.trim()} className={primary}>Simpan</button>
          <button type="button" onClick={() => setNote(null)} className={ghost}>Batal</button>
        </form>
      )}
      {pick && <PickPurchase row={row} onClose={() => setPick(false)} onPick={(id) => run("link", { purchase_id: id })} />}
    </div>
  );
}

function ComparePage() {
  const router = useRouter();
  const sp = useSearchParams();
  const qc = useQueryClient();
  const { can } = useAccess();
  const year = sp.get("year") || "";
  const month = sp.get("month") || "";
  const [tab, setTab] = useState<Status | "CEK" | "SEMUA">(sp.get("cari") ? "SEMUA" : "CEK");
  const [search, setSearch] = useState(sp.get("cari") || "");
  const [page, setPage] = useState(1);
  const [expanded, setExpanded] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const [notice, setNotice] = useState<{ ok: boolean; text: string; list?: string[] } | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  const { data, isLoading, error } = useQuery<Data>({
    queryKey: ["coretax-compare", year, month],
    queryFn: () => load(year, month),
  });
  const rows = useMemo(() => data?.rows || [], [data]);
  const period = data ? `${data.year}-${String(data.month).padStart(2, "0")}` : "";
  const imported = data?.periods.find((p) => p.year === data.year && p.month === data.month);

  const go = (y: number, m: number) => {
    setPage(1);
    setExpanded(null);
    router.replace(`/purchasing/tax-invoices/compare?year=${y}&month=${m}`);
  };
  const shift = (n: number) => {
    if (!data) return;
    const d = new Date(data.year, data.month - 1 + n, 1);
    go(d.getFullYear(), d.getMonth() + 1);
  };
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["coretax-compare"] });
    qc.invalidateQueries({ queryKey: ["coretax-status"] });
    qc.invalidateQueries({ queryKey: ["dashboard-alerts"] });
    qc.invalidateQueries({ queryKey: ["purchase-tax-invoices"] });
  };

  const upload = async (file?: File) => {
    if (!file || uploading) return;
    setUploading(true);
    setNotice(null);
    try {
      const fd = new FormData();
      fd.append("file", file);
      const r = (await api.post("/purchases/coretax/import", fd, { headers: { "Content-Type": "multipart/form-data" } })).data?.data;
      const list = [...(r.filled || []).map((s: string) => `No. Faktur Pajak diisi: ${s}`), ...(r.status_changed || []).map((s: string) => `Status berubah: ${s}`), ...(r.errors || [])];
      setNotice({
        ok: !r.errors?.length,
        text: `${r.total} faktur dari Coretax sudah tersimpan: ${r.added} baru, ${r.changed} berubah.${r.filled?.length ? ` No. Faktur Pajak otomatis diisi di ${r.filled.length} pembelian.` : ""}${r.errors?.length ? ` ${r.errors.length} baris tidak terbaca dan tidak disimpan.` : ""}`,
        list,
      });
      // Semua hasil impor langsung tampil, termasuk yang sudah sesuai
      setTab("SEMUA");
      setSearch("");
      refresh();
      await qc.prefetchQuery({ queryKey: ["coretax-compare", String(r.year), String(r.month)], queryFn: () => load(r.year, r.month), staleTime: 0 });
      go(r.year, r.month);
    } catch (e) {
      setNotice({ ok: false, text: errMsg(e) });
    } finally {
      setUploading(false);
      if (fileRef.current) fileRef.current.value = "";
    }
  };

  const removePeriod = async () => {
    if (!data || !imported) return;
    if (!confirm(`Hapus ${imported.count} data impor Coretax ${MONTHS[data.month]} ${data.year}?\n\nPasangan dan catatan "sudah dicek" bulan ini ikut terhapus. Data pembelian tidak berubah, dan filenya bisa diimpor lagi.`)) return;
    try {
      const res = await api.delete("/purchases/coretax", { params: { year: data.year, month: data.month } });
      setExpanded(null);
      setNotice({ ok: true, text: res.data?.message || "Data impor dihapus" });
      refresh();
    } catch (e) {
      setNotice({ ok: false, text: errMsg(e) });
    }
  };

  const count = useMemo(() => {
    const c: Record<string, number> = { CEK: rows.filter(open).length, SEMUA: rows.length };
    for (const s of ORDER) c[s] = rows.filter((r) => r.status === s).length;
    return c;
  }, [rows]);
  const totals = useMemo(() => {
    const live = rows.filter((r) => r.doc && r.status !== "TIDAK_BERLAKU");
    const ct = live.reduce((a, r) => a + r.doc.vat, 0);
    const ok = live.filter((r) => r.status === "SESUAI" || r.reviewed).reduce((a, r) => a + r.doc.vat, 0);
    return { ct, ok };
  }, [rows]);
  const shown = useMemo(() => {
    const q = search.trim().toLowerCase();
    return rows.filter((r) => {
      if (tab === "CEK" ? !open(r) : tab !== "SEMUA" && r.status !== tab) return false;
      if (!q) return true;
      return [r.doc?.seller_name, r.doc?.tax_invoice_no, r.doc?.reference, r.purchase?.supplier_name, r.purchase?.invoice_no, r.purchase?.pbf_invoice_no, r.purchase?.tax_invoice_no]
        .some((v) => String(v || "").toLowerCase().includes(q));
    });
  }, [rows, tab, search]);
  const pages = Math.max(1, Math.ceil(shown.length / PAGE));
  const cur = Math.min(page, pages);
  const pageRows = shown.slice((cur - 1) * PAGE, cur * PAGE);

  const th = "py-1.5 px-2 font-semibold";
  const td = "py-1.5 px-2 align-top";
  const none = !isLoading && data && data.periods.length === 0;

  return (
    <div className="bg-white border border-slate-200 rounded-lg p-2 flex flex-col h-full min-h-0 text-xs gap-2 overflow-hidden">
      <TaxInputTabs>
        {can(MODULE, "create") && (
          <>
            <input ref={fileRef} type="file" accept=".xlsx" className="hidden" onChange={(e) => { const f = e.target.files?.[0]; if (f) withBusy("Mengimpor data Coretax...", () => upload(f)); }} />
            <button type="button" onClick={() => fileRef.current?.click()} disabled={uploading} className="h-7 px-3 bg-emerald-600 hover:bg-emerald-700 text-white font-semibold rounded inline-flex items-center gap-1.5 disabled:opacity-50">
              {uploading ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Upload className="w-3.5 h-3.5" />} {uploading ? "Membaca file..." : "Impor dari Coretax"}
            </button>
          </>
        )}
      </TaxInputTabs>

      {notice && (
        <div role="status" className={`shrink-0 border rounded px-2.5 py-1.5 flex items-start gap-2 ${notice.ok ? "bg-emerald-50 border-emerald-200 text-emerald-900" : "bg-rose-50 border-rose-200 text-rose-900"}`}>
          <div className="flex-1">
            {notice.text}
            {!!notice.list?.length && <ul className="mt-1 list-disc pl-4 max-h-24 overflow-y-auto">{notice.list.map((s) => <li key={s}>{s}</li>)}</ul>}
          </div>
          <button type="button" onClick={() => setNotice(null)} aria-label="Tutup"><X className="w-3.5 h-3.5" /></button>
        </div>
      )}

      <div className="shrink-0 flex flex-wrap items-center gap-x-5 gap-y-2">
        <div className="flex items-center gap-1">
          <button type="button" onClick={() => shift(-1)} className="h-7 w-7 border border-slate-300 rounded flex items-center justify-center hover:bg-slate-100" aria-label="Bulan sebelumnya"><ChevronLeft className="w-4 h-4" /></button>
          <input type="month" value={period} onChange={(e) => { const [y, m] = e.target.value.split("-").map(Number); if (y && m) go(y, m); }} aria-label="Masa pajak" className="h-7 px-2 border border-slate-300 rounded font-semibold" />
          <button type="button" onClick={() => shift(1)} className="h-7 w-7 border border-slate-300 rounded flex items-center justify-center hover:bg-slate-100" aria-label="Bulan berikutnya"><ChevronRight className="w-4 h-4" /></button>
        </div>
        {imported && (
          <>
            <div><span className="text-slate-500">PPN di Coretax </span><b className="font-mono">{formatCurrency(totals.ct)}</b></div>
            <div><span className="text-slate-500">Sudah cocok </span><b className="font-mono text-emerald-700">{formatCurrency(totals.ok)}</b></div>
            <div><span className="text-slate-500">Belum cocok </span><b className={`font-mono ${totals.ct - totals.ok > 0 ? "text-rose-700" : "text-slate-700"}`}>{formatCurrency(totals.ct - totals.ok)}</b></div>
            <div className="text-slate-500 ml-auto">Impor terakhir {new Date(imported.imported_at).toLocaleString("id-ID", { dateStyle: "medium", timeStyle: "short" })}</div>
            {can(MODULE, "delete") && (
              <button type="button" onClick={removePeriod} className="h-7 px-2 rounded text-rose-700 hover:bg-rose-50 inline-flex items-center gap-1 font-medium">
                <Trash2 className="w-3.5 h-3.5" /> Hapus data impor
              </button>
            )}
          </>
        )}
      </div>

      {data && !none && !imported && (
        <p className="shrink-0 bg-amber-50 border border-amber-200 text-amber-900 rounded px-2.5 py-1.5">
          Data Coretax untuk {MONTHS[data.month]} {data.year} belum diimpor, jadi faktur di bawah ini tampil sebagai belum ada di Coretax.
        </p>
      )}

      <div className="shrink-0 flex flex-wrap items-center gap-1.5">
        {([["CEK", "Perlu dicek"], ...ORDER.map((s) => [s, STATUS[s].label]), ["SEMUA", "Semua"]] as [typeof tab, string][]).map(([k, label]) => (
          <button key={k} type="button" onClick={() => { setTab(k); setPage(1); setExpanded(null); }} aria-pressed={tab === k} title={k in STATUS ? STATUS[k as Status].help : undefined}
            className={`h-7 px-2.5 rounded-full border font-medium ${tab === k ? "bg-slate-800 border-slate-800 text-white" : "bg-white border-slate-300 text-slate-600 hover:bg-slate-50"}`}>
            {label} <span className={tab === k ? "text-slate-300" : "text-slate-400"}>{count[k] ?? 0}</span>
          </button>
        ))}
        <div className="relative ml-auto">
          <Search className="w-3.5 h-3.5 absolute left-2 top-1/2 -translate-y-1/2 text-slate-400" />
          <input value={search} onChange={(e) => { setSearch(e.target.value); setPage(1); }} placeholder="Cari penjual / nomor..." className="h-7 pl-7 pr-2 w-56 border border-slate-300 rounded focus:outline-none focus:border-sky-500" />
        </div>
      </div>

      <div className="flex-1 min-h-0 overflow-auto border border-slate-200 rounded">
        <table className="w-full text-left border-collapse">
          <thead className="bg-slate-100 text-slate-700 sticky top-0 z-10 whitespace-nowrap">
            <tr>
              <th className="w-7" />
              <th className={th}>Penjual</th>
              <th className={th}>Faktur Pajak Coretax</th>
              <th className={th}>Pembelian ERP</th>
              <th className={`${th} text-right`}>PPN Coretax</th>
              <th className={`${th} text-right`}>PPN ERP</th>
              <th className={th}>Hasil</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {isLoading ? <tr><td colSpan={7} className="py-10 text-center text-slate-400">Mencocokkan data...</td></tr>
              : error ? <tr><td colSpan={7} className="py-10 text-center text-rose-600">{errMsg(error)}</td></tr>
              : none && rows.length === 0 ? (
                <tr><td colSpan={7} className="py-12 text-center text-slate-500">
                  <p className="font-semibold text-slate-700 text-sm">Belum ada data Coretax</p>
                  <p className="mt-1">Di Coretax buka e-Faktur, Pajak Masukan, pilih masa pajak, lalu unduh Excel. Setelah itu klik Impor dari Coretax di atas.</p>
                </td></tr>
              ) : pageRows.length === 0 ? (
                <tr><td colSpan={7} className="py-10 text-center text-slate-500">{search ? "Tidak ada yang cocok dengan pencarian ini" : tab === "CEK" ? "Semua sudah sesuai, tidak ada yang perlu dicek" : "Tidak ada data"}</td></tr>
              ) : pageRows.map((r) => {
                const d = r.doc, p = r.purchase, isOpen = expanded === r.key, st = STATUS[r.status];
                const toggle = () => setExpanded(isOpen ? null : r.key);
                return (
                  <React.Fragment key={r.key}>
                    <tr onClick={toggle} className={`cursor-pointer hover:bg-slate-50 ${isOpen ? "bg-slate-50" : ""}`}>
                      <td className="pl-2 pt-1.5 align-top">
                        <button type="button" aria-expanded={isOpen} aria-label="Lihat rincian" onClick={(e) => { e.stopPropagation(); toggle(); }}>
                          {isOpen ? <ChevronDown className="w-4 h-4 text-slate-500" /> : <ChevronRight className="w-4 h-4 text-slate-400" />}
                        </button>
                      </td>
                      <td className={`${td} font-semibold text-slate-800 min-w-[150px]`}>{d?.seller_name || p?.supplier_name}</td>
                      <td className={`${td} min-w-[170px] max-w-[230px]`}>
                        {d ? <><span className="font-mono">{d.tax_invoice_no}</span><span className="block text-slate-500 break-words">{day(d.tax_date)} • {d.reference || "tanpa referensi"}</span></> : <span className="text-slate-400">Belum ada</span>}
                      </td>
                      <td className={`${td} min-w-[170px] max-w-[230px]`}>
                        {p ? <><span className="font-mono">{p.invoice_no}</span><span className="block text-slate-500 break-words">{day(p.date)} • {p.pbf_invoice_no || "tanpa no invoice"}{p.can_open ? "" : ` • ${p.branch_name}`}</span></> : <span className="text-slate-400">Belum ada</span>}
                      </td>
                      <td className={`${td} text-right font-mono whitespace-nowrap`}>{d ? formatCurrency(d.vat) : "-"}</td>
                      <td className={`${td} text-right font-mono whitespace-nowrap ${d && p && Math.abs(d.vat - p.tax_amount) > 100 ? "text-rose-700 font-semibold" : ""}`}>{p ? formatCurrency(p.tax_amount) : "-"}</td>
                      <td className={`${td} min-w-[200px]`}>
                        <span className={`inline-block px-1.5 py-0.5 rounded border font-semibold whitespace-nowrap ${r.reviewed ? STATUS.SESUAI.cls : st.cls}`}>{r.reviewed ? "Sudah dicek" : st.label}</span>
                        {r.issues.length > 0 && r.status !== "BELUM_DI_CORETAX" && <span className="block mt-0.5 text-slate-600">{r.issues[0]}{r.issues.length > 1 ? ` (+${r.issues.length - 1} lagi)` : ""}</span>}
                      </td>
                    </tr>
                    {isOpen && <tr className="bg-slate-50"><td /><td colSpan={6}><Detail row={r} canEdit={can(MODULE, "edit")} onChanged={(text) => { setNotice({ ok: true, text }); refresh(); }} /></td></tr>}
                  </React.Fragment>
                );
              })}
          </tbody>
        </table>
      </div>

      {pages > 1 && (
        <div className="shrink-0 flex items-center justify-between text-slate-600">
          <span>{shown.length} faktur • halaman {cur} dari {pages}</span>
          <div className="flex gap-1">
            <button type="button" disabled={cur <= 1} onClick={() => setPage(cur - 1)} className="h-7 px-2 border border-slate-300 rounded disabled:opacity-40">Sebelumnya</button>
            <button type="button" disabled={cur >= pages} onClick={() => setPage(cur + 1)} className="h-7 px-2 border border-slate-300 rounded disabled:opacity-40">Berikutnya</button>
          </div>
        </div>
      )}
    </div>
  );
}

/** Cocokkan Faktur Pajak Masukan Coretax dengan faktur pembelian di ERP. */
export default function TaxInputComparePage() {
  return <Suspense fallback={null}><ComparePage /></Suspense>;
}
