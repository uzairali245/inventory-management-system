package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Materials and Styles mirror the CHECK constraints in the products table.
var (
	Materials = []string{"chiffon", "jersey", "modal", "silk", "cotton", "crepe", "satin", "viscose", "linen"}
	Styles    = []string{"square", "rectangle", "instant", "underscarf", "khimar", "shawl"}
)

// Category groups products, e.g. "Everyday" or "Occasion".
type Category struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
}

// Product is one hijab design. Colours are Variants.
type Product struct {
	ID           uuid.UUID
	Name         string
	Description  string
	CategoryID   *uuid.UUID
	CategoryName *string
	Material     string
	Style        string
	LengthCm     *int
	WidthCm      *int
	BasePrice    decimal.Decimal
	CostPrice    decimal.Decimal
	ImageURL     *string
	IsActive     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// ProductListItem is a product row in a list, with stock roll-ups and its
// colours (for swatches).
type ProductListItem struct {
	Product
	VariantCount int
	UnitsInStock int
	HasLowStock  bool
	Variants     []Variant
}

// Variant is one colour of a product, with its own SKU, barcode and stock.
type Variant struct {
	ID             uuid.UUID
	ProductID      uuid.UUID
	ColourName     string
	ColourHex      string
	SKU            string
	Barcode        string
	PriceOverride  *decimal.Decimal
	QuantityOnHand int
	ReorderLevel   int
	CreatedAt      time.Time
	UpdatedAt      time.Time

	// Populated by queries that join the product.
	ProductName     string
	ProductIsActive bool
	UnitPrice       decimal.Decimal // price_override, else the product's base price
}

// IsLowStock reports whether stock is at or below the reorder level.
func (v Variant) IsLowStock() bool { return v.QuantityOnHand <= v.ReorderLevel }

// VariantStock is a colour with its ledger-derived figures
// (variant_stock_summary view).
type VariantStock struct {
	VariantID     uuid.UUID
	ProductID     uuid.UUID
	ProductName   string
	ColourName    string
	ColourHex     string
	SKU           string
	Barcode       string
	PriceOverride *decimal.Decimal
	UnitPrice     decimal.Decimal
	UnitsLeft     int
	ReorderLevel  int
	IsLowStock    bool
	UnitsReceived int
	UnitsSold     int
	UnitsReturned int
	UnitsDamaged  int
	UnitsAdjusted int
	Revenue       decimal.Decimal
	StockValue    decimal.Decimal
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ProductDetail is a product with every colour's stock figures.
type ProductDetail struct {
	Product
	Variants []VariantStock
}

// ProductStatus filters products by archive state.
type ProductStatus string

// Product statuses for list filters.
const (
	ProductStatusActive   ProductStatus = "active"
	ProductStatusArchived ProductStatus = "archived"
	ProductStatusAll      ProductStatus = "all"
)

// ProductFilter holds optional list filters; nil means "any".
type ProductFilter struct {
	Search       *string
	Material     *string
	Style        *string
	CategoryID   *uuid.UUID
	Status       ProductStatus
	LowStockOnly bool
	Sort         string // one of ProductSorts
}

// ProductSorts are the allowed ?sort= values for products.
var ProductSorts = []string{"name", "-name", "created_at", "-created_at", "base_price", "-base_price"}

// VariantFilter holds optional colour-search filters.
type VariantFilter struct {
	ProductID    *uuid.UUID
	Barcode      *string
	SKU          *string
	Colour       *string
	LowStockOnly bool
}

// Optional is a PATCH field that distinguishes "not sent" (Set=false) from
// "sent as null" (Set=true, Value=nil) and "sent with a value".
type Optional[T any] struct {
	Set   bool
	Value *T
}

// Clear reports whether the field was explicitly set to null.
func (o Optional[T]) Clear() bool { return o.Set && o.Value == nil }
