"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArchiveRestore, ArrowLeft, Archive, History, Pencil, Plus, Printer, Trash2, Truck } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { toast } from "sonner";

import { useAuth } from "@/components/auth/auth-provider";
import { ColourSwatch } from "@/components/common/colour-swatch";
import { PageHeader } from "@/components/common/page-header";
import { EmptyState, ErrorState, TableSkeleton } from "@/components/common/states";
import { AddColourDialog } from "@/components/products/add-colour-dialog";
import { ProductForm, toUpdateBody } from "@/components/products/product-form";
import { RestockDialog } from "@/components/products/restock-dialog";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { api, errorMessage, type Schemas, unwrap } from "@/lib/api/client";
import { formatMoney, formatNumber } from "@/lib/format";

type VariantStock = Schemas["handler.VariantStockResponse"];

export function ProductDetail({ id }: { id: string }) {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [addingColour, setAddingColour] = useState(false);
  const [restocking, setRestocking] = useState<VariantStock | null>(null);

  const product = useQuery({
    queryKey: ["product", id],
    queryFn: () => unwrap(api.GET("/products/{id}", { params: { path: { id } } })),
  });

  const setActive = useMutation({
    mutationFn: (active: boolean) =>
      active
        ? unwrap(api.PATCH("/products/{id}", { params: { path: { id } }, body: { is_active: true } }))
        : unwrap(api.DELETE("/products/{id}", { params: { path: { id } } })),
    onSuccess: (_, active) => {
      toast.success(active ? "Product restored" : "Product archived");
      void queryClient.invalidateQueries();
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  const deleteColour = useMutation({
    mutationFn: (v: VariantStock) => unwrap(api.DELETE("/variants/{id}", { params: { path: { id: v.id } } })),
    onSuccess: () => {
      toast.success("Colour deleted");
      void queryClient.invalidateQueries();
    },
    // 409 variant_has_history: the API refuses to delete colours with stock history.
    onError: (err) => toast.error(errorMessage(err)),
  });

  if (product.isPending) return <TableSkeleton />;
  if (product.isError) return <ErrorState error={product.error} />;
  const p = product.data.data;

  const totals = p.variants.reduce(
    (t, v) => ({ received: t.received + v.units_received, sold: t.sold + v.units_sold, left: t.left + v.units_left }),
    { received: 0, sold: 0, left: 0 },
  );

  return (
    <>
      <Link href="/products" className="mb-3 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
        <ArrowLeft className="size-4" /> Products
      </Link>
      <PageHeader
        title={
          <span className="flex flex-wrap items-center gap-2">
            {p.name} {!p.is_active && <Badge variant="outline">Archived</Badge>}
          </span>
        }
        description={
          <span className="capitalize">
            {[p.category?.name ?? "Uncategorised", p.material, p.style, p.length_cm && p.width_cm ? `${p.length_cm} × ${p.width_cm} cm` : null]
              .filter(Boolean)
              .join(" · ")}
          </span>
        }
        actions={
          <>
            {p.variants.length > 0 && (
              <Link href={`/products/${id}/labels`} className={buttonVariants({ variant: "outline" })}>
                <Printer className="size-4" /> Print labels
              </Link>
            )}
            {isAdmin && (
              <>
                <Button variant="outline" onClick={() => setEditing(true)}>
                  <Pencil className="size-4" /> Edit
                </Button>
                {p.is_active ? (
                  <Button variant="outline" disabled={setActive.isPending} onClick={() => setActive.mutate(false)}>
                    <Archive className="size-4" /> Archive
                  </Button>
                ) : (
                  <Button variant="outline" disabled={setActive.isPending} onClick={() => setActive.mutate(true)}>
                    <ArchiveRestore className="size-4" /> Restore
                  </Button>
                )}
                {p.is_active && (
                  <Button onClick={() => setAddingColour(true)}>
                    <Plus className="size-4" /> Add colour
                  </Button>
                )}
              </>
            )}
          </>
        }
      />

      <div className="mb-6 grid grid-cols-2 gap-3 sm:grid-cols-4">
        {[
          ["Price", formatMoney(p.base_price)],
          ["Received", formatNumber(totals.received)],
          ["Sold", formatNumber(totals.sold)],
          ["In stock", formatNumber(totals.left)],
        ].map(([label, value]) => (
          <Card key={label} size="sm">
            <CardContent>
              <p className="text-xs text-muted-foreground">{label}</p>
              <p className="text-xl font-semibold tabular-nums">{value}</p>
            </CardContent>
          </Card>
        ))}
      </div>
      {p.description && <p className="mb-6 max-w-3xl text-sm text-muted-foreground">{p.description}</p>}

      <h2 className="mb-3 text-lg font-semibold">Colours</h2>
      {p.variants.length === 0 ? (
        <EmptyState>{isAdmin ? "No colours yet. Use “Add colour” to create the first one." : "No colours yet."}</EmptyState>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          {p.variants.map((v) => (
            <Card key={v.id} className={v.is_low_stock ? "ring-destructive/40" : undefined}>
              <CardHeader className="flex flex-row items-center gap-3">
                <ColourSwatch hex={v.colour_hex} name={v.colour_name} size="lg" />
                <div className="min-w-0 flex-1">
                  <CardTitle className="flex items-center gap-2">
                    {v.colour_name}
                    {v.is_low_stock && <Badge variant="destructive">{v.units_left === 0 ? "Out of stock" : "Low"}</Badge>}
                  </CardTitle>
                  <p className="truncate font-mono text-xs text-muted-foreground">
                    {v.sku} · {v.barcode}
                  </p>
                </div>
              </CardHeader>
              <CardContent className="space-y-4">
                <dl className="grid grid-cols-3 gap-2 text-center">
                  {[
                    ["Received", v.units_received],
                    ["Sold", v.units_sold],
                    ["Left", v.units_left],
                  ].map(([label, n]) => (
                    <div key={label} className="rounded-md bg-muted/50 py-2">
                      <dt className="text-xs text-muted-foreground">{label}</dt>
                      <dd className="text-lg font-semibold tabular-nums">{n}</dd>
                    </div>
                  ))}
                </dl>
                <div className="flex justify-between text-sm text-muted-foreground">
                  <span>
                    {formatMoney(v.unit_price)}
                    {v.price_override && <span className="ml-1 text-xs">(override)</span>}
                  </span>
                  <span>Reorder at {v.reorder_level}</span>
                </div>
                <div className="flex flex-wrap gap-2">
                  {p.is_active && (
                    <Button size="sm" onClick={() => setRestocking(v)}>
                      <Truck className="size-4" /> Restock
                    </Button>
                  )}
                  <Link href={`/movements?variant_id=${v.id}`} className={buttonVariants({ size: "sm", variant: "outline" })}>
                    <History className="size-4" /> History
                  </Link>
                  {isAdmin && v.units_received === 0 && v.units_sold === 0 && (
                    <Button
                      size="sm"
                      variant="ghost"
                      className="text-destructive"
                      disabled={deleteColour.isPending}
                      onClick={() => confirm(`Delete ${v.colour_name}?`) && deleteColour.mutate(v)}
                    >
                      <Trash2 className="size-4" /> Delete
                    </Button>
                  )}
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      )}

      {restocking && (
        <RestockDialog
          open={!!restocking}
          onOpenChange={(o) => !o && setRestocking(null)}
          variant={restocking}
          productName={p.name}
        />
      )}
      {isAdmin && (
        <>
          <AddColourDialog open={addingColour} onOpenChange={setAddingColour} product={p} />
          <Dialog open={editing} onOpenChange={setEditing}>
            <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
              <DialogHeader>
                <DialogTitle>Edit product</DialogTitle>
              </DialogHeader>
              <ProductForm
                initial={p}
                submitLabel="Save changes"
                onCancel={() => setEditing(false)}
                onSubmit={async (values, dirty) => {
                  const body = toUpdateBody(values, dirty);
                  if (Object.keys(body).length > 0) {
                    await unwrap(api.PATCH("/products/{id}", { params: { path: { id } }, body }));
                    await queryClient.invalidateQueries();
                    toast.success("Product updated");
                  }
                  setEditing(false);
                }}
              />
            </DialogContent>
          </Dialog>
        </>
      )}
    </>
  );
}
