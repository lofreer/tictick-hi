package datasync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/lofreer/tictick-hi/internal/exchange"
	"github.com/lofreer/tictick-hi/internal/workerlease"
	"github.com/lofreer/tictick-hi/internal/workerlog"
)

const maxSyncBatchesPerPoll = 16

func (runner *Runner) Run(ctx context.Context) error {
	ticker := time.NewTicker(runner.config.PollInterval)
	defer ticker.Stop()

	for {
		// Drain a bounded backlog burst; idle or stalled tasks keep the polling cadence.
		for range maxSyncBatchesPerPoll {
			progress, err := runner.runOnce(ctx)
			if err != nil {
				if workerlease.IsShutdown(ctx, err) {
					return nil
				}
				return err
			}
			if !progress || ctx.Err() != nil {
				break
			}
		}

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (runner *Runner) RunOnce(ctx context.Context) error {
	_, err := runner.runOnce(ctx)
	return err
}

func (runner *Runner) runOnce(ctx context.Context) (bool, error) {
	task, ok, err := runner.repository.ClaimDataSyncTask(ctx, runner.config.WorkerID, runner.config.LeaseTTL)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}

	progress, err := runner.syncTaskWithHeartbeat(ctx, task)
	if err != nil {
		if workerlease.IsShutdown(ctx, err) {
			releaseCtx, cancel := workerlease.ReleaseContext(ctx)
			defer cancel()
			if releaseErr := runner.releaseDataSyncTaskOnShutdown(releaseCtx, task); releaseErr != nil {
				return false, releaseErr
			}
			return false, nil
		}
		if errors.Is(err, errDataSyncExchangeFetchLockHeld) {
			releaseCtx, cancel := workerlease.ReleaseContext(ctx)
			defer cancel()
			if recordErr := runner.recordDataSyncExchangeFetchLockSkipped(releaseCtx, task.Exchange); recordErr != nil {
				slog.Error(
					"record data sync exchange fetch lock skip failed",
					workerlog.TaskTraceAttrs(
						task.ID,
						task.RequestID,
						task.TraceParent,
						"exchange",
						task.Exchange,
						"error",
						recordErr,
					)...,
				)
			}
			if releaseErr := runner.releaseDataSyncTaskAfterExchangeFetchLockSkip(releaseCtx, task); releaseErr != nil {
				return false, releaseErr
			}
			slog.Info(
				"data sync task released; exchange fetch lock held",
				workerlog.TaskTraceAttrs(task.ID, task.RequestID, task.TraceParent, "exchange", task.Exchange)...,
			)
			return false, nil
		}
		var lockErr dataSyncExchangeFetchLockError
		if errors.As(err, &lockErr) {
			releaseCtx, cancel := workerlease.ReleaseContext(ctx)
			defer cancel()
			if releaseErr := runner.releaseDataSyncTaskAfterExchangeFetchLockError(releaseCtx, task); releaseErr != nil {
				return false, releaseErr
			}
			return false, lockErr
		}
		if isDataSyncLeaseRace(err) {
			slog.Info(
				"data sync task no longer owned by worker",
				workerlog.TaskTraceAttrs(task.ID, task.RequestID, task.TraceParent, "error", err)...,
			)
			return false, nil
		}
		if exchange.IsTemporaryError(err) {
			nextAttemptAt := runner.nextAttemptAt(task, err)
			slog.Warn(
				"data sync task will retry after temporary market data error",
				workerlog.TaskTraceAttrs(
					task.ID,
					task.RequestID,
					task.TraceParent,
					"next_attempt_at",
					nextAttemptAt,
					"error",
					err,
				)...,
			)
			if retryErr := runner.repository.RecordDataSyncRetry(ctx, task.ID, runner.config.WorkerID, err, &nextAttemptAt); retryErr != nil {
				if isDataSyncLeaseRace(retryErr) {
					slog.Info(
						"data sync task no longer owned before retry was recorded",
						workerlog.TaskTraceAttrs(task.ID, task.RequestID, task.TraceParent, "error", retryErr)...,
					)
					return false, nil
				}
				return false, fmt.Errorf("record data sync retry: %w", retryErr)
			}
			return false, nil
		}
		slog.Error(
			"data sync task failed",
			workerlog.TaskTraceAttrs(task.ID, task.RequestID, task.TraceParent, "error", err)...,
		)
		if markErr := runner.repository.MarkDataSyncFailed(ctx, task.ID, runner.config.WorkerID, err); markErr != nil {
			if isDataSyncLeaseRace(markErr) {
				slog.Info(
					"data sync task no longer owned before failure was recorded",
					workerlog.TaskTraceAttrs(task.ID, task.RequestID, task.TraceParent, "error", markErr)...,
				)
				return false, nil
			}
			return false, fmt.Errorf("mark data sync failed: %w", markErr)
		}
	}
	return progress, nil
}
