package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/lofreer/tictick-hi/internal/data"
)

type operationConfig struct {
	auth                bool
	csrf                bool
	parameters          []apiParameter
	requestBody         *apiRequestBody
	errors              []int
	responseContentType string
}

type operationOption func(*operationConfig)

func apiContractPaths() map[string]apiPathItem {
	paths := map[string]apiPathItem{}
	addHealthContractPaths(paths)
	addAuthContractPaths(paths)
	addDataContractPaths(paths)
	addMarketContractPaths(paths)
	addOverviewContractPaths(paths)
	addStrategyContractPaths(paths)
	addBacktestContractPaths(paths)
	addTradingContractPaths(paths)
	addSystemContractPaths(paths)
	return paths
}

func addHealthContractPaths(paths map[string]apiPathItem) {
	addOperation(paths, "/readyz", http.MethodGet, operation(
		"system", "readyz", "Read API readiness", http.StatusOK, schemaRef("StatusResponse"),
		withPublic(),
	))
}

func addAuthContractPaths(paths map[string]apiPathItem) {
	addOperation(paths, "/api/auth/login", http.MethodPost, operation(
		"auth", "login", "Create an operator session", http.StatusOK, schemaRef("Operator"),
		withPublic(), withRequest(schemaRef("LoginRequest")), withErrors(http.StatusBadRequest, http.StatusUnauthorized, http.StatusTooManyRequests),
	))
	addOperation(paths, "/api/auth/me", http.MethodGet, operation(
		"auth", "currentOperator", "Read the current operator", http.StatusOK, schemaRef("Operator"),
	))
	addOperation(paths, "/api/auth/logout", http.MethodPost, operation(
		"auth", "logout", "Revoke the current operator session", http.StatusOK, schemaRef("StatusResponse"),
		withCSRF(),
	))
	addOperation(paths, "/api/auth/password", http.MethodPost, operation(
		"auth", "changeOperatorPassword", "Change the current operator password", http.StatusOK, schemaRef("ChangeOperatorPasswordResult"),
		withCSRF(), withRequest(schemaRef("ChangeOperatorPasswordRequest")), withErrors(http.StatusBadRequest, http.StatusUnauthorized),
	))
	addOperation(paths, "/api/auth/sessions", http.MethodGet, operation(
		"auth", "listOperatorSessions", "List current operator sessions", http.StatusOK, arraySchema(schemaRef("OperatorSession")),
	))
	addOperation(paths, "/api/auth/sessions/{id}", http.MethodDelete, operation(
		"auth", "revokeOperatorSession", "Revoke another operator session", http.StatusOK, schemaRef("StatusResponse"),
		withCSRF(), withParameters(pathParam("id", "Operator session id")), withErrors(http.StatusNotFound),
	))
}

