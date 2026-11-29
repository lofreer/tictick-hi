package api

import (
	"context"
	"sync"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

type historicalCandleRevisionReader interface {
	HistoricalCandleRevision(ctx context.Context, query data.CandleQuery) (string, error)
}

type historicalCandleCacheKey struct {
	exchange, symbol, interval, from, to, revision string
	limit                                          int
}

type historicalCandleCache struct {
	mu      sync.Mutex
	entries map[historicalCandleCacheKey]data.CandleResult
	order   []historicalCandleCacheKey
}

func (server *Server) readCandles(ctx context.Context, query data.CandleQuery) (data.CandleResult, error) {
	reader, ok := server.repository.(historicalCandleRevisionReader)
	if !ok || query.IncludeCurrent || query.Interval == "1m" {
		return server.repository.GetCandles(ctx, query)
	}

	revision, err := reader.HistoricalCandleRevision(ctx, query)
	if err != nil {
		return server.repository.GetCandles(ctx, query)
	}
	key := historicalCandleCacheKey{
		exchange: query.Exchange, symbol: query.Symbol, interval: query.Interval,
		from: candleCacheTime(query.From), to: candleCacheTime(query.To), limit: query.Limit, revision: revision,
	}
	if cached, found := server.historicalCandles.get(key); found {
		return cached, nil
	}
	result, err := server.repository.GetCandles(ctx, query)
	if err == nil && result.Source == data.CandleSourceAggregated && len(result.Issues) == 0 && len(result.Gaps) <= 1024 {
		server.historicalCandles.put(key, result)
	}
	return result, err
}

func candleCacheTime(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func (cache *historicalCandleCache) get(key historicalCandleCacheKey) (data.CandleResult, bool) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	result, found := cache.entries[key]
	return result, found
}

func (cache *historicalCandleCache) put(key historicalCandleCacheKey, result data.CandleResult) {
	const capacity = 32

	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.entries == nil {
		cache.entries = make(map[historicalCandleCacheKey]data.CandleResult, capacity)
	}
	if _, exists := cache.entries[key]; exists {
		return
	}
	if len(cache.order) == capacity {
		delete(cache.entries, cache.order[0])
		copy(cache.order, cache.order[1:])
		cache.order = cache.order[:capacity-1]
	}
	cache.order = append(cache.order, key)
	cache.entries[key] = result
}
