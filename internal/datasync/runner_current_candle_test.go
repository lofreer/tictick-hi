package datasync

import (
	"context"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/exchange"
)

type currentMarketClient struct {
	fakeMarketClient
	request exchange.CandleRequest
}

func (client *currentMarketClient) FetchCurrentCandles(ctx context.Context, request exchange.CandleRequest) ([]data.Candle, error) {
	client.request = request
	return client.FetchCandles(ctx, request)
}

func TestRealtimeRunnerSavesFormingCandleWithoutAdvancingCursor(t *testing.T) {
	cutoff := time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC)
	now := cutoff.Add(15 * time.Second)
	start := cutoff.Add(-time.Minute)
	forming := syncTestCandle(cutoff)
	forming.IsClosed = false
	client := &currentMarketClient{
		fakeMarketClient: fakeMarketClient{candles: []data.Candle{syncTestCandle(start), forming}},
	}
	repository := &fakeSyncRepository{
		task: data.DataSyncTask{
			ID: "dst_1", Exchange: "binance", Symbol: "BTCUSDT", Interval: "1m",
			StartTime: &start, RealtimeEnabled: true, Status: data.TaskStatusRunning,
		},
		claimed: true,
	}
	runner := NewRunner(repository, exchange.NewRegistry(map[string]exchange.MarketDataClient{"binance": client}), Config{WorkerID: "test"})
	runner.now = func() time.Time { return now }

	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !client.request.To.Equal(now) {
		t.Fatalf("realtime query ended at %v, want %v", client.request.To, now)
	}
	result := repository.saved
	if result.LastOpenTime == nil || !result.LastOpenTime.Equal(start) ||
		len(result.Candles) != 2 || result.Candles[1].IsClosed || !result.Candles[1].OpenTime.Equal(cutoff) {
		t.Fatalf("unexpected realtime save: %+v", result)
	}
}
