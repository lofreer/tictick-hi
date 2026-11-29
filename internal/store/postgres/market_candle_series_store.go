// Reads exact inventory from transactionally maintained daily summaries.
package postgres

import (
	"context"
	"fmt"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (store *Store) ListMarketCandleSeries(ctx context.Context) ([]data.MarketCandleSeries, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT exchange, symbol, interval,
		       MIN(first_open_time), MAX(last_close_time), SUM(candle_count)::bigint, MAX(last_updated_at)
		  FROM market_candle_daily_inventory
		 GROUP BY exchange, symbol, interval
		 ORDER BY exchange, symbol, interval`)
	if err != nil {
		return nil, fmt.Errorf("list market candle series: %w", err)
	}
	defer rows.Close()

	series := []data.MarketCandleSeries{}
	for rows.Next() {
		var row data.MarketCandleSeries
		if err := rows.Scan(&row.Exchange, &row.Symbol, &row.Interval, &row.From, &row.To, &row.Count, &row.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan market candle series: %w", err)
		}
		series = append(series, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read market candle series: %w", err)
	}
	return series, nil
}
