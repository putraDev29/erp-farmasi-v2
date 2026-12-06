"use client";

import React, { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Download } from "lucide-react";
import { api } from "@/lib/api";
import { downloadCSV } from "@/lib/reportExport";
import { useAuthStore } from "@/lib/auth-store";
import { btn, Card, errMsg, Field, inputCls, monthStart, Page, rp, Stat, Table, today } from "@/components/pharma-ui";

interface Row {
  company_id: string;
  company_name: string;
  business_type: string;
  branch_id: string;
  branch_name: string;
  sales_count: number;
  revenue: number;
  cogs: number;
  gross_profit: number;
  expense: number;
  other_net: number;
  net_profit: number;
  purchases: number;
  receivable: number;
  payable: number;
  stock_value: number;
}
const KEYS: (keyof Row)[] = ["revenue", "cogs", "gross_profit", "expense", "other_net", "net_profit", "purchases", "receivable", "payable", "stock_value"];
const LABELS = ["Pendapatan bersih", "HPP", "Laba kotor", "Beban usaha", "Lain-lain (net)", "Laba bersih", "Pembelian", "Piutang", "Hutang", "Nilai stok"];

export default function ConsolidatedPage() {
  const { user } = useAuthStore();
  const [start, setStart] = useState(monthStart());
  const [end, setEnd] = useState(today());
  const { data, error } = useQuery<Row[]>({
    queryKey: ["consolidated", start, end],
    queryFn: async () => (await api.get(`/reports/consolidated?start_date=${start}&end_date=${end}`)).data?.data?.rows || [],
    enabled: !!user?.is_owner,
    retry: false,
  });
  const rows = data || [];
  const sum = (list: Row[]) => KEYS.reduce((acc, k) => ({ ...acc, [k]: list.reduce((s, r) => s + Number(r[k] || 0), 0) }), {} as Record<string, number>);
  const byType = useMemo(() => {
    const g: Record<string, Row[]> = {};
    rows.forEach((r) => (g[r.business_type] = [...(g[r.business_type] || []), r]));
    return g;
  }, [rows]);
  const all = sum(rows);

  if (!user?.is_owner) return <Page title="Laporan Konsolidasi Owner"><Card className="p-8 text-center text-slate-500">Laporan ini hanya untuk Owner.</Card></Page>;

  const exportCSV = () =>
    downloadCSV(`konsolidasi-${start}-${end}`, ["Jenis", "Unit", "Cabang", ...LABELS],
      rows.map((r) => [r.business_type, r.company_name, r.branch_name, ...KEYS.map((k) => r[k])]));

  // Pengeluaran (HPP, beban) dan nilai negatif ditampilkan merah tanpa tanda minus
  const EXPENSE_KEYS: (keyof Row)[] = ["cogs", "expense"];
  const tone = (k: keyof Row, val: number) => {
    if (EXPENSE_KEYS.includes(k)) return val < 0 ? "text-emerald-700" : "text-rose-600";
    if (val < 0) return "text-rose-600";
    if (k === "gross_profit" || k === "net_profit") return "text-emerald-700";
    return "";
  };
  const line = (label: React.ReactNode, v: Record<string, number>, cls = "") => (
    <>
      <td className={"px-3 py-2 " + cls}>{label}</td>
      {KEYS.map((k) => <td key={k} className={"px-3 py-2 text-right " + cls + " " + tone(k, v[k])}>{rp(Math.abs(v[k] || 0))}</td>)}
    </>
  );

  return (
    <Page title="Laporan Konsolidasi Owner" subtitle="Ringkasan seluruh unit usaha (PBF & Apotek) per cabang. Laba rugi dihitung dari jurnal, sama seperti laporan Laba Rugi. Piutang, hutang & stok adalah posisi saat ini."
      actions={<button className={btn.ghost} onClick={exportCSV}><Download className="w-4 h-4" /> CSV</button>}>
      <Card className="p-3 flex flex-wrap items-end gap-3">
        <Field label="Dari"><input type="date" className={inputCls} value={start} onChange={(e) => setStart(e.target.value)} /></Field>
        <Field label="Sampai"><input type="date" className={inputCls} value={end} onChange={(e) => setEnd(e.target.value)} /></Field>
        {error && <span className="text-sm text-rose-600">{errMsg(error)}</span>}
      </Card>
      <div className="grid grid-cols-2 md:grid-cols-5 gap-3">
        <Stat label="Pendapatan bersih" value={rp(all.revenue)} />
        <Stat label={all.net_profit < 0 ? "Rugi bersih" : "Laba bersih"} value={rp(Math.abs(all.net_profit))} tone={all.net_profit < 0 ? "bad" : "good"} />
        <Stat label="Piutang" value={rp(all.receivable)} tone="warn" />
        <Stat label="Hutang" value={rp(all.payable)} tone="warn" />
        <Stat label="Nilai persediaan" value={rp(all.stock_value)} />
      </div>
      <Card>
        <Table align={["left", ...LABELS.map(() => "right" as const)]} head={["Unit / Cabang", ...LABELS]} empty={rows.length === 0}>
          {Object.entries(byType).map(([type, list]) => {
            const units = Array.from(new Set(list.map((r) => r.company_id)));
            return (
              <React.Fragment key={type}>
                <tr className="bg-slate-100">{line(<b>{type === "APOTEK" ? "APOTEK (semua)" : type + " (semua)"}</b>, sum(list), "font-bold")}</tr>
                {units.map((uid) => {
                  const ul = list.filter((r) => r.company_id === uid);
                  return (
                    <React.Fragment key={uid}>
                      <tr className="bg-slate-50">{line(<span className="font-semibold pl-2">{ul[0].company_name}</span>, sum(ul), "font-semibold")}</tr>
                      {ul.length > 1 && ul.map((r) => (
                        <tr key={r.branch_id}>{line(<span className="pl-6 text-slate-600">{r.branch_name}</span>, r as any)}</tr>
                      ))}
                    </React.Fragment>
                  );
                })}
              </React.Fragment>
            );
          })}
          {rows.length > 0 && <tr className="bg-emerald-50">{line(<b>TOTAL SEMUA UNIT</b>, all, "font-bold")}</tr>}
        </Table>
      </Card>
    </Page>
  );
}
