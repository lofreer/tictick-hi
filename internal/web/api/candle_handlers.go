package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (server *Server) handleCandles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	query, err := parseCandleQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	result, err := server.repository.GetCandles(r.Context(), query)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func parseCandleQuery(r *http.Request) (data.CandleQuery, error) {
	values := r.URL.Query()
	query := data.CandleQuery{
		Exchange: values.Get("exchange"),
		Symbol:   values.Get("symbol"),
		Interval: values.Get("interval"),
		Limit:    data.DefaultCandleLimit,
	}
	if query.Exchange == "" || query.Symbol == "" || query.Interval == "" {
		return data.CandleQuery{}, errors.New("exchange, symbol and interval are required")
	}
	if err := validateExchangeSymbol(query.Exchange, query.Symbol); err != nil {
		return data.CandleQuery{}, err
	}
	if rawLimit := values.Get("limit"); rawLimit != "" {
		limit, err := strconv.Atoi(rawLimit)
		if err != nil || limit <= 0 {
			return data.CandleQuery{}, errors.New("limit must be a positive integer")
		}
		if limit > data.MaxCandleLimit {
			return data.CandleQuery{}, fmt.Errorf("limit must be less than or equal to %d", data.MaxCandleLimit)
		}
		query.Limit = limit
	}
	if raw := values.Get("includeCurrent"); raw != "" {
		includeCurrent, err := strconv.ParseBool(raw)
		if err != nil {
			return data.CandleQuery{}, errors.New("includeCurrent must be a boolean")
		}
		if includeCurrent && (values.Get("to") != "" || values.Get("cursor") != "") {
			return data.CandleQuery{}, errors.New("includeCurrent cannot be combined with to or cursor")
		}
		query.IncludeCurrent = includeCurrent
	}
	if rawCursor := values.Get("cursor"); rawCursor != "" {
		if values.Get("from") != "" || values.Get("to") != "" || values.Get("limit") != "" {
			return data.CandleQuery{}, errors.New("cursor cannot be combined with from, to or limit")
		}
		cursor, err := data.DecodeCandleCursor(rawCursor)
		if err != nil {
			return data.CandleQuery{}, err
		}
		if !cursor.MatchesQuery(query) {
			return data.CandleQuery{}, errors.New("cursor does not match exchange, symbol or interval")
		}
		from := cursor.From
		to := cursor.To
		query.From = &from
		query.To = &to
		query.Limit = cursor.Limit
		if err := data.ValidateCandleQueryRange(query); err != nil {
			return data.CandleQuery{}, err
		}
		return query, nil
	}
	from, err := parseOptionalTime(values.Get("from"))
	if err != nil {
		return data.CandleQuery{}, fmt.Errorf("from: %w", err)
	}
	to, err := parseOptionalTime(values.Get("to"))
	if err != nil {
		return data.CandleQuery{}, fmt.Errorf("to: %w", err)
	}
	query.From = from
	query.To = to
	if err := data.ValidateCandleQueryRange(query); err != nil {
		return data.CandleQuery{}, err
	}
	return query, nil
}
