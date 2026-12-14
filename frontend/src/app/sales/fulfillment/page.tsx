"use client";

import React, { useEffect, useState } from "react";
import Link from "next/link";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  RefreshCw, Truck, PencilLine, Unlock, X, Settings, Ban, Layers, History, AlertTriangle, Clock, UserCheck, Package,
} from "lucide-react";
import { api, formatCurrency, formatDate } from "@/lib/api";
import { fmtWeight, WeightText } from "@/components/common/Weight";
import { FF_LABEL, FfModal as Modal, ffErrMsg as errMsg } from "@/components/sales/FulfillmentShared";

/**
 * Monitor alur Picking & Pengecekan PBF (Admin).
 * Faktur/SO yang diproses masuk antrian → picker READY mengambil (siapa cepat dia dapat) → scan di HP →
 * checker READY mengambil → verifikasi, tolak per item / setuju → stok & jurnal dibukukan → menu Pengiriman.
 */

interface Row {
  id: string;
  invoice_no: string;
  date: string;
  customer_id: string | null;
  customer_name: string;
  fulfillment_status: string;
  fulfillment_note: string;
  picker_name: string;
  checker_name: string;
  item_count: number;
  total_weight: number;
  weight_missing: number;
  total_amount: number;
  created_at: string;
  pick_started_at: string | null;
  pick_limit_min: number;
  overdue: boolean;
  rejected_count: number;
  pending_cancels: number;
  ship_group_id: string | null;
  ship_group_no: string;
  first_rack: string;
  assigned_picker_id: string | null;
  assigned_picker_name: string;
  assigned_at: string | null;
}

interface Pick { id: string; batch_number: string; expired_date: string; qty: number; user_name: string }
interface Line {
  sale_item_id: string;
  product_code: string;
  product_name: string;
  rack: string;
  unit_name: string;
  unit_weight: number;
  qty: number;
  picked_qty: number;
  checked_qty: number;
  check_status: string;
  check_note: string;
  picks: Pick[];
  checks: Pick[];
}
interface Cancel {
  id: string; product_name: string; qty: number; unit_name: string; reason: string; status: string;
  picked_qty: number; cancelled_by_name: string; ack_at: string | null; ack_by_name: string; returned_at: string | null; created_at: string;
}
interface GroupSale { id: string; invoice_no: string; fulfillment_status: string; picker_name: string; checker_name: string; item_count: number }
interface Detail {
  id: string; invoice_no: string; customer_name: string; customer_address: string; fulfillment_status: string; fulfillment_note: string;
  picker_name: string; checker_name: string; pick_started_at: string | null; picked_at: string | null; checked_at: string | null;
  pick_limit_min: number; lines: Line[]; ship_group_id: string | null; ship_group_no: string; group_sales: GroupSale[] | null;
  cancellations: Cancel[] | null; status: string; total_weight: number; weight_missing: number;
}
interface Worker { user_id: string; name: string; role: string; is_ready: boolean; last_seen_at: string | null; task_no: string }
interface Setting {
  enabled: boolean; is_pbf: boolean; pick_min_small: number; pick_min_medium: number; pick_min_large: number; claim_warn_min: number; fleet: string[];
}

const LOG_LABEL: Record<string, string> = {
  CLAIM: "Ambil nota", RELEASE: "Serahkan / lepas tugas", SEND_REVISION: "Kirim revisi ke picker", REJECT_ITEM: "Tolak item", EDIT_ITEM: "Faktur diubah Admin", REVISE_QTY: "Qty direvisi Admin", CANCEL_ACK_CHECK: "Checker konfirmasi item batal",
  UNREJECT_ITEM: "Batal tolak item", PROBLEM: "Catatan masalah", CANCEL_ITEM: "Item dibatalkan Admin", CANCEL_ACK: "Picker konfirmasi baca",
  RETURN_RACK: "Dikembalikan ke rak", OVERDUE: "Melewati batas waktu", CLAIM_LATE: "Belum diambil picker", SHIP_GROUP: "Digabung kirim",
  SHIP: "Dikirim", FINISH: "Selesai",
};

const fmtTime = (s?: string | null) => (s ? new Date(s).toLocaleString("id-ID", { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" }) : "-");

function useNow(ms = 15000) {
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), ms);
    return () => clearInterval(t);
  }, [ms]);
  return now;
}

