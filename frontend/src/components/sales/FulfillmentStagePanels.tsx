"use client";
import { deliveryTypeLabel, ProofModal } from "./DeliveryProof";

// Tahapan alur penjualan untuk nota yang melalui Picking & Pengecekan (PBF):
// Pesanan → Gudang/Picker → Checker → Pengiriman → Selesai.

import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { AlertCircle, ClipboardCheck, PackageSearch, Smartphone, Truck } from "lucide-react";
import { api, formatDate } from "@/lib/api";

export const FULFILLMENT_STAGES = [
  { step: 1, key: "order", label: "Pesanan" },
  { step: 2, key: "picker", label: "Gudang / Picker" },
  { step: 3, key: "checker", label: "Checker" },
  { step: 4, key: "shipping", label: "Pengiriman" },
  { step: 5, key: "done", label: "Selesai" },
];

export const FULFILLMENT_STATUS_LABEL: Record<string, string> = {
  MENUNGGU_PICKING: "Menunggu Picker",
  PICKING: "Sedang Picking",
  PERLU_REVISI: "Perlu Revisi Admin",
  MENUNGGU_CEK: "Menunggu Checker",
  CEK: "Sedang Dicek",
  MENUNGGU_CETAK: "Lulus Cek · Menunggu Cetak & Scan Faktur",
  SIAP_KIRIM: "Siap Kirim",
};

/** Tahap aktif nota alur picking. */
export function fulfillmentStep(sale: any): number {
  const st = (sale?.status || "").toUpperCase();
  if (st === "SELESAI" || sale?.received_date) return 5;
  switch (sale?.fulfillment_status) {
    case "SIAP_KIRIM":
      return 4;
    case "MENUNGGU_CEK":
    case "CEK":
    case "MENUNGGU_CETAK":
      return 3;
    default:
      return 2;
  }
}

interface Pick {
  id: string;
  batch_number: string;
  expired_date?: string;
  qty: number;
  user_name: string;
  created_at?: string;
}
interface Line {
  sale_item_id: string;
  product_code: string;
  product_name: string;
  unit_name: string;
  qty: number;
  picked_qty: number;
  checked_qty: number;
  picks: Pick[] | null;
  checks: Pick[] | null;
}
interface Detail {
  fulfillment_status: string;
  fulfillment_note: string;
  picker_name: string;
  checker_name: string;
  pick_started_at?: string;
  picked_at?: string;
  check_started_at?: string;
  checked_at?: string;
  lines: Line[];
}

export function useFulfillmentDetail(saleId: string | null | undefined, enabled: boolean) {
  return useQuery<Detail | null>({
    queryKey: ["fulfillment-detail", saleId],
    queryFn: async () => {
      const res = await api.get(`/fulfillment/${saleId}`);
      return res.data?.data || null;
    },
    enabled: enabled && !!saleId,
    // Progres scan di HP (tiap baris) tidak dikirim sebagai kabar → muat ulang berkala selama picking / cek berjalan
    refetchInterval: (q: any) => (q?.state?.data && q.state.data.fulfillment_status !== "SIAP_KIRIM" ? 10000 : false),
  });
}

const fmtQty = (n: number) => Number(n || 0).toLocaleString("id-ID", { maximumFractionDigits: 2 });
const fmtED = (d?: string) => (d ? new Date(d).toLocaleDateString("id-ID", { day: "2-digit", month: "short", year: "numeric" }) : "-");

function StageHeader({ icon, title, desc, done, active, doneText, activeText, tone }: {
  icon: React.ReactNode; title: string; desc: string; done: boolean; active: boolean;
  doneText: string; activeText: string; tone: string;
}) {
  return (
    <div className="flex items-center justify-between border-b border-slate-100 pb-2 gap-3">
      <div className="flex items-center gap-2.5">
        <div className={`w-7 h-7 rounded-lg flex items-center justify-center ${tone}`}>{icon}</div>
        <div>
          <h4 className="font-bold text-xs text-slate-900">{title}</h4>
          <p className="text-[10.5px] text-slate-500">{desc}</p>
        </div>
      </div>
      <span
        className={`shrink-0 px-2.5 py-0.5 rounded text-[10px] font-bold border ${
          done
            ? "bg-emerald-100 text-emerald-800 border-emerald-300"
            : active
            ? "bg-blue-100 text-blue-800 border-blue-300 animate-pulse"
            : "bg-slate-100 text-slate-500 border-slate-300"
        }`}
      >
        {done ? doneText : active ? activeText : "Belum Dimulai"}
      </span>
    </div>
  );
}

