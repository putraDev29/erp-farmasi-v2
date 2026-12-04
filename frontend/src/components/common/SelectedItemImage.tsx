"use client";

import React from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";

interface SelectedItemImageProps {
  productId?: string;
  imageUrl?: string;
  alt?: string;
}

export function SelectedItemImage({ productId, imageUrl, alt }: SelectedItemImageProps) {
  const { data: fetchedUrl } = useQuery({
    queryKey: ["product-thumb", productId],
    queryFn: async () => {
      const res = await api.get(`/products/${productId}`);
      return res.data?.data?.images?.[0]?.image_url || "";
    },
    enabled: Boolean(productId) && !imageUrl,
    staleTime: 60_000,
  });

  const rawUrl = imageUrl || fetchedUrl || "";
  if (!rawUrl) return null;

  const resolvedUrl =
    rawUrl.startsWith("http://") || rawUrl.startsWith("https://") || rawUrl.startsWith("data:")
      ? rawUrl
      : `${(process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080/api/v1").replace(/\/api\/v1\/?$/, "")}${
          rawUrl.startsWith("/") ? "" : "/"
        }${rawUrl}`;

  return (
    <div className="mb-1.5 rounded border border-slate-200 bg-slate-50 p-1 flex items-center justify-center">
      <img
        src={resolvedUrl}
        alt={alt || "Gambar Obat"}
        className="w-full h-24 object-contain rounded"
      />
    </div>
  );
}
