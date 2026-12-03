// In-memory session store. The access token is never written to
// localStorage/sessionStorage (XSS can't steal what isn't persisted); a page
// reload restores the session from the httpOnly refresh cookie instead.

import type { components } from "./schema";

export type User = components["schemas"]["handler.UserResponse"];
type SessionResponse = components["schemas"]["handler.SessionResponse"];

export type Session = {
  accessToken: string;
  expiresAt: number; // epoch ms
  user: User;
};

let session: Session | null = null;
const listeners = new Set<() => void>();
let refreshTimer: ReturnType<typeof setTimeout> | undefined;
let inflightRefresh: Promise<Session | null> | null = null;

export function getSession(): Session | null {
  return session;
}

export function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

function setSession(next: Session | null) {
  session = next;
  clearTimeout(refreshTimer);
  if (next) {
    // Renew a minute before the access token expires.
    const delay = Math.max(next.expiresAt - Date.now() - 60_000, 5_000);
    refreshTimer = setTimeout(() => void refreshSession(), delay);
  }
  listeners.forEach((l) => l());
}

export function sessionFromResponse(body: { data: SessionResponse }): Session {
  return {
    accessToken: body.data.access_token,
    expiresAt: Date.now() + body.data.expires_in * 1000,
    user: body.data.user,
  };
}

export function startSession(body: { data: SessionResponse }) {
  setSession(sessionFromResponse(body));
}

export function updateUser(user: User) {
  if (session) setSession({ ...session, user });
}

export function clearSession() {
  setSession(null);
}

/**
 * Rotates the refresh cookie for a new access token. Concurrent callers share
 * one request: rotation invalidates the old refresh token, so two parallel
 * refreshes would trip the server's reuse detection and end the session.
 */
export function refreshSession(): Promise<Session | null> {
  inflightRefresh ??= (async () => {
    try {
      const res = await fetch("/api/v1/sessions/refresh", { method: "POST", credentials: "same-origin" });
      if (!res.ok) {
        setSession(null);
        return null;
      }
      const next = sessionFromResponse(await res.json());
      setSession(next);
      return next;
    } catch {
      setSession(null);
      return null;
    } finally {
      inflightRefresh = null;
    }
  })();
  return inflightRefresh;
}
