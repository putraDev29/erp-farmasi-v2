"use client";

import React, { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Printer, Thermometer, Trash2 } from "lucide-react";
import { api } from "@/lib/api";
import { btn, Card, dt, errMsg, esc, Field, inputCls, Modal, monthStart, Notice, Page, printHTML, Stat, Table, today, useWarehouses } from "@/components/pharma-ui";

const AREAS: Record<string, string> = {
  RUANG: "Suhu ruang (15–25°C)",
  SEJUK: "Sejuk (8–15°C)",
  CHILLER: "Lemari es / chiller (2–8°C)",
  FREEZER: "Freezer (-25 s/d -15°C)",
};

interface Log {
  id: string;
  warehouse_id: string;
  warehouse?: { name: string };
  area: string;
  recorded_at: string;
  temperature: number;
  humidity: number;
  min_allowed: number;
  max_allowed: number;
  out_of_range: boolean;
  action: string;
  recorded_by: string;
}

export default function TemperaturePage() {
  const qc = useQueryClient();
  const warehouses = useWarehouses();
  const [start, setStart] = useState(monthStart());
  const [end, setEnd] = useState(today());
  const [wh, setWh] = useState("");
  const [show, setShow] = useState(false);
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const [f, setF] = useState({ warehouse_id: "", area: "RUANG", temperature: "", humidity: "", action: "", recorded_by: "" });
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!f.warehouse_id && warehouses.length) setF((p) => ({ ...p, warehouse_id: warehouses[0].id }));
  }, [warehouses, f.warehouse_id]);

  const { data: rows = [] } = useQuery<Log[]>({
    queryKey: ["temp-logs", start, end, wh],
    queryFn: async () => (await api.get(`/inventory/temperature-logs?start_date=${start}&end_date=${end}${wh ? "&warehouse_id=" + wh : ""}`)).data?.data || [],
  });

  const out = rows.filter((r) => r.out_of_range).length;
  const temps = rows.map((r) => Number(r.temperature));
  const save = async () => {
    setBusy(true);
    try {
      await api.post("/inventory/temperature-logs", {
        warehouse_id: f.warehouse_id, area: f.area, temperature: Number(f.temperature), humidity: Number(f.humidity || 0),
        action: f.action, recorded_by: f.recorded_by,
      });
      setShow(false);
      setF((p) => ({ ...p, temperature: "", humidity: "", action: "" }));
      setNotice({ kind: "ok", text: "Suhu tercatat" });
      qc.invalidateQueries({ queryKey: ["temp-logs"] });
    } catch (e) {
      setNotice({ kind: "err", text: errMsg(e) });
    } finally {
      setBusy(false);
    }
  };
  const del = async (id: string) => {
    if (!confirm("Hapus catatan suhu ini?")) return;
    try {
      await api.delete(`/inventory/temperature-logs/${id}`);
      qc.invalidateQueries({ queryKey: ["temp-logs"] });
    } catch (e) {
      setNotice({ kind: "err", text: errMsg(e) });
    }
  };
  const print = () => {
    const body = rows.slice().reverse().map((r) => `<tr><td>${new Date(r.recorded_at).toLocaleString("id-ID")}</td><td>${esc(r.warehouse?.name)}</td><td>${esc(AREAS[r.area] || r.area)}</td>
      <td class="r">${Number(r.temperature).toFixed(1)}</td><td class="r">${r.humidity ? Number(r.humidity).toFixed(0) + "%" : "-"}</td><td class="c">${r.out_of_range ? "MENYIMPANG" : "OK"}</td><td>${esc(r.action)}</td><td>${esc(r.recorded_by)}</td><td></td></tr>`).join("");
    printHTML("Kartu Suhu", `<h3 class="c">KARTU PENCATATAN SUHU & KELEMBAPAN</h3><div class="c">Periode ${start} s/d ${end}</div><br/>
      <table><tr><th>Waktu</th><th>Gudang</th><th>Area</th><th>Suhu °C</th><th>RH</th><th>Status</th><th>Tindakan</th><th>Petugas</th><th>Paraf</th></tr>${body}</table>`);
  };

  return (
    <Page
      title="Log Suhu Gudang (CDOB)"
      subtitle="Catat suhu ruang dan lemari es minimal 2× sehari. Penyimpangan wajib disertai tindakan."
      actions={<>
        <button className={btn.ghost} onClick={print}><Printer className="w-4 h-4" /> Cetak Kartu Suhu</button>
        <button className={btn.primary} onClick={() => setShow(true)}><Plus className="w-4 h-4" /> Catat Suhu</button>
      </>}
    >
      {notice && <Notice kind={notice.kind} text={notice.text} onClose={() => setNotice(null)} />}
      <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
        <Stat label="Jumlah catatan" value={rows.length} />
        <Stat label="Menyimpang" value={out} tone={out ? "bad" : "good"} />
        <Stat label="Suhu terendah" value={temps.length ? Math.min(...temps).toFixed(1) + "°C" : "-"} />
        <Stat label="Suhu tertinggi" value={temps.length ? Math.max(...temps).toFixed(1) + "°C" : "-"} />
      </div>
      <Card className="p-3 flex flex-wrap items-end gap-3">
        <Field label="Dari"><input type="date" className={inputCls} value={start} onChange={(e) => setStart(e.target.value)} /></Field>
        <Field label="Sampai"><input type="date" className={inputCls} value={end} onChange={(e) => setEnd(e.target.value)} /></Field>
        <Field label="Gudang">
          <select className={inputCls} value={wh} onChange={(e) => setWh(e.target.value)}>
            <option value="">Semua</option>
            {warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
          </select>
        </Field>
      </Card>
      <Card>
        <Table head={["Waktu", "Gudang", "Area", "Suhu", "RH", "Batas", "Status", "Tindakan", "Petugas", ""]} empty={rows.length === 0}>
          {rows.map((r) => (
            <tr key={r.id} className={r.out_of_range ? "bg-rose-50/60" : "hover:bg-slate-50"}>
              <td className="px-3 py-2 whitespace-nowrap">{dt(r.recorded_at, true)}</td>
              <td className="px-3 py-2">{r.warehouse?.name}</td>
              <td className="px-3 py-2">{AREAS[r.area] || r.area}</td>
              <td className="px-3 py-2 font-semibold"><Thermometer className="inline w-3.5 h-3.5 mr-1 text-slate-400" />{Number(r.temperature).toFixed(1)}°C</td>
              <td className="px-3 py-2">{r.humidity ? Number(r.humidity).toFixed(0) + "%" : "-"}</td>
              <td className="px-3 py-2 text-xs text-slate-500">{r.min_allowed}–{r.max_allowed}°C</td>
              <td className="px-3 py-2">{r.out_of_range ? <span className="text-rose-700 font-semibold text-xs">MENYIMPANG</span> : <span className="text-emerald-700 text-xs">OK</span>}</td>
              <td className="px-3 py-2 text-xs">{r.action}</td>
              <td className="px-3 py-2 text-xs">{r.recorded_by}</td>
              <td className="px-3 py-2"><button className="p-1.5 rounded hover:bg-rose-50" onClick={() => del(r.id)}><Trash2 className="w-4 h-4 text-rose-600" /></button></td>
            </tr>
          ))}
        </Table>
      </Card>
      {show && (
        <Modal title="Catat Suhu" onClose={() => setShow(false)}>
          <div className="space-y-3">
            <Field label="Gudang">
              <select className={inputCls} value={f.warehouse_id} onChange={(e) => setF({ ...f, warehouse_id: e.target.value })}>
                {warehouses.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
              </select>
            </Field>
            <Field label="Area penyimpanan">
              <select className={inputCls} value={f.area} onChange={(e) => setF({ ...f, area: e.target.value })}>
                {Object.entries(AREAS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
              </select>
            </Field>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Suhu (°C) *"><input type="number" step="0.1" className={inputCls} value={f.temperature} onChange={(e) => setF({ ...f, temperature: e.target.value })} /></Field>
              <Field label="Kelembapan (%)"><input type="number" className={inputCls} value={f.humidity} onChange={(e) => setF({ ...f, humidity: e.target.value })} /></Field>
            </div>
            <Field label="Tindakan (wajib bila menyimpang)"><input className={inputCls} value={f.action} onChange={(e) => setF({ ...f, action: e.target.value })} /></Field>
            <Field label="Petugas"><input className={inputCls} value={f.recorded_by} placeholder="default: user login" onChange={(e) => setF({ ...f, recorded_by: e.target.value })} /></Field>
            <div className="flex justify-end"><button className={btn.primary} disabled={busy || f.temperature === ""} onClick={save}>Simpan</button></div>
          </div>
        </Modal>
      )}
    </Page>
  );
}
