/**
 * Persetujuan owner (kode OTP) untuk ubah / hapus / batal transaksi.
 * Server menjawab 428 bila perlu kode; `api` memanggil `requestApproval`, lalu permintaan yang sama dikirim ulang
 * dengan alasan, kemudian dengan kode. Halaman tidak perlu mengaturnya sendiri.
 */
import { pauseBusy } from "./busy";

export type ApprovalState = {
  step: "reason" | "code";
  action: string;
  docNo: string;
  reason: string;
  message: string; // keterangan / kesalahan terakhir dari server
  error: boolean;
  approvalId?: string;
  expiresAt?: string;
  sent: boolean; // kode sudah masuk ke WA owner
  busy: boolean;
};

type Send = (headers: Record<string, string>) => Promise<any>;
type Job = { state: ApprovalState; send: Send; first: any; resume: () => void; resolve: (v: any) => void; reject: (e: any) => void };

let queue: Job[] = [];
const listeners = new Set<() => void>();
const emit = () => listeners.forEach((f) => f());

export const subscribeApproval = (f: () => void) => {
  listeners.add(f);
  return () => { listeners.delete(f); };
};
export const currentApproval = (): ApprovalState | null => queue[0]?.state ?? null;

const info = (e: any) => (e?.response?.status === 428 && e.response.data?.data?.approval_required ? e.response.data : null);
export const needsApproval = (e: any) => !!info(e);

export function requestApproval(first: any, send: Send, body?: unknown): Promise<any> {
  const d = info(first);
  return new Promise((resolve, reject) => {
    const typed = body && typeof body === "object" && !(body instanceof FormData) ? (body as any).reason : "";
    queue = [...queue, {
      state: { step: "reason", action: d.data.action, docNo: d.data.doc_no, reason: typeof typed === "string" ? typed : "", message: "", error: false, sent: false, busy: false },
      // Halaman yang mengunci layar sejak tombol simpan ditekan: buka dulu supaya alasan & kode bisa diisi
      send, first, resume: pauseBusy(), resolve, reject,
    }];
    emit();
  });
}

const patch = (job: Job, p: Partial<ApprovalState>) => {
  job.state = { ...job.state, ...p };
  emit();
};
const finish = (job: Job, done: () => void) => {
  queue = queue.filter((j) => j !== job);
  emit();
  job.resume();
  done();
};

async function run(job: Job, headers: Record<string, string>, asking: boolean) {
  patch(job, { busy: true, message: "", error: false });
  try {
    const r = await job.send(headers);
    finish(job, () => job.resolve(r));
  } catch (e: any) {
    const d = info(e);
    if (!d) {
      // Terlalu sering meminta / jaringan putus: jendela tetap terbuka supaya alasan & kode tidak hilang
      if (!e?.response || e.response.status === 429) {
        patch(job, { busy: false, error: true, message: e?.response?.data?.message || "Server tidak terhubung. Coba lagi." });
        return;
      }
      finish(job, () => job.reject(e));
      return;
    }
    const a = d.data;
    if (a.approval_id) {
      patch(job, { busy: false, step: "code", approvalId: a.approval_id, expiresAt: a.expires_at, message: d.message, error: !asking || !a.wa_sent, ...(asking ? { sent: a.wa_sent > 0 } : {}) });
    } else {
      patch(job, { busy: false, step: "reason", approvalId: undefined, message: d.message, error: true });
    }
  }
}

export const submitReason = (reason: string) => {
  const job = queue[0];
  if (!job || job.state.busy) return;
  patch(job, { reason });
  void run(job, { "X-Approval-Reason": encodeURIComponent(reason.trim()) }, true);
};
export const submitCode = (code: string) => {
  const job = queue[0];
  if (!job || job.state.busy || !job.state.approvalId) return;
  void run(job, { "X-Approval-Id": job.state.approvalId, "X-Approval-Code": code }, false);
};
export const cancelApproval = () => {
  const job = queue[0];
  if (!job || job.state.busy) return;
  const e = job.first;
  if (e?.response?.data) e.response.data.message = "Dibatalkan. Transaksi tidak berubah.";
  finish(job, () => job.reject(e));
};
