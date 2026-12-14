"use client";

import React, { useRef, useState } from "react";
import { FakturPaper, FakturCopyInfo } from "./FakturPaper";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { Printer, X, AlertTriangle, CheckCircle, ShieldCheck } from "lucide-react";
import { api } from "@/lib/api";
import { SendWhatsAppButton } from "@/components/common/SendWhatsAppModal";

interface FakturPenjualanDotMatrixModalProps {
  isOpen: boolean;
  onClose: () => void;
  saleId?: string | null;
  orderId?: string | null;
  onPrintSuccess?: () => void;
}

export const FakturPenjualanDotMatrixModal: React.FC<FakturPenjualanDotMatrixModalProps> = ({
  isOpen,
  onClose,
  saleId,
  orderId,
  onPrintSuccess,
}) => {
  const queryClient = useQueryClient();
  const printAreaRef = useRef<HTMLDivElement>(null);
  // Faktur alur picking: asli dicetak Checker; Admin cetak ulang bertanda SALINAN + alasan
  const [copyInfo, setCopyInfo] = useState<FakturCopyInfo | null>(null);
  const [askCopy, setAskCopy] = useState(false);
  const [copyReason, setCopyReason] = useState("");
  const [copyBusy, setCopyBusy] = useState(false);

  const isOrderMode = Boolean(orderId && !saleId);
  const activeId = saleId || orderId;

  // Fetch print data
  const { data: printData, isLoading, refetch } = useQuery({
    queryKey: [isOrderMode ? "sales-order-print-data" : "sale-print-data", activeId],
    queryFn: async () => {
      if (!activeId) return null;
      const endpoint = isOrderMode ? `/sales/orders/${activeId}/print-data` : `/sales/${activeId}/print-data`;
      const res = await api.get(endpoint);
      return res.data?.data || null;
    },
    enabled: isOpen && !!activeId,
  });

  const sale = printData?.sale || printData?.sales_order;
  const company = printData?.company;

  // Print mutation (marks as printed in DB - ONLY ALLOWED ONCE)
  const printMutation = useMutation({
    mutationFn: async (id: string) => {
      const endpoint = isOrderMode ? `/sales/orders/${id}/print` : `/sales/${id}/print`;
      return await api.post(endpoint);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["sales-orders"] });
      queryClient.invalidateQueries({ queryKey: ["sales-invoices"] });
      queryClient.invalidateQueries({ queryKey: ["sales-invoices-detail", activeId] });
      queryClient.invalidateQueries({ queryKey: ["sale-print-data", activeId] });
      queryClient.invalidateQueries({ queryKey: ["sales-order-print-data", activeId] });
      refetch();
      if (onPrintSuccess) onPrintSuccess();

      // Trigger native browser print
      setTimeout(() => {
        window.print();
      }, 150);
    },
    onError: (err: any) => {
      alert(
        err.response?.data?.message ||
          "Gagal memproses cetak: Faktur ini sudah pernah dicetak sebelumnya."
      );
    },
  });

  if (!isOpen || !activeId) return null;

  const isAlreadyPrinted = sale?.is_printed || (sale?.print_count || 0) > 0;
  const legacyReady = sale?.fulfillment_status === "SIAP_KIRIM" && !sale?.is_printed;
  const viaChecker = Boolean(printData?.via_checker) && !legacyReady;

  const printCopy = async () => {
    if (!copyReason.trim()) return alert("Isi alasan cetak ulang (mis. faktur rusak / hilang).");
    setCopyBusy(true);
    try {
      const res = await api.post(`/sales/${activeId}/print`, { copy: true, reason: copyReason.trim() });
      const d = res.data?.data || {};
      setCopyInfo({ no: d.copy_no || 2, by: d.printed_by || "", at: d.printed_at || new Date().toISOString(), reason: copyReason.trim() });
      setAskCopy(false);
      setTimeout(() => window.print(), 200);
    } catch (e: any) {
      alert(e?.response?.data?.message || e.message);
    } finally {
      setCopyBusy(false);
    }
  };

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

  const handlePrintClick = () => {
    if (isAlreadyPrinted) {
      alert(
        "PERINGATAN REGULASI PBF / CDOB:\nFaktur Penjualan ini sudah pernah dicetak sebelumnya!\nCetak faktur fisik asli hanya diizinkan 1 (satu) kali."
      );
      return;
    }

    if (
      confirm(
        "Cetak Faktur Penjualan ke Kertas Continuous Form?\n\nPERHATIAN: Faktur hanya dapat dicetak 1 KALI. Setelah dicetak, tombol cetak akan otomatis dinonaktifkan."
      )
    ) {
      printMutation.mutate(activeId);
    }
  };

  return (
    <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-2xs flex flex-col items-center justify-center p-2 sm:p-4 overflow-y-auto">
      {/* Container Card */}
      <div className="bg-slate-800 text-white rounded-xl shadow-2xl border border-slate-700 w-full max-w-5xl flex flex-col max-h-[95vh] overflow-hidden">
        {/* Top Control Bar (Screen Only) */}
        <div className="px-4 py-2.5 bg-slate-900 border-b border-slate-700 flex flex-wrap items-center justify-between gap-2 shrink-0 print:hidden">
          <div className="flex items-center gap-2">
            <span className="font-bold text-sm tracking-wide flex items-center gap-1.5 text-emerald-400">
              <Printer className="w-4 h-4 text-emerald-400" />
              <span>Format Cetak Faktur Penjualan (Kertas Continuous Form Dot Matrix)</span>
            </span>
            {isAlreadyPrinted ? (
              <span className="px-2 py-0.5 bg-slate-700 text-amber-300 border border-amber-400/40 rounded text-[11px] font-bold flex items-center gap-1">
                <AlertTriangle className="w-3.5 h-3.5 text-amber-400" />
                <span>SUDAH DICETAK (Terkunci)</span>
              </span>
            ) : (
              <span className="px-2 py-0.5 bg-emerald-950 text-emerald-300 border border-emerald-500/50 rounded text-[11px] font-bold flex items-center gap-1">
                <CheckCircle className="w-3.5 h-3.5 text-emerald-400" />
                <span>Siap Cetak (1 Kali)</span>
              </span>
            )}
          </div>

          <div className="flex items-center gap-2">
            <SendWhatsAppButton path={activeId ? `/sales/${activeId}` : null} title="Kirim faktur ini ke WhatsApp pelanggan"
              className="h-7 px-3 bg-[#128c7e] hover:bg-[#0e7266] text-white font-bold rounded text-xs flex items-center gap-1.5 transition disabled:opacity-40" />
            {viaChecker ? (
              isAlreadyPrinted ? (
                askCopy ? (
                  <div className="flex items-center gap-1.5">
                    <input autoFocus value={copyReason} onChange={(e) => setCopyReason(e.target.value)} onKeyDown={(e) => e.key === "Enter" && printCopy()}
                      placeholder="Alasan cetak ulang (wajib)" className="h-7 w-64 px-2 rounded text-xs text-slate-900" />
                    <button type="button" onClick={printCopy} disabled={copyBusy} className="h-7 px-3 rounded bg-amber-500 hover:bg-amber-600 text-white text-xs font-bold disabled:opacity-50">
                      {copyBusy ? "Memproses..." : "Cetak SALINAN"}
                    </button>
                    <button type="button" onClick={() => setAskCopy(false)} className="h-7 px-2 rounded border border-slate-600 text-xs">Batal</button>
                  </div>
                ) : (
                  <button type="button" onClick={() => setAskCopy(true)} className="h-7 px-4 rounded text-xs font-bold flex items-center gap-1.5 bg-amber-500 hover:bg-amber-600 text-white"
                    title="Faktur asli sudah dicetak Checker. Cetak ulang diberi tanda SALINAN dan dicatat.">
                    <Printer className="w-3.5 h-3.5" /> Cetak Ulang (SALINAN)
                  </button>
                )
              ) : (
                <span className="px-2.5 py-1 rounded bg-slate-700 text-amber-200 text-[11px] font-semibold border border-amber-400/40">
                  Faktur asli dicetak Checker setelah lulus cek (HP Checker → Cetak Faktur)
                </span>
              )
            ) : (
            <button
              type="button"
              disabled={isAlreadyPrinted || printMutation.isPending || isLoading}
              onClick={handlePrintClick}
              className={`h-7 px-4 rounded text-xs font-bold flex items-center gap-1.5 shadow-md transition active:scale-95 ${
                isAlreadyPrinted
                  ? "bg-slate-700 text-slate-400 cursor-not-allowed border border-slate-600"
                  : "bg-[#00c875] hover:bg-[#00b066] text-white cursor-pointer active:scale-95"
              }`}
              title={
                isAlreadyPrinted
                  ? "Faktur sudah dicetak sebelumnya. Hanya diizinkan cetak 1 kali."
                  : "Cetak Faktur Sekarang"
              }
            >
              <Printer className="w-3.5 h-3.5" />
              <span>
                {printMutation.isPending
                  ? "Memproses..."
                  : isAlreadyPrinted
                  ? "Sudah Cetak Faktur"
                  : "Cetak Faktur Sekarang"}
              </span>
            </button>
            )}

            <button
              type="button"
              onClick={onClose}
              className="h-7 px-3 bg-slate-800 hover:bg-slate-700 text-slate-300 hover:text-white rounded text-xs font-medium border border-slate-600 transition"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>

        {/* Paper Container (Screen Simulation + Print) */}
        <div className="flex-1 overflow-auto p-4 bg-slate-900/90 flex justify-center print:p-0 print:bg-white print:m-0">
          {isLoading ? (
            <div className="py-24 text-center text-slate-400">
              Menyiapkan data cetak faktur dot matrix...
            </div>
          ) : !sale ? (
            <div className="py-24 text-center text-red-400">
              Data transaksi faktur penjualan tidak ditemukan.
            </div>
          ) : (
            <FakturPaper
              sale={sale}
              company={company}
              revisionNotes={printData?.revision_notes || []}
              printedByName={printData?.printed_by_name || ""}
              copy={copyInfo}
            />
          )}
        </div>
      </div>

      {/* Global Print CSS */}
      <style jsx global>{`
        @media print {
          body * {
            visibility: hidden;
          }
          #printable-dotmatrix-invoice,
          #printable-dotmatrix-invoice * {
            visibility: visible;
          }
          #printable-dotmatrix-invoice {
            position: absolute;
            left: 0;
            top: 0;
            width: 100% !important;
            max-width: 100% !important;
            margin: 0 !important;
            padding: 8mm !important;
            border: none !important;
            box-shadow: none !important;
            background: white !important;
            color: black !important;
            font-family: "Courier New", Courier, monospace !important;
          }
          @page {
            size: auto;
            margin: 0mm;
          }
        }
      `}</style>
    </div>
  );
};
