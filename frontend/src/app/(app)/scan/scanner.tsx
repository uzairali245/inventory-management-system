"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Camera, CameraOff, Minus, Plus, ScanBarcode } from "lucide-react";
import dynamic from "next/dynamic";
import { useCallback, useEffect, useRef, useState } from "react";
import { toast } from "sonner";

import { useAuth } from "@/components/auth/auth-provider";
import { ColourSwatch } from "@/components/common/colour-swatch";
import { PageHeader } from "@/components/common/page-header";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ApiError, api, errorMessage, type Schemas, unwrap } from "@/lib/api/client";
import { type MovementType, STAFF_MOVEMENTS } from "@/lib/catalog";
import { formatDateTime, formatMoney } from "@/lib/format";
import { cn } from "@/lib/utils";

// zxing touches window/navigator, so load the camera only in the browser.
const CameraScanner = dynamic(() => import("@/components/scan/camera-scanner"), { ssr: false });

type Variant = Schemas["handler.VariantResponse"];
type Recorded = Schemas["handler.CreateMovementResponse"];
type Action = Extract<MovementType, "sale" | "return" | "restock" | "damaged">;

const ACTIONS: { type: Action; label: string; verb: string }[] = [
  { type: "sale", label: "Sell", verb: "Sold" },
  { type: "return", label: "Return", verb: "Returned" },
  { type: "restock", label: "Restock", verb: "Restocked" },
  { type: "damaged", label: "Damaged", verb: "Wrote off" },
];