func addDataContractPaths(paths map[string]apiPathItem) {
	addOperation(paths, "/api/data/tasks", http.MethodGet, operation(
		"data", "listDataSyncTasks", "List data sync tasks", http.StatusOK, arraySchema(schemaRef("DataSyncTask")),
		withParameters(queryParam("view", false, "Use state to omit candle quality scans", map[string]any{"type": "string", "enum": []string{"state"}})),
		withErrors(http.StatusBadRequest),
	))
	addOperation(paths, "/api/data/tasks", http.MethodPost, operation(
		"data", "createDataSyncTask", "Create a data sync task", http.StatusCreated, schemaRef("DataSyncTask"),
		withCSRF(), withRequest(schemaRef("CreateDataSyncTask")), withErrors(http.StatusBadRequest, http.StatusConflict),
	))
	addOperation(paths, "/api/data/tasks/{id}", http.MethodGet, operation(
		"data", "getDataSyncTask", "Get a data sync task", http.StatusOK, schemaRef("DataSyncTask"),
		withParameters(pathParam("id", "Data sync task id")), withErrors(http.StatusNotFound),
	))
	addOperation(paths, "/api/data/tasks/{id}", http.MethodDelete, operation(
		"data", "deleteDataSyncTask", "Delete a data sync task", http.StatusNoContent, nil,
		withCSRF(), withParameters(pathParam("id", "Data sync task id")), withErrors(http.StatusNotFound),
	))
	addOperation(paths, "/api/data/tasks/{id}/series", http.MethodDelete, operation(
		"data", "deleteDataSyncSeries", "Delete the task's candle series and all its sync tasks", http.StatusNoContent, nil,
		withCSRF(), withParameters(pathParam("id", "Data sync task id")), withErrors(http.StatusNotFound),
	))
	addOperation(paths, "/api/data/tasks/{id}/retry", http.MethodPost, operation(
		"data", "retryDataSyncTask", "Retry a failed data sync task", http.StatusOK, schemaRef("DataSyncTask"),
		withCSRF(), withParameters(pathParam("id", "Data sync task id")), withErrors(http.StatusBadRequest, http.StatusNotFound, http.StatusConflict),
	))
	addOperation(paths, "/api/data/tasks/{id}/gaps", http.MethodGet, operation(
		"data", "listDataSyncTaskGaps", "List detected data sync task gaps", http.StatusOK, schemaRef("DataSyncGapList"),
		withParameters(pathParam("id", "Data sync task id")), withErrors(http.StatusNotFound),
	))
	addOperation(paths, "/api/data/tasks/{id}/invalid-issues", http.MethodGet, operation(
		"data", "listDataSyncTaskInvalidIssues", "List invalid candle issues detected in a data sync task window", http.StatusOK, schemaRef("DataSyncInvalidIssueList"),
		withParameters(
			pathParam("id", "Data sync task id"),
			queryParam("limit", false, "Maximum returned invalid issues", map[string]any{"type": "integer", "minimum": 1, "maximum": data.MaxDataSyncInvalidIssueLimit}),
			queryParam("offset", false, "Invalid issue offset", map[string]any{"type": "integer", "minimum": 0}),
			queryParam("code", false, "Invalid issue code filter", map[string]any{"type": "string", "enum": data.CandleIssueCodes()}),
			queryParam("from", false, "Filter invalid issues at or after this candle time", map[string]any{"type": "string", "format": "date-time"}),
			queryParam("to", false, "Filter invalid issues at or before this candle time", map[string]any{"type": "string", "format": "date-time"}),
		),
		withErrors(http.StatusBadRequest, http.StatusNotFound),
	))
	addOperation(paths, "/api/data/tasks/{id}/repair-gaps", http.MethodPost, operation(
		"data", "repairDataSyncTaskGaps", "Create sync tasks for detected task gaps", http.StatusOK, schemaRef("DataSyncGapRepairResult"),
		withCSRF(), withParameters(pathParam("id", "Data sync task id")), withErrors(http.StatusNotFound),
	))
	addOperation(paths, "/api/data/tasks/{id}/repair-invalid-issues", http.MethodPost, operation(
		"data", "repairDataSyncTaskInvalidIssues", "Create sync tasks for detected invalid candles", http.StatusOK, schemaRef("DataSyncGapRepairResult"),
		withCSRF(), withParameters(pathParam("id", "Data sync task id")), withRequest(schemaRef("RepairDataSyncInvalidIssuesRequest")), withErrors(http.StatusBadRequest, http.StatusNotFound),
	))
	addOperation(paths, "/api/data/tasks/{id}/repair-gap", http.MethodPost, operation(
		"data", "repairDataSyncTaskGap", "Create a sync task for one chart gap", http.StatusOK, schemaRef("DataSyncGapRepairResult"),
		withCSRF(), withParameters(pathParam("id", "Data sync task id")), withRequest(schemaRef("RepairDataSyncTaskGapRequest")), withErrors(http.StatusBadRequest, http.StatusNotFound),
	))
	addOperation(paths, "/api/data/tasks/{id}/sync/{action}", http.MethodPost, operation(
		"data", "setDataSyncEnabled", "Start or stop historical data sync", http.StatusOK, schemaRef("DataSyncTask"),
		withCSRF(), withParameters(
			pathParam("id", "Data sync task id"),
			enumPathParam("action", "Sync action", "start", "stop"),
			queryParam("through", false, "For start, update the target to the latest closed candle at command time.", map[string]any{"type": "string", "enum": []string{"now"}}),
		),
		withErrors(http.StatusBadRequest, http.StatusNotFound, http.StatusConflict),
	))
	addOperation(paths, "/api/data/tasks/{id}/realtime/{action}", http.MethodPost, operation(
		"data", "setDataRealtimeEnabled", "Start or stop realtime data sync", http.StatusOK, schemaRef("DataSyncTask"),
		withCSRF(), withParameters(pathParam("id", "Data sync task id"), enumPathParam("action", "Realtime action", "start", "stop")),
		withErrors(http.StatusBadRequest, http.StatusNotFound, http.StatusConflict),
	))
	addOperation(paths, "/api/candles", http.MethodGet, operation(
		"data", "getCandles", "Read candles with source and health metadata", http.StatusOK, schemaRef("CandleResult"),
		withParameters(candleQueryParameters()...), withErrors(http.StatusBadRequest),
	))
}

