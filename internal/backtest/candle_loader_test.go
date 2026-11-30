package backtest

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/strategy"
)

type pagedReplayRepository struct {
	*fakeBacktestRepository
	pages []data.CandleQuery
}

func (repository *pagedReplayRepository) GetCandles(_ context.Context, query data.CandleQuery) (data.CandleResult, error) {
	repository.pages = append(repository.pages, query)
	result := data.CandleResult{Health: data.CandleHealthOK}
	for open := *query.From; !open.After(*query.To); {
		_, next, err := data.CandleWindowAt(query.Interval, open)
		if err != nil {
			return data.CandleResult{}, err
		}
		price := []string{"10", "9", "8", "11", "12", "10", "8"}[open.Unix()/3600%7]
		result.Candles = append(result.Candles, data.Candle{OpenTime: open, CloseTime: next, Close: price, IsClosed: true})
		open = next
	}
	return result, nil
}

func TestLoadMinuteReplayStitchesPagesWithoutDuplicatingOrUsingPartialBars(t *testing.T) {
	repository := &pagedReplayRepository{}
	runner := &Runner{repository: repository}
	start := time.Date(2026, 12, 1, 0, 0, 2, 0, time.UTC)
	end := start.Add(6 * time.Minute)
	result, err := runner.loadCandles(t.Context(), data.CandleQuery{Interval: "1m", From: &start, To: &end, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(repository.pages) != 3 || len(result.Candles) != 5 {
		t.Fatalf("pages=%d candles=%d, want 3 and 5", len(repository.pages), len(result.Candles))
	}
	for index, candle := range result.Candles {
		want := start.Truncate(time.Minute).Add(time.Duration(index+1) * time.Minute)
		if !candle.OpenTime.Equal(want) {
			t.Fatalf("candle %d = %s, want %s", index, candle.OpenTime, want)
		}
	}
}

func TestLoadClosedCandlesExcludesBucketAtCutoff(t *testing.T) {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		interval string
		end      time.Time
		want     time.Time
	}{
		{"1h", start.Add(2*time.Hour + 32*time.Minute), start.Add(time.Hour)},
		{"1h", start.Add(2 * time.Hour), start.Add(time.Hour)},
		{"1m", start.Add(2*time.Minute + 32*time.Second), start.Add(time.Minute)},
		{"1M", start.AddDate(0, 1, 14), start},
	} {
		repository := &pagedReplayRepository{}
		runner := &Runner{repository: repository}
		_, err := runner.loadCandles(t.Context(), data.CandleQuery{Interval: tc.interval, From: &start, To: &tc.end, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		if len(repository.pages) != 1 || !repository.pages[0].To.Equal(tc.want) {
			t.Fatalf("%s cutoff %s: got queries %v, want last open %s", tc.interval, tc.end, repository.pages, tc.want)
		}
	}
}

func TestBacktestPagingPreservesSignalsOrdersAndSummary(t *testing.T) {
	start := time.Date(2025, 8, 1, 6, 39, 59, 0, time.UTC)
	end := time.Date(2026, 12, 1, 6, 39, 44, 0, time.UTC)
	query := data.CandleQuery{Interval: "1h", From: &start, To: &end}
	definition, err := strategy.BuiltinRegistry().GetStrategy(t.Context(), "ema-cross")
	if err != nil {
		t.Fatal(err)
	}
	run := func(limit int) ([]strategy.Intent, []data.BacktestOrder, map[string]any) {
		t.Helper()
		repository := &pagedReplayRepository{}
		runner := &Runner{repository: repository}
		query.Limit = limit
		result, err := runner.loadCandles(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		if len(repository.pages) < 2 || len(result.Candles) != 11687 {
			t.Fatalf("pages=%d candles=%d", len(repository.pages), len(result.Candles))
		}
		intents, err := strategy.GenerateIntents(t.Context(), definition, result.Candles, nil)
		if err != nil {
			t.Fatal(err)
		}
		orders, summary, err := runner.execute(data.BacktestTask{InitialBalance: "10000"}, result.Candles, intents, nil)
		if err != nil {
			t.Fatal(err)
		}
		for index := range orders {
			orders[index].ID = ""
		}
		return intents, orders, summary
	}
	intents, orders, summary := run(5000)
	otherIntents, otherOrders, otherSummary := run(917)
	if len(orders) == 0 || !reflect.DeepEqual(intents, otherIntents) || !reflect.DeepEqual(orders, otherOrders) || !reflect.DeepEqual(summary, otherSummary) {
		t.Fatal("changing page size changed the simulated results")
	}
}

func (runner *Runner) loadCandles(ctx context.Context, query data.CandleQuery) (data.CandleResult, error) {
	var combined data.CandleResult
	err := runner.visitCandles(ctx, query, func(page data.CandleResult) error {
		combined.Candles = append(combined.Candles, page.Candles...)
		return nil
	})
	return combined, err
}

func (runner *Runner) execute(task data.BacktestTask, candles []data.Candle, intents []strategy.Intent, intentIDs map[string]string) ([]data.BacktestOrder, map[string]any, error) {
	portfolio, err := newPortfolio(task)
	if err != nil {
		return nil, nil, err
	}
	var orders []data.BacktestOrder
	for _, intent := range intents {
		order, err := portfolio.fill(task.ID, intentIDs[intent.ID], intent)
		if err != nil {
			return nil, nil, err
		}
		if order != nil {
			orders = append(orders, *order)
		}
	}
	return orders, portfolio.summary(lastClose(candles), len(intents)), nil
}
