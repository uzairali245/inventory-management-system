package handler

import (
	"net/http"

	"github.com/uzairali245/inventory-management-system/backend/internal/httpx"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
)

// CatalogHandler serves /categories, /products and /variants.
type CatalogHandler struct {
	svc CatalogService
}

// NewCatalogHandler creates a CatalogHandler.
func NewCatalogHandler(svc CatalogService) *CatalogHandler {
	return &CatalogHandler{svc: svc}
}

func isAdmin(r *http.Request) bool { return principal(r).IsAdmin() }

// ---- categories --------------------------------------------------------------

// ListCategories handles GET /api/v1/categories.
//
//	@Summary	List categories
//	@Tags		Categories
//	@Produce	json
//	@Security	BearerAuth
//	@Success	200	{object}	httpx.ListResponse[handler.CategoryResponse]
//	@Failure	401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Router		/categories [get]
func (h *CatalogHandler) ListCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := h.svc.ListCategories(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]CategoryResponse, len(cats))
	for i, c := range cats {
		out[i] = toCategoryResponse(c)
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ListResponse[CategoryResponse]{
		Data: out, Meta: httpx.Meta{Page: 1, Limit: len(out), Total: len(out)},
	})
}

// CreateCategory handles POST /api/v1/categories.
//
//	@Summary		Create a category
//	@Description	Admin only. Duplicate name (any case): 409 `category_exists`.
//	@Tags			Categories
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		handler.CategoryRequest	true	"Category"
//	@Success		201		{object}	httpx.DataResponse[handler.CategoryResponse]
//	@Failure		400		{object}	httpx.ErrorBody	"Malformed JSON"
//	@Failure		401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403		{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		409		{object}	httpx.ErrorBody	"Conflict (see error.code)"
//	@Failure		422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/categories [post]
func (h *CatalogHandler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var req CategoryRequest
	if !decodeAndValidate(w, r, &req) {
		return
	}
	c, err := h.svc.CreateCategory(r.Context(), principal(r), req.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/categories/"+c.ID.String())
	httpx.WriteJSON(w, http.StatusCreated, httpx.DataResponse[CategoryResponse]{Data: toCategoryResponse(c)})
}

// RenameCategory handles PATCH /api/v1/categories/{id}.
//
//	@Summary		Rename a category
//	@Description	Admin only.
//	@Tags			Categories
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Category ID"	format(uuid)
//	@Param			body	body		handler.CategoryRequest	true	"New name"
//	@Success		200		{object}	httpx.DataResponse[handler.CategoryResponse]
//	@Failure		400		{object}	httpx.ErrorBody	"Malformed JSON"
//	@Failure		401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403		{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		404		{object}	httpx.ErrorBody	"Not found"
//	@Failure		409		{object}	httpx.ErrorBody	"Conflict (see error.code)"
//	@Failure		422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/categories/{id} [patch]
func (h *CatalogHandler) RenameCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req CategoryRequest
	if !decodeAndValidate(w, r, &req) {
		return
	}
	c, err := h.svc.RenameCategory(r.Context(), principal(r), id, req.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.DataResponse[CategoryResponse]{Data: toCategoryResponse(c)})
}

