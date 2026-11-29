package datasync

import (
	"context"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/exchange"
)

type forwardHistoryClient struct {
	fakeMarketClient
}

func (*forwardHistoryClient) OldestFirstHistory() bool { return true }

func TestRunnerAdvancesOldestFirstHistoryPastMissingCandles(t *testing.T) {
	start := time.Date(2017, 9, 6, 15, 59, 0, 0, time.UTC)
	next := start.Add(7*time.Hour + time.Minute)
	end := next.Add(time.Minute)
	repo := &fakeSyncRepository{
		task: data.DataSyncTask{
			ID: "dst_gap", Exchange: "binance", Symbol: "BTCUSDT", Interval: "1m",
			StartTime: &start, EndTime: &end, LatestSyncedOpenTime: &start,
			SyncEnabled: true, Status: data.TaskStatusRunning,
		},
		claimed: true,
	}
	client := &forwardHistoryClient{fakeMarketClient{candles: []data.Candle{syncTestCandle(next)}}}
	runner := NewRunner(repo, exchange.NewRegistry(map[string]exchange.MarketDataClient{"binance": client}),
		Config{WorkerID: "test", BatchLimit: 10, OverlapCandles: 2})
	runner.now = func() time.Time { return end }

	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	saved := repo.saved
	if !saved.SparseHistory || !saved.Completed || saved.LastOpenTime == nil ||
		!saved.LastOpenTime.Equal(next) || len(saved.Candles) != 1 {
		t.Fatalf("saved result = %#v, want the next real candle without filling the gap", saved)
	}
}
