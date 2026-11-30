package strategy

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

type Intent struct {
	ID         string
	Type       string
	Side       string
	Price      string
	Quantity   string
	Message    string
	Payload    map[string]any
	OccurredAt time.Time
}

// CandleEvaluator carries the strategy state between completed candles.
type CandleEvaluator struct {
	id, signalMode, quantity string
	count                    int
	step                     func(data.Candle) (string, error)
}

func NewCandleEvaluator(definition Definition, params map[string]any) (*CandleEvaluator, error) {
	params, err := NormalizeParams(definition, params)
	if err != nil {
		return nil, err
	}
	evaluator := &CandleEvaluator{
		id: definition.ID, signalMode: textParam(params, "signalMode", IntentTypeOrder),
		quantity: decimalParam(params, "orderSize", "0.01"),
	}
	switch definition.ID {
	case "ema-cross":
		evaluator.step, err = newEMAState(params)
	case "breakout-range":
		evaluator.step, err = newBreakoutState(params)
	default:
		return nil, data.ErrNotFound
	}
	return evaluator, err
}

func (evaluator *CandleEvaluator) Next(candle data.Candle) (Intent, bool, error) {
	side, err := evaluator.step(candle)
	if err != nil || side == "" {
		return Intent{}, false, err
	}
	intent := signalIntent(evaluator.id, evaluator.count, evaluator.signalMode, side, candle, evaluator.quantity)
	evaluator.count++
	return intent, true, nil
}

func GenerateIntents(ctx context.Context, definition Definition, candles []data.Candle, params map[string]any) ([]Intent, error) {
	evaluator, err := NewCandleEvaluator(definition, params)
	if err != nil {
		return nil, err
	}
	var intents []Intent
	for _, candle := range candles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		intent, ok, err := evaluator.Next(candle)
		if err != nil {
			return nil, err
		}
		if ok {
			intents = append(intents, intent)
		}
	}
	return intents, nil
}

func newEMAState(params map[string]any) (func(data.Candle) (string, error), error) {
	fastPeriod := intParamValue(params, "fastPeriod", 12)
	slowPeriod := intParamValue(params, "slowPeriod", 26)
	if fastPeriod <= 0 || slowPeriod <= fastPeriod {
		return nil, errors.New("invalid ema periods")
	}
	fastAlpha := 2 / (float64(fastPeriod) + 1)
	slowAlpha := 2 / (float64(slowPeriod) + 1)
	var fast, slow float64
	initialized := false
	return func(candle data.Candle) (string, error) {
		price, err := strconv.ParseFloat(candle.Close, 64)
		if err != nil {
			return "", fmt.Errorf("parse close price: %w", err)
		}
		if !initialized {
			fast, slow, initialized = price, price, true
			return "", nil
		}
		previousFast, previousSlow := fast, slow
		fast = ema(price, fast, fastAlpha)
		slow = ema(price, slow, slowAlpha)
		switch {
		case previousFast <= previousSlow && fast > slow:
			return "buy", nil
		case previousFast >= previousSlow && fast < slow:
			return "sell", nil
		}
		return "", nil
	}, nil
}

func newBreakoutState(params map[string]any) (func(data.Candle) (string, error), error) {
	lookback := intParamValue(params, "lookback", 20)
	if lookback <= 0 {
		return nil, errors.New("invalid lookback")
	}
	buffer := numberParamValue(params, "breakoutBufferPct", 0.2) / 100
	side := textParam(params, "side", "both")
	highs := newExtremaQueue(lookback, true)
	lows := newExtremaQueue(lookback, false)
	index := 0
	lastSide := ""
	return func(candle data.Candle) (string, error) {
		high, err := strconv.ParseFloat(candle.High, 64)
		if err != nil {
			return "", fmt.Errorf("parse high price: %w", err)
		}
		low, err := strconv.ParseFloat(candle.Low, 64)
		if err != nil {
			return "", fmt.Errorf("parse low price: %w", err)
		}
		var signal string
		if index >= lookback {
			closePrice, err := strconv.ParseFloat(candle.Close, 64)
			if err != nil {
				return "", fmt.Errorf("parse close price: %w", err)
			}
			switch {
			case closePrice > highs.front().price*(1+buffer) && side != "short" && lastSide != "buy":
				signal = "buy"
			case closePrice < lows.front().price*(1-buffer) && side != "long" && lastSide != "sell":
				signal = "sell"
			}
		}
		highs.push(index, high)
		lows.push(index, low)
		index++
		if signal != "" {
			lastSide = signal
		}
		return signal, nil
	}, nil
}

func signalIntent(prefix string, index int, intentType string, side string, candle data.Candle, quantity string) Intent {
	if intentType != IntentTypeNotification {
		intentType = IntentTypeOrder
	}
	message := fmt.Sprintf("%s %s signal for %s at %s", prefix, side, candle.Symbol, candle.Close)
	return Intent{
		ID:       fmt.Sprintf("%s_%s_%d", prefix, intentType, index+1),
		Type:     intentType,
		Side:     side,
		Price:    candle.Close,
		Quantity: quantity,
		Message:  message,
		Payload: map[string]any{
			"strategy":   prefix,
			"intentType": intentType,
			"side":       side,
			"price":      candle.Close,
			"quantity":   quantity,
			"exchange":   candle.Exchange,
			"symbol":     candle.Symbol,
			"interval":   candle.Interval,
			"occurredAt": candle.OpenTime,
			"message":    message,
		},
		OccurredAt: candle.OpenTime,
	}
}

func ema(price float64, previous float64, alpha float64) float64 {
	return price*alpha + previous*(1-alpha)
}

func intParamValue(params map[string]any, key string, fallback int) int {
	return int(numberParamValue(params, key, float64(fallback)))
}

func numberParamValue(params map[string]any, key string, fallback float64) float64 {
	value, ok := params[key]
	if !ok {
		return fallback
	}
	switch typed := value.(type) {
	case float64:
		return typed
	case float32:
		return float64(typed)
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case string:
		parsed, err := strconv.ParseFloat(typed, 64)
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func decimalParam(params map[string]any, key string, fallback string) string {
	value, ok := params[key]
	if !ok {
		return fallback
	}
	switch typed := value.(type) {
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 32)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case string:
		return typed
	default:
		return fallback
	}
}

func textParam(params map[string]any, key string, fallback string) string {
	value, ok := params[key]
	if !ok {
		return fallback
	}
	text, ok := value.(string)
	if !ok || text == "" {
		return fallback
	}
	return text
}
