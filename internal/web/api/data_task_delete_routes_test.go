package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func TestDataSyncTaskDeleteRouteHidesTask(t *testing.T) {
	repository, server, cookie := newAuthenticatedTestServer(t)
	repository.tasks = []data.DataSyncTask{
		{
			ID:           "dst_delete",
			Exchange:     "binance",
			Symbol:       "BTCUSDT",
			Interval:     "1m",
			Status:       data.TaskStatusRunning,
			SyncEnabled:  true,
			MarketStatus: data.DataSyncMarketStatusActive,
			DataHealth:   data.DataSyncHealthSyncing,
			CreatedAt:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			UpdatedAt:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		},
	}

	deleteRecorder := serveAuthenticated(server, cookie, http.MethodDelete, "/api/data/tasks/dst_delete", "")
	if deleteRecorder.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d body = %s", deleteRecorder.Code, deleteRecorder.Body.String())
	}
	listRecorder := serveAuthenticated(server, cookie, http.MethodGet, "/api/data/tasks", "")
	if listRecorder.Code != http.StatusOK {
		t.Fatalf("list status = %d body = %s", listRecorder.Code, listRecorder.Body.String())
	}
	var tasks []data.DataSyncTask
	if err := json.NewDecoder(listRecorder.Body).Decode(&tasks); err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 0 {
		t.Fatalf("tasks after delete = %#v, want empty list", tasks)
	}
	secondDeleteRecorder := serveAuthenticated(server, cookie, http.MethodDelete, "/api/data/tasks/dst_delete", "")
	if secondDeleteRecorder.Code != http.StatusNotFound {
		t.Fatalf("second delete status = %d body = %s", secondDeleteRecorder.Code, secondDeleteRecorder.Body.String())
	}
}

func TestDataSyncTaskDeleteRouteCanPurgeSeries(t *testing.T) {
	repository, server, cookie := newAuthenticatedTestServer(t)
	repository.tasks = []data.DataSyncTask{
		{ID: "dst_main", Exchange: "binance", Symbol: "BTCUSDT", Interval: "1m"},
		{ID: "dst_sibling", Exchange: "binance", Symbol: "BTCUSDT", Interval: "1m"},
		{ID: "dst_other", Exchange: "binance", Symbol: "BTCUSDT", Interval: "5m"},
	}
	repository.candles = []data.Candle{
		{Exchange: "binance", Symbol: "BTCUSDT", Interval: "1m"},
		{Exchange: "binance", Symbol: "BTCUSDT", Interval: "5m"},
	}

	recorder := serveAuthenticated(server, cookie, http.MethodGet, "/api/data/tasks/dst_main/series", "")
	if recorder.Code != http.StatusMethodNotAllowed || len(repository.tasks) != 3 || len(repository.candles) != 2 {
		t.Fatalf("unexpected method changed data: status = %d", recorder.Code)
	}
	recorder = serveAuthenticated(server, cookie, http.MethodDelete, "/api/data/tasks/dst_main/series", "")
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("purge status = %d: %s", recorder.Code, recorder.Body.String())
	}
	if len(repository.tasks) != 1 || repository.tasks[0].ID != "dst_other" ||
		len(repository.candles) != 1 || repository.candles[0].Interval != "5m" {
		t.Fatalf("unexpected inventory after purge: tasks = %#v, candles = %#v", repository.tasks, repository.candles)
	}
}
