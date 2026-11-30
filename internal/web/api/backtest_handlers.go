package api

import (
	"net/http"

	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/strategy"
)

func (server *Server) handleBacktests(w http.ResponseWriter, r *http.Request) {
	parts := pathParts(r.URL.Path)
	if len(parts) == 2 {
		server.handleBacktestCollection(w, r)
		return
	}
	if len(parts) == 3 {
		switch r.Method {
		case http.MethodGet:
			server.getBacktest(w, r, parts[2])
		case http.MethodDelete:
			if err := server.repository.DeleteBacktestTask(r.Context(), parts[2]); err != nil {
				writeStoreError(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			writeMethodNotAllowed(w, http.MethodGet, http.MethodDelete)
		}
		return
	}
	if len(parts) == 4 && parts[3] == "start" {
		if r.Method != http.MethodPost {
			writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		task, err := server.repository.StartBacktestTask(r.Context(), parts[2])
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, task)
		return
	}
	if len(parts) == 4 && (parts[3] == "orders" || parts[3] == "intents") {
		if r.Method != http.MethodGet {
			writeMethodNotAllowed(w, http.MethodGet)
			return
		}
		if parts[3] == "orders" {
			server.listBacktestOrders(w, r, parts[2])
			return
		}
		server.listBacktestIntents(w, r, parts[2])
		return
	}
	writeError(w, http.StatusNotFound, "backtest route not found")
}

func (server *Server) handleBacktestCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		tasks, err := server.repository.ListBacktestTasks(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, tasks)
	case http.MethodPost:
		var request data.CreateBacktestTask
		if err := readJSON(r, &request); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		normalizeCreateBacktest(&request)
		definition, err := server.strategyRepository.GetStrategy(r.Context(), request.StrategyID)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		if err := validateCreateBacktest(request, definition); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if !server.requireActiveMarketInstrument(w, r, request.Exchange, request.Symbol) {
			return
		}
		normalizedParams, err := strategy.NormalizeParams(definition, request.StrategyParams)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		request.StrategyParams = normalizedParams
		request.RequestID = RequestIDFromContext(r.Context())
		request.TraceParent = TraceParentFromContext(r.Context())
		task, err := server.repository.CreateBacktestTask(r.Context(), request)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, task)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (server *Server) getBacktest(w http.ResponseWriter, r *http.Request, id string) {
	task, err := server.repository.GetBacktestTask(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (server *Server) listBacktestOrders(w http.ResponseWriter, r *http.Request, id string) {
	if _, err := server.repository.GetBacktestTask(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	orders, err := server.repository.ListBacktestOrders(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, orders)
}

func (server *Server) listBacktestIntents(w http.ResponseWriter, r *http.Request, id string) {
	if _, err := server.repository.GetBacktestTask(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	intents, err := server.repository.ListBacktestIntents(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, intents)
}
