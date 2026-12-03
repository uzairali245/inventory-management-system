package handler

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
)

const maxMovementQty = 100000

// CreateMovementRequest is the body of POST /movements. Identify the colour
// by variant_id or by barcode (scan), not both. quantity is a positive number
// of units, except for adjustments where it is a signed correction.
type CreateMovementRequest struct {
	VariantID *uuid.UUID       `json:"variant_id,omitempty" binding:"optional"`
	Barcode   *string          `json:"barcode,omitempty" validate:"omitnil,min=4,max=64,alphanum" example:"5012345000015" binding:"optional"`
	Type      string           `json:"type" validate:"required,oneof=restock sale return adjustment damaged" enums:"restock,sale,return,adjustment,damaged" example:"sale"`
	Quantity  *int             `json:"quantity" validate:"required" example:"1"`
	UnitPrice *decimal.Decimal `json:"unit_price,omitempty" binding:"optional" swaggertype:"string"`
	Note      string           `json:"note,omitempty" validate:"max=500" binding:"optional"`
}

func (r *CreateMovementRequest) validateExtra(f map[string]string) {
	if (r.VariantID == nil) == (r.Barcode == nil) {
		f["variant_id"] = "provide either variant_id or barcode"
	}
	if r.Quantity != nil {
		q := *r.Quantity
		if r.Type == string(domain.MovementAdjustment) {
			if q == 0 || q < -maxMovementQty || q > maxMovementQty {
				f["quantity"] = "must be a non-zero number between -100000 and 100000"
			}
		} else if q < 1 || q > maxMovementQty {
			f["quantity"] = "must be between 1 and 100000"
		}
	}
	checkMoney(f, "unit_price", r.UnitPrice)
}

// MovementResponse is one ledger row. quantity is signed: + into stock, - out.
type MovementResponse struct {
	ID          uuid.UUID  `json:"id"`
	Type        string     `json:"type" enums:"restock,sale,return,adjustment,damaged"`
	Quantity    int        `json:"quantity"`
	UnitPrice   *Money     `json:"unit_price" extensions:"x-nullable"`
	Note        string     `json:"note"`
	VariantID   uuid.UUID  `json:"variant_id"`
	SKU         string     `json:"sku"`
	ColourName  string     `json:"colour_name"`
	Barcode     string     `json:"barcode"`
	ProductID   uuid.UUID  `json:"product_id"`
	ProductName string     `json:"product_name"`
	UserID      *uuid.UUID `json:"user_id" extensions:"x-nullable"`
	UserName    *string    `json:"user_name" extensions:"x-nullable"`
	CreatedAt   time.Time  `json:"created_at"`
}

func toMovementResponse(m domain.Movement) MovementResponse {
	return MovementResponse{
		ID: m.ID, Type: string(m.Type), Quantity: m.Quantity, UnitPrice: moneyPtr(m.UnitPrice), Note: m.Note,
		VariantID: m.VariantID, SKU: m.SKU, ColourName: m.ColourName, Barcode: m.Barcode,
		ProductID: m.ProductID, ProductName: m.ProductName, UserID: m.UserID, UserName: m.UserName,
		CreatedAt: m.CreatedAt,
	}
}

// StockLevel is a colour's stock right after a movement.
type StockLevel struct {
	ID           uuid.UUID `json:"id"`
	SKU          string    `json:"sku"`
	ColourName   string    `json:"colour_name"`
	ProductName  string    `json:"product_name"`
	UnitsLeft    int       `json:"units_left"`
	ReorderLevel int       `json:"reorder_level"`
	IsLowStock   bool      `json:"is_low_stock"`
}

// CreateMovementResponse is the recorded movement plus the colour's new stock.
type CreateMovementResponse struct {
	MovementResponse
	Variant StockLevel `json:"variant"`
}
