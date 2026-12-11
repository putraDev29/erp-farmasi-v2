"use client";

import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { X } from "lucide-react";
import { api, formatCurrency, formatDate } from "@/lib/api";

export const ffErrMsg = (e: any) => e?.response?.data?.message || e?.message || "Terjadi kesalahan";
const errMsg = ffErrMsg;

export const FF_LABEL: Record<string, { text: string; tone: string }> = {
  MENUNGGU_PICKING: { text: "Menunggu Picker", tone: "bg-slate-100 text-slate-700" },
  PICKING: { text: "Sedang Picking", tone: "bg-sky-100 text-sky-800" },
  PERLU_REVISI: { text: "Stok Kurang", tone: "bg-amber-100 text-amber-800" },
  MENUNGGU_CEK: { text: "Menunggu Checker", tone: "bg-indigo-100 text-indigo-800" },
  CEK: { text: "Sedang Dicek", tone: "bg-violet-100 text-violet-800" },
  MENUNGGU_CETAK: { text: "Lulus Cek · Belum Cetak/Scan Faktur", tone: "bg-orange-100 text-orange-800" },
  SIAP_KIRIM: { text: "Siap Kirim", tone: "bg-emerald-100 text-emerald-800" },
  BATAL: { text: "Dibatalkan", tone: "bg-rose-100 text-rose-800" },
};

export function FfModal({ title, onClose, children, footer, wide }: { title: React.ReactNode; onClose: () => void; children: React.ReactNode; footer?: React.ReactNode; wide?: boolean }) {
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
      <div className={"bg-white rounded-lg shadow-xl w-full max-h-[92vh] flex flex-col text-xs " + (wide ? "max-w-5xl" : "max-w-lg")}>
        <div className="flex items-center justify-between px-4 py-2.5 border-b border-slate-200">
          <h3 className="font-bold text-slate-800 text-sm">{title}</h3>
          <button onClick={onClose} className="p-1 rounded hover:bg-slate-100"><X className="w-4 h-4" /></button>
        </div>
        <div className="p-4 space-y-3 overflow-y-auto">{children}</div>
        {footer && <div className="flex justify-end gap-2 px-4 py-2.5 border-t border-slate-200">{footer}</div>}
      </div>
    </div>
  );
}

/**
 * Batal Item / Batal Invoice — satu-satunya tempat pembatalan (menu Penjualan → Ubah / Batal).
 * Centang item yang dibatalkan; centang semua = seluruh invoice dibatalkan.
 * HP picker & checker langsung menerima peringatan merah.
 */
