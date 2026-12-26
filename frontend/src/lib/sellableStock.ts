import { useEffect, useRef, type Dispatch, type SetStateAction } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";

export interface UnitOption { unit_id: string; name: string; multiplier: number; selling_price: number }

// Stok satu obat di satu gudang, dalam satuan dasar. available = stock - held (ditahan nota di Picker/Checker) - expired (lewat ED atau dikarantina).
export interface SellableStock {
  product_id: string;
  stock: number;
  held: number;
  expired?: number;
  available: number;
  units: Record<string, number>; // isi satuan dasar per satuan lain
  unit_options?: UnitOption[]; // satuan yang boleh dipilih di baris (dasar + konversi), urut dari terkecil
}

type Line = { product_id: string; unit_id: string; qty: number };

async function fetchSellableStock(warehouseId: string, productIds: string[], saleId?: string): Promise<Record<string, SellableStock>> {
  const res = await api.get("/sales/sellable-stock", { params: { warehouse_id: warehouseId, product_ids: productIds.join(","), sale_id: saleId || undefined } });
  return Object.fromEntries((res.data?.data || []).map((s: SellableStock) => [s.product_id, s]));
}

/** Jumlah terbanyak untuk baris `index` (dalam satuannya), dikurangi baris lain dengan obat yang sama. Stok belum dimuat = tanpa batas (server tetap memeriksa). */
function maxOrderQty(s: SellableStock | undefined, lines: Line[], row: Pick<Line, "product_id" | "unit_id">, index: number): number {
  if (!s) return Infinity;
  const mult = (unitId: string) => s.units[unitId] || 1;
  const others = lines.reduce((sum, l, i) => (i !== index && l.product_id === row.product_id ? sum + l.qty * mult(l.unit_id) : sum), 0);
  return Math.max(0, Math.floor(((s.available - others) / mult(row.unit_id)) * 10000 + 1e-6) / 10000);
}

function overStockText(row: { name: string; qty: number; unit_name?: string; total_stock?: number; held_stock?: number }, max: number): string {
  const held = row.held_stock ? `\n(Stok ${row.total_stock}, ditahan nota lain ${row.held_stock})` : "";
  return `Jumlah ${row.name} melebihi stok.\nDiminta ${row.qty}, maksimal ${max} ${row.unit_name || ""}`.trimEnd() + "." + held;
}

type StockRow = Line & { name: string; unit_name?: string; stock?: number; total_stock?: number; held_stock?: number };

/** Batas jumlah = stok yang bisa dijual. Dipakai form Pesanan Penjualan, Penjualan, dan Kasir. saleId = faktur yang sedang diubah. */
export function useStockLimit<T extends StockRow>(opts: {
  warehouseId: string;
  items: T[];
  setItems: Dispatch<SetStateAction<T[]>>;
  enabled: boolean;
  saleId?: string;
}) {
  const { warehouseId, items, setItems, enabled, saleId } = opts;
  const itemsRef = useRef(items);
  itemsRef.current = items;
  const productIds = Array.from(new Set(items.map((it) => it.product_id))).sort();
  const { data } = useQuery({
    queryKey: ["sellable-stock", warehouseId, saleId || "", productIds.join(",")],
    queryFn: () => fetchSellableStock(warehouseId, productIds, saleId),
    enabled: enabled && !!warehouseId && productIds.length > 0,
    refetchOnMount: "always",
  });
  useEffect(() => {
    if (!data) return;
    setItems((prev) =>
      prev.map((it) => {
        const s = data[it.product_id];
        return s ? { ...it, stock: s.available, total_stock: s.stock, held_stock: s.held } : it;
      })
    );
  }, [data, setItems]);

  const maxQty = (row: T, index: number) => (enabled ? maxOrderQty(data?.[row.product_id], items, row, index) : Infinity);
  const isOver = (row: T, index: number) => row.qty > maxQty(row, index);

  /** Jumlah yang boleh dipakai; memberi tahu user bila melebihi stok. */
  const limitQty = (index: number, qty: number): number => {
    const row = items[index];
    if (!row) return qty;
    const max = maxQty(row, index);
    if (qty <= max) return qty;
    alert(overStockText({ ...row, qty }, max));
    // Baris lama yang stoknya sekarang habis: jumlahnya hanya boleh turun (tetap ditandai merah)
    return max > 0 ? max : Math.min(qty, row.qty);
  };

  /** false (dengan pemberitahuan) bila perubahan baris dari jendela detail melebihi stok. */
  const checkRow = (index: number, row: T): boolean => {
    const max = maxQty(row, index);
    if (row.qty <= max) return true;
    alert(overStockText(row, max));
    return false;
  };

  /** Periksa stok terbaru sebelum menambah 1 obat. null = ditolak (user sudah diberi tahu). */
  const checkAdd = async (prod: { id: string; name: string; base_unit_id?: string }): Promise<SellableStock | null> => {
    if (!warehouseId) {
      alert("Pilih Gudang terlebih dahulu.");
      return null;
    }
    let s: SellableStock | undefined;
    try {
      s = (await fetchSellableStock(warehouseId, [prod.id], saleId))[prod.id];
    } catch (err: any) {
      alert("Gagal memeriksa stok: " + (err.response?.data?.message || err.message));
      return null;
    }
    const unitId = itemsRef.current.find((it) => it.product_id === prod.id)?.unit_id || prod.base_unit_id || "";
    if (s && maxOrderQty(s, itemsRef.current, { product_id: prod.id, unit_id: unitId }, -1) >= 1) return s;
    const held = s?.held || s?.expired ? `\n(Stok ${s.stock}, ditahan nota lain ${s.held || 0}, kedaluwarsa/karantina ${s.expired || 0})` : "";
    alert(
      (s?.available || 0) <= 0
        ? `Stok ${prod.name} habis, tidak bisa ditambahkan.${held}`
        : `Stok ${prod.name} tidak mencukupi untuk ditambah lagi. Maksimal ${s?.available}.${held}`
    );
    return null;
  };

  /** Pemeriksaan semua baris sebelum bayar / simpan. */
  const checkAll = (): boolean => {
    const over = items.filter(isOver);
    if (over.length === 0) return true;
    alert("Stok tidak mencukupi, kurangi jumlahnya dulu:\n" + over.map((it) => `- ${it.name}: diminta ${it.qty}, bisa dijual ${it.stock || 0}`).join("\n"));
    return false;
  };

  /** Pilihan satuan per obat (dari server), untuk kolom Satuan di baris. */
  const unitOptions = (productId: string): UnitOption[] => data?.[productId]?.unit_options || [];

  return { itemsRef, isOver, limitQty, checkRow, checkAdd, checkAll, unitOptions };
}
