import type { Metadata } from "next";
import { Suspense } from "react";

import { TableSkeleton } from "@/components/common/states";

import { ProductsList } from "./products-list";

export const metadata: Metadata = { title: "Products" };

export default function ProductsPage() {
  return (
    <Suspense fallback={<TableSkeleton />}>
      <ProductsList />
    </Suspense>
  );
}
