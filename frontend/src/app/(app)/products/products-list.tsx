"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Plus, Search } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";

import { useAuth } from "@/components/auth/auth-provider";
import { ColourSwatch } from "@/components/common/colour-swatch";
import { PageHeader } from "@/components/common/page-header";
import { Pagination } from "@/components/common/pagination";
import { EmptyState, ErrorState, TableSkeleton } from "@/components/common/states";
import { Badge } from "@/components/ui/badge";
import { buttonVariants } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { NativeSelect } from "@/components/ui/native-select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useDebounced } from "@/hooks/use-debounced";
import { useQueryParams } from "@/hooks/use-query-params";
import { api, unwrap } from "@/lib/api/client";
import { MATERIALS, STYLES } from "@/lib/catalog";
import { formatMoney, formatNumber, titleCase } from "@/lib/format";

type Material = (typeof MATERIALS)[number];
type Style = (typeof STYLES)[number];
type Status = "active" | "archived" | "all";
type Sort = "name" | "-name" | "created_at" | "-created_at" | "base_price" | "-base_price";

const SORTS: { value: Sort; label: string }[] = [
  { value: "name", label: "Name A–Z" },
  { value: "-name", label: "Name Z–A" },
  { value: "-created_at", label: "Newest" },
  { value: "base_price", label: "Price: low to high" },
  { value: "-base_price", label: "Price: high to low" },
];

export function ProductsList() {
  const { isAdmin } = useAuth();
  const { get, set } = useQueryParams();
  const [search, setSearch] = useState(get("search"));
  const debouncedSearch = useDebounced(search);

  // Push the debounced search into the URL.
  useEffect(() => {
    if (debouncedSearch !== get("search")) set({ search: debouncedSearch });
  }, [debouncedSearch, get, set]);

  const query = {
    search: get("search") || undefined,
    material: (get("material") || undefined) as Material | undefined,
    style: (get("style") || undefined) as Style | undefined,
    category_id: get("category_id") || undefined,
    status: (get("status") || undefined) as Status | undefined,
    sort: (get("sort") || undefined) as Sort | undefined,
    low_stock: get("low_stock") === "true" ? true : undefined,
    page: Number(get("page")) || 1,
    limit: 20,
  };

  const categories = useQuery({
    queryKey: ["categories"],
    queryFn: () => unwrap(api.GET("/categories")),
    staleTime: 5 * 60_000,
  });

  const products = useQuery({
    queryKey: ["products", query],
    queryFn: () => unwrap(api.GET("/products", { params: { query } })),
    placeholderData: keepPreviousData,
  });

  return (
    <>
      <PageHeader
        title="Products"
        description="Hijab designs and their colours"
        actions={
          isAdmin && (
            <Link href="/products/new" className={buttonVariants()}>
              <Plus className="size-4" /> New product
            </Link>
          )
        }
      />

      <div className="mb-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-6">
        <div className="relative sm:col-span-2">
          <Search className="pointer-events-none absolute top-2.5 left-2.5 size-4 text-muted-foreground" aria-hidden />
          <Input
            aria-label="Search products"
            placeholder="Search (typos are fine)"
            className="pl-8"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </div>
        <NativeSelect aria-label="Material" value={get("material")} onChange={(e) => set({ material: e.target.value })}>
          <option value="">All materials</option>
          {MATERIALS.map((m) => (
            <option key={m} value={m}>
              {titleCase(m)}
            </option>
          ))}
        </NativeSelect>
        <NativeSelect aria-label="Style" value={get("style")} onChange={(e) => set({ style: e.target.value })}>
          <option value="">All styles</option>
          {STYLES.map((s) => (
            <option key={s} value={s}>
              {titleCase(s)}
            </option>
          ))}
        </NativeSelect>
        <NativeSelect aria-label="Category" value={get("category_id")} onChange={(e) => set({ category_id: e.target.value })}>
          <option value="">All categories</option>
          {categories.data?.data.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </NativeSelect>
        <NativeSelect aria-label="Sort" value={get("sort") || "name"} onChange={(e) => set({ sort: e.target.value === "name" ? "" : e.target.value })}>
          {SORTS.map((s) => (
            <option key={s.value} value={s.value}>
              {s.label}
            </option>
          ))}
        </NativeSelect>
      </div>
      <div className="mb-4 flex flex-wrap items-center gap-6 text-sm">
        <div className="flex items-center gap-2">
          <Checkbox
            id="low-stock"
            checked={get("low_stock") === "true"}
            onCheckedChange={(v) => set({ low_stock: v ? "true" : "" })}
          />
          <Label htmlFor="low-stock">Low stock only</Label>
        </div>
        <div className="flex items-center gap-2">
          <Label htmlFor="status">Show</Label>
          <NativeSelect id="status" className="h-8 w-auto" value={get("status") || "active"} onChange={(e) => set({ status: e.target.value === "active" ? "" : e.target.value })}>
            <option value="active">Active</option>
            <option value="archived">Archived</option>
            <option value="all">All</option>
          </NativeSelect>
        </div>
      </div>

      {products.isPending ? (
        <TableSkeleton />
      ) : products.isError ? (
        <ErrorState error={products.error} />
      ) : products.data.data.length === 0 ? (
        <EmptyState>No products match these filters.</EmptyState>
      ) : (
        <>
          <div className="overflow-x-auto rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Product</TableHead>
                  <TableHead className="hidden md:table-cell">Material / style</TableHead>
                  <TableHead>Colours</TableHead>
                  <TableHead className="text-right">In stock</TableHead>
                  <TableHead className="text-right">Price</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {products.data.data.map((p) => (
                  <TableRow key={p.id} className={products.isPlaceholderData ? "opacity-60" : undefined}>
                    <TableCell>
                      <Link href={`/products/${p.id}`} className="font-medium hover:underline">
                        {p.name}
                      </Link>
                      <div className="flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
                        {p.category?.name ?? "Uncategorised"}
                        {!p.is_active && <Badge variant="outline">Archived</Badge>}
                        {p.has_low_stock && <Badge variant="destructive">Low stock</Badge>}
                      </div>
                    </TableCell>
                    <TableCell className="hidden capitalize md:table-cell">
                      {p.material} · {p.style}
                    </TableCell>
                    <TableCell>
                      <div className="flex max-w-56 flex-wrap gap-1.5">
                        {p.colours.map((c) => (
                          <ColourSwatch key={c.id} hex={c.colour_hex} name={`${c.colour_name}: ${c.units_left} left`} low={c.is_low_stock} />
                        ))}
                        {p.colours.length === 0 && <span className="text-xs text-muted-foreground">None yet</span>}
                      </div>
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{formatNumber(p.units_in_stock)}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatMoney(p.base_price)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
          <Pagination meta={products.data.meta} onPage={(page) => set({ page })} />
        </>
      )}
    </>
  );
}
