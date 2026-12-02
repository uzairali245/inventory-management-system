package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository/dbgen"
)

// CatalogRepo stores categories, products and their colour variants.
type CatalogRepo struct {
	q *dbgen.Queries
}

// NewCatalogRepo creates a CatalogRepo.
func NewCatalogRepo(pool *pgxpool.Pool) *CatalogRepo {
	return &CatalogRepo{q: dbgen.New(pool)}
}

// --- error translation -------------------------------------------------------

// catalogWriteErr turns constraint violations into domain errors with stable codes.
func catalogWriteErr(err error) error {
	code, constraint := pgCode(err)
	switch {
	case code == pgUniqueViolation && constraint == "categories_name_key":
		return &domain.ConflictError{Code: "category_exists", Message: "a category with this name already exists"}
	case code == pgUniqueViolation && constraint == "product_variants_sku_key":
		return &domain.ConflictError{Code: "sku_taken", Message: "another colour already uses this SKU"}
	case code == pgUniqueViolation && constraint == "product_variants_barcode_key":
		return &domain.ConflictError{Code: "barcode_taken", Message: "another colour already uses this barcode"}
	case code == pgUniqueViolation && constraint == "product_variants_product_id_colour_name_key":
		return &domain.ConflictError{Code: "colour_exists", Message: "this product already has a colour with this name"}
	case code == pgForeignKeyViolation && constraint == "products_category_id_fkey":
		return &domain.ValidationError{Fields: map[string]string{"category_id": "does not exist"}}
	case code == pgForeignKeyViolation && constraint == "stock_movements_variant_id_fkey":
		return &domain.ConflictError{Code: "variant_has_history",
			Message: "this colour has stock history and cannot be deleted"}
	}
	return notFound(err)
}

// --- mapping -----------------------------------------------------------------

func intPtr(p *int32) *int {
	if p == nil {
		return nil
	}
	v := int(*p)
	return &v
}

func int32Ptr(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p)
	return &v
}

func decPtr(d decimal.NullDecimal) *decimal.Decimal {
	if !d.Valid {
		return nil
	}
	v := d.Decimal
	return &v
}

func nullDec(p *decimal.Decimal) decimal.NullDecimal {
	if p == nil {
		return decimal.NullDecimal{}
	}
	return decimal.NewNullDecimal(*p)
}

