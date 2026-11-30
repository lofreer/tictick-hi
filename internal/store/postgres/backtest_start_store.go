package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (store *Store) StartBacktestTask(ctx context.Context, id string) (data.BacktestTask, error) {
	task, err := scanBacktestTaskRow(store.pool.QueryRow(ctx, `
		UPDATE backtest_tasks
		   SET status = $2, updated_at = now()
		 WHERE id = $1 AND status = $3
		 RETURNING `+backtestTaskColumns, id, data.TaskStatusPending, data.TaskStatusDraft))
	if errors.Is(err, pgx.ErrNoRows) {
		if _, lookupErr := store.GetBacktestTask(ctx, id); lookupErr != nil {
			return data.BacktestTask{}, lookupErr
		}
		return data.BacktestTask{}, fmt.Errorf("backtest has already been started: %w", data.ErrInvalidState)
	}
	if err != nil {
		return data.BacktestTask{}, fmt.Errorf("queue backtest: %w", err)
	}
	return task, nil
}
