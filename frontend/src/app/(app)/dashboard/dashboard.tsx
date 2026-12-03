"use client";

import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, PackageX } from "lucide-react";
import Link from "next/link";

import { useAuth } from "@/components/auth/auth-provider";
import { ColourSwatch } from "@/components/common/colour-swatch";
import { PageHeader } from "@/components/common/page-header";
import { EmptyState, ErrorState } from "@/components/common/states";
import { SalesChart } from "@/components/dashboard/sales-chart";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api, unwrap } from "@/lib/api/client";
import { formatMoney, formatNumber } from "@/lib/format";

function Stat({ label, value, sub }: { label: string; value: string; sub?: React.ReactNode }) {
  return (
    <Card size="sm">
      <CardContent>
        <p className="text-xs text-muted-foreground">{label}</p>
        <p className="mt-1 text-2xl font-semibold tabular-nums">{value}</p>
        {sub && <p className="mt-1 text-xs text-muted-foreground">{sub}</p>}
      </CardContent>
    </Card>
  );
}

export function Dashboard() {
  const { isAdmin, session } = useAuth();
  const summary = useQuery({ queryKey: ["reports", "summary"], queryFn: () => unwrap(api.GET("/reports/summary")) });
  const lowStock = useQuery({ queryKey: ["reports", "low-stock"], queryFn: () => unwrap(api.GET("/reports/low-stock")) });
  const topColours = useQuery({
    queryKey: ["reports", "top-colours"],
    queryFn: () => unwrap(api.GET("/reports/top-sellers", { params: { query: { period: "30d", group_by: "colour", limit: 6 } } })),
  });

  const s = summary.data?.data;

  return (
    <>
      <PageHeader title="Dashboard" description={`Welcome back, ${session?.user.name}`} />

      {summary.isError ? (
        <ErrorState error={summary.error} />
      ) : (
        <div className="mb-6 grid grid-cols-2 gap-3 lg:grid-cols-4">
          {!s ? (
            Array.from({ length: 4 }, (_, i) => <Skeleton key={i} className="h-24" />)
          ) : (
            <>
              <Stat
                label="Units in stock"
                value={formatNumber(s.units_in_stock)}
                sub={`${s.sku_count} colours · ${formatMoney(s.retail_value)} at retail`}
              />
              <Stat
                label={isAdmin ? "Stock value (cost)" : "Retail value"}
                value={formatMoney(isAdmin ? (s.stock_value ?? null) : s.retail_value)}
                sub={isAdmin ? `${formatMoney(s.retail_value)} at retail` : "Units in stock × selling price"}
              />
              <Stat label="Sold, last 7 days" value={formatNumber(s.units_sold_7d)} sub={`${formatNumber(s.units_sold_30d)} in 30 days`} />
              <Stat label="Revenue, last 7 days" value={formatMoney(s.revenue_7d)} sub={`${formatMoney(s.revenue_30d)} in 30 days`} />
            </>
          )}
        </div>
      )}

      <div className="mb-6">
        <SalesChart />
      </div>

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader className="flex flex-row items-center justify-between">
            <CardTitle className="flex items-center gap-2">
              <AlertTriangle className="size-4 text-destructive" aria-hidden /> Needs reordering
            </CardTitle>
            {s && (
              <div className="flex gap-2">
                <Badge variant="destructive">{s.low_stock_count} low</Badge>
                {s.out_of_stock_count > 0 && (
                  <Badge variant="outline" className="gap-1">
                    <PackageX className="size-3" aria-hidden /> {s.out_of_stock_count} out
                  </Badge>
                )}
              </div>
            )}
          </CardHeader>
          <CardContent>
            {lowStock.isPending ? (
              <Skeleton className="h-48" />
            ) : lowStock.isError ? (
              <ErrorState error={lowStock.error} />
            ) : lowStock.data.data.length === 0 ? (
              <EmptyState>Everything is above its reorder level.</EmptyState>
            ) : (
              <div className="overflow-x-auto">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Colour</TableHead>
                      <TableHead className="text-right">Left</TableHead>
                      <TableHead className="hidden text-right sm:table-cell">Sells / day</TableHead>
                      <TableHead className="hidden text-right sm:table-cell">Days left</TableHead>
                      <TableHead className="text-right">Order</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {lowStock.data.data.slice(0, 10).map((r) => (
                      <TableRow key={r.variant_id}>
                        <TableCell>
                          <Link href={`/products/${r.product_id}`} className="flex items-center gap-2 hover:underline">
                            <ColourSwatch hex={r.colour_hex} name={r.colour_name} />
                            <span className="min-w-0">
                              <span className="block truncate font-medium">{r.colour_name}</span>
                              <span className="block truncate text-xs text-muted-foreground">{r.product_name}</span>
                            </span>
                          </Link>
                        </TableCell>
                        <TableCell className="text-right tabular-nums">
                          {r.units_left}
                          <span className="text-muted-foreground">/{r.reorder_level}</span>
                        </TableCell>
                        <TableCell className="hidden text-right tabular-nums sm:table-cell">{r.avg_daily_sales}</TableCell>
                        <TableCell className="hidden text-right tabular-nums sm:table-cell">{r.days_of_cover ?? "—"}</TableCell>
                        <TableCell className="text-right font-medium tabular-nums">{r.suggested_order_qty}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
                <p className="mt-2 text-xs text-muted-foreground">
                  Order = 30 days of demand + reorder level − units left, based on the last 30 days of sales.
                </p>
              </div>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Top colours, 30 days</CardTitle>
          </CardHeader>
          <CardContent>
            {topColours.isPending ? (
              <Skeleton className="h-48" />
            ) : topColours.isError ? (
              <ErrorState error={topColours.error} />
            ) : topColours.data.data.length === 0 ? (
              <EmptyState>No sales yet.</EmptyState>
            ) : (
              <ol className="space-y-3">
                {topColours.data.data.map((t) => (
                  <li key={t.variant_id} className="flex items-center gap-3 text-sm">
                    <span className="w-4 text-right text-muted-foreground tabular-nums">{t.rank}</span>
                    {t.colour_hex && <ColourSwatch hex={t.colour_hex} name={t.colour_name ?? ""} size="md" />}
                    <Link href={`/products/${t.product_id}`} className="min-w-0 flex-1 hover:underline">
                      <span className="block truncate font-medium">{t.colour_name}</span>
                      <span className="block truncate text-xs text-muted-foreground">{t.product_name}</span>
                    </Link>
                    <span className="text-right tabular-nums">
                      {formatNumber(t.units_sold)}
                      <span className="block text-xs text-muted-foreground">{formatMoney(t.revenue)}</span>
                    </span>
                  </li>
                ))}
              </ol>
            )}
          </CardContent>
        </Card>
      </div>
    </>
  );
}
