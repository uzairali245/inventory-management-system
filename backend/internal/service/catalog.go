package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository"
)

// CatalogService manages categories, products (hijab designs) and their
// colour variants. Reads are open to every logged-in user; writes need admin.
type CatalogService struct {
	repo       CatalogRepository
	newBarcode func() (string, error)
}

// NewCatalogService creates a CatalogService.
func NewCatalogService(repo CatalogRepository) *CatalogService {
	return &CatalogService{repo: repo, newBarcode: domain.NewInStoreEAN13}
}

// WithBarcodeGenerator overrides barcode generation (tests only).
func (s *CatalogService) WithBarcodeGenerator(f func() (string, error)) *CatalogService {
	c := *s
	c.newBarcode = f
	return &c
}

func requireAdmin(actor domain.Principal) error {
	if !actor.IsAdmin() {
		return domain.ErrForbidden
	}
	return nil
}

// --- categories --------------------------------------------------------------

// ListCategories returns all categories.
func (s *CatalogService) ListCategories(ctx context.Context) ([]domain.Category, error) {
	return s.repo.ListCategories(ctx)
}

// CreateCategory adds a category.
func (s *CatalogService) CreateCategory(ctx context.Context, actor domain.Principal, name string) (domain.Category, error) {
	if err := requireAdmin(actor); err != nil {
		return domain.Category{}, err
	}
	return s.repo.CreateCategory(ctx, strings.TrimSpace(name))
}

// RenameCategory renames a category.
func (s *CatalogService) RenameCategory(ctx context.Context, actor domain.Principal, id uuid.UUID, name string) (domain.Category, error) {
	if err := requireAdmin(actor); err != nil {
		return domain.Category{}, err
	}
	return s.repo.RenameCategory(ctx, id, strings.TrimSpace(name))
}

// DeleteCategory removes a category; its products become uncategorised.
func (s *CatalogService) DeleteCategory(ctx context.Context, actor domain.Principal, id uuid.UUID) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	return s.repo.DeleteCategory(ctx, id)
}

// --- products ----------------------------------------------------------------

// CreateProductInput is a new hijab design.
type CreateProductInput struct {
	Name        string
	Description string
	CategoryID  *uuid.UUID
	Material    string
	Style       string
	LengthCm    *int
	WidthCm     *int
	BasePrice   decimal.Decimal
	CostPrice   decimal.Decimal
	ImageURL    *string
}

// UpdateProductInput holds optional product changes.
type UpdateProductInput = repository.ProductUpdate

// ListProducts returns a filtered page of products with their colours.
func (s *CatalogService) ListProducts(ctx context.Context, f domain.ProductFilter, p domain.Page) ([]domain.ProductListItem, int, error) {
	if f.Status == "" {
		f.Status = domain.ProductStatusActive
	}
	return s.repo.ListProducts(ctx, f, p)
}

// GetProduct returns a product with every colour's stock figures.
func (s *CatalogService) GetProduct(ctx context.Context, id uuid.UUID) (domain.ProductDetail, error) {
	p, err := s.repo.GetProduct(ctx, id)
	if err != nil {
		return domain.ProductDetail{}, err
	}
	stock, err := s.repo.ProductStock(ctx, id)
	if err != nil {
		return domain.ProductDetail{}, fmt.Errorf("load stock: %w", err)
	}
	return domain.ProductDetail{Product: p, Variants: stock}, nil
}

// CreateProduct adds a hijab design.
func (s *CatalogService) CreateProduct(ctx context.Context, actor domain.Principal, in CreateProductInput) (domain.Product, error) {
	if err := requireAdmin(actor); err != nil {
		return domain.Product{}, err
	}
	return s.repo.CreateProduct(ctx, domain.Product{
		Name: strings.TrimSpace(in.Name), Description: strings.TrimSpace(in.Description),
		CategoryID: in.CategoryID, Material: in.Material, Style: in.Style,
		LengthCm: in.LengthCm, WidthCm: in.WidthCm,
		BasePrice: in.BasePrice, CostPrice: in.CostPrice, ImageURL: in.ImageURL,
	})
}

// UpdateProduct changes a product. Setting is_active=true restores an
// archived product.
func (s *CatalogService) UpdateProduct(ctx context.Context, actor domain.Principal, id uuid.UUID, in UpdateProductInput) (domain.Product, error) {
	if err := requireAdmin(actor); err != nil {
		return domain.Product{}, err
	}
	in.Name = trimPtr(in.Name)
	in.Description = trimPtr(in.Description)
	return s.repo.UpdateProduct(ctx, id, in)
}

// ArchiveProduct soft-deletes a product: it disappears from the default list
// but keeps its colours and history.
func (s *CatalogService) ArchiveProduct(ctx context.Context, actor domain.Principal, id uuid.UUID) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	return s.repo.ArchiveProduct(ctx, id)
}

// --- variants ----------------------------------------------------------------

// CreateVariantInput is a new colour. An empty Barcode generates an in-store EAN-13.
type CreateVariantInput struct {
	ColourName    string
	ColourHex     string
	SKU           string
	Barcode       string
	PriceOverride *decimal.Decimal
	ReorderLevel  *int
}

// UpdateVariantInput holds optional colour changes.
type UpdateVariantInput = repository.VariantUpdate

