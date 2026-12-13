"use client";

import React, { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Printer, Power, CheckCircle2, AlertTriangle, Loader2, Info } from "lucide-react";
import { api } from "@/lib/api";
import { FakturPaper } from "@/components/sales/FakturPaper";
import { ffErrMsg } from "@/components/sales/FulfillmentShared";

interface Job {
  id: string; sale_id: string; invoice_no: string; kind: string; status: string;
  requested_by_name: string; station_name: string; created_at: string; printed_at: string | null; error: string;
}
interface Current { job: Job; sale: any; company: any; notes: string[]; printedByName: string }

const fmtT = (s?: string | null) => (s ? new Date(s).toLocaleTimeString("id-ID", { hour: "2-digit", minute: "2-digit", second: "2-digit" }) : "-");
const STATUS: Record<string, string> = {
  ANTRI: "bg-slate-100 text-slate-700", PROSES: "bg-sky-100 text-sky-800", DICETAK: "bg-emerald-100 text-emerald-800", GAGAL: "bg-rose-100 text-rose-800",
};

/**
 * Stasiun Cetak — dibuka di PC area cek yang tersambung ke printer faktur.
 * Checker menekan Cetak Faktur di HP → faktur langsung tercetak di sini tanpa klik.
 */
export default function PrintStationPage() {
  const [name, setName] = useState("PC Area Cek");
  const [active, setActive] = useState(false);
  const [current, setCurrent] = useState<Current | null>(null);
  const [log, setLog] = useState<string>("");
  const busy = useRef(false);

  useEffect(() => {
    setName(localStorage.getItem("print_station_name") || "PC Area Cek");
    setActive(localStorage.getItem("print_station_active") !== "0");
  }, []);
  useEffect(() => {
    localStorage.setItem("print_station_name", name);
  }, [name]);
  useEffect(() => {
    localStorage.setItem("print_station_active", active ? "1" : "0");
  }, [active]);

  const { data, refetch, error } = useQuery<{ pending: Job[]; recent: Job[]; stations: { name: string }[] }>({
    queryKey: ["print-jobs", name, active],
    queryFn: async () => (await api.get(`/fulfillment/print-jobs?station=${encodeURIComponent(active ? name : "")}`)).data?.data,
    refetchInterval: active ? 3000 : 15000,
  });

  // Ambil & cetak job satu per satu
  useEffect(() => {
    const next = data?.pending?.[0];
    if (!active || !next || busy.current) return;
    busy.current = true;
    (async () => {
      try {
        await api.post(`/fulfillment/print-jobs/${next.id}/claim`, { station: name }, { silent: true });
      } catch {
        busy.current = false;
        refetch();
        return;
      }
      try {
        const pd = (await api.get(`/sales/${next.sale_id}/print-data`)).data?.data;
        setCurrent({ job: next, sale: pd?.sale, company: pd?.company, notes: pd?.revision_notes || [], printedByName: next.requested_by_name });
        // tunggu kertas ter-render, lalu cetak (Chrome --kiosk-printing = tanpa dialog)
        await new Promise((r) => setTimeout(r, 400));
        window.print();
        await api.post(`/fulfillment/print-jobs/${next.id}/done`, { ok: true }, { silent: true });
        setLog(`✓ ${next.invoice_no} dicetak ${fmtT(new Date().toISOString())} (diminta ${next.requested_by_name})`);
      } catch (e) {
        const msg = ffErrMsg(e);
        await api.post(`/fulfillment/print-jobs/${next.id}/done`, { ok: false, error: msg }, { silent: true }).catch(() => {});
        setLog(`✗ ${next.invoice_no} gagal: ${msg}`);
      } finally {
        setCurrent(null);
        busy.current = false;
        refetch();
      }
    })();
  }, [data, active, name, refetch]);

  const pending = data?.pending || [];
  const recent = data?.recent || [];

  return (
    <div className="p-4 space-y-3 text-xs print:p-0">
      <div className="print:hidden space-y-3">
        <div className={"rounded-xl border-2 p-4 flex flex-wrap items-center gap-4 " + (active ? "border-emerald-400 bg-emerald-50" : "border-slate-300 bg-slate-50")}>
          <div className={"w-14 h-14 rounded-full flex items-center justify-center " + (active ? "bg-emerald-500 text-white" : "bg-slate-300 text-slate-600")}>
            {current ? <Loader2 className="w-7 h-7 animate-spin" /> : <Printer className="w-7 h-7" />}
          </div>
          <div className="flex-1 min-w-[220px]">
            <div className="text-lg font-bold text-slate-800">
              {!active ? "Stasiun Cetak NONAKTIF" : current ? `Mencetak ${current.job.invoice_no}...` : "Stasiun Cetak AKTIF — menunggu faktur"}
            </div>
            <div className="text-slate-600">
              Biarkan halaman ini terbuka di PC area cek. Saat Checker menekan <b>Cetak Faktur</b> di HP, faktur langsung tercetak di printer PC ini.
            </div>
            {log && <div className="mt-1 font-semibold text-slate-700">{log}</div>}
            {error && <div className="mt-1 text-rose-700">Koneksi terputus: {ffErrMsg(error)}</div>}
          </div>
          <label className="flex flex-col gap-1">
            <span className="font-semibold text-slate-600">Nama stasiun</span>
            <input className="h-8 px-2 border border-slate-300 rounded w-44" value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <button onClick={() => setActive((a) => !a)}
            className={"h-10 px-4 rounded-lg font-bold inline-flex items-center gap-2 " + (active ? "bg-rose-600 hover:bg-rose-700 text-white" : "bg-emerald-600 hover:bg-emerald-700 text-white")}>
            <Power className="w-4 h-4" /> {active ? "Matikan" : "Aktifkan"}
          </button>
        </div>

        <div className="p-3 rounded-lg border border-sky-200 bg-sky-50 text-sky-900 flex gap-2">
          <Info className="w-4 h-4 shrink-0 mt-0.5" />
          <div>
            <b>Agar langsung tercetak tanpa jendela dialog:</b> jadikan printer faktur sebagai printer default Windows, lalu buka Chrome lewat shortcut
            dengan tambahan <code className="px-1 bg-white rounded border">--kiosk-printing</code> (klik kanan shortcut Chrome → Properties → Target).
            Tanpa itu, dialog cetak muncul dan perlu menekan Enter.
          </div>
        </div>

        <div className="grid md:grid-cols-2 gap-3">
          <div className="rounded-lg border border-slate-200 bg-white">
            <div className="px-3 py-2 border-b border-slate-200 font-bold">Antrean ({pending.length})</div>
            {pending.length === 0 ? (
              <div className="p-4 text-center text-slate-400">Tidak ada faktur menunggu.</div>
            ) : (
              pending.map((j) => (
                <div key={j.id} className="px-3 py-2 border-b border-slate-100 flex justify-between">
                  <span><b>{j.invoice_no}</b> · {j.requested_by_name}</span>
                  <span className="text-slate-500">{fmtT(j.created_at)}</span>
                </div>
              ))
            )}
          </div>
          <div className="rounded-lg border border-slate-200 bg-white">
            <div className="px-3 py-2 border-b border-slate-200 font-bold">Riwayat 24 jam</div>
            <div className="max-h-[50vh] overflow-y-auto">
              {recent.length === 0 && <div className="p-4 text-center text-slate-400">Belum ada.</div>}
              {recent.map((j) => (
                <div key={j.id} className="px-3 py-1.5 border-b border-slate-100 flex items-center gap-2">
                  {j.status === "DICETAK" ? <CheckCircle2 className="w-3.5 h-3.5 text-emerald-600" /> : j.status === "GAGAL" ? <AlertTriangle className="w-3.5 h-3.5 text-rose-600" /> : <Loader2 className="w-3.5 h-3.5 text-sky-600" />}
                  <b>{j.invoice_no}</b>
                  <span className={"px-1.5 rounded " + (STATUS[j.status] || "")}>{j.status}</span>
                  <span className="text-slate-500 truncate flex-1">{j.requested_by_name}{j.station_name ? ` · ${j.station_name}` : ""}{j.error ? ` · ${j.error}` : ""}</span>
                  <span className="text-slate-500">{fmtT(j.printed_at || j.created_at)}</span>
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>

      {/* Kertas yang dicetak (di luar layar; tampil hanya saat print) */}
      <div className="fixed top-0 -left-[10000px] w-[215mm] bg-white print:static print:w-full">
        {current?.sale && (
          <FakturPaper sale={current.sale} company={current.company} revisionNotes={current.notes} printedByName={current.printedByName} printId="station-print-area" />
        )}
      </div>
      <style jsx global>{`
        @media print {
          body * { visibility: hidden; }
          #station-print-area, #station-print-area * { visibility: visible; }
          #station-print-area { position: absolute; left: 0; top: 0; width: 100% !important; max-width: 100% !important; margin: 0 !important; padding: 8mm !important; border: none !important; box-shadow: none !important; font-family: "Courier New", Courier, monospace !important; }
          @page { size: auto; margin: 0mm; }
        }
      `}</style>
    </div>
  );
}
