package postgres

import (
	"errors"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func TestIntegrationBacktestStagingPublishesOnlyCurrentAttempt(t *testing.T) {
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()

	now := time.Now().UTC().Truncate(time.Minute)
	start := now.Add(-time.Hour)
	task, err := store.CreateBacktestTask(ctx, data.CreateBacktestTask{
		Name: "streaming test", Exchange: "binance", Symbol: "BTCUSDT", Interval: "1m",
		StartTime: &start, EndTime: &now, StrategyID: "ema-cross", InitialBalance: "1000",
		FeeBps: "0", SlippageBps: "0", TriggerMode: "closed_candle",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := testContext(t)
		defer cancel()
		_ = store.DeleteBacktestTask(cleanup, task.ID)
	})
	if _, err := store.StartBacktestTask(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	claim := func() data.BacktestLease {
		t.Helper()
		const worker = "stream-worker"
		claimed, ok, err := store.ClaimBacktestTask(ctx, worker, time.Minute)
		if err != nil || !ok || claimed.ID != task.ID {
			t.Fatalf("claim: task=%s ok=%v err=%v", claimed.ID, ok, err)
		}
		return data.BacktestLease{TaskID: claimed.ID, WorkerID: worker, Attempt: claimed.AttemptCount}
	}
	result := func(suffix string) data.BacktestResult {
		intentID := task.ID + "-intent-" + suffix
		return data.BacktestResult{
			Intents: []data.StrategyIntent{{
				ID: intentID, StrategyID: task.StrategyID, IntentType: "order", IdempotencyKey: intentID,
				Payload: map[string]any{"signal": suffix}, Policy: "simulate", Status: "accepted", CreatedAt: now,
			}},
			Orders: []data.BacktestOrder{{
				ID: task.ID + "-order-" + suffix, IntentID: intentID, Side: "buy",
				Price: "10.01", Quantity: "0.01", Status: "filled", OccurredAt: start,
			}},
		}
	}
	first := claim()
	if err := store.StageBacktestPage(ctx, first, 1, result("discarded")); err != nil {
		t.Fatal(err)
	}
	if orders, err := store.ListBacktestOrders(ctx, task.ID); err != nil || len(orders) != 0 {
		t.Fatalf("staged orders visible: %v %v", orders, err)
	}
	if _, err := store.pool.Exec(ctx, `UPDATE backtest_tasks SET locked_until = now() - interval '1 second' WHERE id = $1`, task.ID); err != nil {
		t.Fatal(err)
	}
	second := claim()
	if err := store.CompleteBacktest(ctx, first, nil); !errors.Is(err, data.ErrBacktestLeaseLost) {
		t.Fatalf("stale publish: %v", err)
	}
	if err := store.HeartbeatBacktestTask(ctx, first, time.Minute); !errors.Is(err, data.ErrBacktestLeaseLost) {
		t.Fatalf("stale heartbeat: %v", err)
	}
	if err := store.StageBacktestPage(ctx, second, 1, result("failed")); err != nil {
		t.Fatal(err)
	}
	if err := store.EndBacktestAttempt(ctx, second, data.TaskStatusFailed, errors.New("test failure")); err != nil {
		t.Fatal(err)
	}
	if published, err := store.ListBacktestIntents(ctx, task.ID); err != nil || len(published) != 0 {
		t.Fatalf("failed attempts published intents: %v %v", published, err)
	}
	if _, err := store.StartBacktestTask(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	third := claim()
	for page, suffix := range []string{"first", "second"} {
		if err := store.StageBacktestPage(ctx, third, page+1, result(suffix)); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.CompleteBacktest(ctx, third, map[string]any{"totalOrders": 2}); err != nil {
		t.Fatal(err)
	}
	orders, err := store.ListBacktestOrders(ctx, task.ID)
	if err != nil || len(orders) != 2 {
		t.Fatalf("published orders: %v %v", orders, err)
	}
	for _, order := range orders {
		if order.ID == task.ID+"-order-discarded" {
			t.Fatal("previous attempt was published")
		}
	}
	paged, err := store.ListBacktestOrders(ctx, task.ID, data.BacktestFactQuery{Limit: 1, Offset: 1, From: &start, To: &now})
	if err != nil || len(paged) != 1 || paged[0].ID != orders[1].ID {
		t.Fatalf("paged orders: %v %v", paged, err)
	}
	excluded, err := store.ListBacktestOrders(ctx, task.ID, data.BacktestFactQuery{Limit: 10, To: &start})
	if err != nil || len(excluded) != 0 {
		t.Fatalf("exclusive order cutoff: %v %v", excluded, err)
	}
	intents, err := store.ListBacktestIntents(ctx, task.ID, data.BacktestFactQuery{Limit: 1, Offset: 1})
	if err != nil || len(intents) != 1 {
		t.Fatalf("paged intents: %v %v", intents, err)
	}

	var staged int
	if err := store.pool.QueryRow(ctx, `SELECT count(*) FROM backtest_result_staging WHERE task_id = $1`, task.ID).Scan(&staged); err != nil || staged != 0 {
		t.Fatalf("staged rows after publication: %d %v", staged, err)
	}
}
