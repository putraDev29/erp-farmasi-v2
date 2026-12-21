"use client";

import React, { useMemo, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { X, Trash2, Save, Lock, Undo2 } from "lucide-react";
import { api, formatDateOnly } from "@/lib/api";

const todayStr = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
};

const fmtPoint = (v: number) =>
  Number(v || 0).toLocaleString("id-ID", { minimumFractionDigits: 0, maximumFractionDigits: 2 });

const errMsg = (err: any, fallback: string) => err?.response?.data?.message || err?.message || fallback;

function ModalShell({ title, onClose, children }: { title: string; onClose: () => void; children: React.ReactNode }) {
  return (
    <div className="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4">
      <div className="bg-white rounded-lg shadow-2xl w-full max-w-3xl max-h-[90vh] flex flex-col border border-slate-200 text-xs">
        <div className="flex items-center justify-between px-4 py-2.5 border-b border-slate-200">
          <h3 className="font-bold text-slate-800 text-sm">{title}</h3>
          <button type="button" onClick={onClose} className="p-1 rounded hover:bg-slate-100 text-slate-500">
            <X className="w-4 h-4" />
          </button>
        </div>
        <div className="flex-1 min-h-0 overflow-auto p-4 space-y-3">{children}</div>
      </div>
    </div>
  );
}

