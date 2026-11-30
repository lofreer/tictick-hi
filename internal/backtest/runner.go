package backtest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/lofreer/tictick-hi/internal/core"
	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/strategy"
	"github.com/lofreer/tictick-hi/internal/workerlease"
	"github.com/lofreer/tictick-hi/internal/workerlog"
)

type Runner struct {
	repository data.BacktestRepository
	strategies strategy.Repository
	config     Config
}

type Config struct {
	WorkerID          string
	LeaseTTL          time.Duration
	HeartbeatInterval time.Duration
	PollInterval      time.Duration
	CandleLimit       int
}

func NewRunner(repository data.BacktestRepository, strategies strategy.Repository, config Config) *Runner {
	if config.WorkerID == "" {
		config.WorkerID = "backtest-worker"
	}
	if config.LeaseTTL <= 0 {
		config.LeaseTTL = 30 * time.Second
	}
	if config.HeartbeatInterval <= 0 {
		config.HeartbeatInterval = config.LeaseTTL / 3
	}
	if config.HeartbeatInterval <= 0 {
		config.HeartbeatInterval = 10 * time.Second
	}
	if config.PollInterval <= 0 {
		config.PollInterval = 10 * time.Second
	}
	if config.CandleLimit <= 0 {
		config.CandleLimit = 5000
	}
	return &Runner{repository: repository, strategies: strategies, config: config}
}

