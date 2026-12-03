"use client";

import { BarChart3, History, LogOut, Package, ScanBarcode, Users } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";

import { useAuth } from "@/components/auth/auth-provider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

const NAV = [
  { href: "/dashboard", label: "Dashboard", icon: BarChart3 },
  { href: "/products", label: "Products", icon: Package },
  { href: "/scan", label: "Scan", icon: ScanBarcode },
  { href: "/movements", label: "Movements", icon: History },
  { href: "/users", label: "Users", icon: Users, adminOnly: true },
];

export function AppShell({ children }: { children: React.ReactNode }) {
  const { session, isAdmin, logout } = useAuth();
  const pathname = usePathname();
  const router = useRouter();
  const items = NAV.filter((n) => !n.adminOnly || isAdmin);

  const onLogout = async () => {
    await logout();
    router.replace("/login");
  };

  const link = (n: (typeof NAV)[number], compact = false) => {
    const active = pathname === n.href || pathname.startsWith(`${n.href}/`);
    return (
      <Link
        key={n.href}
        href={n.href}
        aria-current={active ? "page" : undefined}
        className={cn(
          "flex items-center gap-2 rounded-md px-3 py-2 text-sm font-medium transition-colors",
          active ? "bg-primary text-primary-foreground" : "text-muted-foreground hover:bg-muted hover:text-foreground",
          compact && "shrink-0 px-2.5",
        )}
      >
        <n.icon className="size-4" aria-hidden />
        {n.label}
      </Link>
    );
  };

  return (
    <div className="flex min-h-screen flex-col md:flex-row">
      {/* Desktop sidebar */}
      <aside className="sticky top-0 hidden h-screen w-56 shrink-0 flex-col overflow-y-auto border-r bg-muted/30 p-4 md:flex print:hidden">
        <Link href="/dashboard" className="mb-6 px-3 text-lg font-semibold">
          Hijab Inventory
        </Link>
        <nav className="flex flex-1 flex-col gap-1">{items.map((n) => link(n))}</nav>
        <div className="mt-4 space-y-2 border-t pt-4">
          <div className="px-3">
            <p className="truncate text-sm font-medium">{session?.user.name}</p>
            <Badge variant={isAdmin ? "default" : "secondary"} className="mt-1 capitalize">
              {session?.user.role}
            </Badge>
          </div>
          <Button variant="ghost" className="w-full justify-start" onClick={onLogout}>
            <LogOut className="size-4" aria-hidden /> Sign out
          </Button>
        </div>
      </aside>

      {/* Mobile top bar */}
      <header className="border-b md:hidden print:hidden">
        <div className="flex items-center justify-between px-4 py-3">
          <span className="font-semibold">Hijab Inventory</span>
          <Button variant="ghost" size="sm" onClick={onLogout} aria-label="Sign out">
            <LogOut className="size-4" />
          </Button>
        </div>
        <nav className="flex gap-1 overflow-x-auto px-2 pb-2">{items.map((n) => link(n, true))}</nav>
      </header>

      <main className="min-w-0 flex-1 p-4 md:p-8 print:p-0">{children}</main>
    </div>
  );
}
