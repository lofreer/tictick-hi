package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (store *Store) HeartbeatBacktestTask(ctx context.Context, lease data.BacktestLease, ttl time.Duration) error {
	tag, err := store.pool.Exec(ctx, `
		UPDATE backtest_tasks
		   SET heartbeat_at = now(), locked_until = now() + $4::interval, updated_at = now()
		 WHERE id = $1 AND locked_by = $2 AND attempt_count = $3
		   AND status = 'running' AND locked_until > clock_timestamp()`, lease.TaskID, lease.WorkerID, lease.Attempt, intervalLiteral(ttl))
	if err != nil {
		return fmt.Errorf("heartbeat backtest task: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return data.ErrBacktestLeaseLost
	}
	return nil
}

func (store *Store) StageBacktestPage(ctx context.Context, lease data.BacktestLease, page int, result data.BacktestResult) error {
	return store.withBacktestLease(ctx, lease, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO backtest_result_staging (task_id, attempt, page, intents, orders)
			VALUES ($1, $2, $3, COALESCE(NULLIF($4::jsonb, 'null'), '[]'), COALESCE(NULLIF($5::jsonb, 'null'), '[]'))
			ON CONFLICT (task_id, attempt, page)
			DO UPDATE SET intents = EXCLUDED.intents, orders = EXCLUDED.orders`,
			lease.TaskID, lease.Attempt, page, result.Intents, result.Orders)
		return err
	})
}

func (store *Store) CompleteBacktest(ctx context.Context, lease data.BacktestLease, summary map[string]any) error {
	return store.withBacktestLease(ctx, lease, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM backtest_orders WHERE backtest_id = $1`, lease.TaskID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM strategy_intents WHERE task_id = $1 AND task_type = 'backtest'`, lease.TaskID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO strategy_intents (
				id, task_id, task_type, strategy_id, intent_type, idempotency_key, payload, policy, status, created_at
			)
			SELECT i.id, s.task_id, 'backtest', i."strategyId", i."intentType", i."idempotencyKey",
			       i.payload, i.policy, i.status, i."createdAt"
			  FROM backtest_result_staging s
			 CROSS JOIN LATERAL jsonb_to_recordset(s.intents) AS i(
			   id text, "strategyId" text, "intentType" text, "idempotencyKey" text,
			   payload jsonb, policy text, status text, "createdAt" timestamptz
			 )
			 WHERE s.task_id = $1 AND s.attempt = $2`, lease.TaskID, lease.Attempt); err != nil {
			return fmt.Errorf("publish backtest intents: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO backtest_orders (id, backtest_id, intent_id, side, price, quantity, status, occurred_at)
			SELECT o.id, s.task_id, o."intentId", o.side, o.price, o.quantity, o.status, o."occurredAt"
			  FROM backtest_result_staging s
			 CROSS JOIN LATERAL jsonb_to_recordset(s.orders) AS o(
			   id text, "intentId" text, side text, price numeric, quantity numeric, status text, "occurredAt" timestamptz
			 )
			 WHERE s.task_id = $1 AND s.attempt = $2`, lease.TaskID, lease.Attempt); err != nil {
			return fmt.Errorf("publish backtest orders: %w", err)
		}
		if err := clearBacktestStaging(ctx, tx, lease.TaskID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE backtest_tasks
			   SET status = 'succeeded', result_summary = $2::jsonb, finished_at = now(), last_error = NULL,
			       locked_by = NULL, locked_until = NULL, heartbeat_at = NULL, updated_at = now()
			 WHERE id = $1`, lease.TaskID, summary)
		return err
	})
}

func (store *Store) EndBacktestAttempt(ctx context.Context, lease data.BacktestLease, status data.TaskStatus, taskErr error) error {
	var message *string
	if taskErr != nil {
		value := taskErr.Error()
		message = &value
	}
	return store.withBacktestLease(ctx, lease, func(tx pgx.Tx) error {
		if err := clearBacktestStaging(ctx, tx, lease.TaskID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE backtest_tasks
			   SET status = $2, last_error = $3,
			       finished_at = CASE WHEN $2 = 'failed' THEN now() ELSE NULL END,
			       locked_by = NULL, locked_until = NULL, heartbeat_at = NULL, updated_at = now()
			 WHERE id = $1`, lease.TaskID, status, message)
		return err
	})
}

func (store *Store) withBacktestLease(ctx context.Context, lease data.BacktestLease, work func(pgx.Tx) error) error {
	tx, err := store.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))

	var id string
	err = tx.QueryRow(ctx, `
		SELECT id FROM backtest_tasks
		 WHERE id = $1 AND locked_by = $2 AND attempt_count = $3
		   AND status = 'running' AND locked_until > clock_timestamp()
		 FOR UPDATE`, lease.TaskID, lease.WorkerID, lease.Attempt).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return data.ErrBacktestLeaseLost
	}
	if err != nil {
		return err
	}
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func clearBacktestStaging(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `DELETE FROM backtest_result_staging WHERE task_id = $1`, id)
	return err
}
