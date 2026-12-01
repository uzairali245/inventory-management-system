package repository_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/uzairali245/inventory-management-system/backend/internal/database"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository/dbgen"
)

// Integration suite for the schema, seed and sqlc queries. Every spec is
// labelled "integration"; BeforeSuite only runs when one of them is selected,
// so `make test` never needs a database.
//
// By default it starts postgres:16 via testcontainers (needs Docker). Set
// TEST_DATABASE_URL to run against an existing, disposable database instead;
// the suite drops and recreates the public schema in it.

func TestRepository(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Repository Suite")
}

var (
	dbURL     string
	pool      *pgxpool.Pool
	q         *dbgen.Queries
	container testcontainers.Container
)

var _ = BeforeSuite(func(ctx SpecContext) {
	dbURL = os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		pg, err := tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("ims_test"),
			tcpostgres.WithUsername("ims"),
			tcpostgres.WithPassword("ims"),
			testcontainers.WithWaitStrategy(
				wait.ForLog("database system is ready to accept connections").
					WithOccurrence(2).WithStartupTimeout(60*time.Second)),
		)
		Expect(err).NotTo(HaveOccurred())
		container = pg
		dbURL, err = pg.ConnectionString(ctx, "sslmode=disable")
		Expect(err).NotTo(HaveOccurred())
	}

	var err error
	pool, err = database.NewPool(ctx, dbURL)
	Expect(err).NotTo(HaveOccurred())

	_, err = pool.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;")
	Expect(err).NotTo(HaveOccurred())
	pool.Reset() // drop cached statement/type info from the old schema

	q = dbgen.New(pool)
}, NodeTimeout(2*time.Minute))

var _ = AfterSuite(func(ctx SpecContext) {
	if pool != nil {
		pool.Close()
	}
	if container != nil {
		Expect(container.Terminate(ctx)).To(Succeed())
	}
})

// backendDir returns the absolute path of the backend/ module root.
func backendDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func newMigrator() *migrate.Migrate {
	src := "file://" + filepath.Join(backendDir(), "db", "migrations")
	u, err := url.Parse(dbURL)
	Expect(err).NotTo(HaveOccurred())
	u.Scheme = "pgx5" // golang-migrate's pgx v5 driver
	m, err := migrate.New(src, u.String())
	Expect(err).NotTo(HaveOccurred())
	return m
}

func migrateUp() {
	m := newMigrator()
	defer func() { _, _ = m.Close() }()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		Fail(fmt.Sprintf("migrate up: %v", err))
	}
}

func migrateDownAll() {
	m := newMigrator()
	defer func() { _, _ = m.Close() }()
	if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		Fail(fmt.Sprintf("migrate down: %v", err))
	}
}

func truncateAll(ctx context.Context) {
	// TRUNCATE bypasses the ledger's row-level append-only trigger.
	_, err := pool.Exec(ctx, `TRUNCATE stock_movements, product_variants, products, categories,
	                          refresh_tokens, users RESTART IDENTITY CASCADE`)
	Expect(err).NotTo(HaveOccurred())
}

func runSeed(ctx context.Context) {
	sql, err := os.ReadFile(filepath.Join(backendDir(), "db", "seed", "seed.sql"))
	Expect(err).NotTo(HaveOccurred())
	conn, err := pool.Acquire(ctx)
	Expect(err).NotTo(HaveOccurred())
	defer conn.Release()
	// Simple protocol so the multi-statement script (with its own BEGIN/COMMIT) runs as-is.
	_, err = conn.Conn().PgConn().Exec(ctx, string(sql)).ReadAll()
	Expect(err).NotTo(HaveOccurred())
}
