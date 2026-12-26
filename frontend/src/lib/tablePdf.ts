import { api } from "@/lib/api";

export type PdfColumn = { title: string; weight?: number; align?: "L" | "R" | "C" };

/**
 * Cetak langsung sebagai PDF: baris yang sedang tampil dikirim ke server, dibuat PDF, lalu dibuka di tab baru.
 * Tab dibuka saat klik (sebelum menunggu server) supaya tidak diblokir browser; pola sama dengan openApiFile.
 */
export async function openTablePdf(opts: {
  title: string;
  subtitle?: string;
  landscape?: boolean;
  columns: PdfColumn[];
  rows: (string | number | null | undefined)[][];
  footer?: string;
  win?: Window | null; // tab yang sudah dibuka lebih dulu oleh pemanggil
}) {
  const win = opts.win ?? window.open("", "_blank");
  try {
    const res = await api.post(
      "/reports/table-pdf",
      {
        title: opts.title,
        subtitle: opts.subtitle || "",
        landscape: opts.landscape ?? true,
        footer: opts.footer || opts.title,
        columns: opts.columns.map((c) => ({ title: c.title, weight: c.weight || 1, align: c.align || "L" })),
        rows: opts.rows.map((r) => r.map((v) => (v === null || v === undefined ? "" : String(v)))),
      },
      { responseType: "blob" }
    );
    const blob = res.data as Blob;
    const href = URL.createObjectURL(blob.type.includes("pdf") ? blob : new Blob([blob], { type: "application/pdf" }));
    if (win) win.location.href = href;
    else window.location.href = href;
    setTimeout(() => URL.revokeObjectURL(href), 10 * 60 * 1000);
  } catch (e: any) {
    win?.close();
    let msg = "Gagal membuat PDF, coba lagi.";
    try {
      const t = await (e?.response?.data as Blob | undefined)?.text?.();
      if (t) msg = JSON.parse(t)?.message || msg;
    } catch {}
    alert(msg);
  }
}
