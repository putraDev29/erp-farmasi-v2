/**
 * Normalisasi data transaksi Bayar Hutang (supplier) & Bayar Piutang (pelanggan)
 * agar modal Detail / Dokumen / Riwayat Pembayaran bisa dipakai bersama.
 */

export type PaymentMode = "purchase" | "sales";

export type DocEntityType =
  | "purchase"
  | "purchase_order"
  | "purchase_return"
  | "sale"
  | "sales_order"
  | "sales_return";

export interface PaymentLine {
  key: string;
  entityType: DocEntityType;
  entityId: string;
  /** ID faktur untuk endpoint riwayat pembayaran (hanya faktur, bukan pesanan) */
  invoiceId?: string;
  invoiceNo: string;
  refNo?: string;
  date?: string;
  invoiceTotal: number;
  remaining: number;
  paid: number;
  discount: number;
  returnAmount: number;
}

export interface PaymentReturnLine {
  id: string;
  returnNo: string;
  date?: string;
  amount: number;
  type: "POTONG" | "KAS";
  targetInvoiceNo?: string;
  cashAccountLabel?: string;
}

export interface NormalizedPayment {
  id: string;
  paymentNo: string;
  date: string;
  method: string;
  checkNo?: string;
  notes?: string;
  partyName: string;
  partyCode?: string;
  cash: number;
  discount: number;
  ret: number;
  total: number;
  accountLabel?: string;
  createdBy?: string;
  modifiedBy?: string;
  lines: PaymentLine[];
  returns: PaymentReturnLine[];
}

export interface PaymentModeConfig {
  mode: PaymentMode;
  detailEndpoint: (id: string) => string;
  historyEndpoint: (invoiceId: string) => string;
  partyLabel: string;
  debtLabel: string; // "Hutang" | "Piutang"
  invoiceDocLabel: string; // "Dokumen Pembelian" | "Dokumen Penjualan"
  returnEntityType: DocEntityType;
  historyInvoiceKey: "purchase" | "sale";
}

export const PAYMENT_MODE_CONFIG: Record<PaymentMode, PaymentModeConfig> = {
  purchase: {
    mode: "purchase",
    detailEndpoint: (id) => `/purchases/payments/${id}`,
    historyEndpoint: (invoiceId) => `/purchases/${invoiceId}/payment-history`,
    partyLabel: "Supplier",
    debtLabel: "Hutang",
    invoiceDocLabel: "Dokumen Pembelian",
    returnEntityType: "purchase_return",
    historyInvoiceKey: "purchase",
  },
  sales: {
    mode: "sales",
    detailEndpoint: (id) => `/sales/payments/${id}`,
    historyEndpoint: (invoiceId) => `/sales/${invoiceId}/payment-history`,
    partyLabel: "Pelanggan",
    debtLabel: "Piutang",
    invoiceDocLabel: "Dokumen Penjualan",
    returnEntityType: "sales_return",
    historyInvoiceKey: "sale",
  },
};

const num = (v: any) => Number(v) || 0;

export const accountText = (acc: any): string | undefined =>
  acc ? [acc.code, acc.name].filter(Boolean).join(" - ") : undefined;

export const methodLabel = (p: { method: string; checkNo?: string; cash: number; ret: number }) => {
  if (p.cash <= 0 && p.ret > 0) return "RETUR";
  if (p.method === "CEK_BG" || (p.checkNo && p.checkNo.trim() !== "")) return `BG/Cek (${p.checkNo || "-"})`;
  return p.method || "-";
};

/** Ubah respons GET /purchases/payments/:id atau /sales/payments/:id menjadi bentuk seragam. */
export function normalizePayment(mode: PaymentMode, data: any): NormalizedPayment | null {
  const p = data?.payment;
  if (!p) return null;
  const isPurchase = mode === "purchase";
  const party = isPurchase ? p.supplier : p.customer;

  const lines: PaymentLine[] = (p.details || []).map((d: any, i: number) => {
    const inv = isPurchase ? d.purchase : d.sale;
    const order = isPurchase ? d.purchase_order : d.sales_order;
    const invoiceId = isPurchase ? d.purchase_id : d.sale_id;
    const orderId = isPurchase ? d.purchase_order_id : d.sales_order_id;
    const doc = inv || order || {};
    return {
      key: d.id || String(i),
      entityType: inv
        ? isPurchase ? "purchase" : "sale"
        : isPurchase ? "purchase_order" : "sales_order",
      entityId: invoiceId || orderId || "",
      invoiceId: inv ? invoiceId : undefined,
      invoiceNo: doc.invoice_no || doc.order_no || "-",
      refNo: isPurchase ? doc.pbf_invoice_no : doc.customer_sp_number,
      date: doc.date,
      invoiceTotal: num(doc.total_amount),
      remaining: num(doc.remaining_amount),
      paid: num(d.amount_paid),
      discount: num(d.discount),
      returnAmount: num(d.return_amount),
    };
  });

  const invoiceNoById = new Map<string, string>();
  lines.forEach((l) => l.entityId && invoiceNoById.set(String(l.entityId), l.invoiceNo));

  const returns: PaymentReturnLine[] = (p.returns || []).map((r: any) => {
    const targetId = isPurchase ? r.settled_purchase_id : r.settled_sale_id;
    const cashAcc = isPurchase ? r.cash_account : data?.return_accounts?.[r.id];
    return {
      id: r.id,
      returnNo: r.return_no,
      date: r.date,
      amount: num(r.amount_in_payment) || num(r.total_amount),
      type: r.settlement_type === "KEMBALI_DANA_KAS" ? "KAS" : "POTONG",
      targetInvoiceNo: targetId ? invoiceNoById.get(String(targetId)) : undefined,
      cashAccountLabel: accountText(cashAcc),
    };
  });

  const cash = num(p.total_amount);
  const discount = num(p.total_discount);
  const ret = num(p.total_return) || returns.reduce((s, r) => s + r.amount, 0);

  return {
    id: p.id,
    paymentNo: p.payment_no,
    date: p.date,
    method: p.payment_method,
    checkNo: isPurchase ? p.check_no : p.bg_check_no,
    notes: p.notes,
    partyName: party?.name || "-",
    partyCode: party?.code,
    cash,
    discount,
    ret,
    total: cash + ret,
    accountLabel:
      accountText(data?.account) ||
      (p.bank ? [p.bank.name, p.bank.account_number].filter(Boolean).join(" - ") : undefined),
    createdBy: p.user?.full_name || p.user?.username,
    modifiedBy: p.modifier?.full_name || p.modifier?.username,
    lines,
    returns,
  };
}