// ==========================================
// SALDO AWAL POINT
// ==========================================
export function PointOpeningBalanceModal({ defaultDate, onClose }: { defaultDate?: string; onClose: () => void }) {
  const queryClient = useQueryClient();
  const [customerId, setCustomerId] = useState("");
  const [customerSearch, setCustomerSearch] = useState("");
  const [date, setDate] = useState(defaultDate || todayStr());
  const [points, setPoints] = useState<number | "">("");
  const [notes, setNotes] = useState("");

  const { data: customers = [] } = useQuery({
    queryKey: ["customers"],
    queryFn: async () => {
      const res = await api.get("/customers");
      return res.data?.data || [];
    },
  });

  const { data, isLoading } = useQuery({
    queryKey: ["point-opening-balances"],
    queryFn: async () => {
      const res = await api.get("/customer-points/opening");
      return res.data?.data || { items: [], total_points: 0 };
    },
  });
  const rows: any[] = data?.items || [];
  // pelanggan yang sudah punya saldo awal: Simpan baru aktif bila isiannya beda
  const saved = rows.find((r) => r.customer_id === customerId);
  const unchanged = !!saved && date === String(saved.date).slice(0, 10) && Number(points) === Number(saved.points) && notes === (saved.notes || "");

  const filteredCustomers = useMemo(() => {
    const q = customerSearch.trim().toLowerCase();
    const list = (customers as any[]).filter((c) => c.is_active !== false);
    if (!q) return list.slice(0, 200);
    return list.filter((c) => `${c.code} ${c.name}`.toLowerCase().includes(q)).slice(0, 200);
  }, [customers, customerSearch]);

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ["point-opening-balances"] });
    queryClient.invalidateQueries({ queryKey: ["customer-points"] });
    queryClient.invalidateQueries({ queryKey: ["active-sales-promotions"] });
  };

  const saveMutation = useMutation({
    mutationFn: async () =>
      api.post("/customer-points/opening", { customer_id: customerId, date, points: Number(points), notes }),
    onSuccess: (res) => {
      invalidate();
      alert(res.data?.message || "Saldo awal point tersimpan");
      setCustomerId("");
      setPoints("");
      setNotes("");
    },
    onError: (err: any) => alert(errMsg(err, "Gagal menyimpan saldo awal point")),
  });

  const deleteMutation = useMutation({
    mutationFn: async (id: string) => api.delete(`/customer-points/opening/${id}`),
    onSuccess: () => invalidate(),
    onError: (err: any) => alert(errMsg(err, "Gagal menghapus saldo awal point")),
  });

  const handleSave = () => {
    if (!customerId) return alert("Pilih pelanggan terlebih dahulu");
    if (!points || Number(points) <= 0 || !Number.isInteger(Number(points)))
      return alert("Jumlah point harus bilangan bulat lebih dari 0");
    if (!date) return alert("Isi tanggal saldo awal");
    saveMutation.mutate();
  };

  const editRow = (r: any) => {
    setCustomerId(r.customer_id);
    setCustomerSearch("");
    setDate(String(r.date).slice(0, 10));
    setPoints(Number(r.points));
    setNotes(r.notes || "");
  };

  return (
    <ModalShell title="Saldo Awal Point Pelanggan" onClose={onClose}>
      <p className="text-slate-500">
        Isi point awal pelanggan (misal pindahan dari sistem lama). Satu pelanggan hanya punya satu saldo awal; menyimpan
        ulang pelanggan yang sama akan menimpa nilainya.
      </p>

      <div className="grid grid-cols-12 gap-2 items-end bg-slate-50 border border-slate-200 rounded p-2.5">
        <div className="col-span-5">
          <label className="block font-semibold text-slate-600 mb-0.5">Pelanggan</label>
          <input
            type="text"
            value={customerSearch}
            onChange={(e) => setCustomerSearch(e.target.value)}
            placeholder="Cari kode / nama..."
            className="w-full h-7 px-2 border border-slate-300 rounded mb-1"
          />
          <select
            value={customerId}
            onChange={(e) => setCustomerId(e.target.value)}
            className="w-full h-7 px-1 border border-slate-300 rounded bg-white"
          >
            <option value="">-- Pilih pelanggan --</option>
            {filteredCustomers.map((c: any) => (
              <option key={c.id} value={c.id}>
                {c.code} - {c.name}
              </option>
            ))}
            {customerId && !filteredCustomers.some((c: any) => c.id === customerId) && (
              <option value={customerId}>
                {(customers as any[]).find((c) => c.id === customerId)?.name || "Pelanggan terpilih"}
              </option>
            )}
          </select>
        </div>
        <div className="col-span-2">
          <label className="block font-semibold text-slate-600 mb-0.5">Tanggal</label>
          <input type="date" value={date} onChange={(e) => setDate(e.target.value)} className="w-full h-7 px-1 border border-slate-300 rounded" />
        </div>
        <div className="col-span-2">
          <label className="block font-semibold text-slate-600 mb-0.5">Point</label>
          <input
            type="number"
            min={1}
            step={1}
            value={points}
            onChange={(e) => setPoints(e.target.value === "" ? "" : Number(e.target.value))}
            className="w-full h-7 px-2 border border-slate-300 rounded text-right"
          />
        </div>
        <div className="col-span-3 flex gap-1">
          <input
            type="text"
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder="Keterangan"
            className="flex-1 min-w-0 h-7 px-2 border border-slate-300 rounded"
          />
          <button
            type="button"
            onClick={handleSave}
            disabled={saveMutation.isPending || unchanged}
            className="h-7 px-3 bg-[#009b62] hover:bg-[#008754] text-white font-semibold rounded inline-flex items-center gap-1 disabled:opacity-50 disabled:cursor-not-allowed"
          >
            <Save className="w-3.5 h-3.5" />
            Simpan
          </button>
        </div>
      </div>

      <table className="w-full border border-slate-200">
        <thead className="bg-slate-100 text-slate-700">
          <tr>
            <th className="py-1 px-2 text-left">Pelanggan</th>
            <th className="py-1 px-2 text-left">Tanggal</th>
            <th className="py-1 px-2 text-right">Point</th>
            <th className="py-1 px-2 text-left">Keterangan</th>
            <th className="py-1 px-2 w-16"></th>
          </tr>
        </thead>
        <tbody>
          {isLoading ? (
            <tr>
              <td colSpan={5} className="py-4 text-center text-slate-400">Memuat...</td>
            </tr>
          ) : rows.length === 0 ? (
            <tr>
              <td colSpan={5} className="py-4 text-center text-slate-400">Belum ada saldo awal point</td>
            </tr>
          ) : (
            rows.map((r) => (
              <tr key={r.id} className="border-t border-slate-100 hover:bg-slate-50 cursor-pointer" onClick={() => editRow(r)}>
                <td className="py-1 px-2">
                  <span className="font-semibold">{r.customer?.code}</span> - {r.customer?.name}
                </td>
                <td className="py-1 px-2">{formatDateOnly(r.date)}</td>
                <td className="py-1 px-2 text-right font-bold text-emerald-700">{fmtPoint(r.points)}</td>
                <td className="py-1 px-2 text-slate-600">{r.notes}</td>
                <td className="py-1 px-2 text-center">
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      if (confirm(`Hapus saldo awal point ${r.customer?.name}?`)) deleteMutation.mutate(r.id);
                    }}
                    className="p-1 text-rose-600 hover:bg-rose-50 rounded"
                    title="Hapus"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </td>
              </tr>
            ))
          )}
        </tbody>
        {rows.length > 0 && (
          <tfoot>
            <tr className="border-t border-slate-200 bg-slate-50 font-bold">
              <td colSpan={2} className="py-1 px-2 text-right">Total</td>
              <td className="py-1 px-2 text-right">{fmtPoint(data?.total_points)}</td>
              <td colSpan={2}></td>
            </tr>
          </tfoot>
        )}
      </table>
      <p className="text-slate-400 italic">Klik baris untuk mengubah.</p>
    </ModalShell>
  );
}

