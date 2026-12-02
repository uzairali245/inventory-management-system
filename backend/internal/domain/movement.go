package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// MovementType is a kind of stock change.
type MovementType string

// Movement types. Restock and return add stock; sale and damaged remove it;
// adjustment corrects it either way (e.g. after a stock count).
const (
	MovementRestock    MovementType = "restock"
	MovementSale       MovementType = "sale"
	MovementReturn     MovementType = "return"
	MovementAdjustment MovementType = "adjustment"
	MovementDamaged    MovementType = "damaged"
)

// MovementTypes lists every movement type.
var MovementTypes = []string{"restock", "sale", "return", "adjustment", "damaged"}

// Valid reports whether t is a known type.
func (t MovementType) Valid() bool {
	switch t {
	case MovementRestock, MovementSale, MovementReturn, MovementAdjustment, MovementDamaged:
		return true
	}
	return false
}

// Direction is +1 for types that add stock, -1 for types that remove it and 0
// for adjustments (whose sign comes from the request).
func (t MovementType) Direction() int {
	switch t {
	case MovementRestock, MovementReturn:
		return 1
	case MovementSale, MovementDamaged:
		return -1
	}
	return 0
}

// Priced reports whether movements of this type record a unit price.
func (t MovementType) Priced() bool { return t == MovementSale || t == MovementReturn }

// AdminOnly reports whether only admins may record this type.
func (t MovementType) AdminOnly() bool { return t == MovementAdjustment || t == MovementDamaged }

// Movement is one row of the append-only stock ledger. Quantity is signed:
// positive into stock, negative out of stock.
type Movement struct {
	ID        uuid.UUID
	VariantID uuid.UUID
	UserID    *uuid.UUID
	Type      MovementType
	Quantity  int
	UnitPrice *decimal.Decimal
	Note      string
	CreatedAt time.Time

	// Joined for display.
	SKU         string
	ColourName  string
	Barcode     string
	ProductID   uuid.UUID
	ProductName string
	UserName    *string
}

// MovementFilter holds optional ledger filters. To is exclusive.
type MovementFilter struct {
	VariantID *uuid.UUID
	ProductID *uuid.UUID
	Type      *MovementType
	From      *time.Time
	To        *time.Time
}

// VariantRef identifies the colour a movement applies to: by ID, or by
// barcode when scanning.
type VariantRef struct {
	ID      *uuid.UUID
	Barcode *string
}

// InsufficientStockError is returned when a movement would take stock below zero.
type InsufficientStockError struct {
	Available int
	Requested int
}

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf("only %d in stock, %d requested", e.Available, e.Requested)
}

// Unwrap lets errors.Is(err, ErrConflict) match.
func (e *InsufficientStockError) Unwrap() error { return ErrConflict }
