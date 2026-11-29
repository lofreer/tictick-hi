package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/secretbox"
)

type Store struct {
	pool                         *pgxpool.Pool
	secretBox                    *secretbox.Box
	operatorPasswordHistoryLimit int
}

type PoolOptions struct {
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

func DefaultPoolOptions() PoolOptions {
	return PoolOptions{
		MaxConns:        10,
		MinConns:        0,
		MaxConnLifetime: time.Hour,
		MaxConnIdleTime: 30 * time.Minute,
	}
}

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	return OpenWithOptions(ctx, databaseURL, DefaultPoolOptions())
}

func OpenWithOptions(ctx context.Context, databaseURL string, options PoolOptions) (*Store, error) {
	box, err := secretbox.FromEnv()
	if err != nil {
		return nil, err
	}
	poolConfig, err := newPoolConfig(databaseURL, options)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &Store{
		pool:                         pool,
		secretBox:                    box,
		operatorPasswordHistoryLimit: data.DefaultOperatorPasswordHistoryLimit,
	}, nil
}

func (store *Store) SetOperatorPasswordHistoryLimit(limit int) error {
	if limit < 0 {
		return fmt.Errorf("operator password history limit must be greater than or equal to 0")
	}
	store.operatorPasswordHistoryLimit = limit
	return nil
}

func newPoolConfig(databaseURL string, options PoolOptions) (*pgxpool.Config, error) {
	options = normalizedPoolOptions(options)
	if err := validatePoolOptions(options); err != nil {
		return nil, err
	}
	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse postgres config: %w", err)
	}
	poolConfig.MaxConns = options.MaxConns
	poolConfig.MinConns = options.MinConns
	poolConfig.MaxConnLifetime = options.MaxConnLifetime
	poolConfig.MaxConnIdleTime = options.MaxConnIdleTime
	return poolConfig, nil
}

func normalizedPoolOptions(options PoolOptions) PoolOptions {
	defaults := DefaultPoolOptions()
	if options.MaxConns == 0 {
		options.MaxConns = defaults.MaxConns
	}
	if options.MaxConnLifetime == 0 {
		options.MaxConnLifetime = defaults.MaxConnLifetime
	}
	if options.MaxConnIdleTime == 0 {
		options.MaxConnIdleTime = defaults.MaxConnIdleTime
	}
	return options
}

func validatePoolOptions(options PoolOptions) error {
	if options.MaxConns <= 0 {
		return fmt.Errorf("postgres max conns must be greater than 0")
	}
	if options.MinConns < 0 {
		return fmt.Errorf("postgres min conns must be greater than or equal to 0")
	}
	if options.MinConns > options.MaxConns {
		return fmt.Errorf("postgres min conns must be less than or equal to max conns")
	}
	if options.MaxConnLifetime <= 0 {
		return fmt.Errorf("postgres max conn lifetime must be greater than 0")
	}
	if options.MaxConnIdleTime <= 0 {
		return fmt.Errorf("postgres max conn idle time must be greater than 0")
	}
	return nil
}

func (store *Store) Close() {
	store.pool.Close()
}

func (store *Store) Ping(ctx context.Context) error {
	return store.pool.Ping(ctx)
}

func (store *Store) ListDataSyncTasks(ctx context.Context) ([]data.DataSyncTask, error) {
	rows, err := store.pool.Query(ctx, fmt.Sprintf(`
		SELECT %s
		  FROM data_sync_tasks AS t
		  LEFT JOIN LATERAL (
			%s
		  ) candle_state ON true
		 WHERE t.deleted_at IS NULL
		 ORDER BY t.created_at DESC`,
		dataSyncTaskScanColumns("t", dataSyncTaskListHealthSQL("t"), dataSyncTaskListGapSummarySQL(), dataSyncTaskListInvalidSummarySQL()),
		dataSyncTaskCandleStateLateralSQL(),
	))
	if err != nil {
		return nil, fmt.Errorf("list data sync tasks: %w", err)
	}
	defer rows.Close()

	return pgx.CollectRows(rows, scanDataSyncTask)
}

