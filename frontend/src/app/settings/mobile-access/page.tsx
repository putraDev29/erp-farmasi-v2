"use client";

import React, { useState, useEffect, useMemo } from "react";
import { useRouter } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  ChevronLeft,
  Search,
  Save,
  Check,
  X,
  AlertCircle,
  Loader2,
  Smartphone,
} from "lucide-react";
import { api } from "@/lib/api";
import { useAuthStore } from "@/lib/auth-store";
import { useUnchanged } from "@/lib/useUnchanged";

interface Role {
  id: string;
  name: string;
  description: string;
  is_system: boolean;
}

interface RolePermission {
  id?: string;
  role_id: string;
  category: string;
  module: string;
  can_open: boolean;
  can_create: boolean;
  can_edit: boolean;
  can_delete: boolean;
  lock_transaction_number: boolean;
  lock_date: boolean;
  value?: number;
}

const MOBILE_MODULE_DESC: Record<string, string> = {
  "Mobile : Aplikasi Gudang": "Masuk ke layar utama aplikasi HP Gudang (Picking, Terima PO, Retur, Stok, Rak)",
  "Mobile : Picking Nota": "Tab Picking & riwayat pengambilan nota di HP Gudang",
  "Mobile : Terima PO": "Tab Terima PO (penerimaan barang pembelian) di HP Gudang",
  "Mobile : Retur Gudang": "Tab Retur (verifikasi retur jual/beli) di HP Gudang",
  "Mobile : Stock Opname & Daftar Barcode": "Tab Stok (Stock Opname & Daftar Barcode) di HP Gudang / Checker",
  "Mobile : Tugas Isi Ulang Rak": "Tab Rak (isi ulang stok rak & dus) di HP Gudang",
  "Mobile : Aplikasi Checker": "Masuk ke layar utama aplikasi HP Checker (Antrian Cek, Riwayat, Stok)",
  "Mobile : Verifikasi Barcode": "Menu Verifikasi Barcode pada tab Stok di HP",
  "Mobile : Aplikasi Sopir (Pengiriman)": "Masuk ke layar khusus HP Sopir (ambil barang & upload bukti antar)",
  "Mobile : Aplikasi Sales": "Masuk ke layar khusus HP Sales (pesanan, pelanggan, tagihan, insentif, antar)",
  "Mobile : Aplikasi Pelanggan": "Masuk ke layar khusus HP Pelanggan (katalog & pesan obat)",
};