func (runner *Runner) Run(ctx context.Context) error {
	ticker := time.NewTicker(runner.config.PollInterval)
	defer ticker.Stop()

	for {
		if err := runner.RunOnce(ctx); err != nil {
			if workerlease.IsShutdown(ctx, err) {
				return nil
			}
			return err
		}

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (runner *Runner) RunOnce(ctx context.Context) error {
	task, ok, err := runner.repository.ClaimBacktestTask(ctx, runner.config.WorkerID, runner.config.LeaseTTL)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}

	lease := data.BacktestLease{TaskID: task.ID, WorkerID: runner.config.WorkerID, Attempt: task.AttemptCount}
	if err := runner.runTaskWithHeartbeat(ctx, task, lease); err != nil {
		if workerlease.IsShutdown(ctx, err) {
			releaseCtx, cancel := workerlease.ReleaseContext(ctx)
			defer cancel()
			if releaseErr := runner.repository.EndBacktestAttempt(releaseCtx, lease, data.TaskStatusPending, nil); releaseErr != nil && !errors.Is(releaseErr, data.ErrBacktestLeaseLost) {
				return fmt.Errorf("release backtest task on shutdown: %w", releaseErr)
			}
			return nil
		}
		if errors.Is(err, data.ErrBacktestLeaseLost) {
			return nil
		}
		slog.Error(
			"backtest task failed",
			workerlog.TaskTraceAttrs(task.ID, task.RequestID, task.TraceParent, "error", err)...,
		)
		if markErr := runner.repository.EndBacktestAttempt(ctx, lease, data.TaskStatusFailed, err); markErr != nil && !errors.Is(markErr, data.ErrBacktestLeaseLost) {
			return fmt.Errorf("mark backtest failed: %w", markErr)
		}
	}
	return nil
}

func (runner *Runner) runTaskWithHeartbeat(ctx context.Context, task data.BacktestTask, lease data.BacktestLease) (err error) {
	return workerlease.RunWithHeartbeat(
		ctx,
		runner.config.HeartbeatInterval,
		func(heartbeatCtx context.Context) error {
			return runner.repository.HeartbeatBacktestTask(
				heartbeatCtx,
				lease,
				runner.config.LeaseTTL,
			)
		},
		func(runCtx context.Context) error {
			return runner.runTask(runCtx, task, lease)
		},
	)
}

func (runner *Runner) runTask(ctx context.Context, task data.BacktestTask, lease data.BacktestLease) error {
	definition, err := runner.strategies.GetStrategy(ctx, task.StrategyID)
	if err != nil {
		return err
	}
	evaluator, err := strategy.NewCandleEvaluator(definition, task.StrategyParams)
	if err != nil {
		return err
	}
	portfolio, err := newPortfolio(task)
	if err != nil {
		return err
	}
	triggerMode := backtestTriggerMode(task)
	executionInterval := data.BacktestExecutionInterval(task.Interval, triggerMode)
	query := data.CandleQuery{
		Exchange: task.Exchange, Symbol: task.Symbol, Interval: executionInterval,
		From: task.StartTime, To: task.EndTime, Limit: runner.config.CandleLimit, FillMissingMinutes: true,
	}

	var last data.Candle
	var source data.CandleSource
	var baseInterval string
	var pageNumber, candleCount, intentCount, filledMinutes, affectedCandles int
	createdAt := time.Now().UTC()
	err = runner.visitCandles(ctx, query, func(page data.CandleResult) error {
		source, baseInterval = page.Source, page.BaseInterval
		candleCount += len(page.Candles)
		last = page.Candles[len(page.Candles)-1]
		result := data.BacktestResult{TaskID: task.ID}
		for _, candle := range page.Candles {
			if candle.FilledMinutes > 0 {
				filledMinutes += candle.FilledMinutes
				affectedCandles++
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			intent, ok, err := evaluator.Next(candle)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			record, err := backtestIntent(task, intent, createdAt)
			if err != nil {
				return err
			}
			result.Intents = append(result.Intents, record)
			intentCount++
			if candle.FilledMinutes > 0 {
				record.Payload["filledMinutes"] = candle.FilledMinutes
				continue
			}
			order, err := portfolio.fill(task.ID, record.ID, intent)
			if err != nil {
				return err
			}
			if order != nil {
				result.Orders = append(result.Orders, *order)
			}
		}
		pageNumber++
		if len(result.Intents) == 0 {
			return nil
		}
		return runner.repository.StageBacktestPage(ctx, lease, pageNumber, result)
	})
	if err != nil {
		return err
	}

	summary := portfolio.summary(lastClose([]data.Candle{last}), intentCount)
	summary["triggerMode"] = triggerMode
	summary["executionInterval"] = executionInterval
	summary["requestedInterval"] = executionInterval
	summary["baseInterval"] = baseInterval
	summary["candleSource"] = string(source)
	summary["candleHealth"] = string(data.CandleHealthOK)
	summary["filledMinuteCount"] = filledMinutes
	summary["filledExecutionCandleCount"] = affectedCandles
	summary["inputCandleCount"] = candleCount
	summary["strategyCandleCount"] = candleCount
	summary["droppedOpenCandleCount"] = 0
	return runner.repository.CompleteBacktest(ctx, lease, summary)
}

func backtestIntent(task data.BacktestTask, intent strategy.Intent, createdAt time.Time) (data.StrategyIntent, error) {
	id, err := core.NewPrefixedID("si")
	if err != nil {
		return data.StrategyIntent{}, err
	}
	return data.StrategyIntent{
		ID: id, TaskID: task.ID, TaskType: "backtest", StrategyID: task.StrategyID,
		IntentType: intent.Type, IdempotencyKey: task.ID + ":" + intent.ID,
		Payload: intentPayload(task, intent), Policy: "simulate", Status: "accepted", CreatedAt: createdAt,
	}, nil
}

func intentPayload(task data.BacktestTask, intent strategy.Intent) map[string]any {
	payload := map[string]any{}
	for key, value := range intent.Payload {
		payload[key] = value
	}
	payload["taskId"] = task.ID
	payload["taskType"] = "backtest"
	payload["triggerMode"] = backtestTriggerMode(task)
	return payload
}

func backtestTriggerMode(task data.BacktestTask) string {
	if task.TriggerMode == "" {
		return "closed_candle"
	}
	return task.TriggerMode
}
