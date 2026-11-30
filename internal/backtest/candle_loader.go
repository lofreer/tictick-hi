package backtest

import (
	"context"
	"fmt"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (runner *Runner) loadCandles(ctx context.Context, query data.CandleQuery) (data.CandleResult, error) {
	window, err := data.PlanBacktestCandles(query.Interval, query.From, query.To)
	if err != nil {
		return data.CandleResult{}, err
	}
	pageSize := window.PageSize(query.Limit)
	if pageSize < 1 {
		return data.CandleResult{}, fmt.Errorf("aggregation budget cannot cover one %s candle", query.Interval)
	}
	// Use one source across the whole run so changing the batch size cannot change the series.
	query.AggregateFromMinutes = query.Interval != "1m"
	query.IncludeCurrent = false

	var combined data.CandleResult
	for offset := 0; offset < window.Count; offset += pageSize {
		count := min(pageSize, window.Count-offset)
		start, end := window.OpenAt(offset), window.OpenAt(offset+count-1)
		query.From, query.To, query.Limit = &start, &end, count
		result, err := runner.repository.GetCandles(ctx, query)
		if err == nil {
			err = validateBacktestPage(result, window, offset, count)
		}
		if err != nil {
			return data.CandleResult{}, fmt.Errorf("load %s candles %s to %s: %w", query.Interval, start.Format(time.RFC3339), end.Format(time.RFC3339), err)
		}
		if offset == 0 {
			combined = data.CandleResult{
				Source: result.Source, BaseInterval: result.BaseInterval,
				RequestedInterval: query.Interval, Health: data.CandleHealthOK,
				Candles: make([]data.Candle, 0, window.Count),
			}
		}
		combined.Candles = append(combined.Candles, result.Candles...)
		combined.Coverage.RequiredBaseCandles += result.Coverage.RequiredBaseCandles
		combined.Coverage.BaseLimit += result.Coverage.BaseLimit
		combined.Coverage.ReturnedBaseCandles += result.Coverage.ReturnedBaseCandles
	}
	combined.Window = data.CandleWindow{From: &window.FirstOpen, To: &window.LastOpen, Count: window.Count}
	combined.Coverage.RequestedLimit = window.Count
	combined.Coverage.ReturnedCandles = len(combined.Candles)
	return combined, nil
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
