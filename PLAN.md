# Hijab Inventory Management System — Plan

## Context
Greenfield project (empty folder). Goal: a portfolio-grade, production-style system for tracking hijab stock:
- **Backend:** REST API in Go + PostgreSQL, JWT auth, Docker, unit tests, Swagger docs.
- **Frontend:** Next.js app, deployed on Vercel.
- **Domain:** every product is a hijab that comes in colours; each colour has its own barcode and stock. We need to know units received, units sold, units left, and when to reorder.

Vercel hosts the Next.js frontend well, but not a long-running Go container + Postgres. So: **frontend → Vercel**, **Go API (Docker) → Fly.io / Render / Railway**, **Postgres → Neon** (free tier, serverless Postgres). All three have free/cheap tiers.

---

## 1. Repo layout (monorepo)
```
inventory-management-system/
├── backend/
│   ├── cmd/api/main.go            # wiring: config, db pool, router, server
│   ├── internal/
│   │   ├── config/                # env parsing (caarlos0/env)
│   │   ├── domain/                # structs + domain errors (Product, Variant, Movement, User)
│   │   ├── repository/            # Postgres access (sqlc-generated + thin wrappers), interfaces
│   │   ├── service/               # business logic (stock rules, auth) — unit tested with mocks
│   │   ├── handler/               # HTTP handlers, request/response DTOs, swag annotations
│   │   ├── router/                # builds the stdlib http.ServeMux, registers all routes
│   │   ├── middleware/            # func(http.Handler) http.Handler: JWT auth, role check, request-id, logging, recover, CORS
│   │   ├── httpx/                 # tiny helpers: WriteJSON, DecodeJSON, WriteError, Chain()
│   │   └── auth/                  # JWT issue/verify, bcrypt helpers
│   ├── db/
│   │   ├── migrations/            # golang-migrate .up/.down.sql
│   │   ├── queries/               # sqlc .sql query files
│   │   └── seed/                  # seed.sql (demo hijabs + admin user)
│   ├── docs/                      # swag-generated swagger.json/yaml
│   ├── Dockerfile                 # multi-stage → distroless/static
│   ├── Makefile                   # run, test, migrate, sqlc, swag, lint
│   └── sqlc.yaml
├── frontend/                      # Next.js (App Router, TS)
├── docker-compose.yml             # postgres + api (+ migrate) for local dev
└── .github/workflows/ci.yml
```

## 2. Backend stack
| Concern | Choice |
|---|---|
| Router | stdlib `net/http` only — Go 1.22+ `http.ServeMux` with method + path-param patterns (`mux.HandleFunc("GET /api/v1/products/{id}", h.Get)`, `r.PathValue("id")`); middleware as plain `func(http.Handler) http.Handler` chained by a small `Chain()` helper; route groups via sub-muxes wrapped in auth middleware |
| DB driver | `jackc/pgx/v5` + `pgxpool` |
| Queries | `sqlc` (type-safe generated code from SQL) |
| Migrations | `golang-migrate` |
| Auth | `golang-jwt/jwt/v5`, `bcrypt` |
| Validation | `go-playground/validator` |
| Logging | stdlib `log/slog` (JSON) |
| Swagger | `swaggo/swag` + `http-swagger` at `/swagger/*` |
| Tests | **Ginkgo v2 + Gomega** (BDD specs, one `*_suite_test.go` per package), `httptest` for handlers, `go.uber.org/mock` (`mockgen`) for repository interfaces; integration suite via `testcontainers-go` (postgres), run with `ginkgo --label-filter=integration` |
| Lint | `golangci-lint` |

## 3. Data model (hijab-specific)
A **product** is a hijab design (e.g. "Premium Chiffon Square"); a **variant** is one colour of it with its own barcode and stock.

