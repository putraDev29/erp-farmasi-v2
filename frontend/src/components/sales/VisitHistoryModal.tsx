"use client";

import React from "react";
import { useQuery } from "@tanstack/react-query";
import { MapPin, X } from "lucide-react";
import { api } from "@/lib/api";

const jam = (d: string) => new Date(d).toLocaleString("id-ID", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });

/** 20 check-in terakhir di satu pelanggan beserta alamatnya. admin = dibuka dari Insentif Sales, bukan akun sales. */
export function VisitHistoryModal({ customer, admin, onClose }: { customer: { id: string; name: string }; admin?: boolean; onClose: () => void }) {
  const { data = [], isLoading, error } = useQuery<any[]>({
    queryKey: ["customer-visits", customer.id, !!admin],
    queryFn: async () => (await api.get(`/sales-incentive/${admin ? "" : "me/"}visits?customer_id=${customer.id}`)).data?.data || [],
  });
  return (
    <div className="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4" onClick={onClose}>
      <div className="bg-white rounded-xl shadow-2xl w-full max-w-xl max-h-[85vh] flex flex-col text-xs" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center gap-2 px-4 py-3 border-b border-slate-200">
          <div className="font-bold text-slate-800 text-sm">Kunjungan ke {customer.name}</div>
          <button onClick={onClose} aria-label="Tutup" className="ml-auto p-1 rounded hover:bg-slate-100"><X className="w-4 h-4" /></button>
        </div>
        <div className="px-4 py-2 overflow-auto divide-y divide-slate-100">
          {isLoading ? <div className="py-4 text-slate-500">Memuat...</div>
            : error ? <div className="py-4 text-rose-600">{(error as any).response?.data?.message || "Gagal memuat kunjungan"}</div>
            : data.length === 0 ? <div className="py-4 text-slate-500">Belum ada kunjungan</div>
            : data.map((v, i) => (
              <div key={i} className="py-2 space-y-0.5">
                <div><b>{jam(v.visited_at)}</b> • {v.sales_name || "-"}</div>
                {v.latitude == null ? <div className="text-slate-500">Tanpa lokasi</div> : (
                  <a href={`https://www.google.com/maps/search/?api=1&query=${v.latitude},${v.longitude}`} target="_blank" rel="noopener noreferrer" title="Buka peta" className="flex items-start gap-1 text-sky-700 hover:underline">
                    <MapPin className="w-3.5 h-3.5 mt-0.5 shrink-0" />
                    <span>{v.address || `${v.latitude}, ${v.longitude}`}{v.accuracy > 0 && <span className="text-slate-500"> (ketelitian ±{Math.round(v.accuracy)} m)</span>}</span>
                  </a>
                )}
                {v.note && <div className="text-slate-700">{v.note}</div>}
              </div>
            ))}
        </div>
      </div>
    </div>
  );
}
