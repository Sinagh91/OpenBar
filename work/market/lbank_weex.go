package market

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// LBank's spot pairs and WEEX's spot pairs and USDT perpetuals, read over
// their public REST APIs; live bars and quotes are polled.
const (
	lbankPrefix = "LBANK:"
	weexPrefix  = "WEEX:"
	lbankREST   = "https://api.lbkex.com"
	weexSpot    = "https://api-spot.weex.com"
	weexPerp    = "https://api-contract.weex.com"
)

var lbankTypes = map[string]string{"1m": "minute1", "5m": "minute5", "15m": "minute15", "30m": "minute30",
	"1h": "hour1", "2h": "hour2", "4h": "hour4", "6h": "hour6", "12h": "hour12", "1d": "day1", "1w": "week1"}

var weexLengths = []string{"1m", "5m", "15m", "30m", "1h", "2h", "4h", "6h", "12h", "1d", "1w", "1M"}

// They join the exchanges here, leaving exchange.go as upstream has it.
// LBank has perpetuals' constructor only: it serves its spot pairs.
func init() {
	Exchanges = append(Exchanges,
		Exchange{lbankPrefix, "LBank", nil, func(c *http.Client) Crypto { return LBank{HTTP: c} }},
		Exchange{weexPrefix, "WEEX", func(c *http.Client) Crypto { return Weex{HTTP: c} }, func(c *http.Client) Crypto { return Weex{HTTP: c, Perp: true} }})
}

// rowBars reads [time, open, high, low, close, volume, ...] rows, numbers or
// strings, sorted by time; scale turns their times into milliseconds.
func rowBars(rows [][]json.RawMessage, scale int64) ([]Bar, error) {
	bars := make([]Bar, 0, len(rows))
	for _, r := range rows {
		if len(r) < 6 {
			return nil, fmt.Errorf("short kline row")
		}
		var v [6]float64
		for i := range v {
			f, err := strconv.ParseFloat(strings.Trim(string(r[i]), `"`), 64)
			if err != nil {
				return nil, err
			}
			v[i] = f
		}
		bars = append(bars, Bar{T: int64(v[0]) * scale, O: v[1], H: v[2], L: v[3], C: v[4], V: v[5]})
	}
	slices.SortFunc(bars, func(a, b Bar) int { return int(min(max(a.T-b.T, -1), 1)) })
	return bars, nil
}

