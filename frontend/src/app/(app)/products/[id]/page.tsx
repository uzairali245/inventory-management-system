import type { Metadata } from "next";

import { ProductDetail } from "./product-detail";

export const metadata: Metadata = { title: "Product" };

// Next.js 16: params is a Promise.
export default async function ProductPage({ params }: PageProps<"/products/[id]">) {
  const { id } = await params;
  return <ProductDetail id={id} />;
}
