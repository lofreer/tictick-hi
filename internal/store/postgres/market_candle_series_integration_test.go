// Verifies that the inventory comes from closed market candles, including those with no sync task.
package postgres

import (
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func TestIntegrationListMarketCandleSeries(t *testing.T) {
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()

	start := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	symbol := integrationSymbol("MCS")
	cleanupMarketCandles(t, store, symbol)
	first := integrationGapScanCandle(symbol, start, 0)
	last := integrationGapScanCandle(symbol, start, 1442)
	open := integrationGapScanCandle(symbol, start, 1443)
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

	updateAt := start.Add(3 * 24 * time.Hour)
	if _, err := store.pool.Exec(ctx, `
		UPDATE market_candles SET is_closed = true, updated_at = $1
		WHERE exchange = 'binance' AND symbol = $2 AND interval = '1m' AND open_time = $3
	`, updateAt, symbol, open.OpenTime); err != nil {
		t.Fatal(err)
	}
	assertMinuteInventory := func(count int64, from, to time.Time) {
		t.Helper()
		rows, err := store.ListMarketCandleSeries(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var minuteRow *data.MarketCandleSeries
		for _, row := range rows {
			if row.Symbol == symbol && row.Interval == "1m" {
				minuteRow = &row
				break
			}
		}
		if count == 0 {
			if minuteRow != nil {
				t.Fatalf("inventory should be absent: %#v", minuteRow)
			}
			return
		}
		if minuteRow == nil || minuteRow.Count != count || !minuteRow.From.Equal(from) || !minuteRow.To.Equal(to) {
			t.Fatalf("inventory = %#v, want count %d from %s to %s", minuteRow, count, from, to)
		}
	}
	assertMinuteInventory(3, first.OpenTime, open.CloseTime)
	if _, err := store.pool.Exec(ctx, `
		DELETE FROM market_candles
		WHERE exchange = 'binance' AND symbol = $1 AND interval = '1m' AND open_time >= $2
	`, symbol, last.OpenTime); err != nil {
		t.Fatal(err)
	}
	assertMinuteInventory(1, first.OpenTime, first.CloseTime)
	if _, err := store.pool.Exec(ctx, `
		DELETE FROM market_candles WHERE exchange = 'binance' AND symbol = $1 AND interval = '1m'
	`, symbol); err != nil {
		t.Fatal(err)
	}
	assertMinuteInventory(0, time.Time{}, time.Time{})
}

func TestIntegrationHistoricalCandleRevisionIgnoresLiveTail(t *testing.T) {
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	symbol := integrationSymbol("REV")
	cleanupMarketCandles(t, store, symbol)
	insertIntegrationCandle(t, ctx, store, integrationGapScanCandle(symbol, start, 0))
	insertIntegrationCandle(t, ctx, store, integrationGapScanCandle(symbol, start, 1440))
	query := data.CandleQuery{Exchange: "binance", Symbol: symbol, Interval: "1d", To: &start}
	revision := func() string {
		t.Helper()
		token, err := store.HistoricalCandleRevision(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	before := revision()
	insertIntegrationCandle(t, ctx, store, integrationGapScanCandle(symbol, start, 1441))
	if after := revision(); after != before {
		t.Fatalf("new tail candle changed historical revision: %q -> %q", before, after)
	}
	insertIntegrationCandle(t, ctx, store, integrationGapScanCandle(symbol, start, 1))
	if after := revision(); after == before {
		t.Fatal("historical repair did not change revision")
	}
}
