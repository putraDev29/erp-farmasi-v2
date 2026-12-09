"use client";

import React from "react";
import { Code128 } from "./Code128";

export interface FakturCopyInfo { no: number; by: string; at: string; reason: string }

/** Kertas Faktur Penjualan (continuous form dot-matrix). Dipakai modal cetak & Stasiun Cetak. */
export function FakturPaper({ sale, company, revisionNotes = [], printedByName = "", copy = null, printId = "printable-dotmatrix-invoice" }: {
  sale: any; company: any; revisionNotes?: string[]; printedByName?: string; copy?: FakturCopyInfo | null; printId?: string;
}) {
  // Format date helper: DD/MM/YYYY HH:mm:ss
  const formatDateTime = (dateStr?: string | Date) => {
    if (!dateStr) return "-";
    const d = new Date(dateStr);
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${pad(d.getDate())}/${pad(d.getMonth() + 1)}/${d.getFullYear()} ${pad(
      d.getHours()
    )}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
  };

  const formatDateOnly = (dateStr?: string | Date) => {
    if (!dateStr) return "-";
    const d = new Date(dateStr);
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${pad(d.getDate())}/${pad(d.getMonth() + 1)}/${d.getFullYear()}`;
  };

  // Format currency with Indonesian dot/comma decimal
  const formatDotMatrixNum = (num: number) => {
    return Number(num || 0).toLocaleString("id-ID", {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    });
  };

  const formatBatchED = (item: any) => {
    const batch = item.batch_number || item.product?.batch_number || "BATCH-REG";
    let edStr = "-";
    if (item.expired_date) {
      const ed = new Date(item.expired_date);
      const pad = (n: number) => String(n).padStart(2, "0");
      edStr = `${pad(ed.getMonth() + 1)}.${String(ed.getFullYear()).slice(-2)}`;
    } else if (item.product?.expired_date) {
      const ed = new Date(item.product.expired_date);
      const pad = (n: number) => String(n).padStart(2, "0");
      edStr = `${pad(ed.getMonth() + 1)}.${String(ed.getFullYear()).slice(-2)}`;
    }

    const rack = item.product?.rack || "PR1";
    return `${rack} | ${batch} (${edStr})`;
  };


  return (
    <div
            id={printId}
      className="bg-white text-black font-mono text-[11px] leading-tight w-full max-w-[215mm] min-h-[140mm] shadow-2xl border border-slate-300 relative flex flex-col p-4 sm:p-6 print:border-none print:shadow-none print:p-0 print:max-w-none print:w-full"
    >
      {copy && (
        <div className="absolute top-2 right-6 border-2 border-black px-3 py-0.5 font-black text-lg tracking-[0.3em] rotate-[-4deg] bg-white z-10">
          SALINAN
        </div>
      )}
      {/* Screen Only: Pinhole Margins on Left and Right (Exact Continuous Form Look) */}
      <div
        className="absolute left-1 top-0 bottom-0 w-3 flex flex-col justify-around pointer-events-none print:hidden opacity-30 select-none"
        aria-hidden="true"
      >
        {Array.from({ length: 32 }).map((_, i) => (
          <span key={i} className="w-2 h-2 rounded-full border border-black bg-slate-100 block" />
        ))}
      </div>
      <div
        className="absolute right-1 top-0 bottom-0 w-3 flex flex-col justify-around pointer-events-none print:hidden opacity-30 select-none"
        aria-hidden="true"
      >
        {Array.from({ length: 32 }).map((_, i) => (
          <span key={i} className="w-2 h-2 rounded-full border border-black bg-slate-100 block" />
        ))}
      </div>

      {/* 1. HEADER SECTION (3 Columns matching Image 1 & Image 2) */}
      <div className="grid grid-cols-12 gap-2 pb-2 text-[10.5px]">
        {/* Left: Company PBF Info */}
        <div className="col-span-4 pr-1">
          <div className="font-black text-sm tracking-wider uppercase">
            FAKTUR PENJUALAN
          </div>
          <div className="font-bold text-xs uppercase">{company?.name || "PT. BERKAT JAYA PHARMA"}</div>
          <div>{company?.address || "JL. KARYA BARU NO. 43 PTK"}</div>
          <div>{company?.pbf_license || "IZIN PBF: 91201151705760001"}</div>
          <div>{company?.phone || "HP: 085345445718"}</div>
          <div>{company?.npwp || "NPWP: 83.957.105.7-701.000"}</div>
        </div>

        {/* Center: Transaction Numbers */}
        <div className="col-span-3 px-1">
          <div className="grid grid-cols-12 gap-0.5">
            <span className="col-span-5 text-slate-700">No Transaksi</span>
            <span className="col-span-1">:</span>
            <span className="col-span-6 font-bold">{sale.invoice_no || sale.order_no}</span>

            <span className="col-span-5 text-slate-700">Tanggal</span>
            <span className="col-span-1">:</span>
            <span className="col-span-6">{formatDateTime(sale.date)}</span>

            <span className="col-span-5 text-slate-700">Tanggal Jt</span>
            <span className="col-span-1">:</span>
            <span className="col-span-6">{formatDateOnly(sale.due_date)}</span>

            <span className="col-span-5 text-slate-700">Kode Sales</span>
            <span className="col-span-1">:</span>
            <span className="col-span-6 font-semibold">{sale.sales_rep?.code || sale.sales_rep?.name || "-"}</span>
          </div>
          {sale.invoice_no && <Code128 value={sale.invoice_no} height={30} className="mt-1" />}
        </div>

        {/* Right: Customer Info */}
        <div className="col-span-5 pl-1">
          <div className="grid grid-cols-12 gap-0.5">
            <span className="col-span-4 text-slate-700">Kepada Yth.</span>
            <span className="col-span-1">:</span>
            <span className="col-span-7 font-bold uppercase">{sale.customer?.name || "APOTEK DIAN"}</span>

            <span className="col-span-4 text-slate-700">Alamat</span>
            <span className="col-span-1">:</span>
            <span className="col-span-7 leading-tight">
              {sale.customer?.address ||
                "JL. ARUNG RAJA, KP. AIR RAYA, KEC. SERASAN, KEL. SERASAN, KAB. NATUNA"}
            </span>

            <span className="col-span-4 text-slate-700">NPWP</span>
            <span className="col-span-1">:</span>
            <span className="col-span-7">{sale.customer?.npwp || "2103064806890001"}</span>
          </div>
        </div>
      </div>

      {/* 2. TABLE SECTION (Dot Matrix Dashed Borders) */}
      <div className="w-full border-t border-b border-dashed border-black my-1">
        <table className="w-full text-left border-collapse text-[10.5px]">
          <thead>
            <tr className="border-b border-dashed border-black">
              <th className="py-1 px-1 w-6 text-center">No.</th>
              <th className="py-1 px-1">Nama Item</th>
              <th className="py-1 px-1 w-44">Batch/ED</th>
              <th className="py-1 px-1 w-12 text-right">Jml</th>
              <th className="py-1 px-1 w-12 text-center">Satuan</th>
              <th className="py-1 px-1 w-24 text-right">Harga</th>
              <th className="py-1 px-1 w-14 text-right">Pot</th>
              <th className="py-1 px-1 w-28 text-right">Total</th>
            </tr>
          </thead>
          <tbody>
            {sale.items && sale.items.length > 0 ? (
              sale.items.map((item: any, idx: number) => {
                const lineTotal = item.total_amount || item.qty * item.unit_price - (item.discount || 0);

                return (
                  <tr key={item.id || idx} className="align-top leading-snug">
                    <td className="py-0.5 px-1 text-center">{idx + 1}</td>
                    <td className="py-0.5 px-1 font-semibold uppercase">
                      {item.product?.name || "OBAT"}
                      {item.product?.drug_classification === "PREKURSOR" && " (PREKURSOR)"}
                      {item.product?.drug_classification === "NARKOTIKA" && " (NARKOTIKA)"}
                      {item.product?.drug_classification === "PSIKOTROPIKA" && " (PSIKOTROPIKA)"}
                    </td>
                    <td className="py-0.5 px-1 font-mono text-[10px] whitespace-nowrap">
                      {formatBatchED(item)}
                    </td>
                    <td className="py-0.5 px-1 text-right">
                      {formatDotMatrixNum(item.qty)}
                    </td>
                    <td className="py-0.5 px-1 text-center uppercase">
                      {item.unit?.name || item.unit?.code || "BOX"}
                    </td>
                    <td className="py-0.5 px-1 text-right">
                      {formatDotMatrixNum(item.unit_price)}
                    </td>
                    <td className="py-0.5 px-1 text-right">
                      {formatDotMatrixNum(item.discount || 0)}
                    </td>
                    <td className="py-0.5 px-1 text-right font-medium">
                      {formatDotMatrixNum(lineTotal)}
                    </td>
                  </tr>
                );
              })
            ) : (
              <tr>
                <td colSpan={8} className="text-center py-4 text-slate-400">
                  Tidak ada rincian item obat.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>

      {/* 3. SIGNATURES & TOTALS SECTION matching Image 1 & Image 2 */}
      <div className="grid grid-cols-12 gap-2 pt-2 text-[10.5px]">
        {/* Left 4 Columns: Signatures */}
        <div className="col-span-8 grid grid-cols-4 gap-1 text-center">
          {/* 1. Penerima */}
          <div className="flex flex-col justify-between h-24">
            <div>Penerima</div>
            <div className="text-[10px] text-slate-600">( ........................................ )</div>
          </div>

          {/* 2. Picker */}
          <div className="flex flex-col justify-between h-24">
            <div>Picker</div>
            <div className="text-[10px] text-slate-600">( ........................................ )</div>
          </div>

          {/* 3. Checker */}
          <div className="flex flex-col justify-between h-24">
            <div>Checker</div>
            <div className="text-[10px] text-slate-600">( ........................................ )</div>
          </div>

          {/* 4. APOTEKER (With SIPA) */}
          <div className="flex flex-col justify-between h-24 text-center">
            <div className="font-bold">APOTEKER</div>
            <div className="leading-tight">
              <div className="font-bold text-[10px] uppercase">
                {company?.pharmacist?.name || "APT. RAIF UMBARA, S.FARM"}
              </div>
              <div className="text-[8.5px] text-slate-700">
                {company?.pharmacist?.sipa ||
                  "SIPA: 500.16/11151/SIPA/125270016/DPMTSP/SP/2025"}
              </div>
            </div>
          </div>
        </div>

        {/* Right: Subtotal, Potongan, Pajak, Total Akhir */}
        <div className="col-span-4 border-l border-dashed border-black pl-3 space-y-0.5 text-[11px]">
          <div className="flex justify-between">
            <span>Sub Total</span>
            <span>:</span>
            <span className="font-medium text-right w-28">
              {formatDotMatrixNum(sale.subtotal || sale.total_amount)}
            </span>
          </div>

          <div className="flex justify-between">
            <span>Potongan{[sale.discount_percent, sale.nota_discount_percent].some((v: any) => Number(v) > 0) ? ` (${[sale.discount_percent, sale.nota_discount_percent].filter((v: any) => Number(v) > 0).map((v: any) => `${Number(v)}%`).join(" + ")})` : ""}</span>
            <span>:</span>
            <span className="font-medium text-right w-28">
              {formatDotMatrixNum(sale.discount || 0)}
            </span>
          </div>

          <div className="flex justify-between">
            <span>Pajak {sale.tax_percent ? `${sale.tax_percent}%${sale.tax_include ? " (Incl)" : ""}` : "0,00 %"}</span>
            <span>:</span>
            <span className="font-medium text-right w-28">
              {formatDotMatrixNum(sale.tax_amount || 0)}
            </span>
          </div>

          <div className="flex justify-between border-t border-dashed border-black pt-1 font-bold text-xs">
            <span>Total Akhir</span>
            <span>:</span>
            <span className="text-right w-28">{formatDotMatrixNum(sale.total_amount)}</span>
          </div>
        </div>
      </div>

      {/* 4. BOTTOM NOTES & BANK ACCOUNTS matching Image 1 & Image 2 */}
      <div className="grid grid-cols-12 gap-2 border-t border-dashed border-black mt-2 pt-1 text-[9.5px]">
        {/* Left: Delivery notes & Verification rule */}
        <div className="col-span-6 space-y-0.5">
          <div className="font-bold">
            KET : {sale.notes ? sale.notes.toUpperCase() : "KIRIM HARI INI"}
          </div>
        {revisionNotes.length > 0 && (
          <div className="border border-black px-1 py-0.5 my-0.5">
            <div className="font-bold">KETERANGAN REVISI:</div>
            {revisionNotes.map((n, i) => <div key={i}>- {n.toUpperCase()}</div>)}
          </div>
        )}
          <div className="italic">*Wajib di TTD dan Nama Picker dan Checker</div>
          <div className="font-mono text-slate-700">
          {printedByName ? `DICETAK ${formatDateTime(sale.printed_at)} OLEH ${printedByName.toUpperCase()} (CHECKER)` : `${formatDateTime(sale.printed_at || sale.date)} ${sale.user?.username || "ALTHA"}`}
          {copy && <div className="font-bold">SALINAN KE-{copy.no} • {formatDateTime(copy.at)} • {copy.by.toUpperCase()} • ALASAN: {copy.reason.toUpperCase()}</div>}
          </div>
        </div>

        {/* Right: Bank Accounts for Payment */}
        <div className="col-span-6 text-right font-mono text-[9px] leading-tight space-y-0.5">
          {company?.bank_accounts && company.bank_accounts.length > 0 ? (
            company.bank_accounts.map((acc: string, i: number) => (
              <div key={i}>{acc}</div>
            ))
          ) : (
            <>
              <div>Rekening Bank MANDIRI PT. BERKAT JAYA PHARMA no.rek 146-00-1236866-3</div>
              <div>Rekening Bank BRI PT. BERKAT JAYA PHARMA no.rek 0071-01-002042-56-2</div>
              <div>Rekening Bank BCA PT. BERKAT JAYA PHARMA no.rek 6465337900</div>
            </>
          )}
        </div>
      </div>

      {/* 5. CDOB BPOM CERTIFICATE WATERMARK FOOTER */}
      <div className="text-center text-[9px] font-mono text-slate-600 pt-1 border-t border-dashed border-slate-300 mt-1">
        {company?.cdob_cert || "Sertifikat CDOB: CDOB2352/R/4-59333/01/2025"}
      </div>
    </div>
  );
}
