# Inventory Management System

Tracks stock for hijab designs and their colour variants. Each colour has its own barcode, and the system records units received, sold and left, plus when to reorder.

- **backend/**: Go REST API (stdlib `net/http`, pgx, sqlc, JWT), tested with Ginkgo + Gomega
- **frontend/**: Next.js app (coming in milestone 8)

See [PLAN.md](PLAN.md) for the full design and milestones.

## Quick start

```bash
docker compose up --build              # postgres + migrations + api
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
make help                 # all targets
```

## Data model

- **products**: a hijab design (material, style, size, base and cost price)
- **product_variants**: one colour of a design, with its own SKU, EAN-13 barcode, units left and reorder level
- **stock_movements**: an append-only ledger (restock, sale, return, adjustment, damaged). The database rejects edits and deletes, and enforces the sign of each type.
- **variant_stock_summary** (view): received, sold (net of returns), returned, damaged, left, revenue and stock value per colour
