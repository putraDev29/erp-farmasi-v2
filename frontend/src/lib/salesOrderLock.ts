/**
 * SO yang sudah diproses (faktur ada di menu Penjualan) atau selesai: hanya bisa dilihat. Server memeriksa hal yang sama.
 * SO batal TIDAK terkunci: bisa diisi item baru lalu diproses lagi dari awal.
 */
const LOCKED = ["APPROVED", "DIKIRIM", "DITERIMA", "SELESAI", "COMPLETED"];

export const isSalesOrderLocked = (so?: { status?: string } | null) => LOCKED.includes((so?.status || "").toUpperCase());

/** Dokumen (SO / faktur) yang sudah dibatalkan. */
export const isCancelledDoc = (doc?: { status?: string } | null) => ["CANCELLED", "BATAL"].includes((doc?.status || "").toUpperCase());

/** Akun Sales / SPV / Manager melihat pesanan timnya, tetapi hanya mengubah pesanan buatannya sendiri. Server memeriksa hal yang sama. */
export const isOthersOrder = (so?: { created_by?: string } | null, user?: { id: string; roles?: any[] } | null) =>
  !!so?.created_by && !!user && so.created_by !== user.id &&
  (user.roles || []).some((r) => { const n = (typeof r === "string" ? r : r?.name || "").toUpperCase(); return n.includes("SALES") && !n.includes("ADMIN"); });
export const SO_OTHERS_TEXT = "Pesanan ini dibuat orang lain. Anda hanya bisa melihat; yang mengubah pembuatnya atau Admin.";

export const SO_LOCKED_TEXT = "Pesanan sudah diproses dan terkunci. Lanjutkan di menu Penjualan.";
export const SALE_CANCELLED_TEXT = "Faktur sudah dibatalkan dan terkunci. Ubah pesanannya di menu Pesanan Penjualan.";
