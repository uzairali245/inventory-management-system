"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { X } from "lucide-react";
import Link from "next/link";

import { PageHeader } from "@/components/common/page-header";
import { Pagination } from "@/components/common/pagination";
import { EmptyState, ErrorState, TableSkeleton } from "@/components/common/states";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { NativeSelect } from "@/components/ui/native-select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useQueryParams } from "@/hooks/use-query-params";
import { api, unwrap } from "@/lib/api/client";
import { MOVEMENT_TYPES, type MovementType } from "@/lib/catalog";
import { formatDateTime, formatMoney, titleCase } from "@/lib/format";
import { cn } from "@/lib/utils";

const TYPE_STYLE: Record<MovementType, "default" | "secondary" | "destructive" | "outline"> = {
  sale: "default",
  restock: "secondary",
  return: "outline",
  adjustment: "outline",
  damaged: "destructive",
};

export function MovementsList() {
  const { get, set } = useQueryParams();
  const variantId = get("variant_id") || undefined;

  const query = {
    variant_id: variantId,
    type: (get("type") || undefined) as MovementType | undefined,
    from: get("from") || undefined,
    to: get("to") || undefined,
    page: Number(get("page")) || 1,
    limit: 25,
  };

  const movements = useQuery({
    queryKey: ["movements", query],
    queryFn: () => unwrap(api.GET("/movements", { params: { query } })),
    placeholderData: keepPreviousData,
  });

  const variant = useQuery({
    queryKey: ["variant", variantId],
    queryFn: () => unwrap(api.GET("/variants/{id}", { params: { path: { id: variantId! } } })),
    enabled: !!variantId,
  });

  return (
    <>
      <PageHeader title="Stock movements" description="Every restock, sale, return, adjustment and write-off. The history can't be edited." />

      {variantId && variant.data && (
        <div className="mb-4 flex items-center gap-2 text-sm">
          <span>
            Showing{" "}
            <Link href={`/products/${variant.data.data.product_id}`} className="font-medium hover:underline">
              {variant.data.data.product_name} · {variant.data.data.colour_name}
            </Link>
          </span>
          <Button variant="ghost" size="sm" onClick={() => set({ variant_id: "" })}>
            <X className="size-4" /> Show all
          </Button>
        </div>
      )}

      <div className="mb-4 flex flex-wrap items-end gap-3">
        <div className="space-y-1">
          <Label htmlFor="type">Type</Label>
          <NativeSelect id="type" className="w-40" value={get("type")} onChange={(e) => set({ type: e.target.value })}>
            <option value="">All types</option>
            {MOVEMENT_TYPES.map((t) => (
              <option key={t} value={t}>
                {titleCase(t)}
              </option>
            ))}
          </NativeSelect>
        </div>
        <div className="space-y-1">
          <Label htmlFor="from">From</Label>
          <Input id="from" type="date" className="w-40" value={get("from")} onChange={(e) => set({ from: e.target.value })} />
        </div>
        <div className="space-y-1">
          <Label htmlFor="to">To (inclusive)</Label>
          <Input id="to" type="date" className="w-40" value={get("to")} onChange={(e) => set({ to: e.target.value })} />
        </div>
        {(get("type") || get("from") || get("to")) && (
          <Button variant="ghost" onClick={() => set({ type: "", from: "", to: "" })}>
            Clear filters
          </Button>
        )}
      </div>

      {movements.isPending ? (
        <TableSkeleton />
      ) : movements.isError ? (
        <ErrorState error={movements.error} />
      ) : movements.data.data.length === 0 ? (
        <EmptyState>No movements match these filters.</EmptyState>
      ) : (
        <>
          <div className="overflow-x-auto rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>When</TableHead>
                  <TableHead>Type</TableHead>
                  <TableHead>Product / colour</TableHead>
                  <TableHead className="text-right">Qty</TableHead>
                  <TableHead className="hidden text-right md:table-cell">Price</TableHead>
                  <TableHead className="hidden md:table-cell">By</TableHead>
                  <TableHead className="hidden lg:table-cell">Note</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {movements.data.data.map((m) => (
                  <TableRow key={m.id} className={movements.isPlaceholderData ? "opacity-60" : undefined}>
                    <TableCell className="whitespace-nowrap text-muted-foreground">{formatDateTime(m.created_at)}</TableCell>
                    <TableCell>
                      <Badge variant={TYPE_STYLE[m.type as MovementType]} className="capitalize">
                        {m.type}
                      </Badge>
                    </TableCell>
                    <TableCell>
                      <Link href={`/products/${m.product_id}`} className="hover:underline">
                        <span className="block font-medium">{m.product_name}</span>
                        <span className="block text-xs text-muted-foreground">
                          {m.colour_name} · <span className="font-mono">{m.sku}</span>
                        </span>
                      </Link>
                    </TableCell>
                    <TableCell
                      className={cn(
                        "text-right font-medium tabular-nums",
                        m.quantity < 0 ? "text-destructive" : "text-emerald-600 dark:text-emerald-400",
                      )}
                    >
                      {m.quantity > 0 ? "+" : ""}
                      {m.quantity}
                    </TableCell>
                    <TableCell className="hidden text-right tabular-nums md:table-cell">{m.unit_price ? formatMoney(m.unit_price) : "—"}</TableCell>
                    <TableCell className="hidden md:table-cell">{m.user_name ?? <span className="text-muted-foreground">Deleted user</span>}</TableCell>
                    <TableCell className="hidden max-w-60 truncate text-muted-foreground lg:table-cell">{m.note || "—"}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
          <Pagination meta={movements.data.meta} onPage={(page) => set({ page })} />
        </>
      )}
    </>
  );
}
