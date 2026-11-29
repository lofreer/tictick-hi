package postgres

import (
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func TestIntegrationSaveSparseHistoryKeepsGap(t *testing.T) {
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()

	id := integrationID("dst_sparse")
	symbol := integrationSymbol("SPARSE")
	worker := "sparse-history-worker"
	start := time.Date(2017, 9, 6, 15, 59, 0, 0, time.UTC)
	next := start.Add(7*time.Hour + time.Minute)
	insertIntegrationSyncTask(t, ctx, store, id, symbol, data.TaskStatusRunning, true, false, worker)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := testContext(t)
		defer cleanupCancel()
		_, _ = store.pool.Exec(cleanupCtx, "DELETE FROM data_sync_tasks WHERE id = $1", id)
		_, _ = store.pool.Exec(cleanupCtx, "DELETE FROM market_candles WHERE symbol = $1", symbol)
		_, _ = store.pool.Exec(cleanupCtx, "DELETE FROM market_instruments WHERE symbol = $1", symbol)
	})

	err := store.SaveDataSyncResult(ctx, data.DataSyncResult{
		TaskID: id, WorkerID: worker, SparseHistory: true, LastOpenTime: &next, Completed: true,
		Candles: []data.Candle{
			integrationResumeCandle(symbol, start, "1.1"),
			integrationResumeCandle(symbol, next, "1.3"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	task, err := store.GetDataSyncTask(ctx, id)
	if err != nil || task.LatestSyncedOpenTime == nil || !task.LatestSyncedOpenTime.Equal(next) {
		t.Fatalf("task cursor = %v, err = %v", task.LatestSyncedOpenTime, err)
	}
	result, err := store.GetCandles(ctx, data.CandleQuery{Exchange: "binance", Symbol: symbol, Interval: "1m", Limit: 10})
	if err != nil || len(result.Candles) != 2 || len(result.Gaps) != 1 || result.Gaps[0].MissingCandles != 420 {
		t.Fatalf("candles = %#v, gaps = %#v, err = %v", result.Candles, result.Gaps, err)
	}
}
