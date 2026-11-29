package binance

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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
