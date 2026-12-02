package handler

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
)

// queryParser reads optional query parameters, collecting every problem so
// the client gets one 422 listing all bad parameters.
type queryParser struct {
	r      *http.Request
	fields map[string]string
}

func newQueryParser(r *http.Request) *queryParser {
	return &queryParser{r: r, fields: map[string]string{}}
}

func (q *queryParser) str(name string, maxLen int) *string {
	v := strings.TrimSpace(q.r.URL.Query().Get(name))
	if v == "" {
		return nil
	}
	if len(v) > maxLen {
		q.fields[name] = "is too long"
		return nil
	}
	return &v
}

func (q *queryParser) oneOf(name string, allowed []string) *string {
	v := q.str(name, 64)
	if v != nil && !slices.Contains(allowed, *v) {
		q.fields[name] = "must be one of: " + strings.Join(allowed, ", ")
		return nil
	}
	return v
}

func (q *queryParser) uuid(name string) *uuid.UUID {
	v := q.str(name, 64)
	if v == nil {
		return nil
	}
	id, err := uuid.Parse(*v)
	if err != nil {
		q.fields[name] = "must be a UUID"
		return nil
	}
	return &id
}

func (q *queryParser) boolean(name string) bool {
	v := q.str(name, 8)
	if v == nil {
		return false
	}
	b, err := strconv.ParseBool(*v)
	if err != nil {
		q.fields[name] = "must be true or false"
	}
	return b
}

func (q *queryParser) err() error {
	if len(q.fields) == 0 {
		return nil
	}
	return &domain.ValidationError{Fields: q.fields}
}

func parseProductFilter(r *http.Request) (domain.ProductFilter, error) {
	q := newQueryParser(r)
	f := domain.ProductFilter{
		Search:       q.str("search", 100),
		Material:     q.oneOf("material", domain.Materials),
		Style:        q.oneOf("style", domain.Styles),
		CategoryID:   q.uuid("category_id"),
		LowStockOnly: q.boolean("low_stock"),
		Status:       domain.ProductStatusActive,
		Sort:         "name",
	}
	if s := q.oneOf("status", []string{"active", "archived", "all"}); s != nil {
		f.Status = domain.ProductStatus(*s)
	}
	if s := q.oneOf("sort", domain.ProductSorts); s != nil {
		f.Sort = *s
	}
	return f, q.err()
}

func parseVariantFilter(r *http.Request) (domain.VariantFilter, error) {
	q := newQueryParser(r)
	f := domain.VariantFilter{
		ProductID:    q.uuid("product_id"),
		Barcode:      q.str("barcode", 64),
		SKU:          q.str("sku", 64),
		Colour:       q.str("colour", 50),
		LowStockOnly: q.boolean("low_stock"),
	}
	return f, q.err()
}