export default function FulfillmentMonitorPage() {
  const qc = useQueryClient();
  const now = useNow();
  const [filter, setFilter] = useState("SEMUA");
  const [detailId, setDetailId] = useState<string | null>(null);
  const [assignRow, setAssignRow] = useState<Row | null>(null);
  const [showSetting, setShowSetting] = useState(false);
  const [flash, setFlash] = useState<{ ok: boolean; text: string } | null>(null);

  const { data: rows = [], isFetching, refetch } = useQuery<Row[]>({
    queryKey: ["fulfillment-queue"],
    queryFn: async () => (await api.get("/fulfillment/queue?stage=ALL")).data?.data || [],
    refetchInterval: 15000,
  });
  const { data: workers = [] } = useQuery<Worker[]>({
    queryKey: ["fulfillment-workers"],
    queryFn: async () => (await api.get("/fulfillment/workers")).data?.data || [],
    refetchInterval: 20000,
  });
  const { data: setting } = useQuery<Setting>({
    queryKey: ["fulfillment-setting"],
    queryFn: async () => (await api.get("/fulfillment/settings")).data?.data,
  });

  useEffect(() => {
    const h = () => { refetch(); qc.invalidateQueries({ queryKey: ["fulfillment-workers"] }); };
    window.addEventListener("ff-web-event", h);
    return () => window.removeEventListener("ff-web-event", h);
  }, [qc, refetch]);

  const toggle = async () => {
    if (!setting) return;
    const next = !setting.enabled;
    if (!confirm(next
      ? "Aktifkan alur picking? Faktur penjualan baru tidak langsung memotong stok; stok & jurnal dibukukan setelah lulus cek di HP."
      : "Matikan alur picking? Faktur penjualan baru langsung memotong stok & jurnal seperti sebelumnya. Nota yang sedang berjalan tetap diselesaikan lewat HP.")) return;
    try {
      await api.put("/fulfillment/settings", { enabled: next });
      qc.invalidateQueries({ queryKey: ["fulfillment-setting"] });
    } catch (e) {
      setFlash({ ok: false, text: errMsg(e) });
    }
  };

  const release = async (r: Row) => {
    const stage = r.fulfillment_status === "PICKING" ? "PICK" : "CHECK";
    if (!confirm(`Lepas paksa nota ${r.invoice_no} dari ${stage === "PICK" ? r.picker_name : r.checker_name}? Hasil scan tahap ini dihapus dan nota kembali ke antrian.`)) return;
    try {
      const res = await api.post(`/fulfillment/${r.id}/release`, { stage });
      setFlash({ ok: true, text: res.data?.message || "Nota dikembalikan ke antrian" });
      refetch();
    } catch (e) {
      setFlash({ ok: false, text: errMsg(e) });
    }
  };

  const counts = rows.reduce<Record<string, number>>((m, r) => ({ ...m, [r.fulfillment_status]: (m[r.fulfillment_status] || 0) + 1 }), {});
  const overdueCount = rows.filter((r) => r.overdue).length;
  const shown = filter === "SEMUA" ? rows : filter === "TERLAMBAT" ? rows.filter((r) => r.overdue) : rows.filter((r) => r.fulfillment_status === filter);
  const pickers = workers.filter((w) => w.role === "PICKER");
  const checkers = workers.filter((w) => w.role === "CHECKER");

  return (
    <div className="p-4 space-y-3 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-base font-bold text-slate-800">Picking & Pengecekan Nota</h1>
          <p className="text-slate-500">Petugas READY mengambil nota di HP (siapa cepat dia dapat). Stok & jurnal dibukukan saat checker setuju.</p>
        </div>
        <div className="flex items-center gap-2">
          {setting?.is_pbf && (
            <label className="flex items-center gap-2 px-2.5 h-7 border border-slate-300 rounded bg-white cursor-pointer">
              <input type="checkbox" checked={!!setting.enabled} onChange={toggle} />
              Alur picking aktif
            </label>
          )}
          <button onClick={() => setShowSetting(true)} className="h-7 px-3 border border-slate-300 rounded bg-white inline-flex items-center gap-1.5 hover:bg-slate-50">
            <Settings className="w-3.5 h-3.5" /> Pengaturan
          </button>
          <Link href="/sales/shipping" className="h-7 px-3 rounded bg-emerald-600 text-white inline-flex items-center gap-1.5 hover:bg-emerald-700">
            <Truck className="w-3.5 h-3.5" /> Pengiriman ({counts.SIAP_KIRIM || 0})
          </Link>
          <button onClick={() => refetch()} className="h-7 px-3 border border-slate-300 rounded bg-white inline-flex items-center gap-1.5 hover:bg-slate-50">
            <RefreshCw className={"w-3.5 h-3.5 " + (isFetching ? "animate-spin" : "")} /> Muat Ulang
          </button>
        </div>
      </div>

      {flash && (
        <div className={"px-3 py-2 rounded border flex justify-between " + (flash.ok ? "bg-emerald-50 border-emerald-200 text-emerald-800" : "bg-rose-50 border-rose-200 text-rose-700")}>
          <span>{flash.text}</span>
          <button onClick={() => setFlash(null)}><X className="w-3.5 h-3.5" /></button>
        </div>
      )}

      {/* Petugas */}
      <div className="grid md:grid-cols-2 gap-2">
        {[{ title: "Picker (Gudang)", list: pickers }, { title: "Checker", list: checkers }].map((g) => (
          <div key={g.title} className="bg-white border border-slate-200 rounded p-2.5">
            <div className="flex items-center justify-between mb-1.5">
              <span className="font-semibold text-slate-700 inline-flex items-center gap-1.5"><UserCheck className="w-3.5 h-3.5" /> {g.title}</span>
              <span className="text-slate-500">{g.list.filter((w) => w.is_ready).length} READY dari {g.list.length}</span>
            </div>
            <div className="flex flex-wrap gap-1.5">
              {g.list.length === 0 && <span className="text-slate-400">Belum ada akun dengan role ini.</span>}
              {g.list.map((w) => (
                <span key={w.user_id} title={w.last_seen_at ? `Aktif terakhir ${fmtTime(w.last_seen_at)}` : ""}
                  className={"px-2 py-1 rounded-full border inline-flex items-center gap-1.5 " + (w.is_ready ? "bg-emerald-50 border-emerald-200 text-emerald-800" : "bg-slate-50 border-slate-200 text-slate-500")}>
                  <span className={"w-2 h-2 rounded-full " + (w.is_ready ? "bg-emerald-500" : "bg-slate-300")} />
                  {w.name}
                  {w.task_no ? <b className="text-sky-700">· {w.task_no}</b> : w.is_ready ? <span className="text-emerald-600">· kosong</span> : <span>· off</span>}
                </span>
              ))}
            </div>
          </div>
        ))}
      </div>

      <div className="flex flex-wrap gap-1.5">
        {["SEMUA", ...Object.keys(FF_LABEL)].map((k) => (
          <button key={k} onClick={() => setFilter(k)}
            className={"h-7 px-2.5 rounded border " + (filter === k ? "bg-slate-800 text-white border-slate-800" : "bg-white border-slate-300 text-slate-700 hover:bg-slate-50")}>
            {k === "SEMUA" ? `Semua (${rows.length})` : `${FF_LABEL[k].text} (${counts[k] || 0})`}
          </button>
        ))}
        {overdueCount > 0 && (
          <button onClick={() => setFilter("TERLAMBAT")}
            className={"h-7 px-2.5 rounded border inline-flex items-center gap-1 " + (filter === "TERLAMBAT" ? "bg-rose-600 text-white border-rose-600" : "bg-rose-50 border-rose-300 text-rose-700")}>
            <AlertTriangle className="w-3.5 h-3.5" /> Terlambat ({overdueCount})
          </button>
        )}
      </div>

      <div className="bg-white border border-slate-200 rounded overflow-auto">
        <table className="w-full border-collapse">
          <thead className="bg-slate-50 text-slate-700">
            <tr>
              <th className="px-2 py-2 text-left">No. Faktur</th>
              <th className="px-2 py-2 text-left">Pelanggan</th>
              <th className="px-2 py-2 text-right">Item</th>
              <th className="px-2 py-2 text-right">Berat</th>
              <th className="px-2 py-2 text-right">Total</th>
              <th className="px-2 py-2 text-center">Status</th>
              <th className="px-2 py-2 text-left">Picker</th>
              <th className="px-2 py-2 text-left">Checker</th>
              <th className="px-2 py-2 text-left">Waktu</th>
              <th className="px-2 py-2 text-left">Catatan</th>
              <th className="px-2 py-2 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {shown.length === 0 && (
              <tr><td colSpan={11} className="px-2 py-6 text-center text-slate-400">Tidak ada nota dalam alur picking.</td></tr>
            )}
            {shown.map((r) => {
              const lb = FF_LABEL[r.fulfillment_status] || { text: r.fulfillment_status, tone: "bg-slate-100" };
              const elapsed = r.pick_started_at && r.fulfillment_status === "PICKING" ? Math.floor((now - new Date(r.pick_started_at).getTime()) / 60000) : null;
              const waitMin = r.fulfillment_status === "MENUNGGU_PICKING" ? Math.floor((now - new Date(r.created_at).getTime()) / 60000) : null;
              return (
                <tr key={r.id} className={r.overdue ? "bg-rose-50/60" : "hover:bg-slate-50"}>
                  <td className="px-2 py-1.5 font-semibold whitespace-nowrap">
                    <button className="text-sky-700 hover:underline" onClick={() => setDetailId(r.id)}>{r.invoice_no}</button>
                    <div className="text-[10px] text-slate-400 font-normal">{formatDate(r.date)}{r.first_rack ? ` · Rak ${r.first_rack}` : ""}</div>
                    {r.ship_group_no && <span className="mt-0.5 inline-flex items-center gap-1 px-1.5 rounded bg-fuchsia-100 text-fuchsia-800 text-[10px] font-semibold"><Layers className="w-2.5 h-2.5" />{r.ship_group_no}</span>}
                  </td>
                  <td className="px-2 py-1.5">{r.customer_name}</td>
                  <td className="px-2 py-1.5 text-right">{r.item_count}</td>
                  <td className="px-2 py-1.5 text-right"><WeightText total={r.total_weight} missing={r.weight_missing} /></td>
                  <td className="px-2 py-1.5 text-right">{formatCurrency(r.total_amount)}</td>
                  <td className="px-2 py-1.5 text-center"><span className={"px-1.5 py-0.5 rounded font-semibold whitespace-nowrap " + lb.tone}>{lb.text}</span></td>
                  <td className="px-2 py-1.5">
                    {r.picker_name || (r.assigned_picker_name ? "" : "-")}
                    {r.fulfillment_status === "MENUNGGU_PICKING" && r.assigned_picker_name && (
                      <div className="text-indigo-700 font-semibold whitespace-nowrap">
                        → {r.assigned_picker_name}
                        {r.assigned_at && setting && (
                          <span className="font-normal text-slate-500"> · sisa {Math.max(0, setting.claim_warn_min * 60 - Math.floor((now - new Date(r.assigned_at).getTime()) / 1000)) >= 60
                            ? Math.ceil((setting.claim_warn_min * 60 - (now - new Date(r.assigned_at).getTime()) / 1000) / 60) + " mnt"
                            : "<1 mnt"}</span>
                        )}
                      </div>
                    )}
                  </td>
                  <td className="px-2 py-1.5">{r.checker_name || "-"}</td>
                  <td className="px-2 py-1.5 whitespace-nowrap">
                    {elapsed !== null && (
                      <span className={"inline-flex items-center gap-1 font-semibold " + (r.overdue ? "text-rose-700" : "text-slate-700")}>
                        <Clock className="w-3 h-3" /> {elapsed}/{r.pick_limit_min} mnt
                      </span>
                    )}
                    {waitMin !== null && <span className="text-slate-500">antri {waitMin} mnt</span>}
                  </td>
                  <td className="px-2 py-1.5 max-w-[260px]">
                    {r.rejected_count > 0 && <div className="text-rose-700 font-semibold">{r.rejected_count} item ditolak checker</div>}
                    {r.pending_cancels > 0 && <div className="text-rose-700 font-semibold">{r.pending_cancels} item batal belum dikonfirmasi</div>}
                    <div className="text-amber-700">{r.fulfillment_note}</div>
                  </td>
                  <td className="px-2 py-1.5 text-right whitespace-nowrap space-x-1">
                    {r.fulfillment_status === "PERLU_REVISI" && (
                      <button onClick={() => setDetailId(r.id)} className="h-6 px-2 rounded bg-amber-500 text-white inline-flex items-center gap-1 hover:bg-amber-600">
                        <PencilLine className="w-3 h-3" /> Revisi Qty
                      </button>
                    )}
                    {r.fulfillment_status === "MENUNGGU_PICKING" && (
                      <button onClick={() => setAssignRow(r)} title="Tunjuk picker READY (opsional). Tidak diambil dalam batas waktu → kembali ke antrian umum"
                        className="h-6 px-2 rounded bg-indigo-600 text-white inline-flex items-center gap-1 hover:bg-indigo-700">
                        <UserCheck className="w-3 h-3" /> {r.assigned_picker_name ? "Ganti" : "Tugaskan"}
                      </button>
                    )}
                    {(r.fulfillment_status === "PICKING" || r.fulfillment_status === "CEK") && (
                      <button onClick={() => release(r)} className="h-6 px-2 rounded border border-slate-300 inline-flex items-center gap-1 hover:bg-slate-100">
                        <Unlock className="w-3 h-3" /> Lepas
                      </button>
                    )}
                    <button onClick={() => setDetailId(r.id)} className="h-6 px-2 rounded border border-slate-300 inline-flex items-center gap-1 hover:bg-slate-100">
                      Detail
                    </button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>

      {detailId && (
        <DetailModal id={detailId} onClose={() => setDetailId(null)}
          onSaved={(m) => { setFlash({ ok: true, text: m }); refetch(); }} />
      )}
      {assignRow && (
        <AssignModal row={assignRow} workers={workers} limit={setting?.claim_warn_min || 3} onClose={() => setAssignRow(null)}
          onDone={(m) => { setFlash({ ok: true, text: m }); setAssignRow(null); refetch(); qc.invalidateQueries({ queryKey: ["fulfillment-workers"] }); }} />
      )}
      {showSetting && setting && (
        <SettingModal setting={setting} onClose={() => setShowSetting(false)}
          onDone={(m) => { setFlash({ ok: true, text: m }); setShowSetting(false); qc.invalidateQueries({ queryKey: ["fulfillment-setting"] }); refetch(); }} />
      )}
    </div>
  );
}

const CANCEL_STATUS: Record<string, { text: string; tone: string }> = {
  MENUNGGU_BACA: { text: "Menunggu picker membaca", tone: "bg-rose-100 text-rose-800" },
  KEMBALI_RAK: { text: "Wajib dikembalikan ke rak", tone: "bg-amber-100 text-amber-800" },
  SELESAI: { text: "Selesai", tone: "bg-emerald-100 text-emerald-800" },
};

function DetailModal({ id, onClose, onSaved }: { id: string; onClose: () => void; onSaved: (msg: string) => void }) {
  const qc = useQueryClient();
  const { data, isLoading, refetch } = useQuery<Detail>({
    queryKey: ["fulfillment-detail", id],
    queryFn: async () => (await api.get(`/fulfillment/${id}`)).data?.data,
    refetchInterval: 10000,
  });
  const { data: logs = [] } = useQuery<any[]>({
    queryKey: ["fulfillment-logs", id],
    queryFn: async () => (await api.get(`/fulfillment/${id}/logs`)).data?.data || [],
    refetchInterval: 10000,
  });
  const { data: allCancels = [] } = useQuery<Cancel[]>({
    queryKey: ["fulfillment-cancels", id],
    queryFn: async () => (await api.get(`/fulfillment/cancellations?sale_id=${id}`)).data?.data || [],
    refetchInterval: 10000,
  });
  const [tab, setTab] = useState<"item" | "batal" | "riwayat">("item");
  const [qty, setQty] = useState<Record<string, string>>({});
  const [note, setNote] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const canRevise = data?.fulfillment_status === "PERLU_REVISI" || data?.fulfillment_status === "MENUNGGU_PICKING";
  const canCancel = !!data && !["DIKIRIM", "SELESAI", "DITERIMA", "CANCELLED"].includes(data.status);

  const after = (m: string) => {
    onSaved(m);
    setQty({}); setNote(""); setErr("");
    refetch();
    qc.invalidateQueries({ queryKey: ["fulfillment-logs", id] });
    qc.invalidateQueries({ queryKey: ["fulfillment-cancels", id] });
  };

  const saveRevise = async () => {
    if (!data) return;
    const items = data.lines
      .filter((l) => qty[l.sale_item_id] !== undefined && qty[l.sale_item_id] !== "")
      .map((l) => ({ sale_item_id: l.sale_item_id, qty: Number(qty[l.sale_item_id]) }));
    if (items.length === 0) return setErr("Ubah minimal satu qty");
    if (items.some((i) => isNaN(i.qty) || i.qty < 0)) return setErr("Qty tidak valid");
    setBusy(true);
    try {
      const res = await api.put(`/fulfillment/${id}/revise`, { items, note });
      after(res.data?.message || "Nota direvisi");
    } catch (e) {
      setErr(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const ungroup = async () => {
    if (!data?.ship_group_id || !confirm(`Keluarkan ${data.invoice_no} dari grup ${data.ship_group_no}? Invoice akan dikirim terpisah.`)) return;
    try {
      const res = await api.delete(`/fulfillment/ship-groups/${data.ship_group_id}/sales/${id}`);
      after(res.data?.message || "Dikeluarkan dari grup");
    } catch (e) {
      setErr(errMsg(e));
    }
  };

  const lb = data ? FF_LABEL[data.fulfillment_status] : null;
  return (
    <Modal wide onClose={onClose}
      title={data ? <span className="inline-flex items-center gap-2">{data.invoice_no} — {data.customer_name} {lb && <span className={"px-1.5 py-0.5 rounded text-[11px] " + lb.tone}>{lb.text}</span>}</span> : "Detail Nota"}
      footer={
        <>
          <button onClick={onClose} className="h-7 px-3 border border-slate-300 rounded text-slate-600 hover:bg-slate-100">Tutup</button>
          {tab === "item" && canRevise && (
            <button onClick={saveRevise} disabled={busy} className="h-7 px-3 bg-amber-500 text-white rounded font-semibold hover:bg-amber-600 disabled:opacity-50">
              {busy ? "Menyimpan..." : "Simpan Revisi Qty"}
            </button>
          )}
          {canCancel && (
            <a href={`/sales/invoices/${id}/edit`} className="h-7 px-3 border border-rose-300 text-rose-700 rounded font-semibold hover:bg-rose-50 inline-flex items-center gap-1" title="Batal item / invoice dilakukan di menu Penjualan">
              <Ban className="w-3.5 h-3.5" /> Batal di menu Penjualan
            </a>
          )}
        </>
      }>
      {isLoading && <div className="text-slate-400">Memuat...</div>}
      {data && (
        <>
          <div className="grid md:grid-cols-4 gap-2">
            <Info label="Picker" value={data.picker_name || "-"} sub={data.pick_started_at ? `mulai ${fmtTime(data.pick_started_at)} · batas ${data.pick_limit_min} mnt` : ""} />
            <Info label="Selesai picking" value={fmtTime(data.picked_at)} />
            <Info label="Checker" value={data.checker_name || "-"} />
            <Info label="Lulus cek" value={fmtTime(data.checked_at)} />
          </div>
          <div>Total berat: <b><WeightText total={data.total_weight} missing={data.weight_missing} /></b></div>
          {data.fulfillment_note && <div className="px-3 py-2 rounded bg-amber-50 border border-amber-200 text-amber-800">{data.fulfillment_note}</div>}
          {data.ship_group_no && (
            <div className="px-3 py-2 rounded bg-fuchsia-50 border border-fuchsia-200 text-fuchsia-900">
              <div className="flex justify-between items-center">
                <b className="inline-flex items-center gap-1"><Layers className="w-3.5 h-3.5" /> Grup Kirim {data.ship_group_no}: 1 Surat Jalan & 1 label, nomor invoice tetap terpisah</b>
                {canCancel && <button onClick={ungroup} className="h-6 px-2 rounded border border-fuchsia-300 hover:bg-fuchsia-100">Keluarkan dari grup</button>}
              </div>
              <div className="mt-1 flex flex-wrap gap-1.5">
                {(data.group_sales || []).map((g) => (
                  <span key={g.id} className="px-2 py-0.5 rounded bg-white border border-fuchsia-200">
                    {g.invoice_no} · {FF_LABEL[g.fulfillment_status]?.text || g.fulfillment_status} · {g.item_count} item{g.picker_name ? ` · ${g.picker_name}` : ""}
                  </span>
                ))}
              </div>
            </div>
          )}

          <div className="flex gap-1 border-b border-slate-200">
            {([["item", `Item (${data.lines.length})`], ["batal", `Item Dibatalkan (${allCancels.length})`], ["riwayat", `Riwayat (${logs.length})`]] as const).map(([k, t]) => (
              <button key={k} onClick={() => setTab(k)} className={"px-3 py-1.5 -mb-px border-b-2 " + (tab === k ? "border-sky-600 text-sky-700 font-semibold" : "border-transparent text-slate-500")}>{t}</button>
            ))}
          </div>

          {tab === "item" && (
            <>
              <table className="w-full border-collapse">
                <thead className="bg-slate-50 text-slate-700">
                  <tr>
                    <th className="px-2 py-1.5 text-left border border-slate-200">Rak</th>
                    <th className="px-2 py-1.5 text-left border border-slate-200">Obat</th>
                    <th className="px-2 py-1.5 text-right border border-slate-200">Qty Nota</th>
                    <th className="px-2 py-1.5 text-right border border-slate-200">Dipick</th>
                    <th className="px-2 py-1.5 text-right border border-slate-200">Dicek</th>
                    <th className="px-2 py-1.5 text-left border border-slate-200">Batch / ED hasil scan</th>
                    {canRevise && <th className="px-2 py-1.5 text-right border border-slate-200">Qty Baru</th>}
                  </tr>
                </thead>
                <tbody>
                  {data.lines.map((l) => (
                    <tr key={l.sale_item_id} className={l.check_status === "DITOLAK" ? "bg-amber-50" : ""}>
                      <td className="px-2 py-1 border border-slate-200 font-mono">{l.rack || "-"}</td>
                      <td className="px-2 py-1 border border-slate-200">
                        {l.product_name}<div className="text-[10px] text-slate-400">{l.product_code}</div>
                        {l.check_status === "DITOLAK" && <div className="text-[11px] text-rose-700 font-semibold">Ditolak checker: {l.check_note || "-"}</div>}
                        {l.check_status === "REVISI" && <div className="text-[11px] text-sky-700 font-semibold">Sudah diperbaiki picker, cek ulang</div>}
                      </td>
                      <td className="px-2 py-1 border border-slate-200 text-right whitespace-nowrap">{Number(l.qty)} {l.unit_name}<div className="text-[10px] text-slate-400">{Number(l.unit_weight) > 0 ? fmtWeight(Number(l.qty) * Number(l.unit_weight)) : "berat belum diisi"}</div></td>
                      <td className={"px-2 py-1 border border-slate-200 text-right " + (Number(l.picked_qty) < Number(l.qty) ? "text-amber-700 font-semibold" : "")}>{Number(l.picked_qty)}</td>
                      <td className="px-2 py-1 border border-slate-200 text-right">{Number(l.checked_qty)}</td>
                      <td className="px-2 py-1 border border-slate-200">
                        {l.picks.map((p) => `${p.batch_number}${p.expired_date ? " ED " + formatDate(p.expired_date) : ""} (${Number(p.qty)})`).join(", ") || "-"}
                      </td>
                      {canRevise && (
                        <td className="px-2 py-1 border border-slate-200 text-right">
                          <input type="number" min={0} step="any" placeholder={String(Number(l.qty))}
                            className="w-20 h-6 px-1.5 border border-slate-300 rounded text-right"
                            value={qty[l.sale_item_id] ?? ""} onChange={(e) => setQty((q) => ({ ...q, [l.sale_item_id]: e.target.value }))} />
                        </td>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
              {canRevise && (
                <div className="space-y-1">
                  <p className="text-slate-500">Revisi Qty: isi hanya baris yang diubah (0 = baris dihapus). Total faktur dihitung ulang, nota kembali ke picker.</p>
                  <input className="w-full h-7 px-2 border border-slate-300 rounded" placeholder="Catatan revisi (opsional)" value={note} onChange={(e) => setNote(e.target.value)} />
                </div>
              )}
            </>
          )}

          {tab === "batal" && (
            <table className="w-full border-collapse">
              <thead className="bg-slate-50 text-slate-700">
                <tr>
                  <th className="px-2 py-1.5 text-left border border-slate-200">Obat</th>
                  <th className="px-2 py-1.5 text-right border border-slate-200">Qty</th>
                  <th className="px-2 py-1.5 text-left border border-slate-200">Alasan</th>
                  <th className="px-2 py-1.5 text-left border border-slate-200">Dibatalkan</th>
                  <th className="px-2 py-1.5 text-left border border-slate-200">Dibaca picker</th>
                  <th className="px-2 py-1.5 text-left border border-slate-200">Kembali rak</th>
                  <th className="px-2 py-1.5 text-center border border-slate-200">Status</th>
                </tr>
              </thead>
              <tbody>
                {allCancels.length === 0 && <tr><td colSpan={7} className="px-2 py-4 text-center text-slate-400">Belum ada item dibatalkan.</td></tr>}
                {allCancels.map((c) => {
                  const st = CANCEL_STATUS[c.status] || { text: c.status, tone: "bg-slate-100" };
                  return (
                    <tr key={c.id}>
                      <td className="px-2 py-1 border border-slate-200">{c.product_name}</td>
                      <td className="px-2 py-1 border border-slate-200 text-right whitespace-nowrap">{Number(c.qty)} {c.unit_name}{Number(c.picked_qty) > 0 && <div className="text-[10px] text-amber-700">terlanjur diambil {Number(c.picked_qty)}</div>}</td>
                      <td className="px-2 py-1 border border-slate-200">{c.reason}</td>
                      <td className="px-2 py-1 border border-slate-200">{c.cancelled_by_name}<div className="text-[10px] text-slate-400">{fmtTime(c.created_at)}</div></td>
                      <td className="px-2 py-1 border border-slate-200">{c.ack_at ? <>{c.ack_by_name}<div className="text-[10px] text-slate-400">{fmtTime(c.ack_at)}</div></> : <span className="text-rose-600">belum</span>}</td>
                      <td className="px-2 py-1 border border-slate-200">{c.returned_at ? fmtTime(c.returned_at) : Number(c.picked_qty) > 0 ? <span className="text-amber-700">belum</span> : "-"}</td>
                      <td className="px-2 py-1 border border-slate-200 text-center"><span className={"px-1.5 py-0.5 rounded " + st.tone}>{st.text}</span></td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}

          {tab === "riwayat" && (
            <div className="space-y-1">
              {logs.length === 0 && <div className="text-slate-400">Belum ada riwayat.</div>}
              {logs.map((g) => (
                <div key={g.id} className="flex gap-2 px-2 py-1.5 rounded border border-slate-100">
                  <History className="w-3.5 h-3.5 text-slate-400 mt-0.5 shrink-0" />
                  <div className="flex-1">
                    <b>{LOG_LABEL[g.action] || g.action}</b>
                    {g.product_name && <> · {g.product_name}{g.batch_number ? ` (${g.batch_number})` : ""}</>}
                    {g.note && <div className="text-slate-600">{g.note}</div>}
                  </div>
                  <div className="text-right text-slate-500 whitespace-nowrap">{g.user_name || "Sistem"}<div className="text-[10px]">{fmtTime(g.created_at)}</div></div>
                </div>
              ))}
            </div>
          )}
        </>
      )}
      {err && <div className="px-3 py-2 rounded bg-rose-50 border border-rose-200 text-rose-700">{err}</div>}
    </Modal>
  );
}

function Info({ label, value, sub }: { label: string; value: string; sub?: string }) {
  return (
    <div className="px-2.5 py-1.5 rounded border border-slate-200 bg-slate-50">
      <div className="text-[10px] text-slate-500">{label}</div>
      <div className="font-semibold text-slate-800">{value}</div>
      {sub && <div className="text-[10px] text-slate-500">{sub}</div>}
    </div>
  );
}

function SettingModal({ setting, onClose, onDone }: { setting: Setting; onClose: () => void; onDone: (m: string) => void }) {
  const [f, setF] = useState({
    small: String(setting.pick_min_small), medium: String(setting.pick_min_medium), large: String(setting.pick_min_large),
    warn: String(setting.claim_warn_min), fleet: (setting.fleet || []).join("\n"),
  });
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const save = async () => {
    const nums = [f.small, f.medium, f.large, f.warn].map(Number);
    if (nums.some((n) => !Number.isInteger(n) || n < 1 || n > 240)) return setErr("Menit harus angka bulat 1–240");
    const fleet = f.fleet.split("\n").map((s) => s.trim()).filter(Boolean);
    if (fleet.length === 0) return setErr("Isi minimal satu nama ekspedisi");
    setBusy(true);
    try {
      await api.put("/fulfillment/settings", { pick_min_small: nums[0], pick_min_medium: nums[1], pick_min_large: nums[2], claim_warn_min: nums[3], fleet });
      onDone("Pengaturan disimpan");
    } catch (e) {
      setErr(errMsg(e));
    } finally {
      setBusy(false);
    }
  };
  const field = (k: keyof typeof f, label: string) => (
    <label className="flex items-center justify-between gap-2">
      <span>{label}</span>
      <span className="inline-flex items-center gap-1"><input type="number" min={1} max={240} className="w-16 h-7 px-2 border border-slate-300 rounded text-right" value={f[k]} onChange={(e) => setF({ ...f, [k]: e.target.value })} /> menit</span>
    </label>
  );
  return (
    <Modal title="Pengaturan Picking & Pengiriman" onClose={onClose}
      footer={<>
        <button onClick={onClose} className="h-7 px-3 border border-slate-300 rounded text-slate-600 hover:bg-slate-100">Batal</button>
        <button onClick={save} disabled={busy} className="h-7 px-3 bg-sky-600 text-white rounded font-semibold hover:bg-sky-700 disabled:opacity-50">{busy ? "Menyimpan..." : "Simpan"}</button>
      </>}>
      <div className="space-y-2">
        <b className="text-slate-700 inline-flex items-center gap-1"><Clock className="w-3.5 h-3.5" /> Batas waktu picking (lewat batas → peringatan ke Admin)</b>
        {field("small", "Nota kecil (kurang dari 10 item)")}
        {field("medium", "Nota sedang (10–20 item)")}
        {field("large", "Nota besar (lebih dari 20 item)")}
        {field("warn", "Batas ambil tugas (yang ditunjuk Admin tidak diambil → kembali ke antrian; tanpa penunjukan → peringatan)")}
      </div>
      <div className="space-y-1">
        <b className="text-slate-700 inline-flex items-center gap-1"><Package className="w-3.5 h-3.5" /> Nama ekspedisi, muncul sebagai saran saat Kirim (satu per baris)</b>
        <textarea rows={5} className="w-full px-2 py-1.5 border border-slate-300 rounded" value={f.fleet} onChange={(e) => setF({ ...f, fleet: e.target.value })} />
      </div>
      {err && <div className="px-3 py-2 rounded bg-rose-50 border border-rose-200 text-rose-700">{err}</div>}
    </Modal>
  );
}

function AssignModal({ row, workers, limit, onClose, onDone }: {
  row: Row; workers: Worker[]; limit: number; onClose: () => void; onDone: (m: string) => void;
}) {
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const pickers = workers.filter((w) => w.role === "PICKER");
  const assign = async (userId: string | null) => {
    setBusy(true);
    setErr("");
    try {
      const res = await api.post(`/fulfillment/${row.id}/assign`, { user_id: userId });
      onDone(res.data?.message || "Tersimpan");
    } catch (e) {
      setErr(errMsg(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal title={`Tugaskan Picker — ${row.invoice_no}`} onClose={onClose}
      footer={<>
        {row.assigned_picker_name && (
          <button onClick={() => assign(null)} disabled={busy} className="h-7 px-3 border border-slate-300 rounded text-slate-700 hover:bg-slate-100 mr-auto">
            Batalkan penunjukan (siapa cepat dia dapat)
          </button>
        )}
        <button onClick={onClose} className="h-7 px-3 border border-slate-300 rounded text-slate-600 hover:bg-slate-100">Tutup</button>
      </>}>
      <p className="text-slate-600">
        {row.customer_name} · {row.item_count} item. Picker yang ditunjuk mendapat notifikasi khusus. Bila <b>tidak diambil dalam {limit} menit</b>,
        nota otomatis kembali ke antrian umum (siapa cepat dia dapat). Tanpa penunjukan, semua picker READY bisa mengambil.
      </p>
      <div className="space-y-1.5">
        {pickers.length === 0 && <div className="text-slate-400">Belum ada akun picker.</div>}
        {pickers.map((w) => {
          const free = w.is_ready && !w.task_no;
          const cur = row.assigned_picker_id === w.user_id;
          return (
            <button key={w.user_id} disabled={!free || busy || cur} onClick={() => assign(w.user_id)}
              className={"w-full flex items-center gap-2 px-3 py-2 rounded border text-left " + (cur ? "border-indigo-400 bg-indigo-50" : free ? "border-slate-200 hover:border-indigo-400 hover:bg-indigo-50" : "border-slate-100 bg-slate-50 text-slate-400 cursor-not-allowed")}>
              <span className={"w-2.5 h-2.5 rounded-full " + (w.is_ready ? "bg-emerald-500" : "bg-slate-300")} />
              <span className="flex-1 font-semibold">{w.name}</span>
              <span className="text-[11px]">{cur ? "Sedang ditunjuk" : !w.is_ready ? "OFF" : w.task_no ? `Mengerjakan ${w.task_no}` : "READY · kosong"}</span>
            </button>
          );
        })}
      </div>
      {err && <div className="px-3 py-2 rounded bg-rose-50 border border-rose-200 text-rose-700">{err}</div>}
    </Modal>
  );
}