export default function MobileAccessPage() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const { user } = useAuthStore();

  const [selectedRoleId, setSelectedRoleId] = useState<string>("");
  const [searchQuery, setSearchQuery] = useState<string>("");
  const [showSearchBox, setShowSearchBox] = useState<boolean>(false);
  const [notification, setNotification] = useState<{ type: "success" | "error"; message: string } | null>(null);
  const [permissionsState, setPermissionsState] = useState<RolePermission[]>([]);

  const { data: roles = [], isLoading: isLoadingRoles } = useQuery<Role[]>({
    queryKey: ["roles"],
    queryFn: async () => {
      const res = await api.get("/roles");
      return res.data?.data || [];
    },
  });

  useEffect(() => {
    if (roles.length > 0 && !selectedRoleId) {
      const preferred = roles.find((r) => /gudang/i.test(r.name)) || roles[0];
      setSelectedRoleId(preferred.id);
    }
  }, [roles, selectedRoleId]);

  const selectedRole = useMemo(
    () => roles.find((r) => r.id === selectedRoleId),
    [roles, selectedRoleId]
  );

  const { data: permissionsData = [], isLoading: isLoadingPermissions } = useQuery<RolePermission[]>({
    queryKey: ["role-mobile-permissions", selectedRoleId],
    queryFn: async () => {
      if (!selectedRoleId) return [];
      const res = await api.get(`/roles/${selectedRoleId}/permissions`);
      return (res.data?.data || []).filter((p: RolePermission) => p.category === "Akses Mobile");
    },
    enabled: !!selectedRoleId,
  });

  useEffect(() => {
    setPermissionsState(permissionsData || []);
  }, [permissionsData]);

  const showToast = (type: "success" | "error", message: string) => {
    setNotification({ type, message });
    setTimeout(() => setNotification(null), 4000);
  };

  const savePermissionsMutation = useMutation({
    mutationFn: async (payload: RolePermission[]) => {
      return await api.put(`/roles/${selectedRoleId}/permissions`, payload);
    },
    onSuccess: (res) => {
      queryClient.invalidateQueries({ queryKey: ["role-mobile-permissions", selectedRoleId] });
      queryClient.invalidateQueries({ queryKey: ["role-permissions", selectedRoleId] });
      setPermissionsState((res.data?.data || []).filter((p: RolePermission) => p.category === "Akses Mobile"));
      showToast("success", "Hak akses user mobile berhasil disimpan!");
    },
    onError: (err: any) => {
      showToast("error", err.response?.data?.message || "Gagal menyimpan hak akses mobile");
    },
  });

  const handleToggle = (moduleName: string) => {
    setPermissionsState((prev) =>
      prev.map((item) =>
        item.module === moduleName ? { ...item, can_open: !item.can_open } : item
      )
    );
  };

  const filteredItems = useMemo(() => {
    if (!searchQuery.trim()) return permissionsState;
    const q = searchQuery.toLowerCase();
    return permissionsState.filter(
      (p) =>
        p.module.toLowerCase().includes(q) ||
        (MOBILE_MODULE_DESC[p.module] || "").toLowerCase().includes(q)
    );
  }, [permissionsState, searchQuery]);

  const displayName = user?.full_name?.split(" ")[0] || user?.username || "-";
  const companyTitle = user?.company?.name ? `${user.company.name.toUpperCase()} [UTAMA]` : "";
  const permissionsUnchanged = useUnchanged(
    permissionsState,
    permissionsState.length > 0 &&
      `${selectedRoleId}:${savePermissionsMutation.isSuccess ? savePermissionsMutation.submittedAt : 0}`
  );

  return (
    <div className="flex flex-col h-full bg-[#f8fafc] text-slate-800 text-xs select-none">
      <div className="h-10 px-4 bg-white border-b border-slate-200 flex items-center justify-between shrink-0 shadow-2xs">
        <div className="flex items-center gap-2">
          <button
            onClick={() => router.back()}
            className="p-1 text-slate-600 hover:text-slate-900 hover:bg-slate-100 rounded transition"
            title="Kembali"
          >
            <ChevronLeft className="w-4 h-4" />
          </button>
          <Smartphone className="w-4 h-4 text-cyan-600" />
          <h1 className="font-semibold text-sm text-slate-800">Akses User Mobile</h1>
        </div>

        <div className="flex items-center gap-4 text-[11px]">
          <span className="font-bold text-slate-700 tracking-tight">{companyTitle}</span>
          <div className="flex items-center gap-1.5 font-bold text-slate-800">
            <div className="w-6 h-6 rounded-full bg-emerald-600 text-white flex items-center justify-center text-[10px]">
              {displayName.charAt(0).toUpperCase()}
            </div>
            <span>{displayName.toUpperCase()}</span>
          </div>
        </div>
      </div>

      {notification && (
        <div
          className={`fixed top-12 right-6 z-50 px-4 py-2 rounded shadow-md text-xs font-semibold flex items-center gap-2 transition-all ${
            notification.type === "success" ? "bg-emerald-600 text-white" : "bg-rose-600 text-white"
          }`}
        >
          {notification.type === "success" ? <Check className="w-4 h-4" /> : <AlertCircle className="w-4 h-4" />}
          <span>{notification.message}</span>
        </div>
      )}

      <div className="flex-1 p-3 flex flex-col min-h-0 space-y-2 overflow-hidden">
        <div className="bg-white rounded border border-slate-300 p-2.5 shadow-2xs shrink-0 space-y-2">
          <div>
            <label className="block text-[11px] font-semibold text-slate-700 mb-1">Kelompok User :</label>
            <select
              value={selectedRoleId}
              onChange={(e) => setSelectedRoleId(e.target.value)}
              className="w-full h-8 px-2.5 text-xs bg-white border border-slate-300 rounded font-semibold text-slate-800 focus:outline-none focus:border-cyan-500 transition"
              disabled={isLoadingRoles}
            >
              {roles.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
          </div>

          {selectedRole && (
            <p className="text-[11px] font-medium text-cyan-800 bg-cyan-50 border border-cyan-200 rounded px-2.5 py-1.5">
              Pengaturan khusus akses aplikasi HP (Android) untuk kelompok <b>{selectedRole.name}</b>. Default sudah disamakan dengan akses mobile saat ini — perubahan berlaku saat user membuka ulang atau login ulang di HP.
            </p>
          )}

          <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
            <button
              type="button"
              onClick={() => setShowSearchBox(!showSearchBox)}
              className="h-7 px-3 bg-[#0ea5e9] hover:bg-[#0284c7] active:scale-[0.98] text-white font-bold rounded flex items-center gap-1.5 shadow-2xs transition"
            >
              <Search className="w-3.5 h-3.5" />
              <span>Cari</span>
            </button>

            <button
              type="button"
              onClick={() => savePermissionsMutation.mutate(permissionsState)}
              disabled={savePermissionsMutation.isPending || permissionsUnchanged}
              className="h-7 px-3 bg-[#10b981] hover:bg-[#059669] active:scale-[0.98] text-white font-bold rounded flex items-center gap-1.5 shadow-2xs transition disabled:opacity-50 disabled:cursor-not-allowed"
            >
              {savePermissionsMutation.isPending ? (
                <Loader2 className="w-3.5 h-3.5 animate-spin" />
              ) : (
                <Save className="w-3.5 h-3.5" />
              )}
              <span>Simpan</span>
            </button>

            {showSearchBox && (
              <div className="ml-auto flex items-center gap-1">
                <input
                  type="text"
                  placeholder="Cari menu mobile..."
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  className="h-7 px-2 text-xs border border-cyan-400 rounded focus:outline-none focus:ring-1 focus:ring-cyan-500 w-52"
                  autoFocus
                />
                {searchQuery && (
                  <button
                    onClick={() => setSearchQuery("")}
                    className="p-1 text-slate-400 hover:text-slate-600"
                  >
                    <X className="w-3.5 h-3.5" />
                  </button>
                )}
              </div>
            )}
          </div>
        </div>

        <div className="flex-1 min-h-0 bg-white rounded border border-slate-300 flex flex-col shadow-2xs overflow-hidden">
          <div className="flex-1 min-h-0 overflow-auto">
            {isLoadingPermissions ? (
              <div className="p-8 text-center text-slate-400 flex flex-col items-center justify-center gap-2">
                <Loader2 className="w-5 h-5 animate-spin text-cyan-600" />
                <span>Memuat hak akses mobile...</span>
              </div>
            ) : (
              <table className="w-full text-left text-[11px] border-collapse">
                <thead className="bg-[#f8fafc] text-slate-700 font-bold border-b border-slate-300 sticky top-0 z-10 shadow-2xs">
                  <tr>
                    <th className="py-2 px-3 border-r border-slate-200">Menu Mobile</th>
                    <th className="py-2 px-3 w-24 text-center">Akses</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 bg-white">
                  {filteredItems.length === 0 ? (
                    <tr>
                      <td colSpan={2} className="py-8 text-center text-slate-400">
                        Tidak ada pengaturan akses mobile ditemukan pada kelompok ini.
                      </td>
                    </tr>
                  ) : (
                    filteredItems.map((item) => (
                      <tr key={item.module} className="hover:bg-slate-50 transition">
                        <td className="py-2 px-3 border-r border-slate-200 text-slate-700 font-medium">
                          <div>{item.module}</div>
                          {MOBILE_MODULE_DESC[item.module] && (
                            <div className="text-[10px] font-normal text-slate-500 mt-0.5">
                              {MOBILE_MODULE_DESC[item.module]}
                            </div>
                          )}
                        </td>
                        <td className="py-2 px-3 text-center">
                          <input
                            type="checkbox"
                            checked={item.can_open}
                            onChange={() => handleToggle(item.module)}
                            className="w-4 h-4 rounded border-slate-300 text-cyan-600 focus:ring-cyan-500 cursor-pointer"
                          />
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
