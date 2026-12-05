"use client";

import React, { useEffect, useRef, useState } from "react";
import { AlertTriangle } from "lucide-react";

interface Props {
  isOpen: boolean;
  onClose: () => void;
  /** Dipanggil dengan nomor yang sudah diisi (tidak kosong). */
  onSubmit: (pbfInvoiceNo: string) => void;
  invoiceNo?: string;
}

/**
 * Modal validasi: No. Faktur Supplier / PBF wajib diisi sebelum Admin memverifikasi faktur pembelian.
 */
export const RequiredSupplierInvoiceModal: React.FC<Props> = ({ isOpen, onClose, onSubmit, invoiceNo }) => {
  const [value, setValue] = useState("");
  const [touched, setTouched] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (isOpen) {
      setValue("");
      setTouched(false);
      setTimeout(() => inputRef.current?.focus(), 50);
    }
  }, [isOpen]);

  if (!isOpen) return null;
  const empty = !value.trim();

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    setTouched(true);
    if (empty) return;
    onSubmit(value.trim());
  };

  return (
    <div className="fixed inset-0 z-[80] bg-black/50 flex items-center justify-center p-4" onClick={onClose}>
      <form
        onSubmit={submit}
        onClick={(e) => e.stopPropagation()}
        className="bg-white rounded-lg shadow-2xl max-w-sm w-full border border-amber-300 overflow-hidden text-xs"
      >
        <div className="flex items-center gap-2 px-4 py-2.5 bg-amber-50 border-b border-amber-200">
          <AlertTriangle className="w-5 h-5 text-amber-600" />
          <h3 className="text-sm font-bold text-amber-900">No. Faktur Supplier Wajib Diisi</h3>
        </div>
        <div className="p-4 space-y-2.5">
          <p className="text-slate-700">
            Faktur pembelian{invoiceNo ? <strong className="font-mono"> {invoiceNo}</strong> : ""} belum memiliki
            No. Faktur Supplier / PBF. Isi nomor faktur dari supplier sebelum verifikasi.
          </p>
          <div>
            <label className="block text-slate-700 font-semibold mb-1">
              No. Faktur PBF / Supplier <span className="text-rose-500">*</span>
            </label>
            <input
              ref={inputRef}
              value={value}
              onChange={(e) => setValue(e.target.value)}
              placeholder="Contoh: INV-PBF-8821"
              className={`w-full h-7 px-2 border rounded font-mono text-[11.5px] focus:outline-none ${
                touched && empty ? "border-rose-400 bg-rose-50" : "border-slate-300 focus:border-emerald-500"
              }`}
            />
            {touched && empty && <p className="mt-1 text-rose-600">No. Faktur Supplier tidak boleh kosong.</p>}
          </div>
        </div>
        <div className="flex justify-end gap-2 px-4 py-2.5 bg-slate-50 border-t border-slate-200">
          <button
            type="button"
            onClick={onClose}
            className="px-3 py-1.5 border border-slate-300 rounded text-slate-700 hover:bg-white"
          >
            Batal
          </button>
          <button type="submit" className="px-3 py-1.5 bg-emerald-600 hover:bg-emerald-700 text-white font-semibold rounded">
            Simpan &amp; Lanjutkan Verifikasi
          </button>
        </div>
      </form>
    </div>
  );
};

export default RequiredSupplierInvoiceModal;
