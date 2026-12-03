"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { useForm, useWatch } from "react-hook-form";
import { toast } from "sonner";
import { z } from "zod";

import { Field } from "@/components/common/field";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { ApiError, api, unwrap } from "@/lib/api/client";

/** EAN-13 check digit, mirroring the API's validation so typos are caught before saving. */
function validEAN13(code: string) {
  if (!/^\d{13}$/.test(code)) return false;
  const sum = [...code.slice(0, 12)].reduce((acc, d, i) => acc + Number(d) * (i % 2 ? 3 : 1), 0);
  return (10 - (sum % 10)) % 10 === Number(code[12]);
}

const schema = z.object({
  colour_name: z.string().trim().min(1, "Required").max(50),
  colour_hex: z.string().regex(/^#[0-9A-Fa-f]{6}$/, "Use a colour like #D8A7A7"),
  sku: z.string().trim().min(3, "At least 3 characters").max(64).regex(/^[A-Za-z0-9-]+$/, "Letters, digits and dashes"),
  barcode: z
    .string()
    .trim()
    .regex(/^[A-Za-z0-9]*$/, "Letters and digits only")
    .refine((b) => b === "" || b.length >= 4, "At least 4 characters")
    .refine((b) => !(b.length === 13 && /^\d+$/.test(b)) || validEAN13(b), "Invalid EAN-13 check digit"),
  price_override: z.union([z.literal(""), z.string().regex(/^\d{1,8}(\.\d{1,2})?$/, "Enter an amount like 12.99")]),
  reorder_level: z.coerce.number<string>().int().min(0, "0 or more").max(100000),
});
type Values = z.input<typeof schema>;
type Parsed = z.output<typeof schema>;

const slug = (s: string, n: number) => s.replace(/[^A-Za-z0-9]/g, "").slice(0, n).toUpperCase();

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  product: { id: string; name: string; material: string; style: string };
};

export function AddColourDialog({ open, onOpenChange, product }: Props) {
  const queryClient = useQueryClient();
  const {
    register,
    handleSubmit,
    setError,
    setValue,
    control,
    reset,
    formState: { errors, isSubmitting, dirtyFields },
  } = useForm<Values, unknown, Parsed>({
    resolver: zodResolver(schema),
    defaultValues: { colour_name: "", colour_hex: "#D8A7A7", sku: "", barcode: "", price_override: "", reorder_level: "5" },
  });

  // Suggest a SKU like CHF-SQ-DUSTY until the user types their own.
  const colourName = useWatch({ control, name: "colour_name" });
  useEffect(() => {
    if (dirtyFields.sku || !colourName) return;
    setValue("sku", `${slug(product.material, 3)}-${slug(product.style, 2)}-${slug(colourName, 5)}`);
  }, [colourName, dirtyFields.sku, product.material, product.style, setValue]);

  const hex = useWatch({ control, name: "colour_hex" });

  const create = useMutation({
    mutationFn: (v: Parsed) =>
      unwrap(
        api.POST("/products/{id}/variants", {
          params: { path: { id: product.id } },
          body: {
            colour_name: v.colour_name,
            colour_hex: v.colour_hex,
            sku: v.sku,
            barcode: v.barcode || undefined,
            price_override: v.price_override || undefined,
            reorder_level: v.reorder_level,
          },
        }),
      ),
  });

  const submit = handleSubmit(async (v) => {
    try {
      const res = await create.mutateAsync(v);
      toast.success(`Added ${res.data.colour_name} (barcode ${res.data.barcode})`);
      await queryClient.invalidateQueries();
      reset();
      onOpenChange(false);
    } catch (err) {
      if (err instanceof ApiError) {
        const fieldFor: Record<string, keyof Values> = { sku_taken: "sku", barcode_taken: "barcode", colour_exists: "colour_name" };
        if (fieldFor[err.code]) return setError(fieldFor[err.code], { message: err.message });
        if (err.status === 422) {
          for (const [f, m] of Object.entries(err.fieldErrors)) setError(f as keyof Values, { message: m });
          return;
        }
      }
      setError("root", { message: err instanceof Error ? err.message : "Could not save" });
    }
  });

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Add a colour</DialogTitle>
          <DialogDescription>{product.name}</DialogDescription>
        </DialogHeader>
        <form id="add-colour" onSubmit={submit} className="grid gap-4 sm:grid-cols-2" noValidate>
          <Field id="colour_name" label="Colour name" error={errors.colour_name?.message}>
            <Input id="colour_name" autoFocus placeholder="Dusty Rose" {...register("colour_name")} />
          </Field>
          <Field id="colour_hex" label="Colour" error={errors.colour_hex?.message}>
            <div className="flex gap-2">
              <input
                type="color"
                aria-label="Pick colour"
                className="h-9 w-12 cursor-pointer rounded-md border bg-transparent p-1"
                value={/^#[0-9A-Fa-f]{6}$/.test(hex) ? hex : "#000000"}
                onChange={(e) => setValue("colour_hex", e.target.value.toUpperCase(), { shouldValidate: true })}
              />
              <Input id="colour_hex" className="font-mono" {...register("colour_hex")} />
            </div>
          </Field>
          <Field id="sku" label="SKU" error={errors.sku?.message}>
            <Input id="sku" className="font-mono uppercase" {...register("sku")} />
          </Field>
          <Field id="barcode" label="Barcode" hint="Leave blank to generate one" error={errors.barcode?.message}>
            <Input id="barcode" className="font-mono" inputMode="numeric" {...register("barcode")} />
          </Field>
          <Field id="price_override" label="Price override (£)" hint="Blank = product price" error={errors.price_override?.message}>
            <Input id="price_override" inputMode="decimal" {...register("price_override")} />
          </Field>
          <Field id="reorder_level" label="Reorder at" hint="Low-stock threshold" error={errors.reorder_level?.message}>
            <Input id="reorder_level" inputMode="numeric" {...register("reorder_level")} />
          </Field>
          {errors.root && <p className="text-sm text-destructive sm:col-span-2">{errors.root.message}</p>}
        </form>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button type="submit" form="add-colour" disabled={isSubmitting}>
            {isSubmitting ? "Adding…" : "Add colour"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
