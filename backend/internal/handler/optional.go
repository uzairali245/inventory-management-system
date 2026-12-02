package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/shopspring/decimal"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
)

// optional is a JSON PATCH field that remembers whether it was sent and
// whether it was null: absent = leave unchanged, null = clear, value = set.
type optional[T any] struct {
	set   bool
	value *T
}

func (o *optional[T]) UnmarshalJSON(b []byte) error {
	o.set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.value = &v
	return nil
}

func (o optional[T]) domain() domain.Optional[T] {
	return domain.Optional[T]{Set: o.set, Value: o.value}
}

// maxMoney is the largest value numeric(10,2) can hold.
var maxMoney = decimal.RequireFromString("99999999.99")

// checkMoney validates a price: 0 to 99,999,999.99 with at most 2 decimals.
func checkMoney(fields map[string]string, name string, d *decimal.Decimal) {
	switch {
	case d == nil:
	case d.IsNegative():
		fields[name] = "must not be negative"
	case d.GreaterThan(maxMoney):
		fields[name] = "is too large"
	case !d.Equal(d.Round(2)):
		fields[name] = "must have at most 2 decimal places"
	}
}

// checkDimension validates an optional size in centimetres.
func checkDimension(fields map[string]string, name string, v *int) {
	if v != nil && (*v < 1 || *v > 1000) {
		fields[name] = "must be between 1 and 1000"
	}
}

// checkImageURL accepts absolute http(s) URLs up to 2048 characters.
func checkImageURL(fields map[string]string, name string, v *string) {
	if v == nil {
		return
	}
	u, err := url.ParseRequestURI(*v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(*v) > 2048 {
		fields[name] = fmt.Sprintf("must be an http(s) URL (max %d characters)", 2048)
	}
}

// Money is a decimal that serialises as a JSON string with exactly two
// decimal places ("12.90", "135.00"), never as a float.
type Money decimal.Decimal

// MarshalJSON implements json.Marshaler.
func (m Money) MarshalJSON() ([]byte, error) {
	return []byte(`"` + decimal.Decimal(m).StringFixed(2) + `"`), nil
}

func money(d decimal.Decimal) Money { return Money(d) }

func moneyPtr(d *decimal.Decimal) *Money {
	if d == nil {
		return nil
	}
	m := Money(*d)
	return &m
}
