import { redirect } from "next/navigation";

// Halaman lama. Aset tetap sekarang dikelola di Daftar Aset.
export default function OldFixedAssetsPage() {
  redirect("/accounting/assets");
}
