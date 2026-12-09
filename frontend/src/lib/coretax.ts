/**
 * Format impor Coretax DJP.
 * - Faktur Pajak Keluaran  → <TaxInvoiceBulk> (TaxInvoice.xsd), 1 faktur per penjualan, rincian per barang.
 * - Pajak Masukan (dokumen yang dipersamakan / dokumen tertentu) → <InputSpecialDocBulk> (SpecialInput.xsd),
 *   1 dokumen per pembelian.
 * Nama elemen & urutannya mengikuti contoh file Coretax; jangan diubah.
 */
import { escapeXml } from "@/lib/xlsxExport";

const num = (v: any) => Number(v) || 0;
const r2 = (v: number) => Math.round(v * 100) / 100;
/** Angka untuk XML/CSV Coretax: tanpa pemisah ribuan, desimal titik, maks 2 digit. */
export const ctNum = (v: number) => {
  const x = r2(v);
  return Number.isInteger(x) ? String(x) : x.toFixed(2);
};
const x = (v: any) => escapeXml(String(v ?? ""));
const tag = (name: string, v: any, ind: string) => {
  const s = String(v ?? "");
  return s === "" ? `${ind}<${name} />` : `${ind}<${name}>${x(s)}</${name}>`;
};

/** NPWP 15 digit (format lama) → 16 digit Coretax (diawali 0). Hanya angka. */
export function toNpwp16(raw: any): string {
  const d = String(raw ?? "").replace(/\D/g, "");
  if (d.length === 15) return "0" + d;
  return d;
}
export const isValidNpwp16 = (v: string) => /^\d{16}$/.test(v);
/** ID TKU = NPWP 16 digit + NITKU 6 digit (000000 = pusat). Bila sudah 22 digit, dipakai apa adanya. */
export function toIdtku(raw: any, nitku = "000000"): string {
  const d = String(raw ?? "").replace(/\D/g, "");
  if (d.length === 22) return d;
  const n16 = toNpwp16(d);
  return isValidNpwp16(n16) ? n16 + nitku : "";
}
const dateOnly = (d: any) => (d ? String(d).substring(0, 10) : "");

// ============================================================================
// FAKTUR PAJAK KELUARAN (Penjualan) — TaxInvoiceBulk
// ============================================================================
export interface KeluaranOptions {
  /** Kode transaksi faktur: 01 (DPP biasa) / 04 (DPP nilai lain 11/12, tarif 12%) / dst. */
  trxCode: string;
  /** Kode satuan Coretax (UM.xxxx) untuk semua barang. */
  unitCode: string;
  /** Kode barang/jasa Coretax (6 digit). */
  goodsCode: string;
}

export interface KeluaranGood {
  Opt: string;
  Code: string;
  Name: string;
  Unit: string;
  Price: number;
  Qty: number;
  TotalDiscount: number;
  TaxBase: number;
  OtherTaxBase: number;
  VATRate: number;
  VAT: number;
  STLGRate: number;
  STLG: number;
}

export interface KeluaranInvoice {
  saleId: string;
  invoiceNo: string;
  TaxInvoiceDate: string;
  TaxInvoiceOpt: string;
  TrxCode: string;
  AddInfo: string;
  CustomDoc: string;
  RefDesc: string;
  FacilityStamp: string;
  SellerIDTKU: string;
  BuyerTin: string;
  BuyerDocument: string;
  BuyerCountry: string;
  BuyerDocumentNumber: string;
  BuyerName: string;
  BuyerAdress: string;
  BuyerEmail: string;
  BuyerIDTKU: string;
  goods: KeluaranGood[];
  totalTaxBase: number;
  totalOtherTaxBase: number;
  totalVAT: number;
  warnings: string[];
}

