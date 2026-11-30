package postgres

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func TestIntegrationDeleteBacktestTask(t *testing.T) {
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()

	id := fmt.Sprintf("bt_delete_%d", time.Now().UnixNano())
	intentID := "intent_" + id
	if _, err := store.pool.Exec(ctx, `
		INSERT INTO backtest_tasks (id, name, exchange, symbol, interval, strategy_id, initial_balance, status)
		VALUES ($1, 'delete test', 'binance', 'BTCUSDT', '1m', 'ema-cross', 10000, 'running')`, id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := testContext(t)
		defer cleanupCancel()
		_, _ = store.pool.Exec(cleanupCtx, `UPDATE backtest_tasks SET status = 'failed', finished_at = now() WHERE id = $1`, id)
		_ = store.DeleteBacktestTask(cleanupCtx, id)
	})

	if err := store.DeleteBacktestTask(ctx, id); !errors.Is(err, data.ErrInvalidState) {
		t.Fatalf("delete running task: got %v", err)
	}
	if _, err := store.pool.Exec(ctx, `
		INSERT INTO strategy_intents (id, task_id, task_type, strategy_id, intent_type, idempotency_key, policy, status)
		VALUES ($1, $2, 'backtest', 'ema-cross', 'order', $1, 'simulate', 'accepted')`, intentID, id); err != nil {
		t.Fatal(err)
	}
	if _, err := store.pool.Exec(ctx, `
		INSERT INTO backtest_orders (id, backtest_id, intent_id, side, price, quantity, status, occurred_at)
		VALUES ($1, $2, $3, 'buy', 1, 1, 'filled', now())`, "order_"+id, id, intentID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.pool.Exec(ctx, `UPDATE backtest_tasks SET status = 'succeeded', finished_at = now() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteBacktestTask(ctx, id); err != nil {
		t.Fatal(err)
	}
	var remaining bool
	if err := store.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM backtest_tasks WHERE id = $1)
		    OR EXISTS (SELECT 1 FROM backtest_orders WHERE backtest_id = $1)
		    OR EXISTS (SELECT 1 FROM strategy_intents WHERE task_id = $1)`, id).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining {
		t.Fatal("deleted backtest or its results remain")
	}
	if err := store.DeleteBacktestTask(ctx, id); !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("delete missing task: got %v", err)
	}
}