// DeleteCategory handles DELETE /api/v1/categories/{id}.
//
//	@Summary		Delete a category
//	@Description	Admin only. Its products become uncategorised.
//	@Tags			Categories
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Category ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403	{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		404	{object}	httpx.ErrorBody	"Not found"
//	@Router			/categories/{id} [delete]
func (h *CatalogHandler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteCategory(r.Context(), principal(r), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- products ----------------------------------------------------------------

// ListProducts handles GET /api/v1/products.
//
// Query: search, material, style, category_id, low_stock, status
// (active|archived|all, default active), sort (name, -name, created_at,
// -created_at, base_price, -base_price), page, limit.
//
//	@Summary		List products
//	@Description	Each row includes its colour swatches and stock totals. `cost_price` is only included for admins.
//	@Tags			Products
//	@Produce		json
//	@Security		BearerAuth
//	@Param			search		query		string	false	"Name search (typo-tolerant)"	maxlength(100)
//	@Param			material	query		string	false	"Material"						Enums(chiffon, jersey, modal, silk, cotton, crepe, satin, viscose, linen)
//	@Param			style		query		string	false	"Style"							Enums(square, rectangle, instant, underscarf, khimar, shawl)
//	@Param			category_id	query		string	false	"Category ID"					format(uuid)
//	@Param			low_stock	query		bool	false	"Only products with a colour at or below its reorder level"
//	@Param			status		query		string	false	"Archive state"		Enums(active, archived, all)											default(active)
//	@Param			sort		query		string	false	"Sort order"		Enums(name, -name, created_at, -created_at, base_price, -base_price)	default(name)
//	@Param			page		query		int		false	"Page (1-based)"	minimum(1)																default(1)
//	@Param			limit		query		int		false	"Items per page"	minimum(1)																maximum(100)	default(20)
//	@Success		200			{object}	httpx.ListResponse[handler.ProductListItemResponse]
//	@Failure		401			{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		422			{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/products [get]
func (h *CatalogHandler) ListProducts(w http.ResponseWriter, r *http.Request) {
	filter, ferr := parseProductFilter(r)
	page, perr := httpx.ParsePage(r)
	if err := mergeValidation(ferr, perr); err != nil {
		writeError(w, r, err)
		return
	}
	items, total, err := h.svc.ListProducts(r.Context(), filter, page)
	if err != nil {
		writeError(w, r, err)
		return
	}
	admin := isAdmin(r)
	out := make([]ProductListItemResponse, len(items))
	for i, p := range items {
		out[i] = toProductListItem(p, admin)
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ListResponse[ProductListItemResponse]{
		Data: out, Meta: httpx.Meta{Page: page.Page, Limit: page.Limit, Total: total},
	})
}

// GetProduct handles GET /api/v1/products/{id}: the product plus every
// colour's received / sold / left figures.
//
//	@Summary		Get a product with per-colour stock
//	@Description	Includes every colour's received / sold / returned / damaged / left and revenue. `cost_price` and `stock_value` are admin-only.
//	@Tags			Products
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Product ID"	format(uuid)
//	@Success		200	{object}	httpx.DataResponse[handler.ProductDetailResponse]
//	@Failure		401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		404	{object}	httpx.ErrorBody	"Not found"
//	@Router			/products/{id} [get]
func (h *CatalogHandler) GetProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := h.svc.GetProduct(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	admin := isAdmin(r)
	variants := make([]VariantStockResponse, len(p.Variants))
	for i, v := range p.Variants {
		variants[i] = toVariantStockResponse(v, admin)
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.DataResponse[ProductDetailResponse]{Data: ProductDetailResponse{
		ProductResponse: toProductResponse(p.Product, admin),
		Variants:        variants,
	}})
}

// CreateProduct handles POST /api/v1/products.
//
//	@Summary		Create a product
//	@Description	Admin only. Money may be sent as a string or a number.
//	@Tags			Products
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		handler.CreateProductRequest	true	"Product"
//	@Success		201		{object}	httpx.DataResponse[handler.ProductResponse]
//	@Failure		400		{object}	httpx.ErrorBody	"Malformed JSON"
//	@Failure		401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403		{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/products [post]
func (h *CatalogHandler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	var req CreateProductRequest
	if !decodeAndValidate(w, r, &req) {
		return
	}
	in := service.CreateProductInput{
		Name: req.Name, Description: req.Description, CategoryID: req.CategoryID,
		Material: req.Material, Style: req.Style, LengthCm: req.LengthCm, WidthCm: req.WidthCm,
		BasePrice: *req.BasePrice, ImageURL: req.ImageURL,
	}
	if req.CostPrice != nil {
		in.CostPrice = *req.CostPrice
	}
	p, err := h.svc.CreateProduct(r.Context(), principal(r), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/products/"+p.ID.String())
	httpx.WriteJSON(w, http.StatusCreated, httpx.DataResponse[ProductResponse]{Data: toProductResponse(p, true)})
}

// UpdateProduct handles PATCH /api/v1/products/{id}.
//
//	@Summary		Update a product
//	@Description	Admin only. Omitted fields are unchanged; `null` clears `category_id`, `length_cm`, `width_cm` and `image_url`. `{"is_active": true}` restores an archived product.
//	@Tags			Products
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string							true	"Product ID"	format(uuid)
//	@Param			body	body		handler.UpdateProductRequest	true	"Fields to change"
//	@Success		200		{object}	httpx.DataResponse[handler.ProductResponse]
//	@Failure		400		{object}	httpx.ErrorBody	"Malformed JSON"
//	@Failure		401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403		{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		404		{object}	httpx.ErrorBody	"Not found"
//	@Failure		422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/products/{id} [patch]
func (h *CatalogHandler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req UpdateProductRequest
	if !decodeAndValidate(w, r, &req) {
		return
	}
	p, err := h.svc.UpdateProduct(r.Context(), principal(r), id, service.UpdateProductInput{
		Name: req.Name, Description: req.Description, CategoryID: req.CategoryID.domain(),
		Material: req.Material, Style: req.Style,
		LengthCm: req.LengthCm.domain(), WidthCm: req.WidthCm.domain(),
		BasePrice: req.BasePrice, CostPrice: req.CostPrice,
		ImageURL: req.ImageURL.domain(), IsActive: req.IsActive,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.DataResponse[ProductResponse]{Data: toProductResponse(p, true)})
}

// ArchiveProduct handles DELETE /api/v1/products/{id} (soft delete; restore
// with PATCH {"is_active": true}).
//
//	@Summary		Archive a product
//	@Description	Admin only. Soft delete: hidden from the default list, history kept.
//	@Tags			Products
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Product ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403	{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		404	{object}	httpx.ErrorBody	"Not found"
//	@Router			/products/{id} [delete]
func (h *CatalogHandler) ArchiveProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.svc.ArchiveProduct(r.Context(), principal(r), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- variants ----------------------------------------------------------------

// ListProductVariants handles GET /api/v1/products/{id}/variants.
//
//	@Summary	List a product's colours with stock
//	@Tags		Variants
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Product ID"	format(uuid)
//	@Success	200	{object}	httpx.ListResponse[handler.VariantStockResponse]
//	@Failure	401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure	404	{object}	httpx.ErrorBody	"Not found"
//	@Router		/products/{id}/variants [get]
func (h *CatalogHandler) ListProductVariants(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	vs, err := h.svc.ProductVariants(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	admin := isAdmin(r)
	out := make([]VariantStockResponse, len(vs))
	for i, v := range vs {
		out[i] = toVariantStockResponse(v, admin)
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ListResponse[VariantStockResponse]{
		Data: out, Meta: httpx.Meta{Page: 1, Limit: len(out), Total: len(out)},
	})
}

// CreateVariant handles POST /api/v1/products/{id}/variants.
//
//	@Summary		Add a colour to a product
//	@Description	Admin only. Omit `barcode` to generate an in-store EAN-13 (200…). A 13-digit barcode must have a valid check digit. Conflicts: `sku_taken`, `barcode_taken`, `colour_exists`, `product_archived`.
//	@Tags			Variants
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string							true	"Product ID"	format(uuid)
//	@Param			body	body		handler.CreateVariantRequest	true	"Colour"
//	@Success		201		{object}	httpx.DataResponse[handler.VariantStockResponse]
//	@Failure		400		{object}	httpx.ErrorBody	"Malformed JSON"
//	@Failure		401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403		{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		404		{object}	httpx.ErrorBody	"Not found"
//	@Failure		409		{object}	httpx.ErrorBody	"Conflict (see error.code)"
//	@Failure		422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/products/{id}/variants [post]
func (h *CatalogHandler) CreateVariant(w http.ResponseWriter, r *http.Request) {
	productID, ok := pathID(w, r)
	if !ok {
		return
	}
	var req CreateVariantRequest
	if !decodeAndValidate(w, r, &req) {
		return
	}
	v, err := h.svc.CreateVariant(r.Context(), principal(r), productID, service.CreateVariantInput{
		ColourName: req.ColourName, ColourHex: req.ColourHex, SKU: req.SKU, Barcode: req.Barcode,
		PriceOverride: req.PriceOverride, ReorderLevel: req.ReorderLevel,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/variants/"+v.VariantID.String())
	httpx.WriteJSON(w, http.StatusCreated, httpx.DataResponse[VariantStockResponse]{Data: toVariantStockResponse(v, true)})
}

// ListVariants handles GET /api/v1/variants. A barcode scan is
// GET /api/v1/variants?barcode=5012345678900 (0 or 1 results).
//
// Query: barcode, sku, colour, product_id, low_stock, page, limit.
//
//	@Summary		Search colours (barcode scan lookup)
//	@Description	`?barcode=` returns 0 or 1 colour: this is the scan lookup.
//	@Tags			Variants
//	@Produce		json
//	@Security		BearerAuth
//	@Param			barcode		query		string	false	"Exact barcode"
//	@Param			sku			query		string	false	"Exact SKU (case-insensitive)"
//	@Param			colour		query		string	false	"Colour name contains"
//	@Param			product_id	query		string	false	"Product ID"	format(uuid)
//	@Param			low_stock	query		bool	false	"Only colours at or below their reorder level"
//	@Param			page		query		int		false	"Page (1-based)"	minimum(1)	default(1)
//	@Param			limit		query		int		false	"Items per page"	minimum(1)	maximum(100)	default(20)
//	@Success		200			{object}	httpx.ListResponse[handler.VariantResponse]
//	@Failure		401			{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		422			{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/variants [get]
func (h *CatalogHandler) ListVariants(w http.ResponseWriter, r *http.Request) {
	filter, ferr := parseVariantFilter(r)
	page, perr := httpx.ParsePage(r)
	if err := mergeValidation(ferr, perr); err != nil {
		writeError(w, r, err)
		return
	}
	vs, total, err := h.svc.ListVariants(r.Context(), filter, page)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]VariantResponse, len(vs))
	for i, v := range vs {
		out[i] = toVariantResponse(v)
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ListResponse[VariantResponse]{
		Data: out, Meta: httpx.Meta{Page: page.Page, Limit: page.Limit, Total: total},
	})
}

// GetVariant handles GET /api/v1/variants/{id}.
//
//	@Summary		Get a colour with stock figures
//	@Description	`stock_value` is admin-only.
//	@Tags			Variants
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Variant ID"	format(uuid)
//	@Success		200	{object}	httpx.DataResponse[handler.VariantStockResponse]
//	@Failure		401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		404	{object}	httpx.ErrorBody	"Not found"
//	@Router			/variants/{id} [get]
func (h *CatalogHandler) GetVariant(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	v, err := h.svc.GetVariant(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.DataResponse[VariantStockResponse]{Data: toVariantStockResponse(v, isAdmin(r))})
}

// UpdateVariant handles PATCH /api/v1/variants/{id}.
//
//	@Summary		Update a colour
//	@Description	Admin only. Stock levels only change through movements. `null` clears `price_override`.
//	@Tags			Variants
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string							true	"Variant ID"	format(uuid)
//	@Param			body	body		handler.UpdateVariantRequest	true	"Fields to change"
//	@Success		200		{object}	httpx.DataResponse[handler.VariantStockResponse]
//	@Failure		400		{object}	httpx.ErrorBody	"Malformed JSON"
//	@Failure		401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403		{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		404		{object}	httpx.ErrorBody	"Not found"
//	@Failure		409		{object}	httpx.ErrorBody	"Conflict (see error.code)"
//	@Failure		422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/variants/{id} [patch]
func (h *CatalogHandler) UpdateVariant(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req UpdateVariantRequest
	if !decodeAndValidate(w, r, &req) {
		return
	}
	v, err := h.svc.UpdateVariant(r.Context(), principal(r), id, service.UpdateVariantInput{
		ColourName: req.ColourName, ColourHex: req.ColourHex, SKU: req.SKU, Barcode: req.Barcode,
		PriceOverride: req.PriceOverride.domain(), ReorderLevel: req.ReorderLevel,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.DataResponse[VariantStockResponse]{Data: toVariantStockResponse(v, true)})
}

// DeleteVariant handles DELETE /api/v1/variants/{id}. Returns 409
// variant_has_history if the colour has any stock movements.
//
//	@Summary		Delete a colour
//	@Description	Admin only. A colour with stock history cannot be deleted: 409 `variant_has_history`.
//	@Tags			Variants
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Variant ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403	{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		404	{object}	httpx.ErrorBody	"Not found"
//	@Failure		409	{object}	httpx.ErrorBody	"Conflict (see error.code)"
//	@Router			/variants/{id} [delete]
func (h *CatalogHandler) DeleteVariant(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteVariant(r.Context(), principal(r), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
