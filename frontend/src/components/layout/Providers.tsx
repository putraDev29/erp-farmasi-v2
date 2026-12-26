"use client";

import React, { useState } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ApprovalDialog } from "@/components/common/ApprovalDialog";
import { BusyOverlay } from "@/components/common/BusyOverlay";
import { SaveFlash } from "@/components/common/SaveFlash";
import { AppLayout } from "@/components/layout/AppLayout";

export function Providers({ children }: { children: React.ReactNode }) {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            refetchOnWindowFocus: false,
            retry: 1,
            staleTime: 5000,
          },
        },
      })
  );

  return (
    <QueryClientProvider client={queryClient}>
      <AppLayout>{children}</AppLayout>
      <ApprovalDialog />
      <BusyOverlay />
      <SaveFlash />
    </QueryClientProvider>
  );
}
