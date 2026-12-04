"use client";

import React, { useState } from "react";
import { useQueries } from "@tanstack/react-query";
import { X, FileText, FolderOpen, Download, Eye, Paperclip } from "lucide-react";
import { api, formatDate } from "@/lib/api";
import type { DocumentAttachment } from "@/components/common/PbfDocumentUpload";
import type { DocEntityType } from "@/components/common/paymentDocs";

export interface DocumentEntityRef {
  entityType: DocEntityType;
  entityId: string;
  label: string;
  sublabel?: string;
}

interface PaymentDocumentsModalProps {
  isOpen: boolean;
  onClose: () => void;
  title: string;
  subtitle?: string;
  entities: DocumentEntityRef[];
  emptyText?: string;
}

const rawApiUrl = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";
const backendBaseUrl = rawApiUrl.replace(/\/api\/v1\/?$/, "");
const getDocFileUrl = (path: string) => {
  if (!path) return "";
  if (path.startsWith("http://") || path.startsWith("https://")) return path;
  return `${backendBaseUrl}${path.startsWith("/") ? path : `/${path}`}`;
};

const formatFileSize = (bytes: number) => {
  if (!bytes) return "0 B";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
};

const docTypeLabel = (t: string) =>
  (t || "LAINNYA")
    .replace(/_/g, " ")
    .toLowerCase()
    .replace(/\b\w/g, (c) => c.toUpperCase());

const isPdf = (d: DocumentAttachment) => d.mime_type?.includes("pdf") || d.file_name?.toLowerCase().endsWith(".pdf");
const isImage = (d: DocumentAttachment) =>
  d.mime_type?.includes("image") || /\.(jpg|jpeg|png|webp|gif)$/i.test(d.file_name || "");

/**
 * Daftar dokumen yang sudah diupload untuk faktur / retur pada satu transaksi pembayaran.
 * Format modal mengikuti modal dokumen yang sudah ada (header hijau + pratinjau berkas).
 */
export function PaymentDocumentsModal({
  isOpen,
  onClose,
  title,
  subtitle,
  entities,
  emptyText = "Belum ada dokumen yang diupload.",
}: PaymentDocumentsModalProps) {
  if (!isOpen) return null;

  return (
    <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/50 backdrop-blur-xs p-2 sm:p-4 animate-in fade-in duration-150">
      <div className="bg-white rounded-xl shadow-2xl border border-slate-300 w-full max-w-3xl flex flex-col max-h-[90vh] text-slate-900 animate-in fade-in zoom-in-95 duration-150">
        {/* Header */}
        <div className="flex items-center justify-between px-4 py-2.5 bg-slate-50 border-b border-slate-200 rounded-t-xl shrink-0">
          <div className="flex items-center gap-2 min-w-0">
            <FolderOpen className="w-4 h-4 text-emerald-600 shrink-0" />
            <div className="min-w-0">
              <div className="font-bold text-xs text-slate-800 truncate">{title}</div>
              {subtitle && <div className="text-[10.5px] text-slate-500 truncate">{subtitle}</div>}
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="p-1 hover:bg-slate-200 text-slate-600 rounded transition cursor-pointer"
            title="Tutup"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <UploadedDocumentsPanel entities={entities} emptyText={emptyText} />

        {/* Footer */}
        <div className="bg-slate-50 border-t border-slate-200 px-4 py-2 flex items-center justify-end text-[11px] text-slate-500 rounded-b-xl shrink-0">
          <button
            type="button"
            onClick={onClose}
            className="h-6 px-3 border border-slate-300 rounded text-[11px] font-semibold text-slate-600 bg-white hover:bg-slate-100"
          >
            Tutup
          </button>
        </div>
      </div>
    </div>
  );
}

/**
 * Daftar dokumen upload per faktur / retur (dengan pratinjau berkas). Dipakai di modal dokumen
 * pembayaran dan di tab dokumen halaman detail retur.
 */
