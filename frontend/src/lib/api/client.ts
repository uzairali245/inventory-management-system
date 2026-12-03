import createClient from "openapi-fetch";

import type { components, paths } from "./schema";
import { getSession, refreshSession } from "./session";

export type Schemas = components["schemas"];

/** An error response from the API: {"error": {code, message, details}}. */
export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public details?: unknown,
  ) {
    super(message);
    this.name = "ApiError";
  }

  /** Per-field validation messages from a 422, keyed by JSON field name. */
  get fieldErrors(): Record<string, string> {
    if (this.status !== 422 || !this.details || typeof this.details !== "object") return {};
    return this.details as Record<string, string>;
  }
}

const isSessionEndpoint = (url: string) => new URL(url, "http://x").pathname.startsWith("/api/v1/sessions");

/**
 * fetch with the access token attached. On a 401 it refreshes the session
 * once and retries; if that fails the session is cleared and the app's auth
 * guard redirects to /login.
 */
async function authFetch(input: Request): Promise<Response> {
  const retry = input.clone();
  const withToken = (req: Request) => {
    const token = getSession()?.accessToken;
    if (token) req.headers.set("Authorization", `Bearer ${token}`);
    return req;
  };

  const res = await fetch(withToken(input));
  if (res.status !== 401 || isSessionEndpoint(input.url)) return res;

  const refreshed = await refreshSession();
  if (!refreshed) return res;
  return fetch(withToken(retry));
}

export const api = createClient<paths>({ baseUrl: "/api/v1", fetch: authFetch });

type Result<T> = { data?: T; error?: unknown; response: Response };

/** Returns data or throws an ApiError with the server's code and message. */
export async function unwrap<T>(promise: Promise<Result<T>>): Promise<T> {
  const { data, error, response } = await promise;
  if (response.ok) return data as T;
  const e = (error as { error?: { code?: string; message?: string; details?: unknown } } | undefined)?.error;
  throw new ApiError(response.status, e?.code ?? "http_error", e?.message ?? response.statusText, e?.details);
}

/** Human-readable message for any thrown error. */
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error) return err.message;
  return "Something went wrong";
}
