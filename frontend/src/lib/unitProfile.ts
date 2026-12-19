import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { useAuthStore } from "@/lib/auth-store";

// Data resmi PBF yang belum punya kolom di Pengaturan Perusahaan
const BJP = { license: "Izin PBF: 81201151705760001" };

/**
 * Identitas unit usaha aktif untuk kop dan tanda tangan dokumen.
 * Apotek: data cabang didahulukan (tiap cabang punya SIA & apoteker sendiri). PBF: data perusahaan.
 */
export function useUnitProfile(branchId?: string | null) {
  const user = useAuthStore((s) => s.user) as any;
  const { data: companies } = useQuery<any[]>({
    queryKey: ["companies"],
    queryFn: async () => (await api.get("/companies")).data?.data || [],
  });
  const company = companies?.find((c) => c.id === user?.company_id) || companies?.[0];
  const branches: any[] = company?.branches || [];
  const isApotek = company?.business_type === "APOTEK";
  const branch = branches.find((b) => b.id === (branchId || user?.branch_id)) || branches.find((b) => b.is_head_office);
  const own = isApotek ? branch : undefined;
  const isBJP = /BERKAT JAYA PHARMA/i.test(company?.name || "");
  const phone = own?.phone || company?.phone || "";
  const ownApj = !!own?.pharmacist_name;

  return {
    company,
    isBJP,
    name: (company?.name as string) || "",
    address: (own?.address || company?.address || "") as string,
    phone: phone as string,
    npwp: (company?.tax_number || "") as string,
    email: (company?.email || "") as string,
    // "SIA: ..." untuk apotek, "Izin PBF: ..." untuk PBF
    license: branch?.license_no ? `${isApotek ? "SIA" : "Izin PBF"}: ${branch.license_no}` : isBJP ? BJP.license : "",
    city: isBJP ? "Pontianak" : "",
    logoUrl: (company?.logo_url || "") as string,
    stampUrl: company?.stamp_url as string | undefined,
    signatureUrl: company?.signature_url as string | undefined,
    apjName: ((ownApj ? own.pharmacist_name : company?.apj_name) || "") as string,
    apjSipa: ((ownApj ? own.pharmacist_sipa : company?.apj_sipa) || "") as string,
    apjPhone: ((ownApj ? "" : company?.apj_phone) || "") as string,
  };
}
