import axios, { type AxiosRequestConfig } from "axios";
import { needsApproval, requestApproval } from "./approval";
import { beginBusy, resetBusy } from "./busy";
import { compressFormDataImages } from "./imageCompress";

declare module "axios" {
  export interface AxiosRequestConfig {
    /** true = proses latar belakang, layar tidak dikunci */
    silent?: boolean;
  }
}

export const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || "/api/v1";
export const BACKEND_BASE_URL = API_BASE_URL.replace(/\/api\/v1\/?$/, "");

export function resolveBackendFileUrl(path?: string | null): string {
  if (!path) return "";
  if (path.startsWith("http://") || path.startsWith("https://") || path.startsWith("data:")) {
    return path;
  }
  const cleanPath = path.startsWith("/") ? path : `/${path}`;
  return `${BACKEND_BASE_URL}${cleanPath}`;
}

export const api = axios.create({
  baseURL: API_BASE_URL,
  headers: {
    "Content-Type": "application/json",
  },
  // Sesi web = cookie HttpOnly (tidak terbaca skrip halaman)
  withCredentials: true,
});

api.interceptors.request.use(async (config) => {
  // Foto di form unggahan dikecilkan dulu agar cepat terkirim & hemat ruang
  if (typeof window !== "undefined" && config.data instanceof FormData) {
    config.data = await compressFormDataImages(config.data);
  }
  if (typeof window !== "undefined") {
    // Sesi lama (token di localStorage) tetap dikirim sekali sampai dipindah ke cookie, lalu dihapus
    const legacy = localStorage.getItem("token");
    if (legacy) {
      config.headers.Authorization = `Bearer ${legacy}`;
    }
    // Tampilan data: cabang aktif (default) atau semua cabang di unit usaha aktif
    if (localStorage.getItem("branch_view") === "all") {
      config.headers["X-Branch-View"] = "all";
    }
  }
  return config;
});

api.interceptors.response.use(
  (response) => response,
  (error) => {
    if (error.response?.status === 401 && typeof window !== "undefined") {
      if (!window.location.pathname.includes("/login")) {
        // Sesi diakhiri Superadmin / sesi lama: tampilkan alasannya di halaman login
        const m = String(error.response?.data?.message || "");
        if (/sesi/i.test(m)) sessionStorage.setItem("logout_reason", m);
        localStorage.removeItem("token");
        localStorage.removeItem("user");
        resetBusy();
        window.location.href = "/login";
      }
    }
    return Promise.reject(error);
  }
);

// ===== Kunci layar & cegah kirim ganda untuk semua halaman (lihat lib/busy) =====
const bodyKey = (data: unknown): string => {
  if (data instanceof FormData) return JSON.stringify(Array.from(data.entries()).map(([k, v]) => [k, v instanceof File ? [v.name, v.size, v.lastModified] : v]));
  try {
    return JSON.stringify(data) ?? "";
  } catch {
    return String(Math.random());
  }
};
const busyLabel = (method: string, url: string, data: unknown) => {
  if (/import/i.test(url)) return "Mengimpor data...";
  if (/^\/auth\//.test(url)) return "Memproses...";
  if (method === "delete") return "Menghapus data...";
  if (data instanceof FormData) return "Mengunggah file...";
  return "Memproses data...";
};
const inFlight = new Map<string, Promise<any>>();
/** Permintaan yang persis sama dan belum selesai tidak dikirim dua kali; pemanggil kedua menerima hasil yang pertama. */
function guarded(method: string, url: string, data: unknown, config: AxiosRequestConfig | undefined, raw: (config?: AxiosRequestConfig) => Promise<any>): Promise<any> {
  if (typeof window === "undefined") return raw(config);
  const label = busyLabel(method, url, data);
  const attempt = (headers?: Record<string, string>) => {
    const cfg = headers ? { ...config, headers: { ...config?.headers, ...headers } } : config;
    if (config?.silent) return raw(cfg);
    const end = beginBusy(label);
    return raw(cfg).then((r) => { end(true); return r; }, (e) => { end(false); throw e; });
  };
  // Ubah / hapus transaksi yang perlu kode owner: minta alasan & kode, lalu kirim ulang permintaan yang sama
  const send = () => attempt().catch((e) => { if (!needsApproval(e)) throw e; return requestApproval(e, attempt, data); });
  if (config?.silent) return send();
  const key = [method, url, JSON.stringify(config?.params) || "", bodyKey(data)].join(" ");
  const same = inFlight.get(key);
  if (same) return same;
  const p = send().finally(() => inFlight.delete(key));
  inFlight.set(key, p);
  return p;
}
for (const m of ["post", "put", "patch"] as const) {
  const raw = api[m].bind(api) as (url: string, data?: unknown, config?: AxiosRequestConfig) => Promise<any>;
  (api as any)[m] = (url: string, data?: unknown, config?: AxiosRequestConfig) => guarded(m, url, data, config, (cfg) => raw(url, data, cfg));
}
const rawDelete = api.delete.bind(api) as (url: string, config?: AxiosRequestConfig) => Promise<any>;
(api as any).delete = (url: string, config?: AxiosRequestConfig) => guarded("delete", url, config?.data, config, (cfg) => rawDelete(url, cfg));
// Unduhan file dari server ikut mengunci layar; GET biasa (memuat tampilan) tidak
const rawGet = api.get.bind(api) as (url: string, config?: AxiosRequestConfig) => Promise<any>;
(api as any).get = (url: string, config?: AxiosRequestConfig) => {
  if (typeof window === "undefined" || config?.responseType !== "blob" || config.silent) return rawGet(url, config);
  const end = beginBusy("Menyiapkan file...");
  return rawGet(url, config).then((r) => { end(true); return r; }, (e) => { end(false); throw e; });
};

/** Buka / unduh file dari server dengan sesi login (tautan biasa tidak membawa token). */
export async function openApiFile(path: string, params?: Record<string, string>): Promise<void> {
  // Tab dibuka saat klik supaya tidak diblokir browser
  const tab = window.open("", "_blank");
  try {
    const r = await api.get(path, { params, responseType: "blob" });
    const blob = r.data as Blob;
    const href = URL.createObjectURL(blob);
    if (tab && blob.type.includes("pdf")) tab.location.href = href;
    else {
      tab?.close();
      const a = document.createElement("a");
      a.href = href;
      a.download = /filename="?([^";]+)/.exec(String(r.headers["content-disposition"] || ""))?.[1] || "dokumen";
      a.click();
    }
    setTimeout(() => URL.revokeObjectURL(href), 60000);
  } catch (e) {
    tab?.close();
    throw e;
  }
}

export const formatCurrency = (amount: number): string => {
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    minimumFractionDigits: 0,
    maximumFractionDigits: 2,
  }).format(amount || 0);
};

export const formatDate = (dateStr: string): string => {
  if (!dateStr) return "-";
  const d = new Date(dateStr);
  return d.toLocaleDateString("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
};

export const formatDateOnly = (dateStr: string): string => {
  if (!dateStr) return "-";
  const d = new Date(dateStr);
  if (isNaN(d.getTime())) return "-";
  return d.toLocaleDateString("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
  });
};

export const resolveAssetUrl = (url?: string | null): string => {
  if (!url) return "";
  if (url.startsWith("data:") || url.startsWith("http://") || url.startsWith("https://")) {
    return url;
  }
  const backendOrigin = API_BASE_URL.replace(/\/api\/v1\/?$/, "");
  return `${backendOrigin}${url.startsWith("/") ? "" : "/"}${url}`;
};
