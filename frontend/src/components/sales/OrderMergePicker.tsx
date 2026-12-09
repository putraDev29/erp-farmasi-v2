"use client";

import React from "react";
import { useQuery } from "@tanstack/react-query";
import { Layers } from "lucide-react";
import { api, formatCurrency, formatDate } from "@/lib/api";
import { FF_LABEL } from "@/components/sales/FulfillmentShared";

/** Nota / pesanan lain pelanggan ini yang belum dikirim. */
export function useOrderMergeCandidates(customerId: string | undefined, orderId: string | undefined, enabled: boolean) {
  return useQuery<any[]>({
    queryKey: ["so-merge-candidates", customerId, orderId],
    queryFn: async () =>
      (await api.get("/sales/orders/merge-candidates", { params: { customer_id: customerId, exclude: orderId } })).data?.data || [],
    enabled: enabled && Boolean(customerId),
    staleTime: 0,
    refetchOnMount: "always",
  });
}

/**
 * Konfirmasi gabung proses di modal Simpan Pesanan. Yang digabung hanya prosesnya (picking, cek, kirim),
 * nota / invoice tetap sendiri-sendiri. Dijalankan server ketika pesanan diproses.
 */
export default function OrderMergePicker({ candidates, value, onChange }: {
  candidates: any[];
  value: string[];
  onChange: (ids: string[]) => void;
}) {
  if (candidates.length === 0) return null;
  const isOn = (c: any) => c.linked_back || value.includes(c.id);
  const free = candidates.filter((c) => !c.linked_back);
  const allOn = candidates.every(isOn);
  return (
    <div className="border border-fuchsia-300 rounded-lg overflow-hidden text-[11px]">
      <div className="px-3 py-2 bg-fuchsia-50 text-fuchsia-900 space-y-0.5">
        <div className="flex items-center justify-between gap-2">
          <b className="inline-flex items-center gap-1.5"><Layers className="w-3.5 h-3.5" /> Proses bersama nota lain? ({candidates.filter(isOn).length}/{candidates.length})</b>
          {free.length > 0 && (
            <button type="button" onClick={() => onChange(allOn ? [] : free.map((c) => c.id))} className="font-semibold underline shrink-0">
              {allOn ? "Kosongkan" : "Pilih semua"}
            </button>
          )}
        </div>
        <p>Hanya prosesnya yang digabung (picking, cek, kirim). Nota dan nomor invoice tetap sendiri-sendiri.</p>
      </div>
      <div className="max-h-44 overflow-y-auto divide-y divide-slate-100">
        {candidates.map((c) => (
          <label key={c.id} className="flex items-center gap-2 px-3 py-1.5 cursor-pointer hover:bg-slate-50">
            <input type="checkbox" checked={isOn(c)} disabled={c.linked_back}
              onChange={(e) => onChange(e.target.checked ? [...value, c.id] : value.filter((v) => v !== c.id))} />
            <div className="flex-1 text-slate-800">
              <b>{c.invoice_no || c.order_no}</b> · {formatDate(c.date)} · {c.item_count} item · {formatCurrency(c.total_amount)}
              <div className="text-slate-500">
                {c.invoice_no ? FF_LABEL[c.fulfillment_status]?.text || c.fulfillment_status : "Pesanan belum diproses"}
                {c.picker_name ? ` · ${c.picker_name}` : ""}
                {c.group_no ? ` · grup ${c.group_no}` : ""}
                {c.linked_back ? " · diatur dari pesanan tersebut" : ""}
              </div>
            </div>
          </label>
        ))}
      </div>
    </div>
  );
}
