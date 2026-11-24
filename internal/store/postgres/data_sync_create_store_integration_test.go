package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func TestIntegrationCreateDataSyncTaskRejectsConcurrentDuplicate(t *testing.T) {
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()

	symbol := integrationSymbol("SYNCUNIQUE")
	t.Cleanup(func() {
		if _, err := store.pool.Exec(context.Background(), "DELETE FROM data_sync_tasks WHERE symbol = $1", symbol); err != nil {
			t.Error(err)
		}
	})

	start := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	results := make(chan error, 2)
	var requests sync.WaitGroup
	for _, offset := range []time.Duration{0, time.Hour} {
		requests.Go(func() {
			from := start.Add(offset)
			_, err := store.CreateDataSyncTask(ctx, data.CreateDataSyncTask{
				Exchange: "binance", Symbol: symbol, Interval: "1m", StartTime: &from,
			})
			results <- err
		})
	}
	requests.Wait()
	close(results)

	created, duplicates := 0, 0
	for err := range results {
		switch {
		case err == nil:
			created++
		case errors.Is(err, data.ErrDataSyncTaskExists):
			duplicates++
		default:
			t.Fatal(err)
		}
	}
	if created != 1 || duplicates != 1 {
		t.Fatalf("created %d, duplicates %d; want one of each", created, duplicates)
	}

	if _, err := store.CreateDataSyncTask(ctx, data.CreateDataSyncTask{
		Exchange: "binance", Symbol: symbol, Interval: "5m",
	}); err != nil {
		t.Fatalf("different interval should be allowed: %v", err)
	}
}
