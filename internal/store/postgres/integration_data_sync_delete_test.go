package postgres

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func TestIntegrationDeleteDataSyncTaskSoftDeletesAndKeepsCandles(t *testing.T) {
	testIntegrationDeleteSync(t, false)
}

func TestIntegrationDeleteDataSyncSeriesPurgesCandles(t *testing.T) {
	testIntegrationDeleteSync(t, true)
}

func testIntegrationDeleteSync(t *testing.T, purge bool) {
	t.Helper()
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()

	id := integrationID("dst_delete")
	symbol := integrationSymbol("DELETE")
	insertIntegrationSyncTask(t, ctx, store, id, symbol, data.TaskStatusRunning, true, true, "delete-worker")
	openTime := time.Date(2026, 6, 29, 2, 0, 0, 0, time.UTC)
	candle := data.Candle{
		Exchange:  "binance",
		Symbol:    symbol,
		Interval:  "1m",
		OpenTime:  openTime,
		CloseTime: openTime.Add(time.Minute),
		Open:      "100",
		High:      "101",
		Low:       "99",
		Close:     "100",
		Volume:    "1",
		IsClosed:  true,
	}
	insertIntegrationCandle(t, ctx, store, candle)
	siblingID := integrationID("dst_delete_same_series")
	if purge {
		insertIntegrationSyncTask(t, ctx, store, siblingID, symbol, data.TaskStatusRunning, true, true, "sibling-worker")
		candle.Interval = "5m"
		candle.CloseTime = candle.OpenTime.Add(5 * time.Minute)
		insertIntegrationCandle(t, ctx, store, candle)
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := testContext(t)
		defer cleanupCancel()
		_, _ = store.pool.Exec(cleanupCtx, `DELETE FROM data_sync_tasks WHERE id IN ($1, $2)`, id, siblingID)
		_, _ = store.pool.Exec(cleanupCtx, `DELETE FROM market_candles WHERE symbol = $1`, symbol)
		_, _ = store.pool.Exec(cleanupCtx, `DELETE FROM market_instruments WHERE symbol = $1`, symbol)
	})

	deleteTask := store.DeleteDataSyncTask
	expectedCandles := 1
	if purge {
		deleteTask = store.DeleteDataSyncSeries
		expectedCandles = 0
	}
	if err := deleteTask(ctx, id); err != nil {
		t.Fatal(err)
	}

	var row struct {
		status          data.TaskStatus
		syncEnabled     bool
		realtimeEnabled bool
		lockedBy        sql.NullString
		lockedUntil     sql.NullTime
		heartbeatAt     sql.NullTime
		deletedAt       sql.NullTime
		finishedAt      sql.NullTime
	}
	if err := store.pool.QueryRow(ctx, `
		SELECT status, sync_enabled, realtime_enabled, locked_by, locked_until,
		       heartbeat_at, deleted_at, finished_at
		  FROM data_sync_tasks
		 WHERE id = $1`,
		id,
	).Scan(
		&row.status,
		&row.syncEnabled,
		&row.realtimeEnabled,
		&row.lockedBy,
		&row.lockedUntil,
		&row.heartbeatAt,
		&row.deletedAt,
		&row.finishedAt,
	); err != nil {
		t.Fatal(err)
	}
	if row.status != data.TaskStatusCancelled || row.syncEnabled || row.realtimeEnabled ||
		row.lockedBy.Valid || row.lockedUntil.Valid || row.heartbeatAt.Valid ||
		!row.deletedAt.Valid || !row.finishedAt.Valid {
		t.Fatalf("soft-deleted task row = %#v, want cancelled hidden row with cleared lease", row)
	}

	tasks, err := store.ListDataSyncTasks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range tasks {
		if task.ID == id || task.ID == siblingID {
			t.Fatalf("soft-deleted task should be hidden from list: %#v", task)
		}
	}

	var candleCount int
	if err := store.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		  FROM market_candles
		 WHERE exchange = 'binance'
		   AND symbol = $1
		   AND interval = '1m'`,
		symbol,
	).Scan(&candleCount); err != nil {
		t.Fatal(err)
	}
	if candleCount != expectedCandles {
		t.Fatalf("market candles after task delete = %d, want %d", candleCount, expectedCandles)
	}

	_, err = store.SetSyncEnabled(ctx, id, true)
	if !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("start deleted task err = %v, want ErrNotFound", err)
	}
	err = store.SaveDataSyncResult(ctx, data.DataSyncResult{
		TaskID:   id,
		WorkerID: "delete-worker",
		Candles: []data.Candle{{
			Exchange:  "binance",
			Symbol:    symbol,
			Interval:  "1m",
			OpenTime:  openTime.Add(time.Minute),
			CloseTime: openTime.Add(2 * time.Minute),
			Open:      "101",
			High:      "102",
			Low:       "100",
			Close:     "101",
			Volume:    "1",
			IsClosed:  true,
		}},
	})
	if !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("save deleted task result err = %v, want ErrNotFound", err)
	}
	if err := store.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		  FROM market_candles
		 WHERE exchange = 'binance'
		   AND symbol = $1
		   AND interval = '1m'`,
		symbol,
	).Scan(&candleCount); err != nil {
		t.Fatal(err)
	}
	if candleCount != expectedCandles {
		t.Fatalf("market candles after saving deleted task result = %d, want %d", candleCount, expectedCandles)
	}
	if purge {
		if err := store.pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM market_candles
			WHERE exchange = 'binance' AND symbol = $1 AND interval = '5m'
		`, symbol).Scan(&candleCount); err != nil {
			t.Fatal(err)
		}
		if candleCount != 1 {
			t.Fatalf("other interval candle count = %d, want 1", candleCount)
		}
		if err := deleteTask(ctx, id); !errors.Is(err, data.ErrNotFound) {
			t.Fatalf("repeated delete = %v, want ErrNotFound", err)
		}
	}

}

func TestIntegrationDeletedDataSyncTaskRetryDoesNotCreateExchangeBackoff(t *testing.T) {
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()

	id := integrationID("dst_deleted_retry")
	siblingID := integrationID("dst_deleted_retry_sibling")
	symbol := integrationSymbol("DR")
	siblingSymbol := integrationSymbol("DRS")
	insertIntegrationSyncTask(t, ctx, store, id, symbol, data.TaskStatusRunning, true, true, "deleted-retry-worker")
	insertIntegrationSyncTask(t, ctx, store, siblingID, siblingSymbol, data.TaskStatusPending, true, false, "")
	if _, err := store.pool.Exec(ctx, `
		UPDATE data_sync_tasks
		   SET created_at = '1999-01-01T00:00:00Z'::timestamptz
		 WHERE id = $1`,
		siblingID,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := store.pool.Exec(ctx, `DELETE FROM data_sync_exchange_backoffs WHERE exchange = 'binance'`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := testContext(t)
		defer cleanupCancel()
		_, _ = store.pool.Exec(cleanupCtx, `DELETE FROM data_sync_tasks WHERE id IN ($1, $2)`, id, siblingID)
		_, _ = store.pool.Exec(cleanupCtx, `DELETE FROM data_sync_exchange_backoffs WHERE exchange = 'binance'`)
		_, _ = store.pool.Exec(cleanupCtx, `DELETE FROM market_instruments WHERE symbol IN ($1, $2)`, symbol, siblingSymbol)
	})

	if err := store.DeleteDataSyncTask(ctx, id); err != nil {
		t.Fatal(err)
	}
	err := store.RecordDataSyncRetry(
		ctx,
		id,
		"deleted-retry-worker",
		errors.New("binance klines temporary unavailable: api.binance.com: EOF"),
		ptrTime(time.Now().UTC().Add(time.Hour)),
	)
	if !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("retry deleted task err = %v, want ErrNotFound", err)
	}

	var backoffCount int
	if err := store.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		  FROM data_sync_exchange_backoffs
		 WHERE exchange = 'binance'`,
	).Scan(&backoffCount); err != nil {
		t.Fatal(err)
	}
	if backoffCount != 0 {
		t.Fatalf("deleted task retry should not create exchange backoff, count=%d", backoffCount)
	}

	claimed, ok, err := store.ClaimDataSyncTask(ctx, "deleted-retry-sibling-worker", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || claimed.ID != siblingID {
		t.Fatalf("sibling task should remain claimable, ok=%v task=%#v", ok, claimed)
	}
}
