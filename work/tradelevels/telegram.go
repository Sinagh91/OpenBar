package tradelevels

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	DefaultReferralURL = "https://lbank.com/ref/5JU1Z"
	DefaultGuideURL    = "https://t.me/nekoumoku_crypto/2287"
	DefaultAlertsURL   = "https://t.me/nekoumoku_crypto/1385"
)

type TelegramTemplate struct {
	ReferralURL      string
	GuideURL         string
	AlertsURL        string
	ScalperNote      string
	OtherTraderNote  string
}

func DefaultTelegramTemplate() TelegramTemplate {
	return TelegramTemplate{
		ReferralURL:     DefaultReferralURL,
		GuideURL:        DefaultGuideURL,
		AlertsURL:       DefaultAlertsURL,
		ScalperNote:     "اسکلپرها روی تارگت 1 کل پوزیشن را ببندند.",
		OtherTraderNote: "سایر معامله‌گران روی تارگت 1 نصف پوزیشن را ببندند.",
	}
}

// RenderTelegram validates p and returns a Persian Telegram caption.
// URLs are plain text so they remain clickable without requiring parse_mode.
func RenderTelegram(p Plan, t TelegramTemplate) (string, error) {
	if err := p.Validate(); err != nil {
		return "", err
	}
	if strings.TrimSpace(t.ReferralURL) == "" {
		t.ReferralURL = DefaultReferralURL
	}
	if strings.TrimSpace(t.GuideURL) == "" {
		t.GuideURL = DefaultGuideURL
	}
	if strings.TrimSpace(t.AlertsURL) == "" {
		t.AlertsURL = DefaultAlertsURL
	}
	if t.ScalperNote == "" {
		t.ScalperNote = DefaultTelegramTemplate().ScalperNote
	}
	if t.OtherTraderNote == "" {
		t.OtherTraderNote = DefaultTelegramTemplate().OtherTraderNote
	}

	var b strings.Builder
	fmt.Fprintf(&b, "🔸 %s\n\n", strings.ToUpper(strings.TrimSpace(p.Symbol)))
	fmt.Fprintf(&b, "%s %s %s\n\n", sideEmoji(p.Side), p.Side, p.OrderType)
	fmt.Fprintf(&b, "📌 ENTRY: %s", price(p.EntryLow))
	if p.EntryHigh != p.EntryLow {
		fmt.Fprintf(&b, " / %s", price(p.EntryHigh))
	}
	fmt.Fprintf(&b, "\n\n🚫 STOP LOSS: %s\n\n💵 TAKE PROFIT:\n", price(p.StopLoss))
	for i, target := range p.Targets {
		fmt.Fprintf(&b, "%s %s\n", targetEmoji(i+1), price(target))
	}
	fmt.Fprintf(&b, "\n❕ LEVERAGE: %s\n\n📣 توجه توجه:\n\nزمان رسیدن به تارگت 1 یا باز شدن پوزیشن:\n\n🔸 %s\n\n🔸 %s\n\n", price(p.Leverage)+"x", t.ScalperNote, t.OtherTraderNote)
	fmt.Fprintf(&b, "💸 برای معامله با من همین الآن کلیک کنید:\n%s\n\nراهنمای استفاده از سیگنال‌ها ❕\n%s\n\nهشدارها\n%s", t.ReferralURL, t.GuideURL, t.AlertsURL)
	return b.String(), nil
}

func sideEmoji(s Side) string {
	if s == Buy {
		return "📈"
	}
	return "📉"
}

func price(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func targetEmoji(n int) string {
	digits := []string{"0️⃣", "1️⃣", "2️⃣", "3️⃣", "4️⃣", "5️⃣", "6️⃣", "7️⃣", "8️⃣", "9️⃣"}
	if n < len(digits) {
		return digits[n]
	}
	return fmt.Sprintf("%d.", n)
}
