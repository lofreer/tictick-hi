package data

import (
	"context"
	"errors"
	"time"
)

const baseCandleInterval = "1m"

type CandleProvider struct {
	store NativeCandleStore
}

func NewCandleProvider(store NativeCandleStore) *CandleProvider {
	return &CandleProvider{store: store}
}

func (provider *CandleProvider) GetCandles(ctx context.Context, query CandleQuery) (CandleResult, error) {
	if err := ValidateCandleQueryTarget(query); err != nil {
		return CandleResult{}, err
	}
	if err := ValidateCandleQueryRange(query); err != nil {
		return CandleResult{}, err
	}

	if query.FillMissingMinutes && (query.From == nil || query.To == nil || query.IncludeCurrent) {
		return CandleResult{}, errors.New("gap filling requires a bounded closed-candle window")
	}

	var nativeCandles []Candle
	var nativeGaps []CandleGap
	if !query.AggregateFromMinutes || query.Interval == baseCandleInterval {
		var err error
		nativeCandles, err = provider.store.ListNativeCandles(ctx, query)
		if err != nil {
			return CandleResult{}, err
		}
		if err := validateCandleSeries(nativeCandles, query.Interval); err != nil {
			return invalidCandleResult(query, CandleSourceNative, query.Interval, nativeCandles, query.Interval, "invalid_native_series", err), nil
		}

		nativeGaps, err = DetectCandleGapsInRange(nativeCandles, query.Interval, query.From, query.To)
		if err != nil {
			return CandleResult{}, err
		}
		if query.FillMissingMinutes && query.Interval == baseCandleInterval && len(nativeGaps) > 0 {
			nativeCandles, err = provider.fillNativeMinuteGaps(ctx, query, nativeCandles)
			if err != nil {
				return CandleResult{}, err
			}
			nativeGaps = nil
		}
		if query.Interval == baseCandleInterval || len(nativeCandles) > 0 && len(nativeGaps) == 0 {
			return provider.withPagination(ctx, query, candleResult(query, nativeCandles, CandleSourceNative, query.Interval, nativeGaps))
		}
	}

	baseQuery, baseWindow, err := newAggregationBaseQuery(query)
	if err != nil {
		return CandleResult{}, err
	}
	aggregation, err := provider.aggregateBaseCandles(ctx, baseQuery, baseWindow, query.Interval)
	if err != nil {
		return CandleResult{}, err
	}
	if aggregation.InvalidErr != nil {
		result := invalidCandleResult(query, CandleSourceAggregated, baseCandleInterval, aggregation.InvalidCandles, baseCandleInterval, "invalid_aggregation_base_series", aggregation.InvalidErr)
		result.Coverage.RequiredBaseCandles = baseWindow.Required
		result.Coverage.BaseLimit = baseWindow.Limit
		result.Coverage.ReturnedBaseCandles = aggregation.ReturnedBaseCandles
		result.Coverage.LimitedByBaseWindow = baseWindow.Limited && aggregation.ReturnedBaseCandles >= baseWindow.Limit
		return result, nil
	}

	baseGaps := aggregation.Gaps
	aggregated := aggregation.Candles
	aggregated = filterCandlesInRange(aggregated, query.From, query.To)
	aggregated = trimAggregatedCandles(aggregated, query)

	result := candleResult(query, aggregated, CandleSourceAggregated, baseCandleInterval, baseGaps)
	result.Coverage.RequiredBaseCandles = baseWindow.Required
	result.Coverage.BaseLimit = baseWindow.Limit
	result.Coverage.ReturnedBaseCandles = aggregation.ReturnedBaseCandles
	result.Coverage.LimitedByBaseWindow = baseWindow.Limited && aggregation.ReturnedBaseCandles >= baseWindow.Limit
	if result.Coverage.LimitedByBaseWindow && len(aggregated) < result.Coverage.RequestedLimit {
		result.Health = CandleHealthInsufficient
	}
	if aggregation.ReturnedBaseCandles == 0 && len(aggregated) == 0 {
		if len(nativeCandles) > 0 {
			return provider.withPagination(ctx, query, candleResult(query, nativeCandles, CandleSourceNative, query.Interval, nativeGaps))
		}
		result.Source = CandleSourceNone
		result.BaseInterval = ""
	}
	if len(aggregated) == 0 && len(baseGaps) > 0 {
		result.Health = CandleHealthGap
	}
	return provider.withPagination(ctx, query, result)
}

