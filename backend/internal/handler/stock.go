package handler

import (
	"net/http"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/httpx"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
)

// StockHandler serves /movements.
type StockHandler struct {
	svc StockService
}

// NewStockHandler creates a StockHandler.
func NewStockHandler(svc StockService) *StockHandler {
	return &StockHandler{svc: svc}
}

// CreateMovement handles POST /api/v1/movements. Scan-and-sell is
// {"barcode": "...", "type": "sale", "quantity": 1}. Returns 409
// insufficient_stock if it would oversell.
func (h *StockHandler) CreateMovement(w http.ResponseWriter, r *http.Request) {
	var req CreateMovementRequest
	if !decodeAndValidate(w, r, &req) {
		return
	}
	res, err := h.svc.RecordMovement(r.Context(), principal(r), service.RecordMovementInput{
		Ref:       domain.VariantRef{ID: req.VariantID, Barcode: req.Barcode},
		Type:      domain.MovementType(req.Type),
		Quantity:  *req.Quantity,
		UnitPrice: req.UnitPrice,
		Note:      req.Note,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	v := res.Variant
	w.Header().Set("Location", "/api/v1/movements/"+res.Movement.ID.String())
	httpx.WriteJSON(w, http.StatusCreated, httpx.DataResponse[CreateMovementResponse]{Data: CreateMovementResponse{
		MovementResponse: toMovementResponse(res.Movement),
		Variant: StockLevel{
			ID: v.ID, SKU: v.SKU, ColourName: v.ColourName, ProductName: v.ProductName,
			UnitsLeft: v.QuantityOnHand, ReorderLevel: v.ReorderLevel, IsLowStock: v.IsLowStock(),
		},
	}})
}

// ListMovements handles GET /api/v1/movements.
//
// Query: variant_id, product_id, type, from, to (date or RFC 3339; a plain
// "to" date includes that whole day), page, limit. Newest first.
func (h *StockHandler) ListMovements(w http.ResponseWriter, r *http.Request) {
	filter, ferr := parseMovementFilter(r)
	page, perr := httpx.ParsePage(r)
	if err := mergeValidation(ferr, perr); err != nil {
		writeError(w, r, err)
		return
	}
	ms, total, err := h.svc.ListMovements(r.Context(), filter, page)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeMovementList(w, ms, page, total)
}

// GetMovement handles GET /api/v1/movements/{id}.
func (h *StockHandler) GetMovement(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := h.svc.GetMovement(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.DataResponse[MovementResponse]{Data: toMovementResponse(m)})
}

// VariantMovements handles GET /api/v1/variants/{id}/movements.
func (h *StockHandler) VariantMovements(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	ms, total, err := h.svc.VariantMovements(r.Context(), id, page)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeMovementList(w, ms, page, total)
}

func writeMovementList(w http.ResponseWriter, ms []domain.Movement, page domain.Page, total int) {
	out := make([]MovementResponse, len(ms))
	for i, m := range ms {
		out[i] = toMovementResponse(m)
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ListResponse[MovementResponse]{
		Data: out, Meta: httpx.Meta{Page: page.Page, Limit: page.Limit, Total: total},
	})
}
