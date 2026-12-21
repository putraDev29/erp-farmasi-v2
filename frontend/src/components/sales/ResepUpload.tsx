"use client";

import React, { useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Camera, ExternalLink, FileText, Upload, X } from "lucide-react";
import { api, API_BASE_URL } from "@/lib/api";

/** Obat keras (label merah): boleh dijual eceran di apotek bila resepnya diunggah. Sama dengan needsRx di server. */
export const isObatKeras = (cls?: string) => ["OBAT_KERAS", "KERAS"].includes(String(cls || "").toUpperCase());

/** Tidak dijual di kasir, hanya lewat menu Resep Dokter. */
export const isGolonganKetat = (cls?: string) => ["NARKOTIKA", "PSIKOTROPIKA"].includes(String(cls || "").toUpperCase());

/** Wajib resep di kasir: ditandai di master item, atau narkotika / psikotropika. Sama dengan mustHaveRx di server. */
export const needsResep = (p?: { requires_prescription?: boolean; drug_classification?: string }) =>
  !!p?.requires_prescription || isGolonganKetat(p?.drug_classification);

/** randomUUID tidak ada saat web dibuka lewat http://IP, jadi disusun sendiri. */
export function newUUID(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") return crypto.randomUUID();
  const b = crypto.getRandomValues(new Uint8Array(16));
  b[6] = (b[6] & 0x0f) | 0x40;
  b[8] = (b[8] & 0x3f) | 0x80;
  const h = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

const resepKey = (type: string, id: string) => ["documents", type, id, "RESEP"];
const useResepDocs = (type: string, id: string, enabled = true) =>
  useQuery({
    queryKey: resepKey(type, id),
    queryFn: async (): Promise<any[]> => (await api.get(`/documents?entity_type=${type}&entity_id=${id}&document_type=RESEP`)).data?.data || [],
    enabled: enabled && !!id,
  });

/** Berkas resep untuk satu transaksi: dipilih dulu, baru diunggah saat transaksi disimpan (panggil upload()). */
export function useResep(type: "sale" | "prescription", id: string, enabled = true) {
  const qc = useQueryClient();
  const [files, setFiles] = useState<File[]>([]);
  const { data: saved = [] } = useResepDocs(type, id, enabled);
  return {
    files,
    setFiles,
    saved,
    ready: files.length + saved.length > 0,
    reset: () => setFiles([]),
    upload: async () => {
      if (!files.length) return;
      const form = new FormData();
      form.append("entity_type", type);
      form.append("entity_id", id);
      form.append("document_type", "RESEP");
      files.forEach((f) => form.append("files", f));
      await api.post("/documents/upload", form, { headers: { "Content-Type": "multipart/form-data" } });
      setFiles([]); // sudah tersimpan di server: simpan ulang tidak mengunggah dua kali
      await qc.invalidateQueries({ queryKey: resepKey(type, id) });
    },
  };
}

const fileUrl = (path: string) => API_BASE_URL.replace(/\/api\/v1\/?$/, "") + path;

function DocLink({ doc }: { doc: any }) {
  return (
    <a href={fileUrl(doc.file_path)} target="_blank" rel="noreferrer" className="h-6 px-2 rounded border border-sky-300 bg-white hover:bg-sky-50 text-sky-700 text-[11px] font-semibold inline-flex items-center gap-1">
      <FileText className="w-3 h-3" />
      <span className="max-w-[220px] truncate">{doc.original_name}</span>
      <ExternalLink className="w-3 h-3" />
    </a>
  );
}

/** Daftar berkas resep yang sudah tersimpan. */
export function ResepFiles({ type, id }: { type: "sales_order" | "sale" | "prescription"; id: string }) {
  const { data = [], isLoading, isError } = useResepDocs(type, id);
  if (isLoading) return <span className="text-slate-400">Memuat resep...</span>;
  if (isError) return <span className="text-rose-600">Resep gagal dimuat.</span>;
  if (!data.length) return <span className="text-slate-500">Tidak ada berkas resep.</span>;
  return <div className="flex flex-wrap gap-1.5">{data.map((d) => <DocLink key={d.id} doc={d} />)}</div>;
}

/** Panel unggah resep. names = obat yang wajib resep; kosong = resep boleh dilampirkan tetapi tidak wajib. */
export function ResepPanel({ resep, names, className = "" }: { resep: ReturnType<typeof useResep>; names: string[]; className?: string }) {
  const fileRef = useRef<HTMLInputElement>(null);
  const camRef = useRef<HTMLInputElement>(null);
  const add = (e: React.ChangeEvent<HTMLInputElement>) => {
    const picked = Array.from(e.target.files || []);
    e.target.value = "";
    const ok = picked.filter((f) => /\.(pdf|jpe?g|png)$/i.test(f.name));
    if (ok.length < picked.length) alert("Resep harus berupa PDF, JPG atau PNG.");
    if (ok.length) resep.setFiles((p) => [...p, ...ok]);
  };
  const optional = names.length === 0;
  const tone = resep.ready ? ["bg-emerald-50 border-emerald-300", "text-emerald-900"] : optional ? ["bg-slate-50 border-slate-300", "text-slate-600"] : ["bg-rose-50 border-rose-300", "text-rose-800"];
  const btnCls = `h-7 px-2.5 rounded border bg-white text-[11px] font-bold inline-flex items-center gap-1 ${optional ? "border-slate-300 hover:bg-slate-100 text-slate-700" : "border-rose-300 hover:bg-rose-50 text-rose-700"}`;
  return (
    <div className={`rounded border px-3 py-2 text-[11px] space-y-1.5 ${tone[0]} ${className}`}>
      <div className="flex flex-wrap items-center gap-2">
        <span className={`font-semibold flex-1 min-w-[200px] ${tone[1]}`}>
          {resep.ready ? "Resep dokter terlampir" : optional ? "Resep dokter (opsional)" : "Wajib unggah resep dokter"}{!optional && `: ${names.join(", ")}`}
        </span>
        <button type="button" className={btnCls} onClick={() => fileRef.current?.click()}>
          <Upload className="w-3.5 h-3.5" /> Unggah Resep
        </button>
        <button type="button" className={btnCls} onClick={() => camRef.current?.click()}>
          <Camera className="w-3.5 h-3.5" /> Foto
        </button>
        <input ref={fileRef} type="file" hidden multiple accept=".pdf,.jpg,.jpeg,.png" onChange={add} />
        <input ref={camRef} type="file" hidden accept="image/jpeg,image/png" capture="environment" onChange={add} />
      </div>
      {resep.ready && (
        <div className="flex flex-wrap gap-1.5">
          {resep.saved.map((d) => <DocLink key={d.id} doc={d} />)}
          {resep.files.map((f, i) => (
            <span key={i} className="h-6 pl-2 pr-1 rounded border border-emerald-300 bg-white text-emerald-800 font-semibold inline-flex items-center gap-1">
              <FileText className="w-3 h-3" />
              <span className="max-w-[220px] truncate">{f.name}</span>
              <button type="button" title="Hapus berkas" className="p-0.5 hover:bg-slate-100 rounded" onClick={() => resep.setFiles((p) => p.filter((_, x) => x !== i))}>
                <X className="w-3 h-3" />
              </button>
            </span>
          ))}
        </div>
      )}
    </div>
  );
}