func DetectCandleGaps(candles []Candle, interval string) ([]CandleGap, error) {
	return DetectCandleGapsInRange(candles, interval, nil, nil)
}

func DetectCandleGapsInRange(candles []Candle, interval string, from *time.Time, to *time.Time) ([]CandleGap, error) {
	period, err := parseCandleInterval(interval)
	if err != nil {
		return nil, err
	}
	if len(candles) == 0 {
		if from == nil || to == nil {
			return nil, nil
		}
		firstExpected := period.firstOpen(*from)
		lastExpected := period.align(*to)
		if lastExpected.Before(firstExpected) {
			return nil, nil
		}
		return []CandleGap{period.gap(firstExpected, period.shift(lastExpected, 1))}, nil
	}

	ordered := sortedCandles(candles)
	gaps := make([]CandleGap, 0)
	if from != nil {
		firstExpected := period.firstOpen(*from)
		firstOpen := ordered[0].OpenTime.UTC()
		if firstOpen.After(firstExpected) {
			gaps = append(gaps, period.gap(firstExpected, firstOpen))
		}
	}
	for index := 1; index < len(ordered); index++ {
		expected := period.shift(ordered[index-1].OpenTime.UTC(), 1)
		actual := ordered[index].OpenTime.UTC()
		if !actual.After(expected) {
			continue
		}
		gaps = append(gaps, period.gap(expected, actual))
	}
	if to != nil {
		lastOpen := ordered[len(ordered)-1].OpenTime.UTC()
		lastExpected := period.align(*to)
		nextExpected := period.shift(lastOpen, 1)
		if !lastExpected.Before(nextExpected) {
			gaps = append(gaps, period.gap(nextExpected, period.shift(lastExpected, 1)))
		}
	}
	return gaps, nil
}

func firstExpectedOpen(value time.Time, duration time.Duration) time.Time {
	aligned := alignTime(value, duration)
	if aligned.Before(value.UTC()) {
		return aligned.Add(duration)
	}
	return aligned
}

func newCandleGap(from time.Time, to time.Time, duration time.Duration) CandleGap {
	missing := int(to.Sub(from) / duration)
	if missing < 1 {
		missing = 1
	}
	return CandleGap{
		From:           from,
		To:             to,
		MissingCandles: missing,
	}
}

func candleResult(
	query CandleQuery,
	candles []Candle,
	source CandleSource,
	baseInterval string,
	gaps []CandleGap,
) CandleResult {
	result := CandleResult{
		Candles:           candles,
		Source:            source,
		RequestedInterval: query.Interval,
		BaseInterval:      baseInterval,
		Health:            candleHealth(candles, gaps),
		Gaps:              gaps,
		Coverage: CandleCoverage{
			RequestedLimit:  NormalizeCandleLimit(query.Limit),
			ReturnedCandles: len(candles),
		},
		Window: candleWindow(candles),
	}
	if len(candles) == 0 {
		result.Source = CandleSourceNone
		result.BaseInterval = ""
	}
	return result
}

func candleWindow(candles []Candle) CandleWindow {
	window := CandleWindow{Count: len(candles)}
	if len(candles) == 0 {
		return window
	}
	from := candles[0].OpenTime.UTC()
	to := candles[len(candles)-1].OpenTime.UTC()
	window.From = &from
	window.To = &to
	return window
}

func candleHealth(candles []Candle, gaps []CandleGap) CandleHealth {
	if len(gaps) > 0 {
		return CandleHealthGap
	}
	if len(candles) == 0 {
		return CandleHealthInsufficient
	}
	return CandleHealthOK
}

func invalidCandleResult(
	query CandleQuery,
	source CandleSource,
	baseInterval string,
	candles []Candle,
	validationInterval string,
	code string,
	err error,
) CandleResult {
	result := CandleResult{
		Source:            source,
		RequestedInterval: query.Interval,
		BaseInterval:      baseInterval,
		Health:            CandleHealthInvalid,
		Issues:            []CandleIssue{firstCandleIssue(candles, validationInterval, code, err)},
		Coverage: CandleCoverage{
			RequestedLimit: NormalizeCandleLimit(query.Limit),
		},
	}
	if source == CandleSourceNone {
		result.BaseInterval = ""
	}
	return result
}

