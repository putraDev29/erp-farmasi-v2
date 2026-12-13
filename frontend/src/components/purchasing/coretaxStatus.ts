/** Hasil pencocokan Pajak Masukan dengan Coretax (dipakai di Daftar & halaman Cocokkan). */
export type CoretaxStatus = "SESUAI" | "BEDA" | "PERLU_KONFIRMASI" | "ISI_NOMOR" | "BELUM_DI_ERP" | "BELUM_DI_CORETAX" | "TIDAK_BERLAKU";

export const CORETAX_STATUS: Record<CoretaxStatus, { label: string; cls: string; help: string }> = {
  BEDA: { label: "Tidak sesuai", cls: "bg-rose-50 text-rose-700 border-rose-200", help: "Pasangannya ada, tetapi nilainya atau nomornya berbeda" },
  PERLU_KONFIRMASI: { label: "Perlu konfirmasi", cls: "bg-amber-50 text-amber-800 border-amber-200", help: "Penjual & nilainya sama, nomornya belum cocok" },
  ISI_NOMOR: { label: "Nomor belum diisi", cls: "bg-teal-50 text-teal-800 border-teal-200", help: "Nilainya sudah sama, tinggal mengisi No. Faktur Pajak di pembelian" },
  BELUM_DI_CORETAX: { label: "Belum di Coretax", cls: "bg-orange-50 text-orange-800 border-orange-200", help: "No. Faktur Pajak sudah diinput di ERP, tetapi tidak ada di data Coretax" },
  BELUM_DI_ERP: { label: "Belum di ERP", cls: "bg-sky-50 text-sky-800 border-sky-200", help: "Faktur pajak ada, pembeliannya belum diinput" },
  SESUAI: { label: "Sesuai", cls: "bg-emerald-50 text-emerald-700 border-emerald-200", help: "Nomor dan nilainya sama" },
  TIDAK_BERLAKU: { label: "Dibatalkan", cls: "bg-slate-100 text-slate-600 border-slate-200", help: "Dibatalkan atau sudah diganti di Coretax, tidak perlu ditindaklanjuti" },
};
