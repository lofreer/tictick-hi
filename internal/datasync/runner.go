package datasync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/exchange"
	"github.com/lofreer/tictick-hi/internal/workerlease"
)

type Runner struct {
	repository     data.SyncRepository
	lockRepository data.SyncFetchLockRepository
	registry       exchange.Registry
	config         Config
	now            func() time.Time
}

type Config struct {
	WorkerID          string
	LeaseTTL          time.Duration
	HeartbeatInterval time.Duration
	PollInterval      time.Duration
	BatchLimit        int
	OverlapCandles    int
	DefaultLookback   time.Duration
	FetchRetries      int
	RetryDelay        time.Duration
	RetryBackoff      time.Duration
	MaxRetryBackoff   time.Duration
}

const RealtimeSyncModeRESTPolling = "rest_polling"

var errDataSyncExchangeFetchLockHeld = errors.New("data sync exchange fetch lock is held")

type dataSyncExchangeFetchLockError struct {
	err error
}

func (lockErr dataSyncExchangeFetchLockError) Error() string {
	return fmt.Sprintf("data sync exchange fetch lock: %v", lockErr.err)
}

func (lockErr dataSyncExchangeFetchLockError) Unwrap() error {
	return lockErr.err
}

const DefaultPollInterval = 3 * time.Second

func NewRunner(repository data.SyncRepository, registry exchange.Registry, config Config) *Runner {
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
		config.PollInterval = DefaultPollInterval
	}
	if config.BatchLimit <= 0 {
		config.BatchLimit = 500
	}
	if config.OverlapCandles < 0 {
		config.OverlapCandles = 0
	}
	if config.DefaultLookback <= 0 {
		config.DefaultLookback = 500 * time.Minute
	}
	if config.FetchRetries <= 0 {
		config.FetchRetries = 2
	}
	if config.RetryDelay <= 0 {
		config.RetryDelay = 250 * time.Millisecond
	}
	if config.RetryBackoff <= 0 {
		config.RetryBackoff = 30 * time.Second
	}
	if config.MaxRetryBackoff <= 0 {
		config.MaxRetryBackoff = 5 * time.Minute
	}
	if config.MaxRetryBackoff < config.RetryBackoff {
		config.MaxRetryBackoff = config.RetryBackoff
	}
	if config.WorkerID == "" {
		config.WorkerID = "sync-worker"
	}
	lockRepository, _ := repository.(data.SyncFetchLockRepository)

	return &Runner{
		repository:     repository,
		lockRepository: lockRepository,
		registry:       registry,
		config:         config,
		now:            func() time.Time { return time.Now().UTC() },
	}
}

func (runner *Runner) recordDataSyncExchangeFetchLockSkipped(ctx context.Context, exchange string) error {
	if runner.lockRepository == nil {
		return nil
	}
	return runner.lockRepository.RecordDataSyncExchangeFetchLockSkipped(ctx, exchange, runner.now())
}

func (runner *Runner) syncTaskWithHeartbeat(ctx context.Context, task data.DataSyncTask) (progress bool, err error) {
	err = workerlease.RunWithHeartbeat(
		ctx,
		runner.config.HeartbeatInterval,
		func(heartbeatCtx context.Context) error {
			return runner.repository.HeartbeatDataSyncTask(
				heartbeatCtx,
				task.ID,
				runner.config.WorkerID,
				runner.config.LeaseTTL,
			)
		},
		func(runCtx context.Context) error {
			var syncErr error
			progress, syncErr = runner.syncTask(runCtx, task)
			return syncErr
		},
	)
	return progress, err
}

