"use client";

import React, { useState } from "react";
import { useRouter } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  Plus,
  Trash2,
  Printer,
  Save,
  Search,
  ChevronLeft as BackIcon,
  AlertCircle,
  X,
} from "lucide-react";
import { api, formatDate } from "@/lib/api";
import { BatchSelect } from "@/components/inventory/StockDocParts";
import ItemSearchModal from "@/components/inventory/ItemSearchModal";
import { useProductUnits } from "@/lib/productUnits";
import { UnitSelect } from "@/components/common/UnitSelect";

export default function NewTransferPage() {
  const router = useRouter();
  const queryClient = useQueryClient();

  const [dateStr, setDateStr] = useState(() => new Date().toLocaleDateString("en-CA"));
  const [receiveNow, setReceiveNow] = useState(false);
  const [selectedOrderId, setSelectedOrderId] = useState<string | null>(null);
  const [selectedOrderNo, setSelectedOrderNo] = useState("");
  const [fromWarehouseId, setFromWarehouseId] = useState("");
  const [toWarehouseId, setToWarehouseId] = useState("");
  const [notes, setNotes] = useState("");
  const [items, setItems] = useState<any[]>([]);
  const [selectedItemIndex, setSelectedItemIndex] = useState<number | null>(null);
  const [itemSearchOpen, setItemSearchOpen] = useState(false);
  const [orderModalOpen, setOrderModalOpen] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const unitOptionsOf = useProductUnits(items.map((it) => it.product_id));

  const { data: warehouses = [] } = useQuery({
    queryKey: ["warehouses"],
    queryFn: async () => {
      const res = await api.get("/warehouses");
      return res.data?.data || [];
    },
  });

  const { data: transferOrders = [] } = useQuery({
    queryKey: ["transfer-orders-lookup"],
    queryFn: async () => {
      const res = await api.get("/inventory/transfer-orders");
      return res.data?.data || [];
    },
  });

  const openOrders = transferOrders.filter((o: any) => o.status !== "COMPLETED" && o.status !== "CANCELLED");

  React.useEffect(() => {
    if (warehouses.length > 0) {
      if (!fromWarehouseId) setFromWarehouseId(warehouses[0].id);
      if (!toWarehouseId && warehouses.length > 1) {
        setToWarehouseId(warehouses[1].id);
      } else if (!toWarehouseId) {
        setToWarehouseId(warehouses[0].id);
      }
    }
  }, [warehouses, fromWarehouseId, toWarehouseId]);

  const createMutation = useMutation({
    mutationFn: async (payload: any) => {
      return await api.post("/inventory/transfers", payload);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["transfers"] });
      queryClient.invalidateQueries({ queryKey: ["transfer-orders"] });
      queryClient.invalidateQueries({ queryKey: ["stock-balances"] });
      router.push("/inventory/transfers");
    },
    onError: (err: any) => {
      setErrorMsg(err.response?.data?.message || "Gagal menyimpan item transfer");
    },
  });

  const handleSelectOrder = (ord: any) => {
    setSelectedOrderId(ord.id);
    setSelectedOrderNo(ord.order_no);
    setFromWarehouseId(ord.from_warehouse_id);
    setToWarehouseId(ord.to_warehouse_id);

    if (ord.items && ord.items.length > 0) {
      const orderItems = ord.items.filter((it: any) => (it.qty || 0) - (it.received_qty || 0) > 0).map((it: any) => ({
        product_id: it.product_id,
        product_code: it.product_code || it.product?.code,
        product_name: it.product_name || it.product?.name,
        brand: it.brand || "-",
        qty: (it.qty || 0) - (it.received_qty || 0),
        batch: null,
        unit_id: it.unit_id,
        unit_name: it.unit_name || "PCS",
      }));
      setItems(orderItems);
    }
    setOrderModalOpen(false);
  };

  const handleAddItemFromPicker = (selectedProducts: any[]) => {
    const newItems = [...items];
    selectedProducts.forEach((p) => {
      // Obat yang sama boleh lebih dari satu baris (batch berbeda)
      newItems.push({
        product_id: p.id,
        product_code: p.code,
        product_name: p.name,
        brand: p.brand?.name || "-",
        qty: 1,
        batch: null,
        unit_id: p.base_unit_id || null,
        unit_name: p.base_unit?.name || p.unit_name || "PCS",
      });
    });
    setItems(newItems);
  };

  const branchOf = (id: string) => warehouses.find((w: any) => w.id === id)?.branch_id;
  const sameBranch = !!fromWarehouseId && branchOf(fromWarehouseId) === branchOf(toWarehouseId);

  const updateItemRow = (idx: number, field: string, val: any) => {
    const updated = [...items];
    updated[idx] = { ...updated[idx], [field]: val };
    setItems(updated);
  };

  const handleChangeUnit = (idx: number, unitId: string) => {
    const next = unitOptionsOf(items[idx].product_id).find((o) => o.unit_id === unitId);
    if (!next) return;
    const updated = [...items];
    updated[idx] = { ...items[idx], unit_id: unitId, unit_name: next.name };
    setItems(updated);
  };

  const removeItemRow = (idx: number) => {
    const updated = items.filter((_, i) => i !== idx);
    setItems(updated);
    setSelectedItemIndex(null);
  };

  const totalItemsCount = items.reduce((acc, it) => acc + (Number(it.qty) || 0), 0);

  const handleSave = () => {
    if (items.length === 0) {
      setErrorMsg("Harap masukkan minimal 1 item untuk ditransfer!");
      return;
    }
    if (fromWarehouseId === toWarehouseId) {
      setErrorMsg("Gudang asal (Keluar Dari) dan gudang tujuan (Masuk Ke) tidak boleh sama!");
      return;
    }
    setErrorMsg(null);
    createMutation.mutate({
      transfer_order_id: selectedOrderId || null,
      from_warehouse_id: fromWarehouseId,
      to_warehouse_id: toWarehouseId,
      date: dateStr,
      receive_now: sameBranch && receiveNow,
      notes,
      items: items.map((it) => ({
        product_id: it.product_id,
        product_code: it.product_code,
        product_name: it.product_name,
        brand: it.brand,
        qty: Number(it.qty),
        ...(it.batch === null || it.batch === undefined ? {} : { batch_number: it.batch }),
      })),
    });
  };

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1 text-xs select-none">
      {/* 1. TOP HEADER */}
      <div className="shrink-0 flex items-center justify-between border-b border-slate-200 pb-1">
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => router.back()}
            className="text-slate-600 hover:text-slate-900"
          >
            <BackIcon className="w-4 h-4" />
          </button>
          <h1 className="text-sm font-bold text-slate-800">
            Item Transfer Baru
          </h1>
        </div>
      </div>

      {errorMsg && (
        <div className="p-2 bg-red-50 border border-red-200 text-red-700 rounded text-xs flex items-center gap-1.5">
          <AlertCircle className="w-4 h-4 shrink-0" />
          <span>{errorMsg}</span>
        </div>
      )}

      {/* 2. FORM FIELDS (Screenshot 12) */}
      <div className="shrink-0 bg-white p-2.5 rounded border border-slate-200 shadow-2xs space-y-2 text-[11px]">
        <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
          <div className="space-y-1.5">
            <div className="flex items-center">
              <label className="w-24 text-slate-600 font-semibold">No Transaksi :</label>
              <input
                type="text"
                disabled
                value="Auto"
                className="flex-1 h-6 px-2 border border-slate-300 rounded bg-slate-50 text-[11px] text-slate-500"
              />
            </div>
            <div className="flex items-center">
              <label className="w-24 text-slate-600 font-semibold">Keluar Dari :</label>
              <select
                value={fromWarehouseId}
                onChange={(e) => {
                  setFromWarehouseId(e.target.value);
                  setItems((prev) => prev.map((it) => ({ ...it, batch: null })));
                }}
                className="flex-1 h-6 px-2 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-emerald-500"
              >
                {warehouses.map((w: any) => (
                  <option key={w.id} value={w.id}>
                    {w.name}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="space-y-1.5">
            <div className="flex items-center">
              <label className="w-20 text-slate-600 font-semibold">Tanggal :</label>
              <input
                type="date"
                value={dateStr}
                onChange={(e) => setDateStr(e.target.value)}
                className="flex-1 h-6 px-2 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-emerald-500"
              />
            </div>
            <div className="flex items-center">
              <label className="w-20 text-slate-600 font-semibold">Masuk Ke :</label>
              <select
                value={toWarehouseId}
                onChange={(e) => setToWarehouseId(e.target.value)}
                className="flex-1 h-6 px-2 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-emerald-500"
              >
                {warehouses.map((w: any) => (
                  <option key={w.id} value={w.id}>
                    {w.name}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="space-y-1.5">
            <div className="flex items-center">
              <label className="w-20 text-slate-600 font-semibold">Pesanan :</label>
              <div className="flex-1 flex gap-1">
                <input
                  type="text"
                  placeholder="Pilih pesanan transfer..."
                  readOnly
                  value={selectedOrderNo}
                  className="w-full h-6 px-2 border border-slate-300 rounded text-[11px] bg-slate-50 focus:outline-none"
                />
                <button
                  type="button"
                  onClick={() => setOrderModalOpen(true)}
                  className="h-6 w-7 bg-white hover:bg-slate-100 border border-slate-300 rounded flex items-center justify-center text-slate-600"
                  title="Pilih Pesanan"
                >
                  <Search className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
            <label className={`flex items-center gap-1.5 h-6 ${sameBranch ? "text-slate-700" : "text-slate-400"}`}>
              <input type="checkbox" disabled={!sameBranch} checked={sameBranch && receiveNow} onChange={(e) => setReceiveNow(e.target.checked)} />
              {sameBranch ? "Langsung diterima (gudang satu lokasi)" : "Cabang lain: diterima oleh gudang tujuan"}
            </label>
          </div>
        </div>
      </div>

      {/* 3. ITEM TABLE (6 Columns matching Screenshot 12) */}
      <div className="flex-1 min-h-0 bg-white border border-slate-300 rounded overflow-auto shadow-2xs">
        <table className="w-full text-left text-[11px] border-collapse">
          <thead className="sticky top-0 z-10 bg-slate-50 shadow-2xs">
            <tr className="bg-slate-50 border-b border-slate-300 text-slate-700 font-semibold">
              <th className="py-1 px-2 border-r border-slate-200 text-center w-10">No</th>
              <th className="py-1 px-2.5 border-r border-slate-200">Kode</th>
              <th className="py-1 px-2.5 border-r border-slate-200">Keterangan</th>
              <th className="py-1 px-2.5 border-r border-slate-200">Merek</th>
              <th className="py-1 px-2.5 border-r border-slate-200 w-72">Batch &amp; ED</th>
              <th className="py-1 px-2.5 border-r border-slate-200 text-right w-24">Jumlah</th>
              <th className="py-1 px-2.5 text-center w-24">Satuan</th>
            </tr>
          </thead>
          <tbody>
            {items.length === 0 ? (
              <tr>
                <td colSpan={7} className="py-24 text-center text-slate-400">
                  No data
                </td>
              </tr>
            ) : (
              items.map((it, idx) => {
                const isSelected = selectedItemIndex === idx;
                return (
                  <tr
                    key={idx}
                    onClick={() => setSelectedItemIndex(idx)}
                    className={`border-b border-slate-200 cursor-pointer ${
                      isSelected ? "bg-amber-100" : "hover:bg-slate-50"
                    }`}
                  >
                    <td className="py-1 px-2 border-r border-slate-200 text-center text-slate-600">
                      {idx + 1}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 font-medium text-slate-800">
                      {it.product_code}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 font-medium text-slate-800">
                      {it.product_name}
                    </td>
                    <td className="py-1 px-2.5 border-r border-slate-200 text-slate-600">
                      {it.brand}
                    </td>
                    <td className="py-0.5 px-1 border-r border-slate-200">
                      <BatchSelect
                        productId={it.product_id}
                        warehouseId={fromWarehouseId}
                        value={it.batch ?? null}
                        onChange={(v) => updateItemRow(idx, "batch", v)}
                        className="w-full h-6 px-1 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-emerald-500"
                      />
                    </td>
                    <td className="py-0.5 px-1 border-r border-slate-200 text-right">
                      <input
                        type="number"
                        min="0"
                        step="any"
                        value={it.qty}
                        onChange={(e) => updateItemRow(idx, "qty", Number(e.target.value))}
                        className="w-full h-6 px-1.5 text-right border border-slate-300 rounded text-[11px] focus:outline-none focus:border-emerald-500"
                      />
                    </td>
                    <td className="py-1 px-2.5 text-center text-slate-600">
                      <UnitSelect options={unitOptionsOf(it.product_id)} unitId={it.unit_id} name={it.unit_name} disabled={!!selectedOrderId} onPick={(u) => handleChangeUnit(idx, u)} />
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      {/* 4. TABLE ACTIONS & SUMMARY BAR */}
      <div className="shrink-0 flex flex-col sm:flex-row sm:items-center justify-between gap-2 py-1 text-[11px]">
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => setItemSearchOpen(true)}
            className="h-6 px-2.5 bg-white border border-slate-300 hover:bg-slate-50 text-slate-700 font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs"
          >
            <span>+ Item</span>
          </button>
          <button
            type="button"
            disabled={selectedItemIndex === null}
            onClick={() => selectedItemIndex !== null && removeItemRow(selectedItemIndex)}
            className="h-6 w-7 bg-white border border-slate-300 hover:bg-slate-50 text-red-500 rounded flex items-center justify-center shadow-2xs disabled:opacity-40"
            title="Hapus Baris"
          >
            <Trash2 className="w-3.5 h-3.5" />
          </button>
        </div>

        <div className="flex items-center gap-4">
          <div className="flex items-center gap-1.5">
            <label className="text-slate-600 font-semibold">Keterangan :</label>
            <input
              type="text"
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              placeholder="Catatan item transfer..."
              className="h-6 w-80 px-2 border border-slate-300 rounded text-[11px] focus:outline-none focus:border-emerald-500"
            />
          </div>
          <div className="flex items-center gap-2">
            <span className="text-slate-600 font-semibold">Item :</span>
            <span className="font-bold text-slate-800 border border-dashed border-slate-300 px-2 py-0.5 rounded bg-slate-50">
              {totalItemsCount.toFixed(2)}
            </span>
          </div>
        </div>
      </div>

      {/* 5. BOTTOM TOOLBAR (Matching Screenshot 12) */}
      <div className="shrink-0 flex items-center gap-1.5 pt-1 border-t border-slate-200">
        <button
          type="button"
          onClick={() => {
            setItems([]);
            setNotes("");
            setSelectedOrderId(null);
            setSelectedOrderNo("");
            setSelectedItemIndex(null);
          }}
          className="h-6 px-2.5 bg-white border border-slate-300 hover:bg-slate-50 text-slate-700 font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs"
        >
          <Plus className="w-3.5 h-3.5" />
          <span>+ Tambah</span>
        </button>

        <button
          type="button"
          onClick={handleSave}
          disabled={createMutation.isPending}
          className="h-6 px-3 bg-[#00c875] hover:bg-[#00b066] text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition active:scale-95 disabled:opacity-50"
        >
          <Save className="w-3.5 h-3.5" />
          <span>{createMutation.isPending ? "Menyimpan..." : "Simpan"}</span>
        </button>

        <button
          type="button"
          onClick={() => router.push("/inventory/transfers")}
          className="h-6 px-2.5 bg-white border border-slate-300 hover:bg-slate-50 text-red-600 font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs"
        >
          <Trash2 className="w-3.5 h-3.5" />
          <span>Tutup</span>
        </button>

        <button
          type="button"
          onClick={() => window.print()}
          className="h-6 px-2.5 bg-white border border-slate-300 hover:bg-slate-50 text-slate-700 font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs"
        >
          <Printer className="w-3.5 h-3.5" />
          <span>Cetak</span>
        </button>
      </div>

      {/* Modal Cari Item */}
      <ItemSearchModal
        isOpen={itemSearchOpen}
        onClose={() => setItemSearchOpen(false)}
        onSelect={handleAddItemFromPicker}
      />

      {/* Modal Pilih Pesanan Transfer */}
      {orderModalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/45 backdrop-blur-xs p-4 select-none">
          <div className="bg-white rounded-lg shadow-xl w-full max-w-xl border border-slate-300 overflow-hidden text-[11px]">
            <div className="flex items-center justify-between px-3 py-2 bg-slate-50 border-b border-slate-200">
              <h3 className="font-bold text-slate-800">Pilih Pesanan Item Transfer</h3>
              <button
                type="button"
                onClick={() => setOrderModalOpen(false)}
                className="text-slate-400 hover:text-slate-600"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="max-h-80 overflow-y-auto p-2">
              <table className="w-full text-left border-collapse">
                <thead>
                  <tr className="bg-slate-50 border-b border-slate-200 font-semibold text-slate-600">
                    <th className="py-1 px-2">No Transaksi</th>
                    <th className="py-1 px-2">Tanggal</th>
                    <th className="py-1 px-2">Dari</th>
                    <th className="py-1 px-2">Tujuan</th>
                    <th className="py-1 px-2 text-right">Pesan</th>
                    <th className="py-1 px-2 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {openOrders.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="py-8 text-center text-slate-400">
                        Tidak ada pesanan transfer
                      </td>
                    </tr>
                  ) : (
                    openOrders.map((ord: any) => (
                      <tr key={ord.id} className="border-b border-slate-100 hover:bg-slate-50">
                        <td className="py-1 px-2 font-medium text-slate-800">{ord.order_no}</td>
                        <td className="py-1 px-2 text-slate-600">{formatDate(ord.date)}</td>
                        <td className="py-1 px-2 text-slate-600">{ord.from_warehouse?.name || "UTAMA"}</td>
                        <td className="py-1 px-2 text-slate-600">{ord.to_warehouse?.name || "-"}</td>
                        <td className="py-1 px-2 text-right font-medium text-slate-800">
                          {ord.total_qty || 0}
                        </td>
                        <td className="py-1 px-2 text-right">
                          <button
                            type="button"
                            onClick={() => handleSelectOrder(ord)}
                            className="px-2 py-0.5 bg-[#00c875] text-white font-semibold rounded text-[10px]"
                          >
                            Pilih
                          </button>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