func addMarketContractPaths(paths map[string]apiPathItem) {
	addOperation(paths, "/api/market/candle-series", http.MethodGet, operation(
		"market", "listMarketCandleSeries", "List persisted closed candle series", http.StatusOK, arraySchema(schemaRef("MarketCandleSeries")),
	))
	addOperation(paths, "/api/market/candle-gaps", http.MethodGet, operation(
		"market", "scanMarketCandleGaps", "Scan persisted market candle gaps", http.StatusOK, schemaRef("MarketCandleGapScan"),
		withParameters(
			queryParam("exchange", true, "Exchange id", map[string]any{"type": "string", "enum": []string{"binance", "okx"}}),
			queryParam("symbol", true, "Market symbol", map[string]any{"type": "string"}),
			queryParam("interval", true, "Candle interval", map[string]any{"type": "string", "enum": []string{"1m", "5m", "15m", "1h", "4h", "1d"}}),
			queryParam("limit", false, "Maximum returned gaps", map[string]any{"type": "integer", "minimum": 1, "maximum": data.MaxMarketCandleGapScanLimit}),
		),
		withErrors(http.StatusBadRequest),
	))
	addOperation(paths, "/api/market/candle-invalid-issues", http.MethodGet, operation(
		"market", "scanMarketCandleInvalidIssues", "Scan persisted invalid market candles", http.StatusOK, schemaRef("MarketCandleInvalidIssueScan"),
		withParameters(
			queryParam("exchange", true, "Exchange id", map[string]any{"type": "string", "enum": []string{"binance", "okx"}}),
			queryParam("symbol", true, "Market symbol", map[string]any{"type": "string"}),
			queryParam("interval", true, "Candle interval", map[string]any{"type": "string", "enum": []string{"1m", "5m", "15m", "1h", "4h", "1d"}}),
			queryParam("limit", false, "Maximum returned invalid candles", map[string]any{"type": "integer", "minimum": 1, "maximum": data.MaxMarketCandleInvalidIssueScanLimit}),
		),
		withErrors(http.StatusBadRequest),
	))
	addOperation(paths, "/api/market/candle-gaps/repair", http.MethodPost, operation(
		"market", "repairMarketCandleGap", "Create a sync task for one persisted market gap", http.StatusOK, schemaRef("DataSyncGapRepairResult"),
		withCSRF(), withRequest(schemaRef("RepairMarketCandleGapRequest")), withErrors(http.StatusBadRequest, http.StatusNotFound),
	))
	addOperation(paths, "/api/market/candle-gaps/repair-batch", http.MethodPost, operation(
		"market", "repairMarketCandleGaps", "Create sync tasks for persisted market gaps", http.StatusOK, schemaRef("DataSyncGapRepairResult"),
		withCSRF(), withRequest(schemaRef("RepairMarketCandleGapsRequest")), withErrors(http.StatusBadRequest, http.StatusNotFound),
	))
	addOperation(paths, "/api/market/candle-invalid-issues/repair", http.MethodPost, operation(
		"market", "repairMarketCandleInvalidIssues", "Create sync tasks for persisted invalid market candles", http.StatusOK, schemaRef("DataSyncGapRepairResult"),
		withCSRF(), withRequest(schemaRef("RepairMarketCandleInvalidIssuesRequest")), withErrors(http.StatusBadRequest, http.StatusNotFound),
	))
	addOperation(paths, "/api/market/candle-invalid-issues/quarantine", http.MethodPost, operation(
		"market", "quarantineMarketCandleInvalidIssues", "Archive and remove persisted invalid open-time candles", http.StatusOK, schemaRef("MarketCandleQuarantineResult"),
		withCSRF(), withRequest(schemaRef("QuarantineMarketCandleInvalidIssuesRequest")), withErrors(http.StatusBadRequest, http.StatusNotFound),
	))
	addOperation(paths, "/api/market/instruments", http.MethodGet, operation(
		"market", "listMarketInstruments", "Search market instruments", http.StatusOK, arraySchema(schemaRef("MarketInstrument")),
		withParameters(
			queryParam("exchange", true, "Exchange id", map[string]any{"type": "string", "enum": []string{"binance", "okx"}}),
			queryParam("q", false, "Search text", map[string]any{"type": "string"}),
			queryParam("status", false, "Instrument status filter", map[string]any{"type": "string", "enum": []string{"active", "inactive", "all"}}),
			queryParam("limit", false, "Maximum number of instruments", map[string]any{"type": "integer", "minimum": 1, "maximum": 50}),
		),
		withErrors(http.StatusBadRequest),
	))
	addOperation(paths, "/api/market/instruments/status", http.MethodGet, operation(
		"market", "listMarketInstrumentSyncStatuses", "List market instrument sync statuses", http.StatusOK, arraySchema(schemaRef("MarketInstrumentSyncStatus")),
	))
	addOperation(paths, "/api/market/instruments/sync", http.MethodPost, operation(
		"market", "syncMarketInstruments", "Synchronize market instruments", http.StatusOK, marketInstrumentSyncResultSchema(),
		withCSRF(), withParameters(
			queryParam("exchange", true, "Exchange id", map[string]any{"type": "string", "enum": []string{"binance", "okx"}}),
		),
		withErrors(http.StatusBadRequest),
	))
}

