"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { Field } from "@/components/common/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { NativeSelect } from "@/components/ui/native-select";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, api, type Schemas, unwrap } from "@/lib/api/client";
import { MATERIALS, STYLES } from "@/lib/catalog";
import { titleCase } from "@/lib/format";

const money = z
  .string()
  .trim()
  .regex(/^\d{1,8}(\.\d{1,2})?$/, "Enter an amount like 12.99");
const optionalMoney = z.union([money, z.literal("")]);
const optionalDimension = z.union([
  z.literal(""),
  z.coerce.number<string>().int("Whole centimetres").min(1, "At least 1").max(1000, "At most 1000"),
]);

const schema = z.object({
  name: z.string().trim().min(1, "Required").max(120),
  description: z.string().max(2000),
  category_id: z.string(),
  material: z.enum(MATERIALS, { message: "Choose a material" }),
  style: z.enum(STYLES, { message: "Choose a style" }),
  length_cm: optionalDimension,
  width_cm: optionalDimension,
  base_price: money,
  cost_price: optionalMoney,
  image_url: z.union([z.literal(""), z.url({ protocol: /^https?$/, message: "Enter an http(s) URL" })]),
});
export type ProductFormValues = z.input<typeof schema>;
type Parsed = z.output<typeof schema>;

type Product = Schemas["handler.ProductResponse"];

export function toFormValues(p?: Product): ProductFormValues {
  return {
    name: p?.name ?? "",
    description: p?.description ?? "",
    category_id: p?.category?.id ?? "",
    material: (p?.material ?? "") as ProductFormValues["material"],
    style: (p?.style ?? "") as ProductFormValues["style"],
    length_cm: p?.length_cm?.toString() ?? "",
    width_cm: p?.width_cm?.toString() ?? "",
    base_price: p?.base_price ?? "",
    cost_price: p?.cost_price ?? "",
    image_url: p?.image_url ?? "",
  };
}

type Props = {
  initial?: Product;
  submitLabel: string;
  onSubmit: (values: Parsed, dirty: Partial<Record<keyof ProductFormValues, boolean>>) => Promise<void>;
  onCancel?: () => void;
};

/** Create/edit form for a product. Server-side 422 messages are shown on the matching fields. */
export function ProductForm({ initial, submitLabel, onSubmit, onCancel }: Props) {
  const categories = useQuery({ queryKey: ["categories"], queryFn: () => unwrap(api.GET("/categories")) });
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting, dirtyFields },
  } = useForm<ProductFormValues, unknown, Parsed>({ resolver: zodResolver(schema), defaultValues: toFormValues(initial) });

  const submit = handleSubmit(async (values) => {
    try {
      await onSubmit(values, dirtyFields as Partial<Record<keyof ProductFormValues, boolean>>);
    } catch (err) {
      if (err instanceof ApiError && err.status === 422) {
        for (const [field, msg] of Object.entries(err.fieldErrors)) setError(field as keyof ProductFormValues, { message: msg });
        return;
      }
      setError("root", { message: err instanceof Error ? err.message : "Could not save" });
    }
  });

  return (
    <form onSubmit={submit} className="grid gap-4 sm:grid-cols-2" noValidate>
      <div className="sm:col-span-2">
        <Field id="name" label="Name" error={errors.name?.message}>
          <Input id="name" aria-invalid={!!errors.name} {...register("name")} />
        </Field>
      </div>
      <div className="sm:col-span-2">
        <Field id="description" label="Description" error={errors.description?.message}>
          <Textarea id="description" rows={3} {...register("description")} />
        </Field>
      </div>
      <Field id="material" label="Material" error={errors.material?.message}>
        <NativeSelect id="material" aria-invalid={!!errors.material} {...register("material")}>
          <option value="">Choose…</option>
          {MATERIALS.map((m) => (
            <option key={m} value={m}>
              {titleCase(m)}
            </option>
          ))}
        </NativeSelect>
      </Field>
      <Field id="style" label="Style" error={errors.style?.message}>
        <NativeSelect id="style" aria-invalid={!!errors.style} {...register("style")}>
          <option value="">Choose…</option>
          {STYLES.map((s) => (
            <option key={s} value={s}>
              {titleCase(s)}
            </option>
          ))}
        </NativeSelect>
      </Field>
      <Field id="category_id" label="Category" error={errors.category_id?.message}>
        <NativeSelect id="category_id" {...register("category_id")}>
          <option value="">Uncategorised</option>
          {categories.data?.data.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </NativeSelect>
      </Field>
      <Field id="image_url" label="Image URL" error={errors.image_url?.message}>
        <Input id="image_url" type="url" placeholder="https://…" {...register("image_url")} />
      </Field>
      <Field id="length_cm" label="Length (cm)" error={errors.length_cm?.message}>
        <Input id="length_cm" inputMode="numeric" {...register("length_cm")} />
      </Field>
      <Field id="width_cm" label="Width (cm)" error={errors.width_cm?.message}>
        <Input id="width_cm" inputMode="numeric" {...register("width_cm")} />
      </Field>
      <Field id="base_price" label="Selling price (£)" error={errors.base_price?.message}>
        <Input id="base_price" inputMode="decimal" placeholder="12.99" aria-invalid={!!errors.base_price} {...register("base_price")} />
      </Field>
      <Field id="cost_price" label="Cost price (£)" hint="Only admins can see this" error={errors.cost_price?.message}>
        <Input id="cost_price" inputMode="decimal" placeholder="4.50" {...register("cost_price")} />
      </Field>

      {errors.root && <p className="text-sm text-destructive sm:col-span-2">{errors.root.message}</p>}
      <div className="flex gap-2 sm:col-span-2">
        <Button type="submit" disabled={isSubmitting}>
          {isSubmitting ? "Saving…" : submitLabel}
        </Button>
        {onCancel && (
          <Button type="button" variant="outline" onClick={onCancel}>
            Cancel
          </Button>
        )}
      </div>
    </form>
  );
}

/** Body for POST /products. */
export function toCreateBody(v: Parsed): Schemas["handler.CreateProductRequest"] {
  return {
    name: v.name,
    description: v.description || undefined,
    category_id: v.category_id || undefined,
    material: v.material,
    style: v.style,
    length_cm: v.length_cm === "" ? undefined : v.length_cm,
    width_cm: v.width_cm === "" ? undefined : v.width_cm,
    base_price: v.base_price,
    cost_price: v.cost_price || undefined,
    image_url: v.image_url || undefined,
  };
}

/** Body for PATCH /products/{id}: only changed fields; cleared optional fields become null. */
export function toUpdateBody(
  v: Parsed,
  dirty: Partial<Record<keyof ProductFormValues, boolean>>,
): Schemas["handler.UpdateProductRequest"] {
  const body: Schemas["handler.UpdateProductRequest"] = {};
  if (dirty.name) body.name = v.name;
  if (dirty.description) body.description = v.description;
  if (dirty.category_id) body.category_id = v.category_id || null;
  if (dirty.material) body.material = v.material;
  if (dirty.style) body.style = v.style;
  if (dirty.length_cm) body.length_cm = v.length_cm === "" ? null : v.length_cm;
  if (dirty.width_cm) body.width_cm = v.width_cm === "" ? null : v.width_cm;
  if (dirty.base_price) body.base_price = v.base_price;
  if (dirty.cost_price && v.cost_price) body.cost_price = v.cost_price;
  if (dirty.image_url) body.image_url = v.image_url || null;
  return body;
}