func (store *Store) ListDataSyncTaskStates(ctx context.Context) ([]data.DataSyncTask, error) {
	rows, err := store.pool.Query(ctx, fmt.Sprintf(`
		SELECT %s FROM data_sync_tasks AS t
		WHERE t.deleted_at IS NULL
		ORDER BY t.created_at DESC`, dataSyncTaskScanColumns("t", dataSyncTaskStateHealthSQL("t"), dataSyncTaskEmptyGapSummarySQL(), dataSyncTaskEmptyInvalidSummarySQL())))
	if err != nil {
		return nil, fmt.Errorf("list data sync task states: %w", err)
	}
	defer rows.Close()
	return pgx.CollectRows(rows, scanDataSyncTask)
}

func (store *Store) GetDataSyncTask(ctx context.Context, id string) (data.DataSyncTask, error) {
	return getDataSyncTask(ctx, store.pool, id)
}

func (store *Store) DeleteDataSyncTask(ctx context.Context, id string) error {
	commandTag, err := store.pool.Exec(ctx, leaseTransitionUpdateSQL(leaseTransitionUpdate{
		resource:    dataSyncTaskLease,
		assignments: deleteDataSyncTaskAssignments("$2"),
		where:       "id = $1 AND deleted_at IS NULL",
	}),
		id,
		data.TaskStatusCancelled,
	)
	if err != nil {
		return fmt.Errorf("delete data sync task: %w", err)
	}
	if commandTag.RowsAffected() == 0 {
		return data.ErrNotFound
	}
	return nil
}

func (store *Store) RetryDataSyncTask(ctx context.Context, id string) (data.DataSyncTask, error) {
	row := store.pool.QueryRow(ctx, fmt.Sprintf(`
		UPDATE data_sync_tasks
		   SET sync_enabled = true,
		       status = $2,
		       %s,
		       next_attempt_at = NULL,
		       finished_at = NULL,
		       last_error = NULL,
		       updated_at = now()
		 WHERE id = $1
		   AND status = $3
		   AND deleted_at IS NULL
		   AND EXISTS (
		     SELECT 1
		       FROM market_instruments AS instrument
		      WHERE instrument.exchange = data_sync_tasks.exchange
		        AND instrument.symbol = data_sync_tasks.symbol
		        AND instrument.status = 'active'
		   )
		RETURNING `+dataSyncTaskReturningColumns(),
		clearLeaseAssignments(dataSyncTaskLease)),
		id,
		data.TaskStatusPending,
		data.TaskStatusFailed,
	)
	task, err := scanDataSyncTaskRow(row)
	if err != nil {
		if err == pgx.ErrNoRows {
			if exists, existsErr := store.dataSyncTaskExists(ctx, id); existsErr != nil {
				return data.DataSyncTask{}, existsErr
			} else if exists {
				if active, activeErr := store.dataSyncTaskHasActiveMarketInstrument(ctx, id); activeErr != nil {
					return data.DataSyncTask{}, activeErr
				} else if !active {
					return data.DataSyncTask{}, data.MarketInstrumentNotActiveError()
				}
				return data.DataSyncTask{}, data.DataSyncRetryRequiresFailedError()
			}
			return data.DataSyncTask{}, data.ErrNotFound
		}
		return data.DataSyncTask{}, fmt.Errorf("retry data sync task: %w", err)
	}
	return task, nil
}

func (store *Store) dataSyncTaskExists(ctx context.Context, id string) (bool, error) {
	var exists bool
	if err := store.pool.QueryRow(
		ctx,
		`SELECT EXISTS (SELECT 1 FROM data_sync_tasks WHERE id = $1 AND deleted_at IS NULL)`,
		id,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("check data sync task exists: %w", err)
	}
	return exists, nil
}

