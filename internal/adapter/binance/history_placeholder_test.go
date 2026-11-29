package binance

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/exchange"
)

func TestFetchCandlesSkipsFullPageOfEarlyHistoryPlaceholders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch start := r.URL.Query().Get("startTime"); start {
		case "1504713600000":
			_, _ = w.Write([]byte(`[[1504713600000,"4619.43","4619.43","4619.43","4619.43","0.00000000",1504713600000,"0",0]]`))
		case "1504713600001":
			// A full-duration zero-volume candle is valid.
			_, _ = w.Write([]byte(`[[1504738800000,"4619.43","4619.43","4619.43","4619.43","0",1504738859999,"0",0]]`))
		default:
			t.Errorf("unexpected startTime %s", start)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	client := NewMarketClientForURL(server.URL, server.Client())
	candles, err := client.FetchCandles(t.Context(), exchange.CandleRequest{
		Exchange: "binance", Symbol: "BTCUSDT", Interval: "1m",
		From: time.UnixMilli(1504713600000), To: time.UnixMilli(1504738860000), Limit: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(candles) != 1 || candles[0].OpenTime.UnixMilli() != 1504738800000 {
		t.Fatalf("candles = %#v, want the full-duration bar only", candles)
	}
}

func TestFetchCandlesPreservesShortHistoricalBarWithTrades(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[
			[1512367140000,"11460.02","11460.03","11459.97","11459.98","1.732709",1512367199999,"19856.85893012",11],
			[1512367200000,"11476.87","11478.00","11476.87","11478.00","0.28948500",1512367220798,"3322.46567959",4],
			[1512370140000,"11464.01","11490.00","11460.00","11460.00","0.63492500",1512370199999,"7280.11074800",9]
		]`))
	}))
	defer server.Close()

	client := NewMarketClientForURL(server.URL, server.Client())
	candles, err := client.FetchCandles(t.Context(), exchange.CandleRequest{
		Exchange: "binance", Symbol: "BTCUSDT", Interval: "1m",
		From: time.UnixMilli(1512367140000), To: time.UnixMilli(1512370200000), Limit: 10,
	})
	if err != nil || len(candles) != 3 {
		t.Fatalf("candles = %#v, err = %v", candles, err)
	}
	bar := candles[1]
	if !bar.IsClosed || bar.CloseTime.UnixMilli() != 1512367260000 ||
		bar.Open != "11476.87" || bar.High != "11478.00" || bar.Low != "11476.87" ||
		bar.Close != "11478.00" || bar.Volume != "0.28948500" {
		t.Fatalf("unexpected bar: %#v", bar)
	}
	if err := data.ValidateCandleSeriesForTarget(candles, "binance", "BTCUSDT", "1m"); err != nil {
		t.Fatal(err)
	}
	gaps, err := data.DetectCandleGaps(candles, "1m")
	if err != nil || len(gaps) != 1 || gaps[0].MissingCandles != 48 {
		t.Fatalf("gaps = %#v, err = %v", gaps, err)
	}
}

func TestShortCandleNormalizationLeavesOpenAndOverlongBarsUntouched(t *testing.T) {
	open := time.Date(2017, 12, 4, 6, 0, 0, 0, time.UTC)
	row := binanceKline{8: []byte("4")}
	for _, tc := range []struct {
		name  string
		close time.Time
		now   time.Time
	}{
		{"current bucket", open.Add(20 * time.Second), open.Add(30 * time.Second)},
		{"close beyond bucket", open.Add(61 * time.Second), open.Add(2 * time.Minute)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bar := data.Candle{Interval: "1m", OpenTime: open, CloseTime: tc.close}
			if got, keep := row.normalizeHistoricalCandle(bar, tc.now); got != bar || !keep {
				t.Fatalf("bar was changed: %#v", got)
			}
		})
	}
}

func TestShortHistoryPlaceholdersWithNoTradesAreDropped(t *testing.T) {
	open := time.UnixMilli(1559941980000)
	for _, closeMillis := range []int64{1559941993524, 1559941993540} {
		row := binanceKline{8: []byte("0")}
		bar := data.Candle{
			Interval: "1m", OpenTime: open, CloseTime: time.UnixMilli(closeMillis + 1),
			Open: "10", High: "10", Low: "10", Close: "10", Volume: "0.00000000",
		}
		if _, keep := row.normalizeHistoricalCandle(bar, open.Add(2*time.Minute)); keep {
			t.Fatalf("kept short zero-trade placeholder: %#v", bar)
		}
		bar.CloseTime = open.Add(time.Minute)
		if _, keep := row.normalizeHistoricalCandle(bar, open.Add(2*time.Minute)); !keep {
			t.Fatal("dropped full-duration candle with zero volume")
		}
	}
}
