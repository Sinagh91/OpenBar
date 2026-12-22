// Package tradelevels models chart-drawn trade plans and renders their Telegram signal.
package tradelevels

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

type Side string

const (
	Buy  Side = "BUY"
	Sell Side = "SELL"
)

type OrderType string

const (
	Market OrderType = "MARKET"
	Limit  OrderType = "LIMIT"
	Stop   OrderType = "STOP"
)

// Plan is the validated, chart-independent representation of a trade idea.
// EntryLow and EntryHigh may be equal for a single-price entry.
type Plan struct {
	Symbol    string
	Side      Side
	OrderType OrderType
	EntryLow  float64
	EntryHigh float64
	StopLoss  float64
	Targets   []float64
	Leverage  float64
}

func (p Plan) Validate() error {
	if strings.TrimSpace(p.Symbol) == "" {
		return errors.New("symbol is required")
	}
	if p.Side != Buy && p.Side != Sell {
		return errors.New("side must be BUY or SELL")
	}
	if p.OrderType != Market && p.OrderType != Limit && p.OrderType != Stop {
		return errors.New("order type must be MARKET, LIMIT or STOP")
	}
	values := []struct {
		name string
		v    float64
	}{
		{"entry low", p.EntryLow},
		{"entry high", p.EntryHigh},
		{"stop loss", p.StopLoss},
		{"leverage", p.Leverage},
	}
	for _, item := range values {
		if !finite(item.v) || item.v <= 0 {
			return fmt.Errorf("%s must be a positive finite number", item.name)
		}
	}
	if p.EntryLow > p.EntryHigh {
		return errors.New("entry low cannot exceed entry high")
	}
	if p.Leverage < 1 {
		return errors.New("leverage must be at least 1x")
	}
	if len(p.Targets) == 0 {
		return errors.New("at least one take-profit target is required")
	}
	if p.Side == Buy && p.StopLoss >= p.EntryLow {
		return errors.New("BUY stop loss must be below the entry range")
	}
	if p.Side == Sell && p.StopLoss <= p.EntryHigh {
		return errors.New("SELL stop loss must be above the entry range")
	}
	last := 0.0
	for i, target := range p.Targets {
		if !finite(target) || target <= 0 {
			return fmt.Errorf("target %d must be a positive finite number", i+1)
		}
		if p.Side == Buy && target <= p.EntryHigh {
			return fmt.Errorf("BUY target %d must be above the entry range", i+1)
		}
		if p.Side == Sell && target >= p.EntryLow {
			return fmt.Errorf("SELL target %d must be below the entry range", i+1)
		}
		if i > 0 && ((p.Side == Buy && target <= last) || (p.Side == Sell && target >= last)) {
			return errors.New("take-profit targets must be ordered from nearest to farthest")
		}
		last = target
	}
	return nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// TargetLevels returns numbered targets at equal multiples of the entry-to-stop
// risk distance. It is useful for the chart tool's default 1R, 2R, 3R levels.
func TargetLevels(side Side, entry, stop float64, count int) ([]float64, error) {
	if !finite(entry) || !finite(stop) || entry <= 0 || stop <= 0 {
		return nil, errors.New("entry and stop must be positive finite prices")
	}
	if count < 1 || count > 100 {
		return nil, errors.New("target count must be between 1 and 100")
	}
	risk := entry - stop
	if side == Sell {
		risk = stop - entry
	} else if side != Buy {
		return nil, errors.New("side must be BUY or SELL")
	}
	if risk <= 0 {
		return nil, errors.New("stop loss is on the wrong side of entry")
	}
	out := make([]float64, count)
	for i := range out {
		if side == Buy {
			out[i] = entry + risk*float64(i+1)
		} else {
			out[i] = entry - risk*float64(i+1)
		}
		if !finite(out[i]) || out[i] <= 0 {
			return nil, errors.New("calculated target is not a positive finite price")
		}
	}
	return out, nil
}
