"use client";

import React, { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, ChevronLeft, FileSpreadsheet, Plus, Trash2, X } from "lucide-react";
import { api, formatCurrency, formatDateOnly } from "@/lib/api";

interface Party { id: string; code: string; name: string }
interface Entry {
  id: string;
  invoice_no: string;
  date: string;
  due_date: string | null;
  amount: number;
  remaining?: number;
  notes: string;
  supplier?: Party;
  customer?: Party;
}
interface Summary { total: number; account_code: string; account_name: string; account_open: number }

const errText = (e: any) => e?.response?.data?.message || e?.message || "Terjadi kesalahan";
const td = "py-1 px-3 border-r border-slate-200";
const input = "w-full h-8 px-2 border border-slate-300 rounded bg-white";
const emptyForm = { party: "", invoice_no: "", date: "", due_date: "", amount: "", notes: "" };

/** Saldo Awal Hutang (supplier) dan Saldo Awal Piutang (pelanggan). */
export default function InitialDebtPage({ kind }: { kind: "PAYABLE" | "RECEIVABLE" }) {
  const payable = kind === "PAYABLE";
  const word = payable ? "Hutang" : "Piutang";
  const partyLabel = payable ? "Supplier" : "Pelanggan";
  const path = payable ? "payables" : "receivables";
  const router = useRouter();
  const queryClient = useQueryClient();
  const [search, setSearch] = useState("");
  const [form, setForm] = useState<typeof emptyForm | null>(null);
  const [partySearch, setPartySearch] = useState("");
  const [formError, setFormError] = useState("");

  const { data: entries = [], isLoading, error } = useQuery<Entry[]>({
    queryKey: ["initial-debts", kind],
    queryFn: async () => (await api.get("/accounting/initial-balances", { params: { type: kind } })).data?.data || [],
  });
  const { data: summary } = useQuery<Summary>({
    queryKey: ["initial-debts-summary", kind],
    queryFn: async () => (await api.get("/accounting/initial-balances/summary", { params: { type: kind } })).data?.data,
  });
  const { data: parties = [] } = useQuery<Party[]>({
    queryKey: [payable ? "suppliers" : "customers"],
    queryFn: async () => (await api.get(payable ? "/suppliers" : "/customers")).data?.data || [],
    enabled: !!form,
  });

  const save = useMutation({
    mutationFn: async () =>
      api.post("/accounting/initial-balances", {
        type: kind,
        [payable ? "supplier_id" : "customer_id"]: form!.party,
        invoice_no: form!.invoice_no.trim(),
        date: `${form!.date}T00:00:00+07:00`,
        due_date: form!.due_date ? `${form!.due_date}T00:00:00+07:00` : null,
        amount: Number(form!.amount),
        notes: form!.notes.trim(),
      }),
    onSuccess: () => {
      queryClient.invalidateQueries();
      setForm(null);
    },
    onError: (e) => setFormError(errText(e)),
  });
  const remove = useMutation({
    mutationFn: async (id: string) => api.delete(`/accounting/initial-balances/${id}`),
    onSuccess: () => queryClient.invalidateQueries(),
    onError: (e) => alert(errText(e)),
  });

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!form || save.isPending) return;
    if (!form.party) return setFormError(`Pilih ${partyLabel.toLowerCase()}`);
    setFormError("");
    save.mutate();
  };

  const q = search.trim().toLowerCase();
  const rows = entries.filter((r) => {
    const p = r.supplier || r.customer;
    return !q || [r.invoice_no, p?.name, p?.code].some((x) => (x || "").toLowerCase().includes(q));
  });
  const total = rows.reduce((s, r) => s + Number(r.amount), 0);
  const left = rows.reduce((s, r) => s + Number(r.remaining ?? r.amount), 0);
  const diff = summary ? Math.round((summary.total - summary.account_open) * 100) / 100 : 0;
  const pq = partySearch.trim().toLowerCase();
  const options = parties.filter((p) => p.id === form?.party || !pq || `${p.code} ${p.name}`.toLowerCase().includes(pq));

  return (
    <div className="flex flex-col h-full min-h-0 space-y-2 text-xs">
      <div className="shrink-0 flex flex-wrap items-center gap-2 border-b border-slate-200 pb-2">
        <button type="button" onClick={() => router.back()} title="Kembali" className="text-slate-600 hover:text-slate-900">
          <ChevronLeft className="w-4 h-4" />
        </button>
        <h1 className="text-sm font-bold text-slate-800">Saldo Awal {word}</h1>
        <input
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder={`Cari ${partyLabel.toLowerCase()} atau no. faktur`}
          className="h-8 w-64 px-2 border border-slate-300 rounded bg-white ml-auto"
        />
        <Link href={`/accounting/initial-balance/${path}/import`} className="h-8 px-3 bg-white hover:bg-slate-50 border border-slate-300 rounded font-semibold inline-flex items-center gap-1.5">
          <FileSpreadsheet className="w-3.5 h-3.5 text-emerald-600" /> Import Data Excel
        </Link>
        <button
          type="button"
          onClick={() => {
            setForm(emptyForm);
            setPartySearch("");
            setFormError("");
          }}
          className="h-8 px-3 bg-[#00c875] hover:bg-[#00b066] text-white font-semibold rounded inline-flex items-center gap-1"
        >
          <Plus className="w-3.5 h-3.5" /> Tambah
        </button>
      </div>

      {summary?.account_code && (
        <div className={`shrink-0 px-3 py-2 rounded border flex items-start gap-2 ${diff ? "bg-amber-50 border-amber-300 text-amber-900" : "bg-slate-50 border-slate-200 text-slate-700"}`}>
          {!!diff && <AlertTriangle className="w-4 h-4 shrink-0" />}
          <span>
            Total rincian di sini <b>{formatCurrency(summary.total)}</b>, sedangkan saldo awal akun {summary.account_code} {summary.account_name} <b>{formatCurrency(summary.account_open)}</b>.{" "}
            {diff ? (
              <>
                Keduanya harus sama supaya neraca cocok dengan daftar tagihan.{" "}
                <Link href="/accounting/initial-balance/accounts" className="underline font-semibold">Buka Saldo Awal Perkiraan</Link>
              </>
            ) : "Sudah cocok."}
          </span>
        </div>
      )}

      <div className="flex-1 min-h-0 bg-white border border-slate-300 rounded overflow-auto">
        <table className="w-full text-left border-collapse whitespace-nowrap">
          <thead className="bg-slate-100 text-slate-700 sticky top-0 z-10">
            <tr>
              <th className={td}>{partyLabel}</th>
              <th className={td}>No. Faktur</th>
              <th className={td}>Tanggal</th>
              <th className={td}>Jatuh Tempo</th>
              <th className={`${td} text-right`}>Saldo Awal</th>
              <th className={`${td} text-right`}>Sisa Sekarang</th>
              <th className={td}>Catatan</th>
              <th className="w-10" />
            </tr>
          </thead>
          <tbody>
            {error ? (
              <tr><td colSpan={8} className="py-16 text-center text-red-600">{errText(error)}</td></tr>
            ) : isLoading ? (
              <tr><td colSpan={8} className="py-16 text-center text-slate-400">Memuat data...</td></tr>
            ) : rows.length === 0 ? (
              <tr><td colSpan={8} className="py-16 text-center text-slate-400">{q ? "Tidak ada yang cocok" : `Belum ada saldo awal ${word.toLowerCase()}`}</td></tr>
            ) : (
              rows.map((r) => {
                const p = r.supplier || r.customer;
                const sisa = Number(r.remaining ?? r.amount);
                return (
                  <tr key={r.id} className="border-b border-slate-100 hover:bg-slate-50">
                    <td className={td}>{p?.name || "-"}</td>
                    <td className={`${td} font-semibold`}>{r.invoice_no}</td>
                    <td className={td}>{formatDateOnly(r.date)}</td>
                    <td className={td}>{formatDateOnly(r.due_date || r.date)}</td>
                    <td className={`${td} text-right`}>{formatCurrency(r.amount)}</td>
                    <td className={`${td} text-right font-semibold`}>{sisa > 0 ? formatCurrency(sisa) : "Lunas"}</td>
                    <td className={`${td} max-w-[240px] truncate`} title={r.notes}>{r.notes}</td>
                    <td className="text-center">
                      <button
                        type="button"
                        title={sisa < Number(r.amount) ? "Sudah dibayar, tidak bisa dihapus" : "Hapus"}
                        disabled={remove.isPending || sisa < Number(r.amount)}
                        onClick={() => confirm(`Hapus saldo awal ${r.invoice_no} (${p?.name || "-"}) ${formatCurrency(r.amount)}?`) && remove.mutate(r.id)}
                        className="text-slate-400 hover:text-red-600 disabled:opacity-30 disabled:hover:text-slate-400"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
          {rows.length > 0 && (
            <tfoot className="sticky bottom-0 bg-slate-100 font-bold">
              <tr>
                <td className={td} colSpan={4}>{rows.length} faktur</td>
                <td className={`${td} text-right`}>{formatCurrency(total)}</td>
                <td className={`${td} text-right`}>{formatCurrency(left)}</td>
                <td colSpan={2} />
              </tr>
            </tfoot>
          )}
        </table>
      </div>

      {form && (
        <div className="fixed inset-0 bg-black/40 z-50 flex items-center justify-center p-3">
          <form onSubmit={submit} className="bg-white rounded shadow-xl w-full max-w-md border border-slate-300">
            <div className="flex items-center justify-between px-4 py-2.5 border-b border-slate-200 font-bold text-sm">
              Tambah Saldo Awal {word}
              <button type="button" onClick={() => setForm(null)}><X className="w-4 h-4 text-slate-400 hover:text-slate-700" /></button>
            </div>
            <div className="p-4 space-y-3">
              <label className="block space-y-1">
                <span className="font-semibold">{partyLabel}</span>
                <input value={partySearch} onChange={(e) => setPartySearch(e.target.value)} placeholder={`Ketik untuk menyaring ${partyLabel.toLowerCase()}`} className={input} />
                <select value={form.party} onChange={(e) => setForm({ ...form, party: e.target.value })} className={input}>
                  <option value="">Pilih {partyLabel.toLowerCase()} ({options.length})</option>
                  {options.map((p) => <option key={p.id} value={p.id}>{p.code} - {p.name}</option>)}
                </select>
              </label>
              <label className="block space-y-1">
                <span className="font-semibold">No. Faktur</span>
                <input required maxLength={40} value={form.invoice_no} onChange={(e) => setForm({ ...form, invoice_no: e.target.value })} className={input} />
              </label>
              <div className="grid grid-cols-2 gap-3">
                <label className="block space-y-1">
                  <span className="font-semibold">Tanggal Faktur</span>
                  <input required type="date" value={form.date} onChange={(e) => setForm({ ...form, date: e.target.value })} className={input} />
                </label>
                <label className="block space-y-1">
                  <span className="font-semibold">Jatuh Tempo</span>
                  <input type="date" min={form.date || undefined} value={form.due_date} onChange={(e) => setForm({ ...form, due_date: e.target.value })} className={input} />
                </label>
              </div>
              <label className="block space-y-1">
                <span className="font-semibold">Sisa {word} (Rp)</span>
                <input required type="number" min="0.01" step="0.01" value={form.amount} onChange={(e) => setForm({ ...form, amount: e.target.value })} className={input} />
              </label>
              <label className="block space-y-1">
                <span className="font-semibold">Catatan</span>
                <input value={form.notes} onChange={(e) => setForm({ ...form, notes: e.target.value })} className={input} />
              </label>
              {formError && <div className="p-2 bg-red-50 border border-red-200 rounded text-red-700">{formError}</div>}
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-slate-200 bg-slate-50">
              <button type="button" onClick={() => setForm(null)} className="h-8 px-3 bg-white border border-slate-300 rounded">Batal</button>
              <button type="submit" disabled={save.isPending} className="h-8 px-4 bg-[#00c875] hover:bg-[#00b066] text-white font-bold rounded disabled:opacity-50">
                {save.isPending ? "Menyimpan..." : "Simpan"}
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
}
