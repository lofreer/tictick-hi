package data

import (
	"fmt"
	"time"
)

// MaxBacktestCandles bounds the in-memory simulation independently of the database page size.
const MaxBacktestCandles = 1_500_000

// BacktestCandleWindow describes the complete candles requested by a simulation.
type BacktestCandleWindow struct {
	FirstOpen time.Time
	LastOpen  time.Time
	Count     int
	period    candleInterval
}

func BacktestExecutionInterval(interval, triggerMode string) string {
	if triggerMode == "minute_replay" {
		return baseCandleInterval
	}
	return interval
}

func PlanBacktestCandles(interval string, from, to *time.Time) (BacktestCandleWindow, error) {
	if from == nil || to == nil {
		return BacktestCandleWindow{}, fmt.Errorf("backtest start and end times are required")
	}
	period, err := parseCandleInterval(interval)
	if err != nil {
		return BacktestCandleWindow{}, err
	}
	first := period.firstOpen(*from)
	last := period.shift(period.align(*to), -1)
	if last.Before(first) {
		return BacktestCandleWindow{}, fmt.Errorf("backtest window has no complete %s candles", interval)
	}
	count := int((last.Unix()-first.Unix())/int64(period.maxDuration()/time.Second)) + 1
	if interval == "1M" {
		count = period.gap(first, period.shift(last, 1)).MissingCandles
	}
	if count > MaxBacktestCandles {
		return BacktestCandleWindow{}, fmt.Errorf("backtest exceeds the limit of %d %s candles", MaxBacktestCandles, interval)
	}
	return BacktestCandleWindow{FirstOpen: first, LastOpen: last, Count: count, period: period}, nil
}

func (window BacktestCandleWindow) OpenAt(index int) time.Time {
	if window.period.fixed != 0 {
		return time.Unix(window.FirstOpen.Unix()+int64(index)*int64(window.period.fixed/time.Second), 0).UTC()
	}
	return window.period.shift(window.FirstOpen, index)
}

func (window BacktestCandleWindow) PageSize(limit int) int {
	limit = NormalizeCandleLimit(limit)
	if window.period.name == baseCandleInterval {
		return limit
	}
	minutesPerCandle := int(window.period.maxDuration() / time.Minute)
	return min(limit, MaxCandleLimit*maxAggregationBasePages/minutesPerCandle)
}