func getJSON(ctx context.Context, c *http.Client, u string, v any) error {
	body, err := get(ctx, c, u)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

// pollBars streams a market by asking for its last two bars again and again.
func pollBars(ctx context.Context, f Feed, symbol, interval string, fn func(Bar, bool, int64)) error {
	var wait pollDelay
	for {
		got, err := f.Klines(ctx, symbol, interval, 0, 2)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		for _, b := range got {
			fn(b, false, now)
		}
		if err := wait.wait(ctx, 3*time.Second); err != nil {
			return err
		}
	}
}

func pollTickers(ctx context.Context, f Crypto, symbols []string, fn func(Ticker)) error {
	var wait pollDelay
	for {
		got, err := f.Tickers(ctx)
		if err != nil {
			return err
		}
		for _, t := range got {
			if slices.Contains(symbols, t.Symbol) {
				fn(t)
			}
		}
		if err := wait.wait(ctx, 5*time.Second); err != nil {
			return err
		}
	}
}

// LBank reads LBank's spot pairs: "LBANK:BTCUSDT" is its "btc_usdt".
type LBank struct{ HTTP *http.Client }

func lbankCode(symbol string) string {
	c := strings.ToLower(strings.TrimPrefix(symbol, lbankPrefix))
	for _, q := range []string{"usdt", "usdc", "btc", "eth", "usd"} {
		if base, ok := strings.CutSuffix(c, q); ok && base != "" {
			return base + "_" + q
		}
	}
	return c
}

func lbankName(code string) string {
	return lbankPrefix + strings.ToUpper(strings.ReplaceAll(code, "_", ""))
}

func (l LBank) Klines(ctx context.Context, symbol, interval string, end int64, limit int) ([]Bar, error) {
	natives := make([]string, 0, len(lbankTypes))
	for k := range lbankTypes {
		natives = append(natives, k)
	}
	if g, ok, err := groupingOf(interval, natives, time.UTC); err != nil || ok {
		if err != nil {
			return nil, err
		}
		return g.klines(ctx, l, symbol, end, limit, 1<<30)
	}
	iv, err := barLengthOf(interval)
	if err != nil {
		return nil, err
	}
	if end <= 0 {
		end = time.Now().UnixMilli()
	}
	bars := []Bar{}
	for len(bars) < limit {
		n := min(2000, limit-len(bars))
		q := url.Values{"symbol": {lbankCode(symbol)}, "type": {lbankTypes[interval]}, "size": {strconv.Itoa(n)},
			"time": {strconv.FormatInt(max((end-int64(n-1)*iv.ms)/1000, 0), 10)}}
		var r struct{ Data [][]json.RawMessage }
		if err := getJSON(ctx, l.HTTP, lbankREST+"/v2/kline.do?"+q.Encode(), &r); err != nil {
			return nil, fmt.Errorf("lbank klines: %w", err)
		}
		page, err := rowBars(r.Data, 1000)
		if err != nil {
			return nil, fmt.Errorf("lbank klines: %w", err)
		}
		page = slices.DeleteFunc(page, func(b Bar) bool { return b.T > end })
		if len(page) == 0 {
			break
		}
		bars, end = append(page, bars...), page[0].T-1
	}
	return bars, nil
}

func (l LBank) Stream(ctx context.Context, symbol, interval string, fn func(Bar, bool, int64)) error {
	if _, ok := lbankTypes[interval]; !ok {
		g, _, err := groupingOf(interval, []string{"1m", "5m", "15m", "30m", "1h", "2h", "4h", "6h", "12h", "1d", "1w"}, time.UTC)
		if err != nil {
			return err
		}
		return g.stream(ctx, l, symbol, fn)
	}
	return pollBars(ctx, l, symbol, interval, fn)
}

func (l LBank) Symbols(ctx context.Context, names ...string) ([]Symbol, error) {
	var r struct {
		Data []struct {
			Symbol        string      `json:"symbol"`
			PriceAccuracy json.Number `json:"priceAccuracy"`
		}
	}
	if err := getJSON(ctx, l.HTTP, lbankREST+"/v2/accuracy.do", &r); err != nil {
		return nil, fmt.Errorf("lbank symbols: %w", err)
	}
	var out []Symbol
	for _, n := range names {
		for _, s := range r.Data {
			if s.Symbol == lbankCode(n) {
				base, quote, _ := strings.Cut(strings.ToUpper(s.Symbol), "_")
				d, _ := s.PriceAccuracy.Int64()
				out = append(out, Symbol{Name: n, Base: base, Quote: quote, Tick: math.Pow10(-int(d))})
				break
			}
		}
	}
	if len(out) != len(names) {
		return nil, fmt.Errorf("lbank symbols: %d of %d found", len(out), len(names))
	}
	return out, nil
}

func parseLBankTickers(body []byte) ([]Ticker, error) {
	var r struct {
		Data []struct {
			Symbol string
			Ticker struct{ Latest, Change, Turnover json.Number }
		}
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	out := make([]Ticker, 0, len(r.Data))
	for _, s := range r.Data {
		last, e1 := s.Ticker.Latest.Float64()
		change, e2 := s.Ticker.Change.Float64()
		vol, e3 := s.Ticker.Turnover.Float64()
		if e1 != nil || e2 != nil || e3 != nil || change <= -100 || vol <= 0 {
			continue
		}
		out = append(out, Ticker{Symbol: lbankName(s.Symbol), Open: last / (1 + change/100), Last: last, QuoteVolume: vol})
	}
	return out, nil
}

func (l LBank) Tickers(ctx context.Context) ([]Ticker, error) {
	body, err := get(ctx, l.HTTP, lbankREST+"/v2/ticker/24hr.do?symbol=all")
	if err != nil {
		return nil, fmt.Errorf("lbank tickers: %w", err)
	}
	return parseLBankTickers(body)
}

func (l LBank) Watch(ctx context.Context, symbols []string, fn func(Ticker)) error {
	return pollTickers(ctx, l, symbols, fn)
}

// Weex reads WEEX's spot pairs, or with Perp its USDT perpetuals.
type Weex struct {
	HTTP *http.Client
	Perp bool
}

func (w Weex) url(spot, perp string) string {
	if w.Perp {
		return weexPerp + "/capi/v3/market/" + perp
	}
	return weexSpot + "/api/v3/" + spot
}

func (w Weex) name(code string) string {
	if w.Perp {
		return weexPrefix + code + ".P"
	}
	return weexPrefix + code
}

func (w Weex) bars(ctx context.Context, u string) ([]Bar, error) {
	var rows [][]json.RawMessage
	if err := getJSON(ctx, w.HTTP, u, &rows); err != nil {
		return nil, fmt.Errorf("weex klines: %w", err)
	}
	return rowBars(rows, 1)
}

// Klines: the latest 1000 bars at most come in one request; further back
// the perpetuals have pages of 100, the spot pairs nothing.
func (w Weex) Klines(ctx context.Context, symbol, interval string, end int64, limit int) ([]Bar, error) {
	if g, ok, err := groupingOf(interval, weexLengths, time.UTC); err != nil || ok {
		if err != nil {
			return nil, err
		}
		return g.klines(ctx, w, symbol, end, limit, 1<<30)
	}
	iv, err := barLengthOf(interval)
	if err != nil {
		return nil, err
	}
	q := url.Values{"symbol": {Code(symbol)}, "interval": {interval}, "limit": {"1000"}}
	if end <= 0 && limit <= 2 {
		q.Set("limit", strconv.Itoa(limit))
	}
	bars, err := w.bars(ctx, w.url("market/klines", "klines")+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	if end > 0 {
		bars = slices.DeleteFunc(bars, func(b Bar) bool { return b.T > end })
	}
	at := end
	if at <= 0 {
		at = time.Now().UnixMilli()
	}
	for w.Perp && len(bars) < limit {
		if len(bars) > 0 {
			at = bars[0].T - 1
		}
		q := url.Values{"symbol": {Code(symbol)}, "interval": {interval}, "limit": {"100"},
			"startTime": {strconv.FormatInt(max(at-99*iv.ms, 0), 10)}, "endTime": {strconv.FormatInt(at, 10)}}
		page, err := w.bars(ctx, w.url("", "historyKlines")+"?"+q.Encode())
		if err != nil {
			return nil, err
		}
		page = slices.DeleteFunc(page, func(b Bar) bool { return b.T > at })
		if len(page) == 0 {
			break
		}
		bars = append(page, bars...)
	}
	return bars[max(len(bars)-limit, 0):], nil
}

func (w Weex) Stream(ctx context.Context, symbol, interval string, fn func(Bar, bool, int64)) error {
	if g, ok, err := groupingOf(interval, weexLengths, time.UTC); err != nil || ok {
		if err != nil {
			return err
		}
		return g.stream(ctx, w, symbol, fn)
	}
	return pollBars(ctx, w, symbol, interval, fn)
}

func (w Weex) Symbols(ctx context.Context, names ...string) ([]Symbol, error) {
	var r struct {
		Symbols []struct {
			Symbol, BaseAsset, QuoteAsset string
			TickSize, PricePrecision      json.Number
		}
	}
	if err := getJSON(ctx, w.HTTP, w.url("exchangeInfo", "exchangeInfo"), &r); err != nil {
		return nil, fmt.Errorf("weex symbols: %w", err)
	}
	var out []Symbol
	for _, n := range names {
		for _, s := range r.Symbols {
			if s.Symbol == Code(n) {
				tick, err := s.TickSize.Float64()
				if err != nil {
					d, _ := s.PricePrecision.Int64()
					tick = math.Pow10(-int(d))
				}
				out = append(out, Symbol{Name: n, Base: s.BaseAsset, Quote: s.QuoteAsset, Tick: tick})
				break
			}
		}
	}
	if len(out) != len(names) {
		return nil, fmt.Errorf("weex symbols: %d of %d found", len(out), len(names))
	}
	return out, nil
}

func (w Weex) Tickers(ctx context.Context) ([]Ticker, error) {
	var rows []struct{ Symbol, OpenPrice, LastPrice, QuoteVolume string }
	if err := getJSON(ctx, w.HTTP, w.url("market/ticker/24hr", "ticker/24hr"), &rows); err != nil {
		return nil, fmt.Errorf("weex tickers: %w", err)
	}
	out := make([]Ticker, 0, len(rows))
	for _, r := range rows {
		if t, err := ticker(w.name(r.Symbol), r.OpenPrice, r.LastPrice, r.QuoteVolume); err == nil && t.QuoteVolume > 0 {
			out = append(out, t)
		}
	}
	return out, nil
}

func (w Weex) Watch(ctx context.Context, symbols []string, fn func(Ticker)) error {
	return pollTickers(ctx, w, symbols, fn)
}
