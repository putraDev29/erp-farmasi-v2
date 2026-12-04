"use client";

import React, { useEffect, useMemo } from "react";
import Link from "next/link";
import { createPortal } from "react-dom";
import { useQuery } from "@tanstack/react-query";
import { Building2, X } from "lucide-react";
import { api, formatCurrency, formatDate, formatDateOnly } from "@/lib/api";

/**
 * Modal detail supplier: data master (kontak, alamat, NPWP, izin PBF/CDOB, rekening)
 * + ringkasan transaksi pembelian & hutang, serta daftar faktur terakhir.
 */
export function SupplierDetailModal({ supplier, onClose }: { supplier: any | null; onClose: () => void }) {
  const isOpen = !!supplier;

  useEffect(() => {
    if (!isOpen) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [isOpen, onClose]);

  const { data: purchases = [], isLoading } = useQuery({
    queryKey: ["supplier-detail-purchases", supplier?.id],
    enabled: isOpen && !!supplier?.id,
    queryFn: async () => (await api.get(`/purchases?supplier_id=${supplier.id}&sort_by=date&sort_dir=desc`)).data?.data || [],
  });

  const stats = useMemo(() => {
    const list: any[] = purchases;
    return {
      count: list.length,
      total: list.reduce((s, p) => s + (Number(p.total_amount) || 0), 0),
      tax: list.reduce((s, p) => s + (Number(p.tax_amount) || 0), 0),
      debt: list.reduce((s, p) => s + Math.max(0, Number(p.remaining_amount) || 0), 0),
      unpaid: list.filter((p) => (Number(p.remaining_amount) || 0) > 0.01).length,
      withTax: list.filter((p) => (p.tax_invoice_no || "").trim() !== "").length,
    };
  }, [purchases]);

  if (!isOpen || typeof document === "undefined") return null;

  const s = supplier;
  const recent: any[] = (purchases as any[]).slice(0, 10);

  return createPortal(
    <div className="fixed inset-0 z-[80] flex items-center justify-center bg-black/50 p-3" onMouseDown={onClose}>
      <div
        onMouseDown={(e) => e.stopPropagation()}
        className="w-[860px] max-w-full max-h-[90vh] flex flex-col bg-white rounded-lg shadow-2xl border-2 border-slate-500 ring-4 ring-slate-900/10 overflow-hidden text-xs text-slate-800"
      >
        {/* Header */}
        <div className="shrink-0 flex items-center justify-between px-4 py-2 bg-slate-800 text-white">
          <div className="flex items-center gap-2 min-w-0">
            <Building2 className="w-4 h-4 shrink-0" />
            <div className="min-w-0">
              <div className="font-bold text-sm truncate">{s.name}</div>
              <div className="text-[10.5px] text-slate-300 font-mono">
                {s.code}
                {s.is_pbf ? ` • ${s.pbf_type || "PBF"}` : ""}
                {s.is_active === false ? " • NONAKTIF" : ""}
              </div>
            </div>
          </div>
          <button type="button" onClick={onClose} className="p-1 rounded hover:bg-white/20" title="Tutup">
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="flex-1 min-h-0 overflow-auto p-4 space-y-4">
          {/* Ringkasan */}
          <div className="grid grid-cols-2 md:grid-cols-5 gap-2">
            <Stat label="Jumlah Faktur" value={isLoading ? "..." : String(stats.count)} />
            <Stat label="Total Pembelian" value={isLoading ? "..." : formatCurrency(stats.total)} />
            <Stat label="Total PPN" value={isLoading ? "..." : formatCurrency(stats.tax)} />
            <Stat
              label={`Sisa Hutang (${stats.unpaid} faktur)`}
              value={isLoading ? "..." : formatCurrency(stats.debt)}
              tone={stats.debt > 0.01 ? "rose" : "emerald"}
            />
            <Stat label="Ber-Faktur Pajak" value={isLoading ? "..." : `${stats.withTax} / ${stats.count}`} />
          </div>

          {/* Data master */}
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            <Section title="Kontak & Alamat">
              <Row label="Contact Person" value={s.contact_person} />
              <Row label="Telepon" value={s.phone} />
              <Row label="Email" value={s.email} />
              <Row label="Alamat" value={s.address} />
              <Row label="Kota / Provinsi" value={[s.city, s.province].filter(Boolean).join(", ")} />
              <Row label="NPWP" value={s.npwp} mono />
              <Row label="Termin (TOP)" value={s.term_of_payment_days ? `${s.term_of_payment_days} hari` : "-"} />
            </Section>
            <Section title="Legalitas & Rekening">
              <Row label="Jenis" value={s.is_pbf ? s.pbf_type || "PBF" : "Non-PBF"} />
              <Row
                label="Izin PBF"
                value={s.pbf_license_no ? `${s.pbf_license_no}${s.pbf_license_expiry_date ? ` (s.d. ${formatDateOnly(s.pbf_license_expiry_date)})` : ""}` : "-"}
              />
              <Row
                label="Sertifikat CDOB"
                value={s.cdob_license_no ? `${s.cdob_license_no}${s.cdob_license_expiry_date ? ` (s.d. ${formatDateOnly(s.cdob_license_expiry_date)})` : ""}` : "-"}
              />
              <Row
                label="APJ / SIPA"
                value={s.apj_name ? `${s.apj_name}${s.apj_sipa_no ? ` • ${s.apj_sipa_no}` : ""}` : "-"}
              />
              <Row label="Bank" value={s.bank_name} />
              <Row label="No. Rekening" value={s.bank_account} mono />
              <Row label="Atas Nama" value={s.bank_holder} />
            </Section>
          </div>

          {s.notes && (
            <div className="p-2 rounded border border-amber-200 bg-amber-50 text-amber-900">
              <b>Catatan:</b> {s.notes}
            </div>
          )}

          {/* Faktur terakhir */}
          <div className="border border-slate-300 rounded overflow-hidden">
            <div className="px-3 py-1.5 bg-slate-100 border-b border-slate-300 font-bold text-[11px]">
              Transaksi Pembelian Terakhir {stats.count > 10 ? `(10 dari ${stats.count})` : ""}
            </div>
            <table className="w-full text-[11px] text-left border-collapse whitespace-nowrap">
              <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-200 text-[10.5px]">
                <tr>
                  <th className="py-1 px-2 border-r border-slate-200">No Transaksi</th>
                  <th className="py-1 px-2 border-r border-slate-200">Tanggal</th>
                  <th className="py-1 px-2 border-r border-slate-200">No. Faktur Pajak</th>
                  <th className="py-1 px-2 border-r border-slate-200 text-right">Total</th>
                  <th className="py-1 px-2 text-right">Sisa Hutang</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {isLoading ? (
                  <tr>
                    <td colSpan={5} className="py-4 text-center text-slate-400">Memuat transaksi...</td>
                  </tr>
                ) : recent.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="py-4 text-center text-slate-400">Belum ada transaksi pembelian.</td>
                  </tr>
                ) : (
                  recent.map((p) => {
                    const rem = Number(p.remaining_amount) || 0;
                    return (
                      <tr key={p.id} className="hover:bg-sky-50/40">
                        <td className="py-0.5 px-2 border-r border-slate-100 font-mono font-semibold">
                          <Link href={`/purchasing/invoices/${p.id}`} className="text-sky-700 hover:underline">
                            {p.invoice_no}
                          </Link>
                        </td>
                        <td className="py-0.5 px-2 border-r border-slate-100">{formatDate(p.date)}</td>
                        <td className="py-0.5 px-2 border-r border-slate-100 font-mono">{p.tax_invoice_no || "-"}</td>
                        <td className="py-0.5 px-2 border-r border-slate-100 text-right font-mono">{formatCurrency(p.total_amount)}</td>
                        <td className={`py-0.5 px-2 text-right font-mono font-semibold ${rem > 0.01 ? "text-rose-600" : "text-emerald-700"}`}>
                          {rem > 0.01 ? formatCurrency(rem) : "Lunas"}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        </div>

        <div className="shrink-0 flex justify-end px-4 py-2 bg-[#f8fafc] border-t border-slate-300">
          <button
            type="button"
            onClick={onClose}
            className="h-7 px-3 border border-slate-300 rounded text-[11px] font-semibold text-slate-600 bg-white hover:bg-slate-100"
          >
            Tutup
          </button>
        </div>
      </div>
    </div>,
    document.body
  );
}

function Stat({ label, value, tone }: { label: string; value: string; tone?: "rose" | "emerald" }) {
  const color = tone === "rose" ? "text-rose-600" : tone === "emerald" ? "text-emerald-700" : "text-slate-900";
  return (
    <div className="p-2 rounded border border-slate-200 bg-slate-50">
      <div className="text-[9.5px] uppercase tracking-wide text-slate-500 font-semibold">{label}</div>
      <div className={`font-mono font-bold text-[12px] ${color}`}>{value}</div>
    </div>
  );
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="border border-slate-300 rounded overflow-hidden">
      <div className="px-3 py-1.5 bg-slate-100 border-b border-slate-300 font-bold text-[11px]">{title}</div>
      <div className="p-2 space-y-1">{children}</div>
    </div>
  );
}

function Row({ label, value, mono }: { label: string; value?: string; mono?: boolean }) {
  return (
    <div className="flex gap-2">
      <span className="w-28 shrink-0 text-slate-500">{label}</span>
      <span className={`font-semibold text-slate-900 break-words min-w-0 ${mono ? "font-mono" : ""}`}>: {value || "-"}</span>
    </div>
  );
}
