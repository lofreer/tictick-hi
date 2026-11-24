// Verifies that the inventory comes from closed market candles, including those with no sync task.
package postgres

import (
	"testing"
	"time"
)

func TestIntegrationListMarketCandleSeries(t *testing.T) {
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()

	start := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	symbol := integrationSymbol("MCS")
	cleanupMarketCandles(t, store, symbol)
	first := integrationGapScanCandle(symbol, start, 0)
	last := integrationGapScanCandle(symbol, start, 2)
	open := integrationGapScanCandle(symbol, start, 3)
	open.IsClosed = false
	otherInterval := integrationGapScanCandle(symbol, start, 0)
	otherInterval.Interval = "5m"
	otherInterval.CloseTime = start.Add(5 * time.Minute)
	insertIntegrationCandle(t, ctx, store, first)
	insertIntegrationCandle(t, ctx, store, last)
	insertIntegrationCandle(t, ctx, store, open)
	insertIntegrationCandle(t, ctx, store, otherInterval)

	series, err := store.ListMarketCandleSeries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]int64{}
	for _, row := range series {
		if row.Symbol != symbol {
			continue
		}
		found[row.Interval] = row.Count
		if row.Interval == "1m" && (!row.From.Equal(first.OpenTime) || !row.To.Equal(last.CloseTime)) {
			t.Fatalf("unexpected coverage: %#v", row)
		}
	}
	if len(found) != 2 || found["1m"] != 2 || found["5m"] != 1 {
		t.Fatalf("unexpected candle counts: %v", found)
	}
}
