"use client";

import "./globals.css";
import React, { useEffect, useState } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ApprovalDialog } from "@/components/common/ApprovalDialog";
import { BusyOverlay } from "@/components/common/BusyOverlay";
import { AppLayout } from "@/components/layout/AppLayout";

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const [mounted, setMounted] = useState(false);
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

  useEffect(() => {
    setMounted(true);
  }, []);

  return (
    <html lang="id" suppressHydrationWarning>
      <head>
        <title>PT Berkat Jaya</title>
        <meta name="description" content="Sistem Terpadu ERP, POS, Inventori & Akuntansi Farmasi" />
      </head>
      <body suppressHydrationWarning>
        {mounted ? (
          <QueryClientProvider client={queryClient}>
            <AppLayout>{children}</AppLayout>
            <ApprovalDialog />
            <BusyOverlay />
          </QueryClientProvider>
        ) : null}
      </body>
    </html>
  );
}
