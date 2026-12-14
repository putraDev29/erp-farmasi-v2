/**
 * Pengunci layar saat proses berjalan (simpan, hapus, unggah, impor, ekspor).
 * Dipakai otomatis oleh `api` (post/put/patch/delete & unduhan file), jadi halaman tidak perlu mengaturnya sendiri.
 * - Begitu proses dimulai, semua klik & ketikan pengguna di seluruh halaman diabaikan.
 * - Setelah berhasil, tombol/form yang sama tidak bisa dikirim ulang selama COOLDOWN (mis. saat halaman masih berpindah).
 */
const LINGER = 300; // jeda antar proses beruntun agar layar tidak berkedip & tidak ada celah klik
const MIN_SHOW = 450;
const COOLDOWN = 1500;

type Job = { label: string; paused: boolean };
const jobs = new Set<Job>();
const running = () => Array.from(jobs).filter((j) => !j.paused).length;
let locked = false;
let title = "";
let since = 0;
let timer: ReturnType<typeof setTimeout> | undefined;
const listeners = new Set<() => void>();
const emit = () => listeners.forEach((f) => f());

type Sent = { at: number; button: Element | null; text: string; form: HTMLFormElement | null; values: string; path: string };
let last: Sent | null = null; // aksi terakhir pengguna
let sent: (Sent & { until: number }) | null = null; // aksi terakhir yang berhasil disimpan

const formValues = (f: HTMLFormElement | null) =>
  f ? Array.from(f.elements).map((e: any) => (e.type === "checkbox" || e.type === "radio" ? e.checked : e.value ?? "")).join("\u0001") : "";

export const busyTitle = () => (locked ? title : "");
export const subscribeBusy = (f: () => void) => {
  listeners.add(f);
  return () => { listeners.delete(f); };
};

/** Mulai mengunci layar. Panggil fungsi hasilnya tepat satu kali saat selesai (ok = berhasil). */
export function beginBusy(label: string): (ok?: boolean) => void {
  if (typeof window === "undefined") return () => {};
  clearTimeout(timer);
  if (!locked) since = Date.now();
  const job: Job = { label, paused: false };
  jobs.add(job);
  if (!locked || title !== label) {
    locked = true;
    title = label;
    emit();
  }
  const by = last && Date.now() - last.at < 30000 ? last : null;
  let done = false;
  return (ok = true) => {
    if (done) return;
    done = true;
    if (ok && by) sent = { ...by, until: Date.now() + LINGER + COOLDOWN };
    jobs.delete(job);
    if (running() > 0) return;
    clearTimeout(timer);
    timer = setTimeout(() => {
      locked = false;
      emit();
    }, Math.max(LINGER, MIN_SHOW - (Date.now() - since)));
  };
}

/**
 * Buka kunci sementara karena proses yang berjalan menunggu isian pengguna (mis. kode owner).
 * Panggil fungsi hasilnya setelah isian selesai: layar terkunci lagi bila prosesnya belum tuntas.
 */
export function pauseBusy(): () => void {
  const held = Array.from(jobs).filter((j) => !j.paused);
  held.forEach((j) => { j.paused = true; });
  clearTimeout(timer);
  locked = false;
  emit();
  return () => {
    held.forEach((j) => { j.paused = false; });
    const left = held.filter((j) => jobs.has(j));
    if (!left.length) return;
    clearTimeout(timer);
    if (!locked) since = Date.now();
    locked = true;
    title = left[left.length - 1].label;
    emit();
  };
}

/** Jalankan proses dengan layar terkunci dari awal sampai akhir. */
export async function withBusy<T>(label: string, fn: () => Promise<T> | T): Promise<T> {
  const end = beginBusy(label);
  try {
    const r = await fn();
    end(true);
    return r;
  } catch (e) {
    end(false);
    throw e;
  }
}

/** Lepas kunci segera, mis. saat sesi habis dan halaman dialihkan ke login. */
export function resetBusy() {
  jobs.clear();
  locked = false;
  clearTimeout(timer);
  emit();
}

/** Beri waktu browser menggambar layar tunggu sebelum pekerjaan berat dimulai. */
export const nextPaint = () => new Promise<void>((ok) => setTimeout(ok, 60));

if (typeof window !== "undefined" && !(window as any).__busyGuard) {
  (window as any).__busyGuard = true;
  const stop = (e: Event) => {
    e.preventDefault();
    e.stopImmediatePropagation();
  };
  // Hanya aksi pengguna (isTrusted); klik dari program, mis. memulai unduhan, tetap jalan
  const guard = (e: Event) => {
    if (!e.isTrusted) return;
    if (locked) return stop(e);
    if (e.type !== "click") return;
    const button = (e.target as Element | null)?.closest?.("button,input[type=submit],[role=button]") || null;
    const text = button?.textContent || "";
    if (sent && button && sent.button === button && sent.text === text && sent.path === location.pathname && Date.now() < sent.until) return stop(e);
    const form = (button as HTMLButtonElement | null)?.form || null;
    last = { at: Date.now(), button, text, form, values: formValues(form), path: location.pathname };
  };
  for (const t of ["click", "dblclick", "mousedown", "pointerdown", "keydown", "beforeinput", "paste", "drop"]) window.addEventListener(t, guard, true);
  window.addEventListener("submit", (e) => {
    if (!e.isTrusted) return;
    if (locked) return stop(e);
    const form = e.target as HTMLFormElement;
    const values = formValues(form);
    if (sent && sent.form === form && sent.values === values && sent.path === location.pathname && Date.now() < sent.until) return stop(e);
    const same = last?.form === form && Date.now() - last.at < 1000;
    last = { at: Date.now(), button: same ? last!.button : null, text: same ? last!.text : "", form, values, path: location.pathname };
  }, true);
  window.addEventListener("beforeunload", (e) => {
    if (jobs.size > 0) {
      e.preventDefault();
      e.returnValue = "";
    }
  });
}
