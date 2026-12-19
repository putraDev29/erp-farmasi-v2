"use client";

import React from "react";
import { AlertTriangle } from "lucide-react";
import { useAuthStore } from "@/lib/auth-store";

type Row = [label: string, date?: string | null];

/** Izin yang habis / segera habis / belum diisi. Server menolak yang sudah habis; yang kosong hanya diperingatkan. */
function licenseIssues(rows: Row[]) {
  const now = new Date().toLocaleDateString("en-CA");
  const soon = new Date(Date.now() + 30 * 864e5).toLocaleDateString("en-CA");
  const expired: string[] = [];
  const warn: string[] = [];
  for (const [label, date] of rows) {
    const d = date?.slice(0, 10);
    if (!d) warn.push(`Masa berlaku ${label} belum diisi`);
    else if (d < now) expired.push(`${label} habis sejak ${d.split("-").reverse().join("-")}`);
    else if (d <= soon) warn.push(`${label} habis ${d.split("-").reverse().join("-")}`);
  }
  return { expired, warn };
}

const Banner: React.FC<{ rows: Row[]; blocked: string }> = ({ rows, blocked }) => {
  const { expired, warn } = licenseIssues(rows);
  if (!expired.length && !warn.length) return null;
  return (
    <div className={`mt-1 flex items-start gap-1 rounded border px-2 py-1 text-[10.5px] leading-snug ${expired.length ? "border-rose-200 bg-rose-50 text-rose-700" : "border-amber-200 bg-amber-50 text-amber-800"}`}>
      <AlertTriangle className="mt-px h-3 w-3 shrink-0" />
      <span>{[...expired, ...warn].join(" · ")}{expired.length ? `. ${blocked}` : ""}</span>
    </div>
  );
};

/** Izin sarana pelanggan (khusus unit PBF). */
export const CustomerLicenseNotice: React.FC<{ customer: any }> = ({ customer }) => {
  const isApotek = useAuthStore((s) => s.user?.company?.business_type === "APOTEK");
  if (isApotek || !customer?.is_pharmacy_facility) return null;
  return <Banner rows={[["SIA", customer.sia_expiry_date], ["SIPA Apoteker", customer.apj_sipa_expiry_date]]} blocked="Transaksi akan ditolak." />;
};

/** Izin supplier. Supplier bukan PBF hanya diperiksa pada tanggal yang diisi. */
export const SupplierLicenseNotice: React.FC<{ supplier: any }> = ({ supplier }) => {
  if (!supplier) return null;
  const rows: Row[] = [["Izin PBF", supplier.pbf_license_expiry_date], ["CDOB", supplier.cdob_license_expiry_date], ["SIPA Apoteker", supplier.apj_sipa_expiry_date]];
  return <Banner rows={supplier.is_pbf ? rows : rows.filter((r) => r[1])} blocked="Pesanan akan ditolak." />;
};
