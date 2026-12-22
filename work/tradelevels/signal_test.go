package tradelevels

import (
	"math"
	"strings"
	"testing"
)

func validBuy() Plan {
	return Plan{Symbol: "BTC USDT", Side: Buy, OrderType: Limit, EntryLow: 100, EntryHigh: 101, StopLoss: 95, Targets: []float64{106, 111, 116}, Leverage: 12}
}

func TestPlanValidate(t *testing.T) {
	if err := validBuy().Validate(); err != nil {
		t.Fatal(err)
	}
	p := validBuy()
	p.StopLoss = 101
	if err := p.Validate(); err == nil {
		t.Fatal("expected invalid BUY stop")
	}
	p = validBuy()
	p.Targets = []float64{110, 108}
	if err := p.Validate(); err == nil {
		t.Fatal("expected unordered targets to fail")
	}
	p = validBuy()
	p.Targets[1] = math.NaN()
	if err := p.Validate(); err == nil {
		t.Fatal("expected non-finite target to fail")
	}
}

func TestTargetLevels(t *testing.T) {
	got, err := TargetLevels(Buy, 100, 95, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{105, 110, 115}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("target %d = %v, want %v", i+1, got[i], want[i])
		}
	}
	got, err = TargetLevels(Sell, 100, 105, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got[0] != 95 || got[1] != 90 {
		t.Fatalf("unexpected SELL targets: %v", got)
	}
}

func TestRenderTelegram(t *testing.T) {
	got, err := RenderTelegram(validBuy(), DefaultTelegramTemplate())
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"BTC USDT", "BUY LIMIT", "ENTRY: 100 / 101", "STOP LOSS: 95", "1️⃣ 106", "2️⃣ 111", "3️⃣ 116", "LEVERAGE: 12x", DefaultReferralURL, DefaultGuideURL, DefaultAlertsURL} {
		if !strings.Contains(got, part) {
			t.Errorf("message missing %q", part)
		}
	}
}

func TestRenderTelegramRejectsInvalidPlan(t *testing.T) {
	p := validBuy()
	p.Leverage = 0
	if _, err := RenderTelegram(p, DefaultTelegramTemplate()); err == nil {
		t.Fatal("expected validation error")
	}
}