func firstCandleIssue(candles []Candle, interval string, code string, err error) CandleIssue {
	issue := CandleIssue{Code: code, Message: err.Error()}
	for _, candle := range candles {
		if valueErr := validateCandleValues(candle); valueErr != nil {
			openTime := candle.OpenTime.UTC()
			issue.Message = valueErr.Error()
			issue.OpenTime = &openTime
			return issue
		}
	}
	for _, candle := range candles {
		if singleErr := validateCandleSeries([]Candle{candle}, interval); singleErr != nil {
			if timeIssue := detectCandleTimeIssue(candle, interval); timeIssue != nil {
				return *timeIssue
			}
			openTime := candle.OpenTime.UTC()
			issue.Message = singleErr.Error()
			issue.OpenTime = &openTime
			return issue
		}
	}
	var seriesErr candleSeriesIssueError
	if errors.As(err, &seriesErr) {
		openTime := seriesErr.openTime.UTC()
		issue.Message = seriesErr.Error()
		issue.OpenTime = &openTime
		return issue
	}
	return issue
}

func (provider *CandleProvider) withPagination(
	ctx context.Context,
	query CandleQuery,
	result CandleResult,
) (CandleResult, error) {
	pagination, err := provider.pagination(ctx, query, result)
	if err != nil {
		return CandleResult{}, err
	}
	result.Pagination = pagination
	return result, nil
}

func (provider *CandleProvider) pagination(
	ctx context.Context,
	query CandleQuery,
	result CandleResult,
) (CandlePagination, error) {
	if len(result.Candles) == 0 {
		return CandlePagination{}, nil
	}

	period, err := parseCandleInterval(query.Interval)
	if err != nil {
		return CandlePagination{}, err
	}
	limit := NormalizeCandleLimit(query.Limit)
	firstOpen := result.Candles[0].OpenTime.UTC()
	lastOpen := result.Candles[len(result.Candles)-1].OpenTime.UTC()

	if result.Source == CandleSourceAggregated && period.fixed == 0 {
		baseCapacity := MaxCandleLimit * maxAggregationBasePages
		limit = min(limit, max(1, baseCapacity/int(period.maxDuration()/time.Minute)))
	}
	previousTo := period.shift(firstOpen, -1)
	previousFrom := period.shift(previousTo, 1-limit)
	nextFrom := period.shift(lastOpen, 1)
	nextTo := period.shift(nextFrom, limit-1)

	probeInterval := query.Interval
	probePreviousTo := previousTo
	probeNextFrom := nextFrom
	if result.Source == CandleSourceAggregated {
		baseDuration, err := IntervalDuration(baseCandleInterval)
		if err != nil {
			return CandlePagination{}, err
		}
		probeInterval = baseCandleInterval
		probePreviousTo = firstOpen.Add(-baseDuration)
	}

	hasPrevious, err := provider.hasNativeCandle(ctx, query, probeInterval, nil, &probePreviousTo)
	if err != nil {
		return CandlePagination{}, err
	}
	hasNext, err := provider.hasNativeCandle(ctx, query, probeInterval, &probeNextFrom, nil)
	if err != nil {
		return CandlePagination{}, err
	}

	pagination := CandlePagination{
		HasPrevious: hasPrevious,
		HasNext:     hasNext,
	}
	if hasPrevious {
		pagination.PreviousFrom = &previousFrom
		pagination.PreviousTo = &previousTo
		cursor, err := EncodeCandleCursor(NewCandleCursor(query, previousFrom, previousTo, limit))
		if err != nil {
			return CandlePagination{}, err
		}
		pagination.PreviousCursor = cursor
	}
	if hasNext {
		pagination.NextFrom = &nextFrom
		pagination.NextTo = &nextTo
		cursor, err := EncodeCandleCursor(NewCandleCursor(query, nextFrom, nextTo, limit))
		if err != nil {
			return CandlePagination{}, err
		}
		pagination.NextCursor = cursor
	}
	return pagination, nil
}

func (provider *CandleProvider) hasNativeCandle(
	ctx context.Context,
	query CandleQuery,
	interval string,
	from *time.Time,
	to *time.Time,
) (bool, error) {
	probeQuery := CandleQuery{
		Exchange: query.Exchange,
		Symbol:   query.Symbol,
		Interval: interval,
		From:     from,
		To:       to,
		Limit:    1,
	}
	candles, err := provider.store.ListNativeCandles(ctx, probeQuery)
	if err != nil {
		return false, err
	}
	return len(candles) > 0, nil
}

type aggregationBaseWindow struct {
	Required int
	Limit    int
	Limited  bool
}
