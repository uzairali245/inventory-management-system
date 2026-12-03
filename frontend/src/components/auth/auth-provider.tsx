"use client";

import { useQueryClient } from "@tanstack/react-query";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, useSyncExternalStore } from "react";

import { ApiError, api, unwrap } from "@/lib/api/client";
import { clearSession, getSession, refreshSession, startSession, subscribe, type Session } from "@/lib/api/session";

type AuthStatus = "loading" | "authenticated" | "unauthenticated";

type AuthContextValue = {
  status: AuthStatus;
  session: Session | null;
  isAdmin: boolean;
  login: (email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
};

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const queryClient = useQueryClient();
  const session = useSyncExternalStore(subscribe, getSession, () => null);
  const [restored, setRestored] = useState(false);

  // On first load, try to restore the session from the httpOnly refresh cookie.
  useEffect(() => {
    void refreshSession().finally(() => setRestored(true));
  }, []);

  const login = useCallback(async (email: string, password: string) => {
    const body = await unwrap(api.POST("/sessions", { body: { email, password } }));
    startSession(body);
  }, []);

  const logout = useCallback(async () => {
    try {
      await unwrap(api.DELETE("/sessions/current"));
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
    } finally {
      clearSession();
      queryClient.clear();
    }
  }, [queryClient]);

  const value = useMemo<AuthContextValue>(() => {
    const status: AuthStatus = session ? "authenticated" : restored ? "unauthenticated" : "loading";
    return { status, session, isAdmin: session?.user.role === "admin", login, logout };
  }, [session, restored, login, logout]);

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used within AuthProvider");
  return ctx;
}
