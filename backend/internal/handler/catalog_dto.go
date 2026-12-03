package handler

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
)

// Money is serialised as a JSON string ("12.99") so no client parses it as a float.

// ---- requests ----------------------------------------------------------------

// CategoryRequest is the body of POST/PATCH /categories.
type CategoryRequest struct {
	Name string `json:"name" validate:"notblank,max=50" example:"Everyday"`
}

// CreateProductRequest is the body of POST /products.
type CreateProductRequest struct {
	Name        string           `json:"name" validate:"notblank,max=120" example:"Crinkle Crepe Khimar"`
	Description string           `json:"description,omitempty" validate:"max=2000" binding:"optional"`
	CategoryID  *uuid.UUID       `json:"category_id,omitempty" binding:"optional"`
	Material    string           `json:"material" validate:"required,oneof=chiffon jersey modal silk cotton crepe satin viscose linen" enums:"chiffon,jersey,modal,silk,cotton,crepe,satin,viscose,linen" example:"crepe"`
	Style       string           `json:"style" validate:"required,oneof=square rectangle instant underscarf khimar shawl" enums:"square,rectangle,instant,underscarf,khimar,shawl" example:"khimar"`
	LengthCm    *int             `json:"length_cm,omitempty" example:"120" binding:"optional"`
	WidthCm     *int             `json:"width_cm,omitempty" binding:"optional"`
	BasePrice   *decimal.Decimal `json:"base_price" validate:"required" example:"19.99" swaggertype:"string"`
	CostPrice   *decimal.Decimal `json:"cost_price,omitempty" example:"7.25" binding:"optional" swaggertype:"string"`
	ImageURL    *string          `json:"image_url,omitempty" binding:"optional"`
}

func (r *CreateProductRequest) validateExtra(f map[string]string) {
	checkMoney(f, "base_price", r.BasePrice)
	checkMoney(f, "cost_price", r.CostPrice)
	checkDimension(f, "length_cm", r.LengthCm)
	checkDimension(f, "width_cm", r.WidthCm)
	checkImageURL(f, "image_url", r.ImageURL)
}

// UpdateProductRequest is the body of PATCH /products/{id}. Omitted fields are
// unchanged; category_id, length_cm, width_cm and image_url can be set to null.
type UpdateProductRequest struct {
	Name        *string             `json:"name,omitempty" validate:"omitnil,notblank,max=120" binding:"optional"`
	Description *string             `json:"description,omitempty" validate:"omitnil,max=2000" binding:"optional"`
	CategoryID  optional[uuid.UUID] `json:"category_id,omitempty" swaggertype:"string" format:"uuid" extensions:"x-nullable" binding:"optional"`
	Material    *string             `json:"material,omitempty" validate:"omitnil,oneof=chiffon jersey modal silk cotton crepe satin viscose linen" enums:"chiffon,jersey,modal,silk,cotton,crepe,satin,viscose,linen" binding:"optional"`
	Style       *string             `json:"style,omitempty" validate:"omitnil,oneof=square rectangle instant underscarf khimar shawl" enums:"square,rectangle,instant,underscarf,khimar,shawl" binding:"optional"`
	LengthCm    optional[int]       `json:"length_cm,omitempty" swaggertype:"integer" extensions:"x-nullable" binding:"optional"`
	WidthCm     optional[int]       `json:"width_cm,omitempty" swaggertype:"integer" extensions:"x-nullable" binding:"optional"`
	BasePrice   *decimal.Decimal    `json:"base_price,omitempty" binding:"optional" swaggertype:"string"`
	CostPrice   *decimal.Decimal    `json:"cost_price,omitempty" binding:"optional" swaggertype:"string"`
	ImageURL    optional[string]    `json:"image_url,omitempty" swaggertype:"string" extensions:"x-nullable" binding:"optional"`
	IsActive    *bool               `json:"is_active,omitempty" binding:"optional"`
}

func (r *UpdateProductRequest) validateExtra(f map[string]string) {
	checkMoney(f, "base_price", r.BasePrice)
	checkMoney(f, "cost_price", r.CostPrice)
	checkDimension(f, "length_cm", r.LengthCm.value)
	checkDimension(f, "width_cm", r.WidthCm.value)
	checkImageURL(f, "image_url", r.ImageURL.value)
}