/** Ubah 1 penjualan (GET /sales, dengan items) menjadi 1 faktur Coretax. */
export function saleToKeluaran(s: any, sellerNpwp: string, opt: KeluaranOptions): KeluaranInvoice {
  const warnings: string[] = [];
  const items: any[] = (s.items || []).filter((it: any) => num(it.qty) > 0);
  const salePct = num(s.tax_percent);
  const use04 = opt.trxCode === "04";
  // PPN Include: harga & potongan di faktur sudah termasuk PPN, Coretax butuh nilai sebelum PPN (DPP)
  const toDpp = (v: number) => (s.tax_include && salePct > 0 ? r2((v * 100) / (100 + salePct)) : v);

  // Potongan nota (Pot % / Pot Nota / nominal + promo + point) dibagi proporsional ke tiap barang
  const lineNet = items.map((it) => Math.max(0, num(it.qty) * toDpp(num(it.unit_price)) - toDpp(num(it.discount))));
  const sumNet = lineNet.reduce((a, b) => a + b, 0);
  const notaDisc = Math.min(toDpp(num(s.discount)), sumNet);
  let allocated = 0;

  const goods: KeluaranGood[] = items.map((it, i) => {
    const qty = num(it.qty);
    const price = toDpp(num(it.unit_price));
    const gross = qty * price;
    let share = sumNet > 0 ? r2((lineNet[i] / sumNet) * notaDisc) : 0;
    if (i === items.length - 1) share = r2(notaDisc - allocated); // sisa pembulatan ke baris terakhir
    allocated = r2(allocated + share);
    const totalDiscount = r2(toDpp(num(it.discount)) + share);
    const taxBase = r2(gross - totalDiscount);
    const otherTaxBase = use04 ? r2((taxBase * 11) / 12) : taxBase;
    const vatRate = use04 ? 12 : salePct;
    const vat = r2((otherTaxBase * vatRate) / 100);
    return {
      Opt: "A",
      Code: opt.goodsCode || "000000",
      Name: it.product?.name || it.name || "Barang",
      Unit: opt.unitCode,
      Price: r2(price),
      Qty: qty,
      TotalDiscount: totalDiscount,
      TaxBase: taxBase,
      OtherTaxBase: otherTaxBase,
      VATRate: vatRate,
      VAT: vat,
      STLGRate: 0,
      STLG: 0,
    };
  });

  const c = s.customer || {};
  const buyerNpwp = toNpwp16(c.npwp);
  const hasTin = isValidNpwp16(buyerNpwp);
  if (!hasTin) warnings.push(c.npwp ? `NPWP pembeli tidak valid (${c.npwp})` : "NPWP pembeli kosong");
  if (!isValidNpwp16(toNpwp16(sellerNpwp))) warnings.push("NPWP perusahaan belum valid");
  if (goods.length === 0) warnings.push("Tidak ada rincian barang");
  if (salePct <= 0) warnings.push("Transaksi tanpa PPN");

  return {
    saleId: s.id,
    invoiceNo: s.invoice_no || "",
    TaxInvoiceDate: dateOnly(s.date),
    TaxInvoiceOpt: "Normal",
    TrxCode: opt.trxCode,
    AddInfo: "",
    CustomDoc: "",
    RefDesc: s.invoice_no || "",
    FacilityStamp: "",
    SellerIDTKU: toIdtku(sellerNpwp),
    BuyerTin: hasTin ? buyerNpwp : "0000000000000000",
    BuyerDocument: hasTin ? "TIN" : "Other ID",
    BuyerCountry: "IND",
    BuyerDocumentNumber: hasTin ? "" : c.code || "-",
    BuyerName: c.name || "",
    BuyerAdress: (c.address || "").replace(/\s+/g, " ").trim(),
    BuyerEmail: c.email || "",
    BuyerIDTKU: hasTin ? toIdtku(buyerNpwp) : "000000",
    goods,
    totalTaxBase: r2(goods.reduce((a, g) => a + g.TaxBase, 0)),
    totalOtherTaxBase: r2(goods.reduce((a, g) => a + g.OtherTaxBase, 0)),
    totalVAT: r2(goods.reduce((a, g) => a + g.VAT, 0)),
    warnings,
  };
}

