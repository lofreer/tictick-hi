package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (store *Store) DeleteBacktestTask(ctx context.Context, id string) error {
	tx, err := store.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin backtest deletion: %w", err)
	}
	defer tx.Rollback(ctx)

	// Serialize deletion with worker claims of pending tasks.
	var status data.TaskStatus
	err = tx.QueryRow(ctx, `SELECT status FROM backtest_tasks WHERE id = $1 FOR UPDATE`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return data.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock backtest for deletion: %w", err)
	}
	switch status {
	case data.TaskStatusDraft, data.TaskStatusPending, data.TaskStatusSucceeded, data.TaskStatusFailed, data.TaskStatusCancelled:
	default:
		return fmt.Errorf("backtest cannot be deleted in status %s: %w", status, data.ErrInvalidState)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM backtest_orders WHERE backtest_id = $1`, id); err != nil {
		return fmt.Errorf("delete backtest orders: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM strategy_intents WHERE task_id = $1 AND task_type = 'backtest'`, id); err != nil {
		return fmt.Errorf("delete backtest intents: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM backtest_tasks WHERE id = $1`, id); err != nil {
		return fmt.Errorf("delete backtest task: %w", err)
	}
	return tx.Commit(ctx)
}
