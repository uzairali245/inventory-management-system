# Hijab Inventory Management System

Tracks stock for hijab designs and their colour variants. Each colour has its own barcode, and the system records units received, sold and left, plus when to reorder.

- **backend/**: Go REST API (stdlib `net/http`, pgx, sqlc, JWT), tested with Ginkgo + Gomega
- **frontend/**: Next.js app (coming in milestone 8)

See [PLAN.md](PLAN.md) for the full design and milestones.

## Quick start

```bash
docker compose up --build          # postgres + migrations + api
curl localhost:8080/healthz        # {"status":"ok"}
curl localhost:8080/readyz         # {"status":"ready"}
```

### Backend without Docker

```bash
cd backend
cp .env.example .env
make tools      # ginkgo, migrate, sqlc, swag, mockgen, golangci-lint
make db-up      # postgres only
make run
make test
make help       # all targets
```
