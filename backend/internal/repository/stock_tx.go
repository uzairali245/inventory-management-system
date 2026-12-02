package repository

//go:generate mockgen -source=stock_tx.go -destination=../service/mocks/stock_tx.go -package=mocks

import (
	"context"

	"github.com/google/uuid"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
)

// StockTx is the work a stock movement may do while its colour row is locked.
// Everything runs in one transaction: either all of it commits or none does.
type StockTx interface {
	// NetUnitsSold returns sales minus returns for the colour.
	NetUnitsSold(ctx context.Context, variantID uuid.UUID) (int, error)
	// InsertMovement appends a row to the ledger.
	InsertMovement(ctx context.Context, m domain.Movement) (domain.Movement, error)
	// ApplyDelta changes units on hand and returns the new value.
	ApplyDelta(ctx context.Context, variantID uuid.UUID, delta int) (int, error)
}