func marketInstrumentSyncResultSchema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"exchange", "activeCount", "inactiveCount", "pausedDataSyncTaskCount", "restoredDataSyncTaskCount", "syncedAt"},
		"properties": map[string]any{
			"exchange":                  map[string]any{"type": "string"},
			"activeCount":               map[string]any{"type": "integer"},
			"inactiveCount":             map[string]any{"type": "integer"},
			"pausedDataSyncTaskCount":   map[string]any{"type": "integer"},
			"restoredDataSyncTaskCount": map[string]any{"type": "integer"},
			"syncedAt":                  map[string]any{"type": "string", "format": "date-time"},
		},
	}
}

func addOverviewContractPaths(paths map[string]apiPathItem) {
	addOperation(paths, "/api/overview/recent-facts", http.MethodGet, operation(
		"overview", "listOverviewRecentFacts", "List recent strategy intents and orders for overview", http.StatusOK, schemaRef("OverviewRecentFacts"),
		withParameters(
			queryParam("limit", false, "Maximum facts per collection", map[string]any{"type": "integer", "minimum": 1, "maximum": data.MaxOverviewRecentFactLimit}),
			queryParam("since", false, "Only include facts at or after this time", map[string]any{"type": "string", "format": "date-time"}),
		),
		withErrors(http.StatusBadRequest),
	))
	addOperation(paths, "/api/overview/trends", http.MethodGet, operation(
		"overview", "listOverviewTrends", "List daily overview trend buckets", http.StatusOK, schemaRef("OverviewTrends"),
		withParameters(
			queryParam("days", false, "Number of UTC days to include", map[string]any{"type": "integer", "minimum": 1, "maximum": data.MaxOverviewTrendDays}),
		),
		withErrors(http.StatusBadRequest),
	))
}

