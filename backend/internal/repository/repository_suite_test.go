package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/uzairali245/inventory-management-system/backend/internal/repository/dbgen"
	"github.com/uzairali245/inventory-management-system/backend/internal/testdb"
)

// Integration suite for the schema, seed, sqlc queries and repositories. Every
// spec is labelled "integration"; BeforeSuite only runs when one is selected,
// so `make test` never needs a database. See package testdb for how the
// database is provided.

func TestRepository(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Repository Suite")
}

var (
	tdb  *testdb.DB
	pool *pgxpool.Pool
	q    *dbgen.Queries
)

var _ = BeforeSuite(func(ctx SpecContext) {
	var err error
	tdb, err = testdb.Start(ctx)
	Expect(err).NotTo(HaveOccurred())
	pool = tdb.Pool
	q = dbgen.New(pool)
}, NodeTimeout(2*time.Minute))

var _ = AfterSuite(func(ctx SpecContext) {
	if tdb != nil {
		Expect(tdb.Stop(ctx)).To(Succeed())
	}
})

func migrateUp()                      { Expect(tdb.MigrateUp()).To(Succeed()) }
func migrateDownAll()                 { Expect(tdb.MigrateDownAll()).To(Succeed()) }
func truncateAll(ctx context.Context) { Expect(tdb.Truncate(ctx)).To(Succeed()) }
func runSeed(ctx context.Context)     { Expect(tdb.Seed(ctx)).To(Succeed()) }
