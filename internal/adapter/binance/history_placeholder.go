package binance

import (
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/decimal"
)

// Early Binance history can contain a zero-duration, zero-trade marker before a gap.
func (row binanceKline) isHistoricalPlaceholder(candle data.Candle, now time.Time) bool {
	if len(row) < 9 || !candle.OpenTime.Before(now) ||
		candle.CloseTime.Before(candle.OpenTime) ||
		candle.CloseTime.After(candle.OpenTime.Add(time.Millisecond)) ||
		candle.Open != candle.High || candle.Open != candle.Low || candle.Open != candle.Close {
		return false
	}
	trades, err := decodeInt64(row[8])
	if err != nil || trades != 0 {
		return false
	}
	volume, err := decimal.Parse(candle.Volume)
	zero := decimal.Zero()
	return err == nil && !volume.GreaterThan(zero) && !zero.GreaterThan(volume)
}

// Binance may end a bar early when trading is interrupted within a bucket.
func (row binanceKline) normalizeShortClosedCandle(candle data.Candle, now time.Time) data.Candle {
	if len(row) < 9 || !candle.CloseTime.After(candle.OpenTime) {
		return candle
	}
	open, end, err := data.CandleWindowAt(candle.Interval, candle.OpenTime)
	if err != nil || !open.Equal(candle.OpenTime) || end.After(now) || !candle.CloseTime.Before(end) {
		return candle
	}
	trades, err := decodeInt64(row[8])
	if err == nil && trades > 0 {
		candle.CloseTime = end
		candle.IsClosed = true
	}
	return candle
}
