package binance

import (
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/decimal"
)

// Binance can end a historical bucket early when trading is interrupted.
func (row binanceKline) normalizeHistoricalCandle(candle data.Candle, now time.Time) (data.Candle, bool) {
	if len(row) < 9 || candle.CloseTime.Before(candle.OpenTime) {
		return candle, true
	}
	open, end, err := data.CandleWindowAt(candle.Interval, candle.OpenTime)
	if err != nil || !open.Equal(candle.OpenTime) || end.After(now) || !candle.CloseTime.Before(end) {
		return candle, true
	}
	trades, err := decodeInt64(row[8])
	if err != nil {
		return candle, true
	}
	if trades > 0 && candle.CloseTime.After(candle.OpenTime) {
		candle.CloseTime = end
		candle.IsClosed = true
		return candle, true
	}
	if trades == 0 && candle.Open == candle.High && candle.Open == candle.Low && candle.Open == candle.Close {
		volume, err := decimal.Parse(candle.Volume)
		zero := decimal.Zero()
		if err == nil && !volume.GreaterThan(zero) && !zero.GreaterThan(volume) {
			return candle, false
		}
	}
	return candle, true
}
