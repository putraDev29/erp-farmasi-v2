"use client";

import { useUnchanged } from "@/lib/useUnchanged";
import React, { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, History, KeyRound, Lock, MessageCircle, Plus, QrCode, Settings2, Trash2 } from "lucide-react";
import { api, formatCurrency } from "@/lib/api";
import { useAccess } from "@/lib/access";
import { WaStatusBadge, waTime } from "@/components/common/SendWhatsAppModal";

type Tab = "approvals" | "link" | "settings" | "messages";

const AP_STATUS: Record<string, { label: string; cls: string }> = {
  MENUNGGU: { label: "Menunggu", cls: "bg-amber-100 text-amber-800" },
  DIPROSES: { label: "Diproses", cls: "bg-sky-100 text-sky-700" },
  DISETUJUI: { label: "Disetujui", cls: "bg-emerald-100 text-emerald-800" },
  DITOLAK: { label: "Ditolak", cls: "bg-rose-100 text-rose-700" },
  HANGUS: { label: "Hangus", cls: "bg-slate-200 text-slate-600" },
  DIGANTI: { label: "Diganti kode baru", cls: "bg-slate-200 text-slate-600" },
};
const SCOPES: [string, string, string][] = [
  ["sales", "Faktur penjualan", "Ubah, hapus, dan batal item"],
  ["purchases", "Faktur pembelian & pesanan yang sudah dikirim ke supplier", "Ubah, hapus, dan batal sisa"],
  ["returns", "Retur penjualan & pembelian", "Hapus"],
  ["payments", "Pembayaran piutang, hutang, insentif, dan aset tetap", "Hapus (termasuk Kas Masuk/Keluar dan Deposit), batal BG/Cek, dan batal penyusutan"],
  ["orders", "Pesanan yang belum diproses", "Ubah dan hapus. Biasanya tidak perlu"],
  ["stock", "Dokumen stok", "Hapus Barang Masuk/Keluar, Transfer, Stok Awal, dan batal Opname. Mati bawaan"],
];
const KIND: Record<string, string> = { FAKTUR_JUAL: "Faktur penjualan", FAKTUR_BELI: "Faktur pembelian", SP: "Surat Pesanan" };

const th = "py-2 px-3 text-left font-semibold whitespace-nowrap";
const td = "py-2 px-3 align-top";
const primary = "h-9 px-4 rounded-lg text-xs font-semibold bg-emerald-600 hover:bg-emerald-700 text-white disabled:opacity-50";
const plain = "h-9 px-4 rounded-lg text-xs font-semibold border border-slate-300 bg-white hover:bg-slate-50 disabled:opacity-50";
const get = (url: string) => async () => (await api.get(url)).data.data;

