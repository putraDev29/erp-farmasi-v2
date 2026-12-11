/**
 * Waktu pengiriman. Mulai beda per cara kirim (dihitung server: delivery_start_at / delivery_end_at):
 *  SOPIR: dari sopir scan Ambil Barang · SALES: dari diserahkan ke sales · EKSPEDISI: dari diserahkan sampai resi diisi
 *  DIAMBIL: langsung.
 */
export type DeliveryTimed = { delivery_type?: string; delivery_start_at?: string | null; delivery_end_at?: string | null; status?: string };

export function fmtDuration(ms: number): string {
  const min = Math.max(0, Math.floor(ms / 60000));
  const d = Math.floor(min / 1440), h = Math.floor((min % 1440) / 60), m = min % 60;
  if (d > 0) return `${d} hr ${h} jam`;
  if (h > 0) return `${h} jam ${m} mnt`;
  return `${m} mnt`;
}

/** text = untuk tabel; running = masih berjalan (pakai warna); waiting = belum mulai (sopir belum ambil). */
export function deliveryTime(r: DeliveryTimed, now = Date.now()): { text: string; running: boolean; waiting: boolean } {
  const start = r.delivery_start_at ? new Date(r.delivery_start_at).getTime() : NaN;
  const end = r.delivery_end_at ? new Date(r.delivery_end_at).getTime() : NaN;
  if (r.delivery_type === "DIAMBIL" && !isNaN(start)) return { text: "Langsung", running: false, waiting: false };
  if (isNaN(start)) {
    if (r.delivery_type === "SOPIR" && isNaN(end)) return { text: "Belum diambil sopir", running: false, waiting: true };
    return { text: "-", running: false, waiting: false };
  }
  if (!isNaN(end)) return { text: fmtDuration(end - start), running: false, waiting: false };
  return { text: fmtDuration(now - start), running: true, waiting: false };
}

export const DELIVERY_TIME_HINT =
  "Waktu pengiriman. Sopir: dari scan Ambil Barang sampai foto bukti. Sales: dari diserahkan sampai dikonfirmasi diterima. Ekspedisi: dari diserahkan sampai resi diisi. Diambil pelanggan: langsung.";
