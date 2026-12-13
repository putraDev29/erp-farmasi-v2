"use client";

import React, { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { Search, Trash2 } from "lucide-react";
import { api, formatCurrency, formatDate } from "@/lib/api";
import { useAccess } from "@/lib/access";

const errMsg = (e: any) => e?.response?.data?.message || e?.message || "Gagal";
const ymd = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

export default function CommissionHistoryPage() {
  const qc = useQueryClient();
  const access = useAccess();
  const [keyword, setKeyword] = useState("");
  const [search, setSearch] = useState("");
  const [start, setStart] = useState(() => { const n = new Date(); return ymd(new Date(n.getFullYear(), n.getMonth() - 2, 1)); });
  const [end, setEnd] = useState(() => ymd(new Date()));

  const { data: rows = [], isLoading, error } = useQuery<any[]>({
    queryKey: ["sales-commissions", search, start, end],
    queryFn: async () => {
      const p = new URLSearchParams();
      if (search) p.set("search", search);
      if (start) p.set("start_date", start);
      if (end) p.set("end_date", end);
      return (await api.get(`/sales/commissions?${p}`)).data?.data || [];
    },
  });
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["sales-commissions"] });
    qc.invalidateQueries({ queryKey: ["incentive-achievement"] });
  };
  const remove = useMutation({
    mutationFn: async (id: string) => api.delete(`/sales/commissions/${id}`),
    onSuccess: refresh,
    onError: (e) => alert(errMsg(e)),
  });
  const input = "h-8 px-2 rounded border border-slate-300 bg-white";

  return (
    <div className="flex flex-col h-full min-h-0 gap-2 text-xs">
      <form onSubmit={(e) => { e.preventDefault(); setSearch(keyword); }} className="shrink-0 flex flex-wrap items-center gap-2">
        <input type="date" aria-label="Dari tanggal" value={start} onChange={(e) => setStart(e.target.value)} className={input} />
        s/d
        <input type="date" aria-label="Sampai tanggal" value={end} onChange={(e) => setEnd(e.target.value)} className={input} />
        <input value={keyword} onChange={(e) => setKeyword(e.target.value)} placeholder="Cari sales / no. bukti" className={input + " w-52"} />
        <button type="submit" aria-label="Cari" className="h-8 px-3 border border-slate-300 rounded bg-white hover:bg-slate-50"><Search className="w-3.5 h-3.5" /></button>
      </form>
      <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded-lg overflow-auto">
        <table className="w-full text-left border-collapse [&_td]:whitespace-nowrap">
          <thead className="bg-slate-100 text-slate-700 sticky top-0">
            <tr>
              <th className="py-2 px-3">Tanggal</th>
              <th className="py-2 px-3">No. Bukti</th>
              <th className="py-2 px-3">Sales</th>
              <th className="py-2 px-3">Keterangan</th>
              <th className="py-2 px-3">Cara Bayar</th>
              <th className="py-2 px-3">Dibuat oleh</th>
              <th className="py-2 px-3 text-right">Jumlah</th>
              <th className="py-2 px-3"></th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {isLoading ? <tr><td colSpan={8} className="py-10 text-center text-slate-400">Memuat...</td></tr>
              : error ? <tr><td colSpan={8} className="py-10 text-center text-rose-600">{errMsg(error)}</td></tr>
              : rows.length === 0 ? <tr><td colSpan={8} className="py-10 text-center text-slate-400">Belum ada pembayaran di rentang tanggal ini</td></tr>
              : rows.map((c) => (
                <tr key={c.id} className="hover:bg-slate-50">
                  <td className="py-2 px-3">{formatDate(c.date)}</td>
                  <td className="py-2 px-3 font-mono">{c.payment_no}</td>
                  <td className="py-2 px-3 font-semibold">{c.sales_rep?.name || "-"}</td>
                  <td className="py-2 px-3 text-slate-600">{c.notes || "Pembayaran manual (lama)"}</td>
                  <td className="py-2 px-3">{/BANK|TRANSFER/i.test(c.payment_method) ? "Transfer Bank" : c.payment_method === "KAS" ? "Kas" : c.payment_method || "-"}</td>
                  <td className="py-2 px-3">{c.user?.username || "-"}</td>
                  <td className="py-2 px-3 text-right font-mono font-bold">{formatCurrency(c.total_amount)}</td>
                  <td className="py-2 px-3 text-right">
                    {access.can("Bayar Komisi Sales", "delete") && (
                      <button aria-label={`Hapus ${c.payment_no}`} title="Hapus pembayaran" disabled={remove.isPending}
                        onClick={() => confirm(`Hapus pembayaran ${c.payment_no} (${c.sales_rep?.name || "-"}, ${formatCurrency(c.total_amount)})? Jurnalnya ikut dihapus.`) && remove.mutate(c.id)}
                        className="p-1 text-rose-500 hover:bg-rose-50 rounded disabled:opacity-40"><Trash2 className="w-3.5 h-3.5" /></button>
                    )}
                  </td>
                </tr>
              ))}
          </tbody>
          {rows.length > 0 && (
            <tfoot className="bg-slate-50 font-bold sticky bottom-0">
              <tr><td colSpan={6} className="py-2 px-3">Total</td><td className="py-2 px-3 text-right font-mono">{formatCurrency(rows.reduce((a, c) => a + (Number(c.total_amount) || 0), 0))}</td><td /></tr>
            </tfoot>
          )}
        </table>
      </div>
    </div>
  );
}