func addStrategyContractPaths(paths map[string]apiPathItem) {
	addOperation(paths, "/api/strategies", http.MethodGet, operation(
		"strategies", "listStrategies", "List strategy definitions", http.StatusOK, arraySchema(schemaRef("StrategyDefinition")),
	))
	addOperation(paths, "/api/strategies/{id}", http.MethodGet, operation(
		"strategies", "getStrategy", "Read one strategy definition", http.StatusOK, schemaRef("StrategyDefinition"),
		withParameters(pathParam("id", "Strategy id")), withErrors(http.StatusNotFound),
	))
}

func addBacktestContractPaths(paths map[string]apiPathItem) {
	addOperation(paths, "/api/backtests", http.MethodGet, operation(
		"backtests", "listBacktests", "List backtest tasks", http.StatusOK, arraySchema(schemaRef("BacktestTask")),
	))
	addOperation(paths, "/api/backtests", http.MethodPost, operation(
		"backtests", "createBacktest", "Create a backtest task", http.StatusCreated, schemaRef("BacktestTask"),
		withCSRF(), withRequest(schemaRef("CreateBacktestTask")), withErrors(http.StatusBadRequest, http.StatusNotFound),
	))
	addOperation(paths, "/api/backtests/{id}", http.MethodGet, operation(
		"backtests", "getBacktest", "Read a backtest task", http.StatusOK, schemaRef("BacktestTask"),
		withParameters(pathParam("id", "Backtest task id")), withErrors(http.StatusNotFound),
	))
	addOperation(paths, "/api/backtests/{id}", http.MethodDelete, operation(
		"backtests", "deleteBacktest", "Delete a queued or finished backtest and its results", http.StatusNoContent, nil,
		withCSRF(), withParameters(pathParam("id", "Backtest task id")), withErrors(http.StatusNotFound, http.StatusConflict),
	))
	addOperation(paths, "/api/backtests/{id}/start", http.MethodPost, operation(
		"backtests", "startBacktest", "Queue a saved or failed backtest", http.StatusOK, schemaRef("BacktestTask"),
		withCSRF(), withParameters(pathParam("id", "Backtest task id")), withErrors(http.StatusNotFound, http.StatusConflict),
	))
	addOperation(paths, "/api/backtests/{id}/orders", http.MethodGet, operation(
		"backtests", "listBacktestOrders", "List backtest orders", http.StatusOK, arraySchema(schemaRef("BacktestOrder")),
		withParameters(
			pathParam("id", "Backtest task id"),
			queryParam("limit", false, "Maximum returned records", map[string]any{"type": "integer", "minimum": 1, "maximum": 5000}),
			queryParam("offset", false, "Record offset when limit is set", map[string]any{"type": "integer", "minimum": 0}),
			queryParam("from", false, "Inclusive order time", map[string]any{"type": "string", "format": "date-time"}),
			queryParam("to", false, "Exclusive order time", map[string]any{"type": "string", "format": "date-time"}),
		), withErrors(http.StatusNotFound, http.StatusBadRequest),
	))
	addOperation(paths, "/api/backtests/{id}/intents", http.MethodGet, operation(
		"backtests", "listBacktestIntents", "List backtest strategy intents", http.StatusOK, arraySchema(schemaRef("StrategyIntent")),
		withParameters(
			pathParam("id", "Backtest task id"),
			queryParam("limit", false, "Maximum returned records", map[string]any{"type": "integer", "minimum": 1, "maximum": 5000}),
			queryParam("offset", false, "Record offset when limit is set", map[string]any{"type": "integer", "minimum": 0}),
		), withErrors(http.StatusNotFound, http.StatusBadRequest),
	))
}

