package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (store *Store) LatestAggregationBounds(ctx context.Context, query data.CandleQuery, limit int) (*time.Time, *time.Time, error) {
	var first, last *time.Time
	err := store.pool.QueryRow(ctx, `
		SELECT MIN(open_time), MAX(open_time)
		FROM (
			SELECT open_time FROM market_candles
			WHERE exchange = $1 AND symbol = $2 AND interval = $3
			  AND ($4::timestamptz IS NULL OR open_time <= $4)
			  AND (is_closed OR ($6 AND close_time > now()))
			ORDER BY open_time DESC LIMIT $5
		) latest`, query.Exchange, query.Symbol, query.Interval, query.To, limit, query.IncludeCurrent).Scan(&first, &last)
	if err != nil {
		return nil, nil, fmt.Errorf("read aggregation bounds: %w", err)
	}
	return first, last, nil
}

func (store *Store) VisitAggregationBasePages(ctx context.Context, query data.CandleQuery, limit int, visit func([]data.Candle) bool) error {
	rows, err := store.pool.Query(ctx, `
		SELECT exchange, symbol, interval, open_time, close_time,
		       open::text, high::text, low::text, close::text, volume::text, is_closed
		FROM market_candles
		WHERE exchange = $1 AND symbol = $2 AND interval = $3
		  AND open_time >= $4 AND ($5::timestamptz IS NULL OR open_time <= $5)
		  AND (is_closed OR ($7 AND close_time > now()))
		ORDER BY open_time ASC LIMIT $6`, query.Exchange, query.Symbol, query.Interval,
		query.From, query.To, limit, query.IncludeCurrent)
	if err != nil {
		return fmt.Errorf("stream aggregation candles: %w", err)
	}
	defer rows.Close()

	page := make([]data.Candle, 0, min(limit, data.MaxCandleLimit))
	for rows.Next() {
		candle, err := scanCandle(rows)
		if err != nil {
			return err
		}
		page = append(page, candle)
		if len(page) == cap(page) {
			if !visit(page) {
				return nil
			}
			page = page[:0]
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(page) > 0 {
		visit(page)
	}
	return nil
}

// HistoricalCandleRevision changes when closed data for either aggregation input changes.
func (store *Store) HistoricalCandleRevision(ctx context.Context, query data.CandleQuery) (string, error) {
	var lastDay *time.Time
	if query.To != nil {
		_, end, err := data.CandleWindowAt(query.Interval, *query.To)
		if err != nil {
			return "", err
		}
		day := end.Add(-time.Nanosecond).UTC()
		lastDay = &day
	}

	var revision string
	var before, after bool
	err := store.pool.QueryRow(ctx, `
		SELECT md5(COALESCE(string_agg(interval || ':' || utc_day || ':' || revision_id, ','
		           ORDER BY interval, utc_day) FILTER (WHERE in_window), '')),
		       COALESCE(bool_or(utc_day < first_day AND interval = '1m'), false),
		       COALESCE(bool_or(utc_day > last_day AND interval = '1m'), false)
		FROM (
			SELECT interval, utc_day, rollup.xmin::text AS revision_id, first_day, last_day,
			       (first_day IS NULL OR utc_day >= first_day) AND
			       (last_day IS NULL OR utc_day <= last_day) AS in_window
			FROM market_candle_daily_inventory AS rollup
			CROSS JOIN (SELECT ($4::timestamptz AT TIME ZONE 'UTC')::date AS first_day,
			                   ($5::timestamptz AT TIME ZONE 'UTC')::date AS last_day) bounds
			WHERE exchange = $1 AND symbol = $2 AND interval IN ('1m', $3)
		) inventory
	`, query.Exchange, query.Symbol, query.Interval, query.From, lastDay).Scan(&revision, &before, &after)
	return fmt.Sprintf("%s:%t:%t", revision, before, after), err
}