export default function ApprovalWhatsAppPage() {
  const { isSuper } = useAccess();
  const qc = useQueryClient();
  const [tab, setTab] = useState<Tab>("approvals");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const approvals = useQuery({ queryKey: ["approvals"], enabled: isSuper && tab === "approvals", queryFn: get("/approvals"), refetchInterval: 15000 });
  const status = useQuery({
    queryKey: ["wa-status"], enabled: isSuper, queryFn: get("/whatsapp/status"),
    refetchInterval: (q) => (["SCAN_QR", "MENYAMBUNG"].includes((q.state.data as any)?.state) ? 2000 : 15000),
  });
  const settings = useQuery({ queryKey: ["wa-settings"], enabled: isSuper, queryFn: get("/whatsapp/settings") });
  const messages = useQuery({ queryKey: ["wa-messages"], enabled: isSuper && tab === "messages", queryFn: get("/whatsapp/messages"), refetchInterval: 10000 });

  const act = async (fn: () => Promise<any>, keys: string[]) => {
    setMsg(null);
    try {
      const r = await fn();
      setMsg({ ok: true, text: r.data.message });
    } catch (e: any) {
      setMsg({ ok: false, text: e?.response?.data?.message || "Gagal" });
    }
    keys.forEach((k) => qc.invalidateQueries({ queryKey: [k] }));
  };

  if (!isSuper) {
    return (
      <div className="max-w-lg mx-auto mt-10 p-5 rounded-xl border border-amber-200 bg-amber-50 text-sm text-amber-800 flex gap-2">
        <Lock className="w-5 h-5 shrink-0" /> Menu ini hanya untuk Owner / SuperAdmin.
      </div>
    );
  }

  const st = status.data;
  const connected = st?.state === "TERHUBUNG";
  const tabBtn = (id: Tab, label: string, Icon: any) => (
    <button type="button" onClick={() => { setTab(id); setMsg(null); }} aria-current={tab === id}
      className={`px-3 py-2 text-xs font-semibold border-b-2 flex items-center gap-1.5 whitespace-nowrap ${tab === id ? "border-emerald-600 text-emerald-700" : "border-transparent text-slate-500 hover:text-slate-700"}`}>
      <Icon className="w-3.5 h-3.5" /> {label}
    </button>
  );

  return (
    <div className="p-4 md:p-6 space-y-4 text-slate-800 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-lg font-bold flex items-center gap-2"><KeyRound className="w-5 h-5 text-emerald-600" /> Persetujuan &amp; WhatsApp</h1>
        <div className="flex gap-2">
          <Pill ok={connected} text={connected ? `WA terhubung: ${st.phone}` : "WA belum terhubung"} />
          <Pill ok={!!settings.data?.approval_enabled} text={settings.data?.approval_enabled ? "Kode owner aktif" : "Kode owner belum aktif"} />
        </div>
      </div>

      <div className="flex border-b border-slate-200 overflow-x-auto">
        {tabBtn("approvals", "Permohonan", KeyRound)}
        {tabBtn("link", "Sambungan WhatsApp", QrCode)}
        {tabBtn("settings", "Pengaturan", Settings2)}
        {tabBtn("messages", "Dokumen Terkirim", History)}
      </div>

      {msg && <div role="alert" className={`rounded-lg border px-3 py-2 ${msg.ok ? "border-emerald-200 bg-emerald-50 text-emerald-800" : "border-rose-200 bg-rose-50 text-rose-700"}`}>{msg.text}</div>}

      {tab === "approvals" && (
        <div className="space-y-2">
          <p className="text-slate-500">Bila WhatsApp putus, kodenya bisa dibaca di sini. Berikan kode ke petugas hanya bila Anda setuju.</p>
          <Table head={["Waktu", "Petugas", "Aksi", "Transaksi", "Nilai", "Perubahan & alasan", "Status", "Kode"]} empty={approvals.isLoading ? "Memuat..." : "Belum ada permohonan"}>
            {(approvals.data || []).map((a: any) => {
              const s = AP_STATUS[a.status] || { label: a.status, cls: "bg-slate-100" };
              return (
                <tr key={a.id} className="border-t border-slate-100">
                  <td className={`${td} whitespace-nowrap`}>{waTime(a.created_at)}</td>
                  <td className={td}>{a.requester}</td>
                  <td className={td}>{a.action}</td>
                  <td className={td}><div className="font-mono whitespace-nowrap">{a.doc_no}</div><div className="text-slate-500">{a.party}</div></td>
                  <td className={`${td} text-right whitespace-nowrap`}>{formatCurrency(a.amount)}</td>
                  <td className={`${td} min-w-[220px]`}>
                    {a.changes && <div className="whitespace-pre-line">{a.changes}</div>}
                    <div className="text-slate-500">Alasan: {a.reason}</div>
                  </td>
                  <td className={td}>
                    <span className={`px-2 py-0.5 rounded-full text-[10px] font-semibold whitespace-nowrap ${s.cls}`}>{s.label}</span>
                    {a.status === "MENUNGGU" && a.wa_sent === 0 && <div className="text-amber-700 mt-1">WA tidak terkirim{a.wa_error ? `: ${a.wa_error}` : ""}</div>}
                  </td>
                  <td className={`${td} whitespace-nowrap`}>
                    {a.code ? (
                      <div className="flex items-center gap-2">
                        <span className="font-mono text-base font-bold whitespace-nowrap">{a.code}</span>
                        <button type="button" onClick={() => act(() => api.post(`/approvals/${a.id}/reject`), ["approvals"])} className="h-7 px-3 rounded border border-rose-300 text-rose-700 hover:bg-rose-50 font-semibold">Tolak</button>
                      </div>
                    ) : "-"}
                  </td>
                </tr>
              );
            })}
          </Table>
        </div>
      )}

      {tab === "link" && (
        <div className="max-w-xl border border-slate-200 rounded-xl p-5 space-y-4 bg-white">
          {!st ? <p>Memuat...</p> : connected ? (
            <>
              <p className="flex items-center gap-2 text-sm font-semibold text-emerald-700"><CheckCircle2 className="w-5 h-5" /> Terhubung dengan {st.phone}{st.name ? ` (${st.name})` : ""}</p>
              <p className="text-slate-600">Nomor ini mengirim kode ke owner dan dokumen ke pelanggan / supplier.</p>
              <button type="button" className={plain} onClick={() => confirm("Putuskan nomor WhatsApp ini dari ERP?") && act(() => api.post("/whatsapp/unlink"), ["wa-status"])}>Putuskan Nomor</button>
            </>
          ) : st.state === "SCAN_QR" ? (
            <>
              <p className="font-semibold">Di HP nomor pengirim: buka WhatsApp, pilih Perangkat Tertaut, lalu Tautkan Perangkat.</p>
              {/* eslint-disable-next-line @next/next/no-img-element */}
              {st.qr ? <img src={st.qr} alt="Kode QR tautan WhatsApp" width={280} height={280} className="border border-slate-200 rounded-lg" /> : <p className="text-slate-500">Menyiapkan QR...</p>}
              <button type="button" className={plain} onClick={() => act(() => api.post("/whatsapp/unlink"), ["wa-status"])}>Batal</button>
            </>
          ) : (
            <>
              <p className="font-semibold">{st.state === "MENYAMBUNG" ? "Sedang menyambung ke WhatsApp..." : st.state === "MATI" ? "Gateway tidak berjalan" : "Belum ada nomor yang tertaut"}</p>
              {st.error && <p className="text-amber-800">{st.error}</p>}
              {st.state === "BELUM_TERHUBUNG" && (
                <>
                  <ul className="list-disc pl-5 text-slate-600 space-y-1">
                    <li>Pakai nomor khusus perusahaan, bukan nomor pribadi owner.</li>
                    <li>HP nomor itu harus online minimal sekali dalam 14 hari.</li>
                    <li>WhatsApp bisa memblokir nomor yang mengirim beruntun ke banyak orang.</li>
                  </ul>
                  <button type="button" className={primary} onClick={() => act(() => api.post("/whatsapp/pair"), ["wa-status"])}>Tampilkan QR</button>
                </>
              )}
              {st.state === "MENYAMBUNG" && st.phone && <button type="button" className={plain} onClick={() => confirm("Putuskan nomor WhatsApp ini dari ERP?") && act(() => api.post("/whatsapp/unlink"), ["wa-status"])}>Putuskan Nomor</button>}
            </>
          )}
        </div>
      )}

      {tab === "settings" && (settings.data ? <SettingsForm key={JSON.stringify(settings.data)} data={settings.data} connected={connected} act={act} /> : <p>Memuat...</p>)}

      {tab === "messages" && (
        <Table head={["Waktu", "Dokumen", "Nomor", "Tujuan", "Pengirim", "Status"]} empty={messages.isLoading ? "Memuat..." : "Belum ada dokumen yang dikirim"}>
          {(messages.data || []).map((m: any) => (
            <tr key={m.id} className="border-t border-slate-100">
              <td className={`${td} whitespace-nowrap`}>{waTime(m.created_at)}</td>
              <td className={td}>{KIND[m.kind] || m.kind}</td>
              <td className={`${td} font-mono whitespace-nowrap`}>{m.doc_no}</td>
              <td className={td}>{m.to_name}<div className="text-slate-500">{m.to_phone}</div></td>
              <td className={td}>{m.sender}</td>
              <td className={td}><WaStatusBadge m={m} />{m.status === "GAGAL" && <div className="text-rose-700 mt-1">{m.error}</div>}</td>
            </tr>
          ))}
        </Table>
      )}
    </div>
  );
}

