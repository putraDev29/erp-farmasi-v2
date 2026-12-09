/**
 * SO yang sudah diproses (faktur ada di menu Penjualan) atau selesai: hanya bisa dilihat. Server memeriksa hal yang sama.
 * SO batal TIDAK terkunci: bisa diisi item baru lalu diproses lagi dari awal.
 */
const LOCKED = ["APPROVED", "DIKIRIM", "DITERIMA", "SELESAI", "COMPLETED"];

export const isSalesOrderLocked = (so?: { status?: string } | null) => LOCKED.includes((so?.status || "").toUpperCase());

/** Dokumen (SO / faktur) yang sudah dibatalkan. */
export const isCancelledDoc = (doc?: { status?: string } | null) => ["CANCELLED", "BATAL"].includes((doc?.status || "").toUpperCase());

export const SO_LOCKED_TEXT = "Pesanan sudah diproses dan terkunci. Lanjutkan di menu Penjualan.";
export const SALE_CANCELLED_TEXT = "Faktur sudah dibatalkan dan terkunci. Ubah pesanannya di menu Pesanan Penjualan.";
