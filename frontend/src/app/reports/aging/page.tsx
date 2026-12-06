"use client";

import React, { Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { Download } from "lucide-react";
import { api } from "@/lib/api";
import { downloadCSV } from "@/lib/reportExport";
import { btn, Card, dt, Field, inputCls, Page, rp, Stat, Table, today } from "@/components/pharma-ui";

function AgingInner() {
  const sp = useSearchParams();
  const [type, setType] = useState<"AR" | "AP">(sp.get("type") === "AP" ? "AP" : "AR");
  const [asOf, setAsOf] = useState(today());
  const [detailOf, setDetailOf] = useState<string | null>(null);
  const { data } = useQuery<any>({
    queryKey: ["aging", type, asOf],
    queryFn: async () => (await api.get(`/reports/aging?type=${type}&as_of=${asOf}`)).data?.data,
  });
  const t = data?.total || {};
  const party = type === "AR" ? "Pelanggan" : "Supplier";
  const details: any[] = (data?.details || []).filter((d: any) => !detailOf || d.party_id === detailOf);

  const exportCSV = () => {
    downloadCSV(
      `umur-${type === "AR" ? "piutang" : "hutang"}-${asOf}`,
      [party, "Dokumen", "Tanggal", "Jatuh Tempo", "Telat (hari)", "Kelompok", "Total", "Sisa"],
      (data?.details || []).map((d: any) => [d.party_name, d.doc_no, d.date?.slice(0, 10), d.due_date?.slice(0, 10), d.days_late, d.bucket, d.total, d.remaining]),
    );
  };

  return (
    <Page
      title={type === "AR" ? "Umur Piutang" : "Umur Hutang"}
      subtitle="Pengelompokan sisa tagihan berdasarkan lama lewat jatuh tempo."
      actions={<button className={btn.ghost} onClick={exportCSV}><Download className="w-4 h-4" /> CSV</button>}
    >
      <Card className="p-3 flex flex-wrap items-end gap-3">
        <Field label="Jenis">
          <select className={inputCls} value={type} onChange={(e) => { setType(e.target.value as any); setDetailOf(null); }}>
            <option value="AR">Piutang (pelanggan)</option>
            <option value="AP">Hutang (supplier)</option>
          </select>
        </Field>
        <Field label="Per tanggal"><input type="date" className={inputCls} value={asOf} onChange={(e) => setAsOf(e.target.value)} /></Field>
      </Card>
      <div className="grid grid-cols-2 md:grid-cols-6 gap-3">
        <Stat label="Belum jatuh tempo" value={rp(t.current)} tone="good" />
        <Stat label="1–30 hari" value={rp(t.d1_30)} tone="warn" />
        <Stat label="31–60 hari" value={rp(t.d31_60)} tone="warn" />
        <Stat label="61–90 hari" value={rp(t.d61_90)} tone="bad" />
        <Stat label="> 90 hari" value={rp(t.d90)} tone="bad" />
        <Stat label={`Total (${t.docs || 0} dok)`} value={rp(t.total)} />
      </div>
      <Card>
        <Table align={["left", "center", "right", "right", "right", "right", "right", "right"]} head={[party, "Dok", "Belum JT", "1–30", "31–60", "61–90", "> 90", "Total"]} empty={!data?.summary?.length}>
          {(data?.summary || []).map((s: any) => (
            <tr key={s.party_id} className={"cursor-pointer hover:bg-slate-50 " + (detailOf === s.party_id ? "bg-emerald-50" : "")} onClick={() => setDetailOf(detailOf === s.party_id ? null : s.party_id)}>
              <td className="px-3 py-2 font-medium">{s.party_name}<div className="text-[11px] text-slate-400">{s.party_code}</div></td>
              <td className="px-3 py-2 text-center">{s.docs}</td>
              <td className="px-3 py-2 text-right">{rp(s.current)}</td>
              <td className="px-3 py-2 text-right">{rp(s.d1_30)}</td>
              <td className="px-3 py-2 text-right">{rp(s.d31_60)}</td>
              <td className="px-3 py-2 text-right text-rose-600">{rp(s.d61_90)}</td>
              <td className="px-3 py-2 text-right text-rose-700 font-semibold">{rp(s.d90)}</td>
              <td className="px-3 py-2 text-right font-bold">{rp(s.total)}</td>
            </tr>
          ))}
        </Table>
      </Card>
      <Card>
        <div className="px-4 pt-3 font-semibold text-slate-700">Rincian dokumen {detailOf ? "(klik baris di atas untuk melepas filter)" : ""}</div>
        <Table align={["left", "left", "left", "left", "left", "right", "right"]} head={[party, "Dokumen", "Tanggal", "Jatuh tempo", "Telat", "Total", "Sisa"]} empty={details.length === 0}>
          {details.map((d, i) => (
            <tr key={i}>
              <td className="px-3 py-2">{d.party_name}</td>
              <td className="px-3 py-2">{d.doc_no}</td>
              <td className="px-3 py-2">{dt(d.date)}</td>
              <td className="px-3 py-2">{dt(d.due_date)}</td>
              <td className={"px-3 py-2 " + (d.days_late > 0 ? "text-rose-600 font-semibold" : "text-slate-500")}>{d.days_late > 0 ? `${d.days_late} hari` : "-"}</td>
              <td className="px-3 py-2 text-right">{rp(d.total)}</td>
              <td className="px-3 py-2 text-right font-semibold">{rp(d.remaining)}</td>
            </tr>
          ))}
        </Table>
      </Card>
    </Page>
  );
}

export default function AgingPage() {
  return <Suspense><AgingInner /></Suspense>;
}
