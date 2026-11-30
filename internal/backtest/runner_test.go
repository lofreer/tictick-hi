package backtest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/strategy"
)

func TestRunnerRunOnceSavesOrders(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repository := &fakeBacktestRepository{
		task: data.BacktestTask{
			ID:             "bt_1",
			Name:           "EMA",
			Exchange:       "binance",
			Symbol:         "BTCUSDT",
			Interval:       "1m",
			StartTime:      &start,
			EndTime:        ptrTime(start.Add(7 * time.Minute)),
			StrategyID:     "ema-cross",
			StrategyParams: map[string]any{"fastPeriod": 2, "slowPeriod": 3, "orderSize": 0.1, "signalMode": "order"},
			InitialBalance: "1000",
			Status:         data.TaskStatusPending,
		},
		candles: runnerTestCandles([]string{"10", "9", "8", "11", "12", "10", "8"}),
	}
	runner := NewRunner(repository, strategy.BuiltinRegistry(), Config{WorkerID: "test-worker"})

	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}

	if !repository.saved {
		t.Fatal("expected result to be saved")
	}
	if repository.result.TaskID != "bt_1" {
		t.Fatalf("task id = %s", repository.result.TaskID)
	}
	if len(repository.result.Orders) == 0 {
		t.Fatal("expected at least one saved order")
	}
	if len(repository.result.Intents) == 0 {
		t.Fatal("expected at least one saved intent")
	}
	intentIDs := map[string]bool{}
	for _, intent := range repository.result.Intents {
		intentIDs[intent.ID] = true
	}
	if !intentIDs[repository.result.Orders[0].IntentID] {
		t.Fatalf("order intent id %s not found in saved intents: %#v", repository.result.Orders[0].IntentID, repository.result.Intents)
	}
	if repository.heartbeats == 0 {
		t.Fatal("expected heartbeat to be refreshed")
	}
	if repository.result.ResultSummary["totalOrders"] == nil {
		t.Fatalf("missing total orders summary: %#v", repository.result.ResultSummary)
	}
}

func TestRunnerRunOnceStoresNotificationIntentsWithoutOrders(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repository := &fakeBacktestRepository{
		task: data.BacktestTask{
			ID:             "bt_1",
			Name:           "EMA",
			Exchange:       "binance",
			Symbol:         "BTCUSDT",
			Interval:       "1m",
			StartTime:      &start,
			EndTime:        ptrTime(start.Add(7 * time.Minute)),
			StrategyID:     "ema-cross",
			StrategyParams: map[string]any{"fastPeriod": 2, "slowPeriod": 3, "orderSize": 0.1, "signalMode": "notification"},
			InitialBalance: "1000",
			Status:         data.TaskStatusPending,
		},
		candles: runnerTestCandles([]string{"10", "9", "8", "11", "12", "10", "8"}),
	}
	runner := NewRunner(repository, strategy.BuiltinRegistry(), Config{WorkerID: "test-worker"})

	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(repository.result.Intents) == 0 {
		t.Fatal("expected notification intent to be saved")
	}
	if repository.result.Intents[0].IntentType != strategy.IntentTypeNotification {
		t.Fatalf("intent type = %s", repository.result.Intents[0].IntentType)
	}
	if len(repository.result.Orders) != 0 {
		t.Fatalf("notification intent should not create orders: %#v", repository.result.Orders)
	}
}

func TestRunnerRunOnceUsesOneMinuteExecutionForMinuteReplay(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repository := &fakeBacktestRepository{
		task: data.BacktestTask{
			ID:             "bt_1",
			Name:           "EMA",
			Exchange:       "binance",
			Symbol:         "BTCUSDT",
			Interval:       "5m",
			StartTime:      &start,
			EndTime:        ptrTime(start.Add(7 * time.Minute)),
			StrategyID:     "ema-cross",
			StrategyParams: map[string]any{"fastPeriod": 2, "slowPeriod": 3, "orderSize": 0.1, "signalMode": "order"},
			InitialBalance: "1000",
			TriggerMode:    "minute_replay",
			Status:         data.TaskStatusPending,
		},
		candles: runnerTestCandles([]string{"10", "9", "8", "11", "12", "10", "8"}),
	}
	runner := NewRunner(repository, strategy.BuiltinRegistry(), Config{WorkerID: "test-worker"})

	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}

	if repository.query.Interval != "1m" {
		t.Fatalf("query interval = %s", repository.query.Interval)
	}
	if repository.result.ResultSummary["executionInterval"] != "1m" {
		t.Fatalf("summary = %#v", repository.result.ResultSummary)
	}
	if repository.result.ResultSummary["triggerMode"] != "minute_replay" {
		t.Fatalf("summary = %#v", repository.result.ResultSummary)
	}
}

