package backtest

import (
	"fmt"

	"github.com/lofreer/tictick-hi/internal/core"
	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/lofreer/tictick-hi/internal/decimal"
	"github.com/lofreer/tictick-hi/internal/strategy"
)

type portfolioState struct {
	initialBalance, cash, position, totalFees  decimal.Decimal
	feeBps, feeRate, slippageBps, slippageRate decimal.Decimal
	orderCount                                 int
}

func newPortfolio(task data.BacktestTask) (*portfolioState, error) {
	initialBalance, err := decimal.Parse(task.InitialBalance)
	if err != nil {
		return nil, fmt.Errorf("parse initial balance: %w", err)
	}
	feeBps, feeRate, err := parseBacktestBps(task.FeeBps, "feeBps")
	if err != nil {
		return nil, err
	}
	slippageBps, slippageRate, err := parseBacktestBps(task.SlippageBps, "slippageBps")
	if err != nil {
		return nil, err
	}

	return &portfolioState{
		initialBalance: initialBalance, cash: initialBalance, position: decimal.Zero(), totalFees: decimal.Zero(),
		feeBps: feeBps, feeRate: feeRate, slippageBps: slippageBps, slippageRate: slippageRate,
	}, nil
}

func (portfolio *portfolioState) fill(taskID, intentID string, intent strategy.Intent) (*data.BacktestOrder, error) {
	if intent.Type != strategy.IntentTypeOrder {
		return nil, nil
	}
	price, err := decimal.Parse(intent.Price)
	if err != nil {
		return nil, fmt.Errorf("parse intent price: %w", err)
	}
	quantity, err := decimal.Parse(intent.Quantity)
	if err != nil {
		return nil, fmt.Errorf("parse intent quantity: %w", err)
	}
	if !quantity.Positive() || !price.Positive() {
		return nil, nil
	}

	switch intent.Side {
	case "buy":
	case "sell":
		if !portfolio.position.Positive() {
			return nil, nil
		}
		if quantity.GreaterThan(portfolio.position) {
			quantity = portfolio.position
		}
	default:
		return nil, nil
	}
	fillPrice := applySlippage(price, intent.Side, portfolio.slippageRate)
	if !fillPrice.Positive() {
		return nil, nil
	}
	notional := fillPrice.Mul(quantity)
	fee := notional.Mul(portfolio.feeRate)
	if intent.Side == "buy" {
		portfolio.cash = portfolio.cash.Sub(notional.Add(fee))
		portfolio.position = portfolio.position.Add(quantity)
	} else {
		portfolio.cash = portfolio.cash.Add(notional.Sub(fee))
		portfolio.position = portfolio.position.Sub(quantity)
	}
	portfolio.totalFees = portfolio.totalFees.Add(fee)

	orderID, err := core.NewPrefixedID("bo")
	if err != nil {
		return nil, err
	}
	portfolio.orderCount++
	return &data.BacktestOrder{
		ID:         orderID,
		BacktestID: taskID,
		IntentID:   intentID,
		Side:       intent.Side,
		Price:      fillPrice.String(),
		Quantity:   quantity.String(),
		Status:     "filled",
		OccurredAt: intent.OccurredAt,
	}, nil
}

func (portfolio *portfolioState) summary(last decimal.Decimal, intentCount int) map[string]any {
	finalEquity := portfolio.cash.Add(portfolio.position.Mul(last))
	returnPct := decimal.Zero()
	if portfolio.initialBalance.Positive() {
		returnPct = finalEquity.Sub(portfolio.initialBalance).Quo(portfolio.initialBalance).Mul(decimal.NewInt(100))
	}
	return map[string]any{
		"initialBalance": portfolio.initialBalance.Format(4),
		"feeBps":         portfolio.feeBps.Format(4),
		"slippageBps":    portfolio.slippageBps.Format(4),
		"totalFees":      portfolio.totalFees.Format(4),
		"finalEquity":    finalEquity.Format(4),
		"returnPct":      returnPct.Format(4),
		"totalIntents":   intentCount,
		"totalOrders":    portfolio.orderCount,
	}
}

func parseBacktestBps(value string, field string) (decimal.Decimal, decimal.Decimal, error) {
	if value == "" {
		return decimal.Zero(), decimal.Zero(), nil
	}
	bps, err := decimal.Parse(value)
	if err != nil {
		return decimal.Decimal{}, decimal.Decimal{}, fmt.Errorf("parse %s: %w", field, err)
	}
	if bps.GreaterThan(decimal.NewInt(10000)) {
		return decimal.Decimal{}, decimal.Decimal{}, fmt.Errorf("%s must be <= 10000", field)
	}
	return bps, bps.Quo(decimal.NewInt(10000)), nil
}

func applySlippage(price decimal.Decimal, side string, slippageRate decimal.Decimal) decimal.Decimal {
	if !slippageRate.Positive() {
		return price
	}
	one := decimal.NewInt(1)
	if side == "buy" {
		return price.Mul(one.Add(slippageRate))
	}
	return price.Mul(one.Sub(slippageRate))
}

func lastClose(candles []data.Candle) decimal.Decimal {
	if len(candles) == 0 {
		return decimal.Zero()
	}
	price, err := decimal.Parse(candles[len(candles)-1].Close)
	if err != nil {
		return decimal.Zero()
	}
	return price
}
