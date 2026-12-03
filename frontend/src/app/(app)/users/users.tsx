"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { z } from "zod";

import { useAuth } from "@/components/auth/auth-provider";
import { Field } from "@/components/common/field";
import { PageHeader } from "@/components/common/page-header";
import { Pagination } from "@/components/common/pagination";
import { EmptyState, ErrorState, TableSkeleton } from "@/components/common/states";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { NativeSelect } from "@/components/ui/native-select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ApiError, api, errorMessage, type Schemas, unwrap } from "@/lib/api/client";
import { updateUser } from "@/lib/api/session";
import { formatDateTime } from "@/lib/format";

type User = Schemas["handler.UserResponse"];

const schema = z.object({
  name: z.string().trim().min(1, "Required").max(100),
  email: z.email("Enter a valid email").max(254),
  role: z.enum(["admin", "staff"]),
  password: z.union([z.literal(""), z.string().min(8, "At least 8 characters").max(72)]),
});
type Values = z.infer<typeof schema>;

function UserDialog({ user, open, onOpenChange, isSelf }: { user: User | null; open: boolean; onOpenChange: (o: boolean) => void; isSelf: boolean }) {
  const queryClient = useQueryClient();
  const editing = !!user;
  const {
    register,
    handleSubmit,
    setError,
    reset,
    formState: { errors, isSubmitting, dirtyFields },
  } = useForm<Values>({
    resolver: zodResolver(
      editing ? schema : schema.extend({ password: z.string().min(8, "At least 8 characters").max(72) }),
    ),
    values: { name: user?.name ?? "", email: user?.email ?? "", role: user?.role ?? "staff", password: "" },
  });

  const submit = handleSubmit(async (v) => {
    try {
      if (editing) {
        const body: Schemas["handler.UpdateUserRequest"] = {};
        if (dirtyFields.name) body.name = v.name;
        if (dirtyFields.email) body.email = v.email;
        if (dirtyFields.role) body.role = v.role;
        if (v.password) body.password = v.password;
        const res = await unwrap(api.PATCH("/users/{id}", { params: { path: { id: user.id } }, body }));
        if (isSelf) updateUser(res.data);
        toast.success(`Updated ${res.data.name}`);
      } else {
        const res = await unwrap(api.POST("/users", { body: v }));
        toast.success(`Created ${res.data.name}`);
      }
      await queryClient.invalidateQueries({ queryKey: ["users"] });
      reset();
      onOpenChange(false);
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.code === "email_taken") return setError("email", { message: err.message });
        if (err.status === 422) {
          for (const [f, m] of Object.entries(err.fieldErrors)) setError(f as keyof Values, { message: m });
          return;
        }
      }
      setError("root", { message: errorMessage(err) });
    }
  });

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{editing ? `Edit ${user.name}` : "New user"}</DialogTitle>
          {editing && <DialogDescription>Changing the password or role signs this user out everywhere.</DialogDescription>}
        </DialogHeader>
        <form id="user-form" onSubmit={submit} className="space-y-4" noValidate>
          <Field id="u-name" label="Name" error={errors.name?.message}>
            <Input id="u-name" {...register("name")} />
          </Field>
          <Field id="u-email" label="Email" error={errors.email?.message}>
            <Input id="u-email" type="email" autoComplete="off" {...register("email")} />
          </Field>
          <Field id="u-role" label="Role" hint={isSelf ? "You can't change your own role" : undefined} error={errors.role?.message}>
            <NativeSelect id="u-role" disabled={isSelf} {...register("role")}>
              <option value="staff">Staff: sell, return, restock</option>
              <option value="admin">Admin: everything</option>
            </NativeSelect>
          </Field>
          <Field id="u-password" label={editing ? "New password (optional)" : "Password"} error={errors.password?.message}>
            <Input id="u-password" type="password" autoComplete="new-password" {...register("password")} />
          </Field>
          {errors.root && <p className="text-sm text-destructive">{errors.root.message}</p>}
        </form>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button type="submit" form="user-form" disabled={isSubmitting}>
            {isSubmitting ? "Saving…" : editing ? "Save" : "Create user"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

export function Users() {
  const { isAdmin, session } = useAuth();
  const queryClient = useQueryClient();
  const [page, setPage] = useState(1);
  const [dialog, setDialog] = useState<{ open: boolean; user: User | null }>({ open: false, user: null });

  const users = useQuery({
    queryKey: ["users", page],
    queryFn: () => unwrap(api.GET("/users", { params: { query: { page, limit: 20 } } })),
    placeholderData: keepPreviousData,
    enabled: isAdmin,
  });

  const remove = useMutation({
    mutationFn: (u: User) => unwrap(api.DELETE("/users/{id}", { params: { path: { id: u.id } } })),
    onSuccess: () => {
      toast.success("User deleted. Their stock history is kept.");
      void queryClient.invalidateQueries({ queryKey: ["users"] });
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  if (!isAdmin) return <EmptyState>Only admins can manage users.</EmptyState>;

  return (
    <>
      <PageHeader
        title="Users"
        description="Staff can sell, return and restock. Admins can do everything."
        actions={
          <Button onClick={() => setDialog({ open: true, user: null })}>
            <Plus className="size-4" /> New user
          </Button>
        }
      />
      {users.isPending ? (
        <TableSkeleton />
      ) : users.isError ? (
        <ErrorState error={users.error} />
      ) : (
        <>
          <div className="overflow-x-auto rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Name</TableHead>
                  <TableHead>Role</TableHead>
                  <TableHead className="hidden md:table-cell">Created</TableHead>
                  <TableHead className="w-24" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {users.data.data.map((u) => {
                  const self = u.id === session?.user.id;
                  return (
                    <TableRow key={u.id}>
                      <TableCell>
                        <span className="block font-medium">
                          {u.name} {self && <span className="text-xs text-muted-foreground">(you)</span>}
                        </span>
                        <span className="block text-xs text-muted-foreground">{u.email}</span>
                      </TableCell>
                      <TableCell>
                        <Badge variant={u.role === "admin" ? "default" : "secondary"} className="capitalize">
                          {u.role}
                        </Badge>
                      </TableCell>
                      <TableCell className="hidden text-muted-foreground md:table-cell">{formatDateTime(u.created_at)}</TableCell>
                      <TableCell>
                        <div className="flex justify-end gap-1">
                          <Button variant="ghost" size="icon" aria-label={`Edit ${u.name}`} onClick={() => setDialog({ open: true, user: u })}>
                            <Pencil className="size-4" />
                          </Button>
                          {!self && (
                            <Button
                              variant="ghost"
                              size="icon"
                              aria-label={`Delete ${u.name}`}
                              className="text-destructive"
                              disabled={remove.isPending}
                              onClick={() => confirm(`Delete ${u.name}? Their stock history is kept.`) && remove.mutate(u)}
                            >
                              <Trash2 className="size-4" />
                            </Button>
                          )}
                        </div>
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          </div>
          <Pagination meta={users.data.meta} onPage={setPage} />
        </>
      )}
      <UserDialog
        user={dialog.user}
        open={dialog.open}
        isSelf={dialog.user?.id === session?.user.id}
        onOpenChange={(open) => setDialog((d) => ({ ...d, open }))}
      />
    </>
  );
}