// CreateVariantRequest is the body of POST /products/{id}/variants. Omit
// barcode to have an in-store EAN-13 generated.
type CreateVariantRequest struct {
	ColourName    string           `json:"colour_name" validate:"notblank,max=50" example:"Dusty Rose"`
	ColourHex     string           `json:"colour_hex" validate:"required,hex6" example:"#D8A7A7"`
	SKU           string           `json:"sku" validate:"required,min=3,max=64,sku" example:"CRP-KH-DROSE"`
	Barcode       string           `json:"barcode,omitempty" validate:"omitempty,min=4,max=64,alphanum" example:"4006381333931" binding:"optional"`
	PriceOverride *decimal.Decimal `json:"price_override,omitempty" example:"21.99" binding:"optional" swaggertype:"string"`
	ReorderLevel  *int             `json:"reorder_level,omitempty" validate:"omitnil,min=0,max=100000" example:"5" binding:"optional"`
}

func (r *CreateVariantRequest) validateExtra(f map[string]string) {
	checkMoney(f, "price_override", r.PriceOverride)
}

// UpdateVariantRequest is the body of PATCH /variants/{id}. price_override can
// be set to null to fall back to the product's base price.
type UpdateVariantRequest struct {
	ColourName    *string                   `json:"colour_name,omitempty" validate:"omitnil,notblank,max=50" binding:"optional"`
	ColourHex     *string                   `json:"colour_hex,omitempty" validate:"omitnil,hex6" binding:"optional"`
	SKU           *string                   `json:"sku,omitempty" validate:"omitnil,min=3,max=64,sku" binding:"optional"`
	Barcode       *string                   `json:"barcode,omitempty" validate:"omitnil,min=4,max=64,alphanum" binding:"optional"`
	PriceOverride optional[decimal.Decimal] `json:"price_override,omitempty" swaggertype:"string" example:"14.50" extensions:"x-nullable" binding:"optional"`
	ReorderLevel  *int                      `json:"reorder_level,omitempty" validate:"omitnil,min=0,max=100000" binding:"optional"`
}

func (r *UpdateVariantRequest) validateExtra(f map[string]string) {
	checkMoney(f, "price_override", r.PriceOverride.value)
}

// ---- responses ---------------------------------------------------------------

// CategoryResponse is a category.
type CategoryResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

func toCategoryResponse(c domain.Category) CategoryResponse {
	return CategoryResponse{ID: c.ID, Name: c.Name, CreatedAt: c.CreatedAt}
}

