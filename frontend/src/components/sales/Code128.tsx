"use client";

import React from "react";

// Pola Code 128 (lebar bar/spasi bergantian, 11 modul; STOP 13 modul).
const PATTERNS = [
  "212222", "222122", "222221", "121223", "121322", "131222", "122213", "122312", "132212", "221213",
  "221312", "231212", "112232", "122132", "122231", "113222", "123122", "123221", "223211", "221132",
  "221231", "213212", "223112", "312131", "311222", "321122", "321221", "312212", "322112", "322211",
  "212123", "212321", "232121", "111323", "131123", "131321", "112313", "132113", "132311", "211313",
  "231113", "231311", "112133", "112331", "132131", "113123", "113321", "133121", "313121", "211331",
  "231131", "213113", "213311", "213131", "311123", "311321", "331121", "312113", "312311", "332111",
  "314111", "221411", "431111", "111224", "111422", "121124", "121421", "141122", "141221", "112214",
  "112412", "122114", "122411", "142112", "142211", "241211", "221114", "413111", "241112", "134111",
  "111242", "121142", "121241", "114212", "124112", "124211", "411212", "421112", "421211", "212141",
  "214121", "412121", "111143", "111341", "131141", "114113", "114311", "411113", "411311", "113141",
  "114131", "311141", "411131", "211412", "211214", "211232", "2331112",
];
const START_B = 104;
const STOP = 106;

/** Kode nilai Code 128B (ASCII 32..126) termasuk start, checksum & stop. */
export function code128Values(text: string): number[] {
  const data = Array.from(text).map((ch) => {
    const c = ch.charCodeAt(0);
    return c >= 32 && c <= 126 ? c - 32 : 0;
  });
  let sum = START_B;
  data.forEach((v, i) => (sum += v * (i + 1)));
  return [START_B, ...data, sum % 103, STOP];
}

/** Barcode Code 128 sebagai teks SVG (untuk jendela cetak HTML). */
export function code128Svg(value: string, height = 50, module = 1.6): string {
  const widths = code128Values(value).flatMap((v) => PATTERNS[v].split("").map(Number));
  const quiet = 10;
  const total = widths.reduce((a, b) => a + b, 0) + quiet * 2;
  let x = quiet;
  let bars = "";
  widths.forEach((w, i) => {
    if (i % 2 === 0) bars += `<rect x="${x}" y="0" width="${w}" height="100" fill="#000"/>`;
    x += w;
  });
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${total * module}" height="${height}" viewBox="0 0 ${total} 100" preserveAspectRatio="none" shape-rendering="crispEdges"><rect width="${total}" height="100" fill="#fff"/>${bars}</svg>`;
}

/** Barcode Code 128 sebagai SVG (tajam untuk printer dot-matrix / laser). */
export function Code128({ value, height = 34, module = 1.3, showText = true, className = "" }: {
  value: string; height?: number; module?: number; showText?: boolean; className?: string;
}) {
  const widths = code128Values(value).flatMap((v) => PATTERNS[v].split("").map(Number));
  const quiet = 10;
  const total = widths.reduce((a, b) => a + b, 0) + quiet * 2;
  let x = quiet;
  const bars: React.ReactNode[] = [];
  widths.forEach((w, i) => {
    if (i % 2 === 0) bars.push(<rect key={i} x={x} y={0} width={w} height={100} fill="#000" />);
    x += w;
  });
  return (
    <div className={"inline-flex flex-col items-center " + className}>
      <svg width={total * module} height={height} viewBox={`0 0 ${total} 100`} preserveAspectRatio="none" shapeRendering="crispEdges">
        <rect x={0} y={0} width={total} height={100} fill="#fff" />
        {bars}
      </svg>
      {showText && <span className="font-mono text-[9px] tracking-wider leading-none mt-0.5">{value}</span>}
    </div>
  );
}
