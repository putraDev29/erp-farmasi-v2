// Pilihan akun dan bulan untuk halaman aset tetap. Aturannya sama dengan pemeriksaan di backend (asset_handler.go).

export interface AssetAccount {
  id: string;
  code: string;
  name: string;
  type: string;
  subtype: string;
  normal_balance: string;
  is_header: boolean;
  is_active: boolean;
}

const NOT_FIXED = ["CASH_BANK", "INVENTORY", "RECEIVABLE", "TAX", "DEPOSIT"];

export function splitAssetAccounts(list: AssetAccount[]) {
  const use = list.filter((a) => !a.is_header && a.is_active !== false);
  const fixedFirst = (a: AssetAccount, b: AssetAccount) => Number(b.subtype === "FIXED_ASSET") - Number(a.subtype === "FIXED_ASSET") || a.code.localeCompare(b.code);
  return {
    assetAccounts: use.filter((a) => a.type === "ASSET" && a.normal_balance !== "CREDIT" && !NOT_FIXED.includes(a.subtype)).sort(fixedFirst),
    accumAccounts: use.filter((a) => a.type === "ASSET" && a.normal_balance === "CREDIT"),
    expenseAccounts: use.filter((a) => a.type === "EXPENSE"),
    creditAccounts: use.filter((a) => a.subtype === "CASH_BANK" || a.type === "LIABILITY" || a.type === "EQUITY"),
  };
}

/** Tanggal lokal hari ini, YYYY-MM-DD */
export const todayStr = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
};

/** 2026-12 → Desember 2026 */
export const periodLabel = (p: string) => (/^\d{4}-\d{2}$/.test(p) ? new Date(`${p}-01T00:00:00`).toLocaleDateString("id-ID", { month: "long", year: "numeric" }) : "-");

/** Bulan ke-n setelah p (YYYY-MM) */
export const addMonths = (p: string, n: number) => {
  const [y, m] = p.split("-").map(Number);
  const t = y * 12 + (m - 1) + n;
  return `${Math.floor(t / 12)}-${String((t % 12) + 1).padStart(2, "0")}`;
};
