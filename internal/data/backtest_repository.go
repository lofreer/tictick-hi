package data

import (
	"context"
	"errors"
	"time"
)

var ErrBacktestLeaseLost = errors.New("backtest lease lost")

type BacktestLease struct {
	TaskID   string
	WorkerID string
	Attempt  int
}

type BacktestRepository interface {
	ClaimBacktestTask(ctx context.Context, workerID string, leaseTTL time.Duration) (BacktestTask, bool, error)
	HeartbeatBacktestTask(ctx context.Context, lease BacktestLease, leaseTTL time.Duration) error
	StageBacktestPage(ctx context.Context, lease BacktestLease, page int, result BacktestResult) error
	CompleteBacktest(ctx context.Context, lease BacktestLease, summary map[string]any) error
	EndBacktestAttempt(ctx context.Context, lease BacktestLease, status TaskStatus, taskErr error) error
	GetCandles(ctx context.Context, query CandleQuery) (CandleResult, error)
}

// BacktestFactQuery limits a detail list or selects orders within a chart window.
type BacktestFactQuery struct {
	Limit  int
	Offset int
	From   *time.Time
	To     *time.Time
}