func (store *Store) dataSyncTaskHasActiveMarketInstrument(ctx context.Context, id string) (bool, error) {
	var exists bool
	if err := store.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			  FROM data_sync_tasks AS task
			  JOIN market_instruments AS instrument
			    ON instrument.exchange = task.exchange
			   AND instrument.symbol = task.symbol
			   AND instrument.status = 'active'
			 WHERE task.id = $1
			   AND task.deleted_at IS NULL
		)`,
		id,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("check data sync task active market instrument: %w", err)
	}
	return exists, nil
}

func (store *Store) SetSyncEnabled(
	ctx context.Context,
	id string,
	enabled bool,
) (data.DataSyncTask, error) {
	status := data.TaskStatusPending
	if !enabled {
		status = data.TaskStatusPaused
	}
	return store.updateTaskFlag(ctx, id, "sync_enabled", enabled, status, false)
}

func (store *Store) StartDataSyncThroughNow(ctx context.Context, id string) (data.DataSyncTask, error) {
	return store.updateTaskFlag(ctx, id, "sync_enabled", true, data.TaskStatusPending, true)
}

func (store *Store) SetRealtimeEnabled(
	ctx context.Context,
	id string,
	enabled bool,
) (data.DataSyncTask, error) {
	status := data.TaskStatusRunning
	if !enabled {
		status = data.TaskStatusPaused
	}
	return store.updateTaskFlag(ctx, id, "realtime_enabled", enabled, status, false)
}

func (store *Store) ListCandles(ctx context.Context, query data.CandleQuery) ([]data.Candle, error) {
	result, err := store.GetCandles(ctx, query)
	if err != nil {
		return nil, err
	}
	return result.Candles, nil
}

func (store *Store) GetCandles(ctx context.Context, query data.CandleQuery) (data.CandleResult, error) {
	return data.NewCandleProvider(store).GetCandles(ctx, query)
}

func (store *Store) ListNativeCandles(ctx context.Context, query data.CandleQuery) ([]data.Candle, error) {
	limit := data.NormalizeCandleLimit(query.Limit)

	if query.From == nil && query.To == nil {
		return store.ListLatestNativeCandles(ctx, query)
	}
	return store.listNativeCandlesInRange(ctx, query, limit)
}

func (store *Store) ListLatestNativeCandles(ctx context.Context, query data.CandleQuery) ([]data.Candle, error) {
	limit := data.NormalizeCandleLimit(query.Limit)
	return store.listLatestNativeCandles(ctx, query, limit)
}

func (store *Store) listNativeCandlesInRange(
	ctx context.Context,
	query data.CandleQuery,
	limit int,
) ([]data.Candle, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT exchange, symbol, interval, open_time, close_time,
		       open::text, high::text, low::text, close::text, volume::text, is_closed
		  FROM market_candles
		 WHERE exchange = $1
		   AND symbol = $2
		   AND interval = $3
		   AND (is_closed OR ($7 AND close_time > now()))
		   AND ($4::timestamptz IS NULL OR open_time >= $4)
		   AND ($5::timestamptz IS NULL OR open_time <= $5)
		 ORDER BY open_time ASC
		 LIMIT $6`,
		query.Exchange, query.Symbol, query.Interval, query.From, query.To, limit, query.IncludeCurrent,
	)
	if err != nil {
		return nil, fmt.Errorf("list candles: %w", err)
	}
	defer rows.Close()

	return pgx.CollectRows(rows, scanCandle)
}

