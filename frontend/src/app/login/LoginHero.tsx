import React from "react";
import { Pill, Boxes, ShoppingCart, Calculator, Truck, ShieldCheck } from "lucide-react";

const FEATURES = [
  { icon: Boxes, title: "Persediaan & FEFO", text: "Batch dan tanggal kedaluwarsa terpantau" },
  { icon: ShoppingCart, title: "Penjualan & Kasir", text: "Resep, pesanan, dan piutang" },
  { icon: Truck, title: "Distribusi PBF", text: "Picking, cek nota, dan pengiriman" },
  { icon: Calculator, title: "Akuntansi", text: "Jurnal, hutang, dan laporan keuangan" },
];

/** Latar satu layar penuh: kisi data (ERP), molekul, kapsul, dan salib apotek. */
export function LoginBackground() {
  return (
    <svg aria-hidden className="absolute inset-0 pointer-events-none fixed inset-0 h-full w-full" viewBox="0 0 1440 900" preserveAspectRatio="xMidYMid slice" fill="none">
      <defs>
        <pattern id="grid" width="40" height="40" patternUnits="userSpaceOnUse">
          <path d="M40 0H0V40" stroke="white" strokeOpacity="0.07" />
        </pattern>
      </defs>
      <rect width="1440" height="900" fill="url(#grid)" />
      <g transform="translate(130 0)" stroke="white" strokeOpacity="0.22" strokeWidth="2">
        <path d="M560 90l60 35v70l-60 35-60-35v-70zM620 125l60-35 60 35v70l-60 35-60-35M620 195v70l60 35" />
        {[[560, 90], [620, 125], [620, 195], [560, 230], [500, 195], [500, 125], [680, 90], [740, 125], [680, 300]].map(([x, y]) => (
          <circle key={`${x}-${y}`} cx={x} cy={y} r="7" fill="#6ee7b7" fillOpacity="0.5" />
        ))}
      </g>
      <g transform="translate(170 110) rotate(-35 690 520)">
        <rect x="600" y="490" width="180" height="62" rx="31" fill="white" fillOpacity="0.1" />
        <path d="M690 490h59a31 31 0 010 62h-59z" fill="#6ee7b7" fillOpacity="0.28" />
      </g>
      <g transform="translate(0 -170) rotate(25 430 330)">
        <rect x="390" y="315" width="90" height="32" rx="16" fill="white" fillOpacity="0.09" />
        <path d="M435 315h29a16 16 0 010 32h-29z" fill="#fde68a" fillOpacity="0.25" />
      </g>
      <path d="M700 690h50v45h45v50h-45v45h-50v-45h-45v-50h45z" fill="white" fillOpacity="0.07" />
      <circle cx="90" cy="820" r="190" fill="white" fillOpacity="0.04" />
      <circle cx="90" cy="820" r="120" fill="white" fillOpacity="0.04" />
    </svg>
  );
}

/** Teks & fitur di sisi kiri (hanya layar lebar). */
export default function LoginHero() {
  return (
    <aside className="relative hidden lg:flex flex-1 flex-col justify-between p-12 text-white">

      <div className="relative flex items-center gap-3">
        <span className="flex h-11 w-11 items-center justify-center rounded-xl bg-white/15 ring-1 ring-white/25">
          <Pill className="h-6 w-6" />
        </span>
        <span className="text-lg font-bold tracking-wide">PT Berkat Jaya</span>
      </div>

      <div className="relative max-w-xl">
        <h2 className="text-4xl font-black leading-tight tracking-tight">
          Satu sistem untuk
          <br />
          <span className="text-emerald-300">apotek dan distribusi farmasi.</span>
        </h2>
        <p className="mt-4 text-sm leading-relaxed text-emerald-50/80">
          ERP farmasi terpadu: dari pembelian, gudang, dan kasir sampai pembukuan.
        </p>
        <ul className="mt-8 grid grid-cols-2 gap-3">
          {FEATURES.map(({ icon: Icon, title, text }) => (
            <li key={title} className="rounded-2xl bg-white/10 p-4 ring-1 ring-white/15 backdrop-blur-sm">
              <Icon className="h-5 w-5 text-emerald-300" />
              <p className="mt-2 text-sm font-semibold">{title}</p>
              <p className="mt-1 text-xs leading-snug text-emerald-50/70">{text}</p>
            </li>
          ))}
        </ul>
      </div>

      <p className="relative flex items-center gap-2 text-xs text-emerald-50/70">
        <ShieldCheck className="h-4 w-4" /> Login dilindungi aplikasi authenticator
      </p>
    </aside>
  );
}
