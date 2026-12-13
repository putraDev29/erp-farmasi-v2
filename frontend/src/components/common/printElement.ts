/** Cetak satu elemen saja (bukan seluruh halaman) memakai stylesheet halaman ini. */
export function printElement(el: HTMLElement | null, title: string) {
  if (!el) return;
  const w = window.open("", "_blank", "width=900,height=700");
  if (!w) return;
  const styles = Array.from(document.querySelectorAll('link[rel="stylesheet"], style'))
    .map((n) => n.outerHTML)
    .join("\n");
  w.document.write(
    `<!DOCTYPE html><html><head><title>${String(title).replace(/[&<>"]/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" } as Record<string, string>)[ch])}</title>${styles}</head><body style="background:#fff;padding:16px">${el.outerHTML}</body></html>`
  );
  w.document.close();
  const go = () => {
    w.focus();
    w.print();
  };
  if (w.document.readyState === "complete") setTimeout(go, 300);
  else w.addEventListener("load", () => setTimeout(go, 300));
}
