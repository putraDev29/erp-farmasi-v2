"use client";

import React, { useMemo, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { FileSpreadsheet, X, Download, Upload, CheckCircle2, AlertTriangle } from "lucide-react";
import { api, formatCurrency, formatDateOnly } from "@/lib/api";
import { withBusy } from "@/lib/busy";
import { buildXlsx, downloadBlob } from "@/lib/xlsxExport";

type ParsedRow = {
  row_no: number;
  invoice_no: string;
  amount_paid: number;
  discount: number;
  notes: string;
  valid: boolean;
  error?: string;
  purchase_id?: string;
  purchase_no?: string;
  pbf_invoice_no?: string;
  purchase_date?: string;
  supplier_id?: string;
  supplier_name?: string;
  remaining: number;
  remaining_after: number;
};

type SaveResult = { supplier: string; ok: boolean; message: string };

const todayIso = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
};

export function ImportPembayaranHutangModal({ onClose }: { onClose: () => void }) {
  const queryClient = useQueryClient();
  const fileRef = useRef<HTMLInputElement>(null);
  const [fileName, setFileName] = useState("");
  const [parsing, setParsing] = useState(false);
  const [downloading, setDownloading] = useState(false);
  const [rows, setRows] = useState<ParsedRow[]>([]);
  const [parseError, setParseError] = useState("");

  const [payDate, setPayDate] = useState(todayIso());
  const [method, setMethod] = useState("TRANSFER");
  const [accountId, setAccountId] = useState("");
  const [checkNo, setCheckNo] = useState("");
  const [notes, setNotes] = useState("");
  const [saving, setSaving] = useState(false);
  const [results, setResults] = useState<SaveResult[]>([]);

  const { data: cashAccounts = [] } = useQuery({
    queryKey: ["cash-bank-accounts"],
    queryFn: async () => {
      const res = await api.get("/accounting/accounts");
      const list = res.data?.data || [];
      return list.filter(
        (a: any) => !a.is_header && (a.subtype === "CASH_BANK" || (a.code && a.code.startsWith("1-11")))
      );
    },
  });
  const { data: banks = [] } = useQuery({
    queryKey: ["banks"],
    queryFn: async () => (await api.get("/banks")).data?.data || [],
  });

  const validRows = rows.filter((r) => r.valid);
  const groups = useMemo(() => {
    const m = new Map<string, { supplierId: string; supplierName: string; rows: ParsedRow[] }>();
    for (const r of validRows) {
      const k = r.supplier_id || "";
      if (!m.has(k)) m.set(k, { supplierId: k, supplierName: r.supplier_name || "-", rows: [] });
      m.get(k)!.rows.push(r);
    }
    return Array.from(m.values());
  }, [validRows]);
  const totalPaid = validRows.reduce((s, r) => s + r.amount_paid, 0);
  const totalDisc = validRows.reduce((s, r) => s + r.discount, 0);

  // Template berisi seluruh faktur yang masih punya sisa hutang; user cukup mengisi Jumlah Bayar
  const downloadTemplate = async () => withBusy("Menyiapkan file...", async () => {
    setDownloading(true);
    try {
      const res = await api.get("/purchases?has_debt=true&is_verified=true&sort_by=date&sort_dir=asc");
      const list: any[] = (res.data?.data || []).filter((p: any) => Number(p.remaining_amount) > 0.01);
      const blob = buildXlsx(
        "Pembayaran Hutang",
        [
          { header: "No Faktur", width: 20 },
          { header: "No Faktur Supplier", width: 20 },
          { header: "Supplier", width: 30 },
          { header: "Tanggal", width: 12 },
          { header: "Jatuh Tempo", width: 12 },
          { header: "Sisa Hutang", type: "number" },
          { header: "Jumlah Bayar", type: "number" },
          { header: "Potongan", type: "number" },
          { header: "Keterangan", width: 30 },
        ],
        list.map((p) => [
          p.invoice_no,
          p.pbf_invoice_no || "",
          p.supplier?.name || "",
          String(p.date || "").slice(0, 10),
          String(p.due_date || "").slice(0, 10),
          Number(p.remaining_amount) || 0,
          null,
          null,
          "",
        ]),
        "Isi kolom Jumlah Bayar (dan Potongan bila ada). Baris yang dikosongkan diabaikan."
      );
      downloadBlob(blob, `template-pembayaran-hutang_${todayIso()}.xlsx`);
    } catch (err: any) {
      alert("Gagal membuat template: " + (err?.response?.data?.message || err?.message));
    } finally {
      setDownloading(false);
    }
  });

  const handleFile = async (file?: File | null) => {
    if (!file) return;
    if (file.size > 5 * 1024 * 1024) {
      setParseError("Ukuran file maksimal 5 MB");
      return;
    }
    setFileName(file.name);
    setParseError("");
    setRows([]);
    setResults([]);
    setParsing(true);
    try {
      const fd = new FormData();
      fd.append("file", file);
      const res = await api.post("/purchases/payments/import/parse", fd, {
        headers: { "Content-Type": "multipart/form-data" },
      });
      setRows(res.data?.data?.rows || []);
    } catch (err: any) {
      setParseError(err?.response?.data?.message || err?.message || "File gagal dibaca");
    } finally {
      setParsing(false);
      if (fileRef.current) fileRef.current.value = "";
    }
  };

  const handleProcess = async () => {
    if (validRows.length === 0) return alert("Tidak ada baris valid untuk diproses.");
    if (!accountId) return alert("Pilih akun Kas / Bank sumber pembayaran.");
    if (method === "CEK_BG") {
      if (!checkNo.trim()) return alert("Isi nomor BG / Cek.");
      if (groups.length > 1) return alert("Pembayaran BG / Cek hanya bisa untuk satu supplier per import.");
    }
    const latestInvoiceDate = validRows.reduce(
      (min, r) => (r.purchase_date && r.purchase_date.slice(0, 10) > min ? r.purchase_date.slice(0, 10) : min),
      ""
    );
    if (latestInvoiceDate && payDate < latestInvoiceDate) {
      return alert(`Tanggal bayar tidak boleh sebelum tanggal faktur terbaru yang dibayar (${formatDateOnly(latestInvoiceDate)}).`);
    }
    if (
      !confirm(
        `Proses ${validRows.length} faktur dari ${groups.length} supplier?\n` +
          `Total bayar ${formatCurrency(totalPaid)}${totalDisc > 0 ? `, potongan ${formatCurrency(totalDisc)}` : ""}.\n` +
          `Setiap supplier dibuat satu dokumen pembayaran hutang.`
      )
    )
      return;

    setSaving(true);
    const linkedBank = (banks as any[]).find((b) => b.account_id === accountId);
    const out: SaveResult[] = [];
    for (const g of groups) {
      const allocs = g.rows.map((r) => ({
        purchase_id: r.purchase_id,
        amount_paid: r.amount_paid,
        discount: r.discount,
      }));
      const rowNotes = g.rows.map((r) => r.notes).filter(Boolean);
      try {
        const res = await api.post("/purchases/payments", {
          supplier_id: g.supplierId,
          account_id: accountId,
          bank_id: linkedBank?.id || undefined,
          payment_method: method,
          date: payDate,
          check_no: method === "CEK_BG" ? checkNo.trim() : "",
          notes: [notes.trim() || `Import pembayaran hutang (${fileName})`, ...rowNotes].join(" | "),
          allocations: allocs,
          items: allocs.map((a) => ({ purchase_id: a.purchase_id, amount: a.amount_paid, discount: a.discount })),
        });
        out.push({ supplier: g.supplierName, ok: true, message: `${res.data?.data?.payment_no || "Tersimpan"} (${g.rows.length} faktur)` });
      } catch (err: any) {
        out.push({ supplier: g.supplierName, ok: false, message: err?.response?.data?.message || err?.message || "Gagal" });
      }
    }
    setResults(out);
    setSaving(false);
    queryClient.invalidateQueries({ queryKey: ["supplier-payments"] });
    queryClient.invalidateQueries({ queryKey: ["purchases"] });
    queryClient.invalidateQueries({ queryKey: ["unpaid-debts-all"] });
    queryClient.invalidateQueries({ queryKey: ["bg-checks"] });
  };

  const done = results.length > 0;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
      <div className="bg-white rounded-xl shadow-xl w-full max-w-5xl max-h-[92vh] flex flex-col text-xs">
        <div className="flex items-center justify-between border-b px-4 py-2.5">
          <h3 className="font-bold text-sm text-slate-800 flex items-center gap-1.5">
            <FileSpreadsheet className="w-4 h-4 text-emerald-600" />
            Import Data Pembayaran Hutang (Excel / CSV)
          </h3>
          <button type="button" onClick={onClose} className="p-1 hover:bg-slate-100 rounded">
            <X className="w-4 h-4 text-slate-500" />
          </button>
        </div>

        <div className="flex-1 min-h-0 overflow-auto p-4 space-y-3">
          {/* Langkah 1 & 2 */}
          <div className="grid md:grid-cols-2 gap-3">
            <div className="border border-slate-200 rounded p-3 bg-slate-50 space-y-1.5">
              <div className="font-semibold text-slate-700">1. Download template</div>
              <p className="text-slate-500">
                Template berisi semua faktur yang masih punya sisa hutang. Isi kolom <b>Jumlah Bayar</b> (dan{" "}
                <b>Potongan</b> bila ada); baris yang dikosongkan diabaikan. Kolom wajib: <b>No Faktur</b> &amp;{" "}
                <b>Jumlah Bayar</b> — No Faktur boleh nomor internal atau nomor faktur supplier.
              </p>
              <button
                type="button"
                onClick={downloadTemplate}
                disabled={downloading}
                className="h-6 px-3 bg-white border border-slate-300 hover:bg-slate-100 rounded font-semibold inline-flex items-center gap-1 disabled:opacity-50"
              >
                <Download className="w-3.5 h-3.5" />
                {downloading ? "Membuat..." : "Download Template (.xlsx)"}
              </button>
            </div>
            <div
              className="border-2 border-dashed border-slate-300 rounded p-3 text-center hover:border-teal-500 transition cursor-pointer bg-slate-50 flex flex-col items-center justify-center"
              onClick={() => fileRef.current?.click()}
              onDragOver={(e) => e.preventDefault()}
              onDrop={(e) => {
                e.preventDefault();
                handleFile(e.dataTransfer.files?.[0]);
              }}
            >
              <Upload className="w-6 h-6 text-slate-400 mb-1" />
              <p className="text-slate-600 font-semibold">
                {parsing ? "Membaca file..." : fileName ? `File: ${fileName} (klik untuk ganti)` : "2. Pilih file atau drag ke sini"}
              </p>
              <p className="text-[10px] text-slate-400 mt-0.5">Format: .XLSX atau .CSV (maks. 5 MB)</p>
              <input
                ref={fileRef}
                type="file"
                accept=".xlsx,.csv"
                className="hidden"
                onChange={(e) => handleFile(e.target.files?.[0])}
              />
            </div>
          </div>

          {parseError && (
            <div className="bg-rose-50 border border-rose-200 text-rose-700 rounded p-2 font-semibold">{parseError}</div>
          )}

          {/* Pratinjau */}
          {rows.length > 0 && (
            <>
              <div className="flex flex-wrap gap-3 font-semibold">
                <span className="text-emerald-700">{validRows.length} baris valid</span>
                {rows.length - validRows.length > 0 && (
                  <span className="text-rose-600">{rows.length - validRows.length} baris bermasalah (tidak diproses)</span>
                )}
                <span className="text-slate-600">{groups.length} supplier</span>
                <span className="text-slate-800">Total bayar {formatCurrency(totalPaid)}</span>
                {totalDisc > 0 && <span className="text-slate-800">Potongan {formatCurrency(totalDisc)}</span>}
              </div>
              <div className="max-h-64 overflow-auto border border-slate-200 rounded">
                <table className="w-full">
                  <thead className="bg-slate-100 text-slate-700 sticky top-0">
                    <tr>
                      <th className="py-1 px-2 text-left">Baris</th>
                      <th className="py-1 px-2 text-left">No Faktur</th>
                      <th className="py-1 px-2 text-left">Supplier</th>
                      <th className="py-1 px-2 text-right">Sisa Hutang</th>
                      <th className="py-1 px-2 text-right">Bayar</th>
                      <th className="py-1 px-2 text-right">Potongan</th>
                      <th className="py-1 px-2 text-right">Sisa Setelah</th>
                      <th className="py-1 px-2 text-left">Status</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((r) => (
                      <tr key={r.row_no} className={`border-t border-slate-100 ${r.valid ? "" : "bg-rose-50/60"}`}>
                        <td className="py-0.5 px-2 text-slate-500">{r.row_no}</td>
                        <td className="py-0.5 px-2 font-semibold">
                          {r.purchase_no || r.invoice_no}
                          {r.pbf_invoice_no && r.pbf_invoice_no !== r.purchase_no && (
                            <span className="text-slate-400 font-normal"> / {r.pbf_invoice_no}</span>
                          )}
                        </td>
                        <td className="py-0.5 px-2">{r.supplier_name || "-"}</td>
                        <td className="py-0.5 px-2 text-right">{r.remaining ? formatCurrency(r.remaining) : "-"}</td>
                        <td className="py-0.5 px-2 text-right font-semibold">{formatCurrency(r.amount_paid)}</td>
                        <td className="py-0.5 px-2 text-right">{r.discount ? formatCurrency(r.discount) : "-"}</td>
                        <td className="py-0.5 px-2 text-right">{r.valid ? formatCurrency(r.remaining_after) : "-"}</td>
                        <td className="py-0.5 px-2">
                          {r.valid ? (
                            <span className="text-emerald-700 inline-flex items-center gap-1">
                              <CheckCircle2 className="w-3 h-3" /> OK
                            </span>
                          ) : (
                            <span className="text-rose-600 inline-flex items-center gap-1">
                              <AlertTriangle className="w-3 h-3" /> {r.error}
                            </span>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              {/* Langkah 3 */}
              {!done && validRows.length > 0 && (
                <div className="border border-slate-200 rounded p-3 grid grid-cols-12 gap-2 items-end">
                  <div className="col-span-12 font-semibold text-slate-700">3. Data pembayaran</div>
                  <div className="col-span-2">
                    <label className="block text-slate-600 mb-0.5">Tanggal Bayar</label>
                    <input
                      type="date"
                      value={payDate}
                      max={todayIso()}
                      onChange={(e) => setPayDate(e.target.value || todayIso())}
                      className="w-full h-6 px-1 border border-slate-300 rounded"
                    />
                  </div>
                  <div className="col-span-2">
                    <label className="block text-slate-600 mb-0.5">Metode</label>
                    <select value={method} onChange={(e) => setMethod(e.target.value)} className="w-full h-6 px-1 border border-slate-300 rounded bg-white">
                      <option value="TUNAI">Tunai</option>
                      <option value="TRANSFER">Transfer Bank</option>
                      <option value="CEK_BG">BG / Cek</option>
                    </select>
                  </div>
                  <div className="col-span-3">
                    <label className="block text-slate-600 mb-0.5">Akun Kas / Bank</label>
                    <select value={accountId} onChange={(e) => setAccountId(e.target.value)} className="w-full h-6 px-1 border border-slate-300 rounded bg-white">
                      <option value="">-- Pilih akun --</option>
                      {(cashAccounts as any[]).map((a) => (
                        <option key={a.id} value={a.id}>
                          {a.code} - {a.name}
                        </option>
                      ))}
                    </select>
                  </div>
                  {method === "CEK_BG" && (
                    <div className="col-span-2">
                      <label className="block text-slate-600 mb-0.5">No BG / Cek</label>
                      <input value={checkNo} onChange={(e) => setCheckNo(e.target.value)} className="w-full h-6 px-2 border border-slate-300 rounded" />
                    </div>
                  )}
                  <div className={method === "CEK_BG" ? "col-span-3" : "col-span-5"}>
                    <label className="block text-slate-600 mb-0.5">Catatan</label>
                    <input
                      value={notes}
                      onChange={(e) => setNotes(e.target.value)}
                      placeholder={`Import pembayaran hutang (${fileName})`}
                      className="w-full h-6 px-2 border border-slate-300 rounded"
                    />
                  </div>
                </div>
              )}
            </>
          )}

          {done && (
            <div className="border border-slate-200 rounded p-3 space-y-1">
              <div className="font-semibold text-slate-700">Hasil proses</div>
              {results.map((r, i) => (
                <div key={i} className={r.ok ? "text-emerald-700" : "text-rose-600"}>
                  {r.ok ? "✓" : "✗"} {r.supplier}: {r.message}
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="flex justify-end gap-2 border-t px-4 py-2.5">
          <button
            type="button"
            onClick={onClose}
            className="px-3 h-7 border border-slate-300 rounded font-semibold text-slate-600 hover:bg-slate-100"
          >
            {done ? "Tutup" : "Batal"}
          </button>
          {!done && (
            <button
              type="button"
              onClick={handleProcess}
              disabled={saving || parsing || validRows.length === 0}
              className="px-4 h-7 bg-teal-600 hover:bg-teal-700 text-white rounded font-bold disabled:opacity-50"
            >
              {saving ? "Memproses..." : `Proses ${validRows.length} Faktur`}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
