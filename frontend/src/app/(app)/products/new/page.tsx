"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { toast } from "sonner";

import { useAuth } from "@/components/auth/auth-provider";
import { PageHeader } from "@/components/common/page-header";
import { EmptyState } from "@/components/common/states";
import { ProductForm, toCreateBody } from "@/components/products/product-form";
import { Card, CardContent } from "@/components/ui/card";
import { api, unwrap } from "@/lib/api/client";

export default function NewProductPage() {
  const { isAdmin } = useAuth();
  const router = useRouter();
  const queryClient = useQueryClient();

  if (!isAdmin) return <EmptyState>Only admins can create products.</EmptyState>;

  return (
    <>
      <PageHeader title="New product" description="Add a hijab design, then add its colours." />
      <Card className="max-w-3xl">
        <CardContent>
          <ProductForm
            submitLabel="Create product"
            onCancel={() => router.back()}
            onSubmit={async (values) => {
              const res = await unwrap(api.POST("/products", { body: toCreateBody(values) }));
              await queryClient.invalidateQueries({ queryKey: ["products"] });
              toast.success(`Created ${res.data.name}. Now add its colours.`);
              router.push(`/products/${res.data.id}`);
            }}
          />
        </CardContent>
      </Card>
    </>
  );
}