export function CancelSaleModal({ saleId, preselect = [], onClose, onDone }: { saleId: string; preselect?: string[]; onClose: () => void; onDone: (msg: string) => void }) {
  const { data, isLoading, error } = useQuery<any>({
    queryKey: ["fulfillment-detail", saleId],
    queryFn: async () => (await api.get(`/fulfillment/${saleId}`)).data?.data,
  });
  const { data: done = [] } = useQuery<any[]>({
    queryKey: ["fulfillment-cancels", saleId],
    queryFn: async () => (await api.get(`/fulfillment/cancellations?sale_id=${saleId}`)).data?.data || [],
  });
  const [sel, setSel] = useState<Record<string, boolean>>(() => Object.fromEntries(preselect.map((id) => [id, true])));
  const [reason, setReason] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirmStep, setConfirmStep] = useState(false);

  const lines: any[] = data?.lines || [];
  const picked = lines.filter((l) => sel[l.sale_item_id]);
  const all = lines.length > 0 && picked.length === lines.length;
  const blocked = data && ["DIKIRIM", "SELESAI", "DITERIMA", "CANCELLED"].includes(String(data.status || "").toUpperCase());
  const posted = data?.fulfillment_status === "SIAP_KIRIM" || data?.fulfillment_status === "MENUNGGU_CETAK";
  const anyPicked = picked.some((l) => Number(l.picked_qty) > 0) || posted;
  const reasons = ["Pelanggan membatalkan pesanan", "Pelanggan mengganti obat", "Pelanggan mengurangi jumlah", "Salah input pesanan"];

  const submit = async () => {
    setBusy(true);
    setErr("");
    try {
      const res = await api.post(`/fulfillment/${saleId}/cancel-items`, { sale_item_ids: picked.map((l) => l.sale_item_id), reason: reason.trim() });
      onDone(res.data?.message || "Pembatalan tersimpan");
    } catch (e) {
      setErr(errMsg(e));
      setConfirmStep(false);
    } finally {
      setBusy(false);
    }
  };

  const next = () => {
    if (picked.length === 0) return setErr("Centang item yang dibatalkan (atau centang semua untuk membatalkan seluruh invoice).");
    if (!reason.trim()) return setErr("Tulis alasan batal dari pelanggan.");
    setErr("");
    setConfirmStep(true);
  };

  return (
    <FfModal wide onClose={onClose}
      title={<span className="text-rose-700">Batal Item / Invoice{data ? ` — ${data.invoice_no} · ${data.customer_name}` : ""}</span>}
      footer={
        confirmStep ? (
          <>
            <button onClick={() => setConfirmStep(false)} disabled={busy} className="h-7 px-3 border border-slate-300 rounded text-slate-600 hover:bg-slate-100">Kembali</button>
            <button onClick={submit} disabled={busy} className="h-7 px-4 bg-rose-600 text-white rounded font-bold hover:bg-rose-700 disabled:opacity-50">
              {busy ? "Memproses..." : all ? "Ya, Batalkan Seluruh Invoice" : `Ya, Batalkan ${picked.length} Item`}
            </button>
          </>
        ) : (
          <>
            <button onClick={onClose} className="h-7 px-3 border border-slate-300 rounded text-slate-600 hover:bg-slate-100">Tutup</button>
            <button onClick={next} disabled={!!blocked || lines.length === 0} className="h-7 px-4 bg-rose-600 text-white rounded font-bold hover:bg-rose-700 disabled:opacity-40">
              {all ? "Batalkan Seluruh Invoice" : `Batalkan ${picked.length || ""} Item`}
            </button>
          </>
        )
      }>
      {isLoading && <div className="text-slate-400">Memuat item...</div>}
      {error && <div className="p-2 rounded bg-rose-50 border border-rose-200 text-rose-700">{errMsg(error)}</div>}
      {blocked && (
        <div className="p-2.5 rounded bg-amber-50 border border-amber-200 text-amber-800">
          Invoice sudah dikirim / selesai / dibatalkan. Pembatalan setelah dikirim lewat <b>Retur Penjualan</b>.
        </div>
      )}
      {data && !blocked && !confirmStep && (
        <>
          <div className="flex flex-wrap items-center gap-2 text-slate-600">
            <span>Status gudang: <b className="px-1.5 py-0.5 rounded bg-slate-100">{FF_LABEL[data.fulfillment_status]?.text || data.fulfillment_status}</b></span>
            {data.picker_name && <span>Picker: <b>{data.picker_name}</b></span>}
            {data.checker_name && <span>Checker: <b>{data.checker_name}</b></span>}
          </div>
          <table className="w-full border-collapse">
            <thead className="bg-slate-50 text-slate-700">
              <tr>
                <th className="px-2 py-1.5 border border-slate-200 w-24">
                  <label className="inline-flex items-center gap-1 cursor-pointer select-none">
                    <input type="checkbox" checked={all} onChange={(e) => setSel(e.target.checked ? Object.fromEntries(lines.map((l) => [l.sale_item_id, true])) : {})} />
                    <span>Semua</span>
                  </label>
                </th>
                <th className="px-2 py-1.5 text-left border border-slate-200">Obat</th>
                <th className="px-2 py-1.5 text-right border border-slate-200">Qty</th>
                <th className="px-2 py-1.5 text-left border border-slate-200">Rak</th>
                <th className="px-2 py-1.5 text-left border border-slate-200">Posisi barang</th>
              </tr>
            </thead>
            <tbody>
              {lines.map((l) => {
                const on = !!sel[l.sale_item_id];
                const took = Number(l.picked_qty) > 0 || posted;
                return (
                  <tr key={l.sale_item_id} onClick={() => setSel((s) => ({ ...s, [l.sale_item_id]: !on }))}
                    className={"cursor-pointer " + (on ? "bg-rose-50 text-rose-800" : "hover:bg-slate-50")}>
                    <td className="px-2 py-1 border border-slate-200 text-center">
                      <input type="checkbox" checked={on} readOnly />
                    </td>
                    <td className={"px-2 py-1 border border-slate-200 " + (on ? "line-through" : "")}>
                      {l.product_name}<div className="text-[10px] text-slate-400 no-underline">{l.product_code}</div>
                    </td>
                    <td className="px-2 py-1 border border-slate-200 text-right whitespace-nowrap">{Number(l.qty)} {l.unit_name}</td>
                    <td className="px-2 py-1 border border-slate-200 font-mono">{l.rack || "-"}</td>
                    <td className="px-2 py-1 border border-slate-200">
                      {took ? <span className="text-amber-700 font-semibold">Sudah diambil — wajib kembali ke rak</span> : <span className="text-slate-500">Masih di rak</span>}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          <div className="space-y-1.5">
            <div className="font-semibold text-slate-700">Alasan batal dari pelanggan <span className="text-rose-600">*</span></div>
            <div className="flex flex-wrap gap-1.5">
              {reasons.map((r) => (
                <button key={r} type="button" onClick={() => setReason(r)}
                  className={"h-6 px-2 rounded-full border " + (reason === r ? "bg-rose-600 text-white border-rose-600" : "border-slate-300 text-slate-600 hover:bg-slate-50")}>{r}</button>
              ))}
            </div>
            <input className="w-full h-7 px-2 border border-slate-300 rounded" placeholder="Tulis alasan / keterangan tambahan" value={reason} onChange={(e) => setReason(e.target.value)} />
          </div>
          {done.length > 0 && (
            <div className="text-slate-500">
              Sudah dibatalkan sebelumnya: {done.map((c: any) => `${c.product_name} (${Number(c.qty)} ${c.unit_name})`).join(", ")}
            </div>
          )}
        </>
      )}
      {data && confirmStep && (
        <div className="space-y-2">
          <div className="p-3 rounded-lg border-2 border-rose-300 bg-rose-50">
            <div className="font-bold text-rose-800 text-sm">{all ? `BATALKAN SELURUH INVOICE ${data.invoice_no}` : `Batalkan ${picked.length} item dari ${data.invoice_no}`}</div>
            <ul className="mt-1 list-disc pl-5 text-rose-800">
              {picked.map((l) => <li key={l.sale_item_id}>{l.product_name} — {Number(l.qty)} {l.unit_name}</li>)}
            </ul>
            <div className="mt-1 text-rose-700">Alasan: {reason}</div>
          </div>
          <ul className="list-disc pl-5 text-slate-600 space-y-0.5">
            <li>HP <b>picker / gudang</b> langsung menerima peringatan merah (bunyi + getar) dan wajib menekan MENGERTI.</li>
            <li>HP <b>checker</b> ikut diberi tahu bila nota sedang / menunggu dicek.</li>
            {anyPicked && <li>Barang yang sudah diambil wajib di-scan <b>Kembalikan ke Rak</b> oleh gudang; stok kembali otomatis.</li>}
            <li>{all ? "Invoice & SO berstatus DIBATALKAN, piutang dihapus." : "Total faktur & piutang dihitung ulang otomatis."}</li>
          </ul>
        </div>
      )}
      {err && <div className="p-2 rounded bg-rose-50 border border-rose-200 text-rose-700">{err}</div>}
    </FfModal>
  );
}

const normInv = (s: string) => s.replace(/\s+/g, "").toUpperCase();

/**
 * Scan barcode faktur fisik (wajib sebelum Kirim). Scanner USB mengetik nomor invoice + Enter.
 * onChange menerima daftar nomor invoice yang sudah cocok.
 */
export function FakturScanBox({ invoices, scanned, onChange }: { invoices: string[]; scanned: string[]; onChange: (list: string[]) => void }) {
  const [val, setVal] = useState("");
  const [msg, setMsg] = useState<{ ok: boolean; t: string } | null>(null);
  const done = invoices.filter((i) => scanned.includes(i));
  const submit = (raw = val) => {
    const code = normInv(raw);
    setVal("");
    if (!code) return;
    const hit = invoices.find((i) => normInv(i) === code);
    if (!hit) return setMsg({ ok: false, t: `${code} bukan faktur dalam paket ini` });
    if (scanned.includes(hit)) return setMsg({ ok: true, t: `${hit} sudah discan` });
    onChange([...scanned, hit]);
    setMsg({ ok: true, t: `✓ ${hit} cocok` });
  };
  const all = done.length === invoices.length;
  return (
    <div className={"p-2.5 rounded-lg border-2 space-y-1.5 " + (all ? "border-emerald-300 bg-emerald-50" : "border-amber-300 bg-amber-50")}>
      <div className="font-bold text-slate-800">
        Scan barcode faktur fisik ({done.length}/{invoices.length}) — wajib sebelum Kirim
      </div>
      <input autoFocus value={val}
        onChange={(e) => {
          // Nomor lengkap & cocok langsung diterima, tanpa Enter (sebagian scanner tidak mengirim Enter)
          const v = e.target.value;
          if (invoices.some((i) => normInv(i) === normInv(v))) submit(v);
          else setVal(v);
        }}
        onKeyDown={(e) => { if (e.key === "Enter") { e.preventDefault(); submit(); } }}
        placeholder="Arahkan scanner ke barcode di faktur..." className="w-full h-8 px-2 border border-slate-300 rounded font-mono bg-white" />
      <div className="flex flex-wrap gap-1.5">
        {invoices.map((i) => (
          <span key={i} className={"px-2 py-0.5 rounded border font-mono " + (scanned.includes(i) ? "bg-emerald-600 text-white border-emerald-600" : "bg-white text-slate-600 border-slate-300")}>
            {scanned.includes(i) ? "✓ " : ""}{i}
          </span>
        ))}
      </div>
      {msg && <div className={msg.ok ? "text-emerald-700" : "text-rose-700 font-semibold"}>{msg.t}</div>}
      {!all && <div className="text-amber-800">Faktur tidak ada / belum dicetak = tidak bisa dikirim. Minta checker mencetak, atau Admin cetak SALINAN bila hilang.</div>}
    </div>
  );
}
