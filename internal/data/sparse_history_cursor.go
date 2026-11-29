package data

import "time"

// SparseHistoryCursor advances over gaps only to a closed candle in the fetched batch.
func SparseHistoryCursor(candles []Candle, previous *time.Time) *time.Time {
	var latest *time.Time
	for _, candle := range candles {
		open := candle.OpenTime.UTC()
		if candle.IsClosed && (previous == nil || open.After(*previous)) && (latest == nil || open.After(*latest)) {
			latest = &open
		}
	}
	return latest
}