func (runner *Runner) syncTask(ctx context.Context, task data.DataSyncTask) (bool, error) {
	duration, err := data.IntervalDuration(task.Interval)
	if err != nil {
		return false, err
	}

	if isAlreadySyncedThroughEnd(task, duration) {
		return false, runner.repository.SaveDataSyncResult(ctx, data.DataSyncResult{
			TaskID:    task.ID,
			WorkerID:  runner.config.WorkerID,
			Completed: true,
		})
	}

	client, err := runner.registry.Client(task.Exchange)
	if err != nil {
		return false, err
	}

	window := runner.syncWindow(task, duration)
	if window.from.After(window.to) || (!task.RealtimeEnabled && window.from.Equal(window.to)) {
		return false, runner.repository.SaveDataSyncResult(ctx, data.DataSyncResult{
			TaskID:    task.ID,
			WorkerID:  runner.config.WorkerID,
			Completed: !task.RealtimeEnabled,
		})
	}

	if runner.lockRepository == nil {
		return false, dataSyncExchangeFetchLockError{err: errors.New("sync repository does not support exchange fetch locks")}
	}
	unlock, locked, err := runner.lockRepository.TryLockDataSyncExchangeFetch(ctx, task.Exchange)
	if err != nil {
		return false, dataSyncExchangeFetchLockError{err: err}
	}
	if !locked {
		return false, errDataSyncExchangeFetchLockHeld
	}

	fetch := client.FetchCandles
	fetchEnd := window.to
	currentClient, supportsCurrent := client.(exchange.CurrentCandleClient)
	// Recent candles can include the current bar. Historical backlog still uses the history feed.
	latestWindow := task.RealtimeEnabled && supportsCurrent &&
		window.to.Sub(window.from)/duration < time.Duration(min(runner.config.BatchLimit, 100))
	if latestWindow {
		fetch = currentClient.FetchCurrentCandles
		fetchEnd = runner.now()
	}
	historyClient, supportsForwardHistory := client.(exchange.OldestFirstHistoryClient)
	sparseHistory := !latestWindow && supportsForwardHistory && historyClient.OldestFirstHistory()
	if sparseHistory && task.LatestSyncedOpenTime != nil {
		next := task.LatestSyncedOpenTime.Add(duration)
		if next.After(window.from) {
			window.from = next
		}
	}
	candles, err := runner.fetchCandles(ctx, task, fetch, exchange.CandleRequest{
		Exchange: task.Exchange,
		Symbol:   task.Symbol,
		Interval: task.Interval,
		From:     window.from,
		To:       fetchEnd,
		Limit:    runner.config.BatchLimit,
	})
	if unlockErr := unlockDataSyncExchangeFetch(unlock); unlockErr != nil {
		return false, dataSyncExchangeFetchLockError{err: unlockErr}
	}
	if err != nil {
		return false, err
	}
	closedCandles := data.ClosedCandles(candles)
	closedCandles = slices.DeleteFunc(closedCandles, func(candle data.Candle) bool {
		return !candle.OpenTime.Before(window.to) || (sparseHistory && candle.OpenTime.Before(window.from))
	})
	if err := data.ValidateCandleSeriesForTarget(closedCandles, task.Exchange, task.Symbol, task.Interval); err != nil {
		return false, fmt.Errorf("validate fetched candles: %w", err)
	}

	toSave := closedCandles
	if latestWindow {
		for _, candle := range candles {
			if !candle.IsClosed && candle.OpenTime.Equal(window.to) {
				if err := data.ValidateCandleSeriesForTarget([]data.Candle{candle}, task.Exchange, task.Symbol, task.Interval); err == nil {
					toSave = append(toSave, candle)
				}
				break
			}
		}
	}
	var cursorOpenTime *time.Time
	emptyBatch := len(candles) == 0
	if sparseHistory {
		cursorOpenTime = data.SparseHistoryCursor(closedCandles, task.LatestSyncedOpenTime)
		reachedEnd := task.EndTime == nil || !window.to.Before(*task.EndTime)
		emptyBatch = reachedEnd && len(closedCandles) == 0
	} else {
		cursorOpenTime = nextCursorOpenTime(task, duration, closedCandles)
	}
	if err := runner.repository.HeartbeatDataSyncTask(ctx, task.ID, runner.config.WorkerID, runner.config.LeaseTTL); err != nil {
		return false, err
	}
	err = runner.repository.SaveDataSyncResult(ctx, data.DataSyncResult{
		TaskID:        task.ID,
		WorkerID:      runner.config.WorkerID,
		Candles:       toSave,
		LastOpenTime:  cursorOpenTime,
		Completed:     runner.isCompleted(task, duration, window.to, cursorOpenTime, emptyBatch),
		SparseHistory: sparseHistory,
	})
	progress := cursorOpenTime != nil && cursorOpenTime.Add(duration).Before(window.to)
	return progress && err == nil, err
}

