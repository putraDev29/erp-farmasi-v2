"use client";

import { usePrintAll } from "@/lib/usePrintAll";
import React, { Suspense, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  ChevronLeft,
  ChevronRight,
  Plus,
  Pencil,
  Trash2,
  Search,
  ArrowUpDown,
  X,
  History,
  CheckCircle,
  Check,
  Users,
  CreditCard,
  Building,
  Phone,
  Mail,
  MapPin,
  FileText
} from "lucide-react";
import { api } from "@/lib/api";
import { useUnchanged } from "@/lib/useUnchanged";
import MasterToolbarButtons from "@/components/common/MasterToolbarButtons";
import PbfDocumentUpload from "@/components/common/PbfDocumentUpload";
import { TableSortSelect, parseSortValue, sortTableData } from "@/components/common/TableSortSelect";

export default function CustomersPage() {
  return (
    <Suspense fallback={null}>
      <CustomersContent />
    </Suspense>
  );
}

function CustomersContent() {
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();

  // Filters & State
  const [keyword, setKeyword] = useState("");
  const [searchParam, setSearchParam] = useState("");
  const [sortOption, setSortOption] = useState<string>("created_at_desc");
  const [sortBy, setSortBy] = useState("created_at");
  const [sortDir, setSortDir] = useState<"asc" | "desc">("desc");
  const [page, setPage] = useState(1);
  const printing = usePrintAll(page, setPage);
  const pageSize = 15;
  const [statusFilter, setStatusFilter] = useState<"ALL" | "PENDING_VERIFY" | "VERIFIED" | "PHARMACY" | "GENERAL">("ALL");

  // Selected Row for toolbar
  const [selectedId, setSelectedId] = useState<string | null>(null);

  // Modals
  const [modalOpen, setModalOpen] = useState(false);
  const [customerTab, setCustomerTab] = useState<"UMUM" | "PBF">("UMUM");
  const [formInnerTab, setFormInnerTab] = useState<"DATA_UMUM" | "PAJAK">("DATA_UMUM");
  const [historyModalOpen, setHistoryModalOpen] = useState(false);
  const [isEditing, setIsEditing] = useState(false);
  const [isDocModalOpen, setIsDocModalOpen] = useState(false);
  const [docModalTargetId, setDocModalTargetId] = useState<string | null>(null);

  // Customer Group Picker state
  const [groupPickerOpen, setGroupPickerOpen] = useState(false);
  const [groupSearch, setGroupSearch] = useState("");
  const [groupPage, setGroupPage] = useState(1);
  const groupPageSize = 8;
  const [addGroupOpen, setAddGroupOpen] = useState(false);
  const [groupForm, setGroupForm] = useState({ code: "", name: "", discount_percent: 0, use_price_level: false, price_level: 1 });
  const [tempGroupId, setTempGroupId] = useState("");
  const [selectedGroupName, setSelectedGroupName] = useState("");
  const [originalStatus, setOriginalStatus] = useState("");
  const [formData, setFormData] = useState({
    id: "",
    updated_at: null as string | null,
    code: "",
    name: "",
    address: "",
    city: "",
    province: "",
    country: "",
    zip_code: "",
    phone: "",
    fax: "",
    contact_person: "",
    email: "",
    notes: "",
    account_number: "",
    account_name: "",
    bank_name: "",
    credit_limit: 0,
    credit_days_limit: 0,
    term_of_payment_days: 0,
    max_credit: 0,
    customer_group_id: "",
    discount_type: "Pot. Grup Per Item",
    territory_id: "",
    sub_territory_id: "",
    sales_rep_id: "",
    is_pharmacy_facility: false,
    pharmacy_type: "KLINIK",
    customer_status: "Terdaftar",
    nib: "",
    operational_license_number: "",
    npwp: "",
    nik: "",
    nitku: "",
    passport_no: "",
    other_doc_id: "",
    tax_name: "",
    tax_email: "",
    tax_address: "",
    tax_country: "IDN",
    tax_doc_type: "TIN_NPWP",
    use_tax: "Default",
    tax_value_from: "Default",
    tax_type: "",
    tax_value: 0,
    sia_number: "",
    sia_expiry_date: "",
    apj_name: "",
    apj_stra_number: "",
    apj_sipa_number: "",
    apj_sipa_expiry_date: "",
    apj_phone: "",
    apj_email: "",
  });
  const unchanged = useUnchanged(formData, isEditing && modalOpen && formData.id);

  // Fetch Customers
  const { data: customers = [], isLoading } = useQuery({
    queryKey: ["customers", searchParam, sortBy, sortDir],
    queryFn: async () => {
      const res = await api.get(`/customers?search=${encodeURIComponent(searchParam)}&sort_by=${sortBy}&sort_dir=${sortDir}`);
      return res.data?.data || [];
    },
  });

  // Dibuka dari notifikasi: ?focus=<id> langsung menyorot pelanggan, ?status= langsung memfilter
  const focusId = searchParams.get("focus");
  const statusParam = searchParams.get("status");
  useEffect(() => {
    if (focusId) {
      setKeyword("");
      setSearchParam("");
      setStatusFilter("ALL");
      setSelectedId(focusId);
    } else if (statusParam === "PENDING_VERIFY") {
      setStatusFilter("PENDING_VERIFY");
      setPage(1);
    }
  }, [focusId, statusParam]);

  // Selected customer object
  const selectedCustomer = customers.find((c: any) => c.id === selectedId);

  // Fetch Transaction History for selected customer
  const { data: salesHistory = [], isLoading: isHistoryLoading } = useQuery({
    queryKey: ["customer-history", selectedId],
    queryFn: async () => {
      if (!selectedId) return [];
      try {
        const res = await api.get(`/sales?customer_id=${selectedId}`);
        return res.data?.data || [];
      } catch {
        return [];
      }
    },
    enabled: historyModalOpen && !!selectedId,
  });

  // Create / Update Customer
  const saveMutation = useMutation({
    mutationFn: async (payload: typeof formData) => {
      const cleanPayload: any = {
        ...payload,
        credit_limit: Number(payload.credit_limit) || 0,
        term_of_payment_days: Number(payload.term_of_payment_days) || 0,
        sia_expiry_date: payload.sia_expiry_date ? payload.sia_expiry_date : null,
        apj_sipa_expiry_date: payload.apj_sipa_expiry_date ? payload.apj_sipa_expiry_date : null,
        // ID kosong dikirim null (string kosong ditolak server)
        customer_group_id: payload.customer_group_id || null,
        territory_id: payload.territory_id || null,
        sales_rep_id: payload.sales_rep_id || null,
      };

      if (isEditing && cleanPayload.id) {
        // Status hanya dikirim bila diubah di form ini; verifikasi dokumen saat form terbuka tidak tertimpa
        if (payload.customer_status === originalStatus) delete cleanPayload.customer_status;
        return await api.put(`/customers/${cleanPayload.id}`, cleanPayload);
      }
      return await api.post("/customers", cleanPayload);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["customers"] });
      setModalOpen(false);
      resetForm();
    },
    onError: (err: any) => {
      alert("Gagal menyimpan data pelanggan: " + (err.response?.data?.message || err.message));
    },
  });

  // Delete Customer
  const deleteMutation = useMutation({
    mutationFn: async (id: string) => {
      return await api.delete(`/customers/${id}`);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["customers"] });
      setSelectedId(null);
    },
    onError: (err: any) => {
      alert("Gagal menghapus pelanggan: " + (err.response?.data?.message || err.message));
    },
  });

  // Wilayah & sales (penanggung jawab pelanggan untuk insentif)
  const { data: territoryList = [] } = useQuery({
    queryKey: ["territories-all"],
    queryFn: async () => (await api.get("/territories")).data?.data || [],
  });
  const { data: salesRepList = [] } = useQuery({
    queryKey: ["sales-reps-active"],
    queryFn: async () => (await api.get("/sales-reps?active=1&sort_by=name&sort_dir=asc")).data?.data || [],
  });

  // Customer Groups query
  const { data: customerGroups = [], refetch: refetchGroups } = useQuery({
    queryKey: ["customer-groups", groupSearch],
    queryFn: async () => {
      const res = await api.get(`/customer-groups?search=${encodeURIComponent(groupSearch)}`);
      return res.data?.data || [];
    },
  });

  const filteredGroups: any[] = customerGroups;
  const totalGroupPages = Math.max(1, Math.ceil(filteredGroups.length / groupPageSize));
  const pagedGroups = filteredGroups.slice((groupPage - 1) * groupPageSize, groupPage * groupPageSize);

  // Create customer group
  const createGroupMutation = useMutation({
    mutationFn: async (data: typeof groupForm) => {
      return await api.post("/customer-groups", {
        code: data.code || "auto",
        name: data.name,
        discount_percent: data.discount_percent,
        price_level: data.use_price_level ? data.price_level : 0,
      });
    },
    onSuccess: (res) => {
      queryClient.invalidateQueries({ queryKey: ["customer-groups"] });
      refetchGroups();
      setAddGroupOpen(false);
      setGroupForm({ code: "", name: "", discount_percent: 0, use_price_level: false, price_level: 1 });
      const newGroup = res.data?.data;
      if (newGroup) {
        setTempGroupId(newGroup.id);
        setFormData(prev => ({ ...prev, customer_group_id: newGroup.id }));
        setSelectedGroupName(newGroup.name);
      }
    },
    onError: (err: any) => {
      alert("Gagal menyimpan grup: " + (err.response?.data?.message || err.message));
    },
  });

  const resetForm = () => {
    const newId = typeof crypto !== "undefined" && crypto.randomUUID ? crypto.randomUUID() : "";
    setFormData({
      id: newId,
      updated_at: null,
      code: "",
      name: "",
      address: "",
      city: "",
      province: "",
      country: "",
      zip_code: "",
      phone: "",
      fax: "",
      contact_person: "",
      email: "",
      notes: "",
      account_number: "",
      account_name: "",
      bank_name: "",
      credit_limit: 0,
      credit_days_limit: 0,
      term_of_payment_days: 0,
      max_credit: 0,
      customer_group_id: "",
      discount_type: "Pot. Grup Per Item",
      territory_id: "",
      sub_territory_id: "",
      sales_rep_id: "",
      is_pharmacy_facility: false,
      pharmacy_type: "KLINIK",
      customer_status: "Terdaftar",
      nib: "",
      operational_license_number: "",
      npwp: "",
      nik: "",
      nitku: "",
      passport_no: "",
      other_doc_id: "",
      tax_name: "",
      tax_email: "",
      tax_address: "",
      tax_country: "IDN",
      tax_doc_type: "TIN_NPWP",
      use_tax: "Default",
      tax_value_from: "Default",
      tax_type: "",
      tax_value: 0,
      sia_number: "",
      sia_expiry_date: "",
      apj_name: "",
      apj_stra_number: "",
      apj_sipa_number: "",
      apj_sipa_expiry_date: "",
      apj_phone: "",
      apj_email: "",
    });
    setCustomerTab("UMUM");
    setFormInnerTab("DATA_UMUM");
    setIsEditing(false);
    setSelectedGroupName("");
    setTempGroupId("");
  };

  const handleOpenAdd = () => {
    resetForm();
    setIsEditing(false);
    setModalOpen(true);
  };

  const handleTabChange = (tab: "UMUM" | "PBF") => {
    setCustomerTab(tab);
    setFormData((prev) => ({
      ...prev,
      is_pharmacy_facility: tab === "PBF",
    }));
  };

  const handleOpenEdit = (cust?: any) => {
    const target = cust || selectedCustomer;
    if (!target) {
      alert("Silakan pilih data pelanggan terlebih dahulu.");
      return;
    }
    const isPbf = Boolean(target.is_pharmacy_facility);
    setCustomerTab(isPbf ? "PBF" : "UMUM");
    setFormInnerTab("DATA_UMUM");
    setFormData({
      id: target.id,
      updated_at: target.updated_at || null,
      code: target.code || "",
      name: target.name || "",
      address: target.address || "",
      city: target.city || "",
      province: target.province || "",
      country: target.country || "",
      zip_code: target.zip_code || "",
      phone: target.phone || "",
      fax: target.fax || "",
      contact_person: target.contact_person || "",
      email: target.email || "",
      notes: target.notes || "",
      account_number: target.account_number || "",
      account_name: target.account_name || "",
      bank_name: target.bank_name || "",
      credit_limit: target.credit_limit || 0,
      credit_days_limit: target.credit_days_limit || 0,
      term_of_payment_days: target.term_of_payment_days || 0,
      max_credit: target.max_credit || 0,
      customer_group_id: target.customer_group_id || "",
      discount_type: target.discount_type || "Pot. Grup Per Item",
      territory_id: target.territory_id || "",
      sub_territory_id: target.sub_territory_id || "",
      sales_rep_id: target.sales_rep_id || "",
      is_pharmacy_facility: isPbf,
      pharmacy_type: target.pharmacy_type || "KLINIK",
      customer_status: target.customer_status || "Terdaftar",
      nib: target.nib || "",
      operational_license_number: target.operational_license_number || target.sia_number || "",
      npwp: target.npwp || "",
      nik: target.nik || "",
      nitku: target.nitku || "",
      passport_no: target.passport_no || "",
      other_doc_id: target.other_doc_id || "",
      tax_name: target.tax_name || "",
      tax_email: target.tax_email || "",
      tax_address: target.tax_address || "",
      tax_country: target.tax_country || "IDN",
      tax_doc_type: target.tax_doc_type || "TIN_NPWP",
      use_tax: target.use_tax || "Default",
      tax_value_from: target.tax_value_from || "Default",
      tax_type: target.tax_type || "",
      tax_value: target.tax_value || 0,
      sia_number: target.sia_number || target.operational_license_number || "",
      sia_expiry_date: target.sia_expiry_date ? target.sia_expiry_date.split("T")[0] : "",
      apj_name: target.apj_name || "",
      apj_stra_number: target.apj_stra_number || "",
      apj_sipa_number: target.apj_sipa_number || "",
      apj_sipa_expiry_date: target.apj_sipa_expiry_date ? target.apj_sipa_expiry_date.split("T")[0] : "",
      apj_phone: target.apj_phone || target.phone || "",
      apj_email: target.apj_email || target.email || "",
    });
    setOriginalStatus(target.customer_status || "Terdaftar");
    setSelectedGroupName(target.customer_group?.name || "");
    setTempGroupId(target.customer_group_id || "");
    setSelectedId(target.id);
    setIsEditing(true);
    setModalOpen(true);
  };

  const handleDelete = () => {
    if (!selectedId) {
      alert("Silakan pilih baris pelanggan yang ingin dihapus.");
      return;
    }
    if (confirm(`Apakah Anda yakin ingin menghapus pelanggan "${selectedCustomer?.name || selectedId}"?`)) {
      deleteMutation.mutate(selectedId);
    }
  };

  const handleOpenHistory = () => {
    if (!selectedId) {
      alert("Silakan pilih pelanggan terlebih dahulu untuk melihat history transaksi.");
      return;
    }
    setHistoryModalOpen(true);
  };

  const verifyMutation = useMutation({
    mutationFn: async ({ id, action, notes }: { id: string; action: "verify" | "unverify" | "reject"; notes?: string }) => {
      const res = await api.post(`/customers/${id}/verify`, { action, notes });
      return res.data;
    },
    onSuccess: (data) => {
      queryClient.invalidateQueries({ queryKey: ["customers"] });
      queryClient.invalidateQueries({ queryKey: ["documents"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard-alerts"] });
      alert(data?.message || "Status verifikasi pelanggan berhasil diperbarui.");
    },
    onError: (err: any) => {
      alert("Gagal memverifikasi pelanggan: " + (err.response?.data?.message || err.message));
    },
  });

  const handleVerifyCustomer = () => {
    if (!selectedId) {
      alert("Silakan pilih pelanggan terlebih dahulu untuk diverifikasi.");
      return;
    }
    const isCurrentlyVerified = Boolean(selectedCustomer?.is_verified);
    const actionText = isCurrentlyVerified ? "membatalkan verifikasi" : "memverifikasi legalitas sarana";
    if (confirm(`Apakah Anda yakin ingin ${actionText} untuk pelanggan "${selectedCustomer?.name}"?`)) {
      verifyMutation.mutate({ id: selectedId, action: isCurrentlyVerified ? "unverify" : "verify" });
    }
  };

  const handleRejectCustomer = () => {
    if (!selectedId) return;
    const notes = prompt(`Alasan menolak "${selectedCustomer?.name}" (tampil di aplikasi pelanggan):`)?.trim();
    if (notes) verifyMutation.mutate({ id: selectedId, action: "reject", notes });
  };

  const handleSearch = () => {
    setSearchParam(keyword);
    setPage(1);
  };

  const toggleSortDir = () => {
    setSortDir((prev) => (prev === "asc" ? "desc" : "asc"));
  };

  const formatNumber = (num: number) => {
    if (num === undefined || num === null) return "0.00";
    return Number(num).toLocaleString("id-ID", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  };

  // Perlu diperiksa: belum terverifikasi (kecuali sudah ditolak), atau ada dokumen baru
  const needsVerify = (c: any) =>
    c.pending_docs > 0 || (!c.is_verified && c.customer_status !== "Ditolak" && (c.is_pharmacy_facility || c.customer_status === "Menunggu Verifikasi"));

  // Status counts & Filtered customers
  const pendingVerifyCount = customers.filter(
    needsVerify
  ).length;
  const verifiedCount = customers.filter((c: any) => c.is_verified).length;
  const pharmacyCount = customers.filter((c: any) => c.is_pharmacy_facility).length;
  const generalCount = customers.filter((c: any) => !c.is_pharmacy_facility).length;

  const filteredCustomers = customers.filter((c: any) => {
    if (statusFilter === "PENDING_VERIFY") {
      return needsVerify(c);
    }
    if (statusFilter === "VERIFIED") {
      return c.is_verified;
    }
    if (statusFilter === "PHARMACY") {
      return c.is_pharmacy_facility;
    }
    if (statusFilter === "GENERAL") {
      return !c.is_pharmacy_facility;
    }
    return true;
  });

  // Pagination & Sort calculation
  const sortedCustomers = sortTableData(filteredCustomers, sortOption);
  const totalPages = Math.max(1, Math.ceil(sortedCustomers.length / pageSize));
  const focusIndex = focusId ? sortedCustomers.findIndex((c: any) => c.id === focusId) : -1;
  useEffect(() => {
    if (focusIndex >= 0) setPage(Math.floor(focusIndex / pageSize) + 1);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [focusId, focusIndex >= 0]);
  const paginatedData = printing ? sortedCustomers : sortedCustomers.slice((page - 1) * pageSize, page * pageSize);

  const renderToolbar = (withExtraActions = false) => (
    <div className="flex flex-wrap items-center justify-between gap-2 py-1">
      <div className="flex items-center gap-2">
        <div className="inline-flex items-center border border-slate-300 rounded bg-white text-xs text-slate-700 shadow-xs h-6">
          <button
            onClick={() => setPage((p) => Math.max(1, p - 1))}
            disabled={page <= 1}
            className="px-2.5 h-full hover:bg-slate-100 disabled:opacity-40 border-r border-slate-200 transition rounded-l"
            title="Halaman Sebelumnya"
          >
            &lt;
          </button>
          <span className="px-3 h-full flex items-center font-semibold text-slate-700">
            Hal {page}/{totalPages}
          </span>
          <button
            onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
            disabled={page >= totalPages}
            className="px-2.5 h-full hover:bg-slate-100 disabled:opacity-40 border-l border-slate-200 transition rounded-r"
            title="Halaman Berikutnya"
          >
            &gt;
          </button>
        </div>

        <MasterToolbarButtons
          onAdd={handleOpenAdd}
          onEdit={() => handleOpenEdit()}
          editDisabled={!selectedId}
          onDelete={handleDelete}
          deleteDisabled={!selectedId}
          onPrint={() => window.print()}
          extraButtons={
            withExtraActions ? (
              <div className="flex items-center gap-2">
                <button
                  onClick={handleOpenHistory}
                  disabled={!selectedId}
                  className="h-6 px-3 border border-slate-300 rounded bg-white hover:bg-slate-50 text-slate-700 font-semibold text-xs flex items-center gap-1.5 shadow-xs transition disabled:opacity-40"
                >
                  <History className="w-3.5 h-3.5 text-slate-500" />
                  <span>History Transaksi</span>
                </button>

                <button
                  onClick={handleVerifyCustomer}
                  disabled={!selectedId || !selectedCustomer?.is_pharmacy_facility || verifyMutation.isPending}
                  className={`h-6 px-3 border rounded font-semibold text-xs flex items-center gap-1.5 shadow-xs transition ${
                    !selectedId || !selectedCustomer?.is_pharmacy_facility
                      ? "border-slate-200 bg-slate-100 text-slate-400 cursor-not-allowed opacity-50"
                      : selectedCustomer?.is_verified
                      ? "border-emerald-500 bg-emerald-600 hover:bg-emerald-700 text-white"
                      : "border-emerald-300 bg-emerald-50 hover:bg-emerald-100 text-emerald-700"
                  }`}
                  title={
                    !selectedId
                      ? "Silakan pilih pelanggan terlebih dahulu"
                      : !selectedCustomer?.is_pharmacy_facility
                      ? "Verifikasi CDOB hanya berlaku untuk Pelanggan PBF"
                      : selectedCustomer?.is_verified
                      ? "Klik untuk membatalkan verifikasi pelanggan"
                      : "Klik untuk memverifikasi legalitas sarana pelanggan (CDOB)"
                  }
                >
                  <CheckCircle className="w-3.5 h-3.5" />
                  <span>
                    {verifyMutation.isPending
                      ? "Memproses..."
                      : selectedCustomer?.is_verified
                      ? "🛡️ Terverifikasi"
                      : "✓ Verifikasi Pelanggan"}
                  </span>
                </button>

                {selectedCustomer?.is_pharmacy_facility && selectedCustomer?.customer_status !== "Ditolak" && (
                  <button
                    type="button"
                    onClick={handleRejectCustomer}
                    disabled={verifyMutation.isPending}
                    className="h-6 px-2.5 inline-flex items-center gap-1 rounded border border-rose-300 bg-rose-50 hover:bg-rose-100 text-rose-700 text-xs font-medium disabled:opacity-50"
                    title="Tolak verifikasi dan kirim alasannya ke aplikasi pelanggan"
                  >
                    <X className="w-3.5 h-3.5" />
                    <span>Tolak</span>
                  </button>
                )}

                <button
                  type="button"
                  onClick={() => {
                    if (!selectedId) {
                      alert("Silakan pilih data pelanggan terlebih dahulu.");
                      return;
                    }
                    if (!selectedCustomer?.is_pharmacy_facility) {
                      alert("Dokumen Izin Sarana hanya berlaku untuk Pelanggan PBF / Sarana Farmasi.");
                      return;
                    }
                    setDocModalTargetId(selectedId);
                    setIsDocModalOpen(true);
                  }}
                  disabled={!selectedId || !selectedCustomer?.is_pharmacy_facility}
                  className={`h-6 px-3 border rounded font-semibold text-xs flex items-center gap-1.5 shadow-xs transition ${
                    !selectedId || !selectedCustomer?.is_pharmacy_facility
                      ? "border-slate-200 bg-slate-100 text-slate-400 cursor-not-allowed opacity-50"
                      : "border-emerald-300 bg-emerald-50 hover:bg-emerald-100 text-emerald-800"
                  }`}
                  title={
                    !selectedId
                      ? "Silakan pilih pelanggan terlebih dahulu"
                      : !selectedCustomer?.is_pharmacy_facility
                      ? "Dokumen Izin Sarana hanya berlaku untuk Pelanggan PBF"
                      : "Upload / Kelola Izin Sarana Farmasi (SIA / Izin RS / SIPA APJ)"
                  }
                >
                  <span>📎</span>
                  <span>Dokumen Izin Sarana</span>
                </button>
              </div>
            ) : null
          }
        />
      </div>
    </div>
  );

  return (
    <div className="flex flex-col h-full min-h-0 space-y-1 text-xs select-none">
      {/* Page Header */}
      <div className="shrink-0 flex items-center gap-2 border-b border-slate-200 pb-1">
        <button
          onClick={() => window.history.back()}
          className="p-1 text-slate-600 hover:text-slate-900 rounded hover:bg-slate-100 transition"
        >
          <ChevronLeft className="w-5 h-5" />
        </button>
        <h1 className="text-base font-semibold text-slate-800 tracking-tight">Daftar Pelanggan</h1>
      </div>

      {/* Filters Bar */}
      <div className="shrink-0 bg-white border border-slate-200 rounded p-2 shadow-2xs space-y-1.5">
        <div className="grid grid-cols-1 md:grid-cols-12 gap-3 items-center text-xs">
          {/* Kata Kunci */}
          <div className="md:col-span-5 flex items-center gap-2">
            <label className="w-24 shrink-0 text-slate-700 font-medium">Kata Kunci :</label>
            <input
              type="text"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && handleSearch()}
              placeholder="Cari kode, nama, kota, alamat..."
              className="flex-1 h-6 px-2.5 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-blue-500 text-xs"
            />
          </div>

          {/* Urut Berdasar (5 Pilihan Standar) */}
          <div className="md:col-span-5">
            <TableSortSelect
              value={sortOption}
              onChange={(val) => {
                setSortOption(val);
                const { sortBy: sb, sortDir: sd } = parseSortValue(val);
                setSortBy(sb);
                setSortDir(sd);
                setPage(1);
              }}
              codeLabel="Kode Pelanggan"
              nameLabel="Nama Pelanggan"
            />
          </div>

          {/* Cari Button */}
          <div className="md:col-span-2 flex justify-end">
            <button
              onClick={handleSearch}
              className="h-6 px-4 bg-sky-500 hover:bg-sky-600 text-white font-medium rounded flex items-center gap-1.5 shadow-xs transition text-xs"
            >
              <Search className="w-3.5 h-3.5" />
              <span>Cari</span>
            </button>
          </div>
        </div>
      </div>

      {/* Status Filter Tabs (Mobile & CDOB Sync) */}
      <div className="shrink-0 flex flex-wrap items-center gap-1.5 bg-white border border-slate-200 rounded p-1.5 shadow-2xs">
        <button
          onClick={() => { setStatusFilter("ALL"); setPage(1); }}
          className={`px-3 py-1 rounded text-xs font-semibold transition ${
            statusFilter === "ALL"
              ? "bg-slate-800 text-white shadow-2xs"
              : "bg-slate-100 hover:bg-slate-200 text-slate-700"
          }`}
        >
          Semua Pelanggan ({customers.length})
        </button>
        <button
          onClick={() => { setStatusFilter("PENDING_VERIFY"); setPage(1); }}
          className={`px-3 py-1 rounded text-xs font-semibold transition flex items-center gap-1.5 ${
            statusFilter === "PENDING_VERIFY"
              ? "bg-amber-600 text-white shadow-2xs"
              : pendingVerifyCount > 0
              ? "bg-amber-100 hover:bg-amber-200 text-amber-900 border border-amber-300"
              : "bg-slate-100 hover:bg-slate-200 text-slate-700"
          }`}
        >
          <span>⏳ Menunggu Verifikasi (Pendaftaran Mobile/Sarana)</span>
          {pendingVerifyCount > 0 && (
            <span className="px-1.5 py-0.2 text-[10px] font-bold rounded-full bg-amber-500 text-white">
              {pendingVerifyCount}
            </span>
          )}
        </button>
        <button
          onClick={() => { setStatusFilter("VERIFIED"); setPage(1); }}
          className={`px-3 py-1 rounded text-xs font-semibold transition flex items-center gap-1.5 ${
            statusFilter === "VERIFIED"
              ? "bg-emerald-600 text-white shadow-2xs"
              : "bg-slate-100 hover:bg-slate-200 text-slate-700"
          }`}
        >
          <span>🛡️ Terverifikasi CDOB ({verifiedCount})</span>
        </button>
        <button
          onClick={() => { setStatusFilter("PHARMACY"); setPage(1); }}
          className={`px-3 py-1 rounded text-xs font-semibold transition ${
            statusFilter === "PHARMACY"
              ? "bg-sky-600 text-white shadow-2xs"
              : "bg-slate-100 hover:bg-slate-200 text-slate-700"
          }`}
        >
          Sarana Farmasi / PBF ({pharmacyCount})
        </button>
        <button
          onClick={() => { setStatusFilter("GENERAL"); setPage(1); }}
          className={`px-3 py-1 rounded text-xs font-semibold transition ${
            statusFilter === "GENERAL"
              ? "bg-slate-600 text-white shadow-2xs"
              : "bg-slate-100 hover:bg-slate-200 text-slate-700"
          }`}
        >
          Umum ({generalCount})
        </button>
      </div>

      {/* Top Toolbar with History & Verification */}
      <div className="shrink-0">{renderToolbar(true)}</div>

      {/* Table Section */}
      <div className="flex-1 min-h-0 bg-white border border-slate-200 rounded shadow-2xs overflow-auto">
        <table className="w-full text-left text-xs border-collapse">
          <thead className="bg-slate-100 text-slate-700 font-semibold text-[11px] border-b border-slate-200 sticky top-0 z-10 shadow-2xs">
              <tr>
                <th className="py-2 px-2.5 w-16 text-center border-r border-slate-200">Aksi</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Kode</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap min-w-[180px]">Nama Sarana / Toko</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap min-w-[170px]">Status Legalitas CDOB</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap min-w-[240px]">Alamat</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Kota</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Wilayah / Sales</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Provinsi</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Telepon</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Kontak APJ</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Email</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap text-right">Jml Transaksi</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap text-right">Total Belanja</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap text-right">Rata-Rata Belanja</th>
                <th className="py-2 px-3 border-r border-slate-200 whitespace-nowrap">Kunjungan Terakhir</th>
                <th className="py-2 px-3 whitespace-nowrap">Keterangan</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {isLoading ? (
                <tr>
                  <td colSpan={16} className="py-8 text-center text-slate-400">
                    Memuat data pelanggan...
                  </td>
                </tr>
              ) : paginatedData.length === 0 ? (
                <tr>
                  <td colSpan={16} className="py-8 text-center text-slate-400">
                    Tidak ada data pelanggan ditemukan.
                  </td>
                </tr>
              ) : (
                paginatedData.map((c: any) => {
                  const isSelected = selectedId === c.id;
                  return (
                    <tr
                      key={c.id}
                      onClick={() => setSelectedId(c.id)}
                      className={`cursor-pointer transition border-b border-slate-100 ${
                        isSelected ? "bg-sky-50/80 font-medium text-sky-950" : "hover:bg-slate-50/80 text-slate-800"
                      }`}
                    >
                      <td className="py-1.5 px-2 text-center border-r border-slate-100 whitespace-nowrap">
                        <div className="flex items-center justify-center gap-1">
                          <button
                            onClick={(e) => {
                              e.stopPropagation();
                              handleOpenEdit(c);
                            }}
                            className="p-1 text-sky-600 hover:text-sky-800 hover:bg-sky-100 rounded transition"
                            title="Edit Pelanggan"
                          >
                            <Pencil className="w-3.5 h-3.5" />
                          </button>
                          {c.is_pharmacy_facility && (
                            <button
                              onClick={(e) => {
                                e.stopPropagation();
                                setSelectedId(c.id);
                                setDocModalTargetId(c.id);
                                setIsDocModalOpen(true);
                              }}
                              className="px-1.5 py-0.5 text-[10px] font-semibold bg-emerald-50 hover:bg-emerald-100 text-emerald-800 border border-emerald-300 rounded transition flex items-center gap-0.5"
                              title="Buka & Verifikasi Berkas Dokumen CDOB Pelanggan"
                            >
                              <span>📎</span>
                              <span>Dokumen</span>
                            </button>
                          )}
                        </div>
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 font-mono text-[11px] font-semibold text-slate-900 whitespace-nowrap">
                        {c.code}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 font-semibold text-slate-800 whitespace-nowrap">
                        <div className="flex items-center gap-1.5">
                          <span>{c.name}</span>
                          {c.pharmacy_type && c.is_pharmacy_facility && (
                            <span className="text-[9px] font-medium px-1.5 py-0.2 rounded bg-slate-100 text-slate-600">
                              {c.pharmacy_type}
                            </span>
                          )}
                        </div>
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 whitespace-nowrap">
                        {c.is_verified ? (
                          <span className="text-[10px] font-bold px-2 py-0.5 rounded-full bg-emerald-100 text-emerald-800 border border-emerald-300 inline-flex items-center gap-1">
                            <span>🛡️</span>
                            <span>Terverifikasi CDOB</span>
                          </span>
                        ) : c.customer_status === "Ditolak" ? (
                          <span className="text-[10px] font-bold px-2 py-0.5 rounded-full bg-rose-100 text-rose-800 border border-rose-300 inline-flex items-center gap-1" title={c.verified_notes || "Dokumen ditolak"}>
                            <span>❌</span>
                            <span title={c.verified_notes || ""}>Ditolak</span>
                          </span>
                        ) : c.is_pharmacy_facility || c.customer_status === "Menunggu Verifikasi" ? (
                          <span className="text-[10px] font-bold px-2 py-0.5 rounded-full bg-amber-100 text-amber-900 border border-amber-300 inline-flex items-center gap-1 animate-pulse" title="Menunggu persetujuan APJ / verifikasi dokumen CDOB">
                            <span>⏳</span>
                            <span>Menunggu Verifikasi</span>
                          </span>
                        ) : (
                          <span className="text-[10px] font-medium px-2 py-0.5 rounded-full bg-slate-100 text-slate-600">
                            Pelanggan Umum
                          </span>
                        )}
                        {c.pending_docs > 0 && (
                          <span className="ml-1 text-[10px] font-semibold px-1.5 py-0.5 rounded-full bg-sky-100 text-sky-800" title="Dokumen menunggu diperiksa">
                            {c.pending_docs} dokumen baru
                          </span>
                        )}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-600 text-[11px]">
                        {c.address || "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-700 whitespace-nowrap">
                        {c.city || "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-700 whitespace-nowrap text-[11px]">
                        <div>{c.territory?.name || "-"}</div>
                        {c.sales_rep?.name && <div className="text-sky-700 font-semibold">{c.sales_rep.name}</div>}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-700 whitespace-nowrap">
                        {c.province || "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-600 whitespace-nowrap font-mono text-[11px]">
                        {c.phone || "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-600 whitespace-nowrap">
                        {c.contact_person || c.apj_name || "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-slate-500 whitespace-nowrap">
                        {c.email || "-"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-right font-mono text-[11px] whitespace-nowrap">
                        {c.total_orders !== undefined ? Number(c.total_orders).toLocaleString("id-ID") : "0.00"}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-right font-mono text-[11px] font-semibold text-slate-900 whitespace-nowrap">
                        {formatNumber(c.total_spent)}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 text-right font-mono text-[11px] text-slate-600 whitespace-nowrap">
                        {formatNumber(c.avg_spent)}
                      </td>
                      <td className="py-1.5 px-3 border-r border-slate-100 font-mono text-[11px] text-slate-600 whitespace-nowrap">
                        {c.last_visit || "-"}
                      </td>
                      <td className="py-1.5 px-3 text-slate-600 text-[11px]">
                        {c.notes || "-"}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
      </div>

      {/* Bottom Toolbar */}
      <div className="shrink-0 pt-0.5">{renderToolbar(false)}</div>

      {/* Customer Group Picker — single modal, no stacking */}
      {groupPickerOpen && (
        <div className="fixed inset-0 z-[70] flex items-center justify-center bg-black/50 p-4">
          <div className="bg-white rounded-lg shadow-2xl w-[560px] border border-slate-200 flex flex-col" style={{ maxHeight: "75vh" }}>

            {/* Header — changes title based on view */}
            <div className="flex items-center gap-2 px-4 py-2.5 border-b border-slate-200 bg-slate-50 shrink-0">
              {addGroupOpen && (
                <button onClick={() => setAddGroupOpen(false)} className="p-1 rounded hover:bg-slate-200 text-slate-500 mr-1"><ChevronLeft size={16} /></button>
              )}
              <span className="text-sm font-semibold text-slate-700 flex-1">
                {addGroupOpen ? "Tambah Grup Pelanggan" : "Grup Pelanggan"}
              </span>
              <button onClick={() => { setGroupPickerOpen(false); setAddGroupOpen(false); }} className="p-1 rounded hover:bg-slate-200 text-slate-500"><X size={16} /></button>
            </div>

            {/* ── LIST VIEW ── */}
            {!addGroupOpen && (
              <>
                {/* Toolbar */}
                <div className="flex items-center gap-1.5 px-3 py-2 border-b border-slate-100 bg-slate-50 shrink-0">
                  <button onClick={() => setGroupPage(p => Math.max(1, p - 1))} disabled={groupPage === 1} className="h-6 w-6 flex items-center justify-center rounded border border-slate-300 bg-white text-slate-500 disabled:opacity-40 hover:bg-slate-100"><ChevronLeft size={13} /></button>
                  <span className="text-xs text-slate-500 min-w-[64px] text-center">Hal {groupPage} / {totalGroupPages}</span>
                  <button onClick={() => setGroupPage(p => Math.min(totalGroupPages, p + 1))} disabled={groupPage === totalGroupPages} className="h-6 w-6 flex items-center justify-center rounded border border-slate-300 bg-white text-slate-500 disabled:opacity-40 hover:bg-slate-100"><ChevronRight size={13} /></button>
                  <button
                    onClick={() => { setAddGroupOpen(true); setGroupForm({ code: "", name: "", discount_percent: 0, use_price_level: false, price_level: 1 }); }}
                    title="Tambah grup baru"
                    className="h-6 w-6 flex items-center justify-center rounded bg-emerald-500 hover:bg-emerald-600 text-white ml-1"
                  ><Plus size={13} /></button>
                  <button
                    onClick={() => {
                      const g = filteredGroups.find((g: any) => g.id === tempGroupId);
                      if (g) { setFormData(prev => ({ ...prev, customer_group_id: g.id })); setSelectedGroupName(g.name); }
                      setGroupPickerOpen(false);
                    }}
                    disabled={!tempGroupId}
                    className="flex items-center gap-1 h-6 px-2.5 rounded bg-emerald-500 hover:bg-emerald-600 disabled:opacity-40 text-white text-xs font-medium ml-1"
                  ><Check size={12} /> Pilih</button>
                  <div className="ml-auto relative">
                    <Search size={12} className="absolute left-2 top-1/2 -translate-y-1/2 text-slate-400" />
                    <input
                      value={groupSearch}
                      onChange={e => { setGroupSearch(e.target.value); setGroupPage(1); }}
                      placeholder="Cari..."
                      className="h-6 pl-6 pr-2 text-xs rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-400 w-32"
                    />
                  </div>
                </div>

                {/* Table */}
                <div className="flex-1 overflow-y-auto">
                  <table className="w-full text-xs">
                    <thead className="sticky top-0 bg-slate-50 border-b border-slate-200">
                      <tr>
                        <th className="w-7 px-2 py-2"></th>
                        <th className="text-left px-3 py-2 font-semibold text-slate-600">Kode</th>
                        <th className="text-left px-3 py-2 font-semibold text-slate-600">Grup</th>
                        <th className="text-right px-3 py-2 font-semibold text-slate-600">Potongan</th>
                        <th className="text-right px-3 py-2 font-semibold text-slate-600">Level Harga</th>
                      </tr>
                    </thead>
                    <tbody>
                      {pagedGroups.length === 0 && (
                        <tr><td colSpan={5} className="text-center py-10 text-slate-400">Tidak ada data</td></tr>
                      )}
                      {pagedGroups.map((group: any) => (
                        <tr
                          key={group.id}
                          onClick={() => setTempGroupId(group.id)}
                          onDoubleClick={() => { setFormData(prev => ({ ...prev, customer_group_id: group.id })); setSelectedGroupName(group.name); setGroupPickerOpen(false); }}
                          className={`cursor-pointer border-b border-slate-100 hover:bg-sky-50 ${tempGroupId === group.id ? "bg-sky-50" : ""}`}
                        >
                          <td className="text-center px-2 py-1.5">{tempGroupId === group.id && <Check size={12} className="text-emerald-500 mx-auto" />}</td>
                          <td className="px-3 py-1.5">{group.code}</td>
                          <td className="px-3 py-1.5">{group.name}</td>
                          <td className="text-right px-3 py-1.5">{(group.discount_percent || 0).toFixed(2)}</td>
                          <td className="text-right px-3 py-1.5">{group.price_level > 0 ? group.price_level : "-"}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>

                {/* Bottom toolbar */}
                <div className="flex items-center gap-1.5 px-3 py-2 border-t border-slate-100 bg-slate-50 shrink-0">
                  <button onClick={() => setGroupPage(p => Math.max(1, p - 1))} disabled={groupPage === 1} className="h-6 w-6 flex items-center justify-center rounded border border-slate-300 bg-white text-slate-500 disabled:opacity-40 hover:bg-slate-100"><ChevronLeft size={13} /></button>
                  <span className="text-xs text-slate-500 min-w-[64px] text-center">Hal {groupPage} / {totalGroupPages}</span>
                  <button onClick={() => setGroupPage(p => Math.min(totalGroupPages, p + 1))} disabled={groupPage === totalGroupPages} className="h-6 w-6 flex items-center justify-center rounded border border-slate-300 bg-white text-slate-500 disabled:opacity-40 hover:bg-slate-100"><ChevronRight size={13} /></button>
                  <button
                    onClick={() => { setAddGroupOpen(true); setGroupForm({ code: "", name: "", discount_percent: 0, use_price_level: false, price_level: 1 }); }}
                    className="h-6 w-6 flex items-center justify-center rounded bg-emerald-500 hover:bg-emerald-600 text-white ml-1"
                  ><Plus size={13} /></button>
                  <button
                    onClick={() => {
                      const g = filteredGroups.find((g: any) => g.id === tempGroupId);
                      if (g) { setFormData(prev => ({ ...prev, customer_group_id: g.id })); setSelectedGroupName(g.name); }
                      setGroupPickerOpen(false);
                    }}
                    disabled={!tempGroupId}
                    className="flex items-center gap-1 h-6 px-2.5 rounded bg-emerald-500 hover:bg-emerald-600 disabled:opacity-40 text-white text-xs font-medium ml-1"
                  ><Check size={12} /> Pilih</button>
                </div>
              </>
            )}

            {/* ── ADD FORM VIEW ── replaces list, same modal */}
            {addGroupOpen && (
              <div className="p-5 space-y-3 text-xs overflow-y-auto">
                <div>
                  <label className="block text-slate-600 font-medium mb-1">Kode Grup :</label>
                  <input
                    value={groupForm.code}
                    onChange={e => setGroupForm(f => ({ ...f, code: e.target.value }))}
                    placeholder="Kosongkan untuk auto"
                    className="w-full h-8 px-3 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500 text-sm"
                  />
                </div>
                <div>
                  <label className="block text-slate-600 font-medium mb-1">Nama :</label>
                  <input
                    autoFocus
                    value={groupForm.name}
                    onChange={e => setGroupForm(f => ({ ...f, name: e.target.value }))}
                    placeholder="Nama grup pelanggan"
                    className="w-full h-8 px-3 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500 text-sm"
                  />
                </div>
                <div>
                  <label className="block text-slate-600 font-medium mb-1">Potongan :</label>
                  <input
                    type="number"
                    min={0}
                    max={100}
                    step={0.01}
                    value={groupForm.discount_percent}
                    onChange={e => setGroupForm(f => ({ ...f, discount_percent: Number(e.target.value) }))}
                    className="w-full h-8 px-3 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500 text-right text-sm"
                  />
                </div>
                <div className="flex items-center gap-2 py-1">
                  <input
                    id="use_price_level"
                    type="checkbox"
                    checked={groupForm.use_price_level}
                    onChange={e => setGroupForm(f => ({ ...f, use_price_level: e.target.checked }))}
                    className="rounded w-4 h-4"
                  />
                  <label htmlFor="use_price_level" className="text-slate-700 font-medium cursor-pointer text-sm">Aktifkan Harga Pelanggan</label>
                </div>
                {groupForm.use_price_level && (
                  <div>
                    <label className="block text-slate-600 font-medium mb-1">Level Harga :</label>
                    <select
                      value={groupForm.price_level}
                      onChange={e => setGroupForm(f => ({ ...f, price_level: Number(e.target.value) }))}
                      className="w-full h-8 px-3 rounded border border-slate-300 bg-white focus:outline-none focus:ring-1 focus:ring-sky-500 text-sm"
                    >
                      {[1, 2, 3, 4, 5, 6].map(n => (
                        <option key={n} value={n}>{n}</option>
                      ))}
                    </select>
                  </div>
                )}
                <div className="flex justify-end gap-2 pt-2 border-t border-slate-100">
                  <button onClick={() => setAddGroupOpen(false)} className="px-4 py-1.5 rounded border border-slate-300 text-slate-600 text-xs hover:bg-slate-50">Batal</button>
                  <button
                    onClick={() => createGroupMutation.mutate(groupForm)}
                    disabled={!groupForm.name.trim() || createGroupMutation.isPending}
                    className="px-5 py-1.5 rounded bg-emerald-500 hover:bg-emerald-600 disabled:opacity-50 text-white text-xs font-medium"
                  >{createGroupMutation.isPending ? "Menyimpan..." : "Simpan"}</button>
                </div>
              </div>
            )}

          </div>
        </div>
      )}

      {/* Add / Edit Customer Modal */}
      {modalOpen && (
        <div className="fixed inset-0 z-50 bg-black/40 backdrop-blur-xs flex items-center justify-center p-4">
          <div className="bg-white rounded-xl shadow-2xl w-full max-w-5xl max-h-[92vh] border border-slate-200 overflow-hidden animate-in fade-in zoom-in-95 duration-150 flex flex-col">
            {/* Modal Header */}
            <div className="flex items-center justify-between px-4 py-2.5 bg-slate-50 border-b border-slate-200 shrink-0">
              <div className="flex items-center gap-2 min-w-0">
                <Users className="w-4 h-4 text-sky-600 shrink-0" />
                <h2 className="text-xs font-bold text-slate-800 truncate">
                  {isEditing ? `Edit Pelanggan : ${formData.code || formData.name}` : "Tambah Pelanggan Baru"}
                </h2>
                {formData.is_pharmacy_facility && (
                  <span className="text-[10px] font-semibold px-2 py-0.5 rounded bg-emerald-100 text-emerald-800 border border-emerald-300 shrink-0">
                    PBF / Sarana Farmasi
                  </span>
                )}
              </div>
              <button
                onClick={() => setModalOpen(false)}
                className="text-slate-400 hover:text-slate-600 rounded p-1 hover:bg-slate-200/60 transition"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            {/* Inner Tab Selector: Data Umum / Data Pendukung Pajak */}
            <div className="flex items-center border-b border-slate-200 bg-slate-100/70 px-4 pt-1.5 gap-1 shrink-0">
              <button
                type="button"
                onClick={() => setFormInnerTab("DATA_UMUM")}
                className={`px-4 py-1.5 font-bold text-xs rounded-t border-t border-x transition-all ${
                  formInnerTab === "DATA_UMUM"
                    ? "bg-white text-sky-700 border-slate-200 shadow-2xs -mb-px"
                    : "text-slate-600 hover:text-slate-900 border-transparent hover:bg-slate-200/50"
                }`}
              >
                Data Umum
              </button>
              <button
                type="button"
                onClick={() => setFormInnerTab("PAJAK")}
                className={`px-4 py-1.5 font-bold text-xs rounded-t border-t border-x transition-all ${
                  formInnerTab === "PAJAK"
                    ? "bg-white text-sky-700 border-slate-200 shadow-2xs -mb-px"
                    : "text-slate-600 hover:text-slate-900 border-transparent hover:bg-slate-200/50"
                }`}
              >
                Data Pendukung Pajak
              </button>
            </div>

            {/* Modal Body / Form */}
            <form
              onSubmit={(e) => {
                e.preventDefault();
                saveMutation.mutate(formData);
              }}
              className="overflow-y-auto text-xs flex-1 flex flex-col"
            >
              <div className="flex-1 p-4 overflow-y-auto">
                {formInnerTab === "DATA_UMUM" ? (
                  /* TAB DATA UMUM */
                  <div className="flex gap-4">
                    {/* Left column */}
                    <div className="flex-1 min-w-0 space-y-2">
                      <div className="grid grid-cols-2 gap-2">
                        <div>
                          <label className="block text-slate-600 font-medium mb-0.5">
                            Kode <span className="text-rose-500">*</span>
                          </label>
                          <input
                            type="text"
                            required
                            value={formData.code}
                            onChange={(e) => setFormData({ ...formData, code: e.target.value })}
                            placeholder="PL-001"
                            className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500 font-mono"
                          />
                        </div>
                        <div>
                          <label className="block text-slate-600 font-medium mb-0.5">
                            Nama <span className="text-rose-500">*</span>
                          </label>
                          <input
                            type="text"
                            required
                            value={formData.name}
                            onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                            placeholder="Nama pelanggan"
                            className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                          />
                        </div>
                      </div>

                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Alamat</label>
                        <textarea
                          rows={2}
                          value={formData.address}
                          onChange={(e) => setFormData({ ...formData, address: e.target.value })}
                          placeholder="Jl. Raya..."
                          className="w-full p-1.5 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500 resize-none"
                        />
                      </div>

                      <div className="grid grid-cols-2 gap-2">
                        <div>
                          <label className="block text-slate-600 font-medium mb-0.5">Kota</label>
                          <input
                            type="text"
                            value={formData.city}
                            onChange={(e) => setFormData({ ...formData, city: e.target.value })}
                            placeholder="Pontianak"
                            className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                          />
                        </div>
                        <div>
                          <label className="block text-slate-600 font-medium mb-0.5">Provinsi</label>
                          <input
                            type="text"
                            value={formData.province}
                            onChange={(e) => setFormData({ ...formData, province: e.target.value })}
                            placeholder="Kalimantan Barat"
                            className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                          />
                        </div>
                      </div>
                      <div className="grid grid-cols-2 gap-2">
                        <div>
                          <label className="block text-slate-600 font-medium mb-0.5">Negara</label>
                          <input
                            type="text"
                            value={formData.country}
                            onChange={(e) => setFormData({ ...formData, country: e.target.value })}
                            placeholder="Indonesia"
                            className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                          />
                        </div>
                        <div>
                          <label className="block text-slate-600 font-medium mb-0.5">Kode Pos</label>
                          <input
                            type="text"
                            value={formData.zip_code}
                            onChange={(e) => setFormData({ ...formData, zip_code: e.target.value })}
                            placeholder="78000"
                            className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                          />
                        </div>
                      </div>
                      <div className="grid grid-cols-2 gap-2">
                        <div>
                          <label className="block text-slate-600 font-medium mb-0.5">Telepon</label>
                          <input
                            type="text"
                            value={formData.phone}
                            onChange={(e) => setFormData({ ...formData, phone: e.target.value })}
                            placeholder="08xxxxxxxxxx"
                            className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                          />
                        </div>
                        <div>
                          <label className="block text-slate-600 font-medium mb-0.5">Fax</label>
                          <input
                            type="text"
                            value={formData.fax}
                            onChange={(e) => setFormData({ ...formData, fax: e.target.value })}
                            placeholder="Fax"
                            className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                          />
                        </div>
                      </div>
                      <div className="grid grid-cols-2 gap-2">
                        <div>
                          <label className="block text-slate-600 font-medium mb-0.5">Kontak</label>
                          <input
                            type="text"
                            value={formData.contact_person}
                            onChange={(e) => setFormData({ ...formData, contact_person: e.target.value })}
                            placeholder="Nama kontak"
                            className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                          />
                        </div>
                        <div>
                          <label className="block text-slate-600 font-medium mb-0.5">E-mail</label>
                          <input
                            type="email"
                            value={formData.email}
                            onChange={(e) => setFormData({ ...formData, email: e.target.value })}
                            placeholder="email@contoh.com"
                            className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                          />
                        </div>
                      </div>
                      <div className="grid grid-cols-2 gap-2">
                        <div>
                          <label className="block text-slate-600 font-medium mb-0.5">No. Rek.</label>
                          <input
                            type="text"
                            value={formData.account_number}
                            onChange={(e) => setFormData({ ...formData, account_number: e.target.value })}
                            placeholder="Nomor rekening"
                            className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500 font-mono"
                          />
                        </div>
                        <div>
                          <label className="block text-slate-600 font-medium mb-0.5">Keterangan</label>
                          <textarea
                            rows={2}
                            value={formData.notes}
                            onChange={(e) => setFormData({ ...formData, notes: e.target.value })}
                            placeholder="Catatan..."
                            className="w-full p-1.5 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500 resize-none"
                          />
                        </div>
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Rek.A/N</label>
                        <input
                          type="text"
                          value={formData.account_name}
                          onChange={(e) => setFormData({ ...formData, account_name: e.target.value })}
                          placeholder="Nama pemilik rekening"
                          className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Bank</label>
                        <input
                          type="text"
                          value={formData.bank_name}
                          onChange={(e) => setFormData({ ...formData, bank_name: e.target.value })}
                          placeholder="Nama bank"
                          className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>

                      {/* PBF Section - conditional */}
                      {formData.is_pharmacy_facility && (
                        <div className="mt-2 pt-3 border-t border-emerald-200 space-y-2">
                          <p className="text-[11px] font-bold text-emerald-700 uppercase tracking-wide">Data Sarana Farmasi</p>
                          <div className="grid grid-cols-2 gap-2">
                            <div>
                              <label className="block text-slate-600 font-medium mb-0.5">Jenis Fasilitas <span className="text-rose-500">*</span></label>
                              <select
                                value={formData.pharmacy_type}
                                onChange={(e) => setFormData({ ...formData, pharmacy_type: e.target.value })}
                                className="w-full h-7 px-2 rounded border border-slate-300 bg-white text-xs focus:outline-none focus:ring-1 focus:ring-emerald-500"
                              >
                                <option value="KLINIK">Klinik</option>
                                <option value="RUMAH_SAKIT">Rumah Sakit (RS)</option>
                                <option value="APOTEK">Apotek</option>
                                <option value="PBF">PBF</option>
                                <option value="TOKO_OBAT">Toko Obat Berizin</option>
                                <option value="PUSKESMAS">Puskesmas / Faskes Pemda</option>
                                <option value="PRAKTEK_MANDIRI">Dokter Praktek Mandiri</option>
                                <option value="LAINNYA">Lainnya</option>
                              </select>
                            </div>
                            <div>
                              <label className="block text-slate-600 font-medium mb-0.5">Status Pelanggan</label>
                              <select
                                value={formData.customer_status}
                                onChange={(e) => setFormData({ ...formData, customer_status: e.target.value })}
                                className="w-full h-7 px-2 rounded border border-slate-300 bg-white text-xs focus:outline-none focus:ring-1 focus:ring-emerald-500"
                              >
                                <option value="Terdaftar">Terdaftar</option>
                                <option value="Aktif">Aktif</option>
                                <option value="Menunggu Verifikasi">Menunggu Verifikasi</option>
                                <option value="Nonaktif">Nonaktif</option>
                                {/* Diatur lewat tombol verifikasi / tolak */}
                                {["Terverifikasi", "Ditolak"].includes(formData.customer_status) && (
                                  <option value={formData.customer_status}>{formData.customer_status}</option>
                                )}
                              </select>
                            </div>
                          </div>
                          <div className="grid grid-cols-2 gap-2">
                            <div>
                              <label className="block text-slate-600 font-medium mb-0.5">NIB <span className="text-rose-500">*</span></label>
                              <input
                                type="text"
                                value={formData.nib}
                                onChange={(e) => setFormData({ ...formData, nib: e.target.value })}
                                placeholder="Nomor Induk Berusaha"
                                className="w-full h-7 px-2 rounded border border-slate-300 font-mono focus:outline-none focus:ring-1 focus:ring-emerald-500"
                              />
                            </div>
                            <div>
                              <label className="block text-slate-600 font-medium mb-0.5">No. Izin Operasional</label>
                              <input
                                type="text"
                                value={formData.operational_license_number}
                                onChange={(e) => setFormData({ ...formData, operational_license_number: e.target.value, sia_number: e.target.value })}
                                placeholder="Nomor izin"
                                className="w-full h-7 px-2 rounded border border-slate-300 font-mono focus:outline-none focus:ring-1 focus:ring-emerald-500"
                              />
                            </div>
                          </div>
                          <div className="grid grid-cols-2 gap-2">
                            <div>
                              <label className="block text-slate-600 font-medium mb-0.5">Masa Berlaku Izin</label>
                              <input
                                type="date"
                                value={formData.sia_expiry_date}
                                onChange={(e) => setFormData({ ...formData, sia_expiry_date: e.target.value })}
                                className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-emerald-500"
                              />
                            </div>
                          </div>
                          <p className="text-[11px] font-bold text-emerald-700 uppercase tracking-wide">APJ (Apoteker Penanggung Jawab)</p>
                          <div className="grid grid-cols-2 gap-2">
                            <div>
                              <label className="block text-slate-600 font-medium mb-0.5">Nama Apoteker <span className="text-rose-500">*</span></label>
                              <input
                                type="text"
                                value={formData.apj_name}
                                onChange={(e) => setFormData({ ...formData, apj_name: e.target.value })}
                                placeholder="Nama lengkap"
                                className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-emerald-500"
                              />
                            </div>
                            <div>
                              <label className="block text-slate-600 font-medium mb-0.5">STRA</label>
                              <input
                                type="text"
                                value={formData.apj_stra_number}
                                onChange={(e) => setFormData({ ...formData, apj_stra_number: e.target.value })}
                                placeholder="No. STRA/STR"
                                className="w-full h-7 px-2 rounded border border-slate-300 font-mono focus:outline-none focus:ring-1 focus:ring-emerald-500"
                              />
                            </div>
                          </div>
                          <div className="grid grid-cols-2 gap-2">
                            <div>
                              <label className="block text-slate-600 font-medium mb-0.5">SIPA <span className="text-rose-500">*</span></label>
                              <input
                                type="text"
                                value={formData.apj_sipa_number}
                                onChange={(e) => setFormData({ ...formData, apj_sipa_number: e.target.value })}
                                placeholder="No. SIPA"
                                className="w-full h-7 px-2 rounded border border-slate-300 font-mono focus:outline-none focus:ring-1 focus:ring-emerald-500"
                              />
                            </div>
                            <div>
                              <label className="block text-slate-600 font-medium mb-0.5">Masa Berlaku SIPA</label>
                              <input
                                type="date"
                                value={formData.apj_sipa_expiry_date}
                                onChange={(e) => setFormData({ ...formData, apj_sipa_expiry_date: e.target.value })}
                                className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-emerald-500"
                              />
                            </div>
                          </div>
                          <div className="grid grid-cols-2 gap-2">
                            <div>
                              <label className="block text-slate-600 font-medium mb-0.5">Telepon APJ</label>
                              <input
                                type="text"
                                value={formData.apj_phone}
                                onChange={(e) => setFormData({ ...formData, apj_phone: e.target.value })}
                                placeholder="08xxxxxxxxxx"
                                className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-emerald-500"
                              />
                            </div>
                            <div>
                              <label className="block text-slate-600 font-medium mb-0.5">Email APJ</label>
                              <input
                                type="email"
                                value={formData.apj_email}
                                onChange={(e) => setFormData({ ...formData, apj_email: e.target.value })}
                                placeholder="email@apj.com"
                                className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-emerald-500"
                              />
                            </div>
                          </div>
                          <div className="bg-white rounded-lg border border-slate-200 p-2">
                            <PbfDocumentUpload
                              entityType="customer"
                              entityId={formData.id}
                              title="Upload Dokumen Legalitas Sarana & APJ"
                              subtitle="Unggah dokumen legalitas satu per satu atau jadi satu file bundle (PDF / JPG)"
                            />
                          </div>
                        </div>
                      )}
                    </div>

                    {/* Right column */}
                    <div className="w-64 shrink-0 space-y-2">
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Limit Jumlah Piutang</label>
                        <input
                          type="number"
                          min={0}
                          value={formData.credit_limit}
                          onChange={(e) => setFormData({ ...formData, credit_limit: Number(e.target.value) })}
                          className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Limit Hari Piutang</label>
                        <input
                          type="number"
                          min={0}
                          value={formData.credit_days_limit}
                          onChange={(e) => setFormData({ ...formData, credit_days_limit: Number(e.target.value) })}
                          className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                        <p className="text-[10px] text-slate-400 mt-0.5">0 = Tanpa Limit</p>
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Jatuh Tempo</label>
                        <input
                          type="number"
                          min={0}
                          value={formData.term_of_payment_days}
                          onChange={(e) => setFormData({ ...formData, term_of_payment_days: Number(e.target.value) })}
                          className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                        <p className="text-[10px] text-slate-400 mt-0.5">0 = Mengacu Pada Pengaturan</p>
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Max Jumlah Kredit</label>
                        <input
                          type="number"
                          min={0}
                          value={formData.max_credit}
                          onChange={(e) => setFormData({ ...formData, max_credit: Number(e.target.value) })}
                          className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Grup Pelanggan</label>
                        <div className="flex gap-1">
                          <button
                            type="button"
                            onClick={() => { setGroupPickerOpen(true); setTempGroupId(formData.customer_group_id); setGroupSearch(""); setGroupPage(1); setAddGroupOpen(false); }}
                            className="flex-1 h-7 px-2 text-left rounded border border-slate-300 bg-white hover:bg-slate-50 text-xs text-slate-700 truncate focus:outline-none focus:ring-1 focus:ring-sky-500"
                          >
                            {selectedGroupName || <span className="text-slate-400">Pilih grup...</span>}
                          </button>
                          {formData.customer_group_id && (
                            <button type="button" onClick={() => { setFormData(prev => ({ ...prev, customer_group_id: "" })); setSelectedGroupName(""); setTempGroupId(""); }} className="h-7 w-7 flex items-center justify-center rounded border border-slate-200 bg-slate-50 hover:bg-red-50 text-slate-400 hover:text-red-500"><X size={12} /></button>
                          )}
                          <button type="button" onClick={() => { setGroupPickerOpen(true); setTempGroupId(formData.customer_group_id); setGroupSearch(""); setGroupPage(1); setAddGroupOpen(true); setGroupForm({ code: "", name: "", discount_percent: 0, use_price_level: false, price_level: 1 }); }} className="h-7 w-7 flex items-center justify-center rounded border border-slate-300 bg-emerald-500 hover:bg-emerald-600 text-white"><Plus size={13} /></button>
                        </div>
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Tipe Potongan</label>
                        <select
                          value={formData.discount_type}
                          onChange={(e) => setFormData({ ...formData, discount_type: e.target.value })}
                          className="w-full h-7 px-2 rounded border border-slate-300 bg-white text-xs focus:outline-none focus:ring-1 focus:ring-sky-500"
                        >
                          <option value="Pot. Grup Per Item">Pot. Grup Per Item</option>
                          <option value="Pot. Per Transaksi">Pot. Per Transaksi</option>
                          <option value="Tanpa Potongan">Tanpa Potongan</option>
                        </select>
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Wilayah</label>
                        <select
                          value={formData.territory_id}
                          onChange={(e) => {
                            const territory_id = e.target.value;
                            // Sales mengikuti wilayah: bila hanya ada satu sales di wilayah itu, langsung dipilih
                            const inArea = salesRepList.filter((r: any) => r.territory_id === territory_id && (r.level || "SALES") === "SALES");
                            const current = salesRepList.find((r: any) => r.id === formData.sales_rep_id);
                            const keep = current && (!territory_id || current.territory_id === territory_id);
                            setFormData({ ...formData, territory_id, sales_rep_id: keep ? formData.sales_rep_id : inArea.length === 1 ? inArea[0].id : "" });
                          }}
                          className="w-full h-7 px-2 rounded border border-slate-300 bg-white focus:outline-none focus:ring-1 focus:ring-sky-500"
                        >
                          <option value="">-- Pilih wilayah --</option>
                          {territoryList.map((t: any) => (
                            <option key={t.id} value={t.id}>{t.name}</option>
                          ))}
                        </select>
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Sub Wilayah</label>
                        <input
                          type="text"
                          value={formData.sub_territory_id}
                          onChange={(e) => setFormData({ ...formData, sub_territory_id: e.target.value })}
                          placeholder="Sub wilayah..."
                          className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Sales</label>
                        <select
                          value={formData.sales_rep_id}
                          onChange={(e) => setFormData({ ...formData, sales_rep_id: e.target.value })}
                          className="w-full h-7 px-2 rounded border border-slate-300 bg-white focus:outline-none focus:ring-1 focus:ring-sky-500"
                        >
                          <option value="">-- Belum ada sales --</option>
                          {salesRepList
                            .filter((r: any) => !formData.territory_id || !r.territory_id || r.territory_id === formData.territory_id || r.id === formData.sales_rep_id)
                            .map((r: any) => (
                              <option key={r.id} value={r.id}>
                                {r.name}{r.level && r.level !== "SALES" ? ` (${r.level === "SPV" ? "SPV" : "Manager"})` : ""}{r.territory?.name ? ` • ${r.territory.name}` : ""}
                              </option>
                            ))}
                        </select>
                        <p className="text-[10px] text-slate-500 mt-0.5">Penanggung jawab pelanggan; insentif penjualan tanpa nama sales masuk ke sales ini.</p>
                      </div>
                      <div className="pt-2 border-t border-slate-200">
                        <label className="flex items-center gap-2 cursor-pointer">
                          <input
                            type="checkbox"
                            checked={formData.is_pharmacy_facility}
                            onChange={(e) => setFormData({ ...formData, is_pharmacy_facility: e.target.checked })}
                            className="w-4 h-4 text-emerald-600 rounded focus:ring-emerald-500"
                          />
                          <span className="font-medium text-slate-700">Sarana Farmasi (CDOB)</span>
                        </label>
                      </div>
                    </div>
                  </div>
                ) : (
                  /* TAB DATA PENDUKUNG PAJAK */
                  <div className="flex gap-4">
                    {/* Left column */}
                    <div className="flex-1 min-w-0 space-y-2">
                      <div>
                        <label className="block text-slate-600 font-medium mb-1">Opsi Dokumen</label>
                        <div className="flex flex-wrap gap-3">
                          {[
                            { value: "TIN_NPWP", label: "TIN/NPWP" },
                            { value: "NIK", label: "NIK" },
                            { value: "PASPOR", label: "Paspor" },
                            { value: "LAINNYA", label: "Dokumen Lainnya" },
                          ].map((opt) => (
                            <label key={opt.value} className="flex items-center gap-1.5 cursor-pointer">
                              <input
                                type="radio"
                                name="tax_doc_type"
                                value={opt.value}
                                checked={formData.tax_doc_type === opt.value}
                                onChange={(e) => setFormData({ ...formData, tax_doc_type: e.target.value })}
                                className="w-3.5 h-3.5 text-sky-600"
                              />
                              <span className="font-medium">{opt.label}</span>
                            </label>
                          ))}
                        </div>
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">NPWP</label>
                        <input
                          type="text"
                          value={formData.npwp}
                          onChange={(e) => setFormData({ ...formData, npwp: e.target.value })}
                          placeholder="Nomor NPWP"
                          className="w-full h-7 px-2 rounded border border-slate-300 font-mono focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">NIK</label>
                        <input
                          type="text"
                          value={formData.nik}
                          onChange={(e) => setFormData({ ...formData, nik: e.target.value })}
                          placeholder="Nomor Induk Kependudukan"
                          className="w-full h-7 px-2 rounded border border-slate-300 font-mono focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">NITKU</label>
                        <input
                          type="text"
                          value={formData.nitku}
                          onChange={(e) => setFormData({ ...formData, nitku: e.target.value })}
                          placeholder="NITKU"
                          className="w-full h-7 px-2 rounded border border-slate-300 font-mono focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Paspor</label>
                        <input
                          type="text"
                          value={formData.passport_no}
                          onChange={(e) => setFormData({ ...formData, passport_no: e.target.value })}
                          placeholder="Nomor paspor"
                          className="w-full h-7 px-2 rounded border border-slate-300 font-mono focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">ID Dokumen Lainnya</label>
                        <input
                          type="text"
                          value={formData.other_doc_id}
                          onChange={(e) => setFormData({ ...formData, other_doc_id: e.target.value })}
                          placeholder="ID dokumen lainnya"
                          className="w-full h-7 px-2 rounded border border-slate-300 font-mono focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Nama NPWP</label>
                        <input
                          type="text"
                          value={formData.tax_name}
                          onChange={(e) => setFormData({ ...formData, tax_name: e.target.value })}
                          placeholder="Nama sesuai NPWP"
                          className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">E-mail</label>
                        <input
                          type="email"
                          value={formData.tax_email}
                          onChange={(e) => setFormData({ ...formData, tax_email: e.target.value })}
                          placeholder="email@contoh.com"
                          className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Alamat NPWP</label>
                        <input
                          type="text"
                          value={formData.tax_address}
                          onChange={(e) => setFormData({ ...formData, tax_address: e.target.value })}
                          placeholder="Alamat sesuai NPWP"
                          className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Country</label>
                        <input
                          type="text"
                          value={formData.tax_country}
                          onChange={(e) => setFormData({ ...formData, tax_country: e.target.value })}
                          placeholder="IDN"
                          className="w-full h-7 px-2 rounded border border-slate-300 font-mono focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                        <p className="text-[10px] text-amber-600 mt-0.5">Pastikan Kode yang dimasukan sesuai dengan referensi dari DJP. (Default IDN)</p>
                      </div>
                    </div>
                    {/* Right column */}
                    <div className="w-64 shrink-0 space-y-2">
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Menggunakan Pajak</label>
                        <select
                          value={formData.use_tax}
                          onChange={(e) => setFormData({ ...formData, use_tax: e.target.value })}
                          className="w-full h-7 px-2 rounded border border-slate-300 bg-white text-xs focus:outline-none focus:ring-1 focus:ring-sky-500"
                        >
                          <option value="Default">Default</option>
                          <option value="Ya">Ya</option>
                          <option value="Tidak">Tidak</option>
                        </select>
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Nilai Pajak diset Dari</label>
                        <select
                          value={formData.tax_value_from}
                          onChange={(e) => setFormData({ ...formData, tax_value_from: e.target.value })}
                          className="w-full h-7 px-2 rounded border border-slate-300 bg-white text-xs focus:outline-none focus:ring-1 focus:ring-sky-500"
                        >
                          <option value="Default">Default</option>
                          <option value="Item">Item</option>
                          <option value="Pelanggan">Pelanggan</option>
                        </select>
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Jenis Pajak</label>
                        <select
                          value={formData.tax_type}
                          onChange={(e) => setFormData({ ...formData, tax_type: e.target.value })}
                          className="w-full h-7 px-2 rounded border border-slate-300 bg-white text-xs focus:outline-none focus:ring-1 focus:ring-sky-500"
                        >
                          <option value="">— Pilih Jenis Pajak —</option>
                          <option value="PPN">PPN</option>
                          <option value="PPh">PPh</option>
                          <option value="PPN+PPh">PPN + PPh</option>
                        </select>
                      </div>
                      <div>
                        <label className="block text-slate-600 font-medium mb-0.5">Nilai Pajak</label>
                        <input
                          type="number"
                          min={0}
                          step={0.01}
                          value={formData.tax_value}
                          onChange={(e) => setFormData({ ...formData, tax_value: Number(e.target.value) })}
                          className="w-full h-7 px-2 rounded border border-slate-300 focus:outline-none focus:ring-1 focus:ring-sky-500"
                        />
                      </div>
                    </div>
                  </div>
                )}
              </div>
              {/* Form Actions Footer */}
              <div className="flex justify-end gap-2 pt-3 px-4 border-t border-slate-200 shrink-0">
                <button
                  type="button"
                  onClick={() => setModalOpen(false)}
                  className="px-4 py-1.5 border border-slate-300 rounded text-slate-700 hover:bg-slate-50 transition text-xs"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={saveMutation.isPending || unchanged}
                  className="px-5 py-1.5 bg-emerald-600 hover:bg-emerald-700 text-white font-medium rounded shadow-sm transition disabled:opacity-50 text-xs disabled:cursor-not-allowed"
                >
                  {saveMutation.isPending ? "Menyimpan..." : "Simpan Data"}
                </button>
              </div>
            </form>

          </div>
        </div>
      )}

      {/* History Transaksi Modal */}
      {historyModalOpen && (
        <div className="fixed inset-0 z-50 bg-black/40 backdrop-blur-xs flex items-center justify-center p-4">
          <div className="bg-white rounded-xl shadow-2xl max-w-3xl w-full border border-slate-200 overflow-hidden animate-in fade-in zoom-in-95 duration-150">
            <div className="flex items-center justify-between px-5 py-3.5 bg-slate-50 border-b border-slate-200">
              <div className="flex items-center gap-2">
                <History className="w-5 h-5 text-sky-600" />
                <h2 className="text-sm font-bold text-slate-800">
                  History Transaksi: {selectedCustomer?.name} ({selectedCustomer?.code})
                </h2>
              </div>
              <button
                onClick={() => setHistoryModalOpen(false)}
                className="text-slate-400 hover:text-slate-600 rounded p-1 hover:bg-slate-200/60 transition"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <div className="p-5 space-y-4 max-h-[70vh] overflow-y-auto">
              <div className="grid grid-cols-3 gap-3 bg-slate-50 p-3 rounded-lg border border-slate-200 text-xs">
                <div>
                  <span className="text-slate-500 block">Total Transaksi:</span>
                  <span className="font-bold text-slate-900 text-sm">
                    {selectedCustomer?.total_orders !== undefined ? Number(selectedCustomer.total_orders).toLocaleString("id-ID") : "0"} Kali
                  </span>
                </div>
                <div>
                  <span className="text-slate-500 block">Total Belanja:</span>
                  <span className="font-bold text-emerald-600 text-sm font-mono">
                    Rp {formatNumber(selectedCustomer?.total_spent)}
                  </span>
                </div>
                <div>
                  <span className="text-slate-500 block">Kunjungan Terakhir:</span>
                  <span className="font-bold text-slate-800 text-sm font-mono">
                    {selectedCustomer?.last_visit || "-"}
                  </span>
                </div>
              </div>

              <div className="border border-slate-200 rounded-lg overflow-hidden">
                <table className="w-full text-left text-xs border-collapse">
                  <thead className="bg-slate-100 text-slate-700 font-semibold text-[11px] border-b border-slate-200">
                    <tr>
                      <th className="py-2 px-3 border-r border-slate-200">No. Transaksi</th>
                      <th className="py-2 px-3 border-r border-slate-200">Tanggal</th>
                      <th className="py-2 px-3 border-r border-slate-200 text-right">Total Transaksi</th>
                      <th className="py-2 px-3 border-r border-slate-200 text-right">Status</th>
                      <th className="py-2 px-3">Kasir / User</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {isHistoryLoading ? (
                      <tr>
                        <td colSpan={5} className="py-6 text-center text-slate-400">
                          Memuat history transaksi...
                        </td>
                      </tr>
                    ) : salesHistory.length === 0 ? (
                      <tr>
                        <td colSpan={5} className="py-6 text-center text-slate-400">
                          Belum ada catatan faktur penjualan terperinci untuk pelanggan ini.
                        </td>
                      </tr>
                    ) : (
                      salesHistory.map((sh: any) => (
                        <tr key={sh.id} className="hover:bg-slate-50">
                          <td className="py-2 px-3 border-r border-slate-100 font-mono font-semibold text-slate-900">
                            {sh.invoice_no}
                          </td>
                          <td className="py-2 px-3 border-r border-slate-100 text-slate-600">
                            {sh.date?.substring(0, 10)}
                          </td>
                          <td className="py-2 px-3 border-r border-slate-100 text-right font-mono font-semibold text-emerald-600">
                            Rp {formatNumber(sh.total_amount)}
                          </td>
                          <td className="py-2 px-3 border-r border-slate-100 text-right">
                            <span className="px-2 py-0.5 rounded text-[10px] font-semibold bg-emerald-50 text-emerald-700 border border-emerald-200">
                              {sh.payment_status || "LUNAS"}
                            </span>
                          </td>
                          <td className="py-2 px-3 text-slate-600">
                            {sh.user?.name || "Kasir"}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
            </div>

            <div className="flex justify-end p-4 border-t border-slate-200 bg-slate-50">
              <button
                onClick={() => setHistoryModalOpen(false)}
                className="px-4 py-2 bg-slate-800 hover:bg-slate-900 text-white font-medium rounded-lg text-xs transition"
              >
                Tutup
              </button>
            </div>
          </div>
        </div>
      )}

      {/* PBF SARANA FARMASI LEGAL DOCUMENTS MODAL (Dual Mode Upload) */}
      {isDocModalOpen && (
        <div className="fixed inset-0 z-50 bg-black/40 backdrop-blur-2xs flex items-center justify-center p-3">
          <div className="bg-white rounded-xl shadow-2xl border border-slate-300 w-full max-w-4xl max-h-[90vh] overflow-y-auto flex flex-col animate-in fade-in zoom-in-95 duration-150">
            <div className="px-4 py-2.5 bg-slate-100 border-b border-slate-200 flex justify-between items-center">
              <span className="font-bold text-slate-800 text-sm flex items-center gap-1.5">
                <span>📎</span>
                <span>Berkas Izin Sarana & SIPA APJ Pelanggan (CDOB BPOM)</span>
              </span>
              <button
                type="button"
                onClick={() => {
                  setIsDocModalOpen(false);
                  queryClient.invalidateQueries({ queryKey: ["customers"] });
                }}
                className="p-1 text-slate-400 hover:text-slate-600 rounded"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="p-4">
              <PbfDocumentUpload
                entityType="customer"
                entityId={docModalTargetId || selectedId || ""}
                title="Dokumen Izin Operasional & SIPA Pemesan"
                subtitle="Unggah Izin Sarana (SIA / Izin RS / Izin Klinik) dan SIPA / SIPTTK Apoteker Penanggung Jawab Pemesan"
              />
            </div>
            <div className="px-4 py-2.5 bg-slate-50 border-t border-slate-200 flex justify-end">
              <button
                type="button"
                onClick={() => {
                  setIsDocModalOpen(false);
                  queryClient.invalidateQueries({ queryKey: ["customers"] });
                }}
                className="h-7 px-4 bg-[#00c875] hover:bg-[#00b066] text-white font-semibold rounded text-xs shadow-2xs transition"
              >
                Tutup & Sinkronkan
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
