package api

import (
	"context"
	"testing"

	"github.com/lofreer/tictick-hi/internal/data"
)

type versionedCandleRepository struct {
	*fakeRepository
	revision string
	reads    int
}

func (repository *versionedCandleRepository) GetCandles(context.Context, data.CandleQuery) (data.CandleResult, error) {
	repository.reads++
	return data.CandleResult{Source: data.CandleSourceAggregated}, nil
}

func (repository *versionedCandleRepository) HistoricalCandleRevision(context.Context, data.CandleQuery) (string, error) {
	return repository.revision, nil
}

func TestHistoricalCandleCacheTracksRevisionAndBypassesLiveData(t *testing.T) {
	repository := &versionedCandleRepository{revision: "first"}
	server := &Server{repository: repository}
	query := data.CandleQuery{Exchange: "binance", Symbol: "BTCUSDT", Interval: "1d", Limit: 320}

	for _, tc := range []struct {
		revision string
		live     bool
		reads    int
	}{
		{"first", false, 1}, {"first", false, 1},
		{"patched", false, 2}, {"patched", false, 2},
		{"patched", true, 3}, {"patched", true, 4},
	} {
		repository.revision = tc.revision
		query.IncludeCurrent = tc.live
		if _, err := server.readCandles(t.Context(), query); err != nil {
			t.Fatal(err)
		}
		if repository.reads != tc.reads {
			t.Fatalf("reads = %d, want %d for revision %s, live=%v", repository.reads, tc.reads, tc.revision, tc.live)
		}
	}
}
