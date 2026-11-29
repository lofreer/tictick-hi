package data

import (
	"fmt"
	"strconv"
	"time"
)

func IntervalDuration(interval string) (time.Duration, error) {
	if len(interval) < 2 {
		return 0, fmt.Errorf("invalid interval %q", interval)
	}

	unit := interval[len(interval)-1]
	value, err := strconv.Atoi(interval[:len(interval)-1])
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid interval %q", interval)
	}

	switch unit {
	case 'm':
		return time.Duration(value) * time.Minute, nil
	case 'h':
		return time.Duration(value) * time.Hour, nil
	case 'd':
		return time.Duration(value) * 24 * time.Hour, nil
	default:
		return 0, fmt.Errorf("unsupported interval %q", interval)
	}
}

// candleInterval keeps calendar chart intervals separate from fixed-duration sync intervals.
type candleInterval struct {
	name  string
	fixed time.Duration
}

func parseCandleInterval(name string) (candleInterval, error) {
	if name == "1w" || name == "1M" {
		return candleInterval{name: name}, nil
	}
	duration, err := IntervalDuration(name)
	return candleInterval{name: name, fixed: duration}, err
}

func (interval candleInterval) align(value time.Time) time.Time {
	utc := value.UTC()
	switch interval.name {
	case "1w":
		midnight := utc.Truncate(24 * time.Hour)
		return midnight.AddDate(0, 0, -((int(midnight.Weekday()) + 6) % 7))
	case "1M":
		return time.Date(utc.Year(), utc.Month(), 1, 0, 0, 0, 0, time.UTC)
	default:
		return alignTime(utc, interval.fixed)
	}
}

func (interval candleInterval) shift(open time.Time, count int) time.Time {
	switch interval.name {
	case "1w":
		return open.AddDate(0, 0, count*7)
	case "1M":
		return open.AddDate(0, count, 0)
	default:
		return open.Add(time.Duration(count) * interval.fixed)
	}
}

func (interval candleInterval) firstOpen(value time.Time) time.Time {
	aligned := interval.align(value)
	if aligned.Before(value) {
		return interval.shift(aligned, 1)
	}
	return aligned
}

func (interval candleInterval) maxDuration() time.Duration {
	switch interval.name {
	case "1w":
		return 7 * 24 * time.Hour
	case "1M":
		return 31 * 24 * time.Hour
	default:
		return interval.fixed
	}
}

func (interval candleInterval) gap(from, to time.Time) CandleGap {
	if interval.name == "1M" {
		months := (to.Year()-from.Year())*12 + int(to.Month()-from.Month())
		return CandleGap{From: from, To: to, MissingCandles: months}
	}
	return newCandleGap(from, to, interval.maxDuration())
}

// CandleWindowAt returns the UTC bounds of the candle containing the given time.
func CandleWindowAt(name string, at time.Time) (time.Time, time.Time, error) {
	period, err := parseCandleInterval(name)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	open := period.align(at)
	return open, period.shift(open, 1), nil
}
