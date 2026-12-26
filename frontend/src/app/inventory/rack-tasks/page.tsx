"use client";

import React, { useEffect, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { Card, dt, errMsg, inputCls, Notice, num, Page, Stat, Table, today } from "@/components/pharma-ui";

const TYPE_LABEL: Record<string, string> = { REPLENISH: "Isi ulang eceran", UBAH_RAK: "Ubah rak (master item)", BUKA_DUS: "Buka kemasan (web)", SESUAIKAN: "Disesuaikan otomatis", KURANG_RAK: "Rak kurang saat barang keluar" };
const MANUAL_TYPES = ["UBAH_RAK", "BUKA_DUS", "SESUAIKAN", "KURANG_RAK"]; // diubah tanpa scan: selalu ditandai
const TYPED_ALERT = 0.3; // di atas 30% kode label diketik (bukan di-scan) → tandai

const ago = (iso: string) => {
  const h = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 3600000));
  return h < 1 ? "baru saja" : h < 24 ? `${h} jam` : `${Math.floor(h / 24)} hari`;
};

export default function RackTasksPage() {
  const [tab, setTab] = useState<"open" | "log" | "staff" | "ready" | "alerts" | "rem">("open");
  useEffect(() => {
    // Tautan dari lonceng / notifikasi: /inventory/rack-tasks?tab=alerts
    const q = new URLSearchParams(window.location.search).get("tab");
    if (q === "alerts" || q === "rem" || q === "ready" || q === "log" || q === "staff") setTab(q);
  }, []);
  const [f, setF] = useState({ from: today().slice(0, 8) + "01", to: today(), type: "", onlyFlag: false });

  const open = useQuery<any[]>({ queryKey: ["rack-open"], refetchInterval: 30000, queryFn: async () => (await api.get("/rack-tasks")).data?.data || [] });
  const log = useQuery<any[]>({
    queryKey: ["rack-log", f],
    queryFn: async () => (await api.get("/rack-tasks/movements", { params: { from: f.from, to: f.to, type: f.type || undefined, limit: 500 } })).data?.data || [],
  });

  const alerts = useQuery<any[]>({ queryKey: ["rack-alerts"], refetchInterval: 60000, retry: false, queryFn: async () => (await api.get("/rack-tasks/alerts")).data?.data || [] });
  const rem = useQuery<any[]>({ queryKey: ["rack-rem"], enabled: tab === "rem", refetchInterval: 60000, queryFn: async () => (await api.get("/rack-tasks/remainders")).data?.data || [] });
  const ready = useQuery<any>({ queryKey: ["rack-ready"], enabled: tab === "ready", queryFn: async () => (await api.get("/rack-tasks/readiness")).data?.data || null });

  const rows = log.data || [];
  const flagged = (r: any) => r.override || MANUAL_TYPES.includes(r.type) || (r.type === "REPLENISH" && r.scanned > 0 && r.typed / r.scanned > TYPED_ALERT) || Number(r.input) > 0;
  const shown = f.onlyFlag ? rows.filter(flagged) : rows;

  // Ringkasan per petugas: seberapa sering override, kode diketik, dan selesai sebagian
  const staff = useMemo(() => {
    const m = new Map<string, { name: string; tasks: number; typed: number; input: number; partial: number; items: number; override: number }>();
    for (const r of rows) {
      const s = m.get(r.user_name) || { name: r.user_name, tasks: 0, typed: 0, input: 0, partial: 0, items: 0, override: 0 };
      s.tasks += 1;
      if (r.type === "REPLENISH") {
        s.items += Number(r.scanned) || 0;
        s.typed += Number(r.typed) || 0;
        s.input += Number(r.input) || 0;
        if (r.partial) s.partial += 1;
      }
      if (r.override) s.override += 1;
      m.set(r.user_name, s);
    }
    return Array.from(m.values()).sort((a, b) => b.override + b.typed + b.partial - (a.override + a.typed + a.partial));
  }, [rows]);

  const openRows = open.data || [];
  const stale = openRows.filter((t) => Date.now() - new Date(t.created_at).getTime() > 2 * 3600000).length;
  const err = open.error || log.error;

  return (
    <Page title="Tugas & Riwayat Rak" subtitle="Tugas isi ulang rak eceran (jumlah dus yang dibuka diisi petugas), beserta jejak siapa mengerjakan, kode yang diketik, dan dus ber-ED lebih dekat yang dilewati.">
      {err ? <Notice kind="err" text={errMsg(err)} onClose={() => {}} /> : null}
      <div className="grid grid-cols-2 md:grid-cols-4 gap-3 max-w-3xl">
        <Stat label="Tugas terbuka" value={num(openRows.length)} tone={openRows.length ? "warn" : "good"} />
        <Stat label="Terbuka > 2 jam" value={num(stale)} tone={stale ? "bad" : "good"} />
        <Stat label="Override (periode)" value={num(rows.filter((r) => r.override).length)} tone={rows.some((r) => r.override) ? "warn" : "good"} />
        <Stat label="Perlu diperiksa" value={num(rows.filter(flagged).length)} tone={rows.some(flagged) ? "warn" : "good"} />
      </div>

      <Card className="p-3 flex flex-wrap gap-3 items-end">
        {([["open", "Tugas terbuka"], ["log", "Riwayat perpindahan"], ["staff", "Per petugas"], ["ready", "Kesiapan obat"], ["rem", "Sisa dus terbuka"], ["alerts", `Peringatan stok${alerts.data?.length ? ` (${alerts.data.length})` : ""}`]] as const).map(([k, l]) => (
          <button key={k} className={"px-3 py-2 rounded-lg text-sm font-medium " + (tab === k ? "bg-slate-800 text-white" : "bg-slate-100 text-slate-700")} onClick={() => setTab(k)}>{l}</button>
        ))}
        {(tab === "log" || tab === "staff") && (
          <>
            <input type="date" className={inputCls + " max-w-[160px]"} value={f.from} onChange={(e) => setF({ ...f, from: e.target.value })} />
            <input type="date" className={inputCls + " max-w-[160px]"} value={f.to} onChange={(e) => setF({ ...f, to: e.target.value })} />
          </>
        )}
        {tab === "log" && (
          <>
            <select className={inputCls + " max-w-[200px]"} value={f.type} onChange={(e) => setF({ ...f, type: e.target.value })}>
              <option value="">Semua jenis</option>
              <option value="REPLENISH">Isi ulang eceran</option>
              <option value="UBAH_RAK">Ubah rak (master item)</option>
              <option value="BUKA_DUS">Buka kemasan (web)</option>
              <option value="SESUAIKAN">Disesuaikan otomatis</option>
              <option value="KURANG_RAK">Rak kurang saat barang keluar</option>
            </select>
            <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={f.onlyFlag} onChange={(e) => setF({ ...f, onlyFlag: e.target.checked })} /> Hanya yang perlu diperiksa</label>
          </>
        )}
      </Card>

      <Card>
        {tab === "open" && (
          <Table head={["Jenis", "Obat", "Gudang", "Pekerjaan", "Status", "Umur", "Diambil oleh"]} align={["left", "left", "left", "left", "left", "left", "left"]} empty={!openRows.length} emptyText={open.isLoading ? "Memuat data…" : "Tidak ada tugas terbuka"}>
            {openRows.map((t) => (
              <tr key={t.id}>
                <td className="px-3 py-2">Isi ulang eceran</td>
                <td className="px-3 py-2">{t.product_name}<div className="text-[11px] text-slate-400">{t.product_code}</div></td>
                <td className="px-3 py-2">{t.warehouse_name}</td>
                <td className="px-3 py-2">
                  {`Isi ulang ${t.to_unit} dari ${t.from_unit} (sisa rak ${num(t.rack_qty, 4)}${t.max_from_qty != null ? `, ${t.from_unit} tersedia ${num(t.max_from_qty, 4)}` : ""})`}
                  {t.open_qty > 0 ? <div className="text-[11px] text-slate-500">Sisa dus terbuka {num(t.open_qty, 4)} {t.to_unit}</div> : null}
                  {t.started ? <div className="text-[11px] text-slate-500">Progres scan {t.scanned_count}/{num(t.target_qty, 4)}</div> : null}
                </td>
                <td className="px-3 py-2">{t.status === "DIAMBIL" ? "Dikerjakan" : "Menunggu"}</td>
                <td className={"px-3 py-2 " + (Date.now() - new Date(t.created_at).getTime() > 2 * 3600000 ? "text-rose-700 font-semibold" : "")}>{ago(t.created_at)}</td>
                <td className="px-3 py-2">{t.claimed_by_name || "-"}</td>
              </tr>
            ))}
          </Table>
        )}

        {tab === "log" && (
          <Table head={["Waktu", "Jenis", "Obat", "Batch / ED", "Jumlah", "Rak", "Item di-scan / diketik / diinput", "Catatan", "Petugas"]} align={["left", "left", "left", "left", "right", "left", "left", "left", "left"]} empty={!shown.length} emptyText={log.isLoading ? "Memuat data…" : "Tidak ada data"}>
            {shown.map((r) => (
              <tr key={r.id} className={flagged(r) ? "bg-amber-50" : ""}>
                <td className="px-3 py-2 whitespace-nowrap">{dt(r.created_at, true)}</td>
                <td className="px-3 py-2">{TYPE_LABEL[r.type] || r.type}</td>
                <td className="px-3 py-2">{r.product_name}<div className="text-[11px] text-slate-400">{r.product_code} • {r.warehouse_name}</div></td>
                <td className="px-3 py-2">{r.batch_number}<div className="text-[11px] text-slate-400">{dt(r.expired_date)}</div></td>
                <td className="px-3 py-2 text-right">{r.type === "KURANG_RAK" ? `rak ${num(r.from_qty, 4)} / keluar ${num(r.to_qty, 4)} ${r.to_unit}` : ["REPLENISH", "UBAH_RAK", "BUKA_DUS", "SESUAIKAN"].includes(r.type) ? `${num(r.from_qty, 4)} ${r.from_unit} → ${num(r.to_qty, 4)} ${r.to_unit}` : `${num(r.to_qty, 4)} ${r.to_unit}`}</td>
                <td className="px-3 py-2">{r.rack_name || "-"}</td>
                <td className="px-3 py-2">{r.scanned} / <span className={r.typed > 0 ? "text-amber-700 font-semibold" : ""}>{r.typed}</span>{" / "}<span className={Number(r.input) > 0 ? "text-rose-700 font-semibold" : ""}>{Number(r.input) || 0}</span>{r.partial ? <span className="ml-1 text-[11px] text-amber-800">(sebagian)</span> : null}</td>
                <td className="px-3 py-2 text-xs">
                  {r.override ? <span className="text-rose-700 font-semibold">Override: {r.override_note}</span> : null}
                  {r.note ? <span className="text-amber-800">{r.note}</span> : null}
                </td>
                <td className="px-3 py-2">{r.user_name}</td>
              </tr>
            ))}
          </Table>
        )}

        {tab === "staff" && (
          <Table head={["Petugas", "Tugas selesai", "Item di-scan", "Kode diketik", "% diketik", "Item diinput", "Selesai sebagian", "Override"]} align={["left", "right", "right", "right", "right", "right", "right", "right"]} empty={!staff.length} emptyText={log.isLoading ? "Memuat data…" : "Tidak ada data"}>
            {staff.map((s) => {
              const pct = s.items > 0 ? s.typed / s.items : 0;
              return (
                <tr key={s.name}>
                  <td className="px-3 py-2">{s.name}</td>
                  <td className="px-3 py-2 text-right">{num(s.tasks)}</td>
                  <td className="px-3 py-2 text-right">{num(s.items, 4)}</td>
                  <td className="px-3 py-2 text-right">{num(s.typed)}</td>
                  <td className={"px-3 py-2 text-right " + (pct > TYPED_ALERT ? "text-rose-700 font-semibold" : "")}>{(pct * 100).toFixed(0)}%</td>
                  <td className={"px-3 py-2 text-right " + (s.input ? "text-rose-700 font-semibold" : "")}>{num(s.input)}</td>
                  <td className="px-3 py-2 text-right">{num(s.partial)}</td>
                  <td className={"px-3 py-2 text-right " + (s.override ? "text-amber-700 font-semibold" : "")}>{num(s.override)}</td>
                </tr>
              );
            })}
          </Table>
        )}

        {tab === "rem" && (
          <>
            <p className="px-3 pt-3 text-xs text-slate-500">Dus yang sudah dibuka tetapi isinya belum seluruhnya dipindah ke rak eceran. Sisa ini dihabiskan lebih dulu pada tugas isi ulang berikutnya.</p>
            <Table head={["Dibuka sejak", "Obat", "Gudang", "Batch / ED", "Sisa item"]} align={["left", "left", "left", "left", "right"]} empty={!(rem.data || []).length} emptyText={rem.isLoading ? "Memuat data…" : "Tidak ada sisa dus terbuka"}>
              {(rem.data || []).map((r: any) => (
                <tr key={r.id} className={Date.now() - new Date(r.created_at).getTime() > 24 * 3600000 ? "bg-amber-50" : ""}>
                  <td className="px-3 py-2 whitespace-nowrap">{dt(r.created_at, true)}<div className="text-[11px] text-slate-400">{ago(r.created_at)}</div></td>
                  <td className="px-3 py-2">{r.product_name}<div className="text-[11px] text-slate-400">{r.product_code}</div></td>
                  <td className="px-3 py-2">{r.warehouse_name}</td>
                  <td className="px-3 py-2">{r.batch_number}<div className="text-[11px] text-slate-400">{dt(r.expired_date)}</div></td>
                  <td className="px-3 py-2 text-right font-semibold">{num(r.qty, 4)} {r.unit}</td>
                </tr>
              ))}
            </Table>
          </>
        )}

        {tab === "alerts" && (
          <>
            <p className="px-3 pt-3 text-xs text-slate-500">Rak eceran sudah di bawah batas isi ulang, tetapi tidak ada dus utuh yang bisa dibuka. Perlu dipesan. Peringatan tertutup otomatis begitu stok dus masuk.</p>
            <Table head={["Sejak", "Obat", "Gudang", "Sisa rak eceran", "Saldo gudang"]} align={["left", "left", "left", "right", "right"]} empty={!(alerts.data || []).length} emptyText={alerts.isLoading ? "Memuat data…" : alerts.error ? "Hanya Purchasing dan Admin yang dapat melihat peringatan ini" : "Tidak ada peringatan"}>
              {(alerts.data || []).map((a: any) => (
                <tr key={a.id}>
                  <td className="px-3 py-2 whitespace-nowrap">{dt(a.created_at, true)}<div className="text-[11px] text-slate-400">{ago(a.created_at)}</div></td>
                  <td className="px-3 py-2">{a.product_name}<div className="text-[11px] text-slate-400">{a.product_code}</div></td>
                  <td className="px-3 py-2">{a.warehouse_name}</td>
                  <td className="px-3 py-2 text-right text-rose-700 font-semibold">{num(a.rack_qty, 4)} {a.unit}</td>
                  <td className="px-3 py-2 text-right">{num(a.total_qty, 4)}</td>
                </tr>
              ))}
            </Table>
          </>
        )}

        {tab === "ready" && (
          <>
            <div className="grid grid-cols-3 gap-3 p-3 max-w-xl">
              <Stat label="Obat multi-satuan" value={num(ready.data?.multi_unit || 0)} tone="good" />
              <Stat label="Siap isi ulang" value={num(ready.data?.ready || 0)} tone="good" />
              <Stat label="Belum siap" value={num(ready.data?.not_ready || 0)} tone={ready.data?.not_ready ? "bad" : "good"} />
            </div>
            <Table head={["Obat", "Stok", "Satuan & rak", "Yang perlu dilengkapi"]} align={["left", "right", "left", "left"]} empty={!(ready.data?.rows || []).length} emptyText={ready.isLoading ? "Memuat data…" : "Semua obat multi-satuan sudah siap"}>
              {(ready.data?.rows || []).map((r: any) => (
                <tr key={r.product_id}>
                  <td className="px-3 py-2">{r.product_name}<div className="text-[11px] text-slate-400">{r.product_code}</div></td>
                  <td className="px-3 py-2 text-right">{num(r.stock, 4)}</td>
                  <td className="px-3 py-2 text-xs">{(r.units || []).map((u: any) => `${u.name} (×${num(u.mult, 4)})${u.rack ? " @" + u.rack : ""}`).join(" • ")}</td>
                  <td className="px-3 py-2 text-xs text-rose-700">{(r.issues || []).join("; ")}</td>
                </tr>
              ))}
            </Table>
          </>
        )}
      </Card>
      <p className="text-xs text-slate-500">Baris kuning: ada override FEFO, lebih dari 30% kode label diketik (bukan di-scan), jumlah item diinput tanpa scan tiap item (scan dus tetap wajib), atau rak diubah langsung dari master item / web tanpa scan, disesuaikan otomatis oleh sistem, atau barang keluar melebihi isi rak (diambil dari luar rak). Perlu dicek dengan opname rak oleh petugas lain.</p>
    </Page>
  );
}
