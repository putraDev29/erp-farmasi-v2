"use client";

import { usePersistedState } from "@/lib/navigation";
import { withBusy } from "@/lib/busy";
import React, { useState, useEffect } from "react";
import { BarcodeImage } from "@/components/common/BarcodeImage";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  Search,
  Plus,
  Edit,
  Copy,
  Trash2,
  ChevronLeft,
  ChevronRight,
  ArrowUpDown,
  FileSpreadsheet,
  AlertCircle,
  CheckCircle2,
  XCircle,
  Layers,
  HelpCircle,
  ExternalLink,
  RotateCcw,
  TrendingUp,
  Zap,
} from "lucide-react";
import { api, formatCurrency } from "@/lib/api";
import { MasterToolbarButtons } from "@/components/common/MasterToolbarButtons";
import ImportBarcodeModal from "@/components/master/ImportBarcodeModal";
import BarcodeClaimsModal from "@/components/master/BarcodeClaimsModal";
import ItemWeightModal from "@/components/master/ItemWeightModal";
import { fmtWeight } from "@/components/common/Weight";
import { TableSortSelect, parseSortValue, sortTableData } from "@/components/common/TableSortSelect";
import { openTablePdf } from "@/lib/tablePdf";

// Harga per satuan. Satuan dasar memakai harga item; satuan lain memakai harga konversinya,
// dan bila kosong dihitung dari harga dasar x isi satuan. Terurut dari satuan terkecil.
function unitPriceRows(item: any) {
  const base = item.base_unit?.code || item.base_unit?.name || "PCS";
  const buy = Number(item.purchase_price || 0);
  const avg = Number(item.avg_cost ?? item.purchase_price ?? 0);
  const sell = Number(item.selling_price || 0);
  const rows = [{ name: base, mult: 1, buy, avg, sell }];
  for (const c of (item.conversions || []) as any[]) {
    const mult = Number(c.multiplier);
    if (!(mult > 1)) continue;
    rows.push({
      name: c.from_unit?.code || c.from_unit?.name || "?",
      mult,
      buy: Number(c.purchase_price) > 0 ? Number(c.purchase_price) : buy * mult,
      avg: avg * mult,
      sell: Number(c.selling_price) > 0 ? Number(c.selling_price) : sell * mult,
    });
  }
  return rows.sort((a, b) => a.mult - b.mult);
}

// Sel harga: satu satuan tampil seperti biasa, lebih dari satu satuan tampil per satuan.
function priceCell(item: any, key: "buy" | "avg" | "sell"): React.ReactNode {
  const rows = unitPriceRows(item);
  if (rows.length <= 1) return formatCurrency(rows[0]?.[key] || 0);
  return rows.map((u) => (
    <div key={u.name} className="leading-tight">
      <span className="text-slate-400 font-sans">{u.name}:</span> {formatCurrency(u[key])}
    </div>
  ));
}

// Stok dalam satuan terkecil dipecah ke satuan besar: 2.270 Tablet (Box isi 100) → "22 Box 70 Tablet".
// Satuan besar dipakai dari yang terbesar; sisa selalu dalam satuan terkecil. Stok minus atau tanpa satuan besar tidak dipecah.
function stockBreakdown(item: any, stock: number): string {
  const base = item.base_unit?.code || item.base_unit?.name || "PCS";
  const units = ((item.conversions || []) as any[])
    .filter((c) => Number(c.multiplier) > 1)
    .map((c) => ({ name: c.from_unit?.code || c.from_unit?.name || "?", mult: Number(c.multiplier) }))
    .sort((a, b) => b.mult - a.mult);
  if (!units.length || !(stock > 0)) return "";
  let rest = Math.round(stock * 10000) / 10000;
  const parts: string[] = [];
  for (const u of units) {
    const n = Math.floor(rest / u.mult + 1e-9);
    if (n > 0) {
      parts.push(`${n.toLocaleString("id-ID")} ${u.name}`);
      rest = Math.round((rest - n * u.mult) * 10000) / 10000;
    }
  }
  if (rest > 0 || parts.length === 0) parts.push(`${(Math.round(rest * 100) / 100).toLocaleString("id-ID")} ${base}`);
  return parts.join(" ");
}

// Label PPN item: jenis pajak + persen include. Persen tanpa jenis (mis. 10% dari data lama) ditampilkan apa adanya agar kelihatan perlu dicek.
function taxLabel(item: any): React.ReactNode {
  const pct = Number(item.tax_include_percent || 0);
  switch (item.tax_type) {
    case "PPN_11":
      return "PPN 11%";
    case "PPN_12":
      return "PPN 12%";
    case "PAJAK_FINAL":
      return "Pajak Final";
  }
  if (pct > 0) return <span className="text-amber-700" title="Persen pajak ada tetapi jenis pajak belum dipilih">{pct}% (jenis belum dipilih)</span>;
  return <span className="text-slate-400">Non Pajak</span>;
}