// DefaultReorderLevel is used when a new colour does not specify one.
const DefaultReorderLevel = 5

const maxBarcodeAttempts = 5

// ProductVariants returns a product's colours with stock figures.
func (s *CatalogService) ProductVariants(ctx context.Context, productID uuid.UUID) ([]domain.VariantStock, error) {
	if _, err := s.repo.GetProduct(ctx, productID); err != nil {
		return nil, err
	}
	return s.repo.ProductStock(ctx, productID)
}

// CreateVariant adds a colour to a product and returns it with its (empty)
// stock figures.
func (s *CatalogService) CreateVariant(ctx context.Context, actor domain.Principal, productID uuid.UUID, in CreateVariantInput) (domain.VariantStock, error) {
	if err := requireAdmin(actor); err != nil {
		return domain.VariantStock{}, err
	}
	p, err := s.repo.GetProduct(ctx, productID)
	if err != nil {
		return domain.VariantStock{}, err
	}
	if !p.IsActive {
		return domain.VariantStock{}, &domain.ConflictError{Code: "product_archived",
			Message: "restore this product before adding colours"}
	}

	barcode := strings.TrimSpace(in.Barcode)
	if err := checkBarcode(barcode); err != nil {
		return domain.VariantStock{}, err
	}
	reorder := DefaultReorderLevel
	if in.ReorderLevel != nil {
		reorder = *in.ReorderLevel
	}
	v := domain.Variant{
		ProductID:     productID,
		ColourName:    strings.TrimSpace(in.ColourName),
		ColourHex:     strings.ToUpper(in.ColourHex),
		SKU:           normaliseSKU(in.SKU),
		PriceOverride: in.PriceOverride,
		ReorderLevel:  reorder,
	}

	created, err := s.insertVariant(ctx, v, barcode)
	if err != nil {
		return domain.VariantStock{}, err
	}
	return s.repo.GetVariantStock(ctx, created.ID)
}

func (s *CatalogService) insertVariant(ctx context.Context, v domain.Variant, barcode string) (domain.Variant, error) {
	if barcode != "" {
		v.Barcode = barcode
		return s.repo.CreateVariant(ctx, v)
	}
	// Generated barcodes are random; retry on the (tiny) chance of a clash.
	for range maxBarcodeAttempts {
		var err error
		if v.Barcode, err = s.newBarcode(); err != nil {
			return domain.Variant{}, fmt.Errorf("generate barcode: %w", err)
		}
		created, err := s.repo.CreateVariant(ctx, v)
		if !isConflict(err, "barcode_taken") {
			return created, err
		}
	}
	return domain.Variant{}, errors.New("could not generate a unique barcode")
}

// GetVariant returns one colour with its stock figures.
func (s *CatalogService) GetVariant(ctx context.Context, id uuid.UUID) (domain.VariantStock, error) {
	return s.repo.GetVariantStock(ctx, id)
}

// ListVariants searches colours. A barcode filter is the scan lookup.
func (s *CatalogService) ListVariants(ctx context.Context, f domain.VariantFilter, p domain.Page) ([]domain.Variant, int, error) {
	if f.SKU != nil {
		sku := normaliseSKU(*f.SKU)
		f.SKU = &sku
	}
	return s.repo.ListVariants(ctx, f, p)
}

// UpdateVariant changes a colour's details. Stock levels only change through
// stock movements.
func (s *CatalogService) UpdateVariant(ctx context.Context, actor domain.Principal, id uuid.UUID, in UpdateVariantInput) (domain.VariantStock, error) {
	if err := requireAdmin(actor); err != nil {
		return domain.VariantStock{}, err
	}
	if in.Barcode != nil {
		b := strings.TrimSpace(*in.Barcode)
		if b == "" {
			return domain.VariantStock{}, &domain.ValidationError{Fields: map[string]string{"barcode": "is required"}}
		}
		if err := checkBarcode(b); err != nil {
			return domain.VariantStock{}, err
		}
		in.Barcode = &b
	}
	in.ColourName = trimPtr(in.ColourName)
	if in.ColourHex != nil {
		h := strings.ToUpper(*in.ColourHex)
		in.ColourHex = &h
	}
	if in.SKU != nil {
		sku := normaliseSKU(*in.SKU)
		in.SKU = &sku
	}
	if _, err := s.repo.UpdateVariant(ctx, id, in); err != nil {
		return domain.VariantStock{}, err
	}
	return s.repo.GetVariantStock(ctx, id)
}

// DeleteVariant removes a colour. Colours with stock history cannot be
// deleted (the ledger is permanent).
func (s *CatalogService) DeleteVariant(ctx context.Context, actor domain.Principal, id uuid.UUID) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	return s.repo.DeleteVariant(ctx, id)
}

// --- helpers -----------------------------------------------------------------

// checkBarcode rejects 13-digit barcodes with a wrong EAN-13 check digit
// (almost always a typo or a misread).
func checkBarcode(b string) error {
	if len(b) == 13 && domain.IsAllDigits(b) && !domain.ValidEAN13(b) {
		return &domain.ValidationError{Fields: map[string]string{"barcode": "invalid EAN-13 check digit"}}
	}
	return nil
}

func normaliseSKU(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func isConflict(err error, code string) bool {
	var c *domain.ConflictError
	return errors.As(err, &c) && c.Code == code
}
