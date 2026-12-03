"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { toast } from "sonner";

import { Field } from "@/components/common/field";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { api, errorMessage, unwrap } from "@/lib/api/client";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  variant: { id: string; colour_name: string; units_left: number };
  productName: string;
};

/** Record a restock for one colour (staff and admins). */
export function RestockDialog({ open, onOpenChange, variant, productName }: Props) {
  const queryClient = useQueryClient();
  const [quantity, setQuantity] = useState("10");
  const [note, setNote] = useState("");
  const qty = Number(quantity);
  const valid = Number.isInteger(qty) && qty >= 1 && qty <= 100000;

  const restock = useMutation({
    mutationFn: () =>
      unwrap(api.POST("/movements", { body: { variant_id: variant.id, type: "restock", quantity: qty, note: note || undefined } })),
    onSuccess: (res) => {
      toast.success(`Restocked ${variant.colour_name}: ${res.data.variant.units_left} now in stock`);
      void queryClient.invalidateQueries();
      onOpenChange(false);
      setNote("");
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Restock {variant.colour_name}</DialogTitle>
          <DialogDescription>
            {productName} · {variant.units_left} in stock now
          </DialogDescription>
        </DialogHeader>
        <form
          id="restock-form"
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            if (valid) restock.mutate();
          }}
        >
          <Field id="restock-qty" label="Units received" error={quantity && !valid ? "Enter 1 to 100000" : undefined}>
            <Input id="restock-qty" inputMode="numeric" autoFocus value={quantity} onChange={(e) => setQuantity(e.target.value)} />
          </Field>
          <Field id="restock-note" label="Note (optional)">
            <Input id="restock-note" placeholder="e.g. Supplier delivery #1042" value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} />
          </Field>
        </form>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button type="submit" form="restock-form" disabled={!valid || restock.isPending}>
            {restock.isPending ? "Saving…" : `Add ${valid ? qty : ""} units`}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
