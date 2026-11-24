// Verifies that the authenticated market route exposes the stored candle inventory.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (repository *fakeRepository) ListMarketCandleSeries(context.Context) ([]data.MarketCandleSeries, error) {
	series := []data.MarketCandleSeries{}
	for _, candle := range repository.candles {
		if !candle.IsClosed {
			continue
		}
		series = append(series, data.MarketCandleSeries{
			Exchange: candle.Exchange, Symbol: candle.Symbol, Interval: candle.Interval,
			Count: 1, From: candle.OpenTime, To: candle.CloseTime, UpdatedAt: candle.CloseTime,
		})
	}
	return series, nil
}

func TestListMarketCandleSeries(t *testing.T) {
	repository, server, auth := newAuthenticatedTestServer(t)
	start := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	repository.candles = []data.Candle{{
		Exchange: "okx", Symbol: "BTC-USDT", Interval: "4h",
		OpenTime: start, CloseTime: start.Add(4 * time.Hour), IsClosed: true,
	}}
	recorder := serveAuthenticated(server, auth, http.MethodGet, "/api/market/candle-series", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
	}
	var series []data.MarketCandleSeries
	if err := json.Unmarshal(recorder.Body.Bytes(), &series); err != nil {
		t.Fatal(err)
	}
	if len(series) != 1 || series[0].Symbol != "BTC-USDT" || series[0].Count != 1 || !series[0].From.Equal(start) {
		t.Fatalf("unexpected series: %#v", series)
	}
}