// CategoryRef is a category embedded in a product.
type CategoryRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// ProductResponse is a hijab design. cost_price is only shown to admins.
type ProductResponse struct {
	ID          uuid.UUID    `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Category    *CategoryRef `json:"category" extensions:"x-nullable"`
	Material    string       `json:"material"`
	Style       string       `json:"style"`
	LengthCm    *int         `json:"length_cm" extensions:"x-nullable"`
	WidthCm     *int         `json:"width_cm" extensions:"x-nullable"`
	BasePrice   Money        `json:"base_price"`
	CostPrice   *Money       `json:"cost_price,omitempty" binding:"optional"`
	ImageURL    *string      `json:"image_url" extensions:"x-nullable"`
	IsActive    bool         `json:"is_active"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

func toProductResponse(p domain.Product, admin bool) ProductResponse {
	out := ProductResponse{
		ID: p.ID, Name: p.Name, Description: p.Description, Material: p.Material, Style: p.Style,
		LengthCm: p.LengthCm, WidthCm: p.WidthCm, BasePrice: money(p.BasePrice), ImageURL: p.ImageURL,
		IsActive: p.IsActive, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
	if p.CategoryID != nil {
		ref := CategoryRef{ID: *p.CategoryID}
		if p.CategoryName != nil {
			ref.Name = *p.CategoryName
		}
		out.Category = &ref
	}
	if admin {
		out.CostPrice = moneyPtr(&p.CostPrice)
	}
	return out
}

// ColourSwatch is a compact colour for product lists.
type ColourSwatch struct {
	ID         uuid.UUID `json:"id"`
	ColourName string    `json:"colour_name"`
	ColourHex  string    `json:"colour_hex"`
	UnitsLeft  int       `json:"units_left"`
	IsLowStock bool      `json:"is_low_stock"`
}

// ProductListItemResponse is a product row with stock roll-ups and swatches.
type ProductListItemResponse struct {
	ProductResponse
	VariantCount int            `json:"variant_count"`
	UnitsInStock int            `json:"units_in_stock"`
	HasLowStock  bool           `json:"has_low_stock"`
	Colours      []ColourSwatch `json:"colours"`
}

func toProductListItem(p domain.ProductListItem, admin bool) ProductListItemResponse {
	colours := make([]ColourSwatch, len(p.Variants))
	for i, v := range p.Variants {
		colours[i] = ColourSwatch{ID: v.ID, ColourName: v.ColourName, ColourHex: v.ColourHex,
			UnitsLeft: v.QuantityOnHand, IsLowStock: v.IsLowStock()}
	}
	return ProductListItemResponse{
		ProductResponse: toProductResponse(p.Product, admin),
		VariantCount:    p.VariantCount, UnitsInStock: p.UnitsInStock, HasLowStock: p.HasLowStock,
		Colours: colours,
	}
}

// VariantStockResponse is one colour with its ledger-derived stock figures:
// received / sold / left. stock_value is only shown to admins.
type VariantStockResponse struct {
	ID            uuid.UUID `json:"id"`
	ProductID     uuid.UUID `json:"product_id"`
	ProductName   string    `json:"product_name,omitempty" binding:"optional"`
	ColourName    string    `json:"colour_name"`
	ColourHex     string    `json:"colour_hex"`
	SKU           string    `json:"sku"`
	Barcode       string    `json:"barcode"`
	PriceOverride *Money    `json:"price_override" extensions:"x-nullable"`
	UnitPrice     Money     `json:"unit_price"`
	ReorderLevel  int       `json:"reorder_level"`
	IsLowStock    bool      `json:"is_low_stock"`
	UnitsReceived int       `json:"units_received"`
	UnitsSold     int       `json:"units_sold"`
	UnitsReturned int       `json:"units_returned"`
	UnitsDamaged  int       `json:"units_damaged"`
	UnitsAdjusted int       `json:"units_adjusted"`
	UnitsLeft     int       `json:"units_left"`
	Revenue       Money     `json:"revenue"`
	StockValue    *Money    `json:"stock_value,omitempty" binding:"optional"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func toVariantStockResponse(s domain.VariantStock, admin bool) VariantStockResponse {
	out := VariantStockResponse{
		ID: s.VariantID, ProductID: s.ProductID, ProductName: s.ProductName,
		ColourName: s.ColourName, ColourHex: s.ColourHex, SKU: s.SKU, Barcode: s.Barcode,
		PriceOverride: moneyPtr(s.PriceOverride), UnitPrice: money(s.UnitPrice), ReorderLevel: s.ReorderLevel,
		IsLowStock: s.IsLowStock, UnitsReceived: s.UnitsReceived, UnitsSold: s.UnitsSold,
		UnitsReturned: s.UnitsReturned, UnitsDamaged: s.UnitsDamaged, UnitsAdjusted: s.UnitsAdjusted,
		UnitsLeft: s.UnitsLeft, Revenue: money(s.Revenue), CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
	if admin {
		out.StockValue = moneyPtr(&s.StockValue)
	}
	return out
}

// ProductDetailResponse is a product with every colour's stock figures.
type ProductDetailResponse struct {
	ProductResponse
	Variants []VariantStockResponse `json:"variants"`
}

// VariantResponse is a colour in search results (e.g. a barcode scan).
type VariantResponse struct {
	ID              uuid.UUID `json:"id"`
	ProductID       uuid.UUID `json:"product_id"`
	ProductName     string    `json:"product_name"`
	ProductIsActive bool      `json:"product_is_active"`
	ColourName      string    `json:"colour_name"`
	ColourHex       string    `json:"colour_hex"`
	SKU             string    `json:"sku"`
	Barcode         string    `json:"barcode"`
	PriceOverride   *Money    `json:"price_override" extensions:"x-nullable"`
	UnitPrice       Money     `json:"unit_price"`
	UnitsLeft       int       `json:"units_left"`
	ReorderLevel    int       `json:"reorder_level"`
	IsLowStock      bool      `json:"is_low_stock"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func toVariantResponse(v domain.Variant) VariantResponse {
	return VariantResponse{
		ID: v.ID, ProductID: v.ProductID, ProductName: v.ProductName, ProductIsActive: v.ProductIsActive,
		ColourName: v.ColourName, ColourHex: v.ColourHex, SKU: v.SKU, Barcode: v.Barcode,
		PriceOverride: moneyPtr(v.PriceOverride), UnitPrice: money(v.UnitPrice), UnitsLeft: v.QuantityOnHand,
		ReorderLevel: v.ReorderLevel, IsLowStock: v.IsLowStock(), CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}
}
