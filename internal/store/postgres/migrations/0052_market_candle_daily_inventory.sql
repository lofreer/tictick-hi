-- Keep the initial snapshot and trigger installation atomic with candle writes.
LOCK TABLE market_candles IN SHARE ROW EXCLUSIVE MODE;

CREATE TABLE market_candle_daily_inventory (
    exchange text NOT NULL,
    symbol text NOT NULL,
    interval text NOT NULL,
    utc_day date NOT NULL,
    first_open_time timestamptz NOT NULL,
    last_close_time timestamptz NOT NULL,
    candle_count bigint NOT NULL CHECK (candle_count > 0),
    last_updated_at timestamptz NOT NULL,
    PRIMARY KEY (exchange, symbol, interval, utc_day)
);

INSERT INTO market_candle_daily_inventory
SELECT exchange, symbol, interval, (open_time AT TIME ZONE 'UTC')::date,
       MIN(open_time), MAX(close_time), COUNT(*), MAX(updated_at)
FROM market_candles
WHERE is_closed
GROUP BY 1, 2, 3, 4;

CREATE FUNCTION lock_market_candle_inventory_series(exchange_value text, symbol_value text, interval_value text)
RETURNS void LANGUAGE sql AS $$
    SELECT pg_advisory_xact_lock(hashtextextended(
        json_build_array('market-candle-inventory', exchange_value, symbol_value, interval_value)::text, 0));
$$;

CREATE FUNCTION refresh_market_candle_daily_inventory() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    affected text;
    bucket record;
    start_at timestamptz;
BEGIN
    IF TG_OP = 'TRUNCATE' THEN
        TRUNCATE market_candle_daily_inventory;
        RETURN NULL;
    END IF;

    affected := CASE TG_OP
        WHEN 'INSERT' THEN 'SELECT exchange, symbol, interval, open_time FROM candle_new WHERE is_closed'
        WHEN 'DELETE' THEN 'SELECT exchange, symbol, interval, open_time FROM candle_old WHERE is_closed'
        ELSE 'SELECT exchange, symbol, interval, open_time FROM candle_new WHERE is_closed
              UNION ALL SELECT exchange, symbol, interval, open_time FROM candle_old WHERE is_closed'
    END;

    FOR bucket IN EXECUTE
        'SELECT DISTINCT exchange, symbol, interval, (open_time AT TIME ZONE ''UTC'')::date AS utc_day
         FROM (' || affected || ') changed ORDER BY 1, 2, 3, 4'
    LOOP
        -- Serialize refreshes of a series. The following reads see writes
        -- committed by the previous refresher as well as this transaction's writes.
        PERFORM lock_market_candle_inventory_series(bucket.exchange, bucket.symbol, bucket.interval);
        start_at := bucket.utc_day::timestamp AT TIME ZONE 'UTC';

        INSERT INTO market_candle_daily_inventory
        SELECT bucket.exchange, bucket.symbol, bucket.interval, bucket.utc_day,
               MIN(open_time), MAX(close_time), COUNT(*), MAX(updated_at)
        FROM market_candles
        WHERE exchange = bucket.exchange AND symbol = bucket.symbol AND interval = bucket.interval
          AND open_time >= start_at AND open_time < start_at + INTERVAL '24 hours' AND is_closed
        HAVING COUNT(*) > 0
        ON CONFLICT (exchange, symbol, interval, utc_day) DO UPDATE SET
            first_open_time = EXCLUDED.first_open_time,
            last_close_time = EXCLUDED.last_close_time,
            candle_count = EXCLUDED.candle_count,
            last_updated_at = EXCLUDED.last_updated_at;

        IF NOT FOUND THEN
            DELETE FROM market_candle_daily_inventory
            WHERE exchange = bucket.exchange AND symbol = bucket.symbol
              AND interval = bucket.interval AND utc_day = bucket.utc_day;
        END IF;
    END LOOP;
    RETURN NULL;
END;
$$;

CREATE TRIGGER market_candle_inventory_insert AFTER INSERT ON market_candles
REFERENCING NEW TABLE AS candle_new FOR EACH STATEMENT
EXECUTE FUNCTION refresh_market_candle_daily_inventory();

CREATE TRIGGER market_candle_inventory_update AFTER UPDATE ON market_candles
REFERENCING OLD TABLE AS candle_old NEW TABLE AS candle_new FOR EACH STATEMENT
EXECUTE FUNCTION refresh_market_candle_daily_inventory();

CREATE TRIGGER market_candle_inventory_delete AFTER DELETE ON market_candles
REFERENCING OLD TABLE AS candle_old FOR EACH STATEMENT
EXECUTE FUNCTION refresh_market_candle_daily_inventory();

CREATE TRIGGER market_candle_inventory_truncate AFTER TRUNCATE ON market_candles
FOR EACH STATEMENT EXECUTE FUNCTION refresh_market_candle_daily_inventory();