func TestRunnerRunOnceRejectsUnclosedCandleInsideWindow(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	candles := runnerTestCandles([]string{"10", "10", "10", "10", "10", "12"})
	for index := range candles {
		candles[index].OpenTime = start.Add(time.Duration(index) * 5 * time.Minute)
	}
	candles[len(candles)-1].IsClosed = false
	repository := &fakeBacktestRepository{
		task: data.BacktestTask{
			ID:             "bt_1",
			Name:           "Breakout",
			Exchange:       "binance",
			Symbol:         "BTCUSDT",
			Interval:       "5m",
			StartTime:      &start,
			EndTime:        ptrTime(start.Add(30 * time.Minute)),
			StrategyID:     "breakout-range",
			StrategyParams: map[string]any{"lookback": 5, "breakoutBufferPct": 0, "orderSize": 0.1, "signalMode": "order", "side": "both"},
			InitialBalance: "1000",
			TriggerMode:    "closed_candle",
			Status:         data.TaskStatusPending,
		},
		candles: candles,
	}
	runner := NewRunner(repository, strategy.BuiltinRegistry(), Config{WorkerID: "test-worker"})

	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}

	if repository.saved || repository.failedErr == nil || !strings.Contains(repository.failedErr.Error(), "expected a closed candle") {
		t.Fatalf("unclosed candle should fail the run: %v", repository.failedErr)
	}
}

func TestRunnerRunOnceFailsOnUnhealthyCandles(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repository := &fakeBacktestRepository{
		task: data.BacktestTask{
			ID:             "bt_1",
			Name:           "EMA",
			Exchange:       "binance",
			Symbol:         "BTCUSDT",
			Interval:       "1m",
			StartTime:      &start,
			EndTime:        ptrTime(start.Add(10 * time.Minute)),
			StrategyID:     "ema-cross",
			StrategyParams: map[string]any{"fastPeriod": 2, "slowPeriod": 3, "orderSize": 0.1, "signalMode": "order"},
			InitialBalance: "1000",
			Status:         data.TaskStatusPending,
		},
		candleResult: &data.CandleResult{
			Candles:           runnerTestCandles([]string{"10", "9", "8", "11", "12", "10", "8"}),
			Source:            data.CandleSourceNative,
			RequestedInterval: "1m",
			BaseInterval:      "1m",
			Health:            data.CandleHealthGap,
		},
	}
	runner := NewRunner(repository, strategy.BuiltinRegistry(), Config{WorkerID: "test-worker"})

	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}

	if !repository.failed {
		t.Fatal("expected backtest to be marked failed")
	}
	if repository.saved {
		t.Fatal("unhealthy candle data should not save backtest result")
	}
	if repository.failedErr == nil || !strings.Contains(repository.failedErr.Error(), "candle data health is gap") {
		t.Fatalf("unexpected failure error: %v", repository.failedErr)
	}
}

func TestRunnerReleasesLeaseOnShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repository := &fakeBacktestRepository{
		task: data.BacktestTask{
			ID:             "bt_1",
			Name:           "EMA",
			Exchange:       "binance",
			Symbol:         "BTCUSDT",
			Interval:       "1m",
			StartTime:      &start,
			EndTime:        ptrTime(start.Add(10 * time.Minute)),
			StrategyID:     "ema-cross",
			StrategyParams: map[string]any{"fastPeriod": 2, "slowPeriod": 3, "orderSize": 0.1, "signalMode": "order"},
			InitialBalance: "1000",
			Status:         data.TaskStatusRunning,
		},
		cancelOnGetCandles: cancel,
	}
	runner := NewRunner(repository, strategy.BuiltinRegistry(), Config{WorkerID: "test-worker"})

	if err := runner.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if !repository.released {
		t.Fatal("expected lease to be released on shutdown")
	}
	if repository.failed {
		t.Fatal("shutdown should not mark backtest failed")
	}
	if repository.saved {
		t.Fatal("shutdown should not save backtest result")
	}
}

