package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/lofreer/tictick-hi/internal/core"
	"github.com/lofreer/tictick-hi/internal/data"
)

func (store *Store) CreateDataSyncTask(
	ctx context.Context,
	task data.CreateDataSyncTask,
) (data.DataSyncTask, error) {
	if err := data.ValidateDataSyncTaskWindow(task.Interval, task.StartTime, task.EndTime); err != nil {
		return data.DataSyncTask{}, err
	}

	id, err := core.NewPrefixedID("dst")
	if err != nil {
		return data.DataSyncTask{}, err
	}

	tx, err := store.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return data.DataSyncTask{}, err
	}
	defer tx.Rollback(ctx)

	// Serialize creation for one series, including concurrent API requests.
	lockKey := "data-sync-create:" + task.Exchange + ":" + task.Symbol + ":" + task.Interval
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", lockKey); err != nil {
		return data.DataSyncTask{}, err
	}
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM data_sync_tasks
			WHERE exchange = $1 AND symbol = $2 AND interval = $3
			  AND deleted_at IS NULL AND repair_source_task_id IS NULL
		)`, task.Exchange, task.Symbol, task.Interval).Scan(&exists); err != nil {
		return data.DataSyncTask{}, err
	}
	if exists {
		return data.DataSyncTask{}, data.ErrDataSyncTaskExists
	}

	row := tx.QueryRow(ctx, `
		INSERT INTO data_sync_tasks (id, exchange, symbol, interval, start_time, end_time, request_id, traceparent)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''))
		RETURNING `+dataSyncTaskReturningColumns(),
		id, task.Exchange, task.Symbol, task.Interval, task.StartTime, task.EndTime, task.RequestID, task.TraceParent,
	)

	created, err := scanDataSyncTaskRow(row)
	if err != nil {
		return data.DataSyncTask{}, fmt.Errorf("create data sync task: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return data.DataSyncTask{}, err
	}
	return created, nil
}
