package postgres

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func validateDataSyncResultCursor(result data.DataSyncResult, target dataSyncTaskTarget) error {
	if result.LastOpenTime == nil {
		return nil
	}
	var expected *time.Time
	chain := "continuous candle chain"
	if result.SparseHistory {
		expected = data.SparseHistoryCursor(result.Candles, nullableSyncCursor(target.lastSyncedOpen))
		chain = "saved candle batch"
	} else {
		duration, err := data.IntervalDuration(target.interval)
		if err != nil {
			return fmt.Errorf("validate data sync result cursor: %w", err)
		}
		expected = continuousResultCursor(data.ClosedCandles(result.Candles), target.lastSyncedOpen, duration)
	}
	cursor := result.LastOpenTime.UTC()
	if expected == nil || !expected.Equal(cursor) {
		return fmt.Errorf("validate data sync result cursor: last open time %s does not match %s", cursor.Format(time.RFC3339), chain)
	}
	return nil
}

func nullableSyncCursor(cursor sql.NullTime) *time.Time {
	if !cursor.Valid {
		return nil
	}
	return &cursor.Time
}
