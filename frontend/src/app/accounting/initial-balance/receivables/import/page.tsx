"use client";

import { ImportForm } from "@/components/import/ImportForm";

export default function ImportReceivablesPage() {
  return <ImportForm base="/accounting/initial-balances/import/receivables" canUpdate={false} />;
}
