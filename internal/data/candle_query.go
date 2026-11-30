package data

import (
	"fmt"
	"strings"
	"time"
)

type CandleQuery struct {
	Exchange             string
	Symbol               string
	Interval             string
	From                 *time.Time
	To                   *time.Time
	Limit                int
	IncludeCurrent       bool
	AggregateFromMinutes bool
	FillMissingMinutes   bool
}

const (
	DefaultCandleLimit = 1000
	MaxCandleLimit     = 5000

	DefaultMarketCandleGapScanLimit = 20
	MaxMarketCandleGapScanLimit     = 100

	DefaultMarketCandleInvalidIssueScanLimit = 20
	MaxMarketCandleInvalidIssueScanLimit     = 100
)

func NormalizeCandleLimit(limit int) int {
	if limit <= 0 {
		return DefaultCandleLimit
	}
	if limit > MaxCandleLimit {
		return MaxCandleLimit
	}
	return limit
}

func NormalizeMarketCandleGapScanLimit(limit int) int {
	if limit <= 0 {
		return DefaultMarketCandleGapScanLimit
	}
	if limit > MaxMarketCandleGapScanLimit {
		return MaxMarketCandleGapScanLimit
	}
	return limit
}

func NormalizeMarketCandleInvalidIssueScanLimit(limit int) int {
	if limit <= 0 {
		return DefaultMarketCandleInvalidIssueScanLimit
	}
	if limit > MaxMarketCandleInvalidIssueScanLimit {
		return MaxMarketCandleInvalidIssueScanLimit
	}
	return limit
}

func ValidateCandleQueryTarget(query CandleQuery) error {
	if strings.TrimSpace(query.Exchange) == "" ||
		strings.TrimSpace(query.Symbol) == "" ||
		strings.TrimSpace(query.Interval) == "" {
		return fmt.Errorf("exchange, symbol and interval are required")
	}
	if _, err := parseCandleInterval(query.Interval); err != nil {
		return err
	}
	return nil
}

func ValidateCandleQueryRange(query CandleQuery) error {
	period, err := parseCandleInterval(query.Interval)
	if err != nil {
		return err
	}

	if query.From == nil || query.To == nil {
		return nil
	}
	if query.To.Before(*query.From) {
		return fmt.Errorf("from must be before or equal to to")
	}

	from, to := query.From.UTC(), query.To.UTC()
	if period.fixed == 0 {
		from, to = period.align(from), period.align(to)
	}
	if to.After(period.shift(from, MaxCandleLimit-1)) {
		return fmt.Errorf("time range must cover at most %d candles for interval %s", MaxCandleLimit, query.Interval)
	}
	return nil
}

func MaxCandleQuerySpan(intervalDuration time.Duration) time.Duration {
	return intervalDuration * time.Duration(MaxCandleLimit-1)
}
