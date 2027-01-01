"use client";

import { useGoBack } from "@/lib/navigation";
import { SelectedItemImage } from "@/components/common/SelectedItemImage";
import React, { useState, useEffect, useMemo } from "react";
import { useRouter } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  ChevronLeft,
  Search,
  Trash2,
  Save,
  RotateCcw,
  FileText,
  Package,
} from "lucide-react";
import { useProductUnits } from "@/lib/productUnits";
import { UnitSelect, priceForUnit } from "@/components/common/UnitSelect";
import { api, formatCurrency, formatDateOnly } from "@/lib/api";
import { FormWeight } from "@/components/common/Weight";
import { CariSupplierModal } from "@/components/purchasing/CariSupplierModal";
import { CariItemModalMode1 } from "@/components/purchasing/CariItemModalMode1";
import { CariItemModal } from "@/components/purchasing/CariItemModal";
import { InlineItemSearchRow } from "@/components/common/InlineItemSearchRow";

type ReturnItemSource = "INVOICE" | "DIRECT";

interface UnifiedReturnItemRow {
  rowId: string;
  source: ReturnItemSource;
  // Invoice source fields
  purchase_id?: string;
  purchase_item_id?: string;
  invoice_no?: string;
  purchased_qty?: number;
  purchased_unit?: string;
  already_returned_qty?: number;
  remaining_qty?: number;
  current_stock?: number;
  // Direct source fields
  max_qty?: number; // stok batch, dalam satuan dasar
  mult?: number; // isi satuan baris terhadap satuan dasar (baris DIRECT)
  available_batches?: any[];
  // Common fields
  product_id: string;
  unit_id: string;
  code: string;
  name: string;
  brand: string;
  batch_number: string;
  expired_date: string | null;
  qty: number;
  unit: string;
  unit_price: number;
  discount_percent: number;
  item_condition: string;
  reason: string;
  total: number;
}