export default function ItemListPage() {
  const router = useRouter();
  const queryClient = useQueryClient();

  // --- FILTERS STATE (Matching Screenshot Row 1 & Row 2) ---
  const [keyword, setKeyword] = usePersistedState("master/items:keyword", "");
  const [warehouseID, setWarehouseID] = usePersistedState("master/items:warehouseID", "");
  const [itemType, setItemType] = usePersistedState("master/items:itemType", "Semua");
  const [categoryID, setCategoryID] = usePersistedState("master/items:categoryID", "Semua");
  const [brandID, setBrandID] = usePersistedState("master/items:brandID", "Semua");
  const [rack, setRack] = usePersistedState("master/items:rack", "");
  const [stockOption, setStockOption] = usePersistedState("master/items:stockOption", "Semua Data");
  const [sortOption, setSortOption] = usePersistedState<string>("master/items:sortOption", "created_at_desc");
  const [sortBy, setSortBy] = usePersistedState("master/items:sortBy", "created_at");
  const [sortDir, setSortDir] = usePersistedState<"asc" | "desc">("master/items:sortDir", "desc");
  const [discontinued, setDiscontinued] = usePersistedState("master/items:discontinued", false);

  // Active query parameters applied on "Cari" click
  const [appliedFilters, setAppliedFilters] = usePersistedState("master/items:appliedFilters", {
    keyword: "",
    warehouseID: "",
    itemType: "Semua",
    categoryID: "Semua",
    brandID: "Semua",
    rack: "",
    stockOption: "Semua Data",
    sortOption: "created_at_desc",
    sortBy: "created_at",
    sortDir: "desc" as "asc" | "desc",
    discontinued: false,
  });

  const handleSortOptionChange = (val: string) => {
    setSortOption(val);
    const { sortBy: sb, sortDir: sd } = parseSortValue(val);
    setSortBy(sb);
    setSortDir(sd);
    setAppliedFilters((prev) => ({
      ...prev,
      sortOption: val,
      sortBy: sb,
      sortDir: sd,
    }));
    setPage(1);
  };

  // Pagination state
  const [page, setPage] = usePersistedState("master/items:page", 1);
  const [pageSize, setPageSize] = usePersistedState("master/items:pageSize", 25);
  const [jumpPageInput, setJumpPageInput] = usePersistedState("master/items:jumpPageInput", "1");

  // Selection state
  const [selectedItemID, setSelectedItemID] = useState<string | null>(null);

  // Modal states for extra toolbar buttons
  const [showUnitCheckModal, setShowUnitCheckModal] = useState(false);
  const [showBarcodeImport, setShowBarcodeImport] = useState(false);
  const [showBarcodeClaims, setShowBarcodeClaims] = useState(false);
  const [showWeights, setShowWeights] = useState(false);
  const [showDeleteConfirm, setShowDeleteConfirm] = useState(false);
  const [showApplyMarginModal, setShowApplyMarginModal] = useState(false);
  const [marginProfitInput, setMarginProfitInput] = useState("");
  const [isApplyingMargin, setIsApplyingMargin] = useState(false);

  // Query General Settings to get current min_profit_percent
  const { data: generalSettings = {} } = useQuery<Record<string, string>>({
    queryKey: ["settings-general"],
    queryFn: async () => {
      const res = await api.get("/settings/groups/GENERAL");
      return res.data?.data || {};
    },
  });

  // Query real backend audit of product unit conversions when modal opens
  const {
    data: unitAuditData,
    isLoading: isUnitAuditLoading,
    isFetching: isUnitAuditFetching,
    isError: isUnitAuditError,
    error: unitAuditError,
    refetch: refetchUnitAudit,
  } = useQuery({
    queryKey: ["products-unit-audit"],
    queryFn: async () => {
      const res = await api.get("/products/unit-audit");
      return res.data?.data || { total_products: 0, total_conversions: 0, issue_count: 0, error_count: 0, warning_count: 0, issues: [] };
    },
    enabled: showUnitCheckModal,
    staleTime: 0,
  });

  // Query backend preview for bulk margin update when modal opens
  const parsedMarginInput = parseFloat(marginProfitInput);
  const {
    data: marginPreview,
    isLoading: isMarginPreviewLoading,
    isError: isMarginPreviewError,
  } = useQuery({
    queryKey: ["products-margin-preview", isNaN(parsedMarginInput) ? 0 : parsedMarginInput],
    queryFn: async () => {
      const m = !isNaN(parsedMarginInput) && parsedMarginInput > 0 ? parsedMarginInput : 0;
      const res = await api.get(`/products/margin-preview?margin_percent=${encodeURIComponent(m)}&update_locked=false`);
      return res.data?.data || null;
    },
    enabled: showApplyMarginModal,
    staleTime: 0,
  });

  useEffect(() => {
    if (generalSettings?.min_profit_percent && !marginProfitInput) {
      setMarginProfitInput(generalSettings.min_profit_percent);
    }
  }, [generalSettings, marginProfitInput]);

  const handleApplyMarginProfit = async () => {
    const margin = parseFloat(marginProfitInput);
    if (isNaN(margin) || margin <= 0) {
      alert("Masukkan persentase margin yang valid (lebih besar dari 0%).");
      return;
    }

    const affectedCountText =
      marginPreview && typeof marginPreview.affected_count === "number"
        ? `${marginPreview.affected_count} item`
        : "SELURUH OBAT yang memenuhi syarat";

    if (
      !confirm(
        `Yakin ingin memperbarui harga jual otomatis untuk ${affectedCountText} dengan Margin Profit ${margin}%?\n\nRumus: Harga Jual = Harga Pokok + (${margin}% × Harga Pokok)\nData harga jual akan langsung disinkronkan.`
      )
    ) {
      return;
    }

    setIsApplyingMargin(true);
    try {
      const res = await api.post("/settings/apply-margin-profit", {
        margin_percent: margin,
        round_nearest: 0,
        update_locked: false,
      });

      queryClient.invalidateQueries({ queryKey: ["settings-general"] });
      queryClient.invalidateQueries({ queryKey: ["products"] });
      queryClient.invalidateQueries({ queryKey: ["products-list"] });
      alert(res.data?.message || `Berhasil memperbarui harga jual obat sesuai margin profit ${margin}%!`);
      setShowApplyMarginModal(false);
    } catch (err: any) {
      alert("Gagal memperbarui harga obat: " + (err.response?.data?.message || err.message));
    } finally {
      setIsApplyingMargin(false);
    }
  };

  // Query Warehouses (Dept/Gudang)
  const { data: warehouses = [] } = useQuery({
    queryKey: ["warehouses"],
    queryFn: async () => {
      const res = await api.get("/warehouses");
      return res.data?.data || [];
    },
  });

  // Query Categories (Jenis)
  const { data: categories = [] } = useQuery({
    queryKey: ["categories"],
    queryFn: async () => {
      const res = await api.get("/categories");
      return res.data?.data || [];
    },
  });

  // Query Brands (Merek)
  const { data: brands = [] } = useQuery({
    queryKey: ["brands"],
    queryFn: async () => {
      const res = await api.get("/brands");
      return res.data?.data || [];
    },
  });

  // Set default warehouse when loaded
  useEffect(() => {
    if (warehouses.length > 0 && !warehouseID) {
      setWarehouseID(warehouses[0].id);
      setAppliedFilters((prev) => ({ ...prev, warehouseID: warehouses[0].id }));
    }
  }, [warehouses, warehouseID]);

  // Main Items Query
  const { data: itemsData, isLoading, refetch } = useQuery({
    queryKey: ["products-list", appliedFilters, page, pageSize],
    queryFn: async () => {
      let url = `/products?page=${page}&page_size=${pageSize}`;
      if (appliedFilters.keyword) url += `&search=${encodeURIComponent(appliedFilters.keyword)}`;
      if (appliedFilters.warehouseID) url += `&warehouse_id=${appliedFilters.warehouseID}`;
      if (appliedFilters.itemType && appliedFilters.itemType !== "Semua") url += `&type=${appliedFilters.itemType}`;
      if (appliedFilters.categoryID && appliedFilters.categoryID !== "Semua") url += `&category_id=${appliedFilters.categoryID}`;
      if (appliedFilters.brandID && appliedFilters.brandID !== "Semua") url += `&brand_id=${appliedFilters.brandID}`;
      if (appliedFilters.rack) url += `&rack=${encodeURIComponent(appliedFilters.rack)}`;
      if (appliedFilters.stockOption && appliedFilters.stockOption !== "Semua Data") {
        url += `&stock_option=${appliedFilters.stockOption}`;
      }
      url += `&sort_by=${appliedFilters.sortBy}&sort_dir=${appliedFilters.sortDir}`;
      if (appliedFilters.discontinued) {
        url += `&discontinued=true`;
      }

      const res = await api.get(url);
      return res.data?.data || { items: [], total: 0 };
    },
  });

  const items = itemsData?.items || [];
  const total = itemsData?.total || 0;
  const totalPages = Math.ceil(total / pageSize) || 1;

  // Cetak langsung PDF: semua item sesuai filter yang sedang dipakai (bukan hanya halaman yang tampil).
  const printItemsPdf = async () => {
    const win = window.open("", "_blank");
    try {
      const f = appliedFilters;
      let q = "";
      if (f.keyword) q += `&search=${encodeURIComponent(f.keyword)}`;
      if (f.warehouseID) q += `&warehouse_id=${f.warehouseID}`;
      if (f.itemType && f.itemType !== "Semua") q += `&type=${f.itemType}`;
      if (f.categoryID && f.categoryID !== "Semua") q += `&category_id=${f.categoryID}`;
      if (f.brandID && f.brandID !== "Semua") q += `&brand_id=${f.brandID}`;
      if (f.rack) q += `&rack=${encodeURIComponent(f.rack)}`;
      if (f.stockOption && f.stockOption !== "Semua Data") q += `&stock_option=${f.stockOption}`;
      q += `&sort_by=${f.sortBy}&sort_dir=${f.sortDir}`;
      if (f.discontinued) q += `&discontinued=true`;
      const all: any[] = [];
      await withBusy("Mengambil data item...", async () => {
        for (let p = 1; p <= 100; p++) {
          const res = await api.get(`/products?page=${p}&page_size=200${q}`);
          const d = res.data?.data || { items: [], total: 0 };
          all.push(...(d.items || []));
          if (!d.items?.length || all.length >= (d.total || 0)) break;
        }
      });
      const money = (rows: ReturnType<typeof unitPriceRows>, k: "buy" | "avg" | "sell") =>
        rows.length <= 1 ? formatCurrency(rows[0]?.[k] || 0) : rows.map((u) => `${u.name}: ${formatCurrency(u[k])}`).join("\n");
      await openTablePdf({
        win,
        title: "Daftar Item",
        subtitle: `Total ${all.length} item${f.keyword ? `  |  Cari: ${f.keyword}` : ""}`,
        landscape: true,
        columns: [
          { title: "Kode", weight: 1.3 },
          { title: "Nama Item", weight: 3.2 },
          { title: "Stok", weight: 1.6, align: "R" },
          { title: "Satuan", weight: 1 },
          { title: "Jenis", weight: 1.4 },
          { title: "Merek", weight: 1.4 },
          { title: "Rak", weight: 1.6 },
          { title: "Harga Pokok", weight: 1.7, align: "R" },
          { title: "HPP Rata-rata", weight: 1.7, align: "R" },
          { title: "Harga Jual", weight: 1.7, align: "R" },
        ],
        rows: all.map((item) => {
          const stock = Number(item.total_stock ?? 0);
          const bd = stockBreakdown(item, stock);
          const pr = unitPriceRows(item);
          return [
            item.code || "",
            item.name || "",
            stock.toFixed(2) + (bd ? `\n= ${bd}` : ""),
            item.base_unit?.code || "PCS",
            item.category?.name || "-",
            item.brand?.name || "-",
            (item.rack_units || []).length
              ? item.rack_units.map((u: any) => `${u.unit_name}: ${u.rack || "-"}${u.qty > 0 ? ` (${u.qty.toLocaleString("id-ID")})` : ""}`).join("\n")
              : item.rack || "-",
            money(pr, "buy"),
            money(pr, "avg"),
            money(pr, "sell"),
          ];
        }),
      });
    } catch (e: any) {
      win?.close();
      alert(e?.response?.data?.message || "Gagal menyiapkan PDF, coba lagi.");
    }
  };

  // Sync jumpPageInput when page changes
  useEffect(() => {
    setJumpPageInput(String(page));
  }, [page]);

  // Auto-apply dropdown & toggle filters immediately
  useEffect(() => {
    if (
      appliedFilters.warehouseID === warehouseID &&
      appliedFilters.itemType === itemType &&
      appliedFilters.categoryID === categoryID &&
      appliedFilters.brandID === brandID &&
      appliedFilters.stockOption === stockOption &&
      appliedFilters.discontinued === discontinued
    ) {
      return;
    }
    setPage(1);
    setAppliedFilters((prev) => ({
      ...prev,
      warehouseID,
      itemType,
      categoryID,
      brandID,
      stockOption,
      discontinued,
    }));
  }, [warehouseID, itemType, categoryID, brandID, stockOption, discontinued]);

  // Auto-apply text search inputs (Kata Kunci & Rak) with 300ms debounce
  useEffect(() => {
    if (appliedFilters.keyword === keyword && appliedFilters.rack === rack) {
      return;
    }
    const timer = setTimeout(() => {
      setPage(1);
      setAppliedFilters((prev) => ({
        ...prev,
        keyword,
        rack,
      }));
    }, 300);
    return () => clearTimeout(timer);
  }, [keyword, rack]);

  // Trigger Search / Filter immediately (e.g., on Enter)
  const handleApplyFilter = () => {
    setPage(1);
    setAppliedFilters({
      keyword,
      warehouseID,
      itemType,
      categoryID,
      brandID,
      rack,
      stockOption,
      sortOption,
      sortBy,
      sortDir,
      discontinued,
    });
  };

  // Reset all filters
  const handleResetFilters = () => {
    setKeyword("");
    setItemType("Semua");
    setCategoryID("Semua");
    setBrandID("Semua");
    setRack("");
    setStockOption("Semua Data");
    setSortOption("created_at_desc");
    setSortBy("created_at");
    setSortDir("desc");
    setDiscontinued(false);
    setPage(1);
    setAppliedFilters({
      keyword: "",
      warehouseID,
      itemType: "Semua",
      categoryID: "Semua",
      brandID: "Semua",
      rack: "",
      stockOption: "Semua Data",
      sortOption: "created_at_desc",
      sortBy: "created_at",
      sortDir: "desc",
      discontinued: false,
    });
  };

  // Delete mutation
  const deleteMutation = useMutation({
    mutationFn: async (id: string) => {
      return await api.delete(`/products/${id}`);
    },
    onSuccess: () => {
      setShowDeleteConfirm(false);
      setSelectedItemID(null);
      queryClient.invalidateQueries({ queryKey: ["settings-general"] });
      queryClient.invalidateQueries({ queryKey: ["products"] });
      queryClient.invalidateQueries({ queryKey: ["products-list"] });
    },
    onError: (err: any) => {
      setShowDeleteConfirm(false);
      alert("Gagal menghapus item: " + (err.response?.data?.message || err.message));
    },
  });

  // Duplicate mutation
  const duplicateMutation = useMutation({
    mutationFn: async (sourceId: string) => withBusy("Memproses data...", async () => {
      const res = await api.get(`/products/${sourceId}`);
      const source = res.data?.data;
      if (!source) throw new Error("Data sumber tidak ditemukan");

      const payload = {
        ...source,
        id: undefined,
        code: `${source.code}-COPY`,
        name: `${source.name} (Copy)`,
      };
      return await api.post("/products", payload);
    }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["settings-general"] });
      queryClient.invalidateQueries({ queryKey: ["products"] });
      queryClient.invalidateQueries({ queryKey: ["products-list"] });
    },
    onError: (err: any) => alert("Gagal menyalin item: " + (err.response?.data?.message || err.message)),
  });

  const selectedItem = items.find((i: any) => i.id === selectedItemID);

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1 text-xs select-none">
      {/* =========================================================================
          FILTER CONTAINER (Matching Screenshot Row 1 & Row 2 with Modern UX)
         ========================================================================= */}
      <div className="shrink-0 bg-white border border-slate-200 rounded p-2 shadow-2xs space-y-1.5">
        {/* ROW 1: Kata Kunci | Dept/Gudang | Tipe Item | Jenis | Merek */}
        <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-5 gap-2.5">
          {/* Kata Kunci */}
          <div>
            <label className="block text-slate-700 font-semibold text-[11px] mb-1">
              Kata Kunci :
            </label>
            <div className="relative">
              <input
                type="text"
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
                onKeyDown={(e) => e.key === "Enter" && handleApplyFilter()}
                placeholder="Cari item..."
                className="w-full h-6 px-2.5 py-0 border border-slate-300 rounded text-slate-800 text-xs focus:outline-none focus:border-sky-500 bg-white"
              />
            </div>
          </div>

          {/* Dept/Gudang */}
          <div>
            <label className="block text-slate-700 font-semibold text-[11px] mb-1">
              Dept/Gudang :
            </label>
            <select
              value={warehouseID}
              onChange={(e) => setWarehouseID(e.target.value)}
              className="w-full h-6 px-2.5 py-0 border border-slate-300 rounded text-slate-800 text-xs focus:outline-none focus:border-sky-500 bg-white truncate"
            >
              <option value="">Semua Gudang</option>
              {warehouses.map((w: any) => (
                <option key={w.id} value={w.id}>
                  {w.name.toUpperCase()} [{w.code}]
                </option>
              ))}
            </select>
          </div>

          {/* Tipe Item */}
          <div>
            <label className="block text-slate-700 font-semibold text-[11px] mb-1">
              Tipe Item :
            </label>
            <select
              value={itemType}
              onChange={(e) => setItemType(e.target.value)}
              className="w-full h-6 px-2.5 py-0 border border-slate-300 rounded text-slate-800 text-xs focus:outline-none focus:border-sky-500 bg-white"
            >
              <option value="Semua">Semua</option>
              <option value="BARANG">Barang</option>
              <option value="JASA">Jasa</option>
              <option value="RAKITAN_PROSES">Rakitan Proses</option>
              <option value="RAKITAN_NON_PROSES">Rakitan Non Proses</option>
              <option value="NON_INVENTORY">Non Inventory</option>
              <option value="BIAYA">Biaya</option>
              <option value="VARIAN">Varian</option>
            </select>
          </div>

          {/* Jenis (Kategori) */}
          <div>
            <label className="block text-slate-700 font-semibold text-[11px] mb-1">
              Jenis :
            </label>
            <select
              value={categoryID}
              onChange={(e) => setCategoryID(e.target.value)}
              className="w-full h-6 px-2.5 py-0 border border-slate-300 rounded text-slate-800 text-xs focus:outline-none focus:border-sky-500 bg-white"
            >
              <option value="Semua">Semua</option>
              {categories.map((c: any) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          </div>

          {/* Merek */}
          <div>
            <label className="block text-slate-700 font-semibold text-[11px] mb-1">
              Merek :
            </label>
            <select
              value={brandID}
              onChange={(e) => setBrandID(e.target.value)}
              className="w-full h-6 px-2.5 py-0 border border-slate-300 rounded text-slate-800 text-xs focus:outline-none focus:border-sky-500 bg-white"
            >
              <option value="Semua">Semua</option>
              {brands.map((b: any) => (
                <option key={b.id} value={b.id}>
                  {b.name}
                </option>
              ))}
            </select>
          </div>
        </div>

        {/* ROW 2: Rak | Pilihan Item | Urut Berdasar + Sort Toggle | Tidak Dijual | Button Cari */}
        <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-12 gap-2.5 items-end">
          {/* Rak (md:col-span-2) */}
          <div className="md:col-span-2">
            <label className="block text-slate-700 font-semibold text-[11px] mb-1">
              Rak :
            </label>
            <input
              type="text"
              value={rack}
              onChange={(e) => setRack(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && handleApplyFilter()}
              placeholder="Lokasi rak..."
              className="w-full h-6 px-2.5 py-0 border border-slate-300 rounded text-slate-800 text-xs focus:outline-none focus:border-sky-500 bg-white"
            />
          </div>

          {/* Pilihan Item (md:col-span-3) */}
          <div className="md:col-span-3">
            <label className="block text-slate-700 font-semibold text-[11px] mb-1">
              Pilihan Item :
            </label>
            <select
              value={stockOption}
              onChange={(e) => setStockOption(e.target.value)}
              className="w-full h-6 px-2.5 py-0 border border-slate-300 rounded text-slate-800 text-xs focus:outline-none focus:border-sky-500 bg-white"
            >
              <option value="Semua Data">Semua Data</option>
              <option value="STOK_ADA">Stok Ada (&gt;0)</option>
              <option value="STOK_KOSONG">Stok Kosong (=0)</option>
              <option value="STOK_MINUS">Stok Minus (&lt;0)</option>
              <option value="STOK_MINIMUM">Stok Minimum</option>
            </select>
          </div>

          {/* Urut Berdasar (5 Pilihan Standar) */}
          <div className="md:col-span-3">
            <label className="block text-slate-700 font-semibold text-[11px] mb-1">
              Urut Berdasar :
            </label>
            <select
              value={sortOption}
              onChange={(e) => handleSortOptionChange(e.target.value)}
              className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-slate-800 text-xs focus:outline-none focus:border-emerald-500 bg-white font-medium shadow-2xs truncate cursor-pointer"
            >
              <option value="created_at_desc">1. Urutan sesuai waktu input paling atas</option>
              <option value="code_asc">2. Kode (A - Z)</option>
              <option value="code_desc">3. Kode (Z - A)</option>
              <option value="name_asc">4. Nama (A - Z)</option>
              <option value="name_desc">5. Nama (Z - A)</option>
            </select>
          </div>

          {/* Tidak Dijual / Discontinued (md:col-span-2) */}
          <div className="md:col-span-2 flex flex-col justify-end">
            <label className="block text-slate-700 font-semibold text-[11px] mb-1 truncate">
              Tidak Dijual / Discontinued :
            </label>
            <div className="flex items-center gap-2 h-6">
              <button
                type="button"
                onClick={() => setDiscontinued(!discontinued)}
                className={`relative inline-flex h-5 w-9 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none ${
                  discontinued ? "bg-sky-600" : "bg-slate-300"
                }`}
              >
                <span
                  className={`inline-block h-4 w-4 transform rounded-full bg-white shadow transition duration-200 ease-in-out ${
                    discontinued ? "translate-x-4" : "translate-x-0"
                  }`}
                />
              </button>
              <span className="text-[11px] font-semibold text-slate-500">
                {discontinued ? "ON" : "OFF"}
              </span>
            </div>
          </div>

          {/* Tombol Reset Filter (md:col-span-2) */}
          <div className="md:col-span-2 flex items-center justify-end gap-1.5">
            <button
              type="button"
              onClick={handleResetFilters}
              title="Reset Filter"
              className="h-6 px-3 border border-slate-300 hover:bg-slate-100 text-slate-600 rounded transition shrink-0 flex items-center gap-1.5 text-xs font-medium active:scale-95"
            >
              <RotateCcw className="w-3.5 h-3.5" />
              <span>Reset Filter</span>
            </button>
          </div>
        </div>
      </div>

      {/* =========================================================================
          TOOLBAR & PAGINATION BAR (Matching Screenshot row)
         ========================================================================= */}
      <div className="shrink-0 flex flex-col sm:flex-row items-stretch sm:items-center justify-between gap-2 pt-0.5">
        {/* Left Toolbar Buttons */}
        <div className="flex flex-wrap items-center gap-1.5">
          {/* Quick Pagination Arrows & Page Input */}
          <div className="h-6 flex items-center border border-slate-300 rounded overflow-hidden bg-white text-xs mr-1">
            <button
              type="button"
              onClick={() => setPage((p) => Math.max(p - 1, 1))}
              disabled={page <= 1}
              className="px-2 h-full text-slate-600 hover:bg-slate-100 disabled:opacity-40 transition flex items-center justify-center"
              title="Halaman Sebelumnya"
            >
              <ChevronLeft className="w-3.5 h-3.5" />
            </button>
            <div className="px-2 h-full text-[11px] text-slate-600 border-x border-slate-200 flex items-center gap-1 font-medium">
              <span>Hal</span>
              <input
                type="number"
                min={1}
                max={totalPages}
                value={jumpPageInput}
                onChange={(e) => setJumpPageInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    const p = parseInt(jumpPageInput);
                    if (!isNaN(p) && p >= 1 && p <= totalPages) setPage(p);
                  }
                }}
                className="w-8 text-center border border-slate-200 rounded px-1 py-0 text-slate-800 text-[11px] focus:outline-none"
              />
              <span>/ {totalPages}</span>
            </div>
            <button
              type="button"
              onClick={() => setPage((p) => Math.min(p + 1, totalPages))}
              disabled={page >= totalPages}
              className="px-2 h-full text-slate-600 hover:bg-slate-100 disabled:opacity-40 transition flex items-center justify-center"
              title="Halaman Selanjutnya"
            >
              <ChevronRight className="w-3.5 h-3.5" />
            </button>
          </div>

          <MasterToolbarButtons
            addHref="/master/items/new"
            onEdit={() => selectedItemID && router.push(`/master/items/${selectedItemID}/edit`)}
            editDisabled={!selectedItemID}
            onDelete={() => selectedItemID && setShowDeleteConfirm(true)}
            deleteDisabled={!selectedItemID}
            onPrint={() => void printItemsPdf()}
            extraButtons={
              <>
                <button
                  type="button"
                  disabled={!selectedItemID || duplicateMutation.isPending}
                  onClick={() => selectedItemID && duplicateMutation.mutate(selectedItemID)}
                  className="h-6 px-3 bg-[#06b6d4] hover:bg-[#0891b2] text-white font-semibold rounded text-xs inline-flex items-center gap-1.5 shadow-2xs transition active:scale-95 disabled:opacity-40"
                  title="Duplikasi / Salin Item"
                >
                  <Copy className="w-3.5 h-3.5 stroke-[2.4]" />
                  <span>Duplikasi</span>
                </button>

                <button
                  type="button"
                  onClick={() => {
                    if (selectedItemID) {
                      router.push(`/inventory/stock-card?product_id=${selectedItemID}`);
                    } else {
                      router.push("/inventory/stock-card");
                    }
                  }}
                  className="h-6 px-3 bg-white hover:bg-slate-50 border border-slate-300 rounded text-slate-700 text-xs font-semibold transition shadow-2xs flex items-center gap-1"
                >
                  <span>Kartu Stok</span>
                </button>

                <button
                  type="button"
                  onClick={() => setShowUnitCheckModal(true)}
                  className="h-6 px-3 bg-white hover:bg-slate-50 border border-slate-300 rounded text-slate-700 text-xs font-semibold transition shadow-2xs flex items-center gap-1"
                >
                  <span>Satuan Salah</span>
                </button>

                <button
                  type="button"
                  onClick={async () => {
                    try {
                      const res = await api.get("/products/export", { responseType: "blob" });
                      const url = URL.createObjectURL(res.data);
                      const a = document.createElement("a");
                      a.href = url;
                      a.download = "master-obat.xlsx";
                      a.click();
                      URL.revokeObjectURL(url);
                    } catch {
                      alert("Gagal mengekspor master obat");
                    }
                  }}
                  className="h-6 px-3 bg-white hover:bg-slate-50 border border-slate-300 rounded text-slate-700 text-xs font-semibold transition shadow-2xs flex items-center gap-1"
                  title="Ekspor seluruh master obat (format impor Item Level, bisa diimpor kembali)"
                >
                  <span>Ekspor Excel</span>
                </button>

                <button
                  type="button"
                  onClick={() => setShowBarcodeClaims(true)}
                  className="h-6 px-3 bg-white hover:bg-slate-50 border border-slate-300 rounded text-slate-700 text-xs font-semibold transition shadow-2xs flex items-center gap-1"
                  title="Kemajuan barcode dan usulan dari HP gudang (setujui / tolak / selesaikan konflik)"
                >
                  <span>Usulan Barcode</span>
                </button>

                <button
                  type="button"
                  onClick={() => setShowBarcodeImport(true)}
                  className="h-6 px-3 bg-white hover:bg-slate-50 border border-slate-300 rounded text-slate-700 text-xs font-semibold transition shadow-2xs flex items-center gap-1"
                  title="Impor barcode kemasan pabrik (per satuan) lewat Excel"
                >
                  <span>Impor Barcode</span>
                </button>

                <button
                  type="button"
                  onClick={() => setShowWeights(true)}
                  className="h-6 px-3 bg-white hover:bg-slate-50 border border-slate-300 rounded text-slate-700 text-xs font-semibold transition shadow-2xs flex items-center gap-1"
                  title="Isi berat banyak item sekaligus (gram per satuan terkecil)"
                >
                  <span>Isi Berat</span>
                </button>

                <button
                  type="button"
                  onClick={() => setShowApplyMarginModal(true)}
                  className="h-6 px-3 bg-emerald-600 hover:bg-emerald-700 text-white rounded text-xs font-semibold transition shadow-2xs flex items-center gap-1.5 active:scale-95 cursor-pointer"
                  title="Update Otomatis Seluruh Harga Jual Sesuai Margin Profit (Tanpa Set Satu-Satu)"
                >
                  <TrendingUp className="w-3.5 h-3.5" />
                  <span>Update Margin Obat</span>
                </button>
              </>
            }
          />
        </div>

        {/* Right: Total data yang ditemukan */}
        <div className="text-right text-xs text-slate-700 font-semibold shrink-0">
          Total data yang ditemukan :{" "}
          <span className="text-sky-700 font-mono text-sm">{total.toLocaleString("id-ID")}</span>
        </div>
      </div>

      {/* =========================================================================
          ITEMS TABLE (Matching All 14 Columns from Screenshot)
         ========================================================================= */}
      <div className="flex-1 min-h-0 bg-white border border-slate-300 rounded shadow-xs overflow-hidden flex flex-col">
        <div className="flex-1 min-h-0 overflow-auto scrollbar-thin">
          <table className="w-full text-left border-collapse text-[11px] whitespace-nowrap">
            <thead className="sticky top-0 z-10 bg-slate-100 border-b border-slate-300 text-slate-700 font-semibold shadow-xs">
              <tr>
                {/* Column 1: Action / Select */}
                <th className="py-2 px-2 border-r border-slate-300 w-9 text-center">
                  <span className="sr-only">Pilih</span>
                </th>
                {/* Column 2: Kode Item */}
                <th className="py-2 px-3 border-r border-slate-300">Kode Item</th>
                {/* Column 3: Barcode */}
                <th className="py-2 px-3 border-r border-slate-300">Barcode</th>
                {/* Column 4: SKU */}
                <th className="py-2 px-3 border-r border-slate-300">SKU</th>
                {/* Column 5: Nama Item */}
                <th className="py-2 px-3 border-r border-slate-300 min-w-[220px]">Nama Item</th>
                {/* Column 6: Stok Fisik */}
                <th className="py-2 px-3 border-r border-slate-300 text-right">Stok Fisik</th>
                {/* Column 7: Satuan */}
                <th className="py-2 px-2.5 border-r border-slate-300">Satuan</th>
                <th className="py-2 px-3 border-r border-slate-300 text-right" title="Berat 1 satuan terkecil">Berat</th>
                <th className="py-2 px-3 border-r border-slate-300 text-center" title="Penjualan eceran wajib disertai resep dokter">Resep</th>
                {/* Column 8: Jenis */}
                <th className="py-2 px-3 border-r border-slate-300">Jenis</th>
                {/* Column 9: Merek */}
                <th className="py-2 px-3 border-r border-slate-300">Merek</th>
                {/* Column 10: Rak */}
                <th className="py-2 px-3 border-r border-slate-300">Rak</th>
                <th className="py-2 px-3 border-r border-slate-300">Penyimpanan</th>
                {/* Column 11: Harga Pokok */}
                <th className="py-2 px-3 border-r border-slate-300 text-right">Harga Pokok</th>
                {/* Column 12: HPP Rata-rata (AVG) */}
                <th className="py-2 px-3 border-r border-slate-300 text-right">HPP Rata-rata (AVG)</th>
                {/* Column 13: Harga Jual */}
                <th className="py-2 px-3 border-r border-slate-300 text-right">Harga Jual</th>
                {/* Column 14: PPN */}
                <th className="py-2 px-3 border-r border-slate-300" title="Jenis pajak item (PPN) dan persen pajak yang termasuk di harga">PPN</th>
                {/* Column 15: Keterangan */}
                <th className="py-2 px-3">Keterangan</th>
              </tr>
            </thead>

            <tbody>
              {isLoading ? (
                <tr>
                  <td colSpan={18} className="py-16 text-center text-slate-500">
                    <div className="w-7 h-7 border-3 border-sky-500 border-t-transparent rounded-full animate-spin mx-auto mb-2"></div>
                    <span className="font-medium text-xs">Memuat daftar item...</span>
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={18} className="py-16 text-center text-slate-400">
                    <p className="font-semibold text-xs text-slate-600">Tidak ada data item yang sesuai filter.</p>
                    <p className="text-[11px] text-slate-400 mt-1">Coba ubah kata kunci atau bersihkan parameter pencarian.</p>
                    <button
                      type="button"
                      onClick={handleResetFilters}
                      className="mt-3 px-3 py-1 bg-slate-100 hover:bg-slate-200 text-slate-700 rounded text-xs transition"
                    >
                      Reset Filter
                    </button>
                  </td>
                </tr>
              ) : (
                items.map((item: any) => {
                  const isSelected = selectedItemID === item.id;
                  const currentStock = item.total_stock ?? 0;

                  return (
                    <tr
                      key={item.id}
                      onClick={() => setSelectedItemID(item.id)}
                      onDoubleClick={() => router.push(`/master/items/${item.id}/edit`)}
                      className={`border-b border-slate-200 transition-colors cursor-pointer ${
                        isSelected
                          ? "bg-sky-50 font-medium text-slate-900 border-sky-300"
                          : "hover:bg-slate-50 text-slate-800"
                      }`}
                    >
                      {/* Column 1: Selection pencil / radio */}
                      <td className="py-1.5 px-2 border-r border-slate-200 text-center">
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            router.push(`/master/items/${item.id}/edit`);
                          }}
                          className="p-1 text-slate-400 hover:text-sky-600 transition rounded"
                          title="Edit Item"
                        >
                          <Edit className="w-3.5 h-3.5" />
                        </button>
                      </td>

                      {/* Column 2: Kode Item */}
                      <td className="py-1.5 px-3 border-r border-slate-200 font-mono font-semibold text-slate-800">
                        {item.code}
                      </td>

                      {/* Column 3: Barcode */}
                      <td className="py-1 px-2 border-r border-slate-200 bg-white">
                        {item.barcode ? <BarcodeImage value={item.barcode} height={18} moduleWidth={0.8} /> : <span className="text-[10px] text-slate-400">Belum ada</span>}
                      </td>

                      {/* Column 4: SKU */}
                      <td className="py-1.5 px-3 border-r border-slate-200 font-mono text-slate-500">
                        {item.sku || "-"}
                      </td>

                      {/* Column 5: Nama Item */}
                      <td className="py-1.5 px-3 border-r border-slate-200 font-medium text-slate-900">
                        {item.name}
                      </td>

                      {/* Column 6: Stok Fisik */}
                      <td className={`py-1.5 px-3 border-r border-slate-200 text-right font-mono font-semibold ${
                        currentStock <= 0 ? "text-slate-400" : currentStock <= (item.min_stock || 0) ? "text-amber-600" : "text-slate-800"
                      }`}>
                        {currentStock.toFixed(2)}
                        {stockBreakdown(item, currentStock) && <div className="text-[10px] font-sans font-normal text-slate-500 whitespace-nowrap">= {stockBreakdown(item, currentStock)}</div>}
                      </td>

                      {/* Column 7: Satuan */}
                      <td className="py-1.5 px-2.5 border-r border-slate-200 text-slate-600">
                        {item.base_unit?.code || "PCS"}
                      </td>

                      <td className="py-1.5 px-3 border-r border-slate-200 text-right text-slate-700">
                        {Number(item.weight) > 0 ? fmtWeight(item.weight) : ["JASA", "BIAYA", "NON_INVENTORY"].includes(String(item.type).toUpperCase()) ? "-" : <span className="text-amber-700">Belum diisi</span>}
                      </td>

                      <td className="py-1.5 px-3 border-r border-slate-200 text-center">
                        {item.requires_prescription || ["NARKOTIKA", "PSIKOTROPIKA"].includes(item.drug_classification)
                          ? <span className="px-1.5 py-0.5 rounded bg-rose-100 text-rose-700 font-semibold text-[10px]">Wajib</span>
                          : <span className="text-slate-400">Tidak</span>}
                      </td>

                      {/* Column 8: Jenis */}
                      <td className="py-1.5 px-3 border-r border-slate-200 text-slate-700">
                        {item.category?.name || "-"}
                      </td>

                      {/* Column 9: Merek */}
                      <td className="py-1.5 px-3 border-r border-slate-200 text-slate-700">
                        {item.brand?.name || "-"}
                      </td>

                      {/* Column 10: Rak & isi per satuan */}
                      <td className="py-1 px-3 border-r border-slate-200 text-slate-600 whitespace-nowrap">
                        <div title="Ubah rak lewat Ubah Data Item">
                          {(item.rack_units || []).length
                            ? item.rack_units.map((u: any) => (
                                <div key={u.unit_id} className="leading-tight">
                                  <span className="text-slate-400">{u.unit_name}:</span> {u.rack || "-"}{u.qty > 0 && <span className="font-semibold"> ({u.qty.toLocaleString("id-ID", { maximumFractionDigits: 2 })})</span>}
                                </div>
                              ))
                            : item.rack || "-"}
                        </div>
                      </td>

                      <td className="py-1 px-3 border-r border-slate-200 text-slate-600 max-w-[220px]">
                        {(item.rack_units || []).length > 1
                          ? item.rack_units.map((u: any) => <div key={u.unit_id} className="leading-tight truncate" title={u.storage_location}><span className="text-slate-400">{u.unit_name}:</span> {u.storage_location || "-"}</div>)
                          : <div className="truncate" title={item.storage_location || ""}>{item.storage_location || "-"}</div>}
                      </td>

                      {/* Column 11: Harga Pokok */}
                      <td className="py-1.5 px-3 border-r border-slate-200 text-right font-mono text-slate-700">
                        {priceCell(item, "buy")}
                      </td>

                      {/* Column 12: HPP Rata-rata (AVG) */}
                      <td className="py-1.5 px-3 border-r border-slate-200 text-right font-mono text-slate-700">
                        {priceCell(item, "avg")}
                      </td>

                      {/* Column 13: Harga Jual */}
                      <td className="py-1.5 px-3 border-r border-slate-200 text-right font-mono font-semibold text-emerald-700">
                        {priceCell(item, "sell")}
                      </td>

                      {/* Column 14: PPN */}
                      <td className="py-1.5 px-3 border-r border-slate-200 whitespace-nowrap text-slate-700">
                        {taxLabel(item)}
                      </td>

                      {/* Column 15: Keterangan */}
                      <td className="py-1.5 px-3 text-slate-500 truncate max-w-xs" title={item.notes || item.description || ""}>
                        {item.notes || item.description || "-"}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {/* Table Footer with pagination info */}
        <div className="shrink-0 p-1.5 bg-slate-50 border-t border-slate-300 flex flex-col sm:flex-row items-center justify-between text-xs text-slate-600 gap-2">
          <div className="flex items-center gap-2">
            <span>
              Menampilkan {items.length} dari total {total} item
            </span>
            {selectedItem && (
              <span className="inline-flex items-center gap-2 text-[11px] px-2 py-0.5 rounded bg-sky-100 text-sky-800 font-medium">
                {selectedItem.images?.[0]?.image_url && (
                  <img
                    src={
                      selectedItem.images[0].image_url.startsWith("http")
                        ? selectedItem.images[0].image_url
                        : `${(process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080/api/v1").replace(/\/api\/v1\/?$/, "")}${selectedItem.images[0].image_url}`
                    }
                    alt={selectedItem.name}
                    className="w-5 h-5 rounded object-cover border border-sky-300 bg-white"
                  />
                )}
                <span>Terpilih: {selectedItem.code} - {selectedItem.name}</span>
              </span>
            )}
          </div>

          <div className="flex items-center gap-2">
            <span className="text-[11px]">Tampilkan per halaman:</span>
            <select
              value={pageSize}
              onChange={(e) => {
                setPageSize(Number(e.target.value));
                setPage(1);
              }}
              className="px-2 py-0.5 border border-slate-300 rounded text-xs bg-white focus:outline-none"
            >
              <option value={20}>20</option>
              <option value={25}>25</option>
              <option value={50}>50</option>
              <option value={100}>100</option>
            </select>
          </div>
        </div>
      </div>

      {/* =========================================================================
          MODAL: KONFIRMASI HAPUS ITEM
         ========================================================================= */}
      {showDeleteConfirm && selectedItem && (
        <div className="fixed inset-0 bg-slate-900/40 backdrop-blur-xs flex items-center justify-center z-50 p-4">
          <div className="bg-white rounded-lg border border-slate-200 shadow-xl max-w-md w-full p-4 space-y-3">
            <div className="flex items-center gap-2.5 text-red-600 font-semibold text-sm">
              <AlertCircle className="w-5 h-5 shrink-0" />
              <span>Konfirmasi Hapus Item</span>
            </div>
            <p className="text-xs text-slate-600">
              Apakah Anda yakin ingin menghapus item:
              <br />
              <strong>{selectedItem.code}</strong> - {selectedItem.name}?
              <br />
              <span className="text-red-500 text-[11px] mt-1 block">
                Item yang memiliki riwayat transaksi penjualan/pembelian tidak dapat dihapus secara permanen.
              </span>
            </p>
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setShowDeleteConfirm(false)}
                className="px-3 py-1.5 border border-slate-300 rounded text-slate-700 hover:bg-slate-50 transition text-xs font-medium"
              >
                Batal
              </button>
              <button
                type="button"
                disabled={deleteMutation.isPending}
                onClick={() => deleteMutation.mutate(selectedItem.id)}
                className="px-3.5 py-1.5 bg-red-600 hover:bg-red-700 text-white rounded text-xs font-medium transition disabled:opacity-50"
              >
                {deleteMutation.isPending ? "Menghapus..." : "Ya, Hapus Item"}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* =========================================================================
          MODAL: VALIDASI SATUAN SALAH
         ========================================================================= */}
      {showWeights && (
        <ItemWeightModal onClose={() => setShowWeights(false)} onDone={() => {
          ["products", "products-list", "unit-weights"].forEach((k) => queryClient.invalidateQueries({ queryKey: [k] }));
        }} />
      )}
      {showBarcodeClaims && (
        <BarcodeClaimsModal onClose={() => setShowBarcodeClaims(false)} onDone={() => queryClient.invalidateQueries({ queryKey: ["products"] })} />
      )}
      {showBarcodeImport && (
        <ImportBarcodeModal onClose={() => setShowBarcodeImport(false)} onDone={() => queryClient.invalidateQueries({ queryKey: ["products"] })} />
      )}

      {showUnitCheckModal && (
        <div className="fixed inset-0 bg-slate-900/40 backdrop-blur-xs flex items-center justify-center z-50 p-4">
          <div className="bg-white rounded-lg border border-slate-200 shadow-xl max-w-2xl w-full p-4 space-y-3">
            <div className="flex items-center justify-between border-b border-slate-200 pb-2">
              <div className="flex items-center gap-2 text-slate-800 font-semibold text-sm">
                {isUnitAuditLoading || isUnitAuditFetching ? (
                  <RotateCcw className="w-4 h-4 text-sky-600 animate-spin" />
                ) : isUnitAuditError ? (
                  <XCircle className="w-4 h-4 text-rose-600" />
                ) : (unitAuditData?.issue_count || 0) > 0 ? (
                  <AlertCircle className="w-4 h-4 text-amber-600" />
                ) : (
                  <CheckCircle2 className="w-4 h-4 text-emerald-600" />
                )}
                <span>Pemeriksaan Konversi &amp; Satuan Salah</span>
              </div>
              <button
                type="button"
                onClick={() => setShowUnitCheckModal(false)}
                className="text-slate-400 hover:text-slate-700 font-bold"
              >
                ×
              </button>
            </div>

            {isUnitAuditLoading || isUnitAuditFetching ? (
              <div className="p-6 text-center text-xs text-slate-600 space-y-2">
                <div className="w-5 h-5 border-2 border-sky-500 border-t-transparent rounded-full animate-spin mx-auto" />
                <p>Memindai seluruh item dan rasio konversi satuan...</p>
              </div>
            ) : isUnitAuditError ? (
              <div className="p-3 bg-rose-50 border border-rose-200 rounded text-xs text-rose-800 space-y-2">
                <p className="font-semibold">Gagal menjalankan pemeriksaan konversi satuan.</p>
                <p className="text-[11px]">{(unitAuditError as any)?.response?.data?.message || (unitAuditError as any)?.message || "Terjadi kesalahan jaringan atau server."}</p>
                <button
                  type="button"
                  onClick={() => refetchUnitAudit()}
                  className="px-2.5 py-1 bg-rose-600 hover:bg-rose-700 text-white rounded text-[11px] font-medium transition"
                >
                  Coba Lagi
                </button>
              </div>
            ) : (unitAuditData?.issue_count || 0) === 0 ? (
              <div className="p-3 bg-emerald-50 border border-emerald-200 rounded text-xs text-emerald-800 space-y-1">
                <p className="font-semibold">Tidak ditemukan kesalahan satuan atau rasio konversi.</p>
                <p className="text-[11px]">
                  Telah memeriksa <strong>{unitAuditData?.total_products || 0}</strong> item aktif dan{" "}
                  <strong>{unitAuditData?.total_conversions || 0}</strong> aturan konversi satuan.
                </p>
              </div>
            ) : (
              <div className="space-y-2">
                <div className="p-2.5 bg-amber-50 border border-amber-200 rounded text-xs text-amber-900">
                  Ditemukan <strong>{unitAuditData?.issue_count || 0}</strong> temuan ({unitAuditData?.error_count || 0} error,{" "}
                  {unitAuditData?.warning_count || 0} peringatan) dari{" "}
                  <strong>{unitAuditData?.total_products || 0}</strong> item dan{" "}
                  <strong>{unitAuditData?.total_conversions || 0}</strong> konversi satuan.
                </div>
                <div className="max-h-64 overflow-auto border border-slate-200 rounded">
                  <table className="w-full text-left border-collapse text-[11px]">
                    <thead className="bg-slate-100 sticky top-0 border-b border-slate-200 text-slate-700">
                      <tr>
                        <th className="py-1.5 px-2">Kode</th>
                        <th className="py-1.5 px-2">Nama Item</th>
                        <th className="py-1.5 px-2">Level</th>
                        <th className="py-1.5 px-2">Detail Masalah</th>
                        <th className="py-1.5 px-2 text-center">Aksi</th>
                      </tr>
                    </thead>
                    <tbody>
                      {(unitAuditData?.issues || []).map((iss: any, idx: number) => (
                        <tr key={`${iss.product_id}-${iss.issue_type}-${idx}`} className="border-b border-slate-100 hover:bg-slate-50">
                          <td className="py-1.5 px-2 font-mono font-semibold text-slate-800 whitespace-nowrap">{iss.code}</td>
                          <td className="py-1.5 px-2 text-slate-800">{iss.name}</td>
                          <td className="py-1.5 px-2 whitespace-nowrap">
                            <span
                              className={`px-1.5 py-0.5 rounded text-[10px] font-semibold ${
                                iss.severity === "ERROR"
                                  ? "bg-rose-100 text-rose-700"
                                  : "bg-amber-100 text-amber-700"
                              }`}
                            >
                              {iss.severity}
                            </span>
                          </td>
                          <td className="py-1.5 px-2 text-slate-700">{iss.detail}</td>
                          <td className="py-1.5 px-2 text-center whitespace-nowrap">
                            <Link
                              href={`/master/items/${iss.product_id}/edit`}
                              onClick={() => setShowUnitCheckModal(false)}
                              className="inline-flex items-center gap-1 text-sky-600 hover:text-sky-800 font-semibold"
                            >
                              <ExternalLink className="w-3 h-3" />
                              <span>Edit</span>
                            </Link>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            )}

            <p className="text-[11px] text-slate-500">
              Pemeriksaan mencakup: satuan dasar kosong/hilang, rasio konversi &le; 0, satuan berbeda dengan rasio 1, konversi satuan dasar ke dirinya sendiri dengan rasio &ne; 1, serta duplikasi satuan konversi.
            </p>
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => refetchUnitAudit()}
                disabled={isUnitAuditLoading || isUnitAuditFetching}
                className="px-3 py-1.5 border border-slate-300 hover:bg-slate-50 disabled:opacity-50 text-slate-700 rounded text-xs font-medium transition flex items-center gap-1"
              >
                <RotateCcw className="w-3.5 h-3.5" />
                <span>Periksa Ulang</span>
              </button>
              <button
                type="button"
                onClick={() => setShowUnitCheckModal(false)}
                className="px-3.5 py-1.5 bg-slate-800 hover:bg-slate-900 text-white rounded text-xs font-medium transition"
              >
                Tutup
              </button>
            </div>
          </div>
        </div>
      )}

      {/* =========================================================================
          MODAL: UPDATE OTOMATIS HARGA SESUAI MARGIN PROFIT
         ========================================================================= */}
      {showApplyMarginModal && (
        <div className="fixed inset-0 bg-slate-900/40 backdrop-blur-xs flex items-center justify-center z-50 p-4">
          <div className="bg-white rounded-lg border border-slate-200 shadow-xl max-w-lg w-full p-4 space-y-3.5">
            <div className="flex items-center justify-between border-b border-slate-200 pb-2.5">
              <div className="flex items-center gap-2 text-slate-800 font-bold text-sm">
                <TrendingUp className="w-4 h-4 text-emerald-600" />
                <span>Update Otomatis Harga Obat Sesuai Margin</span>
              </div>
              <button
                type="button"
                onClick={() => setShowApplyMarginModal(false)}
                className="text-slate-400 hover:text-slate-700 font-bold text-base cursor-pointer"
              >
                ×
              </button>
            </div>

            <div className="space-y-3 text-xs text-slate-700">
              <div className="p-3 bg-emerald-50 border border-emerald-300 rounded-lg space-y-1.5">
                <span className="font-bold text-emerald-950 block text-[11.5px]">
                  Kalkulasi Harga Jual Massal Otomatis
                </span>
                <p className="text-[11px] text-emerald-900 leading-relaxed">
                  Sistem akan menghitung ulang Harga Jual obat berdasarkan:
                  <br />
                  <strong className="font-mono text-emerald-950">Harga Jual = Harga Pokok + (Margin % × Harga Pokok)</strong>
                </p>
              </div>

              <div>
                <label className="block text-slate-700 font-bold text-[11px] mb-1">
                  Persentase Margin Profit (%) :
                </label>
                <div className="relative">
                  <input
                    type="number"
                    step="0.1"
                    min="0"
                    value={marginProfitInput}
                    onChange={(e) => setMarginProfitInput(e.target.value)}
                    placeholder="Contoh: 20"
                    className="w-full h-8 px-2.5 pr-8 border-2 border-emerald-500 rounded font-bold text-emerald-900 focus:outline-none focus:border-emerald-600 bg-white text-sm"
                  />
                  <span className="absolute right-2.5 top-1.5 text-xs font-bold text-emerald-600">%</span>
                </div>
                <span className="text-[10px] text-slate-500 mt-1 block">
                  Nilai bawaan diambil dari Pengaturan Umum &gt; Min. Profit ({generalSettings?.min_profit_percent || "0"}%).
                </span>
              </div>

              {/* Pratinjau Dampak Aktual */}
              <div className="p-2.5 bg-amber-50 border border-amber-200 rounded-lg space-y-2">
                <div className="flex items-center gap-1.5 font-bold text-amber-900 text-[11px]">
                  <AlertCircle className="w-3.5 h-3.5 text-amber-600 shrink-0" />
                  <span>Pratinjau Dampak Perubahan Harga</span>
                </div>
                {isMarginPreviewLoading ? (
                  <p className="text-[11px] text-amber-800">Menghitung jumlah item yang terdampak...</p>
                ) : isMarginPreviewError || !marginPreview ? (
                  <p className="text-[11px] text-rose-700">Gagal memuat pratinjau item terdampak.</p>
                ) : (
                  <div className="space-y-1.5 text-[11px] text-amber-900">
                    <p>
                      <strong>{marginPreview.affected_count}</strong> dari <strong>{marginPreview.total_products}</strong> item aktif akan diubah harga jualnya.
                      {(marginPreview.locked_skipped_count > 0 || marginPreview.zero_cost_skipped_count > 0) && (
                        <span className="block text-[10.5px] text-amber-800 mt-0.5">
                          Dilewati:{" "}
                          {marginPreview.zero_cost_skipped_count > 0 && `${marginPreview.zero_cost_skipped_count} item HPP Rp 0`}
                          {marginPreview.zero_cost_skipped_count > 0 && marginPreview.locked_skipped_count > 0 && ", "}
                          {marginPreview.locked_skipped_count > 0 && `${marginPreview.locked_skipped_count} item harga terkunci`}
                          .
                        </span>
                      )}
                    </p>
                    {Array.isArray(marginPreview.samples) && marginPreview.samples.length > 0 && parsedMarginInput > 0 && (
                      <div className="bg-white border border-amber-200 rounded overflow-hidden">
                        <table className="w-full text-[10.5px] border-collapse">
                          <thead className="bg-amber-100/70 text-amber-950">
                            <tr>
                              <th className="py-1 px-2 text-left">Item (Sampel)</th>
                              <th className="py-1 px-2 text-right">HPP</th>
                              <th className="py-1 px-2 text-right">Lama</th>
                              <th className="py-1 px-2 text-right">Baru</th>
                            </tr>
                          </thead>
                          <tbody>
                            {marginPreview.samples.slice(0, 3).map((s: any) => (
                              <tr key={s.id} className="border-t border-amber-100">
                                <td className="py-1 px-2 truncate max-w-[180px]" title={`${s.code} - ${s.name}`}>
                                  <span className="font-mono font-semibold">{s.code}</span> {s.name}
                                </td>
                                <td className="py-1 px-2 text-right font-mono">{formatCurrency(s.purchase_price)}</td>
                                <td className="py-1 px-2 text-right font-mono text-slate-500">{formatCurrency(s.current_selling_price)}</td>
                                <td className="py-1 px-2 text-right font-mono font-bold text-emerald-700">{formatCurrency(s.new_selling_price)}</td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    )}
                  </div>
                )}
              </div>
            </div>

            <div className="flex justify-end gap-2 pt-2 border-t border-slate-200">
              <button
                type="button"
                disabled={isApplyingMargin}
                onClick={() => setShowApplyMarginModal(false)}
                className="px-3.5 py-1.5 border border-slate-300 rounded text-slate-700 hover:bg-slate-50 transition text-xs font-semibold cursor-pointer"
              >
                Batal
              </button>
              <button
                type="button"
                disabled={
                  isApplyingMargin ||
                  !marginProfitInput ||
                  isNaN(parsedMarginInput) ||
                  parsedMarginInput <= 0 ||
                  marginPreview?.affected_count === 0
                }
                onClick={handleApplyMarginProfit}
                className="px-4 py-1.5 bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white rounded text-xs font-bold flex items-center gap-1.5 shadow transition active:scale-95 cursor-pointer"
              >
                <Zap className="w-3.5 h-3.5" />
                <span>
                  {isApplyingMargin
                    ? "Memproses..."
                    : marginPreview?.affected_count > 0
                    ? `Terapkan ke ${marginPreview.affected_count} Item`
                    : "Terapkan Sekarang"}
                </span>
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