function SettingsForm({ data, connected, act }: { data: any; connected: boolean; act: (fn: () => Promise<any>, keys: string[]) => Promise<void> }) {
  const [enabled, setEnabled] = useState<boolean>(data.approval_enabled);
  const [rec, setRec] = useState<{ name: string; phone: string }[]>(data.recipients.length ? data.recipients : [{ name: "", phone: "" }]);
  const [scopes, setScopes] = useState<string[]>(data.scopes);
  const [savedRev, setSavedRev] = useState(0);
  const unchanged = useUnchanged([enabled, rec, scopes], `wa:${savedRev}`);
  const setRow = (i: number, p: Partial<{ name: string; phone: string }>) => setRec((l) => l.map((r, j) => (j === i ? { ...r, ...p } : r)));
  const input = "h-9 border border-slate-300 rounded-lg px-3 min-w-0";
  return (
    <form className="max-w-2xl border border-slate-200 rounded-xl p-5 space-y-5 bg-white" onSubmit={(e) => {
      e.preventDefault();
      act(() => api.put("/whatsapp/settings", { approval_enabled: enabled, recipients: rec.filter((r) => r.name.trim() || r.phone.trim()), scopes }).then((r) => { setSavedRev((v) => v + 1); return r; }), ["wa-settings"]);
    }}>
      <label className="flex items-start gap-3 cursor-pointer">
        <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} className="mt-0.5 w-4 h-4" />
        <span><span className="font-semibold text-sm">Wajib kode owner untuk ubah / hapus transaksi</span><br /><span className="text-slate-500">Owner dan SuperAdmin tidak diminta kode.</span></span>
      </label>
      <fieldset className="space-y-2">
        <legend className="font-semibold mb-1">Nomor WhatsApp owner penerima kode</legend>
        {rec.map((r, i) => (
          <div key={i} className="flex flex-wrap gap-2">
            <input aria-label="Nama penerima" value={r.name} onChange={(e) => setRow(i, { name: e.target.value })} placeholder="Nama" className={`${input} flex-1`} />
            <input aria-label="Nomor WhatsApp" value={r.phone} onChange={(e) => setRow(i, { phone: e.target.value })} placeholder="081234567890" inputMode="tel" className={`${input} flex-1`} />
            <button type="button" disabled={!connected || !r.phone.trim()} title={connected ? "Kirim pesan percobaan" : "Sambungkan WhatsApp dulu"} onClick={() => act(() => api.post("/whatsapp/test", { phone: r.phone }), [])} className={plain}><MessageCircle className="w-3.5 h-3.5 inline mr-1" />Tes</button>
            <button type="button" title="Hapus penerima" onClick={() => setRec((l) => l.filter((_, j) => j !== i))} className={plain}><Trash2 className="w-3.5 h-3.5" /></button>
          </div>
        ))}
        {rec.length < 5 && <button type="button" onClick={() => setRec((l) => [...l, { name: "", phone: "" }])} className="font-semibold text-sky-700 hover:underline flex items-center gap-1"><Plus className="w-3.5 h-3.5" /> Tambah penerima</button>}
      </fieldset>
      <fieldset className="space-y-2">
        <legend className="font-semibold mb-1">Transaksi yang perlu kode</legend>
        {SCOPES.map(([id, label, hint]) => (
          <label key={id} className="flex items-start gap-3 cursor-pointer">
            <input type="checkbox" checked={scopes.includes(id)} onChange={(e) => setScopes((s) => (e.target.checked ? [...s, id] : s.filter((x) => x !== id)))} className="mt-0.5 w-4 h-4" />
            <span>{label}<br /><span className="text-slate-500">{hint}</span></span>
          </label>
        ))}
      </fieldset>
      <button type="submit" disabled={unchanged} className={`${primary} disabled:opacity-50 disabled:cursor-not-allowed`}>Simpan</button>
    </form>
  );
}

const Pill = ({ ok, text }: { ok: boolean; text: string }) => (
  <span className={`px-3 py-1 rounded-full font-semibold ${ok ? "bg-emerald-100 text-emerald-800" : "bg-slate-200 text-slate-600"}`}>{text}</span>
);

const Table = ({ head, empty, children }: { head: string[]; empty: string; children: React.ReactNode[] }) => (
  <div className="border border-slate-200 rounded-xl overflow-x-auto bg-white">
    <table className="w-full">
      <thead className="bg-slate-50 text-slate-600"><tr>{head.map((h) => <th key={h} className={th}>{h}</th>)}</tr></thead>
      <tbody>{children.length ? children : <tr><td colSpan={head.length} className="py-10 text-center text-slate-400">{empty}</td></tr>}</tbody>
    </table>
  </div>
);
