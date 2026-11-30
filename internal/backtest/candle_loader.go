package backtest

import (
	"context"
	"fmt"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (runner *Runner) visitCandles(ctx context.Context, query data.CandleQuery, visit func(data.CandleResult) error) error {
	window, err := data.PlanBacktestCandles(query.Interval, query.From, query.To)
	if err != nil {
		return err
	}
	pageSize := window.PageSize(query.Limit)
	if pageSize < 1 {
		return fmt.Errorf("aggregation budget cannot cover one %s candle", query.Interval)
	}
	// Use one source across the whole run so changing the batch size cannot change the series.
	query.AggregateFromMinutes = query.Interval != "1m"
	query.IncludeCurrent = false

	for offset := 0; offset < window.Count; offset += pageSize {
		count := min(pageSize, window.Count-offset)
		start, end := window.OpenAt(offset), window.OpenAt(offset+count-1)
		query.From, query.To, query.Limit = &start, &end, count
		result, err := runner.repository.GetCandles(ctx, query)
		if err == nil {
			err = validateBacktestPage(result, window, offset, count)
		}
		if err != nil {
			return fmt.Errorf("load %s candles %s to %s: %w", query.Interval, start.Format(time.RFC3339), end.Format(time.RFC3339), err)
		}
		if err := visit(result); err != nil {
			return err
		}
	}
	return nil
}

func validateBacktestPage(result data.CandleResult, window data.BacktestCandleWindow, offset, count int) error {
	if err := data.ValidateStrategyCandleResult(result); err != nil {
		if len(result.Gaps) != 0 {
			gap := result.Gaps[0]
			return fmt.Errorf("%w, missing %d candles from %s to %s (exclusive)", err, gap.MissingCandles, gap.From.Format(time.RFC3339), gap.To.Format(time.RFC3339))
		}
		return err
	}
	if len(result.Candles) != count {
		return fmt.Errorf("expected %d complete candles, got %d", count, len(result.Candles))
	}
	for index, candle := range result.Candles {
		want := window.OpenAt(offset + index)
		if !candle.IsClosed || !candle.OpenTime.Equal(want) {
			return fmt.Errorf("expected a closed candle at %s", want.Format(time.RFC3339))
		}
	}
	return nil
}