// ==========================================
// TUTUP POINT
// ==========================================
export function PointClosingModal({ defaultDate, onClose }: { defaultDate?: string; onClose: () => void }) {
  const queryClient = useQueryClient();
  const initial = defaultDate && defaultDate < todayStr() ? defaultDate : todayStr();
  const [date, setDate] = useState(initial);
  const [notes, setNotes] = useState("");

  const { data: preview, isFetching } = useQuery({
    queryKey: ["point-closing-preview", date],
    queryFn: async () => {
      const res = await api.get(`/customer-points/close/preview?date=${date}`);
      return res.data?.data || { items: [], total_points: 0, customer_count: 0 };
    },
    enabled: Boolean(date),
  });

  const { data: history = [] } = useQuery({
    queryKey: ["point-closing-history"],
    queryFn: async () => {
      const res = await api.get("/customer-points/close/history");
      return res.data?.data || [];
    },
  });

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ["point-closing-preview"] });
    queryClient.invalidateQueries({ queryKey: ["point-closing-history"] });
    queryClient.invalidateQueries({ queryKey: ["customer-points"] });
    queryClient.invalidateQueries({ queryKey: ["active-sales-promotions"] });
  };

  const processMutation = useMutation({
    mutationFn: async () => api.post("/customer-points/close", { date, notes }),
    onSuccess: (res) => {
      invalidate();
      alert(res.data?.message || "Tutup point selesai");
    },
    onError: (err: any) => alert(errMsg(err, "Gagal memproses tutup point")),
  });

  const cancelMutation = useMutation({
    mutationFn: async (batch: string) => api.delete(`/customer-points/close/${encodeURIComponent(batch)}`),
    onSuccess: (res) => {
      invalidate();
      alert(res.data?.message || "Tutup point dibatalkan");
    },
    onError: (err: any) => alert(errMsg(err, "Gagal membatalkan tutup point")),
  });

  const items: any[] = preview?.items || [];
  const lastClosing = preview?.last_closing_date ? String(preview.last_closing_date).slice(0, 10) : "";
  const dateBlocked = Boolean(lastClosing && date <= lastClosing);

  const handleProcess = () => {
    if (items.length === 0) return alert("Tidak ada sisa point yang perlu ditutup per tanggal tersebut.");
    if (
      !confirm(
        `Hanguskan ${fmtPoint(preview?.total_points)} point milik ${items.length} pelanggan per ${formatDateOnly(date)}?\n\n` +
          `Point dari transaksi setelah tanggal ini tidak terpengaruh. Proses ini bisa dibatalkan selama belum ada tutup point berikutnya.`
      )
    )
      return;
    processMutation.mutate();
  };

  return (
    <ModalShell title="Tutup Point (Hanguskan Sisa Point)" onClose={onClose}>
      <p className="text-slate-500">
        Sisa point semua pelanggan sampai akhir tanggal yang dipilih akan dihanguskan (menjadi 0), biasanya dilakukan di akhir
        periode pengumpulan point. Point dari transaksi setelah tanggal itu tetap berlaku.
      </p>

      <div className="flex flex-wrap items-end gap-2 bg-slate-50 border border-slate-200 rounded p-2.5">
        <div>
          <label className="block font-semibold text-slate-600 mb-0.5">Tutup per tanggal</label>
          <input
            type="date"
            value={date}
            max={todayStr()}
            onChange={(e) => setDate(e.target.value)}
            className="h-7 px-1 border border-slate-300 rounded"
          />
        </div>
        <div className="flex-1 min-w-[180px]">
          <label className="block font-semibold text-slate-600 mb-0.5">Keterangan</label>
          <input
            type="text"
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder={`Tutup point per ${date}`}
            className="w-full h-7 px-2 border border-slate-300 rounded"
          />
        </div>
        <button
          type="button"
          onClick={handleProcess}
          disabled={processMutation.isPending || isFetching || items.length === 0 || dateBlocked}
          className="h-7 px-4 bg-rose-500 hover:bg-rose-600 text-white font-semibold rounded inline-flex items-center gap-1 disabled:opacity-50"
        >
          <Lock className="w-3.5 h-3.5" />
          {processMutation.isPending ? "Memproses..." : "Proses Tutup Point"}
        </button>
      </div>
      {dateBlocked && (
        <p className="text-rose-600 font-semibold">
          Tanggal harus setelah tutup point terakhir ({formatDateOnly(lastClosing)}).
        </p>
      )}

      <div>
        <div className="font-semibold text-slate-700 mb-1">
          Pelanggan yang akan dihanguskan: {items.length} pelanggan, total {fmtPoint(preview?.total_points)} point
        </div>
        <div className="max-h-56 overflow-auto border border-slate-200 rounded">
          <table className="w-full">
            <thead className="bg-slate-100 text-slate-700 sticky top-0">
              <tr>
                <th className="py-1 px-2 text-left">Kode</th>
                <th className="py-1 px-2 text-left">Pelanggan</th>
                <th className="py-1 px-2 text-right">Sisa Point</th>
              </tr>
            </thead>
            <tbody>
              {isFetching ? (
                <tr>
                  <td colSpan={3} className="py-3 text-center text-slate-400">Menghitung...</td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={3} className="py-3 text-center text-slate-400">Tidak ada sisa point</td>
                </tr>
              ) : (
                items.map((it) => (
                  <tr key={it.customer_id} className="border-t border-slate-100">
                    <td className="py-1 px-2">{it.customer_code}</td>
                    <td className="py-1 px-2">{it.customer_name}</td>
                    <td className="py-1 px-2 text-right font-bold text-rose-600">{fmtPoint(it.balance)}</td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      <div>
        <div className="font-semibold text-slate-700 mb-1">Riwayat Tutup Point</div>
        <table className="w-full border border-slate-200">
          <thead className="bg-slate-100 text-slate-700">
            <tr>
              <th className="py-1 px-2 text-left">No. Proses</th>
              <th className="py-1 px-2 text-left">Per Tanggal</th>
              <th className="py-1 px-2 text-right">Pelanggan</th>
              <th className="py-1 px-2 text-right">Point Hangus</th>
              <th className="py-1 px-2 text-left">Keterangan</th>
              <th className="py-1 px-2 w-20"></th>
            </tr>
          </thead>
          <tbody>
            {(history as any[]).length === 0 ? (
              <tr>
                <td colSpan={6} className="py-3 text-center text-slate-400">Belum pernah tutup point</td>
              </tr>
            ) : (
              (history as any[]).map((h, idx) => (
                <tr key={h.batch_no} className="border-t border-slate-100">
                  <td className="py-1 px-2 font-semibold">{h.batch_no}</td>
                  <td className="py-1 px-2">{formatDateOnly(h.date)}</td>
                  <td className="py-1 px-2 text-right">{h.customer_count}</td>
                  <td className="py-1 px-2 text-right">{fmtPoint(h.total_points)}</td>
                  <td className="py-1 px-2 text-slate-600">{h.notes}</td>
                  <td className="py-1 px-2 text-center">
                    {idx === 0 && (
                      <button
                        type="button"
                        onClick={() => {
                          if (confirm(`Batalkan tutup point ${h.batch_no}? Point pelanggan akan kembali seperti sebelum ditutup.`))
                            cancelMutation.mutate(h.batch_no);
                        }}
                        disabled={cancelMutation.isPending}
                        className="h-6 px-2 border border-amber-300 text-amber-700 hover:bg-amber-50 rounded inline-flex items-center gap-1"
                      >
                        <Undo2 className="w-3 h-3" />
                        Batal
                      </button>
                    )}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </ModalShell>
  );
}
