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
//
//	@Summary		Record a stock movement (incl. scan-and-sell)
//	@Description	Identify the colour by `variant_id` or `barcode`. `quantity` is a positive number of units (signed for `adjustment`). Staff may record sale, return and restock; adjustment and damaged are admin-only. Sales and returns default to the colour's current price. Overselling returns 409 `insufficient_stock` with `available` and `requested`; returning more than was sold returns 409 `return_exceeds_sales`.
//	@Tags			Movements
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		handler.CreateMovementRequest	true	"Movement"
//	@Success		201		{object}	httpx.DataResponse[handler.CreateMovementResponse]
//	@Failure		400		{object}	httpx.ErrorBody	"Malformed JSON"
//	@Failure		401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403		{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		409		{object}	httpx.ErrorBody	"Conflict (see error.code)"
//	@Failure		422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/movements [post]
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
//
//	@Summary		List stock movements
//	@Description	Newest first.
//	@Tags			Movements
//	@Produce		json
//	@Security		BearerAuth
//	@Param			variant_id	query		string	false	"Colour ID"		format(uuid)
//	@Param			product_id	query		string	false	"Product ID"	format(uuid)
//	@Param			type		query		string	false	"Movement type"	Enums(restock, sale, return, adjustment, damaged)
//	@Param			from		query		string	false	"From (inclusive): date or RFC 3339"
//	@Param			to			query		string	false	"To (exclusive); a plain date includes that whole day"
//	@Param			page		query		int		false	"Page (1-based)"	minimum(1)	default(1)
//	@Param			limit		query		int		false	"Items per page"	minimum(1)	maximum(100)	default(20)
//	@Success		200			{object}	httpx.ListResponse[handler.MovementResponse]
//	@Failure		401			{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		422			{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/movements [get]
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
//
//	@Summary	Get a stock movement
//	@Tags		Movements
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Movement ID"	format(uuid)
//	@Success	200	{object}	httpx.DataResponse[handler.MovementResponse]
//	@Failure	401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure	404	{object}	httpx.ErrorBody	"Not found"
//	@Router		/movements/{id} [get]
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
//
//	@Summary	A colour's stock history
//	@Tags		Movements
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string	true	"Variant ID"		format(uuid)
//	@Param		page	query		int		false	"Page (1-based)"	minimum(1)	default(1)
//	@Param		limit	query		int		false	"Items per page"	minimum(1)	maximum(100)	default(20)
//	@Success	200		{object}	httpx.ListResponse[handler.MovementResponse]
//	@Failure	401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure	404		{object}	httpx.ErrorBody	"Not found"
//	@Failure	422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router		/variants/{id}/movements [get]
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
