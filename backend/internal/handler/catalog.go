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
