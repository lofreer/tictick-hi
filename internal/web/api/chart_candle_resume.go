package api

import (
	"context"
	"net/http"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

const chartResumeLimit = 16

func (server *Server) readChartCandles(r *http.Request, query data.CandleQuery) (data.CandleResult, error) {
	reader, ok := server.repository.(historicalCandleRevisionReader)
	if !ok || !query.IncludeCurrent || query.From != nil || query.To != nil || query.Interval == "1m" {
		return server.readCandles(r.Context(), query)
	}
	ctx := r.Context()
	currentOpen, _, err := data.CandleWindowAt(query.Interval, time.Now().UTC())
	if err != nil {
		return server.readCandles(ctx, query)
	}

	params := r.URL.Query()
	resumeFrom, parseErr := time.Parse(time.RFC3339Nano, params.Get("resumeFrom"))
	token := params.Get("historyRevision")
	if parseErr == nil && token != "" && canResumeChart(query.Interval, resumeFrom, currentOpen) &&
		token == chartHistoryRevision(ctx, reader, query, resumeFrom) {
		tail := query
		tail.From = &resumeFrom
		tail.Limit = chartResumeLimit
		result, err := server.readCandles(ctx, tail)
		if err != nil {
			return data.CandleResult{}, err
		}
		if len(result.Issues) == 0 && result.Source == data.CandleSourceAggregated && len(result.Candles) > 0 {
			result.Resumed = true
			result.HistoryBefore = &resumeFrom
			result.HistoryRevision = token
			return result, nil
		}
	}

	// Read the revision first so a concurrent repair forces revalidation on the next visit.
	revision := chartHistoryRevision(ctx, reader, query, currentOpen)
	result, err := server.readCandles(ctx, query)
	if err == nil && revision != "" && result.Source == data.CandleSourceAggregated && len(result.Issues) == 0 {
		result.HistoryBefore = &currentOpen
		result.HistoryRevision = revision
	}
	return result, err
}

func canResumeChart(interval string, from, current time.Time) bool {
	open, next, err := data.CandleWindowAt(interval, from)
	return err == nil && from.Equal(open) && (current.Equal(open) || current.Equal(next))
}

func chartHistoryRevision(ctx context.Context, reader historicalCandleRevisionReader, query data.CandleQuery, before time.Time) string {
	to := before.Add(-time.Nanosecond)
	query.To = &to
	query.IncludeCurrent = false
	revision, err := reader.HistoricalCandleRevision(ctx, query)
	if err != nil {
		return ""
	}
	return revision
}
