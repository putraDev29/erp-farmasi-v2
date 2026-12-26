import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";

export interface ProductUnitOption { unit_id: string; name: string; multiplier: number; selling_price: number; purchase_price?: number }

/** Pilihan satuan (dasar + konversi) beserta isi dan harga per satuan, untuk obat-obat di sebuah form. */
export function useProductUnits(productIds: string[]) {
  const ids = Array.from(new Set(productIds.filter(Boolean))).sort();
  const { data } = useQuery({
    queryKey: ["product-unit-options", ids.join(",")],
    enabled: ids.length > 0,
    queryFn: async () => {
      const res = await api.get("/products/unit-options", { params: { product_ids: ids.join(",") } });
      return Object.fromEntries((res.data?.data || []).map((r: any) => [r.product_id, r.unit_options as ProductUnitOption[]])) as Record<string, ProductUnitOption[]>;
    },
  });
  return (productId: string): ProductUnitOption[] => data?.[productId] || [];
}
