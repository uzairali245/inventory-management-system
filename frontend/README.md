# Frontend

Next.js 16 (App Router, TypeScript) dashboard for the Hijab Inventory API: products and colours, barcode scanning (USB scanner or camera), stock movements, reports and user management.

**Stack:** Tailwind CSS v4, shadcn/ui (Base UI), TanStack Query, react-hook-form + zod, Recharts, `@zxing/browser` (camera scanning), JsBarcode (printable labels), and an `openapi-fetch` client typed from the backend's Swagger spec.

## Run locally

```bash
docker compose up -d            # from the repo root: Postgres + API on :8080
make -C backend seed-docker     # demo data
cd frontend
npm install
npm run dev                     # http://localhost:3000
```

Sign in with the **Admin** or **Staff** demo button on the login page.

## How it fits together

- **Same-origin API.** `next.config.ts` rewrites `/api/*` (and `/swagger/*`) to `API_URL` (default `http://localhost:8080`). The browser only talks to the Next.js origin, so the httpOnly refresh cookie is first-party. Rewrites are resolved at build time, so set `API_URL` wherever `next build` runs (for example in Vercel's project settings).
- **Auth.** The access token lives in memory only, never in `localStorage`. On page load the app restores the session from the refresh cookie. API calls that get a 401 refresh once and retry, and concurrent refreshes share one request. The `(app)` route group checks the session in the browser and redirects to `/login?next=…`. A server-side `proxy.ts` can't do this check, because the refresh cookie is scoped to `/api/v1/sessions`.
- **Typed API.** `npm run gen:api` converts `../backend/docs/swagger.json` to OpenAPI 3 and generates `src/lib/api/schema.d.ts`. CI runs `npm run check:api` and fails if the committed types don't match the backend spec.

## Scripts

| Script | What it does |
|---|---|
| `npm run dev` | Dev server on :3000 |
| `npm run build` | Production build |
| `npm run lint` | ESLint |
| `npm run typecheck` | `next typegen` + `tsc --noEmit` |
| `npm run gen:api` | Regenerate API types after backend changes (`make -C ../backend swag` first) |
| `npm run check:api` | Fail if the generated API types are out of date |
