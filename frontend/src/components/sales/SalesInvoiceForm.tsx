"use client";

import { localISODate } from "@/lib/date";
import { useDimensions, VolumeText } from "@/components/common/Dimension";
import { useGoBack } from "@/lib/navigation";
import { CancelSaleModal } from "@/components/sales/FulfillmentShared";
import { isCancelledDoc, SALE_CANCELLED_TEXT } from "@/lib/salesOrderLock";
import { useStockLimit } from "@/lib/sellableStock";
import ItemDiscountBreakdown from "@/components/common/ItemDiscountBreakdown";
import { SelectedItemImage } from "@/components/common/SelectedItemImage";

import React, { useState, useEffect, useMemo, useRef } from "react";
import { useRouter } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, Search, Plus, Pencil, Trash2, Info, DollarSign, AlertTriangle, Save, Printer, CreditCard, Building, Calendar, Check, X, User, Package, Calculator, Undo2, Barcode, FolderOpen as FolderOpenIcon, History as HistoryIcon, Ban } from "lucide-react";
import { CustomerLicenseNotice } from "@/components/common/LicenseNotice";
import { api, formatCurrency, formatDate , formatDateOnly } from "@/lib/api";
import { useAuthStore } from "@/lib/auth-store";
import { CariObatSalesModal } from "./CariObatSalesModal";
import { CariPelangganModal } from "./CariPelangganModal";
import { DetailItemSalesModal } from "./DetailItemSalesModal";
import { InlineItemSearchRow, focusInlineItemSearch, focusRowQty, focusRowUnitOrNext } from "@/components/common/InlineItemSearchRow";
import { FakturPenjualanDotMatrixModal } from "./FakturPenjualanDotMatrixModal";
import { StrukKasirThermalModal } from "./StrukKasirThermalModal";
import { RiwayatPembayaranSalesModal } from "./RiwayatPembayaranSalesModal";
import { InvoiceDocumentsModal, InvoiceDeductionsPanel } from "@/components/common/InvoiceDocumentsModal";
import { PilihBatchEDModal } from "./PilihBatchEDModal";
import PbfDocumentUpload from "@/components/common/PbfDocumentUpload";
import { isGolonganKetat, needsResep, newUUID, ResepPanel, useResep } from "@/components/sales/ResepUpload";
import { SearchableAccountSelect } from "@/components/common/SearchableAccountSelect";
import { useSPTypes, spTypeOptions } from "@/lib/spTypes";
import { ItemSortHeader, useItemSortOrder } from "@/components/common/ItemSortHeader";
import {
  KasirPaymentsEditor,
  KasirAmountMismatchModal,
  KasirPay,
  fitKasirPays,
  kasirPaysError,
  kasirPaysFromSale,
  kasirPaysPayload,
  kasirPaysTotal,
  newKasirPay,
} from "./KasirPayment";
import { useFormDraft } from "@/lib/formDraft";
import { FormWeight } from "@/components/common/Weight";
import { useUnchanged } from "@/lib/useUnchanged";

export interface SalesInvoiceItemRow {
  sale_item_id?: string;
  product_id: string;
  code: string;
  name: string;
  brand_name: string;
  qty: number;
  delivered_qty: number;
  unit_id: string;
  unit_name: string;
  unit_price: number;
  purchase_price?: number;
  margin_profit?: number;
  markup_percent?: number;
  discount_percent: number;
  line_total: number;
  stock?: number; // bisa dijual (stok - ditahan nota lain)
  total_stock?: number;
  held_stock?: number;
  rack?: string;
  drug_classification?: string;
  requires_prescription?: boolean;
  distribution_channel?: string;
  selling_price?: number;
  wholesale_price?: number;
  batch_mode?: "FEFO" | "MANUAL";
  batch_number?: string;
  expired_date?: string;
  tebus_murah_id?: string; // item promo Tebus Murah (harga dikunci harga tebus)
}

interface SalesInvoiceFormProps {
  isEdit?: boolean;
  invoiceId?: string;
  mode?: "INVOICE" | "CASHIER";
}

