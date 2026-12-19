"use client";

import React from "react";
import { useQuery } from "@tanstack/react-query";
import { Info } from "lucide-react";
import { api } from "@/lib/api";
import { useAuthStore } from "@/lib/auth-store";

const Card = ({ title, rows }: { title: string; rows: [string, React.ReactNode][] }) => (
  <div className="rounded-xl border border-slate-200 bg-white p-4 space-y-2">
    <div className="font-bold border-b border-slate-100 pb-2">{title}</div>
    {rows.map(([k, v]) => (
      <div key={k} className="flex justify-between gap-4"><span className="text-slate-500">{k}</span><span className="font-semibold text-right break-all">{v || "-"}</span></div>
    ))}
  </div>
);

export default function SystemInfoPage() {
  const user = useAuthStore((s) => s.user) as any;
  const { data: info, isError } = useQuery<any>({
    queryKey: ["system-info"],
    queryFn: async () => (await api.get("/settings/system-info")).data?.data,
  });

  return (
    <div className="h-full overflow-y-auto p-4 space-y-4 text-xs text-slate-800">
      <h1 className="flex items-center gap-2 text-sm font-semibold"><Info className="w-4 h-4 text-emerald-600" /> Informasi Sistem</h1>
      <div className="max-w-5xl grid grid-cols-1 md:grid-cols-3 gap-4 items-start">
        <Card title="Server" rows={[["Status", isError ? "Tidak terhubung" : info ? "Terhubung" : "Memeriksa..."], ["Versi kode", info?.version], ["Tanggal kode", info?.build_date], ["Berjalan sejak", info?.started_at], ["Sistem operasi", info?.os_arch]]} />
        <Card title="Database" rows={[["Nama", info?.database_name], ["Mesin", info?.database_engine]]} />
        <Card title="Sesi Anda" rows={[["Unit usaha", user?.company?.name], ["Cabang", user?.branch?.name], ["User", user?.full_name || user?.username], ["Kelompok akses", user?.roles?.join(", ")]]} />
      </div>
    </div>
  );
}
