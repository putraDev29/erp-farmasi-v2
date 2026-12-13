/**
 * Waktu pengiriman. Mulai beda per cara kirim (dihitung server: delivery_start_at / delivery_end_at):
 *  SOPIR: dari sopir scan Ambil Barang · SALES: dari diserahkan ke sales · EKSPEDISI: dari diserahkan sampai resi diisi
 *  DIAMBIL: langsung (mulai = selesai, saat diserahkan ke pengambil).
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
  // Nota lama: yang tercatat hanya tanggal terima, bukan jamnya
  if (end < start) return { text: "-", running: false, waiting: false };
  if (!isNaN(end)) return { text: fmtDuration(end - start), running: false, waiting: false };
  return { text: fmtDuration(now - start), running: true, waiting: false };
}

/** "12 Des 14.05" */
export const fmtClock = (s?: string | null) =>
  s ? new Date(s).toLocaleString("id-ID", { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" }) : "";

const STEP: Record<string, [string, string]> = {
  SOPIR: ["Mulai antar", "Foto bukti"],
  SALES: ["Diserahkan ke sales", "Diterima pelanggan"],
  EKSPEDISI: ["Diserahkan ke ekspedisi", "Resi diisi"],
};

/** Jam mulai & selesai sesuai cara kirim, mis. "Mulai antar 12 Des 14.05 → Foto bukti 12 Des 15.10". */
export function deliveryClock(r: DeliveryTimed): string {
  if (!r.delivery_start_at) return "";
  if (r.delivery_type === "DIAMBIL") return `Diserahkan ${fmtClock(r.delivery_start_at)}`;
  const [a, b] = STEP[r.delivery_type || ""] || ["Dikirim", "Diterima"];
  return `${a} ${fmtClock(r.delivery_start_at)}` + (r.delivery_end_at && r.delivery_end_at >= r.delivery_start_at ? ` → ${b} ${fmtClock(r.delivery_end_at)}` : "");
}

/** Waktu checker: dari mengambil nota sampai menyerahkannya ke Pengiriman (scan faktur). */
export function checkerTime(s: { check_started_at?: string | null; checker_sent_at?: string | null; fulfillment_status?: string }): { text: string; clock: string } {
  if (!s.check_started_at) return { text: "-", clock: "" };
  const start = new Date(s.check_started_at).getTime();
  if (s.checker_sent_at) {
    const ms = new Date(s.checker_sent_at).getTime() - start;
    return { text: ms >= 0 ? fmtDuration(ms) : "-", clock: fmtClock(s.checker_sent_at) };
  }
  if (s.fulfillment_status === "CEK") return { text: "Sedang dicek", clock: "" };
  if (s.fulfillment_status === "MENUNGGU_CETAK") return { text: "Belum diserahkan", clock: "" };
  return { text: "-", clock: "" };
}

export const CHECKER_TIME_HINT = "Jam checker menyerahkan nota ke Pengiriman (scan faktur), dan lamanya sejak nota diambil checker.";

export const DELIVERY_TIME_HINT =
  "Waktu pengiriman. Sopir: dari scan Ambil Barang sampai foto bukti. Sales: dari diserahkan sampai dikonfirmasi diterima. Ekspedisi: dari diserahkan sampai resi diisi. Diambil pelanggan: langsung.";
