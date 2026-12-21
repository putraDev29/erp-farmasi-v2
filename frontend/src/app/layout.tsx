import "./globals.css";
import React from "react";
import type { Metadata } from "next";
import { Providers } from "@/components/layout/Providers";

export const metadata: Metadata = {
  title: "PT Berkat Jaya",
  description: "Sistem Terpadu ERP, POS, Inventori & Akuntansi Farmasi",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="id" suppressHydrationWarning>
      <body suppressHydrationWarning>
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