export const SalesInvoiceForm: React.FC<SalesInvoiceFormProps> = ({
  isEdit = false,
  invoiceId,
  mode = "INVOICE",
}) => {
  const router = useRouter();
  const goBack = useGoBack(mode === "CASHIER" ? "/sales/cashier" : "/sales/invoices");
  const queryClient = useQueryClient();
  const { user } = useAuthStore();

  const isGudang = Boolean(
    user?.roles?.some((r: any) => {
      const roleName = (typeof r === "string" ? r : r?.name || "").toUpperCase();
      return roleName.includes("GUDANG");
    }) || user?.username?.toLowerCase() === "gudang"
  );

  // Modals state
  const [isCustomerModalOpen, setIsCustomerModalOpen] = useState(false);
  const [isItemModalOpen, setIsItemModalOpen] = useState(false);
  const [itemModalKeyword, setItemModalKeyword] = useState("");
  // Batal item / invoice (alur picking): menggantikan Hapus agar gudang & checker diberi tahu
  const [cancelPre, setCancelPre] = useState<string[] | null>(null);
  const [batchModalRowIndex, setBatchModalRowIndex] = useState<number | null>(null);
  const [isEditRowModalOpen, setIsEditRowModalOpen] = useState(false);
  const [editingRow, setEditingRow] = useState<SalesInvoiceItemRow | null>(null);
  const [isHargaJualModalOpen, setIsHargaJualModalOpen] = useState(false);
  const [isInfoRowModalOpen, setIsInfoRowModalOpen] = useState(false);
  const [isBayarModalOpen, setIsBayarModalOpen] = useState(false);
  const [isSaveConfirmModalOpen, setIsSaveConfirmModalOpen] = useState(false);
  const [isPbfDocModalOpen, setIsPbfDocModalOpen] = useState(false);
  const [pbfDocCount, setPbfDocCount] = useState(0);
  const [isPrintModalOpen, setIsPrintModalOpen] = useState(false);
  const [isPrintedLocally, setIsPrintedLocally] = useState(false);
  const [targetPrintSaleId, setTargetPrintSaleId] = useState<string | null>(invoiceId || null);
  const [isThermalPrintOpen, setIsThermalPrintOpen] = useState(false);
  const [isThermalPrintAfterSave, setIsThermalPrintAfterSave] = useState(false);
  const [isRiwayatPembayaranOpen, setIsRiwayatPembayaranOpen] = useState(false);
  const [isDokumenOpen, setIsDokumenOpen] = useState(false);
  const closeDokumen = React.useCallback(() => setIsDokumenOpen(false), []);
  const [barcodeInput, setBarcodeInput] = useState("");
  const [barcodeError, setBarcodeError] = useState<string | null>(null);

  // Persistent / Draft Sale ID for linking documents before creation
  const [draftSaleId] = useState<string>(() => {
    if (invoiceId) return invoiceId;
    return newUUID();
  });

  // Form Fields matching Reference Screenshot
  const [invoiceNo, setInvoiceNo] = useState("Auto");
  const [invoiceDate, setInvoiceDate] = useState(() => {
    const now = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${pad(now.getDate())}/${pad(now.getMonth() + 1)}/${now.getFullYear()} ${pad(
      now.getHours()
    )}:${pad(now.getMinutes())}:${pad(now.getSeconds())}`;
  });

  const [selectedCustomer, setSelectedCustomer] = useState<any | null>(null);
  const [salesStatus, setSalesStatus] = useState("Select...");
  const [warehouseId, setWarehouseId] = useState("");
  const [salesRepId, setSalesRepId] = useState("");
  const [ppnType, setPpnType] = useState<"Non" | "Include" | "Exclude">("Non");

  // PBF Surat Pesanan (SP) & BPOM Compliance Fields
  const [spType, setSpType] = useState("REGULER");
  const { data: spTypeList } = useSPTypes();
  const [spNumber, setSpNumber] = useState("");
  const [pbfOriginInvoiceNo, setPbfOriginInvoiceNo] = useState("");

  // Items table
  const [items, setItems] = useState<SalesInvoiceItemRow[]>([]);
  // Urutan tampilan item terpilih (klik kolom Kode / Nama)
  const { order: itemOrder, sort: itemSort, toggle: toggleItemSort } = useItemSortOrder(items);
  const [selectedRowIndex, setSelectedRowIndex] = useState<number | null>(null);

  // Bottom form fields matching Screenshot
  const [deliveryDate, setDeliveryDate] = useState(() => {
    const now = new Date();
    return localISODate(now);
  });
  const [notes, setNotes] = useState("");
  const [deliveryMethod, setDeliveryMethod] = useState<"DIKIRIM" | "DIAMBIL">(
    mode === "CASHIER" ? "DIAMBIL" : "DIKIRIM"
  );
  const [taxPercent, setTaxPercent] = useState<number>(0);
  const [taxCheckbox, setTaxCheckbox] = useState(false);
  const [nominalDiscount, setNominalDiscount] = useState<number>(0);
  const [discountPercent, setDiscountPercent] = useState<number>(0);
  // Promosi: Diskon Periode otomatis di Kasir, opsional (centang) di Faktur Penjualan
  const [applyPeriodicDiscount, setApplyPeriodicDiscount] = useState<boolean>(mode === "CASHIER");
  const [redeemPoints, setRedeemPoints] = useState<number>(0);
  const [notaDiscountPercent, setNotaDiscountPercent] = useState<number>(0);
  const [extraFee, setExtraFee] = useState<number>(0);
  const [extraFeeCheckbox, setExtraFeeCheckbox] = useState(false);

  // Payment states matching ApotekPro format
  const [paymentMethod, setPaymentMethod] = useState<"TUNAI" | "TRANSFER" | "KREDIT">("TUNAI");
  // Kasir: metode bayar (Tunai / Kartu / E-Money) & validasi nominal harus pas
  // Pembayaran kasir: bisa beberapa metode dalam satu transaksi, jumlahnya harus pas dengan total
  const [kasirPays, setKasirPays] = useState<KasirPay[]>(() => [newKasirPay()]);
  const [kasirMismatchOpen, setKasirMismatchOpen] = useState(false);
  const [cashAccountId, setCashAccountId] = useState("");
  const [dpAmount, setDpAmount] = useState<number>(0);
  const [bayarTunai, setBayarTunai] = useState<number>(0);
  const [bayarDeposit, setBayarDeposit] = useState<number>(0);
  const [bayarKredit, setBayarKredit] = useState<number>(0);
  const [isPrintAfterSave, setIsPrintAfterSave] = useState(false);
  const [isSaving, setIsSaving] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [successMsg, setSuccessMsg] = useState<string | null>(null);

  // Queries
  const { data: customers = [] } = useQuery({
    queryKey: ["customers-sales-select"],
    queryFn: async () => {
      const res = await api.get("/customers");
      return res.data?.data || [];
    },
  });

  const { data: warehouses = [] } = useQuery({
    queryKey: ["warehouses-sales-select"],
    queryFn: async () => {
      const res = await api.get("/warehouses");
      return res.data?.data || [];
    },
  });

  const { data: salesReps = [] } = useQuery({
    queryKey: ["sales-reps-invoice-select"],
    queryFn: async () => {
      const res = await api.get("/sales-reps");
      return res.data?.data || [];
    },
  });

  const { data: units = [] } = useQuery({
    queryKey: ["units-sales-select"],
    queryFn: async () => {
      const res = await api.get("/units");
      return res.data?.data || [];
    },
  });

  const { data: accountsList = [] } = useQuery({
    queryKey: ["cash-bank-accounts-select"],
    queryFn: async () => {
      const res = await api.get("/accounting/accounts");
      return (
        res.data?.data?.filter(
          (a: any) =>
            !a.is_header &&
            (a.subtype === "CASH_BANK" || (a.code && a.code.startsWith("1-11")))
        ) || []
      );
    },
  });

  // Query general settings for profit margin & pricing policy
  const { data: generalSettings = {} } = useQuery<Record<string, string>>({
    queryKey: ["settings-general"],
    queryFn: async () => {
      const res = await api.get("/settings/groups/GENERAL");
      return res.data?.data || {};
    },
  });

  // Query linked documents for this sale
  const { data: saleDocs = [], refetch: refetchSaleDocs } = useQuery({
    queryKey: ["sale-documents-count", draftSaleId],
    queryFn: async () => {
      const res = await api.get(`/documents?entity_type=sale&entity_id=${draftSaleId}`);
      return res.data?.data || [];
    },
    enabled: !!draftSaleId,
  });

  useEffect(() => {
    if (saleDocs) {
      setPbfDocCount(saleDocs.length);
    }
  }, [saleDocs]);

  // Obat wajib resep yang dijual eceran. Sarana farmasi memakai Surat Pesanan, bukan resep.
  const isApotek = user?.company?.business_type === "APOTEK";
  const rxNames = (mode === "CASHIER" || !selectedCustomer?.is_pharmacy_facility)
    ? items.filter((it) => needsResep(it)).map((it) => it.name)
    : [];
  // Di Kasir resep selalu bisa dilampirkan; wajib hanya bila ada obat di rxNames
  const showResep = rxNames.length > 0 || (mode === "CASHIER" && items.length > 0);
  const resep = useResep("sale", draftSaleId, showResep);

  // Default warehouse
  useEffect(() => {
    if (warehouses.length > 0 && !warehouseId) {
      setWarehouseId(warehouses[0].id);
    }
  }, [warehouses, warehouseId]);

  // Default cash/bank account
  useEffect(() => {
    if (accountsList.length > 0 && !cashAccountId) {
      if (mode === "CASHIER") {
        const kasKecilAcc = accountsList.find(
          (a: any) =>
            a.code === "1-1110" || a.name?.toUpperCase().includes("KAS KECIL")
        );
        setCashAccountId(kasKecilAcc ? kasKecilAcc.id : accountsList[0].id);
      } else {
        const defaultAcc = accountsList.find(
          (a: any) =>
            a.code === "1-1110" ||
            a.code === "1-1121" ||
            a.name?.toUpperCase().includes("KAS")
        );
        setCashAccountId(defaultAcc ? defaultAcc.id : accountsList[0].id);
      }
    }
  }, [accountsList, cashAccountId, mode]);

  // Default customer if none selected on initial load
  const hasInitializedCustomer = useRef(false);
  useEffect(() => {
    if (customers.length > 0 && !hasInitializedCustomer.current) {
      hasInitializedCustomer.current = true;
      if (mode === "CASHIER") {
        if (isEdit) return; // transaksi lama: pelanggan diambil dari data sale
        const kasirCust = customers.find(
          (c: any) => c.code?.toUpperCase() === "KASIR" || c.name?.toUpperCase() === "KASIR"
        );
        if (kasirCust) {
          setSelectedCustomer(kasirCust);
        } else {
          api
            .get("/sales/kasir-customer")
            .then((res) => res.data?.data && setSelectedCustomer(res.data.data))
            .catch(() => setSelectedCustomer(null));
        }
      } else {
        setSelectedCustomer(customers[0]);
      }
    }
  }, [customers, mode, isEdit]);

  // Load existing Sale if isEdit
  const { data: existingSale } = useQuery({
    queryKey: ["sale-detail", invoiceId],
    queryFn: async () => {
      if (!invoiceId) return null;
      const res = await api.get(`/sales/${invoiceId}`);
      return res.data?.data;
    },
    enabled: isEdit && Boolean(invoiceId),
  });

  // Status apakah pembayaran sudah disubmit
  // Sesuai aturan: jika pembayaran sudah disubmit, tombol bayar didisable karena pelunasan piutang dilakukan melalui menu Bayar Piutang
  // Status apakah transaksi penjualan sudah diposting / selesai -> Transaksi Terkunci
  // Transaksi kasir (POS) yang sudah POSTED tetap boleh diubah: backend membalik stok, jurnal & kas lalu memposting ulang
  // Transaksi kasir yang sudah lunas: tidak bisa dibayar lagi, hanya metode bayar yang bisa diubah
  const isCashierPaid = Boolean(mode === "CASHIER" && existingSale && existingSale.payment_status === "PAID");
  const isCashierEditable = Boolean(
    mode === "CASHIER" && existingSale && existingSale.type === "POS" && existingSale.status === "POSTED" && !isCashierPaid
  );

  const isInvoiceLocked = !isCashierEditable && Boolean(
    existingSale && (
      existingSale.status === "POSTED" ||
      existingSale.status === "SELESAI" ||
      existingSale.status === "DIKIRIM"
    )
  );

  // Faktur alur picking: tidak dihapus/diedit bebas, tapi DIBATALKAN (per item / seluruh invoice) → notif HP gudang & checker
  const isFf = Boolean(isEdit && existingSale?.fulfillment_status);
  const ffCancelable = isFf && !["DIKIRIM", "SELESAI", "DITERIMA", "CANCELLED"].includes(String(existingSale?.status || "").toUpperCase());

  const isPaymentSubmitted = !isCashierEditable && Boolean(
    (existingSale && (
      existingSale.payment_status === "PAID" ||
      existingSale.payment_status === "PARTIAL" ||
      existingSale.payment_status === "TEMPO" ||
      (Number(existingSale.paid_amount) || 0) > 0 ||
      (Number(existingSale.remaining_amount) || 0) > 0
    )) ||
    salesStatus === "LUNAS" ||
    (isEdit && Boolean(invoiceId))
  );

  useEffect(() => {
    if (existingSale) {
      setInvoiceNo(existingSale.invoice_no || "Auto");
      if (existingSale.created_at) {
        const d = new Date(existingSale.created_at);
        const pad = (n: number) => String(n).padStart(2, "0");
        setInvoiceDate(
          `${pad(d.getDate())}/${pad(d.getMonth() + 1)}/${d.getFullYear()} ${pad(
            d.getHours()
          )}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
        );
      }
      if (existingSale.customer) {
        setSelectedCustomer(existingSale.customer);
      }
      if (existingSale.warehouse_id) {
        setWarehouseId(existingSale.warehouse_id);
      }
      if (existingSale.sales_rep_id) {
        setSalesRepId(existingSale.sales_rep_id);
      }
      if (existingSale.payment_status) {
        setSalesStatus(existingSale.payment_status === "PAID" ? "LUNAS" : "BELUM LUNAS");
      }
      if (existingSale.notes) {
        setNotes(existingSale.notes);
      }
      if (existingSale.delivery_method === "DIAMBIL" || existingSale.delivery_method === "DIKIRIM") {
        setDeliveryMethod(existingSale.delivery_method);
      }
      if (existingSale.delivery_date) {
        setDeliveryDate(existingSale.delivery_date.split("T")[0]);
      } else if (existingSale.customer_sp_date) {
        setDeliveryDate(existingSale.customer_sp_date.split("T")[0]);
      }
      if (existingSale.customer_sp_type) setSpType(existingSale.customer_sp_type);
      if (existingSale.customer_sp_number) setSpNumber(existingSale.customer_sp_number);
      if (existingSale.pbf_origin_invoice_no) setPbfOriginInvoiceNo(existingSale.pbf_origin_invoice_no);
      if (existingSale.tax_percent !== undefined) {
        const tp = Number(existingSale.tax_percent) || 0;
        setTaxPercent(tp);
        setPpnType(tp > 0 ? (existingSale.tax_include ? "Include" : "Exclude") : "Non");
        setTaxCheckbox(tp > 0);
      }
      if (existingSale.discount !== undefined) {
        const promoPart = (Number(existingSale.promo_discount) || 0) + (Number(existingSale.point_discount) || 0);
        setNominalDiscount(Math.max(0, (Number(existingSale.discount) || 0) - promoPart));
      }
      // Pot % & Pot Nota % tersimpan: tampilkan lagi saat ubah / lihat detail
      setDiscountPercent(Number(existingSale.discount_percent) || 0);
      setNotaDiscountPercent(Number(existingSale.nota_discount_percent) || 0);
      setApplyPeriodicDiscount((Number(existingSale.promo_discount) || 0) > 0);
      setRedeemPoints(Number(existingSale.points_redeemed) || 0);
      if (existingSale.shipping_fee !== undefined && existingSale.shipping_fee > 0) {
        setExtraFee(existingSale.shipping_fee);
        setExtraFeeCheckbox(true);
      }
      if (Array.isArray(existingSale.payments) && existingSale.payments.length > 0) {
        setKasirPays(kasirPaysFromSale(existingSale.payments));
      }
      if (existingSale.paid_amount !== undefined) {
        const paid = Number(existingSale.paid_amount) || 0;
        const total = Number(existingSale.total_amount) || 0;
        setBayarTunai(paid);
        setBayarKredit(Math.max(0, total - paid));
      }

      if (Array.isArray(existingSale.items)) {
        const mappedItems: SalesInvoiceItemRow[] = existingSale.items.map((it: any) => {
          const prod = it.product || {};
          const qty = Number(it.qty || 1);
          const unitPrice = Number(it.unit_price || 0);
          const disc = Number(it.discount || 0);
          const lineTot = Number(it.subtotal || qty * unitPrice - disc);
          const discPct = qty * unitPrice > 0 ? (disc / (qty * unitPrice)) * 100 : 0;

          return {
            sale_item_id: it.id,
            product_id: it.product_id,
            code: prod.sku || prod.code || it.code || "-",
            name: prod.name || it.name || "-",
            brand_name: prod.brand?.name || prod.brand_name || "-",
            qty: qty,
            delivered_qty: qty,
            unit_id: it.unit_id || prod.base_unit_id,
            unit_name: it.unit?.name || prod.base_unit?.name || "PCS",
            unit_price: unitPrice,
            discount_percent: Math.round(discPct * 100) / 100,
            line_total: lineTot,
            stock: Number(prod.available_stock ?? prod.total_stock ?? prod.stock ?? 0),
            total_stock: Number(prod.total_stock ?? prod.stock ?? 0),
            held_stock: Number(prod.held_stock ?? 0),
            rack: prod.rack || "-",
            drug_classification: prod.drug_classification || "Obat Bebas",
            requires_prescription: !!prod.requires_prescription,
            distribution_channel: prod.distribution_channel || "ALL",
            selling_price: prod.selling_price || unitPrice,
            wholesale_price: prod.wholesale_price || unitPrice,
            batch_mode: it.batch_number ? "MANUAL" : "FEFO",
            batch_number: it.batch_number || "",
            expired_date: it.expired_date ? new Date(it.expired_date).toISOString().split("T")[0] : "",
            tebus_murah_id: it.tebus_murah_id || undefined,
          };
        });
        setItems(mappedItems);
        if (mappedItems.length > 0) setSelectedRowIndex(0);
      }
    }
  }, [existingSale]);

  // Jumlah tidak boleh melebihi stok yang bisa dijual di gudang terpilih
  const stockLimit = useStockLimit({
    warehouseId,
    items,
    setItems,
    enabled: (!isEdit || Boolean(existingSale)) && !isInvoiceLocked,
    saleId: isEdit ? invoiceId : undefined,
  });

  // Open Detail Item modal
  const handleOpenEditRow = (targetIdx?: number) => {
    const idx = targetIdx !== undefined ? targetIdx : selectedRowIndex;
    if (idx === null || !items[idx]) {
      alert("Pilih baris item yang ingin diubah terlebih dahulu.");
      return;
    }
    setSelectedRowIndex(idx);
    setEditingRow({ ...items[idx] });
    setIsEditRowModalOpen(true);
  };

  const handleSaveDetailItem = (updatedRow: any) => {
    if (selectedRowIndex === null) return;
    if (!stockLimit.checkRow(selectedRowIndex, { ...items[selectedRowIndex], ...updatedRow })) return;
    const updated = [...items];
    const prevRow = updated[selectedRowIndex];
    updated[selectedRowIndex] = {
      ...prevRow,
      ...updatedRow,
    };
    if (prevRow.tebus_murah_id) {
      // Item Tebus Murah: harga & diskon mengikuti promo
      const row = updated[selectedRowIndex];
      row.unit_price = prevRow.unit_price;
      row.discount_percent = 0;
      row.line_total = row.unit_price * row.qty;
    }
    setItems(updated);
    setIsEditRowModalOpen(false);
  };

  // Calculations
  const itemCount = items.length;
  const totalDeliveredQty = items.reduce((sum, it) => sum + (it.qty || 0), 0);
  const subTotal = items.reduce((sum, it) => sum + (it.line_total || 0), 0);

  // Discount computation (both Pot % and Pot Nota % can be filled simultaneously)
  const pot1Amount = useMemo(() => {
    return (subTotal * (Number(discountPercent) || 0)) / 100;
  }, [subTotal, discountPercent]);

  const potNotaAmount = useMemo(() => {
    return ((subTotal - pot1Amount) * (Number(notaDiscountPercent) || 0)) / 100;
  }, [subTotal, pot1Amount, notaDiscountPercent]);

  const calculatedNominalDiscount = useMemo(() => {
    if (discountPercent > 0 || notaDiscountPercent > 0) {
      return Math.round(pot1Amount + potNotaAmount);
    }
    return nominalDiscount;
  }, [discountPercent, notaDiscountPercent, pot1Amount, potNotaAmount, nominalDiscount]);

  // ===== Promosi & Point =====
  const { data: activePromo } = useQuery({
    queryKey: ["active-sales-promotions", selectedCustomer?.id || "", invoiceId || ""],
    queryFn: async () => {
      const params = new URLSearchParams();
      if (selectedCustomer?.id) params.append("customer_id", selectedCustomer.id);
      if (isEdit && invoiceId) params.append("exclude_sale_id", invoiceId);
      const res = await api.get(`/sales/promotions/active?${params.toString()}`);
      return res.data?.data || null;
    },
    staleTime: 60_000,
  });
  const periodicDisc = activePromo?.periodic_discount || null;
  const activePromotions: any[] = activePromo?.promotions || [];
  const tebusMurahList: any[] = activePromo?.tebus_murah || [];
  const pointInfo = activePromo?.point || null;

  // Subtotal di luar item tebus murah (dasar Diskon Periode & syarat minimal tebus murah)
  const regularSubTotal = items.reduce((sum, it) => sum + (it.tebus_murah_id ? 0 : it.line_total || 0), 0);

  const promoDiscountAmount = useMemo(() => {
    if (!applyPeriodicDiscount || !periodicDisc) return 0;
    const base = Math.max(0, regularSubTotal - calculatedNominalDiscount);
    return Math.round((base * (Number(periodicDisc.discount_percent) || 0)) / 100);
  }, [applyPeriodicDiscount, periodicDisc, regularSubTotal, calculatedNominalDiscount]);

  const pointRedeemValue = Number(pointInfo?.redeem_value) || 0;
  const canRedeemPoints = Boolean(pointInfo?.redeem_active && pointInfo?.customer_is_member && pointRedeemValue > 0);
  const maxRedeemPoints = canRedeemPoints
    ? Math.max(
        0,
        Math.min(
          Math.floor(Number(pointInfo?.balance) || 0),
          Math.floor(Math.max(0, subTotal - calculatedNominalDiscount - promoDiscountAmount) / pointRedeemValue)
        )
      )
    : 0;
  const effectiveRedeemPoints = Math.min(Math.max(0, Math.floor(redeemPoints || 0)), maxRedeemPoints);
  const pointDiscountAmount = effectiveRedeemPoints * pointRedeemValue;

  const afterDiscount = Math.max(0, subTotal - calculatedNominalDiscount - promoDiscountAmount - pointDiscountAmount);

  const calculatedTaxAmount = useMemo(() => {
    if (!taxCheckbox || taxPercent <= 0) return 0;
    if (ppnType === "Include") {
      return (afterDiscount * taxPercent) / (100 + taxPercent);
    }
    return (afterDiscount * taxPercent) / 100;
  }, [afterDiscount, taxPercent, taxCheckbox, ppnType]);

  const totalAkhir = useMemo(() => {
    let base = afterDiscount;
    if (ppnType === "Exclude" && taxCheckbox) {
      base += calculatedTaxAmount;
    }
    if (extraFeeCheckbox && extraFee > 0) {
      base += Number(extraFee);
    }
    return Math.round(base);
  }, [afterDiscount, calculatedTaxAmount, ppnType, taxCheckbox, extraFee, extraFeeCheckbox]);

  // Handle select product from CariObatSalesModal
  const handleSelectItem = async (prod: any) => {
    const stock = await stockLimit.checkAdd(prod);
    if (!stock) return;
    const items = stockLimit.itemsRef.current;
    const chosenBatch = prod._selectedBatch as
      | { batch_mode: "FEFO" | "MANUAL"; batch_number: string; expired_date: string }
      | undefined;
    const chosenBatchNo = chosenBatch?.batch_mode === "MANUAL" ? chosenBatch.batch_number : "";
    const existingIndex = items.findIndex(
      (it) => !it.tebus_murah_id && it.product_id === prod.id && (it.batch_number || "") === chosenBatchNo && (!prod.base_unit_id || it.unit_id === prod.base_unit_id)
    );
    const price = Number(prod.selling_price || prod.unit_price || 0);
    const purchasePrice = Number(prod.purchase_price || prod.avg_cost || 0);
    const unitName = prod.base_unit?.name || prod.unit_name || "PCS";
    const unitId = prod.base_unit_id || prod.unit_id || (units[0]?.id || "");
    const brand = prod.brand?.name || prod.brand_name || prod.manufacturer || "-";

    const configuredMargin = Number(
      prod.markup_percent || generalSettings?.min_profit_percent || 0
    );
    const margin = configuredMargin > 0 ? configuredMargin : (purchasePrice > 0 ? ((price - purchasePrice) / purchasePrice) * 100 : 0);
    const confirmBelowHpp = generalSettings?.confirm_price_below_hpp === "true";
    const minProfit = parseFloat(generalSettings?.min_profit_percent || "0");

    if (purchasePrice > 0 && confirmBelowHpp && price < purchasePrice) {
      alert(`⚠️ Peringatan: Harga jual item "${prod.name}" (Rp ${price.toLocaleString()}) lebih kecil dari Harga Pokok / HPP (Rp ${purchasePrice.toLocaleString()})!`);
    } else if (purchasePrice > 0 && minProfit > 0 && Number(margin.toFixed(1)) < minProfit) {
      alert(`⚠️ Peringatan: Margin keuntungan item "${prod.name}" (${margin.toFixed(1)}%) di bawah batas Minimum Profit (${minProfit}%)!`);
    }

    if (existingIndex >= 0) {
      const updated = [...items];
      const cur = updated[existingIndex];
      const newQty = cur.qty + 1;
      const lineDisc = (cur.unit_price * (cur.discount_percent / 100)) * newQty;
      cur.qty = newQty;
      cur.delivered_qty = newQty;
      cur.line_total = cur.unit_price * newQty - lineDisc;
      cur.purchase_price = purchasePrice;
      cur.margin_profit = margin;
      cur.markup_percent = configuredMargin;
      setItems(updated);
      setSelectedRowIndex(existingIndex);
      focusRowQty(existingIndex);
    } else {
      const newRow: SalesInvoiceItemRow = {
        product_id: prod.id,
        code: prod.code || prod.sku || "-",
        name: prod.name || "-",
        brand_name: brand,
        qty: 1,
        delivered_qty: 1,
        unit_id: unitId,
        unit_name: unitName,
        unit_price: price,
        purchase_price: purchasePrice,
        margin_profit: margin,
        markup_percent: configuredMargin,
        discount_percent: 0,
        line_total: price,
        stock: stock.available,
        total_stock: stock.stock,
        held_stock: stock.held,
        rack: prod.rack || "-",
        drug_classification: prod.drug_classification || "Obat Bebas",
        requires_prescription: !!prod.requires_prescription,
        distribution_channel: prod.distribution_channel || "ALL",
        selling_price: price,
        wholesale_price: Number(prod.wholesale_price || price),
        batch_mode: chosenBatch?.batch_mode === "MANUAL" ? "MANUAL" : "FEFO",
        batch_number: chosenBatchNo,
        expired_date: chosenBatch?.batch_mode === "MANUAL" ? chosenBatch.expired_date : "",
      };
      const newItems = [...items, newRow];
      setItems(newItems);
      setSelectedRowIndex(newItems.length - 1);
      focusRowQty(newItems.length - 1);
    }
  };

  // Tambah item promo Tebus Murah ke daftar (harga = harga tebus)
  const handleAddTebusMurah = async (tm: any) => {
    if (items.some((it) => it.tebus_murah_id === tm.id)) {
      alert("Item tebus murah ini sudah ada di daftar.");
      return;
    }
    const prod = tm.product || {};
    const stock = await stockLimit.checkAdd({ id: tm.product_id, name: prod.name || "-", base_unit_id: tm.unit_id || prod.base_unit_id });
    if (!stock) return;
    const current = stockLimit.itemsRef.current;
    if (current.some((it) => it.tebus_murah_id === tm.id)) return; // klik dobel saat stok diperiksa
    const price = Number(tm.redeem_price) || 0;
    const qty = 1;
    const newRow: SalesInvoiceItemRow = {
      product_id: tm.product_id,
      code: prod.code || "-",
      name: `${prod.name || "-"} (Tebus Murah)`,
      brand_name: prod.brand?.name || "-",
      qty,
      delivered_qty: qty,
      unit_id: tm.unit_id || prod.base_unit_id || "",
      unit_name: tm.unit?.name || prod.base_unit?.name || "PCS",
      unit_price: price,
      purchase_price: Number(prod.purchase_price) || 0,
      margin_profit: 0,
      markup_percent: 0,
      discount_percent: 0,
      line_total: price * qty,
      stock: stock.available,
      total_stock: stock.stock,
      held_stock: stock.held,
      rack: prod.rack || "-",
      drug_classification: prod.drug_classification || "Obat Bebas",
      requires_prescription: !!prod.requires_prescription,
      distribution_channel: prod.distribution_channel || "ALL",
      selling_price: price,
      wholesale_price: price,
      batch_mode: "FEFO",
      batch_number: "",
      expired_date: "",
      tebus_murah_id: tm.id,
    };
    const newItems = [...current, newRow];
    setItems(newItems);
    setSelectedRowIndex(newItems.length - 1);
  };

  // Handle fast barcode scanner
  const handleBarcodeScan = async (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter") {
      e.preventDefault();
      const code = barcodeInput.trim();
      if (!code) return;
      try {
        const res = await api.get(
          `/products?search=${encodeURIComponent(code)}&page_size=10${
            mode === "CASHIER" ? "&retail_only=true" : ""
          }`
        );
        const itemsList = res.data?.data?.items || [];
        const match =
          itemsList.find((p: any) => p.barcode === code || p.code === code) ||
          itemsList[0];
        if (match) {
          if (mode === "CASHIER") {
            const cls = String(match.drug_classification || "").toUpperCase();
            if (
              isGolonganKetat(cls) ||
              match.distribution_channel === "PBF_ONLY" ||
              match.is_sold_in_pharmacy === false
            ) {
              setBarcodeError(
                `⛔ "${match.name}" tidak boleh dijual di kasir. Gunakan menu Resep Dokter di unit Apotek.`
              );
              setTimeout(() => setBarcodeError(null), 4000);
              setBarcodeInput("");
              return;
            }
          }
          handleSelectItem(match);
          setBarcodeInput("");
          setBarcodeError(null);
        } else {
          setBarcodeError(
            `Item dengan barcode "${code}" tidak ditemukan atau bukan obat retail bebas.`
          );
          setTimeout(() => setBarcodeError(null), 3000);
        }
      } catch (err: any) {
        setBarcodeError("Gagal mencari barcode item: " + err.message);
        setTimeout(() => setBarcodeError(null), 3000);
      }
    }
  };

  // Update item field
  const handleUpdateItem = (
    index: number,
    field: "qty" | "unit_price" | "discount_percent",
    value: number
  ) => {
    if (field === "qty") value = stockLimit.limitQty(index, value);
    setItems((prev) =>
      prev.map((item, i) => {
        if (i !== index) return item;
        const updated = { ...item, [field]: value };
        if (field === "qty") updated.delivered_qty = value;
        const disc = (updated.unit_price * (updated.discount_percent / 100)) * updated.qty;
        updated.line_total = Math.max(0, updated.unit_price * updated.qty - disc);

        if (field === "unit_price" && updated.purchase_price && updated.purchase_price > 0) {
          const margin = ((value - updated.purchase_price) / updated.purchase_price) * 100;
          updated.margin_profit = margin;
          updated.markup_percent = margin;
          const confirmBelowHpp = generalSettings?.confirm_price_below_hpp === "true";
          const minProfit = parseFloat(generalSettings?.min_profit_percent || "0");
          if (confirmBelowHpp && value < updated.purchase_price) {
            alert(`⚠️ Peringatan: Harga jual item "${item.name}" (Rp ${value.toLocaleString()}) lebih kecil dari Harga Pokok / HPP (Rp ${updated.purchase_price.toLocaleString()})!`);
          } else if (minProfit > 0 && Number(margin.toFixed(1)) < minProfit) {
            alert(`⚠️ Peringatan: Margin keuntungan item "${item.name}" (${margin.toFixed(1)}%) di bawah batas Minimum Profit (${minProfit}%)!`);
          }
        }
        return updated;
      })
    );
  };

  // Ganti satuan jual baris (Tablet / Strip / Box): harga, HPP, dan batas stok mengikuti satuan baru.
  const handleChangeUnit = (index: number, unitId: string) => {
    const row = items[index];
    if (!row || row.tebus_murah_id) return;
    const opts = stockLimit.unitOptions(row.product_id);
    const next = opts.find((o) => o.unit_id === unitId);
    if (!next) return;
    const curMult = opts.find((o) => o.unit_id === row.unit_id)?.multiplier || 1;
    const baseSelling = opts.find((o) => o.multiplier === 1)?.selling_price || (row.selling_price ? row.selling_price / curMult : 0);
    const price = next.selling_price > 0 ? next.selling_price : Math.round(baseSelling * next.multiplier);
    const purchase = row.purchase_price ? Math.round((row.purchase_price / curMult) * next.multiplier * 100) / 100 : row.purchase_price;
    const updated: SalesInvoiceItemRow = {
      ...row,
      unit_id: next.unit_id,
      unit_name: next.name,
      unit_price: price,
      selling_price: price,
      purchase_price: purchase,
    };
    // Jumlah tidak boleh melebihi stok dalam satuan baru (pemberitahuan ditampilkan bila melebihi)
    if (!stockLimit.checkRow(index, updated)) return;
    const disc = updated.unit_price * (updated.discount_percent / 100) * updated.qty;
    updated.line_total = Math.max(0, updated.unit_price * updated.qty - disc);
    if (purchase && purchase > 0) {
      updated.margin_profit = ((price - purchase) / purchase) * 100;
    }
    setItems((prev) => prev.map((it, i) => (i === index ? updated : it)));
  };

  // Stok disimpan dalam satuan dasar; tampilkan dalam satuan baris (Strip / Box).
  const unitStock = (it: SalesInvoiceItemRow, v?: number) => {
    const m = stockLimit.unitOptions(it.product_id).find((o) => o.unit_id === it.unit_id)?.multiplier || 1;
    return Math.floor(((v || 0) / m) * 100 + 1e-6) / 100;
  };

  // Remove item row
  const handleRemoveItem = (index: number) => {
    setItems((prev) => prev.filter((_, i) => i !== index));
    if (selectedRowIndex === index) {
      setSelectedRowIndex(items.length > 1 ? Math.max(0, index - 1) : null);
    }
  };

  // Reset form (+ Tambah)
  const handleResetForm = () => {
    if (items.length > 0 && !confirm("Kosongkan form untuk membuat Penjualan baru?")) {
      return;
    }
    setInvoiceNo("Auto");
    setSalesStatus("Select...");
    setItems([]);
    setSelectedRowIndex(null);
    setNotes("");
    setDeliveryMethod(mode === "CASHIER" ? "DIAMBIL" : "DIKIRIM");
    setTaxPercent(0);
    setPpnType("Non");
    setNominalDiscount(0);
    setDiscountPercent(0);
    setNotaDiscountPercent(0);
    setApplyPeriodicDiscount(mode === "CASHIER");
    setRedeemPoints(0);
    setExtraFee(0);
    setExtraFeeCheckbox(false);
    setBayarTunai(0);
    setKasirPays([newKasirPay()]);
    setErrorMsg(null);
    setSuccessMsg(null);
  };

  // Check minimum stock
  const handleCheckMinimumStock = () => {
    const lowStockItems = items.filter(stockLimit.isOver);
    if (lowStockItems.length === 0) {
      alert("Semua stok item dalam tabel mencukupi untuk penjualan.");
    } else {
      alert(
        `Perhatian: Terdapat ${lowStockItems.length} item dengan jumlah penjualan melebihi stok yang bisa dijual:\n` +
          lowStockItems.map((it) => `- ${it.name} (Bisa dijual: ${it.stock}, Jumlah: ${it.qty})`).join("\n")
      );
    }
  };

  const validateMarginAndHpp = (): boolean => {
    const confirmBelowHpp = generalSettings?.confirm_price_below_hpp === "true";
    const minProfit = parseFloat(generalSettings?.min_profit_percent || "0");

    if (confirmBelowHpp) {
      const belowHpp = items.filter(
        (it) => it.purchase_price && it.purchase_price > 0 && it.unit_price < it.purchase_price
      );
      if (belowHpp.length > 0) {
        const itemNames = belowHpp
          .map((it) => `- ${it.name} (Jual: Rp ${it.unit_price.toLocaleString()}, HPP: Rp ${it.purchase_price?.toLocaleString()})`)
          .join("\n");
        if (
          !confirm(
            `⚠️ Peringatan:\nTerdapat item dengan harga jual di bawah Harga Pokok (HPP):\n${itemNames}\n\nApakah Anda yakin ingin melanjutkan penyimpanan transaksi Penjualan?`
          )
        ) {
          return false;
        }
      }
    }

    if (minProfit > 0) {
      const belowMargin = items.filter((it) => {
        if (!it.purchase_price || it.purchase_price <= 0) return false;
        const m = ((it.unit_price - it.purchase_price) / it.purchase_price) * 100;
        return Number(m.toFixed(1)) < minProfit;
      });
      if (belowMargin.length > 0) {
        const itemNames = belowMargin
          .map((it) => {
            const m = (((it.unit_price - (it.purchase_price || 0)) / (it.purchase_price || 1)) * 100).toFixed(1);
            return `- ${it.name} (Margin: ${m}%, Batas Min: ${minProfit}%)`;
          })
          .join("\n");
        if (
          !confirm(
            `⚠️ Peringatan:\nTerdapat item dengan margin keuntungan di bawah batas Minimum Profit (${minProfit}%):\n${itemNames}\n\nApakah Anda yakin ingin melanjutkan penyimpanan transaksi Penjualan?`
          )
        ) {
          return false;
        }
      }
    }
    return true;
  };

  // Save Mutation
  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!selectedCustomer?.id && mode !== "CASHIER") {
        throw new Error("Pilih Pelanggan terlebih dahulu.");
      }
      if (items.length === 0) {
        throw new Error("Tabel item penjualan masih kosong. Silakan klik [+ Item].");
      }
      if (rxNames.length > 0 && !resep.ready) {
        throw new Error(`Unggah resep dokter dulu. Wajib resep: ${rxNames.join(", ")}`);
      }

      const defaultUnit =
        units.find((u: any) => u.name === "Pcs / Buah" || u.code === "PCS") || units[0];

      // Parse date
      let parsedDate = new Date();
      if (invoiceDate && invoiceDate.includes("/")) {
        const parts = invoiceDate.split(" ");
        const dateParts = parts[0].split("/");
        if (dateParts.length === 3) {
          parsedDate = new Date(
            `${dateParts[2]}-${dateParts[1]}-${dateParts[0]}T${parts[1] || "12:00:00"}`
          );
        }
      }

      const totalPaidNow = (Number(dpAmount) || 0) + (Number(bayarTunai) || 0) + (Number(bayarDeposit) || 0);
      const paymentsPayload: any[] = [];
      if (mode === "CASHIER") {
        if (Math.abs(kasirPaysTotal(kasirPays) - totalAkhir) > 0.5) {
          throw new Error("Jumlah pembayaran kasir harus sama dengan total tagihan.");
        }
        const payErr = kasirPaysError(kasirPays);
        if (payErr) throw new Error(payErr);
        paymentsPayload.push(...kasirPaysPayload(kasirPays, accountsList));
      } else if (totalPaidNow > 0) {
        paymentsPayload.push({
          method: paymentMethod === "TRANSFER" ? "TRANSFER" : "CASH",
          amount: totalPaidNow,
          reference_no: spNumber || "",
        });
      }

      const payload = {
        warehouse_id: warehouseId,
        customer_id: selectedCustomer?.id || undefined,
        sales_rep_id: salesRepId || undefined,
        type: mode === "CASHIER" ? "POS" : (spNumber || selectedCustomer?.is_pharmacy_facility ? "BACKOFFICE" : "POS"),
        channel: mode === "CASHIER" ? "KASIR" : "FAKTUR", // FAKTUR: faktur back-office → alur picking (PBF)
        tax_percent: ppnType === "Non" ? 0 : taxPercent,
        tax_include: ppnType === "Include",
        discount: calculatedNominalDiscount,
        discount_percent: Number(discountPercent) || 0,
        nota_discount_percent: Number(notaDiscountPercent) || 0,
        apply_periodic_discount: Boolean(applyPeriodicDiscount && periodicDisc),
        redeem_points: effectiveRedeemPoints,
        shipping_fee: extraFeeCheckbox ? Number(extraFee) : 0,
        notes: notes,
        invoice_date: parsedDate,
        delivery_method: deliveryMethod,
        delivery_date: deliveryDate ? new Date(deliveryDate) : undefined,
        customer_sp_date: deliveryDate ? new Date(deliveryDate) : undefined,
        cash_account_id: mode === "CASHIER" ? undefined : cashAccountId || undefined, // kasir: akun per metode bayar
        customer_sp_number: spNumber,
        customer_sp_type: spType,
        pbf_origin_invoice_no: pbfOriginInvoiceNo,
        items: items.map((it) => {
          let resolvedUnitId = it.unit_id;
          if (!resolvedUnitId || resolvedUnitId.length < 20) {
            const foundU = units.find(
              (u: any) =>
                u.id === it.unit_id ||
                u.name?.toLowerCase() === it.unit_name?.toLowerCase() ||
                u.code?.toLowerCase() === it.unit_name?.toLowerCase()
            );
            resolvedUnitId = foundU ? foundU.id : defaultUnit?.id;
          }
          return {
            product_id: it.product_id,
            unit_id: resolvedUnitId,
            qty: it.qty,
            unit_price: it.unit_price,
            discount: (it.unit_price * (it.discount_percent / 100)) * it.qty,
            batch_number: it.batch_mode === "MANUAL" && it.batch_number ? it.batch_number : undefined,
            tebus_murah_id: it.tebus_murah_id || undefined,
            expired_date:
              it.batch_mode === "MANUAL" && it.expired_date
                ? new Date(it.expired_date).toISOString()
                : undefined,
          };
        }),
        payments: paymentsPayload,
      };

      if (showResep) await resep.upload();

      if (isEdit && invoiceId) {
        return await api.put(`/sales/${invoiceId}`, payload);
      }
      return await api.post("/sales", {
        ...payload,
        id: draftSaleId,
      });
    },
    onSuccess: async (res) => {
      formDraft.clear();
      queryClient.invalidateQueries({ queryKey: ["sales-invoices"] });
      queryClient.invalidateQueries({ queryKey: ["cashier-sales"] });
      queryClient.invalidateQueries({ queryKey: ["inventory-balances"] });
      setIsBayarModalOpen(false);
      setIsSaveConfirmModalOpen(false);
      const saved = res.data?.data || {};
      const viaPicker = !!saved.fulfillment_status;
      alert(
        isEdit
          ? (mode === "CASHIER" ? "Transaksi Kasir berhasil diperbarui!" : "Faktur Penjualan berhasil diperbarui!")
          : (mode === "CASHIER" ? "Transaksi Kasir berhasil disimpan! Kas kecil & stok otomatis terupdate."
            : viaPicker ? "Faktur Penjualan disimpan. SO dibuat otomatis dan nota dikirim ke antrian Picker (stok & jurnal dibukukan setelah lulus cek)."
            : "Faktur Penjualan baru berhasil disimpan dan stok berkurang!")
      );
      afterSaveContinue(res);
    },
    onError: (err: any) => {
      setErrorMsg(err.response?.data?.message || err.message || "Gagal menyimpan penjualan");
      alert("Gagal menyimpan Penjualan: " + (err.response?.data?.message || err.message));
    },
  });

  function afterSaveContinue(res: any) {
      if (mode === "CASHIER" && isThermalPrintAfterSave) {
        const idToPrint = res.data?.data?.id || invoiceId || draftSaleId;
        if (idToPrint) {
          setTargetPrintSaleId(idToPrint);
          setIsThermalPrintOpen(true);
          return;
        }
      }
      if (isPrintAfterSave) {
        const idToPrint = res.data?.data?.id || invoiceId || draftSaleId;
        if (idToPrint) {
          setTargetPrintSaleId(idToPrint);
          setIsPrintModalOpen(true);
          return;
        }
      }
      router.push(mode === "CASHIER" ? "/sales/cashier" : "/sales/invoices");
  }

  const selectedItem = selectedRowIndex !== null ? items[selectedRowIndex] : null;

  // Nominal yang tampil di modal bayar: kasir = jumlah semua metode
  const bayarTampil = mode === "CASHIER" ? kasirPaysTotal(kasirPays) : Number(bayarTunai) || 0;

  const submitKasir = (printStruk: boolean) => {
    setIsThermalPrintAfterSave(printStruk);
    if (Math.abs(bayarTampil - totalAkhir) > 0.5) {
      setKasirMismatchOpen(true);
      return;
    }
    const payErr = kasirPaysError(kasirPays);
    if (payErr) {
      alert(payErr);
      return;
    }
    saveMutation.mutate();
  };

  // Draft otomatis (jaringan putus / PC mati / logout otomatis)
  const dims = useDimensions(items);
  const formData = { invoiceDate, selectedCustomer, warehouseId, salesRepId, ppnType, spType, spNumber, pbfOriginInvoiceNo, items, deliveryDate, notes, deliveryMethod, taxPercent, taxCheckbox, nominalDiscount, discountPercent, applyPeriodicDiscount, redeemPoints, notaDiscountPercent, extraFee, extraFeeCheckbox, paymentMethod, kasirPays, cashAccountId, dpAmount, bayarTunai, bayarDeposit, bayarKredit };
  const formDraft = useFormDraft({
    key: `${mode === "CASHIER" ? "kasir" : "si"}:${isEdit && invoiceId ? invoiceId : "new"}`,
    label: "Penjualan",
    data: formData,
    apply: (d: any) => {
      if ("invoiceDate" in d) setInvoiceDate(d.invoiceDate as any);
      if ("selectedCustomer" in d) setSelectedCustomer(d.selectedCustomer as any);
      if ("warehouseId" in d) setWarehouseId(d.warehouseId as any);
      if ("salesRepId" in d) setSalesRepId(d.salesRepId as any);
      if ("ppnType" in d) setPpnType(d.ppnType as any);
      if ("spType" in d) setSpType(d.spType as any);
      if ("spNumber" in d) setSpNumber(d.spNumber as any);
      if ("pbfOriginInvoiceNo" in d) setPbfOriginInvoiceNo(d.pbfOriginInvoiceNo as any);
      if ("items" in d) setItems(d.items as any);
      if ("deliveryDate" in d) setDeliveryDate(d.deliveryDate as any);
      if ("notes" in d) setNotes(d.notes as any);
      if ("deliveryMethod" in d) setDeliveryMethod(d.deliveryMethod as any);
      if ("taxPercent" in d) setTaxPercent(d.taxPercent as any);
      if ("taxCheckbox" in d) setTaxCheckbox(d.taxCheckbox as any);
      if ("nominalDiscount" in d) setNominalDiscount(d.nominalDiscount as any);
      if ("discountPercent" in d) setDiscountPercent(d.discountPercent as any);
      if ("applyPeriodicDiscount" in d) setApplyPeriodicDiscount(d.applyPeriodicDiscount as any);
      if ("redeemPoints" in d) setRedeemPoints(d.redeemPoints as any);
      if ("notaDiscountPercent" in d) setNotaDiscountPercent(d.notaDiscountPercent as any);
      if ("extraFee" in d) setExtraFee(d.extraFee as any);
      if ("extraFeeCheckbox" in d) setExtraFeeCheckbox(d.extraFeeCheckbox as any);
      if ("paymentMethod" in d) setPaymentMethod(d.paymentMethod as any);
      if ("kasirPays" in d) setKasirPays(d.kasirPays as any);
      if ("cashAccountId" in d) setCashAccountId(d.cashAccountId as any);
      if ("dpAmount" in d) setDpAmount(d.dpAmount as any);
      if ("bayarTunai" in d) setBayarTunai(d.bayarTunai as any);
      if ("bayarDeposit" in d) setBayarDeposit(d.bayarDeposit as any);
      if ("bayarKredit" in d) setBayarKredit(d.bayarKredit as any);
    },
    ready: !isEdit || items.length > 0,
    hasContent: items.length > 0,
  });

  const unchanged = useUnchanged(formData, isEdit && items.length > 0 && `${invoiceId}:${saveMutation.isSuccess ? saveMutation.submittedAt : 0}`);

  if (isEdit && isCancelledDoc(existingSale)) {
    return (
      <div className="bg-white border border-slate-200 rounded-lg p-6 h-full flex flex-col items-center justify-center gap-3 text-center text-sm">
        <div className="text-base font-bold text-rose-700">🔒 {existingSale.invoice_no} — Dibatalkan</div>
        <p className="text-slate-600">{mode === "CASHIER" ? "Transaksi sudah dibatalkan dan terkunci." : SALE_CANCELLED_TEXT}</p>
        <div className="flex gap-2">
          <button type="button" onClick={() => router.push(mode === "CASHIER" ? "/sales/cashier" : "/sales/invoices")} className="h-8 px-3 rounded border border-slate-300 text-slate-700 hover:bg-slate-50 font-semibold text-xs">
            Kembali ke daftar
          </button>
          {mode !== "CASHIER" && existingSale.sales_order_id && (
            <button type="button" onClick={() => router.push(`/sales/orders/${existingSale.sales_order_id}/edit`)} className="h-8 px-3 rounded bg-blue-600 hover:bg-blue-700 text-white font-semibold text-xs">
              Buka Pesanan Penjualan
            </button>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="bg-white border border-slate-200 rounded-lg p-1.5 sm:p-2 flex flex-col h-full min-h-0 text-xs select-none gap-1 overflow-y-auto md:overflow-hidden">
      {formDraft.banner}
      {/* 1. Header: [< Penjualan Baru] + User Profile matching Screenshot */}
      <div className="flex flex-wrap items-center justify-between border-b border-slate-200 pb-1 gap-1 shrink-0">
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={goBack}
            className="p-1 hover:bg-slate-100 rounded text-slate-700 transition"
            title={mode === "CASHIER" ? "Kembali ke Daftar Kasir" : "Kembali ke Daftar Penjualan"}
          >
            <ChevronLeft className="w-4 h-4" />
          </button>
          <h1 className="text-xs sm:text-sm font-bold text-slate-800 tracking-tight">
            {mode === "CASHIER"
              ? isEdit
                ? `Ubah Transaksi Kasir : ${invoiceNo}`
                : "Penjualan Kasir (Retail OTC)"
              : isEdit
              ? `Ubah Penjualan : ${invoiceNo}`
              : "Penjualan Baru"}
          </h1>
          {mode === "CASHIER" && (
            <span className="text-[10px] px-2 py-0.5 rounded font-bold bg-amber-100 text-amber-900 border border-amber-300">
              KASIR RETAIL OTC
            </span>
          )}
        </div>

      </div>

      {/* Locked Status Banner */}
      {isEdit && isInvoiceLocked && (
        <div className="shrink-0 px-3 py-1.5 rounded-lg border bg-emerald-50 border-emerald-300 text-emerald-900 flex items-center justify-between text-xs">
          <div className="flex items-center gap-2">
            <span className="w-2.5 h-2.5 rounded-full bg-emerald-500 animate-pulse"></span>
            <span className="font-bold">
              🟢 STATUS: FAKTUR PENJUALAN SELESAI / DIPOSTING (Transaksi Terkunci - Hanya Dapat Dilihat)
            </span>
          </div>
          <span className="text-[11px] bg-emerald-200/70 text-emerald-900 px-2 py-0.5 rounded font-mono font-bold">
            READ-ONLY
          </span>
        </div>
      )}

      {/* 2. Top Form Section (3 Rows matching Screenshot) */}
      <div className="bg-slate-50/70 border border-slate-300 rounded p-1 sm:p-1.5 space-y-1 shadow-2xs shrink-0">
        {/* ROW 1: No Transaksi | Tanggal | Pelanggan | Status Penjualan */}
        <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-12 gap-1.5 items-end">
          {/* No Transaksi */}
          <div className="md:col-span-2">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              No Transaksi :
            </label>
            <input
              type="text"
              readOnly
              value={invoiceNo}
              className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-[11px] text-slate-700 bg-slate-100 focus:outline-none"
            />
          </div>

          {/* Tanggal */}
          <div className="md:col-span-3">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Tanggal :
            </label>
            <input
              type="text"
              value={invoiceDate}
              onChange={(e) => setInvoiceDate(e.target.value)}
              className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-[11px] text-slate-800 bg-white focus:outline-none focus:border-sky-500"
            />
          </div>

          {/* Pelanggan with 🔍 button */}
          <div className="md:col-span-4">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Pelanggan :
            </label>
            <div className="flex items-center gap-1">
              <input
                type="text"
                readOnly
                value={selectedCustomer ? `${selectedCustomer.code || "CUST"} - ${selectedCustomer.name}` : ""}
                placeholder={mode === "CASHIER" ? "KASIR" : "Select..."}
                onClick={() => setIsCustomerModalOpen(true)}
                className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-[11px] text-slate-800 bg-white cursor-pointer focus:outline-none focus:border-sky-500 truncate"
              />
              {selectedCustomer && (
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    setSelectedCustomer(null);
                  }}
                  className="w-6 h-6 flex items-center justify-center border border-slate-300 rounded bg-rose-50 hover:bg-rose-100 text-rose-600 transition shrink-0"
                  title="Kosongkan Pelanggan (Pelanggan Umum)"
                >
                  <X className="w-3 h-3" />
                </button>
              )}
              <button
                type="button"
                disabled={isInvoiceLocked}
                onClick={() => !isInvoiceLocked && setIsCustomerModalOpen(true)}
                className="w-6 h-6 flex items-center justify-center border border-slate-300 rounded bg-slate-100 hover:bg-slate-200 text-slate-700 transition shrink-0 disabled:opacity-40 disabled:cursor-not-allowed"
                title={isInvoiceLocked ? "Transaksi terkunci" : "Cari Pelanggan (🔍)"}
              >
                <Search className="w-3 h-3" />
              </button>
            </div>
            <CustomerLicenseNotice customer={selectedCustomer} />
          </div>

          {/* Status Penjualan */}
          <div className="md:col-span-3">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Status Penjualan :
            </label>
            <select
              value={salesStatus}
              onChange={(e) => setSalesStatus(e.target.value)}
              className="w-full h-6 px-1.5 py-0 border border-slate-300 rounded text-[11px] text-slate-800 bg-white focus:outline-none focus:border-sky-500"
            >
              <option value="Select...">Select...</option>
              <option value="LUNAS">LUNAS</option>
              <option value="BELUM LUNAS">BELUM LUNAS</option>
              <option value="DRAFT">DRAFT</option>
              <option value="BATAL">BATAL</option>
            </select>
          </div>
        </div>

        {/* ROW 2: Keluar Dari | Salesman | PPN | Jenis SP Farmasi | Metode Penyerahan */}
        <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-12 gap-1.5 items-end">
          {/* Keluar Dari (Gudang) */}
          <div className={mode === "CASHIER" ? "md:col-span-4" : "md:col-span-3"}>
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Keluar Dari :
            </label>
            <select
              value={warehouseId}
              onChange={(e) => setWarehouseId(e.target.value)}
              className="w-full h-6 px-1.5 py-0 border border-slate-300 rounded text-[11px] text-slate-800 bg-white focus:outline-none focus:border-sky-500 cursor-pointer"
            >
              {warehouses.map((w: any) => (
                <option key={w.id} value={w.id}>
                  {w.name.toUpperCase()} [{w.code}]
                </option>
              ))}
            </select>
          </div>

          {/* Salesman (Kode Sales) */}
          <div className={mode === "CASHIER" ? "md:col-span-3" : "md:col-span-2"}>
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Salesman (Kode Sales) :
            </label>
            <select
              value={salesRepId}
              onChange={(e) => setSalesRepId(e.target.value)}
              className="w-full h-6 px-1.5 py-0 border border-slate-300 rounded text-[11px] text-slate-800 bg-white focus:outline-none focus:border-sky-500 cursor-pointer font-medium"
            >
              <option value="">-- Tanpa Sales --</option>
              {salesReps.filter((sr: any) => sr.id === salesRepId || (sr.is_active !== false && !sr.user_inactive)).map((sr: any) => (
                <option key={sr.id} value={sr.id}>
                  {sr.code ? `[${sr.code}] ` : ""}{sr.name}
                </option>
              ))}
            </select>
          </div>

          {/* PPN */}
          <div className="md:col-span-2">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              PPN :
            </label>
            <select
              value={ppnType}
              onChange={(e) => {
                const val = e.target.value as any;
                setPpnType(val);
                if (val === "Non") {
                  setTaxPercent(0);
                  setTaxCheckbox(false);
                } else {
                  if (taxPercent === 0) setTaxPercent(11);
                  setTaxCheckbox(true);
                }
              }}
              className="w-full h-6 px-1.5 py-0 border border-slate-300 rounded text-[11px] text-slate-800 bg-white focus:outline-none focus:border-sky-500 cursor-pointer"
            >
              <option value="Non">Non</option>
              <option value="Include">Include</option>
              <option value="Exclude">Exclude</option>
            </select>
          </div>

          {/* Jenis SP Farmasi (BPOM) */}
          {mode !== "CASHIER" && (
            <div className="md:col-span-2">
              <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
                Jenis SP (BPOM) :
              </label>
              <select
                value={spType}
                onChange={(e) => {
                  const nextType = e.target.value;
                  if (nextType !== spType) {
                    setSpType(nextType);
                    if (items.length > 0) {
                      setItems([]);
                      setSelectedRowIndex(null);
                    }
                  }
                }}
                className="w-full h-6 px-1.5 py-0 border border-emerald-300 rounded text-[11px] font-semibold text-emerald-800 bg-emerald-50/40 focus:outline-none focus:border-emerald-500 cursor-pointer"
              >
                {spTypeOptions(spTypeList, "sales", spType).map((t) => (
                <option key={t.code} value={t.code}>
                  {t.name}
                </option>
              ))}
              </select>
            </div>
          )}

          {/* Metode Penyerahan */}
          <div className="md:col-span-3">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Metode Penyerahan :
            </label>
            <select
              value={deliveryMethod}
              onChange={(e) => setDeliveryMethod(e.target.value as "DIKIRIM" | "DIAMBIL")}
              className="w-full h-6 px-1.5 py-0 border border-sky-300 rounded text-[11px] font-semibold text-sky-900 bg-sky-50/50 focus:outline-none focus:border-sky-500 cursor-pointer"
            >
              <option value="DIKIRIM">Melalui Pengiriman</option>
              <option value="DIAMBIL">Diambil Pelanggan Langsung</option>
            </select>
          </div>
        </div>

        {showResep && <ResepPanel resep={resep} names={rxNames} />}

        {/* Cashier mode info banner */}
        {mode === "CASHIER" && (
          <div className="bg-emerald-50/90 border border-emerald-200 rounded px-3 py-1.5 flex flex-wrap items-center justify-between text-[11px] text-emerald-950 gap-2">
            <span className="font-semibold flex items-center gap-1.5">
              <span className="w-2 h-2 rounded-full bg-emerald-500 animate-pulse shrink-0" />
              <span>
                {isApotek
                  ? "Mode Kasir Apotek: Pasien & Pelanggan Umum. Obat bertanda Wajib Resep harus unggah resep, obat lain opsional; narkotika & psikotropika lewat menu Resep Dokter."
                  : "Mode Kasir Retail OTC Aktif: Pasien & Pelanggan Umum. Obat Keras & Wajib Resep otomatis disaring."}
              </span>
            </span>
            <span className="text-[10.5px] text-emerald-800 font-bold bg-white px-2.5 py-0.5 rounded border border-emerald-300 shadow-2xs font-mono">
              Kas Masuk: 1-1110 (KAS KECIL)
            </span>
          </div>
        )}
      </div>

      {/* 3. Middle Area: Table (Left) + Detail Item Terpilih (Right) */}
      <div className="flex-1 min-h-[220px] flex flex-col md:flex-row gap-1 border border-slate-300 rounded overflow-hidden shadow-2xs">
        {/* Table Container (Left) */}
        <div className="flex-1 overflow-auto bg-white">
          <table className="w-full text-left border-collapse text-[11px] whitespace-nowrap">
            <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 shadow-2xs h-6">
              <tr>
                <th className="py-0.5 px-2 border-r border-slate-200 text-center w-8">No</th>
                <ItemSortHeader label="Kode" sortKey="code" sort={itemSort} onToggle={toggleItemSort} className="py-0.5 px-2.5 border-r border-slate-200 w-24" />
                <ItemSortHeader label="Nama" sortKey="name" sort={itemSort} onToggle={toggleItemSort} className="py-0.5 px-2.5 border-r border-slate-200" />
                <th className="py-0.5 px-2 border-r border-slate-200 w-24">Merek</th>
                <th className="py-0.5 px-2 border-r border-slate-200 text-right w-16">Jumlah</th>
                <th className="py-0.5 px-2 border-r border-slate-200 text-right w-16">Jml Teri...</th>
                <th className="py-0.5 px-2 border-r border-slate-200 text-center w-16">Satuan</th>
                <th className="py-0.5 px-2 border-r border-slate-200 text-center w-36">Batch &amp; ED</th>
                <th className="py-0.5 px-2.5 border-r border-slate-200 text-right w-32 min-w-[120px]">Harga</th>
                <th className="py-0.5 px-2 border-r border-slate-200 text-center w-12">Pot %</th>
                <th className="py-0.5 px-2 border-r border-slate-200 text-center w-16" title="Margin keuntungan dihitung dari harga pokok (HPP)">Margin %</th>
                <th className="py-0.5 px-2.5 text-right w-28">Total</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {items.length === 0 && (isInvoiceLocked || isGudang) ? (
                <tr>
                  <td colSpan={12} className="py-16 text-center text-slate-400 font-medium">
                    No data
                  </td>
                </tr>
              ) : (
                itemOrder.map((idx) => {
                  const row = items[idx];
                  const isSelected = selectedRowIndex === idx;
                  const purchasePrice = row.purchase_price || 0;
                  const minProfit = parseFloat(generalSettings?.min_profit_percent || "0");
                  const configuredMargin = (row.markup_percent !== undefined && row.markup_percent > 0)
                    ? row.markup_percent
                    : minProfit;
                  const isCustomPrice = row.selling_price !== undefined && Math.abs(row.unit_price - row.selling_price) >= 1;
                  const marginPct = isCustomPrice && purchasePrice > 0
                    ? ((row.unit_price - purchasePrice) / purchasePrice) * 100
                    : (configuredMargin > 0 ? configuredMargin : (purchasePrice > 0 ? ((row.unit_price - purchasePrice) / purchasePrice) * 100 : 0));
                  const isBelowCost = purchasePrice > 0 && row.unit_price < purchasePrice;
                  const isBelowMinProfit = purchasePrice > 0 && minProfit > 0 && marginPct < minProfit;

                  return (
                    <tr
                      key={`${row.product_id}-${row.batch_number || "FEFO"}-${idx}`}
                      onClick={() => setSelectedRowIndex(idx)}
                      onDoubleClick={() => handleOpenEditRow(idx)}
                      className={`h-6 cursor-pointer transition-colors ${
                        isSelected
                          ? "bg-sky-50 text-sky-950 font-medium"
                          : "hover:bg-slate-50/80 text-slate-800"
                      }`}
                    >
                      <td className="py-0.5 px-2 text-center text-slate-400 border-r border-slate-100">
                        {idx + 1}
                      </td>
                      <td className="py-0.5 px-2.5 font-mono border-r border-slate-100">
                        {row.code}
                      </td>
                      <td className="py-0.5 px-2.5 font-medium border-r border-slate-100">
                        {row.name}
                      </td>
                      <td className="py-0.5 px-2 text-slate-600 border-r border-slate-100 truncate max-w-[100px]">
                        {row.brand_name || "-"}
                      </td>
                      {/* Editable Jumlah */}
                      <td className="py-0 px-1 border-r border-slate-100 text-right">
                        <input
                          type="number"
                          min={1}
                          data-row-qty={idx}
                          value={row.qty}
                          onClick={(e) => e.stopPropagation()}
                          onChange={(e) =>
                            handleUpdateItem(idx, "qty", Math.max(1, parseFloat(e.target.value) || 1))
                          }
                          onKeyDown={(e) => {
                            if (e.key === "Enter") {
                              e.preventDefault();
                              focusRowUnitOrNext(idx);
                            }
                          }}
                          className={`w-14 h-5 px-1 border rounded text-right text-[11px] focus:outline-none ${
                            stockLimit.isOver(row, idx)
                              ? "border-rose-500 bg-rose-50 text-rose-700 font-bold"
                              : "border-slate-300 bg-white focus:border-sky-500"
                          }`}
                        />
                      </td>
                      {/* Jml Terkirim */}
                      <td className="py-0.5 px-2 border-r border-slate-100 text-right text-slate-500">
                        {row.delivered_qty || row.qty}
                      </td>
                      {/* Satuan */}
                      <td className="py-0.5 px-1 border-r border-slate-100 text-center font-medium">
                        {mode !== "CASHIER" && !row.tebus_murah_id && stockLimit.unitOptions(row.product_id).length > 1 ? (
                          <select
                            value={row.unit_id}
                            data-row-unit={idx}
                            onChange={(e) => handleChangeUnit(idx, e.target.value)}
                            onKeyDown={(e) => {
                              if (e.key === "Enter") {
                                e.preventDefault();
                                focusInlineItemSearch();
                              }
                            }}
                            title="Pilih satuan jual. Stok, harga, dan rak yang dikurangi mengikuti satuan ini."
                            className="h-5 max-w-[110px] px-0.5 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-sky-500"
                          >
                            {stockLimit.unitOptions(row.product_id).map((o) => (
                              <option key={o.unit_id} value={o.unit_id}>
                                {o.multiplier > 1 ? `${o.name} (${o.multiplier})` : o.name}
                              </option>
                            ))}
                          </select>
                        ) : (
                          row.unit_name
                        )}
                      </td>
                      {/* Batch & ED Selector (Auto FEFO / Pilih ED) */}
                      <td className="py-0.5 px-1.5 border-r border-slate-100 text-center">
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            setBatchModalRowIndex(idx);
                          }}
                          className={`px-2 py-0.5 rounded text-[10px] font-bold border transition cursor-pointer inline-flex items-center gap-1 ${
                            row.batch_mode === "MANUAL" && row.batch_number
                              ? "bg-sky-50 hover:bg-sky-100 text-sky-900 border-sky-300"
                              : "bg-emerald-50/70 hover:bg-emerald-100 text-emerald-800 border-emerald-200"
                          }`}
                          title="Klik untuk memilih Auto FEFO atau Batch / Expired Date tertentu"
                        >
                          {row.batch_mode === "MANUAL" && row.batch_number ? (
                            <span className="font-mono">
                              {row.batch_number}
                              {row.expired_date ? ` (${formatDateOnly(row.expired_date)})` : ""}
                            </span>
                          ) : (
                            <span>Auto FEFO ▾</span>
                          )}
                        </button>
                      </td>
                      {/* Disabled Harga with Rupiah formatting */}
                      <td className="py-0 px-1 border-r border-slate-100 text-right w-32 min-w-[120px]">
                        <input
                          type="text"
                          disabled
                          readOnly
                          value={Number(row.unit_price || 0).toLocaleString("id-ID")}
                          onClick={(e) => e.stopPropagation()}
                          className="w-full h-5 px-1.5 border border-slate-200 rounded text-right text-[11px] font-mono font-semibold bg-slate-100 text-slate-700 cursor-not-allowed select-none"
                          title="Harga satuan diatur melalui pencarian obat atau ubah detail item [✏]"
                        />
                      </td>
                      {/* Editable Pot % */}
                      <td className="py-0 px-1 border-r border-slate-100 text-center">
                        <input
                          type="number"
                          value={row.discount_percent}
                          onClick={(e) => e.stopPropagation()}
                          onChange={(e) =>
                            handleUpdateItem(
                              idx,
                              "discount_percent",
                              Math.max(0, Math.min(100, parseFloat(e.target.value) || 0))
                            )
                          }
                          className="w-10 h-5 px-0.5 border border-slate-300 rounded text-center text-[11px] bg-white focus:outline-none focus:border-sky-500"
                        />
                      </td>
                      {/* Margin % Column */}
                      <td className="py-0.5 px-2 border-r border-slate-100 text-center text-[10px]">
                        {purchasePrice > 0 || marginPct > 0 ? (
                          <span
                            className={`px-1 py-0.2 rounded font-bold ${
                              isBelowCost
                                ? "bg-rose-100 text-rose-800"
                                : isBelowMinProfit
                                ? "bg-amber-100 text-amber-800"
                                : "bg-emerald-100 text-emerald-800"
                            }`}
                            title={`HPP: Rp ${purchasePrice.toLocaleString()}`}
                          >
                            {marginPct % 1 === 0 ? marginPct.toFixed(0) : marginPct.toFixed(1)}%
                          </span>
                        ) : (
                          <span className="text-slate-400">-</span>
                        )}
                      </td>
                      {/* Total */}
                      <td className="py-0.5 px-2.5 text-right font-bold text-slate-800">
                        {formatCurrency(row.line_total)}
                      </td>
                    </tr>
                  );
                })
              )}
              <InlineItemSearchRow
                rowNumber={items.length + 1}
                leadingCells={0}
                trailingCells={9}
                disabled={isInvoiceLocked || isGudang}
                onOpenModal={(kw) => {
                  setItemModalKeyword(kw);
                  setIsItemModalOpen(true);
                }}
              />
            </tbody>
          </table>
        </div>

        {/* Right Side Panel: Detail Item Terpilih matching Screenshot */}
        <div className="w-full md:w-60 bg-white border-t md:border-t-0 md:border-l border-slate-200 p-2 flex flex-col justify-between shrink-0 text-[11px] min-h-0 max-h-[40vh] md:max-h-none overflow-y-auto">
          <div>
            <div className="font-bold text-slate-800 border-b border-slate-200 pb-1 mb-2">
              Detail Item Terpilih
            </div>
            {selectedItem ? (
              <div className="space-y-1.5 text-slate-700">
                <SelectedItemImage productId={selectedItem.product_id} alt={selectedItem.name} />
                <div>
                  <span className="text-[10px] text-slate-400 block">Kode &amp; Nama:</span>
                  <div className="font-bold text-slate-900 leading-tight">
                    {selectedItem.code}
                  </div>
                  <div className="text-[10.5px] leading-tight text-slate-800 font-medium">
                    {selectedItem.name}
                  </div>
                </div>
                <div>
                  <span className="text-[10px] text-slate-400 block">Merek / Principal:</span>
                  <div className="font-semibold text-slate-800">{selectedItem.brand_name || "-"}</div>
                </div>
                <div className="grid grid-cols-2 gap-1 py-1 border-y border-slate-100">
                  <div>
                    <span className="text-[10px] text-slate-400 block">Bisa Dijual:</span>
                    <span className="font-bold text-emerald-600">{unitStock(selectedItem, selectedItem.stock)}</span> {selectedItem.unit_name}
                    {(selectedItem.held_stock || 0) > 0 && (
                      <span className="text-[10px] text-amber-700 block">Stok {unitStock(selectedItem, selectedItem.total_stock)} · ditahan {unitStock(selectedItem, selectedItem.held_stock)}</span>
                    )}
                  </div>
                  <div>
                    <span className="text-[10px] text-slate-400 block">Lokasi Rak:</span>
                    <span className="font-semibold text-slate-800">{selectedItem.rack || "-"}</span>
                  </div>
                </div>
                <div>
                  <span className="text-[10px] text-slate-400 block">Golongan Obat:</span>
                  <span className="text-[9.5px] font-bold px-1.5 py-0.5 bg-slate-100 text-slate-700 rounded">
                    {selectedItem.drug_classification || "Obat Bebas"}
                  </span>
                </div>
                <div className="pt-1">
                  <span className="text-[10px] text-slate-400 block">Harga Jual:</span>
                  <div className="font-bold text-emerald-700 text-xs">
                    {formatCurrency(selectedItem.unit_price)}
                  </div>
                </div>
                <ItemDiscountBreakdown
                  qty={Number(selectedItem.qty) || 0}
                  unitPrice={Number(selectedItem.unit_price) || 0}
                  discountPercent={Number(selectedItem.discount_percent) || 0}
                  lineTotal={Number(selectedItem.line_total) || 0}
                  subtotal={subTotal}
                  notaDiscount={calculatedNominalDiscount}
                  notaPotPercent={Number(discountPercent) || 0}
                  notaDiscountPercent={Number(notaDiscountPercent) || 0}
                  unitName={selectedItem.unit_name}
                />
              </div>
            ) : (
              <div className="text-slate-400 italic text-[10.5px] leading-relaxed pt-2">
                Pilih atau klik baris item dalam tabel untuk melihat detail informasi.
              </div>
            )}
          </div>

        </div>
      </div>

      {/* 4. Action Bar under Table matching Screenshot (Pencil, Trash, Info, Harga Jual, Cek Stok Minimum) */}
      <div className="flex items-center gap-1.5 shrink-0 py-0.5 flex-wrap">

        {mode === "CASHIER" && (
          <div className="flex items-center gap-1.5 bg-emerald-50 border border-emerald-300 rounded px-2 h-6 shadow-2xs">
            <Barcode className="w-3.5 h-3.5 text-emerald-700 shrink-0" />
            <input
              type="text"
              placeholder="Scan Barcode [Enter]..."
              value={barcodeInput}
              onChange={(e) => setBarcodeInput(e.target.value)}
              onKeyDown={handleBarcodeScan}
              className="w-44 h-full text-[11px] bg-transparent focus:outline-none font-mono text-slate-800 placeholder:text-slate-400"
            />
          </div>
        )}
        {barcodeError && (
          <span className="text-[10.5px] font-semibold text-rose-700 bg-rose-50 px-2 py-0.5 rounded border border-rose-200 animate-in fade-in">
            {barcodeError}
          </span>
        )}

        <button
          type="button"
          disabled={selectedRowIndex === null || isInvoiceLocked || isGudang}
          onClick={() => handleOpenEditRow()}
          className="h-6 w-6 border border-slate-300 rounded hover:bg-slate-100 flex items-center justify-center text-slate-600 disabled:opacity-40 transition cursor-pointer disabled:cursor-not-allowed"
          title={isInvoiceLocked ? "Transaksi terkunci" : "Ubah Item"}
        >
          <Pencil className="w-3 h-3" />
        </button>

        {isFf ? (
        <button
          type="button"
          disabled={selectedRowIndex === null || !ffCancelable || isGudang}
          onClick={() => {
            const sid = selectedRowIndex !== null ? items[selectedRowIndex]?.sale_item_id : undefined;
            setCancelPre(sid ? [sid] : []);
          }}
          className="h-6 px-2 border border-rose-300 rounded bg-rose-50 hover:bg-rose-100 text-rose-700 font-semibold text-[11px] inline-flex items-center gap-1 disabled:opacity-40 transition disabled:cursor-not-allowed"
          title={ffCancelable ? "Batalkan item terpilih (HP gudang & checker diberi tahu)" : "Invoice sudah dikirim/selesai — gunakan Retur"}
        >
          <Ban className="w-3 h-3" />
          <span>Batal Item</span>
        </button>
        ) : (
        <button
          type="button"
          disabled={selectedRowIndex === null || isInvoiceLocked || isGudang}
          onClick={() => {
            if (selectedRowIndex !== null && !isInvoiceLocked && !isGudang) handleRemoveItem(selectedRowIndex);
          }}
          className="h-6 w-6 border border-slate-300 rounded hover:bg-rose-50 hover:border-rose-300 hover:text-rose-600 flex items-center justify-center text-slate-600 disabled:opacity-40 transition disabled:cursor-not-allowed"
          title={isInvoiceLocked ? "Transaksi terkunci" : "Hapus Item"}
        >
          <Trash2 className="w-3 h-3" />
        </button>
        )}

        <button
          type="button"
          disabled={selectedRowIndex === null}
          onClick={() => {
            if (selectedRowIndex !== null) setIsInfoRowModalOpen(true);
          }}
          className="h-6 w-6 border border-slate-300 rounded hover:bg-slate-100 flex items-center justify-center text-slate-600 disabled:opacity-40 transition"
          title="Informasi Detail Item"
        >
          <Info className="w-3 h-3" />
        </button>

        <button
          type="button"
          disabled={selectedRowIndex === null}
          onClick={() => {
            if (selectedRowIndex !== null) setIsHargaJualModalOpen(true);
          }}
          className="h-6 px-2.5 border border-slate-300 rounded hover:bg-slate-100 text-slate-700 font-semibold text-[11px] disabled:opacity-40 transition"
        >
          Harga Jual
        </button>

        <button
          type="button"
          onClick={handleCheckMinimumStock}
          className="h-6 px-2.5 border border-slate-300 rounded hover:bg-slate-100 text-slate-700 font-semibold text-[11px] transition"
        >
          Cek Stok Minimum
        </button>
      </div>

      {/* 5. Bottom Form Section matching Screenshot (2 Rows) */}
      <div className="bg-slate-50/70 border border-slate-300 rounded p-1 sm:p-1.5 space-y-1 shadow-2xs shrink-0 text-[11px]">
        <div className="text-[11px] text-slate-600">Total berat: <FormWeight rows={items} saved={existingSale?.items} className="font-semibold text-slate-800" /> · <VolumeText dims={dims} /></div>
        {/* ROW 1: Tanggal Kirim | Item | Terima/Terkirim | Sub Total | Pjk % | Nom Pajak */}
        <div className="grid grid-cols-2 sm:grid-cols-4 md:grid-cols-12 gap-1.5 items-end">
          {/* Tanggal Kirim */}
          <div className="col-span-2 md:col-span-3">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Tanggal Kirim :
            </label>
            <div className="relative">
              <input
                type="date"
                value={deliveryDate}
                onChange={(e) => setDeliveryDate(e.target.value)}
                className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-[11px] text-slate-800 bg-white focus:outline-none focus:border-sky-500"
              />
            </div>
          </div>

          {/* Item count */}
          <div className="col-span-1 md:col-span-1">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Item :
            </label>
            <input
              type="text"
              readOnly
              value={itemCount.toFixed(2)}
              className="w-full h-6 px-1.5 py-0 border border-slate-300 rounded text-[11px] text-right font-mono text-slate-700 bg-slate-100 focus:outline-none"
            />
          </div>

          {/* Terkirim / Terima */}
          <div className="col-span-1 md:col-span-1">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none truncate">
              Terkirim :
            </label>
            <input
              type="text"
              readOnly
              value={totalDeliveredQty.toFixed(2)}
              className="w-full h-6 px-1.5 py-0 border border-slate-300 rounded text-[11px] text-right font-mono text-slate-700 bg-slate-100 focus:outline-none"
            />
          </div>

          {/* Sub Total */}
          <div className="col-span-2 md:col-span-3">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Sub Total :
            </label>
            <input
              type="text"
              readOnly
              value={formatCurrency(subTotal).replace("Rp", "").trim()}
              className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-[11px] text-right font-bold text-slate-800 bg-slate-100 focus:outline-none"
            />
          </div>

          {/* Pjk % */}
          <div className="col-span-1 md:col-span-2">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Pjk % :
            </label>
            <select
              value={String(taxPercent)}
              onChange={(e) => {
                const val = parseFloat(e.target.value) || 0;
                setTaxPercent(val);
                setPpnType(val > 0 ? (ppnType === "Include" ? "Include" : "Exclude") : "Non");
                setTaxCheckbox(val > 0);
              }}
              className="w-full h-6 px-1 py-0 border border-slate-300 rounded text-[11px] text-slate-800 bg-white focus:outline-none focus:border-sky-500 cursor-pointer"
            >
              <option value="0">0% - Non Pajak</option>
              <option value="11">11% - PPN 11%</option>
              <option value="12">12% - PPN 12%</option>
            </select>
          </div>

          {/* Nom Pajak */}
          <div className="col-span-1 md:col-span-2">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Nom Pajak :
            </label>
            <input
              type="text"
              readOnly
              value={formatCurrency(calculatedTaxAmount).replace("Rp", "").trim()}
              className="w-full h-6 px-1.5 py-0 border border-slate-300 rounded text-[11px] text-right text-slate-700 bg-slate-100 focus:outline-none font-medium"
            />
          </div>
        </div>

        {/* ROW 2: Keterangan | Pot % | Pot Nota % | Nom Potongan | Biaya | Total Akhir */}
        <div className="grid grid-cols-2 sm:grid-cols-4 md:grid-cols-12 gap-1.5 items-end">
          {/* Keterangan */}
          <div className="col-span-2 md:col-span-4">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Keterangan :
            </label>
            <input
              type="text"
              placeholder="Catatan faktur penjualan..."
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-[11px] text-slate-800 bg-white focus:outline-none focus:border-sky-500"
            />
          </div>

          {/* Pot % */}
          <div className="col-span-1 md:col-span-1">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Pot % :
            </label>
            <input
              type="number"
              min={0}
              max={100}
              step="0.01"
              value={discountPercent || ""}
              placeholder="0"
              onChange={(e) => {
                const val = parseFloat(e.target.value) || 0;
                setDiscountPercent(val);
                if (val > 0) setNominalDiscount(0);
              }}
              className="w-full h-6 px-1 py-0 border border-slate-300 rounded text-[11px] text-center text-slate-800 bg-white font-mono focus:outline-none focus:border-sky-500"
            />
          </div>

          {/* Pot Nota % */}
          <div className="col-span-1 md:col-span-1">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Pot Nota % :
            </label>
            <input
              type="number"
              min={0}
              max={100}
              step="0.01"
              value={notaDiscountPercent || ""}
              placeholder="0"
              onChange={(e) => {
                const val = parseFloat(e.target.value) || 0;
                setNotaDiscountPercent(val);
                if (val > 0) setNominalDiscount(0);
              }}
              className="w-full h-6 px-1 py-0 border border-slate-300 rounded text-[11px] text-center text-slate-800 bg-white font-mono focus:outline-none focus:border-sky-500"
            />
          </div>

          {/* Nom Potongan */}
          <div className="col-span-1 md:col-span-2">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none truncate">
              Nom Potongan :
            </label>
            <input
              type="text"
              value={
                calculatedNominalDiscount > 0
                  ? calculatedNominalDiscount.toLocaleString("id-ID")
                  : "0"
              }
              onChange={(e) => {
                const raw = e.target.value.replace(/[^0-9]/g, "");
                const val = Number(raw) || 0;
                setNominalDiscount(val);
                setDiscountPercent(0);
                setNotaDiscountPercent(0);
              }}
              className="w-full h-6 px-1.5 py-0 border border-slate-300 rounded text-[11px] text-right text-slate-800 bg-white font-mono focus:outline-none focus:border-sky-500"
            />
          </div>

          {/* Biaya with $ */}
          <div className="col-span-1 md:col-span-2">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Biaya :
            </label>
            <div className="flex items-center gap-1">
              <input
                type="text"
                placeholder="0"
                value={extraFee > 0 ? extraFee.toLocaleString("id-ID") : "0"}
                onChange={(e) => {
                  const raw = e.target.value.replace(/[^0-9]/g, "");
                  const val = Number(raw) || 0;
                  setExtraFee(val);
                  if (val > 0) {
                    setExtraFeeCheckbox(true);
                  }
                }}
                className="w-full h-6 px-1.5 py-0 border border-slate-300 rounded text-[11px] text-right text-slate-800 bg-white font-mono focus:outline-none focus:border-sky-500"
              />
              <span className="w-5 h-6 flex items-center justify-center border border-slate-300 rounded bg-slate-100 text-slate-600 text-xs font-bold shrink-0">
                $
              </span>
              <input
                type="checkbox"
                checked={extraFeeCheckbox}
                onChange={(e) => {
                  const checked = e.target.checked;
                  setExtraFeeCheckbox(checked);
                  if (!checked) setExtraFee(0);
                }}
                className="w-3.5 h-3.5 text-sky-600 rounded"
              />
            </div>
          </div>

          {/* Total Akhir (Pink Highlight matching Screenshot) */}
          <div className="col-span-2 md:col-span-2">
            <label className="block text-slate-600 font-semibold text-[10px] mb-0.5 leading-none">
              Total Akhir :
            </label>
            <div className="w-full h-6 px-2 flex items-center justify-end rounded border border-rose-200 bg-[#fce7f3] text-rose-950 font-bold text-xs">
              {formatCurrency(totalAkhir).replace("Rp", "").trim()}
            </div>
          </div>
        </div>
      </div>

      {/* Promosi, Tebus Murah & Point Pelanggan */}
      {(periodicDisc || activePromotions.length > 0 || tebusMurahList.length > 0 || pointInfo?.enabled) && (
        <div className="bg-amber-50/70 border border-amber-200 rounded px-2 py-1 text-[11px] flex flex-wrap items-center gap-x-4 gap-y-1 shrink-0">
          {activePromotions.length > 0 && (
            <span className="text-amber-900">
              <span className="font-bold">Promo:</span>{" "}
              {activePromotions.map((p: any) => p.description || p.code).join(" • ")}
            </span>
          )}

          {periodicDisc && (
            <label className={`inline-flex items-center gap-1.5 ${mode === "CASHIER" ? "" : "cursor-pointer"}`}>
              {mode !== "CASHIER" && (
                <input
                  type="checkbox"
                  checked={applyPeriodicDiscount}
                  onChange={(e) => setApplyPeriodicDiscount(e.target.checked)}
                  disabled={isInvoiceLocked}
                  className="w-3.5 h-3.5"
                />
              )}
              <span className="text-slate-700">
                Diskon Periode <b>{periodicDisc.code}</b> ({Number(periodicDisc.discount_percent)}%)
                {mode === "CASHIER" && !applyPeriodicDiscount && isEdit ? " — tidak dipakai di transaksi ini" : ""}:
              </span>
              <span className="font-bold text-rose-700">-{formatCurrency(promoDiscountAmount)}</span>
            </label>
          )}

          {tebusMurahList.map((tm: any) => {
            const eligible = regularSubTotal >= Number(tm.min_total_spent || 0);
            const inCart = items.some((it) => it.tebus_murah_id === tm.id);
            const label = `${tm.product?.name || tm.code} Rp ${Number(tm.redeem_price || 0).toLocaleString("id-ID")}`;
            if (inCart) {
              return (
                <span key={tm.id} className={eligible ? "text-emerald-700 font-semibold" : "text-rose-600 font-semibold"}>
                  {eligible
                    ? `✓ Tebus murah: ${label}`
                    : `⚠ Tebus ${label} butuh belanja min. ${formatCurrency(tm.min_total_spent)} — hapus item tebus atau tambah belanja`}
                </span>
              );
            }
            return eligible ? (
              <button
                key={tm.id}
                type="button"
                onClick={() => handleAddTebusMurah(tm)}
                disabled={isInvoiceLocked}
                className="h-5 px-2 rounded bg-emerald-600 hover:bg-emerald-700 text-white font-semibold disabled:opacity-50"
                title={`Maks. ${tm.max_qty || 1} item per transaksi`}
              >
                + Tebus Murah: {label}
              </button>
            ) : (
              <span key={tm.id} className="text-slate-500">
                Belanja {formatCurrency(Math.max(0, Number(tm.min_total_spent || 0) - regularSubTotal))} lagi untuk tebus {label}
              </span>
            );
          })}

          {pointInfo?.enabled && selectedCustomer?.id && (
            <span className="inline-flex items-center gap-1.5 text-slate-700">
              {pointInfo.customer_is_member ? (
                <>
                  <span>
                    Saldo point: <b>{Number(pointInfo.balance || 0).toLocaleString("id-ID")}</b>
                  </span>
                  {canRedeemPoints && (
                    <>
                      <span>• Tukar</span>
                      <input
                        type="number"
                        min={0}
                        max={maxRedeemPoints}
                        value={redeemPoints || ""}
                        placeholder="0"
                        disabled={isInvoiceLocked}
                        onChange={(e) => setRedeemPoints(Math.max(0, Math.floor(Number(e.target.value) || 0)))}
                        className="w-16 h-5 px-1 border border-slate-300 rounded text-right font-mono bg-white"
                      />
                      <span>
                        point (maks {maxRedeemPoints}) = <b className="text-rose-700">-{formatCurrency(pointDiscountAmount)}</b>
                      </span>
                    </>
                  )}
                  {pointInfo.collect_active && Number(pointInfo.invoice_multiple_amount) > 0 && (
                    <span className="text-emerald-700">
                      • Point didapat:{" "}
                      <b>
                        {Math.floor(
                          Math.max(0, totalAkhir - (extraFeeCheckbox ? Number(extraFee) || 0 : 0)) /
                            Number(pointInfo.invoice_multiple_amount)
                        )}
                      </b>
                    </span>
                  )}
                </>
              ) : (
                <span className="text-slate-500">
                  Pelanggan umum{pointInfo.non_member_earn_points ? "" : " — tidak mendapat point"}
                </span>
              )}
            </span>
          )}
        </div>
      )}

      {/* Potongan piutang (retur / potongan bayar) — hanya tampil bila ada */}
      {isEdit && invoiceId && <InvoiceDeductionsPanel mode="sales" invoiceId={invoiceId} />}

      {/* 6. Bottom Button Toolbar matching Screenshot (+ Tambah, Simpan, Hapus, Cetak, Bayar) */}
      <div className="flex flex-wrap items-center justify-between gap-1 pt-0.5 shrink-0">
        <div className="flex items-center gap-1.5">
          {/* + Tambah */}
          <button
            type="button"
            onClick={handleResetForm}
            className="h-6 px-3 bg-white hover:bg-slate-50 border border-slate-300 text-slate-700 font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition"
          >
            <Plus className="w-3 h-3 stroke-[2.5]" />
            <span>Tambah</span>
          </button>

          {/* 💾 Simpan (Membuka Modal Persetujuan Simpan) */}
          <button
            type="button"
            disabled={saveMutation.isPending || isGudang || isInvoiceLocked || (unchanged && !resep.files.length)}
            onClick={() => {
              if (isInvoiceLocked) {
                alert("Faktur penjualan sudah selesai/diposting. Transaksi yang sudah selesai tidak dapat diedit.");
                return;
              }
              if (isGudang) {
                alert("Akses ditolak: Petugas Gudang tidak berwenang mencatat transaksi penjualan.");
                return;
              }
              if (!selectedCustomer?.id && mode !== "CASHIER") {
                alert("Pilih Pelanggan terlebih dahulu.");
                return;
              }
              if (items.length === 0) {
                alert("Tabel item penjualan masih kosong. Silakan klik [+ Item].");
                return;
              }
              if (!stockLimit.checkAll() || !validateMarginAndHpp()) return;
              setIsSaveConfirmModalOpen(true);
            }}
            className="h-6 px-3 bg-[#00c875] hover:bg-[#00b066] text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition active:scale-95 disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
            title={
              isInvoiceLocked
                ? "Faktur penjualan sudah selesai/diposting. Transaksi yang sudah selesai tidak dapat diedit."
                : isGudang
                ? "Petugas Gudang tidak berwenang mencatat transaksi penjualan"
                : "Simpan Faktur Penjualan"
            }
          >
            <Save className="w-3 h-3" />
            <span>{saveMutation.isPending ? "Menyimpan..." : "Simpan"}</span>
          </button>

          {/* 🗑 Hapus — faktur alur picking diganti Batal (per item / seluruh invoice) */}
          {isFf ? (
            <button
              type="button"
              disabled={!ffCancelable || isGudang}
              onClick={() => setCancelPre([])}
              className="h-6 px-3 bg-rose-600 hover:bg-rose-700 text-white font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
              title={ffCancelable ? "Batalkan item atau seluruh invoice — HP gudang & checker langsung diberi tahu" : "Invoice sudah dikirim/selesai/dibatalkan — gunakan Retur Penjualan"}
            >
              <Ban className="w-3 h-3" />
              <span>Batal</span>
            </button>
          ) : (
          <button
            type="button"
            disabled={isInvoiceLocked || isGudang}
            onClick={() => {
              if (isInvoiceLocked) {
                alert("Faktur penjualan sudah selesai/diposting. Transaksi yang sudah selesai tidak dapat dihapus.");
                return;
              }
              handleResetForm();
            }}
            className="h-6 px-3 bg-white hover:bg-rose-50 border border-slate-300 text-rose-600 font-semibold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
            title={isInvoiceLocked ? "Faktur penjualan sudah selesai (Tidak dapat dihapus)" : "Hapus / Reset Form"}
          >
            <Trash2 className="w-3 h-3" />
            <span>Hapus</span>
          </button>
          )}

          {/* 🖨 Cetak (Hanya 1x Sesuai Aturan CDOB) */}
          {(() => {
            const isPrinted = Boolean(existingSale?.is_printed || isPrintedLocally);
            return (
              <button
                type="button"
                disabled={isPrinted}
                onClick={() => {
                  if (isPrinted) return;
                  if (invoiceId) {
                    setTargetPrintSaleId(invoiceId);
                    setIsPrintModalOpen(true);
                  } else {
                    if (items.length === 0) {
                      alert("Tabel item masih kosong. Tambahkan item terlebih dahulu sebelum mencetak faktur.");
                      return;
                    }
                    if (!stockLimit.checkAll()) return;
                    setIsPrintAfterSave(true);
                    setIsSaveConfirmModalOpen(true);
                  }
                }}
                className={`h-6 px-3 border rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition ${
                  isPrinted
                    ? "bg-slate-100 text-slate-400 border-slate-200 cursor-not-allowed opacity-60"
                    : "bg-white hover:bg-slate-50 border-slate-300 text-slate-700 font-semibold cursor-pointer"
                }`}
                title={
                  isPrinted
                    ? "Faktur telah dicetak (Peraturan CDOB: Faktur Asli hanya boleh dicetak 1 kali)"
                    : "Cetak Faktur Penjualan Dot Matrix (Hanya 1 kali)"
                }
              >
                <Printer className="w-3 h-3" />
                <span>{isPrinted ? "Sudah Cetak Faktur" : "Cetak"}</span>
              </button>
            );
          })()}

          {/* 💳 Bayar (Membuka Modal Pembayaran) */}
          {isCashierPaid ? (
            <button
              type="button"
              onClick={() => {
                setIsBayarModalOpen(true);
              }}
              className="h-6 px-3 font-bold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition bg-white hover:bg-amber-50 border border-amber-400 text-amber-700 cursor-pointer"
              title="Transaksi sudah lunas: tidak bisa dibayar lagi, hanya metode bayar yang bisa diubah"
            >
              <CreditCard className="w-3 h-3 text-amber-600" />
              <span>Ubah Metode Bayar</span>
            </button>
          ) : (
          <button
            type="button"
            disabled={isPaymentSubmitted}
            onClick={() => {
              if (isPaymentSubmitted) {
                alert("Pembayaran penjualan telah disubmit. Pelunasan piutang diproses melalui menu Bayar Piutang.");
                return;
              }
              if (!selectedCustomer?.id && mode !== "CASHIER") {
                alert("Pilih Pelanggan terlebih dahulu sebelum melakukan pembayaran.");
                return;
              }
              if (items.length === 0) {
                alert("Tabel item penjualan masih kosong. Silakan klik [+ Item].");
                return;
              }
              if (!stockLimit.checkAll()) return;
              if (mode === "CASHIER") {
                // Satu metode: nominal selalu mengikuti total terbaru
                if (kasirPays.length === 1) setKasirPays(fitKasirPays(kasirPays, totalAkhir));
              } else if (bayarTunai === 0 && bayarKredit === 0 && totalAkhir > 0) {
                setBayarTunai(totalAkhir);
                setBayarKredit(0);
              }
              setIsBayarModalOpen(true);
            }}
            className={`h-6 px-3 font-bold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition ${
              isPaymentSubmitted
                ? "bg-slate-100 text-slate-400 border border-slate-200 cursor-not-allowed opacity-60"
                : "bg-white hover:bg-amber-50 border border-amber-400 text-amber-700 cursor-pointer"
            }`}
            title={
              isPaymentSubmitted
                ? salesStatus === "LUNAS"
                  ? "Penjualan sudah Lunas."
                  : "Pembayaran telah disubmit. Pelunasan piutang diproses melalui menu Bayar Piutang."
                : "Bayar / Pelunasan Faktur Penjualan"
            }
          >
            <CreditCard className={`w-3 h-3 ${isPaymentSubmitted ? "text-slate-400" : "text-amber-600"}`} />
            <span>Bayar</span>
          </button>
          )}

          {/* 💵 Faktur / Riwayat Pembayaran Penjualan */}
          {isEdit && invoiceId && (
            <button
              type="button"
              onClick={() => setIsRiwayatPembayaranOpen(true)}
              className="h-6 px-3 bg-white hover:bg-emerald-50 border border-emerald-500 text-emerald-700 font-bold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition active:scale-95 cursor-pointer"
              title="Lihat Faktur Pembayaran & Riwayat Piutang"
            >
              <Printer className="w-3 h-3 text-emerald-600" />
              <span>Faktur Pembayaran</span>
            </button>
          )}

          {/* 📁 Dokumen Penjualan (tab: berkas penjualan & riwayat pembayaran) */}
          {isEdit && invoiceId && (
            <button
              type="button"
              onClick={() => setIsDokumenOpen(true)}
              className="h-6 px-3 bg-emerald-600 hover:bg-emerald-700 text-white font-bold rounded text-[11px] inline-flex items-center gap-1 shadow-2xs transition active:scale-95 cursor-pointer"
              title="Dokumen Penjualan"
            >
              <FolderOpenIcon className="w-3 h-3" />
              <span>Dokumen</span>
            </button>
          )}
        </div>

        {/* Status Penjualan Indicator */}
        <div className="text-[11px] text-slate-600 flex items-center gap-1.5 font-semibold">
          <span>Status Penjualan:</span>
          <span
            className={`font-bold ${
              salesStatus === "LUNAS" ? "text-emerald-700" : "text-slate-800 uppercase"
            }`}
          >
            {salesStatus === "LUNAS" ? "LUNAS" : "BELUM LUNAS"}
          </span>
        </div>
      </div>

      {/* 7. Footer Status Bar matching Screenshot */}
      <div className="flex items-center justify-between pt-1 border-t border-slate-200 text-[10px] text-slate-400 shrink-0">
        <div>© 2026 LAPAK POS • Sistem Depo, POS, Inventori &amp; Akuntansi Terpadu</div>
        <div className="flex items-center gap-1 text-emerald-600 font-semibold">
          <span className="w-1.5 h-1.5 rounded-full bg-emerald-500 animate-pulse"></span>
          <span>POSTGRESQL CONNECTED</span>
        </div>
      </div>

      {/* MODAL 1: CARI PELANGGAN */}
      <CariPelangganModal
        isOpen={isCustomerModalOpen}
        onClose={() => setIsCustomerModalOpen(false)}
        onSelect={(cust) => {
          setSelectedCustomer(cust);
          setIsCustomerModalOpen(false);
        }}
        selectedId={selectedCustomer?.id}
      />

      {/* MODAL 2: CARI OBAT / ITEM (CariObatSalesModal matching Image 2) */}
      <CariObatSalesModal
        pickUnit={mode !== "CASHIER"} // kasir hanya satuan eceran (terkecil)
        spType={spType}
        isOpen={isItemModalOpen}
        onClose={() => {
          setIsItemModalOpen(false);
          setItemModalKeyword("");
        }}
        onSelect={handleSelectItem}
        saleType={
          mode === "CASHIER"
            ? "RETAIL_KASIR"
            : spNumber || selectedCustomer?.is_pharmacy_facility
            ? "PBF"
            : "APOTEK"
        }
        retailOnly={mode === "CASHIER"}
        warehouseId={warehouseId}
        initialKeyword={itemModalKeyword}
      />

      {batchModalRowIndex !== null && items[batchModalRowIndex] && (
        <PilihBatchEDModal
          isOpen={true}
          onClose={() => setBatchModalRowIndex(null)}
          productId={items[batchModalRowIndex].product_id}
          productName={items[batchModalRowIndex].name}
          productCode={items[batchModalRowIndex].code}
          warehouseId={warehouseId}
          currentBatchNumber={items[batchModalRowIndex].batch_number}
          onSelect={(opt) => {
            setItems((prev) =>
              prev.map((it, i) =>
                i === batchModalRowIndex
                  ? {
                      ...it,
                      batch_mode: opt.batch_mode,
                      batch_number: opt.batch_number,
                      expired_date: opt.expired_date,
                    }
                  : it
              )
            );
          }}
        />
      )}

      {/* MODAL 3: LAMPIRAN DOKUMEN PBF & SP (PbfDocumentUpload) */}
      {isPbfDocModalOpen && (
        <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-2xs flex items-center justify-center p-3 sm:p-4">
          <div className="bg-white rounded-xl shadow-2xl border border-slate-300 w-full max-w-4xl max-h-[90vh] flex flex-col overflow-hidden animate-in fade-in zoom-in-95 duration-150">
            <div className="px-4 py-2.5 bg-slate-900 text-white flex items-center justify-between shrink-0">
              <span className="font-bold text-xs flex items-center gap-1.5">
                <span>📎 Dokumen Kepatuhan Penjualan PBF (CDOB BPOM)</span>
              </span>
              <button
                type="button"
                onClick={() => setIsPbfDocModalOpen(false)}
                className="text-slate-400 hover:text-white p-1"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <div className="flex-1 min-h-0 overflow-auto p-4">
              <PbfDocumentUpload
                entityType="sale"
                entityId={draftSaleId}
                title="Arsip Dokumen Penjualan PBF (SP Asli & Faktur PBF Asal)"
                subtitle="Unggah dokumen pesanan sarana pelanggan berstempel & SIPA APJ, serta scan Faktur Pembelian PBF Asal."
                onUploadedCountChange={(cnt) => {
                  setPbfDocCount(cnt);
                  refetchSaleDocs();
                }}
              />
            </div>

            <div className="px-4 py-2 bg-slate-50 border-t border-slate-200 flex justify-end shrink-0">
              <button
                type="button"
                onClick={() => setIsPbfDocModalOpen(false)}
                className="h-7 px-4 bg-slate-800 hover:bg-slate-900 text-white font-bold rounded text-xs transition"
              >
                Selesai
              </button>
            </div>
          </div>
        </div>
      )}

      <KasirAmountMismatchModal
        isOpen={kasirMismatchOpen}
        total={totalAkhir}
        paid={bayarTampil}
        onClose={() => setKasirMismatchOpen(false)}
        onAdjust={() => {
          setKasirPays(fitKasirPays(kasirPays, totalAkhir));
          setKasirMismatchOpen(false);
        }}
      />

      {/* MODAL 4: PEMBAYARAN FAKTUR PENJUALAN (Matching ApotekPro Format - Identik dengan Pembelian) */}
      {isBayarModalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 backdrop-blur-xs p-3">
          <div className="bg-white rounded-xl shadow-2xl border border-slate-300 w-full max-w-lg overflow-hidden text-xs flex flex-col animate-in fade-in zoom-in-95 duration-150">
            {/* Header */}
            <div className="px-4 py-2 bg-slate-100 border-b border-slate-200 flex justify-between items-center">
              <span className="font-bold text-slate-800 text-sm flex items-center gap-1.5">
                <CreditCard className="w-4 h-4 text-emerald-600" />
                {mode === "CASHIER" ? (isCashierPaid ? "Ubah Metode Bayar Kasir" : "Pembayaran Kasir") : "Pembayaran Penjualan"}
              </span>
              <button
                type="button"
                onClick={() => setIsBayarModalOpen(false)}
                className="p-1 text-slate-400 hover:text-slate-700 hover:bg-slate-200 rounded transition"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            {/* Modal Body */}
            <div className="p-4 space-y-2.5 max-h-[calc(100vh-8rem)] overflow-y-auto">
              {/* 1. TOTAL TAGIHAN (Pink Box) */}
              <div className="bg-[#fce7f3] border-2 border-dashed border-pink-300 rounded-lg px-4 py-3 flex items-center justify-between shadow-2xs">
                <span className="text-base font-bold text-slate-800 tracking-wide">Total :</span>
                <span className="text-3xl font-black font-mono text-slate-900 tracking-tight">
                  {Number(totalAkhir).toLocaleString("en-US", {
                    minimumFractionDigits: 2,
                    maximumFractionDigits: 2,
                  })}
                </span>
              </div>

              {/* 2. FORM FIELDS */}
              <div className="space-y-1.5 pt-1">
                {/* DP SO / Pesanan (Hanya di mode Faktur Penjualan Biasa) */}
                {mode !== "CASHIER" && (
                  <div className="flex items-center gap-2">
                    <label className="w-32 text-right font-medium text-slate-700 shrink-0">
                      DP SO/Pesanan :
                    </label>
                    <div className="flex-1 relative flex items-center">
                      <input
                        type="number"
                        step="any"
                        min="0"
                        value={dpAmount === 0 ? "" : dpAmount}
                        placeholder="0.00"
                        onChange={(e) => {
                          const val = parseFloat(e.target.value) || 0;
                          setDpAmount(val);
                          setBayarKredit(Math.max(0, totalAkhir - (val + bayarTunai + bayarDeposit)));
                        }}
                        className="w-full h-7 px-2.5 pr-8 text-right font-mono font-bold text-xs border border-slate-300 rounded focus:border-sky-500 focus:outline-none bg-white"
                      />
                      <button
                        type="button"
                        tabIndex={-1}
                        onClick={() => {
                          const soDp = Number(totalAkhir) * 0.3;
                          setDpAmount(soDp);
                          setBayarKredit(Math.max(0, totalAkhir - (soDp + bayarTunai + bayarDeposit)));
                        }}
                        className="absolute right-1 w-6 h-5 flex items-center justify-center text-slate-400 hover:text-slate-600 border border-slate-200 rounded bg-slate-50"
                        title="Hitung DP 30%"
                      >
                        <Calculator className="w-3 h-3" />
                      </button>
                    </div>
                  </div>
                )}

                {mode === "CASHIER" && (
                  <KasirPaymentsEditor
                    pays={kasirPays}
                    onChange={setKasirPays}
                    total={totalAkhir}
                    accounts={accountsList}
                  />
                )}
                {isCashierPaid && (
                  <p className="pl-[8.5rem] text-[10.5px] text-amber-700">
                    Transaksi sudah lunas. Total tidak bisa diubah, hanya metode bayar dan pembagian nominalnya.
                  </p>
                )}

                {/* Akun Kas / Bank & Bayar Tunai (faktur biasa; kasir diisi per metode di atas) */}
                {mode !== "CASHIER" && (
                <>
                <div className="flex items-center gap-2">
                  <label className="w-32 text-right font-medium text-slate-700 shrink-0">
                    Kas / Bank :
                  </label>
                  <div className="flex-1">
                    <SearchableAccountSelect
                      accounts={accountsList}
                      value={cashAccountId}
                      onChange={(val) => setCashAccountId(val)}
                      placeholder="Pilih Akun Kas / Bank..."
                      buttonClassName="h-7 text-xs font-semibold font-mono"
                    />
                  </div>
                </div>

                {/* Bayar Tunai */}
                <div>
                  <div className="flex items-center gap-2">
                    <label className="w-32 text-right font-medium text-slate-700 shrink-0">
                      Bayar Tunai :
                    </label>
                    <div className="flex-1 relative flex items-center">
                      <input
                        type="number"
                        step="any"
                        min="0"
                        autoFocus
                        value={bayarTunai === 0 ? "" : bayarTunai}
                        placeholder="0.00"
                        onChange={(e) => {
                          const val = parseFloat(e.target.value) || 0;
                          setBayarTunai(val);
                          setBayarKredit(Math.max(0, totalAkhir - (dpAmount + val + bayarDeposit)));
                        }}
                        className="w-full h-7 px-2.5 pr-8 text-right font-mono font-bold text-xs border border-slate-300 rounded focus:border-sky-500 focus:outline-none bg-white"
                      />
                      <button
                        type="button"
                        tabIndex={-1}
                        onClick={() => {
                          const fullCash = Math.max(0, totalAkhir - dpAmount - bayarDeposit);
                          setBayarTunai(fullCash);
                          setBayarKredit(0);
                        }}
                        className="absolute right-1 w-6 h-5 flex items-center justify-center text-slate-400 hover:text-slate-600 border border-slate-200 rounded bg-slate-50"
                        title="Isi Tunai Penuh"
                      >
                        <Calculator className="w-3 h-3" />
                      </button>
                    </div>
                  </div>

                  {/* Preset Quick Buttons */}
                  <div className="flex flex-wrap items-center justify-end gap-1.5 pt-1 pr-0.5">
                      <>
                        <button
                          type="button"
                          onClick={() => {
                            const fullCash = Math.max(0, totalAkhir - dpAmount - bayarDeposit);
                            setBayarTunai(fullCash);
                            setBayarKredit(0);
                          }}
                          className="px-2 py-0.5 bg-emerald-50 hover:bg-emerald-100 border border-emerald-300 text-emerald-800 rounded text-[10px] font-semibold transition cursor-pointer"
                        >
                          Uang Pas (Lunas)
                        </button>
                        <button
                          type="button"
                          onClick={() => {
                            const net = Math.max(0, totalAkhir - dpAmount - bayarDeposit);
                            const half = Math.round(net * 0.5 * 100) / 100;
                            setBayarTunai(half);
                            setBayarKredit(Math.max(0, net - half));
                          }}
                          className="px-2 py-0.5 bg-slate-100 hover:bg-slate-200 border border-slate-300 text-slate-700 rounded text-[10px] font-medium transition cursor-pointer"
                        >
                          50% Tunai
                        </button>
                        <button
                          type="button"
                          onClick={() => {
                            setBayarTunai(0);
                            setBayarKredit(Math.max(0, totalAkhir - dpAmount - bayarDeposit));
                          }}
                          className="px-2 py-0.5 bg-slate-100 hover:bg-slate-200 border border-slate-300 text-slate-700 rounded text-[10px] font-medium transition cursor-pointer"
                        >
                          Kredit / Tempo (Rp 0)
                        </button>
                      </>
                  </div>
                </div>
                </>
                )}

                {/* Bayar Deposit & Kredit (Hanya untuk Faktur Penjualan Biasa) */}
                {mode !== "CASHIER" && (
                  <>
                    <div className="flex items-center gap-2">
                      <label className="w-32 text-right font-medium text-slate-700 shrink-0">
                        Bayar Deposit :
                      </label>
                      <div className="flex-1 relative flex items-center">
                        <input
                          type="number"
                          step="any"
                          min="0"
                          value={bayarDeposit === 0 ? "" : bayarDeposit}
                          placeholder="0.00"
                          onChange={(e) => {
                            const val = parseFloat(e.target.value) || 0;
                            setBayarDeposit(val);
                            setBayarKredit(Math.max(0, totalAkhir - (dpAmount + bayarTunai + val)));
                          }}
                          className="w-full h-7 px-2.5 pr-8 text-right font-mono font-bold text-xs border border-slate-300 rounded focus:border-sky-500 focus:outline-none bg-white"
                        />
                        <button
                          type="button"
                          tabIndex={-1}
                          onClick={() => {
                            setBayarDeposit(0);
                            setBayarKredit(Math.max(0, totalAkhir - (dpAmount + bayarTunai)));
                          }}
                          className="absolute right-1 w-6 h-5 flex items-center justify-center text-slate-400 hover:text-slate-600 border border-slate-200 rounded bg-slate-50"
                          title="Reset Deposit"
                        >
                          <Calculator className="w-3 h-3" />
                        </button>
                      </div>
                    </div>

                    <div className="flex items-center gap-2">
                      <label className="w-32 text-right font-medium text-slate-700 shrink-0">
                        Bayar Kredit :
                      </label>
                      <div className="flex-1 relative flex items-center">
                        <input
                          type="number"
                          step="any"
                          min="0"
                          value={bayarKredit === 0 ? "" : bayarKredit}
                          placeholder="0.00"
                          onChange={(e) => {
                            const val = parseFloat(e.target.value) || 0;
                            setBayarKredit(val);
                            setBayarTunai(Math.max(0, totalAkhir - (dpAmount + bayarDeposit + val)));
                          }}
                          className="w-full h-7 px-2.5 pr-8 text-right font-mono font-bold text-xs border border-slate-300 rounded focus:border-sky-500 focus:outline-none bg-white"
                        />
                        <button
                          type="button"
                          tabIndex={-1}
                          onClick={() => {
                            const fullKredit = Math.max(0, totalAkhir - dpAmount - bayarDeposit);
                            setBayarTunai(0);
                            setBayarKredit(fullKredit);
                          }}
                          className="absolute right-1 w-6 h-5 flex items-center justify-center text-slate-400 hover:text-slate-600 border border-slate-200 rounded bg-slate-50"
                          title="Jadikan Piutang Penuh"
                        >
                          <Calculator className="w-3 h-3" />
                        </button>
                      </div>
                    </div>
                  </>
                )}
              </div>

              {/* 3. TOTAL BAYAR (Green Box) */}
              <div className="bg-[#22c55e] text-white rounded-lg px-4 py-2 flex items-center justify-between shadow-2xs">
                <span className="text-sm font-bold tracking-wide">Total Bayar:</span>
                <span className="text-2xl font-black font-mono tracking-tight">
                  {((Number(dpAmount) || 0) + bayarTampil + (Number(bayarDeposit) || 0)).toLocaleString("en-US", {
                    minimumFractionDigits: 2,
                    maximumFractionDigits: 2,
                  })}
                </span>
              </div>

              {/* 4. SISA / KEMBALIAN */}
              {bayarTampil > totalAkhir + 0.5 ? (
                <div className="bg-sky-50 border-2 border-sky-300 text-sky-950 rounded-lg px-4 py-2.5 flex items-center justify-between shadow-2xs">
                  <span className="text-sm font-bold tracking-wide">{mode === "CASHIER" ? "Lebih Bayar :" : "Uang Kembali (Kembalian) :"}</span>
                  <span className="text-2xl font-black font-mono text-sky-700 tracking-tight">
                    {(bayarTampil - totalAkhir).toLocaleString("en-US", {
                      minimumFractionDigits: 2,
                      maximumFractionDigits: 2,
                    })}
                  </span>
                </div>
              ) : (
                <div className="bg-[#f97316] text-white rounded-lg px-4 py-2 flex items-center justify-between shadow-2xs">
                  <span className="text-sm font-bold tracking-wide">Sisa :</span>
                  <span className="text-2xl font-black font-mono tracking-tight">
                    {Math.max(
                      0,
                      totalAkhir - ((Number(dpAmount) || 0) + bayarTampil + (Number(bayarDeposit) || 0))
                    ).toLocaleString("en-US", {
                      minimumFractionDigits: 2,
                      maximumFractionDigits: 2,
                    })}
                  </span>
                </div>
              )}
            </div>

            {/* 5. ACTION BUTTONS */}
            <div className="px-4 py-2.5 bg-slate-50 border-t border-slate-200 flex justify-end items-center gap-2">
              {mode === "CASHIER" ? (
                <>
                  <button
                    type="button"
                    onClick={() => submitKasir(false)}
                    disabled={saveMutation.isPending}
                    className="h-7 px-3 bg-white hover:bg-slate-100 border border-slate-300 text-slate-700 font-semibold rounded text-xs inline-flex items-center gap-1.5 shadow-2xs transition active:scale-95 disabled:opacity-50 cursor-pointer"
                  >
                    <Save className="w-3.5 h-3.5 text-slate-600" />
                    <span>Simpan Saja</span>
                  </button>

                  <button
                    type="button"
                    onClick={() => submitKasir(true)}
                    disabled={saveMutation.isPending}
                    className="h-7 px-4 bg-emerald-600 hover:bg-emerald-700 text-white font-bold rounded text-xs inline-flex items-center gap-1.5 shadow-2xs transition active:scale-95 disabled:opacity-50 cursor-pointer"
                  >
                    <Printer className="w-3.5 h-3.5 text-white" />
                    <span>Bayar & Cetak Struk</span>
                  </button>
                </>
              ) : (
                <>
                  {/* [💾 Simpan] */}
                  <button
                    type="button"
                    onClick={() => {
                      setIsPrintAfterSave(false);
                      saveMutation.mutate();
                    }}
                    disabled={saveMutation.isPending}
                    className="h-7 px-3.5 bg-white hover:bg-emerald-50 border border-slate-300 text-slate-700 font-semibold rounded text-xs inline-flex items-center gap-1.5 shadow-2xs transition active:scale-95 disabled:opacity-50"
                  >
                    <Save className="w-3.5 h-3.5 text-sky-600" />
                    <span>Simpan</span>
                  </button>

                  {/* [🖨️ Simpan + Cetak] */}
                  <button
                    type="button"
                    onClick={() => {
                      setIsPrintAfterSave(true);
                      saveMutation.mutate();
                    }}
                    disabled={saveMutation.isPending}
                    className="h-7 px-3.5 bg-white hover:bg-sky-50 border border-slate-300 text-slate-700 font-semibold rounded text-xs inline-flex items-center gap-1.5 shadow-2xs transition active:scale-95 disabled:opacity-50"
                  >
                    <Printer className="w-3.5 h-3.5 text-blue-600" />
                    <span>Simpan + Cetak</span>
                  </button>
                </>
              )}

              {/* [↩ Kembali] */}
              <button
                type="button"
                onClick={() => setIsBayarModalOpen(false)}
                className="h-7 px-3.5 bg-white hover:bg-slate-100 border border-slate-300 text-slate-700 font-semibold rounded text-xs inline-flex items-center gap-1.5 shadow-2xs transition active:scale-95"
              >
                <Undo2 className="w-3.5 h-3.5 text-amber-600" />
                <span>Kembali</span>
              </button>
            </div>
          </div>
        </div>
      )}

      {/* MODAL PERSETUJUAN SIMPAN (Bukan Modal Pembayaran) */}
      {isSaveConfirmModalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 backdrop-blur-2xs p-3 animate-in fade-in duration-150">
          <div className="bg-white rounded-lg shadow-2xl border border-slate-300 w-full max-w-md overflow-hidden">
            {/* Header ApotekPro Green */}
            <div className="px-4 py-2.5 bg-[#00c875] text-white flex justify-between items-center">
              <span className="font-bold text-sm flex items-center gap-1.5">
                <Save className="w-4 h-4 text-white" />
                <span>Konfirmasi Simpan Faktur Penjualan</span>
              </span>
              <button
                type="button"
                onClick={() => setIsSaveConfirmModalOpen(false)}
                className="p-1 text-white/80 hover:text-white rounded"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            {/* Content */}
            <div className="p-4 space-y-3 text-xs">
              <div className="flex items-start gap-3">
                <div className="w-9 h-9 rounded-full bg-emerald-100 flex items-center justify-center shrink-0 text-emerald-700">
                  <Check className="w-5 h-5 stroke-[2.5]" />
                </div>
                <div>
                  <h4 className="font-bold text-slate-800 text-sm">Simpan Faktur Penjualan?</h4>
                  <p className="text-slate-500 text-[11px] mt-0.5">
                    Faktur penjualan akan disimpan ke sistem dan stok obat otomatis dipotong sesuai aturan FEFO.
                  </p>
                </div>
              </div>

              {/* Ringkasan Dokumen */}
              <div className="bg-slate-50 border border-slate-200 rounded-lg p-3 space-y-1.5 text-[11px]">
                <div className="flex justify-between">
                  <span className="text-slate-500">No. Faktur :</span>
                  <span className="font-mono font-bold text-slate-800">{invoiceNo || "Auto"}</span>
                </div>
                <div className="flex justify-between">
                  <span className="text-slate-500">Tanggal :</span>
                  <span className="text-slate-700">{invoiceDate}</span>
                </div>
                <div className="flex justify-between">
                  <span className="text-slate-500">Pelanggan :</span>
                  <span className="font-semibold text-slate-800">{selectedCustomer?.name || "-"}</span>
                </div>
                <div className="flex justify-between">
                  <span className="text-slate-500">Jumlah Item :</span>
                  <span className="font-medium text-slate-800">{items.length} item obat</span>
                </div>
                <div className="flex justify-between border-t border-slate-200 pt-1.5 text-xs font-bold">
                  <span className="text-slate-700">Total Penjualan :</span>
                  <span className="text-emerald-700">{formatCurrency(totalAkhir)}</span>
                </div>
              </div>

              <div className="p-2 bg-amber-50 border border-amber-200 rounded text-[11px] text-amber-800 flex items-center gap-1.5">
                <span>💡</span>
                <span>
                  Pembayaran tunai, transfer, deposit, atau kredit tempo dapat dilakukan melalui tombol <strong>Bayar</strong>.
                </span>
              </div>
            </div>

            {/* Footer Buttons */}
            <div className="px-4 py-2.5 bg-slate-50 border-t border-slate-200 flex justify-end gap-2 text-xs">
              <button
                type="button"
                onClick={() => setIsSaveConfirmModalOpen(false)}
                className="h-7 px-3.5 border border-slate-300 rounded hover:bg-slate-100 text-slate-700 font-medium transition cursor-pointer"
              >
                Batal
              </button>
              <button
                type="button"
                disabled={saveMutation.isPending || isGudang}
                onClick={() => {
                  if (isGudang) {
                    alert("Akses ditolak: Petugas Gudang tidak berwenang mencatat transaksi penjualan.");
                    return;
                  }
                  saveMutation.mutate();
                }}
                className="h-7 px-4 bg-[#00c875] hover:bg-[#00b066] text-white font-bold rounded shadow-2xs transition active:scale-95 disabled:opacity-50 flex items-center gap-1.5 cursor-pointer"
              >
                <Save className="w-3.5 h-3.5" />
                <span>{saveMutation.isPending ? "Menyimpan..." : "Ya, Simpan Data"}</span>
              </button>
            </div>
          </div>
        </div>
      )}

      {/* MODAL 5: HARGA JUAL POPUP */}
      {isHargaJualModalOpen && selectedItem && (
        <div className="fixed inset-0 z-50 bg-black/40 backdrop-blur-2xs flex items-center justify-center p-3">
          <div className="bg-white rounded-xl shadow-2xl border border-slate-200 w-full max-w-sm overflow-hidden text-xs">
            <div className="px-3 py-2 bg-slate-100 border-b border-slate-200 font-bold text-slate-800 flex justify-between items-center">
              <span>Tingkatan Harga Jual: {selectedItem.name}</span>
              <button onClick={() => setIsHargaJualModalOpen(false)}>
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="p-3 space-y-2">
              <button
                type="button"
                onClick={() => {
                  if (selectedRowIndex !== null) {
                    handleUpdateItem(selectedRowIndex, "unit_price", selectedItem.selling_price || selectedItem.unit_price);
                    setIsHargaJualModalOpen(false);
                  }
                }}
                className="w-full p-2 bg-slate-50 hover:bg-emerald-50 border border-slate-200 rounded text-left flex justify-between items-center transition"
              >
                <div>
                  <div className="font-semibold text-slate-800">Harga Retail (Apotek)</div>
                  <div className="text-[10px] text-slate-500">Harga umum konsumen</div>
                </div>
                <div className="font-bold text-emerald-700">
                  {formatCurrency(selectedItem.selling_price || selectedItem.unit_price)}
                </div>
              </button>

              <button
                type="button"
                onClick={() => {
                  if (selectedRowIndex !== null && selectedItem.wholesale_price) {
                    handleUpdateItem(selectedRowIndex, "unit_price", selectedItem.wholesale_price);
                    setIsHargaJualModalOpen(false);
                  }
                }}
                className="w-full p-2 bg-slate-50 hover:bg-blue-50 border border-slate-200 rounded text-left flex justify-between items-center transition"
              >
                <div>
                  <div className="font-semibold text-slate-800">Harga Grosir / PBF</div>
                  <div className="text-[10px] text-slate-500">Klinik / RS / Apotek lain</div>
                </div>
                <div className="font-bold text-blue-700">
                  {formatCurrency(selectedItem.wholesale_price || selectedItem.unit_price)}
                </div>
              </button>
            </div>
          </div>
        </div>
      )}

      {/* MODAL 6: INFO DETAIL ITEM */}
      {isInfoRowModalOpen && selectedItem && (
        <div className="fixed inset-0 z-50 bg-black/40 backdrop-blur-2xs flex items-center justify-center p-3">
          <div className="bg-white rounded-xl shadow-2xl border border-slate-200 w-full max-w-md overflow-hidden text-xs">
            <div className="px-3 py-2 bg-slate-100 border-b border-slate-200 font-bold text-slate-800 flex justify-between items-center">
              <span>Informasi Obat: {selectedItem.name}</span>
              <button onClick={() => setIsInfoRowModalOpen(false)}>
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="p-3 space-y-2">
              <div className="grid grid-cols-2 gap-2 text-[11px]">
                <div className="bg-slate-50 p-2 rounded border border-slate-200">
                  <span className="text-slate-400 block text-[10px]">Kode Item:</span>
                  <span className="font-mono font-bold text-slate-800">{selectedItem.code}</span>
                </div>
                <div className="bg-slate-50 p-2 rounded border border-slate-200">
                  <span className="text-slate-400 block text-[10px]">Merek:</span>
                  <span className="font-semibold text-slate-800">{selectedItem.brand_name || "-"}</span>
                </div>
                <div className="bg-slate-50 p-2 rounded border border-slate-200">
                  <span className="text-slate-400 block text-[10px]">Bisa Dijual:</span>
                  <span className="font-bold text-emerald-700">{unitStock(selectedItem, selectedItem.stock)}</span> {selectedItem.unit_name}
                  {(selectedItem.held_stock || 0) > 0 && (
                    <span className="text-[10px] text-amber-700 block">Stok {unitStock(selectedItem, selectedItem.total_stock)} · ditahan {unitStock(selectedItem, selectedItem.held_stock)}</span>
                  )}
                </div>
                <div className="bg-slate-50 p-2 rounded border border-slate-200">
                  <span className="text-slate-400 block text-[10px]">Lokasi Rak:</span>
                  <span className="font-semibold text-slate-800">{selectedItem.rack || "-"}</span>
                </div>
              </div>
            </div>
            <div className="p-2.5 bg-slate-50 border-t border-slate-200 flex justify-end">
              <button
                type="button"
                onClick={() => setIsInfoRowModalOpen(false)}
                className="h-6 px-3 bg-slate-800 text-white rounded text-xs font-semibold"
              >
                Tutup
              </button>
            </div>
          </div>
        </div>
      )}
      {/* 🖨 Modal Cetak Faktur Dot Matrix (Continuous Form) */}
      <FakturPenjualanDotMatrixModal
        isOpen={isPrintModalOpen}
        onClose={() => {
          setIsPrintModalOpen(false);
          if (isPrintAfterSave) {
            router.push("/sales/invoices");
          }
        }}
        saleId={targetPrintSaleId || invoiceId || draftSaleId}
        onPrintSuccess={() => {
          setIsPrintedLocally(true);
        }}
      />

      {/* 🖨 Modal Cetak Struk Kasir Thermal (58mm/80mm) */}
      <StrukKasirThermalModal
        isOpen={isThermalPrintOpen}
        onClose={() => {
          setIsThermalPrintOpen(false);
          if (isThermalPrintAfterSave) {
            router.push(mode === "CASHIER" ? "/sales/cashier" : "/sales/invoices");
          }
        }}
        saleId={targetPrintSaleId || invoiceId || draftSaleId}
      />

      {/* 💵 Modal Faktur Pembayaran & Riwayat Piutang */}
      <RiwayatPembayaranSalesModal
        isOpen={isRiwayatPembayaranOpen}
        onClose={() => setIsRiwayatPembayaranOpen(false)}
        saleId={targetPrintSaleId || invoiceId || draftSaleId}
      />

      <InvoiceDocumentsModal
        isOpen={isDokumenOpen}
        onClose={closeDokumen}
        mode="sales"
        invoice={existingSale}
      />

      {cancelPre && invoiceId && (
        <CancelSaleModal
          saleId={invoiceId}
          preselect={cancelPre}
          onClose={() => setCancelPre(null)}
          onDone={(msg) => {
            setCancelPre(null);
            alert(msg);
            queryClient.invalidateQueries({ queryKey: ["sale-detail", invoiceId] });
            queryClient.invalidateQueries({ queryKey: ["sales"] });
          }}
        />
      )}

      {/* MODAL EDIT ITEM / DETAIL ITEM PENJUALAN */}
      <DetailItemSalesModal
        isOpen={isEditRowModalOpen}
        onClose={() => setIsEditRowModalOpen(false)}
        item={editingRow}
        onSave={handleSaveDetailItem}
        mainCustomer={selectedCustomer}
      />
    </div>
  );
};
