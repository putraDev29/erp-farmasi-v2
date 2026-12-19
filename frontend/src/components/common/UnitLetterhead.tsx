"use client";

import React from "react";
import { resolveAssetUrl } from "@/lib/api";
import { useUnitProfile } from "@/lib/unitProfile";

// Logo PT Berkat Jaya Pharma SVG Vector
function LogoBerkatJayaPharma({ className = "w-12 h-12" }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg">
      <circle cx="50" cy="50" r="46" stroke="#16a34a" strokeWidth="3" fill="#f0fdf4" />
      <path d="M30 65C30 40 45 25 70 25C70 50 55 65 30 65Z" fill="#16a34a" />
      <path d="M42 75C60 75 75 60 75 42C75 55 62 68 45 70C40 70.5 35 73 42 75Z" fill="#dc2626" />
      <path d="M48 35H52V45H62V49H52V59H48V49H38V45H48V35Z" fill="white" />
    </svg>
  );
}

/** Kop surat sesuai unit usaha aktif (PBF / Apotek). Baris tanpa data tidak dicetak. */
export function UnitLetterhead({ branchId }: { branchId?: string | null }) {
  const u = useUnitProfile(branchId);
  const legal = [u.npwp && `NPWP: ${u.npwp}`, u.license].filter(Boolean).join("  |  ");
  return (
    <div className="flex items-center gap-3 pb-3 border-b-2 border-slate-900">
      {u.logoUrl ? (
        <img src={resolveAssetUrl(u.logoUrl)} alt="Logo" className="w-14 h-14 shrink-0 object-contain" />
      ) : u.isBJP ? (
        <LogoBerkatJayaPharma className="w-14 h-14 shrink-0" />
      ) : null}
      <div className="text-center flex-1">
        <h1 className="font-serif font-black text-base sm:text-lg tracking-wide text-slate-900 leading-tight uppercase">{u.name}</h1>
        {u.address && <p className="text-[10px] text-slate-800 font-medium leading-tight mt-0.5">{u.address}</p>}
        {u.phone && <p className="text-[9.5px] text-slate-700 leading-tight">Telp: {u.phone}</p>}
        {legal && <p className="text-[9.5px] text-slate-700 leading-tight">{legal}</p>}
        {u.email && <p className="text-[9.5px] text-slate-700 leading-tight">E-mail: {u.email}</p>}
      </div>
    </div>
  );
}
