package market

import (
	"encoding/json"
	"testing"
)

func TestLBankWeexParsing(t *testing.T) {
	if got := lbankCode("LBANK:BTCUSDT"); got != "btc_usdt" {
		t.Fatal(got)
	}
	ts, err := parseLBankTickers([]byte(`{"data":[{"symbol":"btc_usdt","ticker":{"latest":"110","change":"10","turnover":5}}]}`))
	if err != nil || len(ts) != 1 || ts[0].Symbol != "LBANK:BTCUSDT" || ts[0].Open < 99.9 || ts[0].Open > 100.1 {
		t.Fatal(ts, err)
	}
	var rows [][]json.RawMessage
	if err := json.Unmarshal([]byte(`[["2000","1","2","0.5","1.5","9"],[1000,1,2,0.5,1.5,9]]`), &rows); err != nil {
		t.Fatal(err)
	}
	bars, err := rowBars(rows, 1)
	if err != nil || bars[0].T != 1000 || bars[1].C != 1.5 {
		t.Fatal(bars, err)
	}
}