export function Scanner() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const inputRef = useRef<HTMLInputElement>(null);
  const [code, setCode] = useState("");
  const [action, setAction] = useState<Action>("sale");
  const [quantity, setQuantity] = useState(1);
  const [quickSell, setQuickSell] = useState(false);
  const [camera, setCamera] = useState(false);
  const [current, setCurrent] = useState<Variant | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [log, setLog] = useState<Recorded[]>([]);

  const actions = ACTIONS.filter((a) => isAdmin || STAFF_MOVEMENTS.includes(a.type));
  const focus = () => setTimeout(() => inputRef.current?.focus(), 0);

  const record = useMutation({
    mutationFn: (args: { variant: Variant; type: Action; quantity: number }) =>
      unwrap(api.POST("/movements", { body: { variant_id: args.variant.id, type: args.type, quantity: args.quantity } })),
    onSuccess: (res, args) => {
      const verb = ACTIONS.find((a) => a.type === args.type)?.verb;
      const left = res.data.variant.units_left;
      toast.success(`${verb} ${args.quantity} × ${args.variant.colour_name}: ${left} left`);
      if (res.data.variant.is_low_stock && args.type === "sale") toast.warning(`${args.variant.colour_name} is low on stock`);
      setLog((l) => [res.data, ...l].slice(0, 20));
      setCurrent((v) => (v && v.id === args.variant.id ? { ...v, units_left: left, is_low_stock: res.data.variant.is_low_stock } : v));
      setQuantity(1);
      void queryClient.invalidateQueries();
    },
    onError: (err) => {
      if (err instanceof ApiError && err.code === "insufficient_stock") {
        const d = err.details as { available: number; requested: number };
        setNotice(`Only ${d.available} in stock, can't take ${d.requested}.`);
      } else setNotice(errorMessage(err));
    },
    onSettled: focus,
  });

  const lookup = useCallback(
    async (raw: string) => {
      const barcode = raw.trim();
      if (!barcode) return;
      setNotice(null);
      setCode("");
      try {
        const res = await unwrap(api.GET("/variants", { params: { query: { barcode } } }));
        const v = res.data[0];
        if (!v) {
          setCurrent(null);
          setNotice(`No colour has barcode ${barcode}.`);
          return;
        }
        setCurrent(v);
        if (quickSell) record.mutate({ variant: v, type: "sale", quantity: 1 });
      } catch (err) {
        setNotice(errorMessage(err));
      } finally {
        focus();
      }
    },
    [quickSell, record],
  );

  // Keep the scanner input focused so a USB scanner always lands in it.
  useEffect(() => {
    focus();
  }, []);

  const selected = ACTIONS.find((a) => a.type === action)!;

  return (
    <>
      <PageHeader title="Scan" description="Scan a barcode with a USB scanner or the camera, then sell, return or restock." />
      <div className="grid gap-6 lg:grid-cols-5">
        <div className="space-y-4 lg:col-span-3">
          <Card>
            <CardContent className="space-y-4">
              <form
                className="flex gap-2"
                onSubmit={(e) => {
                  e.preventDefault();
                  void lookup(code);
                }}
              >
                <div className="relative flex-1">
                  <ScanBarcode className="pointer-events-none absolute top-2.5 left-2.5 size-4 text-muted-foreground" aria-hidden />
                  <Input
                    ref={inputRef}
                    aria-label="Barcode"
                    placeholder="Scan or type a barcode, then Enter"
                    className="pl-8 font-mono"
                    autoComplete="off"
                    inputMode="numeric"
                    value={code}
                    onChange={(e) => setCode(e.target.value)}
                  />
                </div>
                <Button type="submit">Look up</Button>
                <Button type="button" variant="outline" aria-pressed={camera} onClick={() => setCamera((c) => !c)} aria-label={camera ? "Stop camera" : "Use camera"}>
                  {camera ? <CameraOff className="size-4" /> : <Camera className="size-4" />}
                </Button>
              </form>
              {camera && <CameraScanner onDetected={(c) => void lookup(c)} />}
              <div className="flex items-center gap-2 text-sm">
                <Checkbox id="quick-sell" checked={quickSell} onCheckedChange={(v) => setQuickSell(!!v)} />
                <Label htmlFor="quick-sell">Quick sell: record a 1-unit sale on every scan</Label>
              </div>
            </CardContent>
          </Card>

          {notice && (
            <Alert variant="destructive">
              <AlertDescription>{notice}</AlertDescription>
            </Alert>
          )}

          {current && (
            <Card>
              <CardHeader className="flex flex-row items-center gap-4">
                <ColourSwatch hex={current.colour_hex} name={current.colour_name} size="lg" />
                <div className="min-w-0 flex-1">
                  <CardTitle className="truncate">{current.product_name}</CardTitle>
                  <p className="text-sm text-muted-foreground">
                    {current.colour_name} · <span className="font-mono">{current.barcode}</span>
                  </p>
                </div>
                <div className="text-right">
                  <p className="text-2xl font-semibold tabular-nums">{formatMoney(current.unit_price)}</p>
                  <p className={cn("text-sm tabular-nums", current.is_low_stock ? "text-destructive" : "text-muted-foreground")}>
                    {current.units_left} in stock
                  </p>
                </div>
              </CardHeader>
              <CardContent className="space-y-4">
                {!current.product_is_active && <Badge variant="outline">Archived product</Badge>}
                <div className="flex flex-wrap gap-2" role="group" aria-label="Action">
                  {actions.map((a) => (
                    <Button key={a.type} variant={action === a.type ? "default" : "outline"} aria-pressed={action === a.type} onClick={() => setAction(a.type)}>
                      {a.label}
                    </Button>
                  ))}
                </div>
                <div className="flex flex-wrap items-center gap-3">
                  <div className="flex items-center gap-1">
                    <Button variant="outline" size="icon" aria-label="Fewer" disabled={quantity <= 1} onClick={() => setQuantity((q) => Math.max(1, q - 1))}>
                      <Minus className="size-4" />
                    </Button>
                    <Input
                      aria-label="Quantity"
                      className="w-16 text-center tabular-nums"
                      inputMode="numeric"
                      value={quantity}
                      onChange={(e) => setQuantity(Math.max(1, Math.min(100000, Number(e.target.value) || 1)))}
                    />
                    <Button variant="outline" size="icon" aria-label="More" onClick={() => setQuantity((q) => q + 1)}>
                      <Plus className="size-4" />
                    </Button>
                  </div>
                  <Button
                    size="lg"
                    className="flex-1"
                    disabled={record.isPending}
                    onClick={() => record.mutate({ variant: current, type: action, quantity })}
                  >
                    {record.isPending ? "Saving…" : `${selected.label} ${quantity}`}
                    {action === "sale" && ` · ${formatMoney((Number(current.unit_price) * quantity).toFixed(2))}`}
                  </Button>
                </div>
              </CardContent>
            </Card>
          )}
        </div>

        <Card className="lg:col-span-2">
          <CardHeader>
            <CardTitle>This session</CardTitle>
          </CardHeader>
          <CardContent>
            {log.length === 0 ? (
              <p className="text-sm text-muted-foreground">Scanned items you record appear here.</p>
            ) : (
              <ul className="space-y-3">
                {log.map((m) => (
                  <li key={m.id} className="flex items-center justify-between gap-3 text-sm">
                    <span className="min-w-0">
                      <span className="block truncate font-medium">
                        {m.product_name} · {m.colour_name}
                      </span>
                      <span className="text-xs text-muted-foreground">
                        {formatDateTime(m.created_at)} · {m.variant.units_left} left
                      </span>
                    </span>
                    <span className={cn("shrink-0 font-medium tabular-nums", m.quantity < 0 ? "text-destructive" : "text-emerald-600 dark:text-emerald-400")}>
                      {m.quantity > 0 ? "+" : ""}
                      {m.quantity}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>
      </div>
    </>
  );
}
