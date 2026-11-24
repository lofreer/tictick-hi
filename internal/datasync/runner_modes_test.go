package datasync

import (
	"context"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/exchange"
)

func TestRunnerCatchesUpUntilSnapshotOrKeepsFollowing(t *testing.T) {
	start := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	end := start.Add(3 * time.Minute)
	now := end.Add(2*time.Minute + 12*time.Second)

	for _, tc := range []struct {
		name      string
		realtime  bool
		fetched   []data.Candle
		completed bool
		progress  bool
		saved     int
	}{
		{"partial history continues", false, []data.Candle{syncTestCandle(start)}, false, true, 1},
		{"history stops at snapshot", false, []data.Candle{
			syncTestCandle(end.Add(-time.Minute)), syncTestCandle(end),
		}, true, false, 1},
		{"realtime reads past old snapshot", true, []data.Candle{
			syncTestCandle(end), syncTestCandle(end.Add(time.Minute)),
		}, false, false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var cursor *time.Time
			if tc.fetched[0].OpenTime.After(start) {
				previous := tc.fetched[0].OpenTime.Add(-time.Minute)
				cursor = &previous
			}
			repository := &fakeSyncRepository{
				claimed: true,
				task: data.DataSyncTask{
					ID: "dst_modes", Exchange: "binance", Symbol: "BTCUSDT", Interval: "1m",
					StartTime: &start, EndTime: &end, LatestSyncedOpenTime: cursor,
					SyncEnabled: !tc.realtime, RealtimeEnabled: tc.realtime,
				},
			}
			fetcher := &fakeMarketClient{candles: tc.fetched}
			runner := NewRunner(repository, exchange.NewRegistry(map[string]exchange.MarketDataClient{
				"binance": fetcher,
			}), Config{WorkerID: "test"})
			runner.now = func() time.Time { return now }

			progress, err := runner.runOnce(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if progress != tc.progress {
				t.Fatalf("continue draining = %v, want %v", progress, tc.progress)
			}
			if repository.saved.Completed != tc.completed || len(repository.saved.Candles) != tc.saved {
				t.Fatalf("saved result = %#v, want completed %v and %d candles", repository.saved, tc.completed, tc.saved)
			}
		})
	}
}
