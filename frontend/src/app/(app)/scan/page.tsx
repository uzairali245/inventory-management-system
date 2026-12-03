import type { Metadata } from "next";

import { Scanner } from "./scanner";

export const metadata: Metadata = { title: "Scan" };

export default function ScanPage() {
  return <Scanner />;
}
