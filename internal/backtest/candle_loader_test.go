package backtest

import (
	"context"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

type pagedReplayRepository struct {
	*fakeBacktestRepository
	pages []data.CandleQuery
}

func (repository *pagedReplayRepository) GetCandles(_ context.Context, query data.CandleQuery) (data.CandleResult, error) {
	repository.pages = append(repository.pages, query)
	result := data.CandleResult{Health: data.CandleHealthOK}
	for open := *query.From; !open.After(*query.To); open = open.Add(time.Minute) {
		result.Candles = append(result.Candles, data.Candle{OpenTime: open, IsClosed: true})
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