export function UploadedDocumentsPanel({
  entities,
  emptyText = "Belum ada dokumen yang diupload.",
  enabled = true,
}: {
  entities: DocumentEntityRef[];
  emptyText?: string;
  enabled?: boolean;
}) {
  const [previewDoc, setPreviewDoc] = useState<DocumentAttachment | null>(null);

  const results = useQueries({
    queries: entities.map((e) => ({
      queryKey: ["documents", e.entityType, e.entityId],
      enabled: enabled && !!e.entityId,
      queryFn: async () => {
        const res = await api.get(`/documents?entity_type=${e.entityType}&entity_id=${e.entityId}`);
        return (res.data?.data || []) as DocumentAttachment[];
      },
    })),
  });

  const isLoading = results.some((r) => r.isLoading);
  const totalDocs = results.reduce((s, r) => s + (r.data?.length || 0), 0);

  return (
    <>
        {/* Body */}
        <div className="flex-1 min-h-0 overflow-y-auto p-3 space-y-3 text-xs">
          {entities.length === 0 ? (
            <div className="p-6 text-center text-slate-500 bg-slate-50 border border-slate-200 rounded-lg">
              {emptyText}
            </div>
          ) : (
            entities.map((e, idx) => {
              const r = results[idx];
              const docs = r?.data || [];
              return (
                <div key={`${e.entityType}-${e.entityId}`} className="border border-slate-200 rounded-lg overflow-hidden">
                  <div className="flex items-center justify-between gap-2 px-3 py-1.5 bg-emerald-50/70 border-b border-slate-200">
                    <div className="flex items-center gap-1.5 min-w-0">
                      <Paperclip className="w-3.5 h-3.5 text-emerald-700 shrink-0" />
                      <span className="font-bold text-emerald-900 font-mono truncate">{e.label}</span>
                      {e.sublabel && <span className="text-[10.5px] text-slate-500 truncate">{e.sublabel}</span>}
                    </div>
                    <span className="text-[10.5px] font-semibold text-slate-600 shrink-0">
                      {r?.isLoading ? "Memuat..." : `${docs.length} dokumen`}
                    </span>
                  </div>
                  {r?.isLoading ? (
                    <div className="px-3 py-3 text-slate-400 text-center">Memuat dokumen...</div>
                  ) : r?.isError ? (
                    <div className="px-3 py-3 text-rose-600 text-center">Gagal memuat dokumen.</div>
                  ) : docs.length === 0 ? (
                    <div className="px-3 py-3 text-slate-400 text-center">Belum ada dokumen yang diupload.</div>
                  ) : (
                    <div className="overflow-x-auto">
                      <table className="w-full text-[11px] text-left border-collapse whitespace-nowrap">
                        <thead className="bg-slate-50 text-slate-600 font-bold border-b border-slate-200">
                          <tr>
                            <th className="py-1 px-2 border-r border-slate-200">Jenis Dokumen</th>
                            <th className="py-1 px-2 border-r border-slate-200">Nama Berkas</th>
                            <th className="py-1 px-2 border-r border-slate-200 text-right">Ukuran</th>
                            <th className="py-1 px-2 border-r border-slate-200">Tgl Upload</th>
                            <th className="py-1 px-2 border-r border-slate-200">Diupload Oleh</th>
                            <th className="py-1 px-2 text-center">Aksi</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-slate-100">
                          {docs.map((d) => (
                            <tr
                              key={d.id}
                              className="hover:bg-sky-50/60 cursor-pointer"
                              onDoubleClick={() => setPreviewDoc(d)}
                            >
                              <td className="py-1 px-2 border-r border-slate-100">
                                <span className="inline-block px-1.5 py-0.5 rounded bg-slate-100 text-slate-700 font-semibold text-[10px]">
                                  {docTypeLabel(d.document_type)}
                                </span>
                              </td>
                              <td className="py-1 px-2 border-r border-slate-100 max-w-[220px] truncate" title={d.original_name}>
                                <FileText className="w-3 h-3 inline mr-1 text-slate-400" />
                                {d.original_name}
                              </td>
                              <td className="py-1 px-2 border-r border-slate-100 text-right font-mono text-slate-500">
                                {formatFileSize(d.file_size)}
                              </td>
                              <td className="py-1 px-2 border-r border-slate-100 text-slate-600">{formatDate(d.created_at)}</td>
                              <td className="py-1 px-2 border-r border-slate-100 text-slate-600">
                                {d.user?.full_name || d.user?.username || "-"}
                              </td>
                              <td className="py-1 px-2 text-center">
                                <div className="inline-flex items-center gap-1">
                                  <button
                                    type="button"
                                    onClick={() => setPreviewDoc(d)}
                                    className="h-5 px-1.5 rounded bg-emerald-600 hover:bg-emerald-700 text-white font-semibold text-[10px] inline-flex items-center gap-0.5"
                                    title="Lihat dokumen"
                                  >
                                    <Eye className="w-3 h-3" />
                                    Lihat
                                  </button>
                                  <a
                                    href={getDocFileUrl(d.file_path)}
                                    download={d.original_name}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="h-5 px-1.5 rounded border border-slate-300 bg-white hover:bg-slate-50 text-slate-700 font-semibold text-[10px] inline-flex items-center gap-0.5"
                                    title="Unduh dokumen"
                                  >
                                    <Download className="w-3 h-3" />
                                  </a>
                                </div>
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  )}
                </div>
              );
            })
          )}
        </div>

        <div className="px-4 py-1.5 border-t border-slate-200 text-[11px] text-slate-500 shrink-0">
          Total Berkas Dokumen: <strong>{isLoading ? "…" : totalDocs}</strong> file
        </div>

      {/* Pratinjau dokumen (format sama dengan pratinjau lampiran PBF) */}
      {previewDoc && (
        <div className="fixed inset-0 z-[70] bg-black/60 backdrop-blur-2xs flex items-center justify-center p-4">
          <div className="bg-white rounded-lg shadow-2xl border border-slate-300 w-full max-w-4xl h-[85vh] flex flex-col overflow-hidden animate-in fade-in zoom-in-95 duration-150">
            <div className="px-4 py-2.5 bg-[#00c875] text-white flex items-center justify-between shrink-0">
              <div className="flex items-center gap-2 overflow-hidden">
                <FileText className="w-4 h-4 text-white shrink-0" />
                <span className="font-bold text-xs truncate max-w-md">{previewDoc.original_name}</span>
                <span className="text-[10px] text-emerald-100 shrink-0">({formatFileSize(previewDoc.file_size)})</span>
              </div>
              <div className="flex items-center gap-2">
                <a
                  href={getDocFileUrl(previewDoc.file_path)}
                  download={previewDoc.original_name}
                  target="_blank"
                  rel="noreferrer"
                  className="px-2.5 py-1 bg-emerald-800 hover:bg-emerald-900 text-white rounded text-[11px] font-semibold flex items-center gap-1.5 transition"
                >
                  <Download className="w-3.5 h-3.5" />
                  <span>Unduh File</span>
                </a>
                <button
                  type="button"
                  onClick={() => setPreviewDoc(null)}
                  className="p-1 text-emerald-50 hover:text-white rounded transition"
                >
                  <X className="w-5 h-5" />
                </button>
              </div>
            </div>
            <div className="flex-1 min-h-0 bg-slate-100 flex items-center justify-center overflow-auto p-2">
              {isPdf(previewDoc) ? (
                <iframe
                  src={`${getDocFileUrl(previewDoc.file_path)}#toolbar=1`}
                  className="w-full h-full rounded border border-slate-300 bg-white"
                  title="PDF Preview"
                />
              ) : isImage(previewDoc) ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img
                  src={getDocFileUrl(previewDoc.file_path)}
                  alt={previewDoc.original_name}
                  className="max-w-full max-h-[75vh] object-contain rounded shadow border border-slate-300 bg-white"
                />
              ) : (
                <div className="text-center p-8 text-slate-500">
                  <FileText className="w-12 h-12 text-slate-400 mx-auto mb-2" />
                  <p className="font-semibold text-slate-700">Preview langsung tidak tersedia untuk format berkas ini.</p>
                  <p className="text-xs text-slate-500 mt-1">Silakan klik tombol unduh di atas untuk membuka berkas.</p>
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </>
  );
}
