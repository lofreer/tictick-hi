// Describes the stored coverage of a market's closed K-line series.
package data

import "time"

type MarketCandleSeries struct {
	Exchange  string    `json:"exchange"`
	Symbol    string    `json:"symbol"`
	Interval  string    `json:"interval"`
	From      time.Time `json:"from"`
	To        time.Time `json:"to"`
	Count     int64     `json:"count"`
	UpdatedAt time.Time `json:"updatedAt"`
}
