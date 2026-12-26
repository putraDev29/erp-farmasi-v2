import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";

export interface RackLocation { id: string; code: string; name: string; kind: "ABJAD" | "KHUSUS"; is_active: boolean; notes: string; used: number }
export interface RackSuggestion { code: string; reason: string; exists: boolean; active: boolean }

export const DOSAGE_FORMS: { value: string; label: string }[] = [
  { value: "TABLET_KAPSUL", label: "Tablet / Kapsul" },
  { value: "SIRUP", label: "Sirup / Suspensi" },
  { value: "INJEKSI", label: "Injeksi / Infus" },
  { value: "SALEP", label: "Salep / Krim / Gel" },
  { value: "TETES", label: "Tetes (mata / telinga)" },
  { value: "LAINNYA", label: "Lainnya" },
];

/** Daftar rak dari Daftar Rak. Kosong berarti perusahaan belum memakai master (rak masih teks bebas). */
export function useRackLocations(activeOnly = true) {
  const { data = [] } = useQuery({
    queryKey: ["rack-locations", activeOnly],
    queryFn: async () => (await api.get("/rack-locations", { params: activeOnly ? { active: 1 } : {} })).data?.data as RackLocation[],
    staleTime: 60000,
  });
  return data;
}

/** Rak yang seharusnya untuk obat: golongan hukum, lalu bentuk sediaan, lalu huruf pertama nama. */
export function useRackSuggestion(name: string, drugClassification: string, dosageForm: string) {
  const trimmed = name.trim();
  const [debouncedName, setDebouncedName] = useState(trimmed);

  useEffect(() => {
    const timer = setTimeout(() => setDebouncedName(trimmed), 350);
    return () => clearTimeout(timer);
  }, [trimmed]);

  const { data } = useQuery({
    queryKey: ["rack-suggest", debouncedName, drugClassification, dosageForm],
    enabled: debouncedName.length >= 2,
    queryFn: async () => (await api.get("/rack-locations/suggest", { params: { name: debouncedName, drug_classification: drugClassification, dosage_form: dosageForm } })).data?.data as RackSuggestion,
    staleTime: 30000,
  });
  return data;
}
