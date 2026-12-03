import type { Metadata } from "next";

import { Labels } from "./labels";

export const metadata: Metadata = { title: "Labels" };

export default async function LabelsPage({ params }: PageProps<"/products/[id]/labels">) {
  const { id } = await params;
  return <Labels id={id} />;
}
