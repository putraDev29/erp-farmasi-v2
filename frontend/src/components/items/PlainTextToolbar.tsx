"use client";

import React from "react";
import { RotateCcw, RotateCw, Bold, Italic, Strikethrough, List, ListOrdered, Link as LinkIcon } from "lucide-react";

/**
 * Toolbar untuk textarea teks biasa (bukan HTML).
 * Format memakai gaya WhatsApp/marketplace: *tebal*, _miring_, ~coret~,
 * sehingga tetap terbaca saat deskripsi dibagikan ke chat / marketplace.
 */
export function PlainTextToolbar({
  textareaRef,
  value,
  onChange,
}: {
  textareaRef: React.RefObject<HTMLTextAreaElement | null>;
  value: string;
  onChange: (v: string) => void;
}) {
  // Ganti teks lewat execCommand agar riwayat Undo/Redo bawaan browser tetap jalan;
  // fallback ke setState bila browser tidak mendukung.
  const replaceRange = (start: number, end: number, text: string, selectStart: number, selectEnd: number) => {
    const el = textareaRef.current;
    if (!el) return;
    el.focus();
    el.setSelectionRange(start, end);
    let ok = false;
    try {
      ok = document.execCommand("insertText", false, text);
    } catch {
      ok = false;
    }
    if (!ok) {
      onChange(value.slice(0, start) + text + value.slice(end));
    }
    requestAnimationFrame(() => {
      el.focus();
      el.setSelectionRange(selectStart, selectEnd);
    });
  };

  const wrap = (marker: string, placeholder: string) => {
    const el = textareaRef.current;
    if (!el) return;
    const { selectionStart: s, selectionEnd: e } = el;
    const selected = value.slice(s, e) || placeholder;
    const text = `${marker}${selected}${marker}`;
    replaceRange(s, e, text, s + marker.length, s + marker.length + selected.length);
  };

  const prefixLines = (numbered: boolean) => {
    const el = textareaRef.current;
    if (!el) return;
    const { selectionStart: s, selectionEnd: e } = el;
    const lineStart = value.lastIndexOf("\n", s - 1) + 1;
    const nextNl = value.indexOf("\n", e);
    const lineEnd = nextNl === -1 ? value.length : nextNl;
    const block = value.slice(lineStart, lineEnd);
    const lines = block.split("\n");
    const listRe = /^(\d+\.\s|•\s|-\s)/;
    const allListed = lines.every((l) => (numbered ? /^\d+\.\s/.test(l) : /^(•|-)\s/.test(l)));
    const text = lines
      .map((l, i) => {
        const bare = l.replace(listRe, "");
        if (allListed) return bare; // klik lagi = hapus format daftar
        return numbered ? `${i + 1}. ${bare}` : `• ${bare}`;
      })
      .join("\n");
    replaceRange(lineStart, lineEnd, text, lineStart, lineStart + text.length);
  };

  const insertLink = () => {
    const el = textareaRef.current;
    if (!el) return;
    const url = window.prompt("Masukkan alamat link (URL):", "https://");
    if (!url || url === "https://") return;
    const { selectionStart: s, selectionEnd: e } = el;
    const label = value.slice(s, e);
    const text = label ? `${label} (${url})` : url;
    replaceRange(s, e, text, s + text.length, s + text.length);
  };

  const history = (cmd: "undo" | "redo") => {
    const el = textareaRef.current;
    if (!el) return;
    el.focus();
    try {
      document.execCommand(cmd);
    } catch {
      /* tidak didukung browser: pakai Ctrl+Z / Ctrl+Y */
    }
  };

  const btn = "p-1 hover:bg-slate-200 rounded";
  // onMouseDown preventDefault: seleksi di textarea tidak hilang saat tombol diklik
  const keep = (e: React.MouseEvent) => e.preventDefault();

  return (
    <div className="flex items-center flex-wrap gap-1 p-1 bg-slate-100 border-b border-slate-300 text-slate-600">
      <button type="button" onMouseDown={keep} onClick={() => history("undo")} className={btn} title="Undo (Ctrl+Z)">
        <RotateCcw className="w-3.5 h-3.5" />
      </button>
      <button type="button" onMouseDown={keep} onClick={() => history("redo")} className={btn} title="Redo (Ctrl+Y)">
        <RotateCw className="w-3.5 h-3.5" />
      </button>
      <span className="w-[1px] h-4 bg-slate-300 mx-0.5"></span>
      <button type="button" onMouseDown={keep} onClick={() => wrap("*", "teks tebal")} className={btn} title="Tebal  *teks*">
        <Bold className="w-3.5 h-3.5" />
      </button>
      <button type="button" onMouseDown={keep} onClick={() => wrap("_", "teks miring")} className={btn} title="Miring  _teks_">
        <Italic className="w-3.5 h-3.5" />
      </button>
      <button type="button" onMouseDown={keep} onClick={() => wrap("~", "teks coret")} className={btn} title="Coret  ~teks~">
        <Strikethrough className="w-3.5 h-3.5" />
      </button>
      <span className="w-[1px] h-4 bg-slate-300 mx-0.5"></span>
      <button type="button" onMouseDown={keep} onClick={() => prefixLines(true)} className={btn} title="Daftar bernomor">
        <ListOrdered className="w-3.5 h-3.5" />
      </button>
      <button type="button" onMouseDown={keep} onClick={() => prefixLines(false)} className={btn} title="Daftar poin">
        <List className="w-3.5 h-3.5" />
      </button>
      <button type="button" onMouseDown={keep} onClick={insertLink} className={btn} title="Sisipkan link">
        <LinkIcon className="w-3.5 h-3.5" />
      </button>
      <span className="ml-auto pr-1 text-[10px] text-slate-400">Format: *tebal* _miring_ ~coret~</span>
    </div>
  );
}
