"use client";

import React, { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Download, ShoppingCart } from "lucide-react";
import { useRouter } from "next/navigation";
import { api } from "@/lib/api";
import { downloadCSV } from "@/lib/reportExport";
import { btn, Card, Field, inputCls, num, Page, rp, Stat, Table } from "@/components/pharma-ui";

export default function PurchaseSuggestionsPage() {
  const router = useRouter();
  const [days, setDays] = useState(30);
  const [cover, setCover] = useState(14);
  const [qty, setQty] = useState<Record<string, number>>({});
  const [picked, setPicked] = useState<Record<string, boolean>>({});
  const { data, isLoading } = useQuery<any>({
    queryKey: ["purchase-suggestions", days, cover],
    queryFn: async () => (await api.get(`/purchases/suggestions?days=${days}&cover_days=${cover}`)).data?.data,
  });
  const items: any[] = data?.items || [];
  const q = (r: any) => qty[r.product_id] ?? r.suggested;
  const chosen = items.filter((r) => picked[r.product_id] ?? true);
  const est = chosen.reduce((s, r) => s + q(r) * Number(r.last_price || 0), 0);
  const suppliers = useMemo(() => new Set(chosen.map((r) => r.supplier_name || "-")).size, [chosen]);

  const exportCSV = () =>
    downloadCSV("usulan-pembelian", ["Kode", "Nama", "Satuan", "Stok", "Min", "Terjual", "Rata2/hari", "Usulan", "Harga terakhir", "Supplier", "Estimasi"],
      chosen.map((r) => [r.code, r.name, r.unit_name, r.stock, r.min_stock, r.sold_qty, r.avg_daily, q(r), r.last_price, r.supplier_name, q(r) * r.last_price]));

  // Kirim ke form Pesanan Pembelian lewat sessionStorage
  const toPO = () => {
    sessionStorage.setItem("po_suggestion", JSON.stringify(chosen.map((r) => ({ product_id: r.product_id, code: r.code, name: r.name, unit_id: r.unit_id, unit_name: r.unit_name, qty: q(r), unit_price: r.last_price, supplier_id: r.supplier_id, supplier_name: r.supplier_name, stock: r.stock }))));
    router.push("/purchasing/orders/new?from=suggestion");
  };

  return (
    <Page
      title="Usulan Pembelian"
      subtitle="Dihitung dari rata-rata penjualan harian × hari persediaan yang diinginkan, minimal sebesar stok minimum, dikurangi stok saat ini."
      actions={<>
        <button className={btn.ghost} disabled={!chosen.length} onClick={exportCSV}><Download className="w-4 h-4" /> CSV</button>
        <button className={btn.primary} disabled={!chosen.length} onClick={toPO}><ShoppingCart className="w-4 h-4" /> Buat PO</button>
      </>}
    >
      <Card className="p-3 flex flex-wrap items-end gap-3">
        <Field label="Dasar penjualan (hari terakhir)"><input type="number" min={1} className={inputCls + " w-36"} value={days} onChange={(e) => setDays(Math.max(1, Number(e.target.value) || 30))} /></Field>
        <Field label="Stok cukup untuk (hari)"><input type="number" min={1} className={inputCls + " w-36"} value={cover} onChange={(e) => setCover(Math.max(1, Number(e.target.value) || 14))} /></Field>
      </Card>
      <div className="grid grid-cols-2 md:grid-cols-3 gap-3">
        <Stat label="Item diusulkan" value={`${chosen.length} / ${items.length}`} />
        <Stat label="Supplier" value={suppliers} />
        <Stat label="Estimasi nilai" value={rp(est)} tone="warn" />
      </div>
      <Card>
        <Table head={["", "Item", "Stok", "Min", "Terjual", "Rata²/hari", "Usulan", "Harga terakhir", "Supplier terakhir", "Estimasi"]} empty={!isLoading && items.length === 0} emptyText="Semua stok masih mencukupi">
          {items.map((r) => (
            <tr key={r.product_id} className="hover:bg-slate-50">
              <td className="px-3 py-2"><input type="checkbox" checked={picked[r.product_id] ?? true} onChange={(e) => setPicked({ ...picked, [r.product_id]: e.target.checked })} /></td>
              <td className="px-3 py-2 font-medium">{r.name}<div className="text-[11px] text-slate-400">{r.code} · {r.unit_name}</div></td>
              <td className={"px-3 py-2 text-right " + (r.stock <= 0 ? "text-rose-600 font-semibold" : "")}>{num(r.stock, 2)}</td>
              <td className="px-3 py-2 text-right">{num(r.min_stock)}</td>
              <td className="px-3 py-2 text-right">{num(r.sold_qty, 2)}</td>
              <td className="px-3 py-2 text-right">{num(r.avg_daily, 2)}</td>
              <td className="px-3 py-2 w-28"><input type="number" min={1} className={inputCls} value={q(r)} onChange={(e) => setQty({ ...qty, [r.product_id]: Math.max(1, Number(e.target.value) || 1) })} /></td>
              <td className="px-3 py-2 text-right">{rp(r.last_price)}</td>
              <td className="px-3 py-2">{r.supplier_name || "-"}</td>
              <td className="px-3 py-2 text-right font-semibold">{rp(q(r) * r.last_price)}</td>
            </tr>
          ))}
        </Table>
      </Card>
    </Page>
  );
}
