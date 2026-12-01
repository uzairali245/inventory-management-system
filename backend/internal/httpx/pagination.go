package httpx

import (
	"net/http"
	"strconv"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
)

// Pagination defaults.
const (
	DefaultLimit = 20
	MaxLimit     = 100
)

// Meta is the "meta" block of a collection response.
type Meta struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// DataResponse wraps a single resource: {"data": {...}}.
type DataResponse[T any] struct {
	Data T `json:"data"`
}

// ListResponse wraps a collection: {"data": [...], "meta": {...}}.
type ListResponse[T any] struct {
	Data []T  `json:"data"`
	Meta Meta `json:"meta"`
}

// ParsePage reads ?page= and ?limit=, returning a *domain.ValidationError for
// bad values.
func ParsePage(r *http.Request) (domain.Page, error) {
	p := domain.Page{Page: 1, Limit: DefaultLimit}
	fields := map[string]string{}
	if s := r.URL.Query().Get("page"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			fields["page"] = "must be a positive integer"
		}
		p.Page = n
	}
	if s := r.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > MaxLimit {
			fields["limit"] = "must be between 1 and 100"
		}
		p.Limit = n
	}
	if len(fields) > 0 {
		return domain.Page{}, &domain.ValidationError{Fields: fields}
	}
	return p, nil
}
