"use client";

import React, { useMemo } from "react";

// Code 128 bar/space width patterns (values 0..106). 106 = STOP (7 elements).
const PATTERNS = [
  "212222","222122","222221","121223","121322","131222","122213","122312","132212","221213",
  "221312","231212","112232","122132","122231","113222","123122","123221","223211","221132",
  "221231","213212","223112","312131","311222","321122","321221","312212","322112","322211",
  "212123","212321","232121","111323","131123","131321","112313","132113","132311","211313",
  "231113","231311","112133","112331","132131","113123","113321","133121","313121","211331",
  "231131","213113","213311","213131","311123","311321","331121","312113","312311","332111",
  "314111","221411","431111","111224","111422","121124","121421","141122","141221","112214",
  "112412","122114","122411","142112","142211","241211","221114","413111","241112","134111",
  "111242","121142","121241","114212","124112","124211","411212","421112","421211","212141",
  "214121","412121","111143","111341","131141","114113","114311","411113","411311","113141",
  "114131","311141","411131","211412","211214","211232","2331112",
];
const START_B = 104;
const START_C = 105;
const CODE_B = 100;
const CODE_C = 99;
const STOP = 106;

/** Encode text into Code 128 symbol values (Code B, Code C for even digit runs). */
function encodeCode128(text: string): number[] | null {
  for (let i = 0; i < text.length; i++) {
    const cc = text.charCodeAt(i);
    if (cc < 32 || cc > 126) return null;
  }
  const isDigits = (s: string) => /^\d+$/.test(s);
  const codes: number[] = [];
  let set: "B" | "C";
  let i = 0;
  if (text.length >= 4 && isDigits(text.slice(0, 4))) {
    set = "C";
    codes.push(START_C);
  } else {
    set = "B";
    codes.push(START_B);
  }
  while (i < text.length) {
    if (set === "C") {
      const pair = text.slice(i, i + 2);
      if (pair.length === 2 && isDigits(pair)) {
        codes.push(Number(pair));
        i += 2;
        continue;
      }
      codes.push(CODE_B);
      set = "B";
      continue;
    }
    // Switch to C for a run of >= 6 digits (or >= 4 at the end)
    let run = 0;
    while (i + run < text.length && /\d/.test(text[i + run])) run++;
    if ((run >= 6 || (run >= 4 && i + run === text.length)) && run % 2 === 0) {
      codes.push(CODE_C);
      set = "C";
      continue;
    }
    codes.push(text.charCodeAt(i) - 32);
    i++;
  }
  let sum = codes[0];
  for (let k = 1; k < codes.length; k++) sum += codes[k] * k;
  codes.push(sum % 103);
  codes.push(STOP);
  return codes;
}

interface BarcodeImageProps {
  value: string;
  height?: number;
  moduleWidth?: number;
  showText?: boolean;
  className?: string;
}

/** Barcode Code 128 sebagai gambar SVG (bisa discan & dicetak). */
export function BarcodeImage({ value, height = 40, moduleWidth = 1.5, showText = true, className }: BarcodeImageProps) {
  const text = (value || "").trim();
  const bars = useMemo(() => {
    const codes = text ? encodeCode128(text) : null;
    if (!codes) return null;
    const rects: { x: number; w: number }[] = [];
    let x = 10; // quiet zone (modules)
    for (const code of codes) {
      const p = PATTERNS[code];
      for (let k = 0; k < p.length; k++) {
        const w = Number(p[k]);
        if (k % 2 === 0) rects.push({ x, w });
        x += w;
      }
    }
    return { rects, total: x + 10 };
  }, [text]);

  if (!text) return <span className="text-slate-400">-</span>;
  if (!bars) return <span className="text-rose-500 text-[10px]">Barcode tidak valid</span>;

  const textH = showText ? 12 : 0;
  const width = bars.total * moduleWidth;
  return (
    <svg
      className={className}
      width={width}
      height={height + textH}
      role="img"
      aria-label={`Barcode ${text}`}
    >
      <rect x={0} y={0} width={width} height={height + textH} fill="#fff" />
      {bars.rects.map((r, i) => (
        <rect key={i} x={r.x * moduleWidth} y={0} width={r.w * moduleWidth} height={height} fill="#000" />
      ))}
      {showText && (
        <text
          x={width / 2}
          y={height + 10}
          textAnchor="middle"
          fontSize={10}
          fontFamily="monospace"
          fill="#000"
        >
          {text}
        </text>
      )}
    </svg>
  );
}
