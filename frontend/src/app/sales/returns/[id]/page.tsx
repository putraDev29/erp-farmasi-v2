"use client";

import { useParams } from "next/navigation";
import { ReturnDetailView } from "@/components/common/ReturnDetailView";

export default function SalesReturnDetailPage() {
  const params = useParams<{ id: string }>();
  return (
    <div className="flex flex-col h-full min-h-0">
      <ReturnDetailView mode="sales" id={String(params?.id || "")} />
    </div>
  );
}
