"use client";

import React, { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Database, Loader2, Settings2 } from "lucide-react";
import { api } from "@/lib/api";
import { Notice, errMsg } from "@/components/pharma-ui";

export default function DatabaseSettingsPage() {
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const { data: stats } = useQuery<any>({
    queryKey: ["database-stats"],
    queryFn: async () => (await api.get("/settings/database/stats")).data?.data,
  });
  const run = useMutation({
    mutationFn: async () => (await api.post("/settings/database/vacuum", {}, { timeout: 600000 })).data?.message,
    onSuccess: (m) => setNotice({ kind: "ok", text: m }),
    onError: (e) => setNotice({ kind: "err", text: errMsg(e) }),
  });
  const rows: [string, React.ReactNode][] = [
    ["Nama database", stats?.database_name],
    ["Mesin", stats?.engine],
    ["Ukuran", stats?.size],
    ["Jumlah tabel", stats?.total_tables],
    ["Koneksi aktif", stats?.active_connections],
  ];

  return (
    <div className="h-full overflow-y-auto p-4 space-y-4 text-xs text-slate-800">
      <h1 className="flex items-center gap-2 text-sm font-semibold"><Database className="w-4 h-4 text-emerald-600" /> Pengaturan Database</h1>
      {notice && <Notice {...notice} onClose={() => setNotice(null)} />}
      <div className="max-w-xl rounded-xl border border-slate-200 bg-white p-4 space-y-2">
        {rows.map(([k, v]) => (
          <div key={k} className="flex justify-between gap-4"><span className="text-slate-500">{k}</span><span className="font-semibold">{v ?? "-"}</span></div>
        ))}
      </div>
      <div className="max-w-xl rounded-xl border border-slate-200 bg-white p-4 space-y-3">
        <p className="text-slate-600">Membersihkan sisa ruang dan memperbarui statistik pencarian (VACUUM ANALYZE). Data tidak berubah dan aplikasi tetap bisa dipakai.</p>
        <button
          onClick={() => { setNotice(null); run.mutate(); }}
          disabled={run.isPending}
          className="h-8 px-4 rounded bg-emerald-600 text-white font-bold flex items-center gap-1.5 hover:bg-emerald-700 disabled:opacity-50"
        >
          {run.isPending ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Settings2 className="w-3.5 h-3.5" />}
          {run.isPending ? "Memproses..." : "Rawat Database"}
        </button>
      </div>
    </div>
  );
}
