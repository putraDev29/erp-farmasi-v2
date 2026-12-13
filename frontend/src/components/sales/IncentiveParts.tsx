"use client";

// Bagian bersama halaman Insentif Sales: label jenis baris, modal rincian, cetak slip.

import React from "react";
import { useQuery } from "@tanstack/react-query";
import { X, Printer } from "lucide-react";
import { api } from "@/lib/api";
import { withBusy } from "@/lib/busy";
import { levelOf, periodLabel, rupiah } from "./incentiveShared";

export const KIND_LABEL: Record<string, { label: string; cls: string }> = {
  PENJUALAN: { label: "Penjualan sendiri", cls: "text-emerald-700" },
  OVERRIDE: { label: "Insentif tim", cls: "text-sky-700" },
  RETUR: { label: "Retur", cls: "text-rose-600" },
  OUTLET: { label: "Bonus outlet baru", cls: "text-violet-700" },
  POTONGAN: { label: "Ganti faktur belum lunas", cls: "text-rose-700" },
  PENGEMBALIAN: { label: "Penggantian dikembalikan", cls: "text-emerald-700" },
  SALDO: { label: "Saldo minus periode lalu", cls: "text-rose-700" },
};

/** Asal insentif seseorang, dipakai di rincian, slip, dan dashboard supaya namanya sama. */
export const payoutParts = (p: any): [string, number][] =>
  ([
    ["Insentif penjualan sendiri", p?.sales_amount], ["Insentif tim", p?.override_amount], ["Bonus omzet", p?.bonus_amount], ["Bonus outlet baru", p?.outlet_amount],
    ["Retur", p?.return_amount], ["Ganti faktur belum lunas", p?.overdue_amount], ["Penggantian dikembalikan", p?.refund_amount], ["Saldo minus periode lalu", p?.carry_amount],
  ] as [string, any][]).map(([k, v]) => [k, Number(v) || 0] as [string, number]).filter(([, v]) => v !== 0);

const pctSum = (a: any, b: any) => (Number(b) ? `${Number(a)}% + ${Number(b)}%` : `${Number(a) || 0}%`);

const fmtDate = (d: string) => (d ? new Date(d).toLocaleDateString("id-ID", { day: "2-digit", month: "short", year: "numeric" }) : "-");

