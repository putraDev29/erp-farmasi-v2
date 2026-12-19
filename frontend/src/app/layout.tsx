import "./globals.css";
import React from "react";
import { Providers } from "@/components/layout/Providers";

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="id" suppressHydrationWarning>
      <head>
        <title>PT Berkat Jaya</title>
        <meta name="description" content="Sistem Terpadu ERP, POS, Inventori & Akuntansi Farmasi" />
      </head>
      <body suppressHydrationWarning>
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
