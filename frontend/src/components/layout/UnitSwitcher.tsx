"use client";

import React, { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Check, ChevronDown, Layers } from "lucide-react";
import { api } from "@/lib/api";
import { clearPersistedFilters } from "@/lib/navigation";
import { useAuthStore } from "@/lib/auth-store";

interface UnitBranch {
  id: string;
  code: string;
  name: string;
  is_head_office: boolean;
}

interface Unit {
  id: string;
  code: string;
  name: string;
  business_type: string;
  branches: UnitBranch[];
}

const typeStyle: Record<string, string> = {
  PBF: "bg-indigo-50 text-indigo-700 border-indigo-200",
  APOTEK: "bg-emerald-50 text-emerald-700 border-emerald-200",
};

/**
 * Penanda unit aktif di header.
 * Owner: bisa pindah PBF / Apotek dan memilih cabang atau "Semua Cabang".
 * User biasa: hanya badge (terkunci di unit & cabangnya).
 */
export const UnitSwitcher: React.FC = () => {
  const { user, setAuth } = useAuthStore();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [allBranches, setAllBranches] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  const { data } = useQuery({
    queryKey: ["auth-units", user?.id],
    queryFn: async () => (await api.get("/auth/units")).data?.data,
    enabled: !!user,
    staleTime: 60_000,
  });

  const isOwner = !!data?.is_owner;
  const units: Unit[] = data?.units || [];

  useEffect(() => {
    if (typeof window === "undefined") return;
    // Pilihan "Semua Cabang" hanya berlaku untuk Owner
    if (data && !data.is_owner) localStorage.removeItem("branch_view");
    setAllBranches(localStorage.getItem("branch_view") === "all");
  }, [data]);

  useEffect(() => {
    const close = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, []);

  const activeUnit = units.find((u) => u.id === user?.company_id);
  const activeBranch = activeUnit?.branches.find((b) => b.id === user?.branch_id);
  const type = (activeUnit?.business_type || user?.company?.business_type || "PBF") as string;
  const unitName = activeUnit?.name || user?.company?.name || "-";
  const branchLabel = allBranches ? "Semua Cabang" : activeBranch?.name || user?.branch?.name || "-";

  const choose = async (unit: Unit, branchId: string | null) => {
    setBusy(true);
    try {
      const sameUnit = unit.id === user?.company_id;
      const targetBranch = branchId || (sameUnit ? user?.branch_id : unit.branches[0]?.id);
      if (!sameUnit || targetBranch !== user?.branch_id) {
        const res = await api.post("/auth/switch", { company_id: unit.id, branch_id: targetBranch });
        setAuth(res.data.data.token, res.data.data.user);
      }
      if (branchId === null) localStorage.setItem("branch_view", "all");
      else localStorage.removeItem("branch_view");
      clearPersistedFilters();
      window.location.reload();
    } catch (err: any) {
      alert(err?.response?.data?.message || "Gagal berpindah unit");
      setBusy(false);
    }
  };

  const badge = (
    <>
      <span className={`text-[10px] font-extrabold px-1.5 py-0.5 rounded border uppercase ${typeStyle[type] || typeStyle.PBF}`}>
        {type}
      </span>
      <span className="font-semibold text-slate-700 max-w-[220px] truncate">{unitName}</span>
      <span className="text-slate-400">•</span>
      <span className="font-medium text-slate-600 max-w-[160px] truncate">{branchLabel}</span>
    </>
  );

  if (!isOwner) {
    return (
      <div className="hidden lg:flex items-center gap-2 px-3 py-1.5 rounded-full bg-slate-100 border border-slate-200/80 text-xs">
        <span className="w-2 h-2 rounded-full bg-emerald-500"></span>
        {badge}
      </div>
    );
  }

  return (
    <div className="relative" ref={ref}>
      <button
        onClick={() => setOpen(!open)}
        disabled={busy}
        className="flex items-center gap-2 px-3 py-1.5 rounded-full bg-slate-100 hover:bg-slate-200/70 border border-slate-200/80 text-xs transition disabled:opacity-60"
        title="Pindah unit usaha / cabang"
      >
        <span className="w-2 h-2 rounded-full bg-emerald-500"></span>
        <span className="hidden md:contents">{badge}</span>
        <span className="md:hidden font-bold text-slate-700">{type}</span>
        <ChevronDown className="w-3.5 h-3.5 text-slate-400" />
      </button>

      {open && (
        <div className="absolute right-0 mt-2 w-80 max-h-[70vh] overflow-y-auto bg-white rounded-xl shadow-xl border border-slate-200/80 py-1.5 z-50 text-xs">
          <p className="px-3.5 pt-1 pb-2 text-[10px] font-bold text-slate-400 uppercase tracking-wider">
            Pilih unit usaha & cabang
          </p>
          {units.map((unit) => {
            const unitActive = unit.id === user?.company_id;
            return (
              <div key={unit.id} className="border-t border-slate-100 py-1">
                <div className="flex items-center gap-2 px-3.5 py-1.5">
                  <span className={`text-[10px] font-extrabold px-1.5 py-0.5 rounded border uppercase ${typeStyle[unit.business_type] || typeStyle.PBF}`}>
                    {unit.business_type}
                  </span>
                  <span className="font-bold text-slate-800 truncate">{unit.name}</span>
                </div>
                {unit.branches.length > 1 && (
                  <button
                    onClick={() => choose(unit, null)}
                    className="w-full flex items-center justify-between pl-9 pr-3.5 py-1.5 hover:bg-slate-50 text-slate-700"
                  >
                    <span className="flex items-center gap-1.5">
                      <Layers className="w-3.5 h-3.5 text-slate-400" /> Semua Cabang
                    </span>
                    {unitActive && allBranches && <Check className="w-3.5 h-3.5 text-emerald-600" />}
                  </button>
                )}
                {unit.branches.map((b) => (
                  <button
                    key={b.id}
                    onClick={() => choose(unit, b.id)}
                    className="w-full flex items-center justify-between pl-9 pr-3.5 py-1.5 hover:bg-slate-50 text-slate-700"
                  >
                    <span className="truncate">
                      {b.name} <span className="text-slate-400 font-mono">({b.code})</span>
                    </span>
                    {unitActive && !allBranches && b.id === user?.branch_id && (
                      <Check className="w-3.5 h-3.5 text-emerald-600" />
                    )}
                  </button>
                ))}
              </div>
            );
          })}
          {allBranches && (
            <p className="mx-3.5 mt-1 mb-1 p-2 rounded-lg bg-amber-50 text-amber-800 border border-amber-200 text-[11px]">
              Mode "Semua Cabang": daftar & laporan menampilkan gabungan cabang. Transaksi baru tetap dicatat ke
              cabang {activeBranch?.name || "aktif"}.
            </p>
          )}
        </div>
      )}
    </div>
  );
};