/** Tahap 2 (Picker) dan 3 (Checker): hasil scan per baris dari HP. */
export function FulfillmentScanPanel({ stage, detail, loading, currentStep }: {
  stage: "PICK" | "CHECK"; detail: Detail | null | undefined; loading: boolean; currentStep: number;
}) {
  const isPick = stage === "PICK";
  const myStep = isPick ? 2 : 3;
  const done = currentStep > myStep;
  const active = currentStep === myStep;
  const person = isPick ? detail?.picker_name : detail?.checker_name;
  const started = isPick ? detail?.pick_started_at : detail?.check_started_at;
  const finished = isPick ? detail?.picked_at : detail?.checked_at;
  const status = detail?.fulfillment_status || "";

  return (
    <div className={`p-4 rounded-xl border bg-white shadow-2xs space-y-3 ${isPick ? "border-indigo-300 ring-2 ring-indigo-50" : "border-violet-300 ring-2 ring-violet-50"}`}>
      <StageHeader
        icon={isPick ? <PackageSearch className="w-3.5 h-3.5" /> : <ClipboardCheck className="w-3.5 h-3.5" />}
        tone={isPick ? "bg-indigo-100 text-indigo-700" : "bg-violet-100 text-violet-700"}
        title={isPick ? "Tahap 2: Picking oleh Gudang / Picker" : "Tahap 3: Pengecekan oleh Checker"}
        desc={
          isPick
            ? "Picker mengambil obat di rak lalu scan barcode obat + barcode ED (batch) per baris di HP."
            : "Checker scan ulang barang hasil picking. Lulus cek → stok & jurnal dibukukan."
        }
        done={done}
        active={active}
        doneText={isPick ? "✓ Picking Selesai" : "✓ Lulus Pengecekan"}
        activeText={FULFILLMENT_STATUS_LABEL[status] || "Sedang Berlangsung"}
      />

      <div className="p-2.5 bg-sky-50 border border-sky-200 rounded-lg flex items-center gap-2 text-sky-900 text-[11px]">
        <Smartphone className="w-4 h-4 text-sky-600 shrink-0" />
        <span>
          Tahap ini dikerjakan di aplikasi HP ({isPick ? "akun Gudang" : "akun Checker"}). Halaman ini hanya menampilkan hasilnya.
          Pantau semua nota di menu <strong>Penjualan → Picking &amp; Cek Nota</strong>.
        </span>
      </div>

      {active && status === "PERLU_REVISI" && detail?.fulfillment_note && (
        <div className="p-2.5 bg-amber-50 border border-amber-300 rounded-lg flex items-center gap-2 text-amber-900 text-[11px]">
          <AlertCircle className="w-4 h-4 text-amber-600 shrink-0" />
          <span><strong>Perlu revisi Admin:</strong> {detail.fulfillment_note}</span>
        </div>
      )}

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-2 text-[10.5px] bg-slate-50 p-3 rounded-lg border border-slate-200">
        <div>
          <span className="text-slate-500 block">{isPick ? "Picker" : "Checker"}:</span>
          <strong className="text-slate-900">{person || "Belum diambil"}</strong>
        </div>
        <div>
          <span className="text-slate-500 block">Mulai:</span>
          <strong className="text-slate-900">{started ? formatDate(started) : "-"}</strong>
        </div>
        <div>
          <span className="text-slate-500 block">Selesai:</span>
          <strong className="text-slate-900">{finished ? formatDate(finished) : "-"}</strong>
        </div>
      </div>

      <div className="bg-white rounded-lg border border-slate-300 overflow-hidden">
        <table className="w-full text-[11px] text-left border-collapse">
          <thead className="bg-slate-50 text-slate-700 font-semibold border-b border-slate-200 text-[10.5px]">
            <tr>
              <th className="py-1.5 px-2 text-center w-8">No</th>
              <th className="py-1.5 px-2.5">Obat</th>
              <th className="py-1.5 px-2 text-right w-20">Qty Nota</th>
              <th className="py-1.5 px-2 text-right w-24">{isPick ? "Di-pick" : "Dicek"}</th>
              <th className="py-1.5 px-2.5">Batch / ED hasil scan</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {loading ? (
              <tr><td colSpan={5} className="py-6 text-center text-slate-400">Memuat hasil scan...</td></tr>
            ) : (
              (detail?.lines || []).map((ln, i) => {
                const target = isPick ? ln.qty : ln.picked_qty;
                const got = isPick ? ln.picked_qty : ln.checked_qty;
                const rows = (isPick ? ln.picks : ln.checks) || [];
                const complete = target > 0 && got >= target - 0.0001;
                return (
                  <tr key={ln.sale_item_id} className="align-top">
                    <td className="py-1.5 px-2 text-center text-slate-500">{i + 1}</td>
                    <td className="py-1.5 px-2.5">
                      <div className="font-medium text-slate-900">{ln.product_name}</div>
                      <div className="font-mono text-[10px] text-slate-500">{ln.product_code}</div>
                    </td>
                    <td className="py-1.5 px-2 text-right font-mono">{fmtQty(ln.qty)} {ln.unit_name}</td>
                    <td className={`py-1.5 px-2 text-right font-mono font-bold ${complete ? "text-emerald-700" : got > 0 ? "text-amber-700" : "text-slate-400"}`}>
                      {fmtQty(got)}{complete && " ✓"}
                    </td>
                    <td className="py-1.5 px-2.5">
                      {rows.length === 0 ? (
                        <span className="text-slate-400">Belum di-scan</span>
                      ) : (
                        <div className="space-y-0.5">
                          {rows.map((p) => (
                            <div key={p.id} className="font-mono text-[10.5px] text-slate-700">
                              {p.batch_number} · ED {fmtED(p.expired_date)} · {fmtQty(p.qty)}
                            </div>
                          ))}
                        </div>
                      )}
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}

/** Tahap 4: informasi pengiriman. Kirim & upload foto bukti dilakukan di menu Pengiriman. */
export function FulfillmentShippingPanel({ sale, currentStep }: { sale: any; currentStep: number }) {
  const [showProof, setShowProof] = useState(false);
  const st = (sale?.status || "").toUpperCase();
  const received = st === "SELESAI" || !!sale?.received_date;
  const shipped = received || st === "DIKIRIM";
  const ready = currentStep >= 4;
  const info: [string, React.ReactNode][] = [
    ["Cara kirim", deliveryTypeLabel(sale?.delivery_type)],
    ["Dibawa oleh", sale?.delivery_courier || "-"],
    ["Surat jalan", sale?.delivery_order_no || "-"],
    ["Dikirim", sale?.warehouse_shipped_at ? formatDate(sale.warehouse_shipped_at) : "-"],
    ["Diterima", received ? `${sale?.received_by || "-"}${sale?.received_date ? " · " + formatDate(sale.received_date) : ""}` : "Menunggu konfirmasi diterima"],
  ];
  return (
    <div className="p-4 rounded-xl border border-teal-300 ring-2 ring-teal-50 bg-white shadow-2xs space-y-3">
      <StageHeader
        icon={<Truck className="w-3.5 h-3.5" />}
        tone="bg-teal-100 text-teal-700"
        title="Tahap 4: Pengiriman"
        desc="Kirim dari menu Pengiriman. Nota Selesai setelah dikonfirmasi diterima."
        done={received}
        active={ready && !received}
        doneText="✓ Selesai"
        activeText={shipped ? "Dalam Pengiriman" : "Siap Kirim"}
      />
      {!ready && (
        <div className="p-2.5 bg-slate-50 border border-slate-200 rounded-lg flex items-center gap-2 text-slate-600 text-[11px]">
          <AlertCircle className="w-4 h-4 text-slate-500 shrink-0" />
          <span>Nota baru bisa dikirim setelah lulus pengecekan Checker.</span>
        </div>
      )}
      {shipped && (
        <div className="grid grid-cols-2 sm:grid-cols-3 gap-2 text-[11px] bg-slate-50 p-3 rounded-lg border border-slate-200">
          {info.map(([k, v]) => (
            <div key={k}><span className="text-slate-500 block">{k}</span><strong className="text-slate-900">{v}</strong></div>
          ))}
        </div>
      )}
      <div className="flex justify-end gap-2 text-[11px]">
        {sale?.received_proof_url && (
          <button type="button" onClick={() => setShowProof(true)} className="px-4 py-2 font-bold rounded-lg border border-slate-300 text-slate-700 hover:bg-slate-50">Lihat Bukti</button>
        )}
        {ready && !received && (
          <Link href="/sales/shipping" className="px-4 py-2 font-bold rounded-lg bg-indigo-600 hover:bg-indigo-700 text-white flex items-center gap-2">
            <Truck className="w-4 h-4" /> Buka Menu Pengiriman
          </Link>
        )}
      </div>
      {showProof && <ProofModal title={`Bukti ${sale.invoice_no}`} urls={sale.received_proof_url} onClose={() => setShowProof(false)} />}
    </div>
  );
}
