package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (store *Store) StartBacktestTask(ctx context.Context, id string) (data.BacktestTask, error) {
	existing, err := store.GetBacktestTask(ctx, id)
	if err != nil {
		return data.BacktestTask{}, err
	}
	if existing.Status != data.TaskStatusDraft && existing.Status != data.TaskStatusFailed {
		return data.BacktestTask{}, fmt.Errorf("backtest has already been started: %w", data.ErrInvalidState)
	}
	executionInterval := data.BacktestExecutionInterval(existing.Interval, existing.TriggerMode)
	if _, err := data.PlanBacktestCandles(executionInterval, existing.StartTime, existing.EndTime); err != nil {
		return data.BacktestTask{}, fmt.Errorf("%w: %v", data.ErrInvalidState, err)
	}
	task, err := scanBacktestTaskRow(store.pool.QueryRow(ctx, `
		UPDATE backtest_tasks
		   SET status = $2, started_at = NULL, finished_at = NULL, last_error = NULL, updated_at = now()
		 WHERE id = $1 AND status = $3
		 RETURNING `+backtestTaskColumns, id, data.TaskStatusPending, existing.Status))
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
