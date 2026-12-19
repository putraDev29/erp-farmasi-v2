"use client";

import { ImportForm } from "@/components/import/ImportForm";

export default function ImportPayablesPage() {
  return <ImportForm base="/accounting/initial-balances/import/payables" canUpdate={false} />;
}
