package data

import (
	"testing"
	"time"
)

func calendarDate(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func TestCalendarCandleAggregation(t *testing.T) {
	for _, tc := range []struct {
		interval   string
		start, end time.Time
	}{
		{"1w", calendarDate(2024, time.February, 26), calendarDate(2024, time.March, 4)},
		{"1M", calendarDate(2024, time.February, 1), calendarDate(2024, time.March, 1)},
	} {
		t.Run(tc.interval, func(t *testing.T) {
			period, err := parseCandleInterval(tc.interval)
			if err != nil {
				t.Fatal(err)
			}
			builder := candleAggregator{target: period, baseDuration: 24 * time.Hour}
			for open := tc.start; !open.After(tc.end); open = open.AddDate(0, 0, 1) {
				candle := Candle{
					OpenTime: open, CloseTime: open.AddDate(0, 0, 1), IsClosed: true,
					Open: "10", High: "15", Low: "9", Close: "12", Volume: "1",
				}
				if err := builder.add(candle); err != nil {
					t.Fatal(err)
				}
			}
			builder.flush()
			first, second := builder.result[0], builder.result[1]
			if !first.OpenTime.Equal(tc.start) || !first.CloseTime.Equal(tc.end) || !first.IsClosed ||
				!second.OpenTime.Equal(tc.end) || second.IsClosed {
				t.Fatalf("unexpected candles: %+v", builder.result)
			}
		})
	}
}

func TestCalendarCandlePaginationAndGapCounts(t *testing.T) {
	jan := calendarDate(2024, time.January, 1)
	feb := calendarDate(2024, time.February, 1)
	apr := calendarDate(2024, time.April, 1)
	candles := []Candle{{OpenTime: jan}, {OpenTime: apr}}
	gaps, err := DetectCandleGaps(candles, "1M")
	if err != nil || len(gaps) != 1 || gaps[0].MissingCandles != 2 || !gaps[0].From.Equal(feb) || !gaps[0].To.Equal(apr) {
		t.Fatalf("unexpected monthly gaps: %+v, %v", gaps, err)
	}

	query := CandleQuery{Exchange: "binance", Symbol: "BTCUSDT", Interval: "1M", From: &feb, To: &feb, Limit: 1}
	baseQuery, _, err := newAggregationBaseQuery(query)
	march := calendarDate(2024, time.March, 1)
	if err != nil || !baseQuery.From.Equal(feb) || !baseQuery.To.Equal(march.Add(-time.Minute)) {
		t.Fatalf("unexpected leap-month aggregation range: %+v, %v", baseQuery, err)
	}
}
