"use client";

import { useGoBack } from "@/lib/navigation";
import React, { useState, useEffect, useMemo } from "react";
import { useRouter } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  ChevronLeft,
  Search,
  Plus,
  Trash2,
  Save,
  Printer,
  CreditCard,
  Banknote,
  AlertCircle,
  Check,
} from "lucide-react";
import { api, formatCurrency, formatDate } from "@/lib/api";
import { CariSupplierModal } from "@/components/purchasing/CariSupplierModal";
import { SearchableAccountSelect } from "@/components/common/SearchableAccountSelect";
import {
  HoverTextTooltip,
  useHoverTooltip,
  EMPTY_RETURN_CHOICE,
  RETURN_EPS as EPS,
  sumAllocs,
  addAlloc,
  type ReturnAlloc,
  type ReturnSettleChoice,
} from "@/components/common/ReturnSettlementTooltip";
import { ReturnItemsModal } from "@/components/common/ReturnItemsModal";
import {
  PaymentSettlementConfirmModal,
  type ConfirmDebtLine,
  type ConfirmReturnLine,
} from "@/components/common/PaymentSettlementConfirmModal";

interface DebtRow {
  id: string;
  source_type: "PURCHASE" | "ORDER";
  purchase_id?: string;
  purchase_order_id?: string;
  invoice_no: string;
  pbf_invoice_no?: string;
  date: string;
  due_date: string;
  total_amount?: number;
  paid_amount?: number;
  remaining_amount: number;
  discount: number;
  total: number;
  is_pay: boolean;
  pay_amount: number;
  notes?: string;
}

const formatRupiahNumber = (val: number): string => {
  if (!val && val !== 0) return "";
  return Math.round(val).toLocaleString("id-ID");
};

const parseRupiahNumber = (str: string): number => {
  if (!str) return 0;
  const cleaned = str.replace(/[^\d]/g, "");
  return Number(cleaned) || 0;
};

const EMPTY_ACCOUNTS: any[] = [];
const EMPTY_BANKS: any[] = [];
const EMPTY_RETURNS: any[] = [];

