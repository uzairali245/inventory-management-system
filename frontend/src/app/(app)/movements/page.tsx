import type { Metadata } from "next";
import { Suspense } from "react";

import { TableSkeleton } from "@/components/common/states";

import { MovementsList } from "./movements-list";

export const metadata: Metadata = { title: "Movements" };

export default function MovementsPage() {
  return (
    <Suspense fallback={<TableSkeleton />}>
      <MovementsList />
    </Suspense>
  );
}