func addTradingContractPaths(paths map[string]apiPathItem) {
	addOperation(paths, "/api/trading/tasks", http.MethodGet, operation(
		"trading", "listTradingTasks", "List trading tasks", http.StatusOK, arraySchema(schemaRef("TradingTask")),
	))
	addOperation(paths, "/api/trading/tasks", http.MethodPost, operation(
		"trading", "createTradingTask", "Create a paper or live trading task", http.StatusCreated, schemaRef("TradingTask"),
		withCSRF(), withRequest(schemaRef("CreateTradingTask")), withErrors(http.StatusBadRequest, http.StatusNotFound),
	))
	addOperation(paths, "/api/trading/tasks/{id}", http.MethodGet, operation(
		"trading", "getTradingTask", "Read a trading task", http.StatusOK, schemaRef("TradingTask"),
		withParameters(pathParam("id", "Trading task id")), withErrors(http.StatusNotFound),
	))
	for _, action := range []string{"start", "pause", "stop"} {
		addOperation(paths, "/api/trading/tasks/{id}/"+action, http.MethodPost, operation(
			"trading", "setTradingTask"+titleWord(action), "Set trading task status to "+action, http.StatusOK, schemaRef("TradingTask"),
			withCSRF(), withParameters(pathParam("id", "Trading task id")), withErrors(http.StatusNotFound, http.StatusConflict),
		))
	}
	for _, collection := range []struct {
		name    string
		model   string
		opID    string
		summary string
	}{
		{"intents", "StrategyIntent", "listTradingIntents", "List trading strategy intents"},
		{"orders", "Order", "listTradingOrders", "List trading orders"},
		{"executions", "Execution", "listTradingExecutions", "List trading executions"},
		{"positions", "Position", "listTradingPositions", "List trading positions"},
		{"notifications", "Notification", "listTradingNotifications", "List trading notifications"},
	} {
		addOperation(paths, "/api/trading/tasks/{id}/"+collection.name, http.MethodGet, operation(
			"trading", collection.opID, collection.summary, http.StatusOK, arraySchema(schemaRef(collection.model)),
			withParameters(pathParam("id", "Trading task id")), withErrors(http.StatusNotFound),
		))
	}
}

func addOperation(paths map[string]apiPathItem, path string, method string, operation apiOperation) {
	if paths[path] == nil {
		paths[path] = apiPathItem{}
	}
	paths[path][strings.ToLower(method)] = operation
}

func operation(tag string, id string, summary string, status int, responseSchema map[string]any, options ...operationOption) apiOperation {
	config := operationConfig{auth: true, responseContentType: jsonMediaType}
	for _, option := range options {
		option(&config)
	}
	return apiOperation{
		Tags:        []string{tag},
		Summary:     summary,
		OperationID: id,
		Parameters:  config.parameters,
		RequestBody: config.requestBody,
		Responses:   operationResponses(status, responseSchema, config),
		Security:    operationSecurity(config),
	}
}

func operationResponses(status int, responseSchema map[string]any, config operationConfig) map[string]apiResponse {
	responses := map[string]apiResponse{
		strconv.Itoa(status): successResponse(status, responseSchema, config),
	}
	for _, code := range errorCodes(config) {
		responses[strconv.Itoa(code)] = errorResponse(code)
	}
	return responses
}

func successResponse(status int, schema map[string]any, config operationConfig) apiResponse {
	if status == http.StatusNoContent {
		return apiResponse{
			Description: "No content",
			Headers:     requestIDResponseHeader(),
		}
	}
	return contentResponse(http.StatusText(status), config.responseContentType, schema)
}

func jsonResponse(description string, schema map[string]any) apiResponse {
	return contentResponse(description, jsonMediaType, schema)
}

func contentResponse(description string, contentType string, schema map[string]any) apiResponse {
	return apiResponse{
		Description: description,
		Headers:     requestIDResponseHeader(),
		Content:     map[string]apiMediaType{contentType: {Schema: schema}},
	}
}

func errorResponse(status int) apiResponse {
	response := jsonResponse(errorDescription(status), schemaRef("APIErrorResponse"))
	response.XErrorCodes = apiErrorCodesForHTTPStatus(status)
	return response
}