```
users            id, email (unique), password_hash, name, role ('admin'|'staff'), created_at
refresh_tokens   id, user_id, token_hash, expires_at, revoked_at

categories       id, name                          -- e.g. Everyday, Occasion, Sport, Underscarf
products         id, name, description, category_id,
                 material  ('chiffon','jersey','modal','silk','cotton','crepe','satin', ...)
                 style     ('square','rectangle','instant','underscarf','khimar', ...)
                 length_cm, width_cm,
                 base_price (numeric 10,2), cost_price,
                 image_url, is_active, created_at, updated_at

product_variants id, product_id (FK),
                 colour_name ('Dusty Rose'), colour_hex ('#D8A7A7'),
                 sku (unique, e.g. CHF-SQ-DROSE),
                 barcode (unique, EAN-13/Code128),
                 price_override (nullable),
                 quantity_on_hand int CHECK (>= 0),    -- = "units left"
                 reorder_level int default 5,          -- low-stock threshold
                 created_at, updated_at

stock_movements  id, variant_id (FK), user_id (FK),
                 type ('restock','sale','return','adjustment','damaged'),
                 quantity int (signed: +in / −out),
                 unit_price (for sales), note, created_at
```
- **Units left** = `quantity_on_hand` (cached, updated in the *same transaction* as each movement, with `SELECT … FOR UPDATE` to prevent overselling).
- **Units sold** = `−SUM(quantity) WHERE type='sale'` minus returns — derived from the ledger, so history is auditable.
- **Total received** = `SUM(quantity) WHERE type='restock'`.
- A view `variant_stock_summary` exposes received / sold / left / revenue per variant for the API + dashboard.
- Indexes: `barcode`, `sku`, `stock_movements(variant_id, created_at)`, `products(name)` trigram for search.

## 4. API (v1, all under `/api/v1`) — RESTful

**Conventions**
- Resources are **plural nouns**, no verbs in paths; the HTTP method is the action. Nesting max one level (`/products/{id}/variants`), everything else is a top-level collection filtered by query params.
- Methods: `GET` read · `POST` create (→ `201 Created` + `Location` header + body) · `PATCH` partial update (→ `200`) · `PUT` full replace (not needed in v1) · `DELETE` (→ `204 No Content`).
- Status codes: `400` malformed JSON · `422` validation failed · `401` no/invalid token · `403` wrong role · `404` not found · `409` conflict (duplicate barcode/SKU, insufficient stock) · `500` unexpected.
- Collections return `{ "data": [...], "meta": { "page", "limit", "total" } }`; single resources return `{ "data": {...} }`. Pagination `?page=&limit=`, sorting `?sort=-created_at,name`, filtering by field names.
- Errors: `{ "error": { "code": "insufficient_stock", "message": "...", "details": {...} } }`.
- Stock movements are an **append-only ledger**: create + read only, no `PATCH`/`DELETE` (corrections are new `adjustment` movements).
- Versioned via path prefix `/api/v1`. JSON field names `snake_case`.

**Auth** (modelled as resources)
- `POST /sessions` — log in (creates a session: returns access token, sets refresh cookie) → `201`
- `POST /sessions/refresh` — rotate refresh token (accepted pragmatic exception; common convention)
- `DELETE /sessions/current` — log out → `204`
- `GET /users/me` — current user
- Access token: JWT, 15 min, `Authorization: Bearer`. Refresh token: opaque, 7 days, httpOnly cookie, stored hashed, rotated on use.

**Users** (admin)
- `GET /users` · `POST /users` · `GET /users/{id}` · `PATCH /users/{id}` · `DELETE /users/{id}`

**Categories**
- `GET /categories` · `POST /categories` · `PATCH /categories/{id}` · `DELETE /categories/{id}`

**Products** (a hijab design)
- `GET /products?search=&material=&style=&category_id=&low_stock=true&page=&limit=&sort=`
- `POST /products` · `GET /products/{id}` (embeds variants + stock summary) · `PATCH /products/{id}` · `DELETE /products/{id}` (soft delete)

