"use client";

import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, FileText, MessageCircle, Send, X } from "lucide-react";
import { api, openApiFile } from "@/lib/api";

export const WA_STATUS: Record<string, { label: string; cls: string }> = {
  ANTRE: { label: "Antre", cls: "bg-slate-100 text-slate-700" },
  MENGIRIM: { label: "Mengirim", cls: "bg-sky-100 text-sky-700" },
  TERKIRIM: { label: "Terkirim", cls: "bg-emerald-50 text-emerald-700" },
  DITERIMA: { label: "Diterima", cls: "bg-emerald-100 text-emerald-800" },
  DIBACA: { label: "Dibaca", cls: "bg-sky-100 text-sky-800" },
  GAGAL: { label: "Gagal", cls: "bg-rose-100 text-rose-700" },
};
export const waTime = (s?: string | null) => (s ? new Date(s).toLocaleString("id-ID", { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" }) : "-");

export function WaStatusBadge({ m }: { m: any }) {
  const s = WA_STATUS[m.status] || { label: m.status, cls: "bg-slate-100 text-slate-700" };
  return <span title={m.error || undefined} className={`px-2 py-0.5 rounded-full text-[10px] font-semibold ${s.cls}`}>{s.label}</span>;
}

/** Tombol + jendela kirim dokumen. path: "/sales/<id>", "/purchases/<id>", atau "/purchases/orders/<id>" (SP). */
export function SendWhatsAppButton({ path, supplierId, disabled, title, className }: { path: string | null; supplierId?: string; disabled?: boolean; title?: string; className?: string }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" disabled={!path || disabled} onClick={() => setOpen(true)} title={title || "Kirim dokumen lewat WhatsApp"}
        className={className || "h-6 px-2.5 bg-[#128c7e] hover:bg-[#0e7266] text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition disabled:opacity-40"}>
        <MessageCircle className="w-3.5 h-3.5" /> <span>Kirim WA</span>
      </button>
      {open && path && <SendWhatsAppModal path={path} supplierId={supplierId} onClose={() => setOpen(false)} />}
    </>
  );
}

function SendWhatsAppModal({ path, supplierId, onClose }: { path: string; supplierId?: string; onClose: () => void }) {
  const qc = useQueryClient();
  const params = supplierId ? { supplier_id: supplierId } : undefined;
  const key = ["wa-doc", path, supplierId];
  const { data, error, isLoading } = useQuery({
    queryKey: key,
    queryFn: async () => (await api.get(`${path}/whatsapp`, { params })).data.data,
    retry: false,
    staleTime: 0,
    refetchInterval: (q) => ((q.state.data as any)?.history?.some((m: any) => ["ANTRE", "MENGIRIM"].includes(m.status)) ? 3000 : false),
  });
  const [caption, setCaption] = useState<string | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [again, setAgain] = useState(false);
  useEffect(() => {
    if (!data) return;
    setCaption((c) => c ?? data.caption);
  }, [data]);

  const send = async (resend: boolean) => {
    setMsg(null);
    try {
      const r = await api.post(`${path}/whatsapp`, { caption, resend }, { params });
      setAgain(false);
      setMsg({ ok: true, text: r.data.message });
      qc.invalidateQueries({ queryKey: key });
      qc.invalidateQueries({ queryKey: ["wa-messages"] });
    } catch (e: any) {
      setAgain(e?.response?.status === 409);
      setMsg({ ok: false, text: e?.response?.data?.message || "Gagal mengirim" });
    }
  };
  const preview = () => openApiFile(`${path}/whatsapp/pdf`, params).catch(() => setMsg({ ok: false, text: "PDF gagal dibuka" }));

  return createPortal(
    <div role="dialog" aria-modal="true" aria-label="Kirim dokumen lewat WhatsApp" className="fixed inset-0 z-[300] bg-slate-900/50 flex items-center justify-center p-4 text-slate-800 print:hidden" onClick={(e) => e.stopPropagation()}>
      <div className="bg-white rounded-xl shadow-2xl w-full max-w-lg max-h-[92vh] flex flex-col">
        <div className="px-5 py-3 border-b border-slate-200 flex items-center justify-between shrink-0">
          <h2 className="text-sm font-bold flex items-center gap-2"><MessageCircle className="w-4 h-4 text-[#128c7e]" /> Kirim {data?.title || "Dokumen"} lewat WhatsApp</h2>
          <button type="button" onClick={onClose} title="Tutup" className="p-1 rounded hover:bg-slate-100 text-slate-500"><X className="w-4 h-4" /></button>
        </div>
        <div className="p-5 space-y-3 text-xs overflow-y-auto">
          {isLoading && <p className="text-slate-500">Menyiapkan dokumen...</p>}
          {error && <p role="alert" className="text-rose-700">{(error as any)?.response?.data?.message || "Dokumen gagal disiapkan"}</p>}
          {data && (
            <>
              <div className="rounded-lg bg-slate-50 border border-slate-200 px-3 py-2 flex items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="font-semibold font-mono">{data.doc_no}</div>
                  <div className="text-slate-600 truncate">{data.party}</div>
                </div>
                <button type="button" onClick={preview} className="h-7 px-3 rounded border border-slate-300 bg-white hover:bg-slate-100 font-semibold flex items-center gap-1 shrink-0"><FileText className="w-3.5 h-3.5" /> Lihat PDF</button>
              </div>
              {!data.connected && <Warn>WhatsApp belum terhubung. Minta owner scan QR di menu Persetujuan &amp; WhatsApp.</Warn>}
              {(data.warnings || []).map((w: string) => <Warn key={w}>{w}</Warn>)}
              <label className="block">
                <span className="font-semibold">Nomor WhatsApp tujuan</span>
                <input value={data.phone || ""} readOnly aria-readonly="true" tabIndex={-1} placeholder="Belum ada nomor" className="mt-1 w-full h-9 border border-slate-200 bg-slate-50 text-slate-700 rounded-lg px-3 font-mono" />
                {data.phone_ok ? <span className="text-slate-500">Nomor diambil otomatis dari data master {data.party ? `(${data.party})` : ""}.</span> : <span className="text-rose-700">{data.phone ? "Nomor di data master bukan nomor HP, jadi dokumen tidak bisa dikirim. Perbaiki nomor di data pelanggan/pemasok." : "Nomor WhatsApp belum diisi di data master. Isi dulu di data pelanggan/pemasok, lalu buka jendela ini lagi."}</span>}
              </label>
              <label className="block">
                <span className="font-semibold">Pesan</span>
                <textarea value={caption ?? ""} onChange={(e) => setCaption(e.target.value)} rows={7} maxLength={1000} className="mt-1 w-full border border-slate-300 rounded-lg px-3 py-2" />
              </label>
              {data.history.length > 0 && (
                <div>
                  <div className="font-semibold mb-1">Riwayat kirim</div>
                  <ul className="border border-slate-200 rounded-lg divide-y divide-slate-100">
                    {data.history.map((m: any) => (
                      <li key={m.id} className="px-3 py-1.5">
                        <div className="flex items-center justify-between gap-2">
                          <span>{waTime(m.created_at)} · {m.to_phone} · {m.sender}</span>
                          <WaStatusBadge m={m} />
                        </div>
                        {m.status === "GAGAL" && m.error && <div className="text-rose-700">{m.error}</div>}
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </>
          )}
          {msg && <p role="alert" className={`rounded-lg border px-3 py-2 ${msg.ok ? "border-emerald-200 bg-emerald-50 text-emerald-800" : "border-amber-300 bg-amber-50 text-amber-900"}`}>{msg.text}</p>}
        </div>
        <div className="px-5 py-3 border-t border-slate-200 flex justify-end gap-2 shrink-0">
          <button type="button" onClick={onClose} className="h-9 px-4 rounded-lg text-xs font-semibold border border-slate-300 hover:bg-slate-50">Tutup</button>
          <button type="button" disabled={!data?.connected || !data?.phone_ok} onClick={() => send(again)} className="h-9 px-4 rounded-lg text-xs font-semibold bg-[#128c7e] hover:bg-[#0e7266] text-white flex items-center gap-1.5 disabled:opacity-50">
            <Send className="w-3.5 h-3.5" /> {again ? "Tetap Kirim Lagi" : "Kirim"}
          </button>
        </div>
      </div>
    </div>,
    document.body
  );
}

const Warn = ({ children }: { children: React.ReactNode }) => (
  <div className="rounded-lg border border-amber-300 bg-amber-50 text-amber-900 px-3 py-2 flex gap-2"><AlertTriangle className="w-4 h-4 shrink-0" /><span>{children}</span></div>
);
