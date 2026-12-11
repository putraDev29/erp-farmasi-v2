// Bersama untuk master Sales & halaman insentif multi level.
export const SALES_LEVELS: Record<string, { label: string; cls: string }> = {
  MANAGER: { label: "Manager", cls: "bg-violet-100 text-violet-700 border-violet-200" },
  SPV: { label: "SPV", cls: "bg-amber-100 text-amber-700 border-amber-200" },
  SALES: { label: "Sales", cls: "bg-sky-100 text-sky-700 border-sky-200" },
};
export const LEVEL_RANK: Record<string, number> = { SALES: 1, SPV: 2, MANAGER: 3 };
export const levelOf = (l?: string) => SALES_LEVELS[l || "SALES"] || SALES_LEVELS.SALES;
export const rupiah = (n: number) => "Rp " + Math.round(Number(n) || 0).toLocaleString("id-ID");

export const thisPeriod = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
};
export const periodLabel = (p: string) => {
  const [y, m] = (p || "").split("-").map(Number);
  if (!y || !m) return p;
  return new Date(y, m - 1, 1).toLocaleDateString("id-ID", { month: "long", year: "numeric" });
};
