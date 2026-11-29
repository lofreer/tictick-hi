package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (store *Store) DeleteDataSyncSeries(ctx context.Context, id string) error {
	tx, err := store.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete sync series: %w", err)
	}
	defer tx.Rollback(ctx)

	var exchange, symbol, interval string
	if err := tx.QueryRow(ctx, `
		SELECT exchange, symbol, interval FROM data_sync_tasks WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&exchange, &symbol, &interval); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return data.ErrNotFound
		}
		return fmt.Errorf("read sync series for deletion: %w", err)
	}
	if err := lockDataSyncSeries(ctx, tx, exchange, symbol, interval); err != nil {
		return err
	}

	// Drain saves and source-task repairs before starting the update on a fresh snapshot.
	if _, err := tx.Exec(ctx, `
		SELECT id FROM data_sync_tasks
		WHERE exchange = $1 AND symbol = $2 AND interval = $3 AND deleted_at IS NULL
		ORDER BY id FOR UPDATE
	`, exchange, symbol, interval); err != nil {
		return fmt.Errorf("lock sync series tasks: %w", err)
	}
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM data_sync_tasks WHERE id = $1 AND deleted_at IS NULL)
	`, id).Scan(&exists); err != nil {
		return fmt.Errorf("recheck sync series task: %w", err)
	}
	if !exists {
		return data.ErrNotFound
	}

	if _, err := tx.Exec(ctx, leaseTransitionUpdateSQL(leaseTransitionUpdate{
		resource:    dataSyncTaskLease,
		assignments: deleteDataSyncTaskAssignments("$4"),
		where:       "exchange = $1 AND symbol = $2 AND interval = $3 AND deleted_at IS NULL",
	}), exchange, symbol, interval, data.TaskStatusCancelled); err != nil {
		return fmt.Errorf("delete sync series tasks: %w", err)
	}

	if err := lockCandleInventory(ctx, tx, exchange, symbol, interval); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM market_candles WHERE exchange = $1 AND symbol = $2 AND interval = $3
	`, exchange, symbol, interval); err != nil {
		return fmt.Errorf("delete sync series candles: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit delete sync series: %w", err)
	}
	return nil
}

func deleteDataSyncTaskAssignments(statusParam string) []string {
	return []string{
		"status = " + statusParam,
		"sync_enabled = false",
		"realtime_enabled = false",
		"next_attempt_at = NULL",
		"finished_at = COALESCE(finished_at, now())",
		"deleted_at = now()",
	}
}
