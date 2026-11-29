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