export function LinesTable({ lines }: { lines: any[] }) {
  if (!lines?.length) return <div className="py-6 text-center text-slate-400 text-xs">Belum ada rincian</div>;
  return (
    <table className="w-full text-[11px] border-collapse">
      <thead className="bg-slate-100 text-slate-600 sticky top-0">
        <tr>
          <th className="py-1.5 px-2 text-left">Tanggal</th>
          <th className="py-1.5 px-2 text-left">Jenis</th>
          <th className="py-1.5 px-2 text-left">Dokumen</th>
          <th className="py-1.5 px-2 text-left">Pelanggan</th>
          <th className="py-1.5 px-2 text-left">Penjual</th>
          <th className="py-1.5 px-2 text-right">Omzet lunas</th>
          <th className="py-1.5 px-2 text-right">Tarif</th>
          <th className="py-1.5 px-2 text-right">Insentif</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-slate-100">
        {lines.map((l: any, i: number) => {
          const k = KIND_LABEL[l.kind] || { label: l.kind, cls: "" };
          return (
            <tr key={l.id || i} className="hover:bg-slate-50">
              <td className="py-1 px-2 whitespace-nowrap">{fmtDate(l.date)}</td>
              <td className={`py-1 px-2 whitespace-nowrap font-semibold ${k.cls}`}>
                {k.label}
                {l.kind === "OVERRIDE" && <span className="ml-1 text-[9px] text-slate-500">({levelOf(l.level).label})</span>}
              </td>
              <td className="py-1 px-2 font-mono whitespace-nowrap" title={l.note}>{l.ref_no}{l.note && <div className="text-[9px] text-slate-500 font-sans">{l.note}</div>}</td>
              <td className="py-1 px-2">{l.customer || "-"}</td>
              <td className="py-1 px-2 whitespace-nowrap">{l.source_name || "-"}</td>
              <td className="py-1 px-2 text-right font-mono">{l.base ? rupiah(l.base) : "-"}</td>
              <td className="py-1 px-2 text-right font-mono">{l.base ? pctSum(l.rate, l.bonus_rate) : "-"}</td>
              <td className={`py-1 px-2 text-right font-mono font-semibold ${l.amount < 0 ? "text-rose-600" : ""}`}>{rupiah(l.amount)}</td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

export function PayoutSummary({ p }: { p: any }) {
  if (!p) return null;
  const items = payoutParts(p);
  const lead = p.level !== "SALES";
  return (
    <div className="grid grid-cols-2 md:grid-cols-4 gap-2 text-[11px]">
      <div className="bg-slate-50 border border-slate-200 rounded p-2">
        <div className="text-slate-500">Omzet lunas {lead ? "tim" : "sendiri"}</div>
        <div className="font-bold font-mono">{rupiah(lead ? p.team_base : p.personal_base)}</div>
        <div className="text-slate-500">{Number(lead ? p.team_target : p.target) > 0 ? `Target ${rupiah(lead ? p.team_target : p.target)} • ${Number(lead ? p.team_pct : p.achievement_pct)}%` : "Target belum diisi"}</div>
      </div>
      <div className="bg-slate-50 border border-slate-200 rounded p-2">
        <div className="text-slate-500">Insentif + bonus omzet</div>
        <div className="font-bold">{lead ? pctSum(p.team_rate, p.team_bonus_rate) : pctSum(p.sales_rate, p.sales_bonus_rate)}</div>
        <div className="text-slate-500">Outlet baru {lead ? `tim ${Number(p.team_outlet_count) || 0}` : `${Number(p.outlet_count) || 0} dari ${Number(p.outlet_target) || 0}`}</div>
        {lead && Number(p.personal_base) !== 0 && <div className="text-slate-500">Jual sendiri {rupiah(p.personal_base)} × {pctSum(p.sales_rate, p.sales_bonus_rate)}</div>}
      </div>
      <div className="bg-slate-50 border border-slate-200 rounded p-2 space-y-0.5">
        {items.length === 0 ? <div className="text-slate-400">-</div> : items.map(([k, v]) => (
          <div key={k as string} className="flex justify-between gap-2"><span className="text-slate-500">{k}</span><span className={`font-mono ${Number(v) < 0 ? "text-rose-600" : ""}`}>{rupiah(Number(v))}</span></div>
        ))}
      </div>
      <div className={`border rounded p-2 ${p.total_amount < 0 ? "bg-rose-50 border-rose-200" : "bg-emerald-50 border-emerald-200"}`}>
        <div className="text-slate-500">Total insentif</div>
        <div className={`text-base font-bold font-mono ${p.total_amount < 0 ? "text-rose-700" : "text-emerald-700"}`}>{rupiah(p.total_amount)}</div>
        {p.total_amount < 0 && <div className="text-[10px] text-rose-600">Minus: tidak dibayar, dibawa ke periode berikutnya</div>}
        {p.payment_no && <div className="text-[10px] text-emerald-700">Dibayar: {p.payment_no}</div>}
      </div>
    </div>
  );
}

/** Modal rincian insentif satu sales untuk satu periode (perkiraan / tersimpan). */
export function IncentiveLinesModal({ period, rep, onClose }: { period: string; rep: { id: string; name: string }; onClose: () => void }) {
  const { data, isLoading } = useQuery({
    queryKey: ["incentive-lines", period, rep.id],
    queryFn: async () => (await api.get(`/sales-incentive/lines?period=${period}&rep_id=${rep.id}`)).data?.data,
  });
  return (
    <div className="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4" onClick={onClose}>
      <div className="bg-white rounded-xl shadow-2xl w-full max-w-5xl max-h-[90vh] flex flex-col" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center gap-2 px-4 py-3 border-b border-slate-200">
          <div>
            <div className="font-bold text-slate-800 text-sm">Rincian Insentif {rep.name}</div>
            <div className="text-[11px] text-slate-500">{periodLabel(period)} • {data?.status === "PERKIRAAN" ? "Perkiraan berjalan (belum dihitung resmi)" : data?.status}</div>
          </div>
          <button onClick={onClose} className="ml-auto p-1 rounded hover:bg-slate-100"><X className="w-4 h-4" /></button>
        </div>
        <div className="p-3 space-y-3 overflow-auto">
          {isLoading ? <div className="text-xs text-slate-400">Memuat...</div> : (
            <>
              <PayoutSummary p={data?.payout} />
              <LinesTable lines={data?.lines || []} />
            </>
          )}
        </div>
      </div>
    </div>
  );
}

const esc = (s: any) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]!));
const rp = (n: any) => rupiah(Number(n) || 0);

/** Cetak slip insentif (data dari /sales-incentive/periods/:id/slip/:rep atau /me/slips/:id). */
export async function printIncentiveSlip(url: string) {
  return withBusy("Menyiapkan cetakan...", async () => {
  const w = window.open("", "_blank", "width=900,height=700");
  if (!w) return alert("Popup diblokir browser. Izinkan popup untuk mencetak.");
  w.document.write("<p style='font-family:sans-serif'>Menyiapkan slip...</p>");
  try {
    const d = (await api.get(url)).data?.data || {};
    const p = d.payout || {};
    const rows = (d.lines || []).map((l: any) => `<tr>
      <td>${esc(new Date(l.date).toLocaleDateString("id-ID"))}</td><td>${esc((KIND_LABEL[l.kind] || { label: l.kind }).label)}</td>
      <td>${esc(l.ref_no)}${l.note ? `<div class="n">${esc(l.note)}</div>` : ""}</td><td>${esc(l.customer || "-")}</td><td>${esc(l.source_name || "-")}</td>
      <td class="r">${l.base ? rp(l.base) : "-"}</td><td class="r">${l.base ? pctSum(l.rate, l.bonus_rate) : "-"}</td><td class="r">${rp(l.amount)}</td></tr>`).join("");
    const lead = p.level && p.level !== "SALES";
    const target = Number(lead ? p.team_target : p.target) || 0;
    const sum = payoutParts(p).map(([k, v]) => `<tr><td>${k}</td><td class="r">${rp(v)}</td></tr>`).join("");
    const css = `body{font-family:Arial,sans-serif;font-size:12px;margin:18px;color:#111}h2{margin:0}
      .hd{display:flex;justify-content:space-between;border-bottom:2px solid #111;padding-bottom:8px;margin-bottom:10px}
      table{width:100%;border-collapse:collapse}th,td{border:1px solid #555;padding:4px 6px;text-align:left;vertical-align:top}.r{text-align:right}
      .n{font-size:10px;color:#555}.info td{border:none;padding:2px 6px}.tot{font-size:15px;font-weight:bold}
      .sg{display:flex;justify-content:space-around;margin-top:46px;text-align:center}@media print{body{margin:0}}`;
    w.document.open();
    w.document.write(`<!DOCTYPE html><html><head><title>Slip Insentif ${esc(p.name)} ${esc(d.period?.period)}</title><style>${css}</style></head><body>
      <div class="hd"><div><h2>${esc(d.company?.name)}</h2><div>${esc(d.company?.address || "")}</div></div>
      <div style="text-align:right"><h2>SLIP INSENTIF SALES</h2><div>Periode ${esc(periodLabel(d.period?.period))}</div><div>Status: ${esc(d.period?.status)}</div></div></div>
      <table class="info"><tr><td>Nama</td><td><b>${esc(p.name)}</b> (${esc(p.code)})</td><td>Level</td><td>${esc(levelOf(p.level).label)}</td></tr>
      <tr><td>Wilayah</td><td>${esc(p.territory_name || "-")}</td><td>Atasan</td><td>${esc(p.parent_name || "-")}</td></tr>
      <tr><td>Target ${lead ? "tim" : ""}</td><td>${target > 0 ? rp(target) : "-"}</td><td>Omzet lunas ${lead ? "tim" : ""}</td><td>${rp(lead ? p.team_base : p.personal_base)} ${target > 0 ? `(${Number(lead ? p.team_pct : p.achievement_pct)}%)` : ""}</td></tr>
      <tr><td>Insentif + bonus</td><td>${lead ? pctSum(p.team_rate, p.team_bonus_rate) : pctSum(p.sales_rate, p.sales_bonus_rate)}</td><td>Outlet baru</td><td>${Number(lead ? p.team_outlet_count : p.outlet_count) || 0}</td></tr></table>
      <h3>Rincian</h3><table><thead><tr><th>Tanggal</th><th>Jenis</th><th>Dokumen</th><th>Pelanggan</th><th>Penjual</th><th class="r">Omzet lunas</th><th class="r">Tarif</th><th class="r">Insentif</th></tr></thead><tbody>${rows || `<tr><td colspan="8">-</td></tr>`}</tbody></table>
      <h3>Ringkasan</h3><table style="width:50%">${sum}<tr><td class="tot">TOTAL</td><td class="r tot">${rp(p.total_amount)}</td></tr></table>
      ${p.total_amount < 0 ? `<p><i>Total minus tidak dibayar dan dibawa ke periode berikutnya.</i></p>` : ""}
      ${p.payment_no ? `<p>Dibayar dengan bukti ${esc(p.payment_no)}</p>` : ""}
      <p class="n">Omzet lunas = faktur yang lunas di bulan ini, nilai barang tanpa PPN & ongkos kirim, dikurangi retur.</p>
      <div class="sg"><div>Dibuat oleh<br><br><br>(________________)</div><div>Disetujui<br><br><br>(________________)</div><div>Diterima<br><br><br>(${esc(p.name)})</div></div>
      <script>window.onload=function(){window.print()}</script></body></html>`);
    w.document.close();
  } catch (e: any) {
    w.document.body.innerHTML = "<p style='font-family:sans-serif;color:#b91c1c'>" + esc(e?.response?.data?.message || e?.message) + "</p>";
  }
});
}
