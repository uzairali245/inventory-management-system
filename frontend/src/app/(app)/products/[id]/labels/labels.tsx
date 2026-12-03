"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, Printer } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { PageHeader } from "@/components/common/page-header";
import { ErrorState, TableSkeleton } from "@/components/common/states";
import { Barcode } from "@/components/products/barcode";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { api, unwrap } from "@/lib/api/client";
import { formatMoney } from "@/lib/format";

export function Labels({ id }: { id: string }) {
  const [copies, setCopies] = useState<Record<string, number>>({});
  const product = useQuery({
    queryKey: ["product", id],
    queryFn: () => unwrap(api.GET("/products/{id}", { params: { path: { id } } })),
  });

  if (product.isPending) return <TableSkeleton />;
  if (product.isError) return <ErrorState error={product.error} />;
  const p = product.data.data;
  const labels = p.variants.flatMap((v) => Array.from({ length: copies[v.id] ?? 1 }, (_, i) => ({ v, key: `${v.id}-${i}` })));

  return (
    <>
      <div className="print:hidden">
        <Link href={`/products/${id}`} className="mb-3 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
          <ArrowLeft className="size-4" /> {p.name}
        </Link>
        <PageHeader
          title="Barcode labels"
          description="Set how many labels you need per colour, then print. Labels scan at the till and on the Scan page."
          actions={
            <Button onClick={() => window.print()} disabled={labels.length === 0}>
              <Printer className="size-4" /> Print {labels.length} label{labels.length === 1 ? "" : "s"}
            </Button>
          }
        />
        <div className="mb-6 flex flex-wrap gap-4">
          {p.variants.map((v) => (
            <label key={v.id} className="flex items-center gap-2 text-sm">
              <span className="w-28 truncate">{v.colour_name}</span>
              <Input
                type="number"
                min={0}
                max={100}
                className="w-20"
                value={copies[v.id] ?? 1}
                onChange={(e) => setCopies((c) => ({ ...c, [v.id]: Math.max(0, Math.min(100, Number(e.target.value) || 0)) }))}
              />
            </label>
          ))}
        </div>
      </div>

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 print:grid-cols-3 print:gap-2">
        {labels.map(({ v, key }) => (
          <div key={key} className="flex break-inside-avoid flex-col items-center gap-1 rounded-md border bg-white p-3 text-center text-black">
            <p className="w-full truncate text-xs font-semibold">{p.name}</p>
            <p className="text-xs">
              {v.colour_name} · {formatMoney(v.unit_price)}
            </p>
            <Barcode value={v.barcode} />
          </div>
        ))}
      </div>
    </>
  );
}
