"use client";

import { useParams } from "next/navigation";
import { ReturnDetailView } from "@/components/common/ReturnDetailView";

export default function PurchaseReturnDetailPage() {
  const params = useParams<{ id: string }>();
  return (
    <div className="flex flex-col h-full min-h-0">
      <ReturnDetailView mode="purchase" id={String(params?.id || "")} />
    </div>
  );
}