**Variants** (a colour of a hijab)
- `GET /products/{id}/variants` · `POST /products/{id}/variants` — create in parent context
- `GET /variants?barcode=&sku=&colour=&low_stock=true` — top-level collection; **barcode scan = `GET /variants?barcode=5012345678900`** (returns 0 or 1 item)
- `GET /variants/{id}` · `PATCH /variants/{id}` · `DELETE /variants/{id}`

**Stock movements** (restock / sale / return / adjustment / damaged)
- `POST /movements` `{ "variant_id" | "barcode", "type": "sale", "quantity": 2, "unit_price"?, "note"? }` → `201`; the scan page posts with `barcode` directly, so "scan & sell" is just creating a sale movement. Returns `409` if it would oversell.
- `GET /movements?variant_id=&product_id=&type=&from=&to=&page=&limit=` · `GET /movements/{id}`
- `GET /variants/{id}/movements` — convenience nested read for a single colour's history

**Reports** (read-only, computed resources)
- `GET /reports/summary` — SKUs, units in stock, stock value, units sold (7/30d), revenue
- `GET /reports/low-stock` — variants at/below reorder level
- `GET /reports/top-sellers?period=30d&group_by=product|colour`

**Ops (unversioned):** `GET /healthz`, `GET /readyz`, `GET /swagger/index.html`

**Roles:** `staff` — all `GET`s, `POST /movements` of type sale/return/restock. `admin` — everything, incl. products/variants/categories/users CRUD and `adjustment`/`damaged` movements.

**Stdlib mux registration example**
```go
mux.Handle("GET /api/v1/products",            staff(h.ListProducts))
mux.Handle("POST /api/v1/products",           admin(h.CreateProduct))
mux.Handle("GET /api/v1/products/{id}",       staff(h.GetProduct))
mux.Handle("PATCH /api/v1/products/{id}",     admin(h.UpdateProduct))
mux.Handle("DELETE /api/v1/products/{id}",    admin(h.DeleteProduct))
mux.Handle("POST /api/v1/movements",          staff(h.CreateMovement))
```
(Go 1.22 mux returns `405 Method Not Allowed` with an `Allow` header automatically for wrong methods.)

## 5. Testing strategy (Ginkgo v2 + Gomega)
- Bootstrap each package with `ginkgo bootstrap` → `service_suite_test.go`, then `ginkgo generate stock` etc. Specs use `Describe` / `Context` / `It`, `BeforeEach` for fresh mocks, `DescribeTable` + `Entry` for validation cases.
- **Service specs** (bulk of coverage), repos mocked with `mockgen`:
  `Describe("StockService") → Context("when selling more than on-hand") → It("returns ErrInsufficientStock")`; also returns increase stock, adjustments need admin, price-override fallback, password hashing, token expiry/rotation.
- **Handler specs** with `httptest.NewRecorder` against the real `ServeMux`: validation errors, 401/403, JSON shapes (Gomega `MatchJSON`, `HaveHTTPStatus`).
- **Middleware specs**: valid / expired / tampered JWT, role gate.
- **Integration specs** labelled `Label("integration")`: `BeforeSuite` starts Postgres via `testcontainers-go` + runs migrations, `AfterSuite` tears down; concurrent scan-sells (goroutines + `Eventually`) must not oversell.
- `make test` → `ginkgo -r --label-filter='!integration' --cover --race`; `make test-integration` → `ginkgo -r --label-filter=integration`. Target ≥ 70% coverage on `service` + `handler`.

## 6. Docker & local dev
- `backend/Dockerfile`: `golang:1.23-alpine` builder → `gcr.io/distroless/static` runtime, non-root, ~15 MB image.
- `docker-compose.yml`: `postgres:16` (volume + healthcheck), `migrate` one-shot service, `api` (depends on healthy db), optional `adminer`.
- `.env.example`: `DATABASE_URL`, `JWT_SECRET`, `ACCESS_TOKEN_TTL`, `REFRESH_TOKEN_TTL`, `CORS_ORIGINS`, `PORT`.
- `docker compose up` → API at `localhost:8080`, Swagger at `/swagger/index.html`.

