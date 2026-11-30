package data

import (
	"strings"
	"testing"
	"time"
)

func TestBacktestFillsMinutesBeforeAggregation(t *testing.T) {
	start := time.Date(2017, 12, 4, 6, 0, 0, 0, time.UTC)
	at := func(minute int) time.Time { return start.Add(time.Duration(minute) * time.Minute) }
	store := fakeCandleStore{candles: []Candle{
		testIntervalCandle("1m", at(-1), "10"),
		testIntervalCandle("1m", at(1), "12"),
		testIntervalCandle("1m", at(4), "13"),
		testIntervalCandle("1m", at(10), "15"),
	}}
	provider := NewCandleProvider(store)

	query := dataQuery("1m")
	from, to := at(0), at(3)
	query.From, query.To, query.Limit = &from, &to, 4
	original, err := provider.GetCandles(t.Context(), query)
	if err != nil || original.Health != CandleHealthGap || len(original.Candles) != 1 {
		t.Fatalf("expected original gap, got %+v, %v", original, err)
	}

	query.FillMissingMinutes = true
	filled, err := provider.GetCandles(t.Context(), query)
	if err != nil || filled.Health != CandleHealthOK || len(filled.Candles) != 4 {
		t.Fatalf("expected filled sequence, got %+v, %v", filled, err)
	}
	for _, index := range []int{0, 2, 3} {
		candle := filled.Candles[index]
		want := "12"
		if index == 0 {
			want = "10"
		}
		if candle.Open != want || candle.High != want || candle.Low != want || candle.Close != want ||
			candle.Volume != "0" || candle.FilledMinutes != 1 || !candle.OpenTime.Equal(at(index)) {
			t.Fatalf("filled candle %d: %+v", index, candle)
		}
	}

	// Include a complete 5m bucket made exclusively of missing minutes.
	to = at(5)
	query.Interval, query.Limit, query.AggregateFromMinutes = "5m", 2, true
	aggregated, err := provider.GetCandles(t.Context(), query)
	if err != nil || aggregated.Health != CandleHealthOK || len(aggregated.Candles) != 2 {
		t.Fatalf("expected aggregated sequence, got %+v, %v", aggregated, err)
	}
	first, second := aggregated.Candles[0], aggregated.Candles[1]
	if !first.IsClosed || first.Open != "10" || first.Close != "13" || first.FilledMinutes != 3 || first.Volume != "2" {
		t.Fatalf("mixed bucket: %+v", first)
	}
	if !second.IsClosed || second.Open != "13" || second.Close != "13" || second.FilledMinutes != 5 || second.Volume != "0" {
		t.Fatalf("synthetic bucket: %+v", second)
	}

	to = at(11)
	query.Interval, query.Limit, query.AggregateFromMinutes = "1m", 12, false
	if _, err := provider.GetCandles(t.Context(), query); err == nil || !strings.Contains(err.Error(), "no confirmed closed candle after") {
		t.Fatalf("expected missing tail to stay unfilled, got %v", err)
	}
}