func toProduct(p dbgen.Product, categoryName *string) domain.Product {
	return domain.Product{
		ID: p.ID, Name: p.Name, Description: p.Description,
		CategoryID: p.CategoryID, CategoryName: categoryName,
		Material: p.Material, Style: p.Style,
		LengthCm: intPtr(p.LengthCm), WidthCm: intPtr(p.WidthCm),
		BasePrice: p.BasePrice, CostPrice: p.CostPrice, ImageURL: p.ImageUrl,
		IsActive: p.IsActive, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func toVariant(v dbgen.ProductVariant) domain.Variant {
	return domain.Variant{
		ID: v.ID, ProductID: v.ProductID, ColourName: v.ColourName, ColourHex: v.ColourHex,
		SKU: v.Sku, Barcode: v.Barcode, PriceOverride: decPtr(v.PriceOverride),
		QuantityOnHand: int(v.QuantityOnHand), ReorderLevel: int(v.ReorderLevel),
		CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}
}

func toVariantStock(s dbgen.VariantStockSummary) domain.VariantStock {
	return domain.VariantStock{
		VariantID: s.VariantID, ProductID: s.ProductID, ColourName: s.ColourName, ColourHex: s.ColourHex,
		SKU: s.Sku, Barcode: s.Barcode, UnitPrice: s.UnitPrice,
		UnitsLeft: int(s.UnitsLeft), ReorderLevel: int(s.ReorderLevel), IsLowStock: s.IsLowStock,
		UnitsReceived: int(s.UnitsReceived), UnitsSold: int(s.UnitsSold), UnitsReturned: int(s.UnitsReturned),
		UnitsDamaged: int(s.UnitsDamaged), UnitsAdjusted: int(s.UnitsAdjusted),
		Revenue: s.Revenue, StockValue: s.StockValue,
	}
}

// --- categories --------------------------------------------------------------

// ListCategories returns all categories by name.
func (r *CatalogRepo) ListCategories(ctx context.Context) ([]domain.Category, error) {
	rows, err := r.q.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Category, len(rows))
	for i, c := range rows {
		out[i] = domain.Category{ID: c.ID, Name: c.Name, CreatedAt: c.CreatedAt}
	}
	return out, nil
}

// CreateCategory adds a category.
func (r *CatalogRepo) CreateCategory(ctx context.Context, name string) (domain.Category, error) {
	c, err := r.q.CreateCategory(ctx, name)
	if err != nil {
		return domain.Category{}, catalogWriteErr(err)
	}
	return domain.Category{ID: c.ID, Name: c.Name, CreatedAt: c.CreatedAt}, nil
}

// RenameCategory changes a category's name.
func (r *CatalogRepo) RenameCategory(ctx context.Context, id uuid.UUID, name string) (domain.Category, error) {
	c, err := r.q.UpdateCategory(ctx, dbgen.UpdateCategoryParams{ID: id, Name: name})
	if err != nil {
		return domain.Category{}, catalogWriteErr(err)
	}
	return domain.Category{ID: c.ID, Name: c.Name, CreatedAt: c.CreatedAt}, nil
}

// DeleteCategory removes a category; its products become uncategorised.
func (r *CatalogRepo) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	n, err := r.q.DeleteCategory(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// --- products ----------------------------------------------------------------

// ProductUpdate holds optional product changes.
type ProductUpdate struct {
	Name        *string
	Description *string
	CategoryID  domain.Optional[uuid.UUID]
	Material    *string
	Style       *string
	LengthCm    domain.Optional[int]
	WidthCm     domain.Optional[int]
	BasePrice   *decimal.Decimal
	CostPrice   *decimal.Decimal
	ImageURL    domain.Optional[string]
	IsActive    *bool
}

// CreateProduct inserts a product.
func (r *CatalogRepo) CreateProduct(ctx context.Context, p domain.Product) (domain.Product, error) {
	row, err := r.q.CreateProduct(ctx, dbgen.CreateProductParams{
		Name: p.Name, Description: p.Description, CategoryID: p.CategoryID,
		Material: p.Material, Style: p.Style,
		LengthCm: int32Ptr(p.LengthCm), WidthCm: int32Ptr(p.WidthCm),
		BasePrice: p.BasePrice, CostPrice: p.CostPrice, ImageUrl: p.ImageURL,
	})
	if err != nil {
		return domain.Product{}, catalogWriteErr(err)
	}
	return r.GetProduct(ctx, row.ID) // re-read for the category name
}

// GetProduct returns a product with its category name.
func (r *CatalogRepo) GetProduct(ctx context.Context, id uuid.UUID) (domain.Product, error) {
	row, err := r.q.GetProduct(ctx, id)
	if err != nil {
		return domain.Product{}, notFound(err)
	}
	return toProduct(dbgen.Product{
		ID: row.ID, Name: row.Name, Description: row.Description, CategoryID: row.CategoryID,
		Material: row.Material, Style: row.Style, LengthCm: row.LengthCm, WidthCm: row.WidthCm,
		BasePrice: row.BasePrice, CostPrice: row.CostPrice, ImageUrl: row.ImageUrl,
		IsActive: row.IsActive, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, row.CategoryName), nil
}

func activeFilter(s domain.ProductStatus) *bool {
	switch s {
	case domain.ProductStatusArchived:
		f := false
		return &f
	case domain.ProductStatusAll:
		return nil
	default:
		t := true
		return &t
	}
}

// ListProducts returns a filtered page of products with their colours, and
// the total number of matches.
func (r *CatalogRepo) ListProducts(ctx context.Context, f domain.ProductFilter, p domain.Page) ([]domain.ProductListItem, int, error) {
	active := activeFilter(f.Status)
	rows, err := r.q.ListProducts(ctx, dbgen.ListProductsParams{
		Search: f.Search, Material: f.Material, Style: f.Style, CategoryID: f.CategoryID,
		IsActive: active, LowStockOnly: f.LowStockOnly, Sort: f.Sort,
		Lim: int32(p.Limit), Off: int32(p.Offset()),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list products: %w", err)
	}
	total, err := r.q.CountProducts(ctx, dbgen.CountProductsParams{
		Search: f.Search, Material: f.Material, Style: f.Style, CategoryID: f.CategoryID,
		IsActive: active, LowStockOnly: f.LowStockOnly,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("count products: %w", err)
	}

	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	byProduct := map[uuid.UUID][]domain.Variant{}
	if len(ids) > 0 {
		vs, err := r.q.ListVariantsByProductIDs(ctx, ids)
		if err != nil {
			return nil, 0, fmt.Errorf("list variants: %w", err)
		}
		for _, v := range vs {
			byProduct[v.ProductID] = append(byProduct[v.ProductID], toVariant(v))
		}
	}

	out := make([]domain.ProductListItem, len(rows))
	for i, row := range rows {
		variants := byProduct[row.ID]
		if variants == nil {
			variants = []domain.Variant{}
		}
		out[i] = domain.ProductListItem{
			Product: toProduct(dbgen.Product{
				ID: row.ID, Name: row.Name, Description: row.Description, CategoryID: row.CategoryID,
				Material: row.Material, Style: row.Style, LengthCm: row.LengthCm, WidthCm: row.WidthCm,
				BasePrice: row.BasePrice, CostPrice: row.CostPrice, ImageUrl: row.ImageUrl,
				IsActive: row.IsActive, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
			}, row.CategoryName),
			VariantCount: int(row.VariantCount),
			UnitsInStock: int(row.UnitsInStock),
			HasLowStock:  row.HasLowStock,
			Variants:     variants,
		}
	}
	return out, int(total), nil
}

// UpdateProduct applies a partial update.
func (r *CatalogRepo) UpdateProduct(ctx context.Context, id uuid.UUID, u ProductUpdate) (domain.Product, error) {
	params := dbgen.UpdateProductParams{
		ID: id, Name: u.Name, Description: u.Description, Material: u.Material, Style: u.Style,
		CategoryID: u.CategoryID.Value, ClearCategory: u.CategoryID.Clear(),
		LengthCm: int32Ptr(u.LengthCm.Value), ClearLengthCm: u.LengthCm.Clear(),
		WidthCm: int32Ptr(u.WidthCm.Value), ClearWidthCm: u.WidthCm.Clear(),
		BasePrice: nullDec(u.BasePrice), CostPrice: nullDec(u.CostPrice),
		ImageUrl: u.ImageURL.Value, ClearImageUrl: u.ImageURL.Clear(),
		IsActive: u.IsActive,
	}
	if _, err := r.q.UpdateProduct(ctx, params); err != nil {
		return domain.Product{}, catalogWriteErr(err)
	}
	return r.GetProduct(ctx, id)
}

// ArchiveProduct soft-deletes a product. Archiving an archived product is a no-op.
func (r *CatalogRepo) ArchiveProduct(ctx context.Context, id uuid.UUID) error {
	n, err := r.q.SoftDeleteProduct(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		if _, err := r.q.GetProduct(ctx, id); err != nil {
			return notFound(err)
		}
	}
	return nil
}

// ProductStock returns every colour of a product with its stock figures.
func (r *CatalogRepo) ProductStock(ctx context.Context, productID uuid.UUID) ([]domain.VariantStock, error) {
	rows, err := r.q.ListStockSummaryByProduct(ctx, productID)
	if err != nil {
		return nil, err
	}
	vs, err := r.q.ListVariantsByProductIDs(ctx, []uuid.UUID{productID})
	if err != nil {
		return nil, err
	}
	meta := make(map[uuid.UUID]dbgen.ProductVariant, len(vs))
	for _, v := range vs {
		meta[v.ID] = v
	}
	out := make([]domain.VariantStock, len(rows))
	for i, row := range rows {
		s := toVariantStock(row)
		m := meta[row.VariantID]
		s.PriceOverride = decPtr(m.PriceOverride)
		s.CreatedAt, s.UpdatedAt = m.CreatedAt, m.UpdatedAt
		out[i] = s
	}
	return out, nil
}

// --- variants ----------------------------------------------------------------

// VariantUpdate holds optional colour changes.
type VariantUpdate struct {
	ColourName    *string
	ColourHex     *string
	SKU           *string
	Barcode       *string
	PriceOverride domain.Optional[decimal.Decimal]
	ReorderLevel  *int
}

// CreateVariant adds a colour to a product.
func (r *CatalogRepo) CreateVariant(ctx context.Context, v domain.Variant) (domain.Variant, error) {
	row, err := r.q.CreateVariant(ctx, dbgen.CreateVariantParams{
		ProductID: v.ProductID, ColourName: v.ColourName, ColourHex: v.ColourHex,
		Sku: v.SKU, Barcode: v.Barcode, PriceOverride: nullDec(v.PriceOverride),
		ReorderLevel: int32(v.ReorderLevel),
	})
	if err != nil {
		return domain.Variant{}, catalogWriteErr(err)
	}
	return toVariant(row), nil
}

// GetVariantStock returns one colour with its stock figures.
func (r *CatalogRepo) GetVariantStock(ctx context.Context, id uuid.UUID) (domain.VariantStock, error) {
	row, err := r.q.GetVariantDetail(ctx, id)
	if err != nil {
		return domain.VariantStock{}, notFound(err)
	}
	s := toVariantStock(dbgen.VariantStockSummary{
		VariantID: row.VariantID, ProductID: row.ProductID, ColourName: row.ColourName, ColourHex: row.ColourHex,
		Sku: row.Sku, Barcode: row.Barcode, UnitPrice: row.UnitPrice, UnitsLeft: row.UnitsLeft,
		ReorderLevel: row.ReorderLevel, IsLowStock: row.IsLowStock, UnitsReceived: row.UnitsReceived,
		UnitsSold: row.UnitsSold, UnitsReturned: row.UnitsReturned, UnitsDamaged: row.UnitsDamaged,
		UnitsAdjusted: row.UnitsAdjusted, Revenue: row.Revenue, StockValue: row.StockValue,
	})
	s.ProductName = row.ProductName
	s.PriceOverride = decPtr(row.PriceOverride)
	s.CreatedAt, s.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return s, nil
}

// ListVariants searches colours across products.
func (r *CatalogRepo) ListVariants(ctx context.Context, f domain.VariantFilter, p domain.Page) ([]domain.Variant, int, error) {
	rows, err := r.q.ListVariants(ctx, dbgen.ListVariantsParams{
		ProductID: f.ProductID, Barcode: f.Barcode, Sku: f.SKU, Colour: f.Colour,
		LowStockOnly: f.LowStockOnly, Lim: int32(p.Limit), Off: int32(p.Offset()),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list variants: %w", err)
	}
	total, err := r.q.CountVariants(ctx, dbgen.CountVariantsParams{
		ProductID: f.ProductID, Barcode: f.Barcode, Sku: f.SKU, Colour: f.Colour, LowStockOnly: f.LowStockOnly,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("count variants: %w", err)
	}
	out := make([]domain.Variant, len(rows))
	for i, row := range rows {
		v := toVariant(dbgen.ProductVariant{
			ID: row.ID, ProductID: row.ProductID, ColourName: row.ColourName, ColourHex: row.ColourHex,
			Sku: row.Sku, Barcode: row.Barcode, PriceOverride: row.PriceOverride,
			QuantityOnHand: row.QuantityOnHand, ReorderLevel: row.ReorderLevel,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
		v.ProductName, v.ProductIsActive, v.UnitPrice = row.ProductName, row.ProductIsActive, row.UnitPrice
		out[i] = v
	}
	return out, int(total), nil
}

// UpdateVariant applies a partial update.
func (r *CatalogRepo) UpdateVariant(ctx context.Context, id uuid.UUID, u VariantUpdate) (domain.Variant, error) {
	params := dbgen.UpdateVariantParams{
		ID: id, ColourName: u.ColourName, ColourHex: u.ColourHex, Sku: u.SKU, Barcode: u.Barcode,
		PriceOverride:      nullDec(u.PriceOverride.Value),
		ClearPriceOverride: u.PriceOverride.Clear(),
		ReorderLevel:       int32Ptr(u.ReorderLevel),
	}
	row, err := r.q.UpdateVariant(ctx, params)
	if err != nil {
		return domain.Variant{}, catalogWriteErr(err)
	}
	return toVariant(row), nil
}

// DeleteVariant removes a colour that has no stock history.
func (r *CatalogRepo) DeleteVariant(ctx context.Context, id uuid.UUID) error {
	n, err := r.q.DeleteVariant(ctx, id)
	if err != nil {
		return catalogWriteErr(err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
