package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

type chartResumeRepository struct {
	*fakeRepository
	revision string
	query    data.CandleQuery
}

func (repository *chartResumeRepository) GetCandles(_ context.Context, query data.CandleQuery) (data.CandleResult, error) {
	repository.query = query
	return data.CandleResult{Source: data.CandleSourceAggregated, Candles: []data.Candle{{OpenTime: time.Now()}}}, nil
}

func (repository *chartResumeRepository) HistoricalCandleRevision(context.Context, data.CandleQuery) (string, error) {
	return repository.revision, nil
}

func TestChartResumeUsesTailOnlyWhenHistoryMatches(t *testing.T) {
	repository := &chartResumeRepository{revision: "saved-version"}
	server := &Server{repository: repository}
	query := data.CandleQuery{Exchange: "binance", Symbol: "BTCUSDT", Interval: "1d", IncludeCurrent: true, Limit: 320}
	initial, err := server.readChartCandles(httptest.NewRequest(http.MethodGet, "/api/candles", nil), query)
	if err != nil || initial.HistoryBefore == nil || initial.HistoryRevision != repository.revision {
		t.Fatalf("initial chart did not include its history stamp: %#v, %v", initial, err)
	}
	params := url.Values{"resumeFrom": {initial.HistoryBefore.Format(time.RFC3339)}, "historyRevision": {initial.HistoryRevision}}
	request := httptest.NewRequest(http.MethodGet, "/api/candles?"+params.Encode(), nil)
	resumed, err := server.readChartCandles(request, query)
	if err != nil || !resumed.Resumed || repository.query.From == nil || repository.query.Limit != chartResumeLimit {
		t.Fatalf("expected tail query, got %#v, %v", repository.query, err)
	}
	repository.revision = "changed-by-repair"
	reloaded, err := server.readChartCandles(request, query)
	if err != nil || reloaded.Resumed || repository.query.From != nil || repository.query.Limit != 320 {
		t.Fatalf("expected full refresh after history repair, got %#v, %v", repository.query, err)
	}
}
