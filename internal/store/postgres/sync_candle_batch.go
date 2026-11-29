package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/lofreer/tictick-hi/internal/data"
)

func upsertSyncCandles(ctx context.Context, tx pgx.Tx, candles []data.Candle) error {
	target := candles[0]
	if err := lockCandleInventory(ctx, tx, target.Exchange, target.Symbol, target.Interval); err != nil {
		return err
	}

	// One statement lets the inventory trigger refresh each touched UTC day once per batch.
	if _, err := tx.Exec(ctx, `
		INSERT INTO market_candles (
			exchange, symbol, interval, open_time, close_time,
			open, high, low, close, volume, is_closed, updated_at
		)
		SELECT exchange, symbol, interval, "openTime", "closeTime",
		       open, high, low, close, volume, "isClosed", now()
		  FROM jsonb_to_recordset($1::jsonb) AS candle(
		       exchange text, symbol text, interval text, "openTime" timestamptz,
		       "closeTime" timestamptz, open numeric, high numeric, low numeric,
		       close numeric, volume numeric, "isClosed" boolean
		  )
		 ORDER BY "openTime"
		ON CONFLICT (exchange, symbol, interval, open_time)
		DO UPDATE SET
			close_time = EXCLUDED.close_time,
			open = EXCLUDED.open,
			high = EXCLUDED.high,
			low = EXCLUDED.low,
			close = EXCLUDED.close,
			volume = EXCLUDED.volume,
			is_closed = EXCLUDED.is_closed,
			updated_at = now()
		WHERE EXCLUDED.is_closed OR (NOT market_candles.is_closed AND EXCLUDED.volume >= market_candles.volume)
	`, candles); err != nil {
		return fmt.Errorf("upsert market candle batch: %w", err)
	}
	return nil
}

func lockCandleInventory(ctx context.Context, tx pgx.Tx, exchange, symbol, interval string) error {
	if _, err := tx.Exec(ctx, "SELECT lock_market_candle_inventory_series($1, $2, $3)", exchange, symbol, interval); err != nil {
		return fmt.Errorf("lock candle inventory: %w", err)
	}
	return nil
}