const KELUARAN_HEADER_FIELDS = [
  "TaxInvoiceDate", "TaxInvoiceOpt", "TrxCode", "AddInfo", "CustomDoc", "RefDesc", "FacilityStamp",
  "SellerIDTKU", "BuyerTin", "BuyerDocument", "BuyerCountry", "BuyerDocumentNumber", "BuyerName",
  "BuyerAdress", "BuyerEmail", "BuyerIDTKU",
] as const;
const KELUARAN_GOOD_FIELDS = [
  "Opt", "Code", "Name", "Unit", "Price", "Qty", "TotalDiscount", "TaxBase", "OtherTaxBase",
  "VATRate", "VAT", "STLGRate", "STLG",
] as const;
const NUMERIC_GOOD = new Set(["Price", "Qty", "TotalDiscount", "TaxBase", "OtherTaxBase", "VATRate", "VAT", "STLGRate", "STLG"]);

export function keluaranXml(invoices: KeluaranInvoice[], sellerNpwp: string): string {
  const body = invoices
    .map((inv) => {
      const head = KELUARAN_HEADER_FIELDS.map((f) => tag(f, (inv as any)[f], "      ")).join("\n");
      const goods = inv.goods
        .map((g) => {
          const fields = KELUARAN_GOOD_FIELDS.map((f) =>
            tag(f, NUMERIC_GOOD.has(f) ? ctNum((g as any)[f]) : (g as any)[f], "          ")
          ).join("\n");
          return `        <GoodService>\n${fields}\n        </GoodService>`;
        })
        .join("\n");
      return `    <TaxInvoice>\n${head}\n      <ListOfGoodService>\n${goods}\n      </ListOfGoodService>\n    </TaxInvoice>`;
    })
    .join("\n");
  return `<?xml version="1.0" encoding="utf-8"?>
<TaxInvoiceBulk xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:noNamespaceSchemaLocation="TaxInvoice.xsd">
  <TIN>${x(toNpwp16(sellerNpwp))}</TIN>
  <ListOfTaxInvoice>
${body}
  </ListOfTaxInvoice>
</TaxInvoiceBulk>
`;
}

/** Kolom tabel (CSV/XLSX) Faktur Keluaran: 1 baris per barang, data faktur diulang. */
export const KELUARAN_TABLE_COLUMNS = [...KELUARAN_HEADER_FIELDS, ...KELUARAN_GOOD_FIELDS] as string[];
export const KELUARAN_NUMERIC_COLUMNS = NUMERIC_GOOD;
export function keluaranTableRows(invoices: KeluaranInvoice[]): (string | number)[][] {
  const rows: (string | number)[][] = [];
  for (const inv of invoices) {
    for (const g of inv.goods) {
      rows.push([
        ...KELUARAN_HEADER_FIELDS.map((f) => String((inv as any)[f] ?? "")),
        ...KELUARAN_GOOD_FIELDS.map((f) => (NUMERIC_GOOD.has(f) ? r2((g as any)[f]) : String((g as any)[f] ?? ""))),
      ]);
    }
  }
  return rows;
}

// ============================================================================
// PAJAK MASUKAN (Pembelian) — InputSpecialDocBulk
// ============================================================================
export interface MasukanOptions {
  trxType: string;
  trxCode: string;
  trxDocument: string;
}

export interface MasukanDoc {
  purchaseId: string;
  invoiceNo: string;
  SpecialDocNo: string;
  SpecialDocDate: string;
  TrxType: string;
  TrxCode: string;
  TrxDocument: string;
  TaxPeriodMonth: number;
  TaxPeriodYear: number;
  TotalTaxBase: number;
  TotalVAT: number;
  TotalSTLG: number;
  SellerTin: string;
  SellerName: string;
  warnings: string[];
}

