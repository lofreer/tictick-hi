package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func TestIntegrationSyncThroughNowAndRealtimeSwitch(t *testing.T) {
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()

	id := integrationID("dst")
	symbol := integrationSymbol("MODES")
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if _, err := store.pool.Exec(cleanupCtx, "DELETE FROM data_sync_tasks WHERE id = $1", id); err != nil {
			t.Error(err)
		}
		if _, err := store.pool.Exec(cleanupCtx, "DELETE FROM market_instruments WHERE symbol = $1", symbol); err != nil {
			t.Error(err)
		}
	})

	oldEnd := time.Now().UTC().Truncate(time.Minute).Add(-time.Hour)
	start := oldEnd.Add(-time.Hour)
	insertDataHealthTaskWindow(t, ctx, store, id, symbol, data.TaskStatusPaused, false, false, &start, &oldEnd, nil, nil, "")

	history, err := store.SetSyncEnabled(ctx, id, true)
	if err != nil || history.EndTime == nil || !history.EndTime.Equal(oldEnd) {
		t.Fatalf("initial import changed its requested ending: %#v, %v", history.EndTime, err)
	}
	before := time.Now().UTC().Truncate(time.Minute)
	catchUp, err := store.StartDataSyncThroughNow(ctx, id)
	after := time.Now().UTC().Truncate(time.Minute)
	if err != nil || catchUp.EndTime == nil || catchUp.EndTime.Before(before) || catchUp.EndTime.After(after) {
		t.Fatalf("invalid catch-up target: %#v, %v", catchUp.EndTime, err)
	}

	realtime, err := store.SetRealtimeEnabled(ctx, id, true)
	if err != nil || !realtime.RealtimeEnabled || realtime.SyncEnabled {
		t.Fatalf("starting realtime should switch sync mode: %#v, %v", realtime, err)
	}
	if _, err := store.StartDataSyncThroughNow(ctx, id); !errors.Is(err, data.ErrInvalidState) {
		t.Fatalf("starting one-off sync while realtime is active should fail: %v", err)
	}
	stopped, err := store.SetRealtimeEnabled(ctx, id, false)
	if err != nil || stopped.RealtimeEnabled || stopped.SyncEnabled || stopped.Status != data.TaskStatusPaused {
		t.Fatalf("stopping realtime should pause the task: %#v, %v", stopped, err)
	}
}