export default function NewSupplierPaymentPage() {
  const router = useRouter();
  const goBack = useGoBack("/purchasing/payments");
  const queryClient = useQueryClient();

  // Modals
  const [isSupplierModalOpen, setIsSupplierModalOpen] = useState(false);

  // Penyelesaian retur via checklist (retur + hutang), key = return id
  const [returnSettle, setReturnSettle] = useState<Record<string, ReturnSettleChoice>>({});
  const hoverTip = useHoverTooltip();
  const [itemsReturnId, setItemsReturnId] = useState<string | null>(null);

  // Header State matching Screenshot 7
  const [paymentNo, setPaymentNo] = useState("Auto");
  // Tanggal bayar (YYYY-MM-DD): default hari ini, boleh dimundurkan untuk pembayaran yang telat dicatat
  const todayIso = (() => {
    const now = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
  })();
  const [paymentDate, setPaymentDate] = useState(todayIso);

  const [selectedSupplier, setSelectedSupplier] = useState<any>(null);
  const [checkNo, setCheckNo] = useState("");
  const [paymentMethod, setPaymentMethod] = useState("TUNAI");
  const [selectedAccountId, setSelectedAccountId] = useState("");
  const [notes, setNotes] = useState("");
  const [isLunas, setIsLunas] = useState(true);

  // Rows state
  const [rows, setRows] = useState<DebtRow[]>([]);
  const [selectedRowIndex, setSelectedRowIndex] = useState<number | null>(null);

  // Queries: Cash & Bank Accounts (Real Operational Accounts)
  const { data: cashAccounts = EMPTY_ACCOUNTS } = useQuery({
    queryKey: ["cash-bank-accounts"],
    queryFn: async () => {
      const res = await api.get("/accounting/accounts");
      const list = res.data?.data || [];
      return list.filter(
        (a: any) =>
          !a.is_header &&
          (a.subtype === "CASH_BANK" || (a.code && a.code.startsWith("1-11")))
      );
    },
  });

  const { data: banks = EMPTY_BANKS } = useQuery({
    queryKey: ["banks"],
    queryFn: async () => {
      const res = await api.get("/banks");
      return res.data?.data || [];
    },
  });

  // Fetch Unpaid Invoices strictly for Approved Purchases with remaining debt
  const { data: unpaidDebts, isLoading: isLoadingInvoices } = useQuery({
    queryKey: ["unpaid-debts-all", selectedSupplier?.id],
    enabled: !!selectedSupplier?.id,
    queryFn: async () => {
      const res = await api.get(
        `/purchases?supplier_id=${selectedSupplier.id}&has_debt=true`
      );
      const pList = (res.data?.data || []).filter(
        (p: any) =>
          String(p.supplier_id) === String(selectedSupplier.id) &&
          Number(p.remaining_amount) > 0 &&
          (p.is_verified === true || p.verification_status === "APPROVED")
      );

      const mappedPurchases: DebtRow[] = pList.map((inv: any) => {
        const sisa = Number(inv.remaining_amount) || 0;
        return {
          id: "purchase-" + inv.id,
          source_type: "PURCHASE",
          purchase_id: inv.id,
          invoice_no: inv.invoice_no,
          pbf_invoice_no: inv.pbf_invoice_no || "-",
          date: inv.date,
          due_date: inv.due_date || inv.date,
          total_amount: Number(inv.total_amount) || sisa,
          paid_amount: Number(inv.paid_amount) || 0,
          remaining_amount: sisa,
          discount: 0,
          total: sisa,
          is_pay: false,
          pay_amount: 0,
          notes: inv.notes || "",
        };
      });

      return mappedPurchases;
    },
  });

  // Fetch Pending Purchase Returns for this supplier (status=SELESAI, settlement_status=PENDING)
  const { data: pendingReturns = EMPTY_RETURNS } = useQuery({
    queryKey: ["pending-returns-settlement", selectedSupplier?.id],
    enabled: !!selectedSupplier?.id,
    queryFn: async () => {
      const res = await api.get(
        `/purchases/returns?supplier_id=${selectedSupplier.id}&status=SELESAI&settlement_status=PENDING`
      );
      return res.data?.data || [];
    },
  });

  // Populate rows from unpaid invoices & POs safely without infinite render cycles
  useEffect(() => {
    if (!selectedSupplier?.id) {
      setRows((prev) => (prev.length > 0 ? [] : prev));
      setSelectedRowIndex((prev) => (prev !== null ? null : prev));
      return;
    }

    if (unpaidDebts && unpaidDebts.length > 0) {
      setRows(unpaidDebts);
      setSelectedRowIndex(0);
    } else {
      setRows((prev) => (prev.length > 0 ? [] : prev));
      setSelectedRowIndex((prev) => (prev !== null ? null : prev));
    }
  }, [selectedSupplier?.id, unpaidDebts]);

  // ===== Penyelesaian Retur (Potong Hutang / Masuk Kas) via checklist =====
  const hideTooltip = hoverTip.hide;

  // Reset pilihan retur saat supplier berganti
  useEffect(() => {
    setReturnSettle({});
    hideTooltip();
  }, [selectedSupplier?.id, hideTooltip]);

  /** Sisa nilai retur yang masih bisa dipakai (retur boleh dipakai bertahap di beberapa pembayaran). */
  const retAmount = (ret: any) =>
    ret.settle_remaining !== undefined && ret.settle_remaining !== null
      ? Number(ret.settle_remaining) || 0
      : Number(ret.total_amount) || 0;
  /** Nilai retur yang dipakai di pembayaran ini: dipotongkan ke hutang, atau seluruh sisa bila masuk kas. */
  const retUsed = (ret: any) => {
    const s = returnSettle[ret.id];
    if (!s?.checked) return 0;
    return s.allocs.length > 0 ? sumAllocs(s) : retAmount(ret);
  };

  // Total potongan retur per faktur (hanya retur yang dicentang & dipasangkan)
  const returnCutMap = useMemo(() => {
    const map: Record<string, number> = {};
    pendingReturns.forEach((ret: any) => {
      const s = returnSettle[ret.id];
      if (!s?.checked) return;
      s.allocs.forEach((a) => {
        map[a.target_id] = (map[a.target_id] || 0) + a.amount;
      });
    });
    return map;
  }, [pendingReturns, returnSettle]);

  const getCut = (r: DebtRow) => (r.purchase_id ? returnCutMap[String(r.purchase_id)] || 0 : 0);
  const getMaxPay = (r: DebtRow, disc: number = Number(r.discount) || 0) =>
    Math.max(0, r.remaining_amount - disc - getCut(r));
  /** Sisa hutang yang masih bisa dipotong retur lain. */
  const getAvailable = (r: DebtRow) => getMaxPay(r);

  // Saat retur memotong faktur, batasi Pot & Jml Bayar agar tidak melebihi sisa hutang setelah retur
  useEffect(() => {
    setRows((prev) => {
      let changed = false;
      const next = prev.map((r) => {
        const cut = r.purchase_id ? returnCutMap[String(r.purchase_id)] || 0 : 0;
        const disc = Math.min(Number(r.discount) || 0, Math.max(0, r.remaining_amount - cut));
        const maxPay = Math.max(0, r.remaining_amount - disc - cut);
        const pay = Math.min(r.pay_amount, maxPay);
        if (disc === r.discount && pay === r.pay_amount) return r;
        changed = true;
        return {
          ...r,
          discount: disc,
          total: Math.max(0, r.remaining_amount - disc),
          pay_amount: pay,
        };
      });
      return changed ? next : prev;
    });
  }, [returnCutMap]);

  const checkedReturns = pendingReturns.filter((ret: any) => returnSettle[ret.id]?.checked);
  /** Sisa nilai retur yang belum dipasangkan ke hutang. */
  const retRemaining = (ret: any) => Math.max(0, retAmount(ret) - sumAllocs(returnSettle[ret.id]));
  /** Retur dicentang yang nilainya belum terpenuhi seluruhnya oleh hutang. */
  const unpairedReturns = checkedReturns.filter((ret: any) => retRemaining(ret) > EPS);
  const checkedDebts = rows.filter((r) => r.is_pay && r.purchase_id);

  /** Hutang bisa dicentang bila tidak ada retur yang menunggu, atau masih punya sisa untuk dipotong retur. */
  const canCheckDebt = (r: DebtRow) =>
    r.is_pay || unpairedReturns.length === 0 || getAvailable(r) > EPS;

  /** Faktur yang ikut tercentang hanya karena retur (tanpa bayar/pot) dilepas bila returnya dilepas. */
  const releaseDebtIfEmpty = (debtId: string) => {
    setRows((prev) =>
      prev.map((r) =>
        String(r.purchase_id) === debtId && r.is_pay && !(r.pay_amount > 0) && !(Number(r.discount) > 0)
          ? { ...r, is_pay: false }
          : r
      )
    );
  };

  /**
   * Checklist retur: nilai retur dibagi ke hutang yang sudah dicentang (boleh lebih dari satu faktur,
   * faktur asal retur didahulukan). Bila belum cukup, centang hutang lain untuk melengkapi.
   * Bila tidak ada hutang dicentang → kas.
   */
  const handleToggleReturn = (ret: any) => {
    const current = returnSettle[ret.id] || EMPTY_RETURN_CHOICE;
    if (current.checked) {
      setReturnSettle((prev) => ({ ...prev, [ret.id]: EMPTY_RETURN_CHOICE }));
      current.allocs.forEach((a) => {
        const otherCut = (returnCutMap[a.target_id] || 0) - a.amount;
        if (otherCut <= EPS) releaseDebtIfEmpty(a.target_id);
      });
      return;
    }
    let need = retAmount(ret);
    const ordered = [
      ...checkedDebts.filter((r) => String(r.purchase_id) === String(ret.purchase_id || "")),
      ...checkedDebts.filter((r) => String(r.purchase_id) !== String(ret.purchase_id || "")),
    ];
    let allocs: ReturnAlloc[] = [];
    for (const r of ordered) {
      if (need <= EPS) break;
      const take = Math.min(getAvailable(r), need);
      if (take <= EPS) continue;
      allocs = addAlloc(allocs, String(r.purchase_id), take);
      need -= take;
    }
    setReturnSettle((prev) => ({ ...prev, [ret.id]: { checked: true, allocs } }));
    // Hutang dibayar dengan retur → bayar kas di faktur itu menjadi 0 (Total Bayar = nilai retur)
    const targetIds = new Set(allocs.map((a) => a.target_id));
    if (targetIds.size > 0) {
      setRows((prev) => prev.map((r) => (targetIds.has(String(r.purchase_id)) ? { ...r, pay_amount: 0 } : r)));
    }
  };

  const returnSummary = useMemo(() => {
    let cut = 0;
    let cash = 0;
    let count = 0;
    let pending = 0;
    pendingReturns.forEach((ret: any) => {
      const s = returnSettle[ret.id];
      if (!s?.checked) return;
      count += 1;
      const amount = retAmount(ret);
      if (s.allocs.length > 0) {
        const allocated = sumAllocs(s);
        cut += allocated;
        pending += Math.max(0, amount - allocated);
      } else cash += amount;
    });
    return { cut, cash, count, pending };
  }, [pendingReturns, returnSettle]);

  // Handle Pay All or Pay Row (Fill Full Payment)
  const handleAutoPaySelectedRow = () => {
    setRows((prev) => {
      if (prev.length === 0) return prev;
      const copy = [...prev];
      if (selectedRowIndex !== null && copy[selectedRowIndex]) {
        const target = copy[selectedRowIndex];
        if (!canCheckDebt(target)) return prev;
        const maxPay = getMaxPay(target);
        copy[selectedRowIndex] = {
          ...target,
          is_pay: maxPay > 0 || getCut(target) > 0,
          pay_amount: maxPay,
          total: Math.max(0, target.remaining_amount - target.discount),
        };
      } else {
        return copy.map((r) => {
          if (!canCheckDebt(r)) return r;
          const maxPay = getMaxPay(r);
          return {
            ...r,
            is_pay: maxPay > 0 || getCut(r) > 0,
            pay_amount: maxPay,
            total: Math.max(0, r.remaining_amount - r.discount),
          };
        });
      }
      return copy;
    });
  };

  const handleRowDiscountChange = (index: number, disc: number) => {
    setRows((prev) => {
      const copy = [...prev];
      const r = copy[index];
      const newDisc = Math.min(Math.max(0, disc), Math.max(0, r.remaining_amount - getCut(r)));
      const maxPay = getMaxPay(r, newDisc);
      // Faktur yang dibayar retur tidak diisi otomatis bayar kas
      const newPay = r.is_pay && getCut(r) === 0 ? maxPay : Math.min(r.pay_amount, maxPay);
      copy[index] = {
        ...r,
        discount: newDisc,
        total: Math.max(0, r.remaining_amount - newDisc),
        pay_amount: newPay,
      };
      return copy;
    });
  };

  const handleRowPayAmountChange = (index: number, amount: number) => {
    const r = rows[index];
    if (!r || !canCheckDebt(r)) return;
    setRows((prev) => {
      const copy = [...prev];
      const row = copy[index];
      const safeAmount = Math.min(amount, getMaxPay(row));
      copy[index] = {
        ...row,
        pay_amount: safeAmount,
        // Faktur yang dipotong retur tetap tercentang walau Jml Bayar diisi 0
        is_pay: safeAmount > 0 || getCut(row) > 0,
      };
      return copy;
    });
  };

  /**
   * Lepas potongan retur dari faktur — retur tetap dicentang. Bila tidak tersisa potongan ke hutang
   * lain, retur beralih ke kas; bila masih ada, retur menunggu hutang lain untuk melengkapi.
   */
  const unpairReturnsFromDebt = (debtId: string) => {
    setReturnSettle((prev) => {
      let changed = false;
      const next = { ...prev };
      Object.keys(next).forEach((k) => {
        if (next[k].allocs.some((a) => a.target_id === debtId)) {
          next[k] = { ...next[k], allocs: next[k].allocs.filter((a) => a.target_id !== debtId) };
          changed = true;
        }
      });
      return changed ? next : prev;
    });
  };

  /**
   * Checklist faktur hutang.
   * - Ada retur dicentang yang belum dipasangkan → retur dipasangkan ke faktur ini (bayar kas 0).
   * - Tidak ada → bayar penuh sisa hutang seperti biasa.
   */
  const handleToggleRowPay = (index: number) => {
    const r = rows[index];
    if (!r) return;
    const debtId = r.purchase_id ? String(r.purchase_id) : "";

    if (r.is_pay) {
      setRows((prev) => prev.map((x, i) => (i === index ? { ...x, is_pay: false, pay_amount: 0 } : x)));
      if (debtId) unpairReturnsFromDebt(debtId);
      return;
    }
    if (!canCheckDebt(r)) return;

    // Sisa nilai retur yang menunggu dipotongkan ke faktur ini (boleh sebagian)
    const takes: { id: string; amount: number }[] = [];
    if (debtId) {
      let available = getAvailable(r);
      unpairedReturns.forEach((ret: any) => {
        const take = Math.min(available, retRemaining(ret));
        if (take > EPS) {
          available -= take;
          takes.push({ id: ret.id, amount: take });
        }
      });
    }
    const pairedIds = takes.map((t) => t.id);
    if (takes.length > 0) {
      setReturnSettle((prev) => {
        const next = { ...prev };
        takes.forEach((t) => {
          const cur = next[t.id] || EMPTY_RETURN_CHOICE;
          next[t.id] = { checked: true, allocs: addAlloc(cur.allocs, debtId, t.amount) };
        });
        return next;
      });
    }
    const payAmount = pairedIds.length > 0 ? 0 : getMaxPay(r);
    setRows((prev) => prev.map((x, i) => (i === index ? { ...x, is_pay: true, pay_amount: payAmount } : x)));
  };

  const handleDeleteSelectedRow = () => {
    if (selectedRowIndex === null || !rows[selectedRowIndex]) return;
    const removedId = rows[selectedRowIndex].purchase_id
      ? String(rows[selectedRowIndex].purchase_id)
      : "";
    setRows((prev) => prev.filter((_, i) => i !== selectedRowIndex));
    setSelectedRowIndex(null);
    if (removedId) unpairReturnsFromDebt(removedId);
  };

  // Totals
  const totalDiscount = useMemo(() => {
    return rows.reduce((sum, r) => sum + (r.is_pay ? Number(r.discount) || 0 : 0), 0);
  }, [rows]);

  /** Bayar kas ke faktur hutang (dikirim ke endpoint pembayaran). */
  const totalCashPayment = useMemo(() => {
    return rows.reduce((sum, r) => sum + (r.is_pay ? Number(r.pay_amount) || 0 : 0), 0);
  }, [rows]);

  /** Total Bayar = bayar kas + nilai retur yang dicentang. Retur + hutang dicentang → bayar kas 0, jadi = nilai retur. */
  const totalPayment = totalCashPayment + returnSummary.cut + returnSummary.cash;

  // Reset form (+ Tambah)
  const handleResetForm = () => {
    if (totalPayment > 0 && !confirm("Kosongkan form untuk membuat pembayaran baru?")) {
      return;
    }
    setPaymentNo("Auto");
    setSelectedSupplier(null);
    setCheckNo("");
    setNotes("");
    setRows([]);
    setSelectedRowIndex(null);
    setReturnSettle({});
    hoverTip.hide();
  };

  // ===== Konfirmasi sebelum simpan =====
  const [showConfirm, setShowConfirm] = useState(false);

  const getActiveRows = () =>
    rows.filter((r) => r.is_pay && (r.pay_amount > 0 || Number(r.discount) > 0));
  const getReturnsToSettle = () =>
    pendingReturns.filter((ret: any) => returnSettle[ret.id]?.checked);
  const accountLabel = (id: string) => {
    const a = cashAccounts.find((x: any) => String(x.id) === String(id));
    return a ? `${a.code} - ${a.name}` : "";
  };

  /** Kembalikan pesan error bila data belum valid, atau null bila siap dikonfirmasi. */
  const validateBeforeSave = (): string | null => {
    if (!selectedSupplier?.id) return "Pilih supplier terlebih dahulu.";
    const activeRows = getActiveRows();
    const returnsToSettle = getReturnsToSettle();
    if (activeRows.length === 0 && returnsToSettle.length === 0) {
      return "Centang setidaknya satu faktur hutang atau retur yang akan diproses.";
    }
    if (activeRows.length > 0 && !selectedAccountId) {
      return "Pilih Kode Akun (Kas / Bank) pembayaran terlebih dahulu.";
    }
    for (const ret of returnsToSettle) {
      const s = returnSettle[ret.id];
      if (s.allocs.length > 0) {
        for (const a of s.allocs) {
          const debt = rows.find((r) => String(r.purchase_id) === a.target_id);
          if (!debt) return `Faktur hutang untuk retur ${ret.return_no} tidak ada di daftar.`;
          if (!debt.is_pay) return `Faktur ${debt.invoice_no} untuk retur ${ret.return_no} belum dicentang.`;
        }
        // Retur lebih besar dari hutang yang dipilih → sisanya tetap tersimpan & muncul lagi di pembayaran berikutnya
      } else if (!selectedAccountId) {
        return `Retur ${ret.return_no} tidak dipasangkan ke hutang, dananya masuk ke akun kas: pilih Kode Akun (Kas / Bank) di header terlebih dahulu.`;
      }
    }
    for (const r of rows) {
      const cut = getCut(r);
      const used = cut + (r.is_pay ? (Number(r.pay_amount) || 0) + (Number(r.discount) || 0) : 0);
      if (cut > 0 && used > r.remaining_amount + 0.01) {
        return `Total potongan retur + pembayaran faktur ${r.invoice_no} melebihi sisa hutang (${formatCurrency(r.remaining_amount)}).`;
      }
    }
    return null;
  };

  const handleRequestSave = () => {
    const err = validateBeforeSave();
    if (err) {
      alert(err);
      return;
    }
    setShowConfirm(true);
  };

  const confirmDebtLines: ConfirmDebtLine[] = showConfirm
    ? rows
        .filter((r) => r.is_pay && (getCut(r) > 0 || r.pay_amount > 0 || Number(r.discount) > 0))
        .map((r) => ({
          invoice_no: r.invoice_no,
          ref_no: r.pbf_invoice_no,
          remaining: r.remaining_amount,
          return_cut: getCut(r),
          return_nos: pendingReturns
            .filter((ret: any) => {
              const s = returnSettle[ret.id];
              return s?.checked && s.allocs.some((a) => a.target_id === String(r.purchase_id));
            })
            .map((ret: any) => ret.return_no),
          discount: Number(r.discount) || 0,
          pay: Number(r.pay_amount) || 0,
        }))
    : [];

  const confirmReturnLines: ConfirmReturnLine[] = showConfirm
    ? getReturnsToSettle().map((ret: any) => {
        const s = returnSettle[ret.id];
        const parts = s.allocs.map((a) => {
          const debt = rows.find((r) => String(r.purchase_id) === a.target_id);
          const inv = debt?.invoice_no || "-";
          return s.allocs.length > 1 ? `${inv} (${formatCurrency(a.amount)})` : inv;
        });
        return {
          return_no: ret.return_no,
          amount: retUsed(ret),
          remaining_after: Math.max(0, retAmount(ret) - retUsed(ret)),
          target_invoice_no: parts.length > 0 ? parts.join(", ") : undefined,
          cash_account_label: parts.length > 0 ? undefined : accountLabel(selectedAccountId),
        };
      })
    : [];

  // Mutation to save payment
  const saveMutation = useMutation({
    mutationFn: async () => {
      const validationError = validateBeforeSave();
      if (validationError) throw new Error(validationError);
      const activeRows = getActiveRows();
      const returnsToSettle = getReturnsToSettle();
      const settled: string[] = returnsToSettle.map((ret: any) => {
        const sisa = retAmount(ret) - retUsed(ret);
        return sisa > 0.01 ? `${ret.return_no} (dipakai ${formatCurrency(retUsed(ret))}, sisa ${formatCurrency(sisa)} tetap di list retur)` : ret.return_no;
      });

      const linkedBank = banks.find((b: any) => b.account_id === selectedAccountId);

      const payload = {
        supplier_id: selectedSupplier.id,
        account_id: selectedAccountId || undefined,
        bank_id: linkedBank?.id || undefined,
        payment_method: paymentMethod,
        date: paymentDate,
        check_no: checkNo,
        notes: notes || "Pembayaran Utang Usaha",
        allocations: activeRows.map((r) => ({
          purchase_id: r.purchase_id || undefined,
          purchase_order_id: r.purchase_order_id || undefined,
          amount_paid: r.pay_amount,
          discount: Number(r.discount) || 0,
        })),
        items: activeRows.map((r) => ({
          purchase_id: r.purchase_id || undefined,
          purchase_order_id: r.purchase_order_id || undefined,
          amount: r.pay_amount,
          discount: Number(r.discount) || 0,
        })),
        // Retur diselesaikan dalam transaksi yang sama → tercatat di daftar pembayaran hutang
        returns: returnsToSettle.map((ret: any) => {
          const s = returnSettle[ret.id];
          return s.allocs.length > 0
            ? {
                return_id: ret.id,
                settlement_type: "POTONG_HUTANG",
                purchase_id: s.allocs[0].target_id,
                cuts: s.allocs.map((a) => ({ purchase_id: a.target_id, amount: a.amount })),
              }
            : { return_id: ret.id, settlement_type: "KEMBALI_DANA_KAS" };
        }),
      };

      const res = await api.post("/purchases/payments", payload);
      return { ...res, settled };
    },
    onSuccess: (res: any) => {
      setShowConfirm(false);
      invalidatePaymentQueries();
      const paymentNo = res.data?.data?.payment_no;
      const parts: string[] = [];
      if (paymentNo) parts.push(`Pembayaran Hutang berhasil disimpan dengan No: ${paymentNo}`);
      if (res.settled?.length) parts.push(`Retur diselesaikan: ${res.settled.join(", ")}`);
      alert(parts.join("\n") || "Berhasil disimpan.");
      router.push("/purchasing/payments");
    },
    onError: (err: any) => {
      // Pembayaran & retur disimpan dalam satu transaksi — muat ulang data agar tampilan sinkron
      setShowConfirm(false);
      invalidatePaymentQueries();
      alert("Gagal mencatat pembayaran: " + (err.response?.data?.message || err.message));
    },
  });

  function invalidatePaymentQueries() {
    queryClient.invalidateQueries({ queryKey: ["supplier-payments"] });
    queryClient.invalidateQueries({ queryKey: ["purchases"] });
    queryClient.invalidateQueries({ queryKey: ["purchase-orders"] });
    queryClient.invalidateQueries({ queryKey: ["unpaid-debts-all"] });
    queryClient.invalidateQueries({ queryKey: ["pending-returns-settlement"] });
    queryClient.invalidateQueries({ queryKey: ["purchase-returns"] });
    queryClient.invalidateQueries({ queryKey: ["bg-checks"] });
    queryClient.invalidateQueries({ queryKey: ["journals"] });
    queryClient.invalidateQueries({ queryKey: ["accounts"] });
    queryClient.invalidateQueries({ queryKey: ["cash-transactions"] });
  }

  return (
    <div className="bg-white border border-slate-200 rounded-lg p-1.5 sm:p-2 flex flex-col h-full min-h-0 text-xs select-none gap-1 overflow-y-auto md:overflow-hidden">
      {/* 1. Header: [< Bayar Hutang Baru] + Context */}
      <div className="flex flex-wrap items-center justify-between border-b border-slate-200 pb-1 gap-1 shrink-0">
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={goBack}
            className="p-1 hover:bg-slate-100 rounded text-slate-600 transition flex items-center gap-1"
            title="Kembali ke Daftar Pembayaran"
          >
            <ChevronLeft className="w-4 h-4 text-emerald-600" />
            <span className="text-[11px] font-semibold text-emerald-700 hover:underline">
              Daftar Pembayaran
            </span>
          </button>
          <span className="text-slate-300">/</span>
          <h1 className="text-xs sm:text-sm font-bold text-slate-800 tracking-tight">
            Bayar Hutang Baru
          </h1>
        </div>

        {/* User context badge */}
        <div className="flex items-center gap-2 text-[11px] text-slate-600">
          <span className="font-semibold text-slate-700">APOTEK BERKAT PURNAMA [UTAMA]</span>
          <span className="w-4 h-4 rounded-full bg-rose-600 text-white font-bold flex items-center justify-center text-[9px]">
            33
          </span>
          <div className="flex items-center gap-1 bg-emerald-100 text-emerald-800 px-1.5 py-0.5 rounded-full font-bold text-[10px]">
            <span className="w-3.5 h-3.5 rounded-full bg-emerald-600 text-white flex items-center justify-center text-[9px]">
              A
            </span>
            <span>ADMIN2</span>
          </div>
        </div>
      </div>

      {/* 2. Top Header Form matching Screenshot 7 (2 Rows) */}
      <div className="grid grid-cols-1 md:grid-cols-12 gap-1.5 shrink-0 bg-slate-50/40 p-1 rounded border border-slate-200/80 text-[11px]">
        {/* ROW 1: No Transaksi (col-3) | Tanggal (col-3) | Supplier (col-4) | Nomor (col-2) */}
        <div className="md:col-span-3">
          <label className="block text-slate-600 text-[10px] mb-0.5 font-medium">
            No Transaksi :
          </label>
          <div className="w-full h-6 px-2 flex items-center border border-dashed border-slate-300 rounded bg-white text-slate-800 font-mono text-[11px]">
            {paymentNo}
          </div>
        </div>

        <div className="md:col-span-3">
          <label className="block text-slate-600 text-[10px] mb-0.5 font-medium">Tanggal :</label>
          <input
            type="date"
            value={paymentDate}
            max={todayIso}
            onChange={(e) => setPaymentDate(e.target.value || todayIso)}
            className="w-full h-6 px-2 border border-slate-300 rounded bg-white text-slate-800 font-mono text-[11px] focus:outline-none focus:border-sky-500"
          />
        </div>

        <div className="md:col-span-4">
          <label className="block text-slate-600 text-[10px] mb-0.5 font-medium">Supplier :</label>
          <div className="flex gap-1">
            <div
              onClick={() => setIsSupplierModalOpen(true)}
              className="flex-1 h-6 px-2 flex items-center border border-slate-300 rounded bg-white text-slate-800 text-[11px] cursor-pointer hover:border-sky-500 truncate"
            >
              {selectedSupplier ? (
                <span className="font-semibold text-slate-900">
                  {selectedSupplier.code} - {selectedSupplier.name}
                </span>
              ) : (
                <span className="text-slate-400">Select...</span>
              )}
            </div>
            <button
              type="button"
              onClick={() => setIsSupplierModalOpen(true)}
              className="h-6 w-6 border border-slate-300 rounded bg-white hover:bg-slate-100 flex items-center justify-center text-slate-600 shrink-0"
              title="Cari Supplier"
            >
              <Search className="w-3 h-3" />
            </button>
          </div>
        </div>

        <div className="md:col-span-2">
          <label className="block text-slate-600 text-[10px] mb-0.5 font-medium">Nomor :</label>
          <input
            type="text"
            value={checkNo}
            onChange={(e) => setCheckNo(e.target.value)}
            placeholder="No Cek/BG/Bukti..."
            className="w-full h-6 px-2 py-0 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-sky-500 font-mono"
          />
        </div>

        {/* ROW 2: Cara Bayar (col-6) | Kode Akun (col-6) */}
        <div className="md:col-span-6">
          <label className="block text-slate-600 text-[10px] mb-0.5 font-medium">
            Cara Bayar :
          </label>
          <select
            value={paymentMethod}
            onChange={(e) => setPaymentMethod(e.target.value)}
            className="w-full h-6 px-1.5 border border-slate-300 rounded text-[11px] bg-white focus:outline-none focus:border-sky-500 cursor-pointer"
          >
            <option value="TUNAI">Tunai</option>
            <option value="TRANSFER">Transfer Bank</option>
            <option value="CEK_BG">BG / Cek</option>
          </select>
        </div>

        <div className="md:col-span-6">
          <label className="block text-slate-600 text-[10px] mb-0.5 font-medium">
            Kode Akun :
          </label>
          <SearchableAccountSelect
            accounts={cashAccounts}
            value={selectedAccountId}
            onChange={(val) => setSelectedAccountId(val)}
            placeholder="-- Pilih / Cari Akun Pembayaran (Kas / Bank) --"
          />
        </div>
      </div>

      {/* 3. Main Debt Allocation Table matching Screenshot 7 */}
      {/* Columns: No Baris | No Transaksi | Tanggal | Tanggal JT | Sisa | Pot | Total | Bayar | Jml Bayar | Status */}
      <div className="flex-1 border border-slate-300 rounded bg-white overflow-hidden flex flex-col min-h-[220px]">
        <div className="flex-1 overflow-auto">
          <table className="w-full text-[11px] text-left border-collapse whitespace-nowrap">
            <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10">
              <tr>
                <th className="py-1 px-1.5 text-center w-10 border-r border-slate-200">No Baris</th>
                <th className="py-1 px-2 border-r border-slate-200">No Transaksi</th>
                <th className="py-1 px-2 border-r border-slate-200 bg-sky-50 text-sky-900 font-bold">No. Faktur Supplier</th>
                <th className="py-1 px-2 border-r border-slate-200">Tanggal</th>
                <th className="py-1 px-2 border-r border-slate-200">Tanggal JT</th>
                <th className="py-1 px-2 text-right border-r border-slate-200">Jumlah Hutang (Sisa)</th>
                <th className="py-1 px-2 text-right border-r border-slate-200">Pot</th>
                <th className="py-1 px-2 text-right border-r border-slate-200">Total Tagihan</th>
                <th className="py-1 px-2 text-center border-r border-slate-200">Aksi Bayar</th>
                <th className="py-1 px-2 text-right border-r border-slate-200">Jml Bayar (Rp)</th>
                <th className="py-1 px-2 text-center">Status Pelunasan</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 bg-white text-slate-800">
              {isLoadingInvoices ? (
                <tr>
                  <td colSpan={11} className="py-16 text-center text-slate-400">
                    Memuat daftar faktur &amp; tagihan PO hutang supplier...
                  </td>
                </tr>
              ) : rows.length === 0 && pendingReturns.length === 0 ? (
                <tr>
                  <td colSpan={11} className="py-16 text-center text-slate-400">
                    {selectedSupplier
                      ? "Tidak ada tagihan hutang atau retur yang belum diselesaikan untuk supplier ini."
                      : "Pilih Supplier di atas untuk menampilkan daftar tagihan hutang."}
                  </td>
                </tr>
              ) : (
                <>
                  {rows.map((r, idx) => {
                  const isSelected = selectedRowIndex === idx;
                  const cut = getCut(r);
                  const effTotal = Math.max(0, r.total - cut);
                  const blocked = !canCheckDebt(r);
                  return (
                    <tr
                      key={r.id || idx}
                      onClick={() => setSelectedRowIndex(idx)}
                      onMouseEnter={(e) => (blocked ? hoverTip.show(`debt-${r.id}`, e.currentTarget) : hoverTip.hide())}
                      onMouseLeave={hoverTip.hide}
                      className={`cursor-pointer transition hover:bg-sky-50/60 ${
                        isSelected ? "bg-sky-100/70 font-semibold text-sky-900" : ""
                      } ${blocked ? "opacity-50" : ""}`}
                    >
                      <td className="py-1 px-1.5 text-center text-slate-500 border-r border-slate-200">
                        {idx + 1}
                      </td>
                      <td className="py-1 px-2 border-r border-slate-200 whitespace-nowrap">
                        <span
                          className={`inline-block px-1.5 py-0.2 rounded text-[9.5px] font-bold mr-1 ${
                            r.source_type === "ORDER"
                              ? "bg-indigo-100 text-indigo-800 border border-indigo-200"
                              : "bg-emerald-100 text-emerald-800 border border-emerald-200"
                          }`}
                        >
                          {r.source_type === "ORDER" ? "PO" : "Faktur"}
                        </span>
                        <span className="font-mono font-medium">{r.invoice_no}</span>
                      </td>
                      <td className="py-1 px-2 whitespace-nowrap border-r border-slate-200 font-mono text-slate-800 bg-sky-50/30">
                        {r.pbf_invoice_no || "-"}
                      </td>
                      <td className="py-1 px-2 whitespace-nowrap border-r border-slate-200 text-slate-600">
                        {formatDate(r.date)}
                      </td>
                      <td className="py-1 px-2 whitespace-nowrap border-r border-slate-200 text-slate-600">
                        {formatDate(r.due_date)}
                      </td>
                      <td className="py-1 px-2 text-right font-mono font-bold text-rose-700 border-r border-slate-200" title="Jumlah Sisa Hutang">
                        {formatCurrency(r.remaining_amount)}
                        {cut > 0 && (
                          <div
                            className="text-[9.5px] font-semibold text-amber-700"
                            title="Dipotong oleh retur yang dicentang"
                          >
                            − Retur {formatCurrency(cut)}
                          </div>
                        )}
                      </td>
                      <td className="py-0.5 px-1 text-right border-r border-slate-200">
                        <input
                          type="text"
                          value={r.discount ? formatRupiahNumber(r.discount) : ""}
                          placeholder="0"
                          onChange={(e) =>
                            handleRowDiscountChange(idx, parseRupiahNumber(e.target.value))
                          }
                          onClick={(e) => e.stopPropagation()}
                          className="w-20 h-5 px-1 py-0 border border-slate-300 rounded text-right text-[11px] font-mono bg-white focus:outline-none focus:border-sky-500"
                        />
                      </td>
                      <td className="py-1 px-2 text-right font-mono font-semibold text-slate-900 border-r border-slate-200">
                        {formatCurrency(effTotal)}
                      </td>
                      <td className="py-1 px-1.5 text-center border-r border-slate-200">
                        <div className="flex items-center justify-center gap-1">
                          <input
                            type="checkbox"
                            checked={r.is_pay}
                            disabled={blocked}
                            onChange={() => handleToggleRowPay(idx)}
                            onClick={(e) => e.stopPropagation()}
                            className="w-3.5 h-3.5 rounded text-emerald-600 border-slate-300 cursor-pointer disabled:cursor-not-allowed"
                          />
                          <button
                            type="button"
                            disabled={blocked}
                            onClick={(e) => {
                              e.stopPropagation();
                              handleRowPayAmountChange(idx, getMaxPay(r));
                            }}
                            className="px-1.5 py-0.5 rounded text-[9.5px] font-bold bg-emerald-50 hover:bg-emerald-100 text-emerald-700 border border-emerald-300 disabled:cursor-not-allowed"
                            title="Bayar Lunas Baris Ini"
                          >
                            Bayar
                          </button>
                        </div>
                      </td>
                      <td className="py-0.5 px-1 text-right border-r border-slate-200">
                        <input
                          type="text"
                          value={r.pay_amount ? formatRupiahNumber(r.pay_amount) : ""}
                          placeholder="0"
                          disabled={blocked}
                          onChange={(e) =>
                            handleRowPayAmountChange(idx, parseRupiahNumber(e.target.value))
                          }
                          onClick={(e) => e.stopPropagation()}
                          className="w-24 h-5 px-1.5 py-0 border border-slate-300 rounded text-right text-[11px] font-mono font-bold text-emerald-700 bg-white focus:outline-none focus:border-sky-500 disabled:bg-slate-100"
                        />
                      </td>
                      <td className="py-1 px-2 text-center whitespace-nowrap">
                        {cut > 0 && effTotal <= 0.01 ? (
                          <span className="inline-block px-1.5 py-0.2 rounded text-[9.5px] font-bold bg-emerald-100 text-emerald-800 border border-emerald-300">
                            Lunas via Retur
                          </span>
                        ) : r.pay_amount >= effTotal && effTotal > 0 ? (
                          <span className="inline-block px-1.5 py-0.2 rounded text-[9.5px] font-bold bg-emerald-100 text-emerald-800 border border-emerald-300">
                            Langsung Lunas
                          </span>
                        ) : r.pay_amount > 0 ? (
                          <span
                            className="inline-block px-1.5 py-0.2 rounded text-[9.5px] font-bold bg-amber-100 text-amber-800 border border-amber-300"
                            title={`Sisa: ${formatCurrency(effTotal - r.pay_amount)}`}
                          >
                            Belum Lunas (Sisa: {formatCurrency(effTotal - r.pay_amount)})
                          </span>
                        ) : cut > 0 ? (
                          <span className="inline-block px-1.5 py-0.2 rounded text-[9.5px] font-bold bg-amber-50 text-amber-800 border border-amber-200">
                            Dipotong Retur (Sisa: {formatCurrency(effTotal)})
                          </span>
                        ) : (
                          <span className="inline-block px-1.5 py-0.2 rounded text-[9.5px] text-slate-400">
                            Belum Dibayar
                          </span>
                        )}
                      </td>
                    </tr>
                  );
                })}
                  {pendingReturns.map((ret: any, rIdx: number) => {
                    const s = returnSettle[ret.id] || EMPTY_RETURN_CHOICE;
                    const targetNos = s.allocs.map(
                      (a) => rows.find((r) => String(r.purchase_id) === a.target_id)?.invoice_no || "-"
                    );
                    const shortBy = s.allocs.length > 0 ? retRemaining(ret) : 0;
                    const cashAcc = cashAccounts.find((a: any) => String(a.id) === String(selectedAccountId));
                    const blocked = false;
                    return (
                    <tr
                      key={`ret-${ret.id}`}
                      onClick={() => setItemsReturnId(ret.id)}
                      title="Klik baris untuk melihat item retur"
                      className={`cursor-pointer transition ${
                        s.checked ? "bg-emerald-50/70 hover:bg-emerald-100/60" : "bg-amber-50/60 hover:bg-amber-100/70"
                      } ${blocked ? "opacity-50" : ""}`}
                    >
                      <td className="py-1 px-1.5 text-center text-slate-500 border-r border-slate-200">
                        {rows.length + rIdx + 1}
                      </td>
                      <td className="py-1 px-2 border-r border-slate-200 whitespace-nowrap">
                        <span className="inline-block px-1.5 py-0.2 rounded text-[9.5px] font-bold mr-1 bg-amber-100 text-amber-800 border border-amber-300">
                          Retur
                        </span>
                        <span className="font-mono font-bold text-amber-900">{ret.return_no}</span>
                      </td>
                      <td className="py-1 px-2 whitespace-nowrap border-r border-slate-200 font-mono text-slate-600 bg-sky-50/30">
                        {ret.purchase?.invoice_no || "-"}
                      </td>
                      <td className="py-1 px-2 whitespace-nowrap border-r border-slate-200 text-slate-600">
                        {formatDate(ret.date)}
                      </td>
                      <td className="py-1 px-2 whitespace-nowrap border-r border-slate-200 text-slate-400">
                        -
                      </td>
                      <td className="py-1 px-2 text-right font-mono font-bold text-amber-800 border-r border-slate-200">
                        {formatCurrency(ret.total_amount)}
                      </td>
                      <td
                        className="py-1 px-2 text-right font-mono text-slate-500 border-r border-slate-200"
                        title="Nilai retur yang sudah terpakai di pembayaran sebelumnya"
                      >
                        {Number(ret.total_amount) - retAmount(ret) > EPS
                          ? `(${formatCurrency(Number(ret.total_amount) - retAmount(ret))})`
                          : "-"}
                      </td>
                      <td
                        className="py-1 px-2 text-right font-mono font-semibold text-amber-900 border-r border-slate-200"
                        title="Sisa nilai retur yang masih dapat dipakai"
                      >
                        {formatCurrency(retAmount(ret))}
                        {ret.settlement_status === "PARTIAL" && (
                          <div className="text-[9px] font-sans font-semibold text-amber-700">sisa retur</div>
                        )}
                      </td>
                      <td className="py-1 px-1.5 text-center border-r border-slate-200" onClick={(e) => e.stopPropagation()}>
                        <label
                          className={`inline-flex items-center justify-center gap-1 ${
                            blocked ? "cursor-not-allowed" : "cursor-pointer"
                          }`}
                        >
                          <input
                            type="checkbox"
                            checked={s.checked}
                            disabled={blocked}
                            onChange={() => handleToggleReturn(ret)}
                            className="w-3.5 h-3.5 rounded text-emerald-600 border-slate-300 cursor-pointer disabled:cursor-not-allowed"
                          />
                          <span className="px-1.5 py-0.5 rounded text-[9.5px] font-bold bg-amber-100 text-amber-800 border border-amber-300">
                            Retur
                          </span>
                        </label>
                      </td>
                      <td className="py-0.5 px-1 text-right border-r border-slate-200 font-mono font-bold text-amber-800">
                        {s.checked ? formatCurrency(retUsed(ret)) : ""}
                      </td>
                      <td className="py-1 px-2 text-center whitespace-nowrap">
                        {s.checked && targetNos.length > 0 ? (
                          <>
                            <span className="inline-block px-1.5 py-0.2 rounded text-[9.5px] font-bold bg-emerald-100 text-emerald-800 border border-emerald-300">
                              Potong Hutang <span className="font-mono">{targetNos.join(", ")}</span>
                            </span>
                            {shortBy > EPS && (
                              <div
                                className="mt-0.5 inline-block px-1.5 py-0.2 rounded text-[9.5px] font-bold bg-amber-50 text-amber-800 border border-amber-300"
                                title="Sisa nilai retur tetap muncul di list retur untuk pembayaran hutang berikutnya"
                              >
                                Sisa retur {formatCurrency(shortBy)} tetap di list
                              </div>
                            )}
                          </>
                        ) : s.checked ? (
                          <span
                            className={`inline-block px-1.5 py-0.2 rounded text-[9.5px] font-bold border ${
                              cashAcc
                                ? "bg-sky-50 text-sky-800 border-sky-300"
                                : "bg-rose-50 text-rose-700 border-rose-300"
                            }`}
                          >
                            {cashAcc ? `Masuk Kas: ${cashAcc.code} - ${cashAcc.name}` : "Masuk Kas: pilih Kode Akun"}
                          </span>
                        ) : (
                          <span className="inline-block px-1.5 py-0.2 rounded text-[9.5px] font-bold bg-amber-100 text-amber-800 border border-amber-300">
                            Menunggu Penyelesaian
                          </span>
                        )}
                      </td>
                    </tr>
                    );
                  })}
                </>
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* 4. Under Table Actions matching Screenshot 7: [💵 Bayar] [🗑️ Hapus Detail] */}
      <div className="flex flex-wrap items-center gap-1.5 shrink-0 py-0.5">
        <button
          type="button"
          onClick={handleAutoPaySelectedRow}
          disabled={rows.length === 0}
          className="h-6 px-2.5 bg-emerald-50 hover:bg-emerald-100 border border-emerald-300 text-emerald-800 rounded text-[11px] font-semibold flex items-center gap-1 shadow-2xs transition active:scale-95 disabled:opacity-40"
          title="Isi Bayar Lunas Baris Terpilih / Semua Baris"
        >
          <Banknote className="w-3.5 h-3.5 text-emerald-600" />
          <span>Bayar Penuh</span>
        </button>

        <button
          type="button"
          onClick={handleDeleteSelectedRow}
          disabled={selectedRowIndex === null}
          className="h-6 px-2 bg-white hover:bg-slate-50 border border-slate-300 text-slate-700 rounded text-[11px] font-medium flex items-center gap-1 shadow-2xs transition active:scale-95 disabled:opacity-40"
          title="Hapus Baris dari Daftar Pembayaran"
        >
          <Trash2 className="w-3 h-3 text-rose-500" />
          <span>Hapus Detail</span>
        </button>
      </div>

      {/* 5. Bottom Calculation & Notes matching Screenshot 7 */}
      <div className="bg-slate-50/70 border border-slate-300 rounded p-1 sm:p-1.5 text-xs shadow-2xs shrink-0">
        <div className="grid grid-cols-1 md:grid-cols-12 gap-2 items-center">
          {/* Left: Keterangan + Badge */}
          <div className="md:col-span-6 space-y-1">
            <div className="flex items-center gap-2">
              <label className="text-slate-600 font-semibold text-[10px] whitespace-nowrap">
                Keterangan :
              </label>
              <input
                type="text"
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
                placeholder="Catatan pembayaran hutang..."
                className="flex-1 h-6 px-2 py-0 border border-slate-300 rounded text-[11px] text-slate-800 bg-white focus:outline-none focus:border-sky-500"
              />
            </div>
            <div className="flex items-center gap-1 text-[10px] text-amber-700 bg-amber-50 px-2 py-0.5 rounded border border-amber-200">
              <AlertCircle className="w-3 h-3 shrink-0" />
              <span>
                Maksimal 100 baris. Bayar hutang dengan retur: centang Retur &amp; faktur hutangnya
                (sisa hutang ≥ nilai retur). Retur tanpa hutang masuk ke Kode Akun kas di atas.
              </span>
            </div>
            {returnSummary.count > 0 && (
              <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[10px] text-emerald-800 bg-emerald-50 px-2 py-0.5 rounded border border-emerald-200">
                <span className="font-bold">{returnSummary.count} retur diproses</span>
                <span>
                  Potong Hutang: <strong className="font-mono">{formatCurrency(returnSummary.cut)}</strong>
                </span>
                <span>
                  Masuk Kas: <strong className="font-mono">{formatCurrency(returnSummary.cash)}</strong>
                </span>
                {returnSummary.pending > 0.01 && (
                  <span className="text-amber-700" title="Sisa nilai retur tidak hilang: tetap muncul di list retur untuk pembayaran hutang berikutnya">
                    Sisa Retur (dipakai berikutnya):{" "}
                    <strong className="font-mono">{formatCurrency(returnSummary.pending)}</strong>
                  </span>
                )}
              </div>
            )}
          </div>

          {/* Right: Total Potongan | Total Bayar (pink box) | Lunas checkbox */}
          <div className="md:col-span-6 flex flex-wrap items-center justify-end gap-2 text-[11px]">
            {/* Total Potongan */}
            <div className="flex items-center gap-1">
              <label className="text-slate-600 font-semibold text-[10px] whitespace-nowrap">
                Total Potongan :
              </label>
              <div className="w-24 h-6 px-1.5 flex items-center justify-end border border-slate-300 rounded bg-slate-100 font-mono text-[11px]">
                {totalDiscount.toLocaleString("id-ID", {
                  minimumFractionDigits: 2,
                  maximumFractionDigits: 2,
                })}
              </div>
            </div>

            {/* Total Bayar (Pink Box) */}
            <div className="flex items-center gap-1">
              <label className="text-slate-700 font-bold text-[10px] whitespace-nowrap">
                Total Bayar :
              </label>
              <div className="w-32 h-6 px-2 bg-[#f5d0e3] border border-pink-300 rounded text-right font-mono font-extrabold text-xs text-slate-900 shadow-2xs flex items-center justify-end">
                {totalPayment.toLocaleString("id-ID", {
                  minimumFractionDigits: 2,
                  maximumFractionDigits: 2,
                })}
              </div>
            </div>

            {/* Lunas Checkbox */}
            <div className="flex items-center gap-1 ml-1">
              <label className="text-slate-700 font-semibold text-[10px]">Lunas :</label>
              <input
                type="checkbox"
                checked={isLunas}
                onChange={(e) => setIsLunas(e.target.checked)}
                className="w-3.5 h-3.5 rounded text-emerald-600 border-slate-300 cursor-pointer"
              />
            </div>
          </div>
        </div>
      </div>

      {/* 6. Bottom Master Actions matching Screenshot 7 */}
      {/* [+ Tambah] [💾 Simpan] [🗑️ Hapus] [🖨️ Cetak] */}
      <div className="flex flex-wrap items-center justify-between gap-1 pt-1 border-t border-slate-200 shrink-0">
        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={handleResetForm}
            className="h-6 px-2.5 bg-white hover:bg-slate-50 border border-slate-300 rounded text-slate-700 font-semibold text-[11px] flex items-center gap-1 shadow-2xs transition active:scale-95"
            title="Pembayaran Baru (+ Tambah)"
          >
            <Plus className="w-3 h-3 stroke-[2.8]" />
            <span>Tambah</span>
          </button>

          <button
            type="button"
            onClick={() => {
              if (totalPayment <= 0 && returnSummary.count === 0) {
                if (rows.length > 0) {
                  handleAutoPaySelectedRow();
                } else {
                  alert("Pilih supplier dan faktur yang akan dibayar terlebih dahulu.");
                }
                return;
              }
              handleRequestSave();
            }}
            disabled={saveMutation.isPending}
            className="h-6 px-3 bg-[#009b62] hover:bg-[#008754] text-white font-semibold rounded text-[11px] flex items-center gap-1 shadow-2xs transition active:scale-95 disabled:opacity-50"
            title="Simpan Pembayaran Hutang"
          >
            <Save className="w-3 h-3" />
            <span>{saveMutation.isPending ? "Menyimpan..." : "Simpan"}</span>
          </button>

          <button
            type="button"
            onClick={handleResetForm}
            className="h-6 px-2.5 bg-white hover:bg-rose-50 border border-slate-300 text-rose-600 font-semibold rounded text-[11px] flex items-center gap-1 shadow-2xs transition active:scale-95"
            title="Kosongkan Form"
          >
            <Trash2 className="w-3 h-3" />
            <span>Hapus</span>
          </button>

          <button
            type="button"
            onClick={() => window.print()}
            className="h-6 px-2.5 bg-white hover:bg-slate-50 border border-slate-300 text-slate-700 font-semibold rounded text-[11px] flex items-center gap-1 shadow-2xs transition active:scale-95"
            title="Cetak Bukti Pembayaran"
          >
            <Printer className="w-3 h-3 text-slate-600" />
            <span>Cetak</span>
          </button>
        </div>
      </div>

      {/* Modals */}
      <CariSupplierModal
        isOpen={isSupplierModalOpen}
        onClose={() => setIsSupplierModalOpen(false)}
        onSelect={(sup) => setSelectedSupplier(sup)}
        selectedId={selectedSupplier?.id}
      />

      {/* Hover baris retur → modal detail item retur; hover hutang yang tidak bisa dicentang → tooltip */}
      {(hoverTip.state || itemsReturnId) && (() => {
        const key = itemsReturnId ? `ret-${itemsReturnId}` : hoverTip.state!.key;
        const cashLabel = accountLabel(selectedAccountId);
        let content: React.ReactNode = null;

        if (key.startsWith("ret-")) {
          const ret = pendingReturns.find((r: any) => `ret-${r.id}` === key);
          if (!ret) return null;
          const s = returnSettle[ret.id] || EMPTY_RETURN_CHOICE;
          const eligible = rows.filter((r) => r.purchase_id && !r.is_pay && getAvailable(r) > EPS);
          const short = s.allocs.length > 0 ? retRemaining(ret) : 0;
          const footer = (
            <>
              {s.checked && s.allocs.length > 0 ? (
                <>
                  {s.allocs.map((a) => {
                    const target = rows.find((r) => String(r.purchase_id) === a.target_id);
                    if (!target) return null;
                    return (
                      <div key={a.target_id}>
                        Memotong hutang <b>{target.invoice_no}</b> sebesar {formatCurrency(a.amount)}: sisa{" "}
                        {formatCurrency(target.remaining_amount)} →{" "}
                        <b>{formatCurrency(Math.max(0, target.remaining_amount - getCut(target)))}</b>.
                      </div>
                    );
                  })}
                  {short > EPS && (
                    <div className="text-amber-300">
                      Sisa nilai retur {formatCurrency(short)} tidak hilang: tetap muncul di list retur untuk pembayaran berikutnya (atau centang hutang lain sekarang).
                    </div>
                  )}
                </>
              ) : s.checked ? (
                <>
                  <div>
                    Tidak dipasangkan ke hutang — dana retur masuk ke akun kas{" "}
                    <b>{cashLabel || "(pilih Kode Akun di header)"}</b>.
                  </div>
                  {eligible.length > 0 && (
                    <div className="text-slate-300">
                      Centang satu atau beberapa hutang untuk memotong hutang dengan retur ini.
                    </div>
                  )}
                </>
              ) : (
                <>
                  <div>Centang Retur, lalu centang hutang yang akan dibayar dengan retur ini.</div>
                  {eligible.length > 0 ? (
                    <div className="text-slate-300">
                      Hutang yang bisa dipotong:{" "}
                      {eligible
                        .slice(0, 5)
                        .map((r) => `${r.invoice_no} (sisa ${formatCurrency(getAvailable(r))})`)
                        .join(", ")}
                      {eligible.length > 5 ? `, +${eligible.length - 5} lainnya` : ""}
                    </div>
                  ) : (
                    <div className="text-slate-300">Tidak ada hutang yang bisa dipotong.</div>
                  )}
                  <div className="text-slate-300">
                    Bila hutang yang dipilih lebih kecil dari nilai retur, sisa retur tetap muncul di list retur untuk pembayaran berikutnya.
                  </div>
                  <div className="text-slate-300">
                    Jika tidak memilih hutang, dana retur masuk ke akun kas{" "}
                    {cashLabel ? <b className="text-white">{cashLabel}</b> : "(Kode Akun di header)"}.
                  </div>
                </>
              )}
            </>
          );
          return (
            <ReturnItemsModal isOpen mode="purchase" onClose={() => setItemsReturnId(null)}
              ret={ret}
              partyLabel={ret.supplier?.name || selectedSupplier?.name}
              sourceInvoiceNo={ret.purchase?.invoice_no}
              footer={footer}
            />
          );
        } else if (key.startsWith("debt-")) {
          const r = rows.find((x) => `debt-${x.id}` === key);
          if (!r) return null;
          content = (
            <div>
              Hutang <b>{r.invoice_no}</b> tidak bisa dicentang: sisa hutangnya sudah habis untuk dipotong retur.
            </div>
          );
        }
        return content ? <HoverTextTooltip anchor={hoverTip.state!.anchor}>{content}</HoverTextTooltip> : null;
      })()}

      <PaymentSettlementConfirmModal
        isOpen={showConfirm}
        mode="HUTANG"
        partyName={selectedSupplier ? `Supplier: ${selectedSupplier.code} - ${selectedSupplier.name}` : undefined}
        debtLines={confirmDebtLines}
        returnLines={confirmReturnLines}
        payAccountLabel={accountLabel(selectedAccountId)}
        isPending={saveMutation.isPending}
        onCancel={() => setShowConfirm(false)}
        onConfirm={() => saveMutation.mutate()}
      />
    </div>
  );
}