export function purchaseToMasukan(p: any, opt: MasukanOptions): MasukanDoc {
  const warnings: string[] = [];
  const date = dateOnly(p.date);
  const [yy, mm] = date.split("-");
  const sup = p.supplier || {};
  const sellerTin = toNpwp16(sup.npwp);
  if (!isValidNpwp16(sellerTin)) warnings.push(sup.npwp ? `NPWP supplier tidak valid (${sup.npwp})` : "NPWP supplier kosong");
  const docNo = (p.tax_invoice_no || "").trim();
  if (!docNo) warnings.push("No. Faktur Pajak belum diinput (dipakai No. Faktur Supplier)");
  if (num(p.tax_amount) <= 0) warnings.push("Transaksi tanpa PPN");
  return {
    purchaseId: p.id,
    invoiceNo: p.invoice_no || "",
    SpecialDocNo: docNo || p.pbf_invoice_no || p.invoice_no || "",
    SpecialDocDate: date,
    TrxType: opt.trxType,
    TrxCode: opt.trxCode,
    TrxDocument: opt.trxDocument,
    TaxPeriodMonth: Number(mm) || 0,
    TaxPeriodYear: Number(yy) || 0,
    TotalTaxBase: r2(Math.max(0, num(p.subtotal) - num(p.discount))),
    TotalVAT: r2(num(p.tax_amount)),
    TotalSTLG: 0,
    SellerTin: isValidNpwp16(sellerTin) ? sellerTin : "",
    SellerName: sup.name || "",
    warnings,
  };
}

const MASUKAN_FIELDS = [
  "SpecialDocNo", "SpecialDocDate", "TrxType", "TrxCode", "TrxDocument", "TaxPeriodMonth", "TaxPeriodYear",
  "TotalTaxBase", "TotalVAT", "TotalSTLG", "SellerTin", "SellerName",
] as const;
const NUMERIC_MASUKAN = new Set(["TaxPeriodMonth", "TaxPeriodYear", "TotalTaxBase", "TotalVAT", "TotalSTLG"]);

export function masukanXml(docs: MasukanDoc[], companyNpwp: string): string {
  const body = docs
    .map((d) => {
      const f = MASUKAN_FIELDS.map((k) => tag(k, NUMERIC_MASUKAN.has(k) ? ctNum((d as any)[k]) : (d as any)[k], "      ")).join("\n");
      return `    <SpecialDoc>\n${f}\n    </SpecialDoc>`;
    })
    .join("\n");
  return `<?xml version="1.0" encoding="utf-8"?>
<InputSpecialDocBulk xsi:noNamespaceSchemaLocation="SpecialInput.xsd" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
  <TIN>${x(toNpwp16(companyNpwp))}</TIN>
  <ListOfSpecialDoc>
${body}
  </ListOfSpecialDoc>
</InputSpecialDocBulk>
`;
}

export const MASUKAN_TABLE_COLUMNS = [...MASUKAN_FIELDS] as string[];
export const MASUKAN_NUMERIC_COLUMNS = NUMERIC_MASUKAN;
export function masukanTableRows(docs: MasukanDoc[]): (string | number)[][] {
  return docs.map((d) => MASUKAN_FIELDS.map((k) => (NUMERIC_MASUKAN.has(k) ? (d as any)[k] : String((d as any)[k] ?? ""))));
}

// ============================================================================
// CSV
// ============================================================================
/** CSV dengan pemisah koma; teks dikutip agar angka berawalan 0 (NPWP, kode) tidak hilang. */
export function buildCsv(columns: string[], rows: (string | number)[][], numeric: Set<string>): Blob {
  const q = (v: any) => `"${String(v ?? "").replace(/"/g, '""')}"`;
  const lines = [columns.map(q).join(",")];
  for (const row of rows) {
    lines.push(row.map((v, i) => (numeric.has(columns[i]) ? ctNum(Number(v) || 0) : q(v))).join(","));
  }
  return new Blob(["﻿" + lines.join("\r\n") + "\r\n"], { type: "text/csv;charset=utf-8" });
}
