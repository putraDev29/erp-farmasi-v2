"use client";

import { useParams } from "next/navigation";
import { ImportForm } from "@/components/import/ImportForm";

export default function ImportPage() {
  const slug = String(useParams()?.slug || "").toLowerCase();
  const refs = slug.startsWith("item-") ? "jenis, merek, dan satuan" : slug === "customer" ? "grup dan wilayah" : slug === "sales" ? "wilayah" : "";
  // key: ganti jenis impor = mulai dari awal
  return <ImportForm key={slug} base={`/settings/import/${encodeURIComponent(slug)}`} refsLabel={refs} />;
}
