package data

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

func AggregateCandles(baseCandles []Candle, targetInterval string) ([]Candle, error) {
	target, err := parseCandleInterval(targetInterval)
	if err != nil {
		return nil, err
	}
	baseDuration, err := IntervalDuration("1m")
	if err != nil {
		return nil, err
	}
	if target.maxDuration() <= baseDuration || target.maxDuration()%baseDuration != 0 {
		return nil, fmt.Errorf("target interval %q cannot be aggregated from 1m", targetInterval)
	}
	if len(baseCandles) == 0 {
		return nil, nil
	}

	aggregator := candleAggregator{
		target:       target,
		baseDuration: baseDuration,
	}
	for _, candle := range sortedCandles(baseCandles) {
		if err := aggregator.add(candle); err != nil {
			return nil, err
		}
	}
	aggregator.flush()

	return aggregator.result, nil
}

func sortedCandles(candles []Candle) []Candle {
	ordered := append([]Candle(nil), candles...)
	sort.Slice(ordered, func(i int, j int) bool {
		return ordered[i].OpenTime.Before(ordered[j].OpenTime)
	})
	return ordered
}

type candleAggregator struct {
	target       candleInterval
	baseDuration time.Duration
	current      *aggregateWindow
	result       []Candle
}

type aggregateWindow struct {
	candle       Candle
	count        int
	volume       *big.Rat
	lastOpenTime time.Time
	hasGap       bool
	allClosed    bool
}

func (aggregator *candleAggregator) add(candle Candle) error {
	windowStart := aggregator.target.align(candle.OpenTime)
	if aggregator.current == nil || !aggregator.current.candle.OpenTime.Equal(windowStart) {
		aggregator.flush()
		window, err := newWindow(candle, windowStart, aggregator.target.shift(windowStart, 1), aggregator.target.name)
		if err != nil {
			return err
		}
		aggregator.current = window
		return nil
	}

	if !candle.OpenTime.Equal(aggregator.current.lastOpenTime.Add(aggregator.baseDuration)) {
		aggregator.current.hasGap = true
	}
	aggregator.current.lastOpenTime = candle.OpenTime
	aggregator.current.count++
	aggregator.current.candle.Close = candle.Close
	aggregator.current.candle.FilledMinutes += candle.FilledMinutes
	aggregator.current.allClosed = aggregator.current.allClosed && candle.IsClosed

	if compareDecimal(candle.High, aggregator.current.candle.High) > 0 {
		aggregator.current.candle.High = candle.High
	}
	if compareDecimal(candle.Low, aggregator.current.candle.Low) < 0 {
		aggregator.current.candle.Low = candle.Low
	}

	volume, err := parseDecimal(candle.Volume)
	if err != nil {
		return err
	}
	aggregator.current.volume.Add(aggregator.current.volume, volume)
	return nil
}

func (aggregator *candleAggregator) flush() {
	if aggregator.current == nil {
		return
	}
	if !aggregator.current.hasGap {
		if aggregator.current.count > 1 {
			aggregator.current.candle.Volume = formatDecimal(aggregator.current.volume)
		}
		window := aggregator.current.candle
		expectedCount := int(window.CloseTime.Sub(window.OpenTime) / aggregator.baseDuration)
		aggregator.current.candle.IsClosed = aggregator.current.count == expectedCount &&
			aggregator.current.allClosed
		aggregator.result = append(aggregator.result, aggregator.current.candle)
	}
	aggregator.current = nil
}

func newWindow(
	candle Candle,
	windowStart time.Time,
	windowEnd time.Time,
	targetInterval string,
) (*aggregateWindow, error) {
	volume, err := parseDecimal(candle.Volume)
	if err != nil {
		return nil, err
	}
	return &aggregateWindow{
		candle: Candle{
			Exchange:      candle.Exchange,
			Symbol:        candle.Symbol,
			Interval:      targetInterval,
			OpenTime:      windowStart,
			CloseTime:     windowEnd,
			Open:          candle.Open,
			High:          candle.High,
			Low:           candle.Low,
			Close:         candle.Close,
			Volume:        candle.Volume,
			IsClosed:      false,
			FilledMinutes: candle.FilledMinutes,
		},
		count:        1,
		volume:       volume,
		lastOpenTime: candle.OpenTime,
		allClosed:    candle.IsClosed,
	}, nil
}

func alignTime(value time.Time, duration time.Duration) time.Time {
	utc := value.UTC()
	return time.Unix(0, utc.UnixNano()/duration.Nanoseconds()*duration.Nanoseconds()).UTC()
}

func compareDecimal(left string, right string) int {
	// PostgreSQL returns fixed-scale positive prices. Their decimal digits can
	// be compared exactly without constructing rationals for each aggregation.
	leftPoint, rightPoint := canonicalPositiveDecimalPoint(left), canonicalPositiveDecimalPoint(right)
	if leftPoint > 0 && rightPoint > 0 && len(left)-leftPoint == len(right)-rightPoint {
		return compareFixedDecimals(left, right, leftPoint, rightPoint)
	}

	leftValue, leftErr := parseDecimal(left)
	rightValue, rightErr := parseDecimal(right)
	if leftErr != nil || rightErr != nil {
		return strings.Compare(left, right)
	}
	return leftValue.Cmp(rightValue)
}

func compareFixedDecimals(left, right string, leftPoint, rightPoint int) int {
	if leftPoint != rightPoint {
		return leftPoint - rightPoint
	}
	return strings.Compare(left, right)
}

func canonicalPositiveDecimalPoint(value string) int {
	if len(value) < 3 || (value[0] == '0' && value[1] != '.') {
		return -1
	}
	point := -1
	for index := range len(value) {
		char := value[index]
		if char == '.' && point == -1 && index > 0 && index < len(value)-1 {
			point = index
		} else if char < '0' || char > '9' {
			return -1
		}
	}
	return point
}

func parseDecimal(value string) (*big.Rat, error) {
	parsed := new(big.Rat)
	if _, ok := parsed.SetString(value); !ok {
		return nil, fmt.Errorf("invalid decimal %q", value)
	}
	return parsed, nil
}

func formatDecimal(value *big.Rat) string {
	text := value.FloatString(12)
	text = strings.TrimRight(text, "0")
	text = strings.TrimRight(text, ".")
	if text == "" {
		return "0"
	}
	return text
}
