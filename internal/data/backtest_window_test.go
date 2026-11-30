package data

import (
	"testing"
	"time"
)

func TestPlanBacktestCandlesSupportsMultiYearMinuteReplay(t *testing.T) {
	start := time.Date(2024, 11, 1, 6, 54, 41, 0, time.UTC)
	end := start.AddDate(2, 1, 0)
	interval := BacktestExecutionInterval("4h", "minute_replay")
	window, err := PlanBacktestCandles(interval, &start, &end)
	if err != nil {
		t.Fatal(err)
	}
	want := int(end.Sub(start)/time.Minute) - 1
	if window.Count != want || window.PageSize(5000) != 5000 {
		t.Fatalf("window size %d, page size %d, want %d and 5000", window.Count, window.PageSize(5000), want)
	}

	aligned := start.Truncate(time.Minute)
	tooFar := aligned.Add(time.Duration(MaxBacktestCandles+1) * time.Minute)
	if _, err := PlanBacktestCandles(interval, &aligned, &tooFar); err == nil {
		t.Fatal("expected the simulation limit to be enforced")
	}
}
