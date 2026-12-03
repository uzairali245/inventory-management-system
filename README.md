# Inventory Management System

Tracks stock for hijab designs and their colour variants. Each colour has its own barcode, and the system records units received, sold and left, plus when to reorder.

- **backend/**: Go REST API (stdlib `net/http`, pgx, sqlc, JWT), tested with Ginkgo + Gomega
- **frontend/**: Next.js 16 dashboard: products and colours, barcode scanning, stock history, reports and users (see [frontend/README.md](frontend/README.md))

See [PLAN.md](PLAN.md) for the full design and milestones.

## Quick start

```bash
docker compose up --build              # postgres + migrations + api
cd frontend && npm install && npm run dev   # http://localhost:3000
make -C backend seed-docker            # demo data (6 hijab designs, 34 colours, ~6 weeks of sales)
curl localhost:8080/healthz            # {"status":"ok"}
curl localhost:8080/readyz             # {"status":"ready"}
```

Demo logins (seed data, development only):

| Email | Password | Role |
|---|---|---|
| admin@example.com | Admin123! | admin |
| staff@example.com | Staff123! | staff |

### Backend without Docker

```bash
cd backend
cp .env.example .env
make tools      # ginkgo, migrate, sqlc, swag, mockgen, golangci-lint
make db-up      # postgres only
make migrate-up
make seed
make run
make test                 # unit specs, no database needed
make test-integration     # schema/query specs (Docker, or TEST_DATABASE_URL)
make swag                 # regenerate the Swagger docs after changing a handler
make help                 # all targets
```

### Stock movements

The ledger is append-only: movements are created and read, never edited or deleted. Corrections are new `adjustment` movements.

| Method | Path | Notes |
|---|---|---|
| POST | `/movements` | `{"variant_id" or "barcode", "type", "quantity", "unit_price"?, "note"?}`. `quantity` is a positive number of units (signed for `adjustment`). Staff can record `sale`, `return` and `restock`; `adjustment` and `damaged` are admin-only. Sales and returns default to the colour's current price. Returns the movement and the colour's new `units_left`. |
| GET | `/movements` | `?variant_id=`, `product_id`, `type`, `from`, `to` (date or RFC 3339; a plain `to` date includes that day), `page`, `limit`. Newest first. |
| GET | `/movements/{id}` | |
| GET | `/variants/{id}/movements` | One colour's history. |

Scan and sell: `POST /movements {"barcode": "5012345000015", "type": "sale", "quantity": 1}`.

Each movement locks its colour's row for the duration of the transaction, so simultaneous sales queue up and can't oversell. A sale larger than the stock on hand returns `409 insufficient_stock` with `available` and `requested`. A return larger than the units sold returns `409 return_exceeds_sales`.

### Reports

Read-only; any logged-in user. Units sold and revenue are net of returns.

| Method | Path | Notes |
|---|---|---|
| GET | `/reports/summary` | Colours, units in stock, retail value, low-stock and out-of-stock counts (active products), units sold and revenue over the last 7 and 30 days. `stock_value` (at cost) is admin-only. |
| GET | `/reports/low-stock` | Colours at or below their reorder level, most urgent first, with reorder advice: `avg_daily_sales` (last 30 days), `days_of_cover` (units left ÷ daily sales; `null` if nothing sold) and `suggested_order_qty` (30 days of demand + reorder level − units left, minimum 1). |
| GET | `/reports/top-sellers` | `?period=7d\|30d\|90d\|365d` (default 30d), `group_by=product\|colour` (default product), `limit` (1–50, default 10). |
| GET | `/reports/sales-by-day` | `?period=` as above. One zero-filled row per UTC day, ending today, for the sales chart. |

## Data model

- **products**: a hijab design (material, style, size, base and cost price)
- **product_variants**: one colour of a design, with its own SKU, EAN-13 barcode, units left and reorder level
- **stock_movements**: an append-only ledger (restock, sale, return, adjustment, damaged). The database rejects edits and deletes, and enforces the sign of each type.
- **variant_stock_summary** (view): received, sold (net of returns), returned, damaged, left, revenue and stock value per colour

## API

**Interactive docs:** http://localhost:8080/swagger/index.html. Run `POST /sessions` with the pre-filled demo login, copy `access_token`, click **Authorize** and enter `Bearer <access_token>`. The spec is generated from handler annotations (`make swag`), committed in `backend/docs/`, and CI fails if it is out of date. `/healthz` and `/readyz` are not in the spec.

Base path: `/api/v1`. Responses use `{"data": ...}`; errors use `{"error": {"code", "message", "details"}}`.

### Auth

| Method | Path | Access | Notes |
|---|---|---|---|
| POST | `/sessions` | public | Log in. Returns a 15-min JWT access token; sets the refresh token as an httpOnly cookie (7 days). |
| POST | `/sessions/refresh` | refresh cookie | Rotates the refresh token. Replaying an old one revokes all of that user's sessions. |
| DELETE | `/sessions/current` | refresh cookie | Log out. |
| GET | `/users/me` | any user | The current user. |
| GET, POST | `/users` | admin | List (`?page=&limit=`) / create users. |
| GET, PATCH, DELETE | `/users/{id}` | admin | Admins can't change their own role or delete themselves. Password or role changes end that user's sessions. |

Send the access token as `Authorization: Bearer <token>`.

### Catalogue

Reads are open to any logged-in user; writes are admin-only. Money is a string with two decimals (`"12.99"`). Cost price and stock value are only shown to admins.

| Method | Path | Notes |
|---|---|---|
| GET, POST | `/categories` | |
| PATCH, DELETE | `/categories/{id}` | Deleting a category leaves its products uncategorised. |
| GET | `/products` | `?search=` (typo-tolerant), `material`, `style`, `category_id`, `low_stock=true`, `status=active\|archived\|all`, `sort=name\|-name\|created_at\|-created_at\|base_price\|-base_price`, `page`, `limit`. Each row includes its colour swatches. |
| POST | `/products` | |
| GET | `/products/{id}` | Includes every colour's received / sold / returned / damaged / left and revenue. |
| PATCH | `/products/{id}` | Partial update; `null` clears `category_id`, `length_cm`, `width_cm`, `image_url`. `{"is_active": true}` restores an archived product. |
| DELETE | `/products/{id}` | Archives (soft delete). |
| GET, POST | `/products/{id}/variants` | A product's colours. Omit `barcode` to generate an in-store EAN-13 (`200…`); 13-digit barcodes must have a valid check digit. |
| GET | `/variants` | `?barcode=` (scan lookup), `sku`, `colour`, `product_id`, `low_stock=true`. |
| GET, PATCH, DELETE | `/variants/{id}` | `null` clears `price_override`. A colour with stock history can't be deleted (409 `variant_has_history`). |

```bash
curl -s -c cookies.txt -X POST localhost:8080/api/v1/sessions \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@example.com","password":"Admin123!"}'
```
