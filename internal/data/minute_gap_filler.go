package data

import (
	"context"
	"fmt"
	"time"
)

// minuteGapFiller creates in-memory candles only for holes bracketed by real data.
type minuteGapFiller struct {
	store NativeCandleStore
	query CandleQuery
	next  time.Time
	close string
}

func newMinuteGapFiller(store NativeCandleStore, query CandleQuery) *minuteGapFiller {
	return &minuteGapFiller{store: store, query: query, next: query.From.UTC()}
}

func (filler *minuteGapFiller) Add(ctx context.Context, candle Candle, emit func(Candle) error) error {
	if !candle.IsClosed || candle.OpenTime.Before(filler.next) {
		return fmt.Errorf("unexpected minute candle at %s", candle.OpenTime.Format(time.RFC3339))
	}
	if err := filler.fillUntil(ctx, candle.OpenTime, emit); err != nil {
		return err
	}
	filler.close, filler.next = candle.Close, candle.OpenTime.Add(time.Minute)
	return emit(candle)
}

func (filler *minuteGapFiller) Finish(ctx context.Context, emit func(Candle) error) error {
	if filler.next.After(*filler.query.To) {
		return nil
	}
	// A later actual candle distinguishes an internal gap from a sync that has
	// not reached the end of the requested window.
	probe := CandleQuery{Exchange: filler.query.Exchange, Symbol: filler.query.Symbol, Interval: baseCandleInterval, From: &filler.next, Limit: 1}
	later, err := filler.store.ListNativeCandles(ctx, probe)
	if err != nil {
		return err
	}
	if len(later) == 0 || !later[0].IsClosed || !later[0].OpenTime.After(*filler.query.To) {
		return fmt.Errorf("no confirmed closed candle after the gap starting at %s", filler.next.Format(time.RFC3339))
	}
	return filler.fillUntil(ctx, filler.query.To.Add(time.Minute), emit)
}

func (filler *minuteGapFiller) fillUntil(ctx context.Context, end time.Time, emit func(Candle) error) error {
	if !filler.next.Before(end) {
		return nil
	}
	if filler.close == "" {
		cutoff := filler.next.Add(-time.Minute)
		query := CandleQuery{Exchange: filler.query.Exchange, Symbol: filler.query.Symbol, Interval: baseCandleInterval, To: &cutoff, Limit: 1}
		previous, err := filler.store.ListLatestNativeCandles(ctx, query)
		if err != nil {
			return err
		}
		if len(previous) == 0 || !previous[0].IsClosed || previous[0].OpenTime.After(cutoff) {
			return fmt.Errorf("no previous closed candle to fill the gap starting at %s", filler.next.Format(time.RFC3339))
		}
		if err := validateCandleSeries(previous, baseCandleInterval); err != nil {
			return err
		}
		filler.close = previous[0].Close
	}
	for filler.next.Before(end) {
		if err := ctx.Err(); err != nil {
			return err
		}
		closeTime := filler.next.Add(time.Minute)
		price := filler.close
		if err := emit(Candle{
			Exchange: filler.query.Exchange, Symbol: filler.query.Symbol, Interval: baseCandleInterval,
			OpenTime: filler.next, CloseTime: closeTime, Open: price, High: price, Low: price, Close: price,
			Volume: "0", IsClosed: true, FilledMinutes: 1,
		}); err != nil {
			return err
		}
		filler.next = closeTime
	}
	return nil
}

func (provider *CandleProvider) fillNativeMinuteGaps(ctx context.Context, query CandleQuery, candles []Candle) ([]Candle, error) {
	filler := newMinuteGapFiller(provider.store, query)
	filled := make([]Candle, 0, query.Limit)
	emit := func(candle Candle) error {
		filled = append(filled, candle)
		return nil
	}
	for _, candle := range candles {
		if err := filler.Add(ctx, candle, emit); err != nil {
			return nil, err
		}
	}
	if err := filler.Finish(ctx, emit); err != nil {
		return nil, err
	}
	return filled, nil
}
