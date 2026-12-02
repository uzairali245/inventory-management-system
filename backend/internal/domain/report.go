package domain

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Summary is the dashboard's headline figures. Catalogue figures cover active
// products; sales figures are net of returns over rolling windows.
type Summary struct {
	SKUCount        int
	UnitsInStock    int
	StockValue      decimal.Decimal // at cost
	RetailValue     decimal.Decimal // at selling price
	LowStockCount   int
	OutOfStockCount int
	UnitsSold7d     int
	UnitsSold30d    int
	Revenue7d       decimal.Decimal
	Revenue30d      decimal.Decimal
}

// LowStockItem is a colour at or below its reorder level, with reorder advice.
type LowStockItem struct {
	VariantID    uuid.UUID
	ProductID    uuid.UUID
	ProductName  string
	ColourName   string
	ColourHex    string
	SKU          string
	Barcode      string
	UnitsLeft    int
	ReorderLevel int
	UnitsSold30d int

	AvgDailySales     float64 // over the last 30 days
	DaysOfCover       *int    // nil when nothing has sold recently
	SuggestedOrderQty int
}

// TopSeller is a product or colour ranked by net units sold.
type TopSeller struct {
	ProductID   uuid.UUID
	ProductName string
	// Set when grouping by colour.
	VariantID  *uuid.UUID
	SKU        string
	ColourName string
	ColourHex  string

	UnitsSold int
	Revenue   decimal.Decimal
}

// DailySales is one day of the sales-over-time series (UTC days).
type DailySales struct {
	Day       time.Time
	UnitsSold int
	Revenue   decimal.Decimal
}

// Period is a reporting window in whole days, written like "30d".
type Period struct {
	Days int
}

// Periods are the windows reports accept.
var Periods = []string{"7d", "30d", "90d", "365d"}

// ParsePeriod parses one of Periods.
func ParsePeriod(s string) (Period, error) {
	if !slices.Contains(Periods, s) {
		return Period{}, fmt.Errorf("must be one of: %s", strings.Join(Periods, ", "))
	}
	n, _ := strconv.Atoi(strings.TrimSuffix(s, "d"))
	return Period{Days: n}, nil
}

func (p Period) String() string { return fmt.Sprintf("%dd", p.Days) }

// GroupBy selects how top sellers are grouped.
type GroupBy string

// Top-seller groupings.
const (
	GroupByProduct GroupBy = "product"
	GroupByColour  GroupBy = "colour"
)