func TestRunnerExecuteAppliesFeeAndSlippage(t *testing.T) {
	runner := &Runner{}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	task := data.BacktestTask{
		ID:             "bt_fee",
		InitialBalance: "1000",
		FeeBps:         "10",
		SlippageBps:    "100",
	}
	intents := []strategy.Intent{
		{
			ID:         "buy_1",
			Type:       strategy.IntentTypeOrder,
			Side:       "buy",
			Price:      "100",
			Quantity:   "1",
			OccurredAt: start,
		},
		{
			ID:         "sell_1",
			Type:       strategy.IntentTypeOrder,
			Side:       "sell",
			Price:      "120",
			Quantity:   "1",
			OccurredAt: start.Add(time.Minute),
		},
	}

	orders, summary, err := runner.execute(
		task,
		runnerTestCandles([]string{"120"}),
		intents,
		map[string]string{"buy_1": "si_buy", "sell_1": "si_sell"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(orders) != 2 {
		t.Fatalf("orders = %#v", orders)
	}
	if orders[0].Price != "101.00000000" || orders[1].Price != "118.80000000" {
		t.Fatalf("unexpected fill prices: %#v", orders)
	}
	if summary["feeBps"] != "10.0000" ||
		summary["slippageBps"] != "100.0000" ||
		summary["totalFees"] != "0.2198" ||
		summary["finalEquity"] != "1017.5802" ||
		summary["returnPct"] != "1.7580" {
		t.Fatalf("unexpected summary: %#v", summary)
	}
}

type fakeBacktestRepository struct {
	task               data.BacktestTask
	candles            []data.Candle
	candleResult       *data.CandleResult
	query              data.CandleQuery
	result             data.BacktestResult
	claimed            bool
	saved              bool
	failed             bool
	failedErr          error
	released           bool
	heartbeats         int
	cancelOnGetCandles func()
}

func (repository *fakeBacktestRepository) ClaimBacktestTask(
	context.Context,
	string,
	time.Duration,
) (data.BacktestTask, bool, error) {
	if repository.claimed {
		return data.BacktestTask{}, false, nil
	}
	repository.claimed = true
	return repository.task, true, nil
}

func (repository *fakeBacktestRepository) HeartbeatBacktestTask(
	context.Context,
	data.BacktestLease,
	time.Duration,
) error {
	repository.heartbeats++
	return nil
}

func (repository *fakeBacktestRepository) StageBacktestPage(_ context.Context, lease data.BacktestLease, _ int, result data.BacktestResult) error {
	repository.result.TaskID = lease.TaskID
	repository.result.Intents = append(repository.result.Intents, result.Intents...)
	repository.result.Orders = append(repository.result.Orders, result.Orders...)
	return nil
}

func (repository *fakeBacktestRepository) CompleteBacktest(_ context.Context, lease data.BacktestLease, summary map[string]any) error {
	repository.saved = true
	repository.result.TaskID = lease.TaskID
	repository.result.ResultSummary = summary
	return nil
}

func (repository *fakeBacktestRepository) EndBacktestAttempt(_ context.Context, _ data.BacktestLease, status data.TaskStatus, err error) error {
	repository.released = status == data.TaskStatusPending
	repository.failed = status == data.TaskStatusFailed
	repository.failedErr = err
	return nil
}

func (repository *fakeBacktestRepository) GetCandles(
	ctx context.Context,
	query data.CandleQuery,
) (data.CandleResult, error) {
	repository.query = query
	if repository.cancelOnGetCandles != nil {
		repository.cancelOnGetCandles()
		<-ctx.Done()
		return data.CandleResult{}, ctx.Err()
	}
	if repository.candleResult != nil {
		result := *repository.candleResult
		result.Candles = append([]data.Candle(nil), repository.candleResult.Candles...)
		return result, nil
	}
	return data.CandleResult{
		Candles:           append([]data.Candle(nil), repository.candles...),
		Source:            data.CandleSourceNative,
		RequestedInterval: query.Interval,
		BaseInterval:      query.Interval,
		Health:            data.CandleHealthOK,
	}, nil
}

func runnerTestCandles(closes []string) []data.Candle {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	candles := make([]data.Candle, 0, len(closes))
	for index, closePrice := range closes {
		openTime := start.Add(time.Duration(index) * time.Minute)
		candles = append(candles, data.Candle{
			Exchange:  "binance",
			Symbol:    "BTCUSDT",
			Interval:  "1m",
			OpenTime:  openTime,
			CloseTime: openTime.Add(time.Minute),
			Open:      closePrice,
			High:      closePrice,
			Low:       closePrice,
			Close:     closePrice,
			Volume:    "1",
			IsClosed:  true,
		})
	}
	return candles
}

func ptrTime(value time.Time) *time.Time {
	return &value
}

func TestRunnerDoesNotFillOrdersOnCandlesWithRepairedMinutes(t *testing.T) {
	candles := runnerTestCandles([]string{"10", "11"})
	candles[1].FilledMinutes = 1
	start := candles[0].OpenTime
	repository := &fakeBacktestRepository{
		task: data.BacktestTask{
			ID: "bt_1", Exchange: "binance", Symbol: "BTCUSDT", Interval: "1m",
			StartTime: &start, EndTime: ptrTime(start.Add(2 * time.Minute)),
			StrategyID: "ema-cross", InitialBalance: "1000",
		},
		candles: candles,
	}
	runner := NewRunner(repository, strategy.BuiltinRegistry(), Config{})
	if err := runner.RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !repository.saved || len(repository.result.Intents) != 1 || len(repository.result.Orders) != 0 {
		t.Fatalf("expected signal but no simulated order, got %+v", repository.result)
	}
	if repository.result.Intents[0].Payload["filledMinutes"] != 1 ||
		repository.result.ResultSummary["filledMinuteCount"] != 1 {
		t.Fatalf("missing fill metadata: %+v", repository.result)
	}
}