export default function PurchaseReturnNewPage() {
  const router = useRouter();
  const goBack = useGoBack("/purchasing/returns");
  const queryClient = useQueryClient();

  const [isSupplierModalOpen, setIsSupplierModalOpen] = useState(false);
  const [isInvoiceItemModalOpen, setIsInvoiceItemModalOpen] = useState(false);
  const [isDirectItemModalOpen, setIsDirectItemModalOpen] = useState(false);
  const [itemSearchKeyword, setItemSearchKeyword] = useState("");

  const [returnNo] = useState("Auto");
  const [returnDate] = useState(() => {
    const now = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${pad(now.getDate())}/${pad(now.getMonth() + 1)}/${now.getFullYear()} ${pad(now.getHours())}:${pad(now.getMinutes())}:${pad(now.getSeconds())}`;
  });

  const [selectedSupplier, setSelectedSupplier] = useState<any>(null);
  const [warehouseId, setWarehouseId] = useState("");
  const [ppnType, setPpnType] = useState<"Non" | "Include" | "Exclude">("Non");
  const [taxPercent, setTaxPercent] = useState<number>(0);
  const [notes, setNotes] = useState("");
  const [extraFee, setExtraFee] = useState<number>(0);
  const [deliveryMethod, setDeliveryMethod] = useState<"DIAMBIL" | "DIKIRIM">("DIAMBIL");

  const [items, setItems] = useState<UnifiedReturnItemRow[]>([]);
  const unitOptionsOf = useProductUnits(items.filter((i) => i.source === "DIRECT").map((i) => i.product_id));
  const [selectedRowIndex, setSelectedRowIndex] = useState<number | null>(null);

  const { data: suppliers = [] } = useQuery({
    queryKey: ["suppliers"],
    queryFn: async () => (await api.get("/suppliers")).data?.data || [],
  });

  const { data: warehouses = [] } = useQuery({
    queryKey: ["warehouses"],
    queryFn: async () => (await api.get("/warehouses")).data?.data || [],
  });

  const { data: units = [] } = useQuery({
    queryKey: ["units"],
    queryFn: async () => (await api.get("/units")).data?.data || [],
  });

  useEffect(() => {
    if (warehouses.length > 0 && !warehouseId) setWarehouseId(warehouses[0].id);
  }, [warehouses, warehouseId]);

  useEffect(() => {
    if (ppnType === "Include" || ppnType === "Exclude") setTaxPercent(11);
    else setTaxPercent(0);
  }, [ppnType]);

  const totalItemCount = useMemo(() => items.reduce((sum, it) => sum + (Number(it.qty) || 0), 0), [items]);
  const subTotal = useMemo(() => items.reduce((sum, it) => sum + (Number(it.total) || 0), 0), [items]);
  const taxAmount = useMemo(() => {
    if (taxPercent <= 0) return 0;
    if (ppnType === "Include") return (subTotal * taxPercent) / (100 + taxPercent);
    return (subTotal * taxPercent) / 100;
  }, [subTotal, taxPercent, ppnType]);
  const grandTotal = useMemo(() => {
    if (ppnType === "Include") return subTotal + (Number(extraFee) || 0);
    return subTotal + taxAmount + (Number(extraFee) || 0);
  }, [subTotal, taxAmount, extraFee, ppnType]);

  const handleItemFieldChange = (index: number, field: string, val: any) => {
    setItems((prev) => {
      const copy = [...prev];
      const row = { ...copy[index] };

      if (field === "qty") {
        let numVal = Number(val) || 0;
        const maxAllowed = row.source === "INVOICE" ? (row.remaining_qty ?? 999999) : ((row.max_qty ?? 999999) / (row.mult || 1));
        if (maxAllowed > 0 && numVal > maxAllowed) {
          alert(`Jumlah retur (${numVal}) tidak boleh melebihi sisa yang bisa diretur (${maxAllowed}).`);
          numVal = maxAllowed;
        }
        row.qty = numVal;
      } else if (field === "unit_price") {
        row.unit_price = Number(val) || 0;
      } else if (field === "discount_percent") {
        row.discount_percent = Number(val) || 0;
      } else if (field === "selected_batch") {
        const batch = row.available_batches?.find((b: any) => b.batch_number === val);
        if (batch) {
          row.batch_number = batch.batch_number;
          row.expired_date = batch.expired_date;
          row.max_qty = Number(batch.current_qty) || 0;
          { const eff = (row.max_qty ?? 0) / (row.mult || 1); if (row.qty > eff) row.qty = eff; }
          if (batch.purchase_price) row.unit_price = Number(batch.purchase_price);
        } else {
          row.batch_number = val;
        }
      } else {
        (row as any)[field] = val;
      }

      const discount = (row.qty * row.unit_price * (row.discount_percent || 0)) / 100;
      row.total = row.qty * row.unit_price - discount;
      copy[index] = row;
      return copy;
    });
  };

  const handleChangeRowUnit = (index: number, unitId: string) => {
    setItems((prev) => {
      const copy = [...prev];
      const row = { ...copy[index] };
      if (row.source !== "DIRECT") return prev;
      const opts = unitOptionsOf(row.product_id);
      const next = opts.find((o) => o.unit_id === unitId);
      if (!next) return prev;
      row.unit_price = priceForUnit(opts, row.unit_id, unitId, row.unit_price, "purchase");
      row.unit_id = unitId;
      row.unit = next.name;
      row.mult = next.multiplier;
      const eff = (row.max_qty ?? 0) / (row.mult || 1);
      if (row.max_qty != null && row.qty > eff) row.qty = Math.floor(eff * 100) / 100;
      const discount = (row.qty * row.unit_price * (row.discount_percent || 0)) / 100;
      row.total = row.qty * row.unit_price - discount;
      copy[index] = row;
      return copy;
    });
  };

  const handleDeleteSelectedRow = () => {
    if (selectedRowIndex === null || !items[selectedRowIndex]) return;
    setItems((prev) => prev.filter((_, i) => i !== selectedRowIndex));
    setSelectedRowIndex(null);
  };

  // Add items from invoice modal (Mode 1)
  const handleSelectFromInvoiceModal = (selectedList: any[]) => {
    setItems((prev) => {
      const copy = [...prev];
      selectedList.forEach((it) => {
        const rowId = `inv_${it.purchase_id}_${it.purchase_item_id || it.product_id}`;
        if (copy.some((ex) => ex.rowId === rowId)) return;

        const defaultQty = it.remaining_qty > 0 ? it.remaining_qty : it.purchased_qty;
        const discount = (defaultQty * it.unit_price * (it.discount_percent || 0)) / 100;

        if (!selectedSupplier && it.supplier_id) {
          const supp = suppliers.find((s: any) => s.id === it.supplier_id);
          if (supp) setSelectedSupplier(supp);
          else setSelectedSupplier({ id: it.supplier_id, name: it.supplier_name, code: "-" });
        }
        if (it.warehouse_id && it.warehouse_id !== warehouseId) setWarehouseId(it.warehouse_id);

        copy.push({
          rowId,
          source: "INVOICE",
          purchase_id: it.purchase_id,
          purchase_item_id: it.purchase_item_id,
          invoice_no: it.invoice_no,
          purchased_qty: Number(it.purchased_qty) || 0,
          purchased_unit: it.unit_name || it.unit,
          already_returned_qty: Number(it.already_returned_qty) || 0,
          remaining_qty: Number(it.remaining_qty) || 0,
          current_stock: Number(it.current_stock) || 0,
          product_id: it.product_id,
          unit_id: it.unit_id,
          code: it.product_code || it.code,
          name: it.product_name || it.name,
          brand: it.brand || "-",
          batch_number: it.batch_number || "",
          expired_date: it.expired_date || null,
          qty: defaultQty,
          unit: it.unit_name || it.unit,
          unit_price: Number(it.unit_price) || 0,
          discount_percent: Number(it.discount_percent) || 0,
          item_condition: "BAIK",
          reason: "",
          total: defaultQty * it.unit_price - discount,
        });
      });
      return copy;
    });
    if (selectedRowIndex === null && selectedList.length > 0) setSelectedRowIndex(0);
  };

  // Add item directly (Mode 2)
  const handleSelectDirectItem = async (product: any) => {
    if (items.some((it) => it.product_id === product.id && it.source === "DIRECT")) {
      alert(`Produk ${product.name} sudah ada di dalam tabel retur.`);
      return;
    }

    const defaultUnit = units.find((u: any) => u.name === "Pcs / Buah" || u.code === "PCS") || units[0];
    const unitId = product.base_unit_id || product.unit_id || defaultUnit?.id;
    const unitName = product.base_unit?.name || product.unit?.name || defaultUnit?.name || "PCS";
    let price = Number(product.purchase_price) || Number(product.cost_price) || 0;

    let batches: any[] = [];
    try {
      const res = await api.get(`/purchases/product-batches?product_id=${product.id}&warehouse_id=${warehouseId || ""}`);
      batches = res.data?.data || [];
    } catch (e) {}

    if (selectedSupplier?.id) {
      try {
        const histRes = await api.get(`/purchases/price-history?supplier_id=${selectedSupplier.id}&item_id=${product.id}`);
        const hist = histRes.data?.data;
        if (hist && hist.length > 0 && hist[0].unit_price) price = Number(hist[0].unit_price);
      } catch (e) {}
    }

    const firstBatch = batches[0];
    if (firstBatch?.purchase_price) price = Number(firstBatch.purchase_price);

    setItems((prev) => [
      ...prev,
      {
        rowId: `dir_${Date.now()}_${Math.random()}`,
        source: "DIRECT",
        max_qty: firstBatch?.current_qty || product.stock || 0,
        available_batches: batches,
        product_id: product.id,
        unit_id: unitId,
        code: product.code || "",
        name: product.name || "",
        brand: product.brand?.name || product.brand_name || "-",
        batch_number: firstBatch?.batch_number || product.batch_number || "",
        expired_date: firstBatch?.expired_date || product.expired_date || null,
        qty: 1,
        unit: unitName,
        unit_price: price,
        discount_percent: 0,
        item_condition: "BAIK",
        reason: "",
        total: price,
      },
    ]);
    if (selectedRowIndex === null) setSelectedRowIndex(items.length);
  };

  const handleResetForm = () => {
    if (items.length > 0 && !confirm("Kosongkan form untuk membuat Retur baru?")) return;
    setSelectedSupplier(null);
    setItems([]);
    setSelectedRowIndex(null);
    setNotes("");
    setExtraFee(0);
    setDeliveryMethod("DIAMBIL");
  };

  const createMutation = useMutation({
    mutationFn: async () => {
      if (!selectedSupplier?.id) throw new Error("Pilih supplier terlebih dahulu.");
      if (!warehouseId) throw new Error("Pilih gudang terlebih dahulu.");
      if (items.length === 0) throw new Error("Daftar item retur tidak boleh kosong.");

      for (const it of items) {
        if (it.qty <= 0) throw new Error(`Jumlah retur untuk ${it.name} harus lebih dari 0.`);
        if (it.source === "INVOICE" && it.remaining_qty !== undefined && it.qty > it.remaining_qty) {
          throw new Error(`Jumlah retur untuk ${it.name} (${it.qty}) melebihi sisa yang bisa diretur (${it.remaining_qty}).`);
        }
        if (it.source === "DIRECT" && it.max_qty && it.max_qty > 0 && it.qty * (it.mult || 1) > it.max_qty) {
          throw new Error(`Jumlah retur untuk ${it.name} (${it.qty} ${it.unit}) melebihi stok batch (${it.max_qty / (it.mult || 1)} ${it.unit}).`);
        }
      }

      const hasInvoice = items.some((it) => it.source === "INVOICE");
      const hasDirectOnly = items.every((it) => it.source === "DIRECT");
      const returnMode = hasDirectOnly ? "MODE_2" : "MODE_1";
      const defaultUnit = units.find((u: any) => u.name === "Pcs / Buah" || u.code === "PCS") || units[0];

      const payload = {
        return_mode: returnMode,
        delivery_method: deliveryMethod,
        purchase_id: items.find((it) => it.purchase_id)?.purchase_id,
        warehouse_id: warehouseId,
        supplier_id: selectedSupplier.id,
        tax_type: ppnType.toUpperCase(),
        tax_percent: taxPercent,
        other_cost: Number(extraFee) || 0,
        reason: notes || "Retur Pembelian Obat",
        computer_name: "WEB-CLIENT",
        items: items.map((it) => ({
          purchase_item_id: it.purchase_item_id,
          product_id: it.product_id,
          unit_id: it.unit_id || defaultUnit?.id,
          batch_number: it.batch_number,
          expired_date: it.expired_date,
          item_condition: it.item_condition || "BAIK",
          reason: it.reason || notes || "Retur Pembelian",
          original_invoice_no: it.invoice_no,
          brand: it.brand,
          purchased_qty: it.purchased_qty ?? it.qty,
          purchased_unit: it.purchased_unit ?? it.unit,
          qty: it.qty,
          unit_price: it.unit_price,
          discount_percent: it.discount_percent,
        })),
      };

      return await api.post("/purchases/returns", payload);
    },
    onSuccess: (res: any) => {
      queryClient.invalidateQueries({ queryKey: ["purchase-returns"] });
      queryClient.invalidateQueries({ queryKey: ["purchases"] });
      queryClient.invalidateQueries({ queryKey: ["inventory-balances"] });
      alert(`Draft Retur Pembelian berhasil disimpan dengan No: ${res.data?.data?.return_no || "RB-OK"}!\nStatus: DRAFT. Silakan lanjutkan ke tahap Verifikasi Gudang.`);
      router.push("/purchasing/returns");
    },
    onError: (err: any) => {
      alert("Gagal menyimpan retur: " + (err.response?.data?.message || err.message));
    },
  });

  const selectedItemRow = selectedRowIndex !== null ? items[selectedRowIndex] : null;

  return (
    <div className="bg-white border border-slate-200 rounded-lg p-1.5 sm:p-2 flex flex-col h-full min-h-0 text-xs select-none gap-1 overflow-y-auto md:overflow-hidden">
      {/* Header */}
      <div className="shrink-0 flex items-center justify-between border-b border-slate-200 pb-1">
        <div className="flex items-center gap-1.5">
          <button type="button" onClick={goBack}
            className="w-5 h-5 flex items-center justify-center rounded hover:bg-slate-100 text-slate-500 transition">
            <ChevronLeft className="w-4 h-4" />
          </button>
          <span className="w-1.5 h-3.5 bg-rose-500 rounded-xs inline-block" />
          <span className="font-bold text-slate-800 text-xs sm:text-sm">
            Retur Pembelian Baru
          </span>
          <span className="text-[10px] text-slate-500 hidden sm:inline">
            / Bisa per Item atau berdasarkan Nomor Faktur
          </span>
        </div>
        <button type="button" onClick={handleResetForm}
          className="h-6 px-2.5 bg-white hover:bg-slate-50 border border-slate-300 text-slate-700 rounded text-xs font-medium flex items-center gap-1 shadow-2xs transition active:scale-95">
          <RotateCcw className="w-3 h-3 text-slate-500" />
          <span>Baru</span>
        </button>
      </div>

      {/* Form Header */}
      <div className="shrink-0 bg-slate-50 p-1.5 rounded border border-slate-200 grid grid-cols-1 md:grid-cols-12 gap-1.5 text-xs">
        {/* Col 1 */}
        <div className="md:col-span-5 space-y-1">
          <div className="grid grid-cols-12 items-center gap-1">
            <label className="col-span-3 text-slate-600 font-semibold text-[11px]">No Transaksi :</label>
            <input readOnly value={returnNo}
              className="col-span-9 h-6 px-2 border border-slate-300 rounded bg-slate-100 text-[11px] font-mono text-slate-600 cursor-not-allowed" />
          </div>
          <div className="grid grid-cols-12 items-center gap-1">
            <label className="col-span-3 text-slate-600 font-semibold text-[11px]">Tanggal :</label>
            <input readOnly value={returnDate}
              className="col-span-9 h-6 px-2 border border-slate-300 rounded bg-slate-100 text-[11px] font-mono text-slate-600 cursor-not-allowed" />
          </div>
          <div className="grid grid-cols-12 items-center gap-1">
            <label className="col-span-3 text-slate-600 font-semibold text-[11px]">Supplier / PBF :</label>
            <div className="col-span-9 flex gap-1">
              <input readOnly placeholder="Pilih Supplier atau pilih item faktur..."
                value={selectedSupplier ? `${selectedSupplier.code ? selectedSupplier.code + " - " : ""}${selectedSupplier.name}` : ""}
                className="flex-1 h-6 px-2 border border-slate-300 rounded bg-white text-[11px] text-slate-800 truncate" />
              <button type="button" onClick={() => setIsSupplierModalOpen(true)}
                className="w-6 h-6 bg-slate-200 hover:bg-slate-300 text-slate-700 rounded flex items-center justify-center shrink-0">
                <Search className="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
        </div>

        {/* Col 2 */}
        <div className="md:col-span-4 space-y-1">
          <div className="grid grid-cols-12 items-center gap-1">
            <label className="col-span-4 text-slate-600 font-semibold text-[11px]">Dept / Gudang :</label>
            <select value={warehouseId} onChange={(e) => setWarehouseId(e.target.value)}
              className="col-span-8 h-6 px-1.5 border border-slate-300 rounded text-[11px] bg-white cursor-pointer truncate">
              {warehouses.map((w: any) => <option key={w.id} value={w.id}>{w.name}</option>)}
            </select>
          </div>
          <div className="grid grid-cols-12 items-center gap-1">
            <label className="col-span-4 text-slate-600 font-semibold text-[11px]">Pajak PPN :</label>
            <div className="col-span-8 flex items-center gap-1">
              <select value={ppnType} onChange={(e) => setPpnType(e.target.value as any)}
                className="flex-1 h-6 px-1 border border-slate-300 rounded text-[11px] bg-white">
                <option value="Non">Non</option>
                <option value="Include">Include</option>
                <option value="Exclude">Exclude</option>
              </select>
              <input type="number" value={taxPercent} onChange={(e) => setTaxPercent(Number(e.target.value) || 0)}
                disabled={ppnType === "Non"}
                className="w-12 h-6 px-1 border border-slate-300 rounded text-right text-[11px] disabled:bg-slate-100" />
              <span className="text-[11px] text-slate-500">%</span>
            </div>
          </div>
          <div className="grid grid-cols-12 items-center gap-1">
            <label className="col-span-4 text-slate-600 font-semibold text-[11px]">Keterangan :</label>
            <input type="text" placeholder="Alasan retur..." value={notes} onChange={(e) => setNotes(e.target.value)}
              className="col-span-8 h-6 px-2 border border-slate-300 rounded text-[11px] bg-white" />
          </div>
          <div className="grid grid-cols-12 items-center gap-1">
            <label className="col-span-4 text-slate-600 font-semibold text-[11px]">Metode Retur :</label>
            <select value={deliveryMethod} onChange={(e) => setDeliveryMethod(e.target.value as any)}
              className="col-span-8 h-6 px-1.5 border border-emerald-300 rounded text-[11px] font-semibold bg-emerald-50/40 text-emerald-900 cursor-pointer">
              <option value="DIAMBIL">Diambil Supplier</option>
              <option value="DIKIRIM">Dikirim ke Supplier</option>
            </select>
          </div>
        </div>

        {/* Col 3: Total box */}
        <div className="md:col-span-3 bg-white p-2 rounded border border-rose-200 flex flex-col justify-between shadow-2xs">
          <div className="flex items-center justify-between text-[11px] text-slate-600">
            <span>Total Item: <strong className="text-slate-800">{totalItemCount}</strong></span>
            <span>Jenis: <strong className="text-slate-800">{items.length}</strong></span>
          </div>
          <div className="text-right">
            <span className="text-[11px] text-slate-600 block">Total berat: <FormWeight rows={items} className="font-semibold text-slate-800" /></span>
            <span className="text-[10px] text-slate-500 uppercase tracking-wider font-semibold block">Total Nilai Retur</span>
            <span className="text-base sm:text-lg font-black text-rose-600 font-mono leading-none">{formatCurrency(grandTotal)}</span>
          </div>
        </div>
      </div>

      {/* Table + Sidebar */}
      <div className="flex-1 min-h-0 grid grid-cols-1 md:grid-cols-12 md:grid-rows-[minmax(0,1fr)] gap-1.5 overflow-hidden">
        <div className="md:col-span-10 border border-slate-300 rounded bg-white flex flex-col min-h-0 overflow-hidden">
          <div className="flex-1 overflow-auto">
            <table className="w-full text-[11px] text-left border-collapse whitespace-nowrap">
              <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 shadow-2xs">
                <tr>
                  <th className="py-1 px-1.5 text-center w-6 border-r border-slate-200">No</th>
                  <th className="py-1 px-1.5 text-center border-r border-slate-200 w-10">Tipe</th>
                  <th className="py-1 px-2 border-r border-slate-200">Kode & Nama Obat</th>
                  <th className="py-1 px-2 border-r border-slate-200">Faktur / Bets & ED</th>
                  <th className="py-1 px-1.5 text-center border-r border-slate-200">Kondisi</th>
                  <th className="py-1 px-2 text-right border-r border-slate-200">Ref Qty</th>
                  <th className="py-1 px-2 text-right border-r border-slate-200">Jml Retur</th>
                  <th className="py-1 px-1.5 border-r border-slate-200">Sat</th>
                  <th className="py-1 px-2 text-right border-r border-slate-200">Harga</th>
                  <th className="py-1 px-1.5 text-right border-r border-slate-200">Pot%</th>
                  <th className="py-1 px-2 border-r border-slate-200">Alasan</th>
                  <th className="py-1 px-2 text-right">Total</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 text-slate-800">
                {items.length === 0 ? (
                  <tr>
                    <td colSpan={12} className="py-16 text-center text-slate-400">
                      Belum ada item. Gunakan tombol <strong className="text-rose-600">+ dari Faktur</strong> atau <strong className="text-emerald-700">+ Item Langsung</strong> di bawah.
                    </td>
                  </tr>
                ) : (
                  items.map((it, idx) => {
                    const isSelected = selectedRowIndex === idx;
                    return (
                      <tr key={it.rowId} onClick={() => setSelectedRowIndex(idx)}
                        className={`cursor-pointer transition ${isSelected ? "bg-rose-100/70 font-semibold text-rose-950" : "hover:bg-rose-50/40"}`}>
                        <td className="py-1 px-1.5 text-center text-slate-500 border-r border-slate-100">{idx + 1}</td>
                        <td className="py-0.5 px-1 text-center border-r border-slate-100">
                          {it.source === "INVOICE" ? (
                            <span className="inline-flex items-center gap-0.5 px-1 py-0.2 bg-blue-100 text-blue-800 rounded text-[9px] font-bold">
                              <FileText className="w-2.5 h-2.5" />Faktur
                            </span>
                          ) : (
                            <span className="inline-flex items-center gap-0.5 px-1 py-0.2 bg-emerald-100 text-emerald-800 rounded text-[9px] font-bold">
                              <Package className="w-2.5 h-2.5" />Item
                            </span>
                          )}
                        </td>
                        <td className="py-1 px-2 border-r border-slate-100 max-w-[180px] truncate">
                          <strong className="block text-slate-900">{it.name}</strong>
                          <span className="font-mono text-[9.5px] text-slate-500">{it.code}</span>
                        </td>
                        <td className="py-0.5 px-1 border-r border-slate-100">
                          {it.source === "INVOICE" ? (
                            <div className="text-[10.5px]">
                              <div className="font-mono font-bold text-blue-700">{it.invoice_no || "-"}</div>
                              <div className="text-slate-500">Batch: {it.batch_number || "-"} | ED: {formatDateOnly(it.expired_date)}</div>
                            </div>
                          ) : it.available_batches && it.available_batches.length > 0 ? (
                            <select value={it.batch_number}
                              onChange={(e) => handleItemFieldChange(idx, "selected_batch", e.target.value)}
                              onClick={(e) => e.stopPropagation()}
                              className="h-5 px-1 border border-slate-300 rounded text-[10px] font-mono bg-white w-full max-w-[200px]">
                              {it.available_batches.map((b: any) => (
                                <option key={b.id || b.batch_number} value={b.batch_number}>
                                  {b.batch_number} (ED:{formatDateOnly(b.expired_date)} S:{b.current_qty})
                                </option>
                              ))}
                            </select>
                          ) : (
                            <div className="flex gap-1">
                              <input type="text" placeholder="No Batch" value={it.batch_number}
                                onChange={(e) => handleItemFieldChange(idx, "batch_number", e.target.value)}
                                onClick={(e) => e.stopPropagation()}
                                className="w-20 h-5 px-1 border border-slate-300 rounded text-[10px] font-mono" />
                              <input type="date" value={it.expired_date ? it.expired_date.split("T")[0] : ""}
                                onChange={(e) => handleItemFieldChange(idx, "expired_date", e.target.value)}
                                onClick={(e) => e.stopPropagation()}
                                className="w-24 h-5 px-1 border border-slate-300 rounded text-[10px]" />
                            </div>
                          )}
                        </td>
                        <td className="py-0.5 px-1 text-center border-r border-slate-100">
                          <select value={it.item_condition}
                            onChange={(e) => handleItemFieldChange(idx, "item_condition", e.target.value)}
                            onClick={(e) => e.stopPropagation()}
                            className="h-5 px-1 border border-slate-300 rounded text-[10px] bg-white font-medium">
                            <option value="BAIK">Baik</option>
                            <option value="RUSAK">Rusak</option>
                            <option value="KEDALUWARSA">Kadaluarsa</option>
                            <option value="TIDAK_SESUAI_SP">Tidak Sesuai</option>
                          </select>
                        </td>
                        <td className="py-1 px-2 text-right font-mono font-bold border-r border-slate-100">
                          {it.source === "INVOICE" ? (
                            <span className="text-emerald-700">{it.remaining_qty ?? "-"}</span>
                          ) : (
                            <span className="text-blue-700">{it.max_qty == null ? "-" : it.max_qty / (it.mult || 1)}</span>
                          )}
                        </td>
                        <td className="py-0.5 px-1 text-right border-r border-slate-100">
                          <input type="number" min="0.01" step="any" value={it.qty || ""}
                            max={it.source === "INVOICE" ? it.remaining_qty : (it.max_qty ?? 0) / (it.mult || 1)}
                            onChange={(e) => handleItemFieldChange(idx, "qty", parseFloat(e.target.value) || 0)}
                            onClick={(e) => e.stopPropagation()}
                            className="w-16 h-5 px-1 py-0 border border-slate-300 rounded text-right text-[11px] font-bold text-rose-700 bg-white focus:outline-none focus:border-rose-500" />
                        </td>
                        <td className="py-1 px-1.5 border-r border-slate-100"><UnitSelect options={it.source === "DIRECT" ? unitOptionsOf(it.product_id) : []} unitId={it.unit_id} name={it.unit} onPick={(u) => handleChangeRowUnit(idx, u)} /></td>
                        <td className="py-0.5 px-1 text-right border-r border-slate-100">
                          {it.source === "INVOICE" ? (
                            <span className="font-mono text-slate-700">{formatCurrency(it.unit_price)}</span>
                          ) : (
                            <input type="number" min="0" step="any" value={it.unit_price || ""}
                              onChange={(e) => handleItemFieldChange(idx, "unit_price", parseFloat(e.target.value) || 0)}
                              onClick={(e) => e.stopPropagation()}
                              className="w-20 h-5 px-1 py-0 border border-slate-300 rounded text-right text-[11px] font-mono bg-white focus:outline-none" />
                          )}
                        </td>
                        <td className="py-0.5 px-1 text-right border-r border-slate-100">
                          <input type="number" min="0" max="100" step="any" value={it.discount_percent || ""}
                            onChange={(e) => handleItemFieldChange(idx, "discount_percent", parseFloat(e.target.value) || 0)}
                            onClick={(e) => e.stopPropagation()}
                            className="w-12 h-5 px-1 py-0 border border-slate-300 rounded text-right text-[11px] font-mono bg-white focus:outline-none" />
                        </td>
                        <td className="py-0.5 px-1 border-r border-slate-100">
                          <input type="text" placeholder="Alasan..." value={it.reason || ""}
                            onChange={(e) => handleItemFieldChange(idx, "reason", e.target.value)}
                            onClick={(e) => e.stopPropagation()}
                            className="w-28 h-5 px-1 py-0 border border-slate-300 rounded text-[10.5px] bg-white focus:outline-none" />
                        </td>
                        <td className="py-1 px-2 text-right font-mono font-bold text-rose-700 whitespace-nowrap">
                          {formatCurrency(it.total)}
                        </td>
                      </tr>
                    );
                  })
                )}
                <InlineItemSearchRow
                  rowNumber={items.length + 1}
                  leadingCells={1}
                  trailingCells={9}
                  onOpenModal={(kw) => {
                    setItemSearchKeyword(kw);
                    setIsDirectItemModalOpen(true);
                  }}
                />
              </tbody>
            </table>
          </div>
        </div>

        {/* Sidebar */}
        <div className="md:col-span-2 border border-slate-300 rounded bg-white p-2 flex flex-col justify-between overflow-y-auto h-full min-h-0 text-xs">
          <div className="space-y-1.5">
            <h4 className="text-[10.5px] font-bold text-slate-700 border-b border-slate-100 pb-1 flex items-center justify-between">
              <span>Detail Item</span>
              {selectedItemRow && <span className="text-[9.5px] text-rose-600 font-mono">{selectedItemRow.code}</span>}
            </h4>
            {selectedItemRow ? (
              <div className="space-y-1 text-slate-600 text-[10.5px]">
                <SelectedItemImage productId={selectedItemRow.product_id} alt={selectedItemRow.name} />
                <strong className="text-slate-800 text-[11px] block leading-tight">{selectedItemRow.name}</strong>
                {selectedItemRow.source === "INVOICE" && (
                  <div className="flex justify-between pt-0.5 border-t border-slate-100">
                    <span className="text-slate-500">No Faktur:</span>
                    <span className="font-mono text-blue-700">{selectedItemRow.invoice_no}</span>
                  </div>
                )}
                <div className="flex justify-between">
                  <span className="text-slate-500">Batch:</span>
                  <span className="font-mono text-slate-800">{selectedItemRow.batch_number || "-"}</span>
                </div>
                <div className="flex justify-between">
                  <span className="text-slate-500">ED:</span>
                  <span className="font-mono">{formatDateOnly(selectedItemRow.expired_date)}</span>
                </div>
                <div className="flex justify-between border-t border-slate-100 pt-0.5">
                  <span className="text-slate-500">{selectedItemRow.source === "INVOICE" ? "Sisa Retur:" : "Stok Bets:"}</span>
                  <span className={`font-mono font-bold ${selectedItemRow.source === "INVOICE" ? "text-emerald-700" : "text-blue-700"}`}>
                    {selectedItemRow.source === "INVOICE" ? selectedItemRow.remaining_qty : (selectedItemRow.max_qty ?? 0) / (selectedItemRow.mult || 1)} {selectedItemRow.unit}
                  </span>
                </div>
                <div className="flex justify-between">
                  <span className="text-slate-500">Jml Retur:</span>
                  <span className="font-mono font-bold text-rose-700">{selectedItemRow.qty} {selectedItemRow.unit}</span>
                </div>
                <div className="flex justify-between">
                  <span className="text-slate-500">Subtotal:</span>
                  <span className="font-mono font-bold text-slate-900">{formatCurrency(selectedItemRow.total)}</span>
                </div>
              </div>
            ) : (
              <div className="py-8 text-center text-slate-400 italic text-[10.5px]">Klik baris item untuk detail.</div>
            )}
          </div>
          <div className="text-[10px] text-slate-400 border-t border-slate-100 pt-1 text-center">Standar Retur CDOB</div>
        </div>
      </div>

      {/* Action Buttons */}
      <div className="flex flex-wrap items-center gap-1.5 shrink-0 py-0.5">
        <button type="button" onClick={() => setIsInvoiceItemModalOpen(true)}
          className="h-6 px-2.5 bg-blue-50 hover:bg-blue-100 border border-blue-300 text-blue-800 rounded text-[11px] font-semibold flex items-center gap-1 shadow-2xs transition active:scale-95">
          <FileText className="w-3 h-3" />
          <span>+ dari Faktur</span>
        </button>

        <button type="button" onClick={() => setIsDirectItemModalOpen(true)}
          className="h-6 px-2.5 bg-emerald-50 hover:bg-emerald-100 border border-emerald-300 text-emerald-800 rounded text-[11px] font-semibold flex items-center gap-1 shadow-2xs transition active:scale-95">
          <Package className="w-3 h-3" />
          <span>+ Item Langsung</span>
        </button>

        <button type="button" onClick={handleDeleteSelectedRow} disabled={selectedRowIndex === null}
          className="w-6 h-6 bg-white hover:bg-slate-50 border border-slate-300 text-slate-700 rounded flex items-center justify-center shadow-2xs transition disabled:opacity-40">
          <Trash2 className="w-3 h-3 text-rose-500" />
        </button>

        <button type="button" disabled={createMutation.isPending} onClick={() => createMutation.mutate()}
          className="h-6 px-3 bg-[#009b62] hover:bg-[#008754] text-white font-semibold rounded text-[11px] flex items-center gap-1 shadow-2xs transition active:scale-95 disabled:opacity-50">
          <Save className="w-3 h-3 stroke-[2.5]" />
          <span>{createMutation.isPending ? "Menyimpan..." : "Simpan"}</span>
        </button>
      </div>

      {/* Modals */}
      <CariSupplierModal isOpen={isSupplierModalOpen} onClose={() => setIsSupplierModalOpen(false)}
        onSelect={(supp) => setSelectedSupplier(supp)} />

      <CariItemModalMode1 isOpen={isInvoiceItemModalOpen} onClose={() => setIsInvoiceItemModalOpen(false)}
        onSelect={handleSelectFromInvoiceModal}
        defaultWarehouseId={warehouseId}
        supplierId={selectedSupplier?.id || ""} />

      <CariItemModal isOpen={isDirectItemModalOpen} onClose={() => { setIsDirectItemModalOpen(false); setItemSearchKeyword(""); }}
        onSelect={handleSelectDirectItem}
        defaultWarehouseId={warehouseId}
        initialKeyword={itemSearchKeyword} />
    </div>
  );
}
