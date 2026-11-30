package api

import (
	"fmt"
	"net/http"
	"strconv"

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
	query, err := backtestFactQuery(r, true)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	orders, err := server.repository.ListBacktestOrders(r.Context(), id, query)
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
	query, err := backtestFactQuery(r, false)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	intents, err := server.repository.ListBacktestIntents(r.Context(), id, query)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, intents)
}

func backtestFactQuery(r *http.Request, chartRangeAllowed bool) (data.BacktestFactQuery, error) {
	var query data.BacktestFactQuery
	params := r.URL.Query()
	if value := params.Get("limit"); value != "" {
		limit, err := strconv.Atoi(value)
		if err != nil || limit < 1 || limit > 5000 {
			return query, fmt.Errorf("limit must be between 1 and 5000")
		}
		query.Limit = limit
	}
	if value := params.Get("offset"); value != "" {
		offset, err := strconv.Atoi(value)
		if err != nil || offset < 0 || query.Limit == 0 {
			return query, fmt.Errorf("offset must be non-negative and requires limit")
		}
		query.Offset = offset
	}
	if chartRangeAllowed {
		var err error
		query.From, err = parseOptionalTime(params.Get("from"))
		if err != nil {
			return query, err
		}
		query.To, err = parseOptionalTime(params.Get("to"))
		if err != nil {
			return query, err
		}
		if query.From != nil && query.To != nil && !query.From.Before(*query.To) {
			return query, fmt.Errorf("from must be before to")
		}
	}
	return query, nil
}