func unlockDataSyncExchangeFetch(unlock func(context.Context) error) error {
	releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return unlock(releaseCtx)
}

func (runner *Runner) nextAttemptAt(task data.DataSyncTask, taskErr error) time.Time {
	attempt := task.AttemptCount
	if attempt < 1 {
		attempt = 1
	}
	delay := boundedExponentialBackoff(runner.config.RetryBackoff, runner.config.MaxRetryBackoff, attempt)
	if retryAfter, ok := exchange.RetryAfter(taskErr); ok && retryAfter > delay {
		delay = retryAfter
	}
	return runner.now().Add(delay)
}

func boundedExponentialBackoff(base time.Duration, maxDelay time.Duration, attempt int) time.Duration {
	if attempt <= 1 {
		return base
	}
	delay := base
	for current := 1; current < attempt; current++ {
		if delay >= maxDelay/2 {
			return maxDelay
		}
		delay *= 2
	}
	if delay > maxDelay {
		return maxDelay
	}
	return delay
}

type syncWindow struct {
	from time.Time
	to   time.Time
}

func (runner *Runner) syncWindow(task data.DataSyncTask, interval time.Duration) syncWindow {
	now := runner.now()
	to := now.Truncate(interval)
	if !task.RealtimeEnabled && task.EndTime != nil && task.EndTime.Before(to) {
		to = *task.EndTime
	}

	from := to.Add(-runner.config.DefaultLookback).Truncate(interval)
	if task.StartTime != nil {
		from = *task.StartTime
	}
	if task.LatestSyncedOpenTime != nil {
		from = task.LatestSyncedOpenTime.Add(-time.Duration(runner.config.OverlapCandles) * interval)
		if task.StartTime != nil && from.Before(*task.StartTime) {
			from = *task.StartTime
		}
	}

	return syncWindow{from: from.UTC(), to: to.UTC()}
}

func (runner *Runner) isCompleted(
	task data.DataSyncTask,
	interval time.Duration,
	windowEnd time.Time,
	cursorOpenTime *time.Time,
	emptyBatch bool,
) bool {
	if task.RealtimeEnabled {
		return false
	}
	if cursorOpenTime == nil {
		return emptyBatch
	}
	target := windowEnd
	if task.EndTime != nil {
		target = task.EndTime.UTC()
	}
	return !cursorOpenTime.Add(interval).Before(target)
}

func isAlreadySyncedThroughEnd(task data.DataSyncTask, interval time.Duration) bool {
	if task.RealtimeEnabled || task.EndTime == nil || task.LatestSyncedOpenTime == nil {
		return false
	}
	nextOpen := task.LatestSyncedOpenTime.Add(interval)
	return !nextOpen.Before(task.EndTime.UTC())
}

func nextCursorOpenTime(
	task data.DataSyncTask,
	interval time.Duration,
	candles []data.Candle,
) *time.Time {
	ordered := uniqueSortedOpenTimes(candles)
	if len(ordered) == 0 {
		return nil
	}

	chainStart := ordered[0]
	chainTip := chainStart
	for _, openTime := range ordered[1:] {
		expected := chainTip.Add(interval)
		if !openTime.Equal(expected) {
			break
		}
		chainTip = openTime
	}

	if task.LatestSyncedOpenTime == nil {
		return ptrTime(chainTip)
	}
	current := task.LatestSyncedOpenTime.UTC()
	if !chainTip.After(current) {
		return nil
	}
	if chainStart.After(current.Add(interval)) {
		return nil
	}
	return ptrTime(chainTip)
}

func uniqueSortedOpenTimes(candles []data.Candle) []time.Time {
	openTimes := make([]time.Time, 0, len(candles))
	seen := make(map[time.Time]struct{}, len(candles))
	for _, candle := range candles {
		openTime := candle.OpenTime.UTC()
		if _, exists := seen[openTime]; exists {
			continue
		}
		seen[openTime] = struct{}{}
		openTimes = append(openTimes, openTime)
	}
	sort.Slice(openTimes, func(left int, right int) bool {
		return openTimes[left].Before(openTimes[right])
	})
	return openTimes
}

func ptrTime(value time.Time) *time.Time {
	return &value
}
