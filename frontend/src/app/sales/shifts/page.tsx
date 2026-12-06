"use client";

import React, { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { LockKeyhole, Printer, Unlock } from "lucide-react";
import { api } from "@/lib/api";
import { btn, Card, dt, errMsg, esc, Field, inputCls, Modal, monthStart, Notice, Page, printHTML, rp, Stat, Table, today } from "@/components/pharma-ui";

interface Shift {
  id: string;
  shift_no: string;
  opened_at: string;
  closed_at?: string;
  opening_cash: number;
  cash_sales: number;
  non_cash_sales: number;
  tx_count: number;
  expected_cash: number;
  counted_cash: number;
  difference: number;
  deposited_to: string;
  status: string;
  notes: string;
  user?: { username: string; full_name?: string };
}

export default function ShiftsPage() {
  const qc = useQueryClient();
  const [start, setStart] = useState(monthStart());
  const [end, setEnd] = useState(today());
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const [openModal, setOpenModal] = useState(false);
  const [closeModal, setCloseModal] = useState(false);
  const [openingCash, setOpeningCash] = useState(0);
  const [counted, setCounted] = useState<number | "">("");
  const [depositTo, setDepositTo] = useState("");
  const [notes, setNotes] = useState("");
  const [busy, setBusy] = useState(false);

  const { data: current, refetch } = useQuery<Shift | null>({
    queryKey: ["shift-current"],
    queryFn: async () => (await api.get("/cashier-shifts/current")).data?.data || null,
    refetchInterval: 30000,
  });
  const { data: rows = [] } = useQuery<Shift[]>({
    queryKey: ["shifts", start, end],
    queryFn: async () => (await api.get(`/cashier-shifts?start_date=${start}&end_date=${end}`)).data?.data || [],
  });

  const refresh = () => {
    refetch();
    qc.invalidateQueries({ queryKey: ["shifts"] });
  };

  const doOpen = async () => {
    setBusy(true);
    try {
      await api.post("/cashier-shifts/open", { opening_cash: Number(openingCash || 0), notes });
      setOpenModal(false);
      setNotes("");
      setNotice({ kind: "ok", text: "Shift dibuka. Selamat bertugas." });
      refresh();
    } catch (e) {
      setNotice({ kind: "err", text: errMsg(e) });
    } finally {
      setBusy(false);
    }
  };

  const doClose = async () => {
    if (!current || counted === "") return;
    setBusy(true);
    try {
      const res = await api.post(`/cashier-shifts/${current.id}/close`, { counted_cash: Number(counted), deposited_to: depositTo, notes });
      const s: Shift = res.data.data;
      setCloseModal(false);
      setCounted("");
      setNotes("");
      setNotice({ kind: s.difference === 0 ? "ok" : "err", text: `Shift ${s.shift_no} ditutup. Selisih kas: ${rp(s.difference)}` });
      refresh();
      printShift(s);
    } catch (e) {
      setNotice({ kind: "err", text: errMsg(e) });
    } finally {
      setBusy(false);
    }
  };

  return (
    <Page
      title="Shift Kasir & Setoran"
      subtitle="Buka shift dengan modal awal, tutup shift dengan menghitung uang di laci. Selisih tercatat per kasir."
      actions={current
        ? <button className={btn.danger} onClick={() => setCloseModal(true)}><LockKeyhole className="w-4 h-4" /> Tutup Shift</button>
        : <button className={btn.primary} onClick={() => setOpenModal(true)}><Unlock className="w-4 h-4" /> Buka Shift</button>}
    >
      {notice && <Notice kind={notice.kind} text={notice.text} onClose={() => setNotice(null)} />}
      {current ? (
        <div className="grid grid-cols-2 md:grid-cols-5 gap-3">
          <Stat label={`Shift ${current.shift_no} · dibuka`} value={dt(current.opened_at, true)} />
          <Stat label="Modal awal" value={rp(current.opening_cash)} />
          <Stat label={`Penjualan tunai (${current.tx_count} trx)`} value={rp(current.cash_sales)} tone="good" />
          <Stat label="Non tunai" value={rp(current.non_cash_sales)} />
          <Stat label="Kas seharusnya di laci" value={rp(current.expected_cash)} tone="warn" />
        </div>
      ) : (
        <Card className="p-5 text-sm text-slate-600">Anda belum membuka shift di cabang ini. Buka shift sebelum melayani penjualan kasir / resep agar setoran bisa direkonsiliasi.</Card>
      )}

      <Card className="p-3 flex flex-wrap items-end gap-3">
        <Field label="Dari"><input type="date" className={inputCls} value={start} onChange={(e) => setStart(e.target.value)} /></Field>
        <Field label="Sampai"><input type="date" className={inputCls} value={end} onChange={(e) => setEnd(e.target.value)} /></Field>
      </Card>
      <Card>
        <Table head={["No. Shift", "Kasir", "Buka", "Tutup", "Modal", "Tunai", "Non tunai", "Seharusnya", "Dihitung", "Selisih", "Status", ""]} empty={rows.length === 0}>
          {rows.map((s) => (
            <tr key={s.id} className="hover:bg-slate-50">
              <td className="px-3 py-2 font-semibold">{s.shift_no}</td>
              <td className="px-3 py-2">{s.user?.full_name || s.user?.username}</td>
              <td className="px-3 py-2 whitespace-nowrap">{dt(s.opened_at, true)}</td>
              <td className="px-3 py-2 whitespace-nowrap">{dt(s.closed_at, true)}</td>
              <td className="px-3 py-2 text-right">{rp(s.opening_cash)}</td>
              <td className="px-3 py-2 text-right">{rp(s.cash_sales)}</td>
              <td className="px-3 py-2 text-right">{rp(s.non_cash_sales)}</td>
              <td className="px-3 py-2 text-right">{rp(s.expected_cash)}</td>
              <td className="px-3 py-2 text-right">{s.status === "CLOSED" ? rp(s.counted_cash) : "-"}</td>
              <td className={"px-3 py-2 text-right font-semibold " + (s.difference < 0 ? "text-rose-600" : s.difference > 0 ? "text-amber-600" : "text-slate-700")}>{s.status === "CLOSED" ? rp(s.difference) : "-"}</td>
              <td className="px-3 py-2"><span className={"text-[11px] px-2 py-0.5 rounded-full border " + (s.status === "OPEN" ? "bg-emerald-50 text-emerald-700 border-emerald-200" : "bg-slate-50 text-slate-600 border-slate-200")}>{s.status === "OPEN" ? "BUKA" : "TUTUP"}</span></td>
              <td className="px-3 py-2">{s.status === "CLOSED" && <button className="p-1.5 rounded hover:bg-slate-100" onClick={() => printShift(s)}><Printer className="w-4 h-4 text-slate-600" /></button>}</td>
            </tr>
          ))}
        </Table>
      </Card>

      {openModal && (
        <Modal title="Buka Shift" onClose={() => setOpenModal(false)}>
          <div className="space-y-3">
            <Field label="Modal awal / uang kembalian di laci"><input type="number" className={inputCls} value={openingCash} onChange={(e) => setOpeningCash(Number(e.target.value))} /></Field>
            <Field label="Catatan"><input className={inputCls} value={notes} onChange={(e) => setNotes(e.target.value)} /></Field>
            <div className="flex justify-end"><button className={btn.primary} disabled={busy} onClick={doOpen}>Buka Shift</button></div>
          </div>
        </Modal>
      )}
      {closeModal && current && (
        <Modal title={`Tutup Shift ${current.shift_no}`} onClose={() => setCloseModal(false)}>
          <div className="space-y-3">
            <div className="text-sm bg-slate-50 rounded-lg p-3 space-y-1">
              <div className="flex justify-between"><span>Modal awal</span><b>{rp(current.opening_cash)}</b></div>
              <div className="flex justify-between"><span>Penjualan tunai</span><b>{rp(current.cash_sales)}</b></div>
              <div className="flex justify-between"><span>Kas seharusnya</span><b>{rp(current.expected_cash)}</b></div>
            </div>
            <Field label="Uang fisik dihitung di laci *"><input type="number" autoFocus className={inputCls} value={counted} onChange={(e) => setCounted(e.target.value === "" ? "" : Number(e.target.value))} /></Field>
            {counted !== "" && (
              <div className={"text-sm font-semibold " + (Number(counted) - current.expected_cash < 0 ? "text-rose-600" : "text-emerald-700")}>
                Selisih: {rp(Number(counted) - current.expected_cash)}
              </div>
            )}
            <Field label="Disetor ke (opsional)"><input className={inputCls} placeholder="mis. Kas Besar / Bank BCA / Owner" value={depositTo} onChange={(e) => setDepositTo(e.target.value)} /></Field>
            <Field label="Catatan"><input className={inputCls} value={notes} onChange={(e) => setNotes(e.target.value)} /></Field>
            <div className="flex justify-end"><button className={btn.danger} disabled={busy || counted === ""} onClick={doClose}>Tutup Shift</button></div>
          </div>
        </Modal>
      )}
    </Page>
  );
}

function printShift(s: Shift) {
  printHTML("Laporan Shift " + s.shift_no, `<div style="width:8cm"><h3 class="c">LAPORAN TUTUP SHIFT</h3>
    <table class="nb">
      <tr><td>No. Shift</td><td class="r">${esc(s.shift_no)}</td></tr>
      <tr><td>Kasir</td><td class="r">${esc(s.user?.full_name || s.user?.username || "")}</td></tr>
      <tr><td>Buka</td><td class="r">${new Date(s.opened_at).toLocaleString("id-ID")}</td></tr>
      <tr><td>Tutup</td><td class="r">${s.closed_at ? new Date(s.closed_at).toLocaleString("id-ID") : "-"}</td></tr>
      <tr><td>Jumlah transaksi</td><td class="r">${s.tx_count}</td></tr>
      <tr><td>Modal awal</td><td class="r">${rp(s.opening_cash)}</td></tr>
      <tr><td>Penjualan tunai</td><td class="r">${rp(s.cash_sales)}</td></tr>
      <tr><td>Penjualan non tunai</td><td class="r">${rp(s.non_cash_sales)}</td></tr>
      <tr><td><b>Kas seharusnya</b></td><td class="r"><b>${rp(s.expected_cash)}</b></td></tr>
      <tr><td>Uang dihitung</td><td class="r">${rp(s.counted_cash)}</td></tr>
      <tr><td><b>Selisih</b></td><td class="r"><b>${rp(s.difference)}</b></td></tr>
      <tr><td>Disetor ke</td><td class="r">${esc(s.deposited_to || "-")}</td></tr>
    </table><br/><table class="nb"><tr><td class="c">Kasir<br/><br/><br/>(.............)</td><td class="c">Penerima setoran<br/><br/><br/>(.............)</td></tr></table></div>`);
}
