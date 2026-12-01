// Package testdb provides a throwaway, migrated Postgres for integration specs.
//
// By default it starts postgres:16 with testcontainers (needs Docker). If
// TEST_DATABASE_URL is set it uses that database instead and DROPS its public
// schema first, so only point it at a disposable database.
package testdb

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // pgx5:// driver
	_ "github.com/golang-migrate/migrate/v4/source/file"     // file:// source
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/uzairali245/inventory-management-system/backend/internal/database"
)

// DB is a running test database.
type DB struct {
	URL       string
	Pool      *pgxpool.Pool
	container testcontainers.Container
}

// Start launches (or connects to) a database with an empty public schema.
func Start(ctx context.Context) (*DB, error) {
	db := &DB{URL: os.Getenv("TEST_DATABASE_URL")}
	if db.URL == "" {
		pg, err := tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("ims_test"),
			tcpostgres.WithUsername("ims"),
			tcpostgres.WithPassword("ims"),
			testcontainers.WithWaitStrategy(
				wait.ForLog("database system is ready to accept connections").
					WithOccurrence(2).WithStartupTimeout(60*time.Second)),
		)
		if err != nil {
			return nil, fmt.Errorf("start postgres container: %w", err)
		}
		db.container = pg
		if db.URL, err = pg.ConnectionString(ctx, "sslmode=disable"); err != nil {
			return nil, err
		}
	}

	pool, err := database.NewPool(ctx, db.URL)
	if err != nil {
		return nil, err
	}
	db.Pool = pool
	if _, err := pool.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		return nil, fmt.Errorf("reset schema: %w", err)
	}
	pool.Reset() // forget cached type info from the old schema
	return db, nil
}

// Stop closes the pool and removes the container, if any.
func (db *DB) Stop(ctx context.Context) error {
	if db.Pool != nil {
		db.Pool.Close()
	}
	if db.container != nil {
		return db.container.Terminate(ctx)
	}
	return nil
}

// BackendDir is the absolute path of the backend module root.
func BackendDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func (db *DB) migrator() (*migrate.Migrate, error) {
	u, err := url.Parse(db.URL)
	if err != nil {
		return nil, err
	}
	u.Scheme = "pgx5"
	return migrate.New("file://"+filepath.Join(BackendDir(), "db", "migrations"), u.String())
}

// MigrateUp applies all migrations.
func (db *DB) MigrateUp() error {
	m, err := db.migrator()
	if err != nil {
		return err
	}
	defer func() { _, _ = m.Close() }()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate up: %w", err)
	}
	db.Pool.Reset()
	return nil
}

// MigrateDownAll rolls back every migration.
func (db *DB) MigrateDownAll() error {
	m, err := db.migrator()
	if err != nil {
		return err
	}
	defer func() { _, _ = m.Close() }()
	if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate down: %w", err)
	}
	return nil
}

// Truncate empties every table. TRUNCATE bypasses the ledger's row-level
// append-only trigger.
func (db *DB) Truncate(ctx context.Context) error {
	_, err := db.Pool.Exec(ctx, `TRUNCATE stock_movements, product_variants, products, categories,
	                             refresh_tokens, users RESTART IDENTITY CASCADE`)
	return err
}

// Seed runs db/seed/seed.sql.
func (db *DB) Seed(ctx context.Context) error {
	sql, err := os.ReadFile(filepath.Join(BackendDir(), "db", "seed", "seed.sql"))
	if err != nil {
		return err
	}
	conn, err := db.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	// Simple protocol so the multi-statement script (with its own BEGIN/COMMIT) runs as-is.
	_, err = conn.Conn().PgConn().Exec(ctx, string(sql)).ReadAll()
	return err
}
