"use client";

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";

import { ErrorState } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api, unwrap } from "@/lib/api/client";
import { formatDay, formatMoney, formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";

type Period = "7d" | "30d" | "90d";
type Measure = "units" | "revenue";

const toggle = (active: boolean) => cn("h-7 px-2.5 text-xs", !active && "text-muted-foreground");

/**
 * Daily sales, one series at a time. Units and revenue have different scales,
 * so they are never drawn against two y-axes; the user switches between them.
 */
export function SalesChart() {
  const [period, setPeriod] = useState<Period>("30d");
  const [measure, setMeasure] = useState<Measure>("revenue");
  const [asTable, setAsTable] = useState(false);

  const sales = useQuery({
    queryKey: ["reports", "sales-by-day", period],
    queryFn: () => unwrap(api.GET("/reports/sales-by-day", { params: { query: { period } } })),
  });

  const rows =
    sales.data?.data.map((d) => ({ day: d.day, label: formatDay(d.day), units: d.units_sold, revenue: Number(d.revenue), raw: d })) ?? [];
  const total = rows.reduce((t, r) => t + (measure === "units" ? r.units : r.revenue), 0);
  const fmt = (v: number) => (measure === "units" ? formatNumber(v) : formatMoney(String(v)));
  const axisFmt = (v: number) => (measure === "units" ? formatNumber(v) : v >= 1000 ? `£${v / 1000}K` : `£${v}`);

  return (
    <Card>
      <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-3">
        <div>
          <CardTitle>{measure === "units" ? "Units sold per day" : "Revenue per day"}</CardTitle>
          <p className="mt-1 text-2xl font-semibold tabular-nums">{fmt(total)}</p>
          <p className="text-xs text-muted-foreground">Net of returns · last {period.replace("d", " days")} · UTC days</p>
        </div>
        {/* Filters sit in one row above the chart. */}
        <div className="flex flex-wrap gap-2">
          <div className="flex rounded-md border p-0.5" role="group" aria-label="Measure">
            {(["revenue", "units"] as const).map((m) => (
              <Button key={m} size="sm" variant={measure === m ? "secondary" : "ghost"} className={toggle(measure === m)} aria-pressed={measure === m} onClick={() => setMeasure(m)}>
                {m === "units" ? "Units" : "Revenue"}
              </Button>
            ))}
          </div>
          <div className="flex rounded-md border p-0.5" role="group" aria-label="Period">
            {(["7d", "30d", "90d"] as const).map((p) => (
              <Button key={p} size="sm" variant={period === p ? "secondary" : "ghost"} className={toggle(period === p)} aria-pressed={period === p} onClick={() => setPeriod(p)}>
                {p}
              </Button>
            ))}
          </div>
          <Button size="sm" variant="ghost" className="h-8 text-xs" aria-pressed={asTable} onClick={() => setAsTable((t) => !t)}>
            {asTable ? "Show chart" : "Show table"}
          </Button>
        </div>
      </CardHeader>
      <CardContent>
        {sales.isPending ? (
          <Skeleton className="h-64 w-full" />
        ) : sales.isError ? (
          <ErrorState error={sales.error} />
        ) : asTable ? (
          <div className="max-h-64 overflow-y-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Day</TableHead>
                  <TableHead className="text-right">Units sold</TableHead>
                  <TableHead className="text-right">Revenue</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {[...rows].reverse().map((r) => (
                  <TableRow key={r.day}>
                    <TableCell>{r.day}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatNumber(r.units)}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatMoney(r.raw.revenue)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        ) : (
          <div className="h-64" role="img" aria-label={`Bar chart of ${measure === "units" ? "units sold" : "revenue"} per day; use "Show table" for the values.`}>
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={rows} margin={{ top: 8, right: 4, bottom: 0, left: 0 }} barCategoryGap={2}>
                <CartesianGrid vertical={false} stroke="var(--border)" strokeOpacity={0.6} />
                <XAxis dataKey="label" tickLine={false} axisLine={false} tick={{ fontSize: 11, fill: "var(--muted-foreground)" }} minTickGap={24} />
                <YAxis tickLine={false} axisLine={false} width={48} tick={{ fontSize: 11, fill: "var(--muted-foreground)" }} tickFormatter={axisFmt} allowDecimals={false} />
                <Tooltip
                  cursor={{ fill: "var(--muted)", opacity: 0.6 }}
                  content={({ active, payload }) => {
                    if (!active || !payload?.length) return null;
                    const r = payload[0].payload as (typeof rows)[number];
                    return (
                      <div className="rounded-md border bg-popover px-3 py-2 text-xs text-popover-foreground shadow-md">
                        <p className="mb-1 font-medium">{r.label}</p>
                        <p>{formatNumber(r.units)} units</p>
                        <p>{formatMoney(r.raw.revenue)}</p>
                      </div>
                    );
                  }}
                />
                <Bar dataKey={measure} fill="var(--viz-series-1)" radius={[4, 4, 0, 0]} maxBarSize={24} isAnimationActive={false} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