func errorCodes(config operationConfig) []int {
	codes := []int{http.StatusMethodNotAllowed, http.StatusInternalServerError}
	if config.auth {
		codes = append(codes, http.StatusUnauthorized)
	}
	if config.csrf {
		codes = append(codes, http.StatusForbidden)
	}
	return uniqueStatusCodes(append(codes, config.errors...))
}

func uniqueStatusCodes(codes []int) []int {
	seen := map[int]bool{}
	result := make([]int, 0, len(codes))
	for _, code := range codes {
		if !seen[code] {
			result = append(result, code)
			seen[code] = true
		}
	}
	return result
}

func errorDescription(code int) string {
	if text := http.StatusText(code); text != "" {
		return text
	}
	return "Error"
}

func operationSecurity(config operationConfig) []map[string][]string {
	if !config.auth {
		return nil
	}
	requirement := map[string][]string{"sessionCookie": []string{}}
	if config.csrf {
		requirement["csrfHeader"] = []string{}
	}
	return []map[string][]string{requirement}
}

func titleWord(value string) string {
	if value == "" {
		return value
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

func withPublic() operationOption {
	return func(config *operationConfig) {
		config.auth = false
		config.csrf = false
	}
}

func withCSRF() operationOption {
	return func(config *operationConfig) {
		config.csrf = true
	}
}

func withRequest(schema map[string]any) operationOption {
	return func(config *operationConfig) {
		config.requestBody = &apiRequestBody{
			Required: true,
			Content:  map[string]apiMediaType{jsonMediaType: {Schema: schema}},
		}
	}
}

func withParameters(parameters ...apiParameter) operationOption {
	return func(config *operationConfig) {
		config.parameters = append(config.parameters, parameters...)
	}
}

func withErrors(codes ...int) operationOption {
	return func(config *operationConfig) {
		config.errors = append(config.errors, codes...)
	}
}

func withResponseContentType(contentType string) operationOption {
	return func(config *operationConfig) {
		config.responseContentType = contentType
	}
}

func pathParam(name string, description string) apiParameter {
	return apiParameter{Name: name, In: "path", Required: true, Description: description, Schema: map[string]any{"type": "string"}}
}

func enumPathParam(name string, description string, values ...string) apiParameter {
	return apiParameter{Name: name, In: "path", Required: true, Description: description, Schema: map[string]any{"type": "string", "enum": values}}
}

func queryParam(name string, required bool, description string, schema map[string]any) apiParameter {
	return apiParameter{Name: name, In: "query", Required: required, Description: description, Schema: schema}
}

func candleQueryParameters() []apiParameter {
	intervals := []string{"1m", "5m", "15m", "30m", "1h", "4h", "12h", "1d", "1w", "1M"}
	return []apiParameter{
		queryParam("exchange", true, "Exchange id", map[string]any{"type": "string"}),
		queryParam("symbol", true, "Trading symbol", map[string]any{"type": "string"}),
		queryParam("interval", true, "Requested candle interval", map[string]any{"type": "string", "enum": intervals}),
		queryParam("from", false, "Inclusive start time", map[string]any{"type": "string", "format": "date-time"}),
		queryParam("to", false, "Inclusive end time", map[string]any{"type": "string", "format": "date-time"}),
		queryParam("limit", false, "Maximum candle count", map[string]any{"type": "integer", "minimum": 1, "maximum": data.MaxCandleLimit}),
		queryParam("includeCurrent", false, "Include the forming candle in a window without an ending time", map[string]any{"type": "boolean"}),
		queryParam("resumeFrom", false, "Start of the chart tail to refresh when its historical revision still matches", map[string]any{"type": "string", "format": "date-time"}),
		queryParam("historyRevision", false, "Historical revision previously returned for resumeFrom", map[string]any{"type": "string"}),
		queryParam("cursor", false, "Opaque adjacent-window cursor returned by CandlePagination", map[string]any{"type": "string"}),
	}
}