## 7. Frontend (Next.js)
**Stack:** Next.js 15 App Router + TypeScript, Tailwind + shadcn/ui, TanStack Query, react-hook-form + zod, Recharts, `@zxing/browser` (camera barcode scanning), `JsBarcode` (printable labels), types generated from Swagger via `openapi-typescript`.

**Auth approach:** Next.js `rewrites` proxy `/api/*` → Go API, so the refresh cookie is first-party on the Vercel domain (avoids cross-site cookie issues). Access token held in memory; `middleware.ts` redirects unauthenticated users to `/login`.

**Pages**
- `/login`
- `/dashboard` — KPI cards (units in stock, stock value, sold this week, revenue), sales-over-time chart, low-stock list, top colours
- `/products` — searchable/filterable table (material, style, category, low stock), colour swatch chips per row
- `/products/new`, `/products/[id]` — details + **variant grid by colour** (swatch, SKU, barcode, received / sold / left, reorder level), inline restock, print barcode labels
- `/scan` — POS-style page: USB scanner (keyboard input) or phone camera → shows hijab + colour → Sell / Restock / Return
- `/movements` — filterable stock history
- `/users` — admin user management

## 8. Deployment
- **DB:** Neon Postgres (copy connection string; run migrations from CI or a release command).
- **API:** Fly.io (`fly launch` from `backend/Dockerfile`, secrets via `fly secrets set`, release command runs migrations). Render/Railway work identically if preferred.
- **Frontend:** Vercel, root directory `frontend/`, env `API_URL=https://<api>.fly.dev`. `CORS_ORIGINS` on API set to the Vercel domain.
- **CI (GitHub Actions):** backend — `golangci-lint`, `ginkgo -r` unit + integration suites, `docker build`; frontend — `lint`, `tsc --noEmit`, `next build`. Vercel auto-deploys on push; Fly deploy on `main` via `flyctl deploy`.

## 9. Build order (milestones)
1. **Scaffold** — monorepo, Go module, compose with Postgres, `/healthz`, Makefile, CI skeleton.
2. **Schema** — migrations for all tables + view, sqlc queries, seed data (5 hijab designs × ~6 colours).
3. **Auth** — users, bcrypt, JWT access + refresh rotation, middleware, role gate, tests.
4. **Products & variants CRUD** — service + handlers + validation + pagination/filtering, tests.
5. **Stock movements** — transactional restock/sell/return/adjust, barcode lookup, scan-sell, oversell protection, tests incl. concurrency integration test.
6. **Reports** endpoints.
7. **Swagger** annotations everywhere; `make swag`; verify UI.
8. **Frontend** — scaffold, auth flow, products + variant grid, scan page, dashboard, movements, users.
9. **Deploy** — Neon → Fly → Vercel, wire env vars/CORS, smoke test.
10. **Polish** — README with architecture diagram, screenshots, Swagger link, demo credentials.

## 10. Verification
- `make test` (Ginkgo unit specs) and `make test-integration` pass; coverage report generated.
- `docker compose up` → `curl localhost:8080/healthz` OK; Swagger UI loads and "Authorize" with a login token works.
- Manual flow via Swagger/curl: login → create product → add 3 colour variants → `POST /movements` restock 20 → `GET /variants?barcode=…` → `POST /movements` sale 3 by barcode → summary shows received 20 / sold 3 / left 17; selling more than on-hand returns 409; wrong method returns 405.
- Frontend locally against compose API: login, create hijab + colours, scan a barcode on `/scan`, dashboard numbers update.
- After deploy: same smoke test on the Vercel URL.

## Defaults assumed (easy to change)
- Single shop/location (no multi-warehouse); no supplier/purchase-order module in v1.
- Sales are recorded as stock movements (no full order/checkout/customer module).
- Currency: single (e.g. GBP), stored as `numeric(10,2)`.
