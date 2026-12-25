/** Tanggal lokal (YYYY-MM-DD). Jangan pakai toISOString() untuk "hari ini": itu UTC, jam 00:00–07:00 WIB jadi mundur sehari. */
export function localISODate(d: Date = new Date()): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

/** Waktu lokal saat ini dalam format tampilan "dd/MM/yyyy HH:mm:ss". */
export function localDateTimeDisplay(d: Date = new Date()): string {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${p(d.getDate())}/${p(d.getMonth() + 1)}/${d.getFullYear()} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}
