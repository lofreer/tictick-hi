package backtest

import (
	"context"
	"fmt"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (runner *Runner) loadCandles(ctx context.Context, query data.CandleQuery) (data.CandleResult, error) {
	if query.Interval != "1m" || query.From == nil || query.To == nil {
		return runner.repository.GetCandles(ctx, query)
	}
	pageLimit := data.NormalizeCandleLimit(query.Limit)
	if !query.To.After(query.From.Add(time.Duration(pageLimit-1) * time.Minute)) {
		return runner.repository.GetCandles(ctx, query)
	}

	from := query.From.UTC().Truncate(time.Minute)
	if from.Before(*query.From) {
		from = from.Add(time.Minute)
	}
	last := query.To.UTC().Truncate(time.Minute).Add(-time.Minute)
	const maxReplayCandles = 365 * 24 * 60
	if last.Sub(from)/time.Minute >= maxReplayCandles {
		return data.CandleResult{}, fmt.Errorf("minute replay covers more than %d candles", maxReplayCandles)
	}

	var combined data.CandleResult
	for start := from; !start.After(last); {
		end := start.Add(time.Duration(pageLimit-1) * time.Minute)
		if end.After(last) {
			end = last
		}
		page := query
		page.From, page.To, page.Limit = &start, &end, pageLimit
		result, err := runner.repository.GetCandles(ctx, page)
		if err == nil {
			err = data.ValidateStrategyCandleResult(result)
		}
		if err == nil && len(result.Candles) != int(end.Sub(start)/time.Minute)+1 {
			err = fmt.Errorf("minute candles do not cover the requested page")
		}
		if err != nil {
			return data.CandleResult{}, fmt.Errorf("load minute replay %s to %s: %w", start.Format(time.RFC3339), end.Format(time.RFC3339), err)
		}
		if combined.Candles == nil {
			combined = result
		} else {
			combined.Candles = append(combined.Candles, result.Candles...)
		}
		start = end.Add(time.Minute)
	}
	return combined, nil
}
