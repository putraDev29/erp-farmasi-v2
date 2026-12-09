// Penyimpanan kabar aktivitas picking/pengecekan dari HP untuk web ERP (Admin).
// Disimpan di localStorage agar tetap terlihat di lonceng setelah halaman dimuat ulang.

export interface FulfillmentWebNotif {
  id: string;
  event: string; // pick_started, pick_done, check_started, check_done, short, check_rejected
  level: "info" | "success" | "warning";
  sale_id: string;
  invoice_no: string;
  title: string;
  body: string;
  at: string;
  href?: string; // tujuan saat diklik (default /sales/fulfillment); pembelian → /purchasing/invoices
  read?: boolean;
}

const KEY = "ff_web_notifs";
const CHANGED = "ff-notifs-changed";
const MAX = 30;

export function loadFulfillmentNotifs(): FulfillmentWebNotif[] {
  if (typeof window === "undefined") return [];
  try {
    return JSON.parse(localStorage.getItem(KEY) || "[]");
  } catch {
    return [];
  }
}

function save(list: FulfillmentWebNotif[]) {
  localStorage.setItem(KEY, JSON.stringify(list.slice(0, MAX)));
  window.dispatchEvent(new Event(CHANGED));
}

export function addFulfillmentNotif(n: FulfillmentWebNotif) {
  save([n, ...loadFulfillmentNotifs().filter((x) => x.id !== n.id)]);
}

export function markFulfillmentNotifsRead() {
  const list = loadFulfillmentNotifs();
  if (list.some((n) => !n.read)) save(list.map((n) => ({ ...n, read: true })));
}

export function clearFulfillmentNotifs() {
  save([]);
}

/** Berlangganan perubahan daftar (tab ini maupun tab lain). Mengembalikan fungsi berhenti. */
export function onFulfillmentNotifsChanged(cb: () => void): () => void {
  const storage = (e: StorageEvent) => {
    if (e.key === KEY) cb();
  };
  window.addEventListener(CHANGED, cb);
  window.addEventListener("storage", storage);
  return () => {
    window.removeEventListener(CHANGED, cb);
    window.removeEventListener("storage", storage);
  };
}
