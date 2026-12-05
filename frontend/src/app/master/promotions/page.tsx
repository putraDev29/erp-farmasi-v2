import { redirect } from "next/navigation";

// Halaman lama berisi data promo contoh (dummy). Promo yang sebenarnya dikelola di
// Master > Periode Promosi, jadi alamat ini diarahkan ke sana.
export default function PromotionsPage() {
  redirect("/master/promotions/periodic");
}