func (store *Store) listLatestNativeCandles(
	ctx context.Context,
	query data.CandleQuery,
	limit int,
) ([]data.Candle, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT exchange, symbol, interval, open_time, close_time,
		       open, high, low, close, volume, is_closed
		  FROM (
			SELECT exchange, symbol, interval, open_time, close_time,
			       open::text AS open, high::text AS high, low::text AS low,
			       close::text AS close, volume::text AS volume, is_closed
			  FROM market_candles
			 WHERE exchange = $1
			   AND symbol = $2
			   AND interval = $3
			   AND (is_closed OR ($7 AND close_time > now()))
			   AND ($4::timestamptz IS NULL OR open_time >= $4)
			   AND ($5::timestamptz IS NULL OR open_time <= $5)
			 ORDER BY open_time DESC
			 LIMIT $6
		  ) latest
		 ORDER BY open_time ASC`,
		query.Exchange, query.Symbol, query.Interval, query.From, query.To, limit, query.IncludeCurrent,
	)
	if err != nil {
		return nil, fmt.Errorf("list latest candles: %w", err)
	}
	defer rows.Close()

	return pgx.CollectRows(rows, scanCandle)
}

func (store *Store) updateTaskFlag(
	ctx context.Context,
	id string,
	column string,
	enabled bool,
	status data.TaskStatus,
	throughNow bool,
) (data.DataSyncTask, error) {
	otherFlag := "realtime_enabled"
	if column == "realtime_enabled" {
		otherFlag = "sync_enabled"
	}
	row := store.pool.QueryRow(ctx, fmt.Sprintf(`
		UPDATE data_sync_tasks
		   SET %[1]s = $2,
		       %[2]s = CASE WHEN $2::boolean THEN false ELSE %[2]s END,
		       status = CASE WHEN NOT $2::boolean AND %[2]s THEN $5 ELSE $3 END,
		       end_time = CASE
		           WHEN $2::boolean AND $8::boolean AND ($9::boolean OR end_time IS NULL)
		           THEN GREATEST(start_time, date_bin(
		               CASE interval
		                 WHEN '1m' THEN INTERVAL '1 minute'
		                 WHEN '5m' THEN INTERVAL '5 minutes'
		                 WHEN '15m' THEN INTERVAL '15 minutes'
		                 WHEN '1h' THEN INTERVAL '1 hour'
		                 WHEN '4h' THEN INTERVAL '4 hours'
		                 WHEN '1d' THEN INTERVAL '1 day'
		               END, now(), TIMESTAMPTZ '1970-01-01 00:00:00+00'))
		           ELSE end_time
		       END,
		       market_pause_sync_enabled = false,
		       market_pause_realtime_enabled = false,
		       %[3]s,
		       next_attempt_at = CASE WHEN $2::boolean THEN NULL ELSE next_attempt_at END,
		       finished_at = CASE WHEN $2::boolean OR %[2]s THEN NULL ELSE now() END,
		       last_error = CASE WHEN $2::boolean THEN NULL ELSE last_error END,
		       updated_at = now()
		 WHERE id = $1
		   AND deleted_at IS NULL
		   AND (NOT $2::boolean OR NOT $8::boolean OR NOT realtime_enabled)
		   AND (
		     status = $3
		     OR ($3 IN ($4, $5, $6) AND status IN ($4, $5, $6))
		     OR ($2::boolean AND status = $7)
		   )
		   AND (
		     NOT $2::boolean
		     OR EXISTS (
		       SELECT 1
		         FROM market_instruments AS instrument
		        WHERE instrument.exchange = data_sync_tasks.exchange
		          AND instrument.symbol = data_sync_tasks.symbol
		          AND instrument.status = 'active'
		     )
		   )
		RETURNING `+dataSyncTaskReturningColumns(),
		column,
		otherFlag,
		clearLeaseCaseAssignments(dataSyncTaskLease, "true")),
		id,
		enabled,
		status,
		data.TaskStatusPending,
		data.TaskStatusRunning,
		data.TaskStatusPaused,
		data.TaskStatusSucceeded,
		column == "sync_enabled",
		throughNow,
	)

	task, err := scanDataSyncTaskRow(row)
	if err != nil {
		if err == pgx.ErrNoRows {
			if exists, existsErr := store.dataSyncTaskExists(ctx, id); existsErr != nil {
				return data.DataSyncTask{}, existsErr
			} else if exists {
				if enabled {
					if active, activeErr := store.dataSyncTaskHasActiveMarketInstrument(ctx, id); activeErr != nil {
						return data.DataSyncTask{}, activeErr
					} else if !active {
						return data.DataSyncTask{}, data.MarketInstrumentNotActiveError()
					}
				}
				return data.DataSyncTask{}, data.DataSyncCommandInvalidStateError()
			}
			return data.DataSyncTask{}, data.ErrNotFound
		}
		return data.DataSyncTask{}, fmt.Errorf("update data sync task: %w", err)
	}
	return task, nil
}

func scanCandle(row pgx.CollectableRow) (data.Candle, error) {
	var candle data.Candle
	err := row.Scan(
		&candle.Exchange,
		&candle.Symbol,
		&candle.Interval,
		&candle.OpenTime,
		&candle.CloseTime,
		&candle.Open,
		&candle.High,
		&candle.Low,
		&candle.Close,
		&candle.Volume,
		&candle.IsClosed,
	)
	return candle, err
}
