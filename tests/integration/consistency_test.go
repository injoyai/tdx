package integration_test

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/local"
	"github.com/injoyai/tdx/v2/protocol"
)

func TestConsistencyIndexConsumers(t *testing.T) {
	day := time.Date(2026, 10, 19, 15, 0, 0, 0, protocol.Location())
	k := &protocol.Kline{Time: day, Open: 10.8, High: 10.8, Low: 10.8, Close: 10.8, Volume: 20000, Amount: 216000}
	r := &tdx.KlineResp{Instrument: protocol.Instrument{Exchange: protocol.ExchangeSH, Code: "000001"}, List: []tdx.Kline{{Standard: k, Volume: k.Volume}}}
	raw, err := r.StandardResponse()
	if err != nil {
		t.Fatal(err)
	}
	if raw.List[0] != k || raw.List[0].Volume != 20000 {
		t.Fatal("raw response contract changed")
	}
	ks, err := r.Klines()
	if err != nil {
		t.Fatal(err)
	}
	if got := ks.VWAP(); got != 10.8 {
		t.Errorf("20000 shares, amount 216000 yuan: VWAP=%v, want 10.8 yuan", got)
	}
	bs, err := local.WriteDay("sh.000001", ks)
	if err != nil {
		t.Fatal(err)
	}
	if k.Volume != 20000 || ks[0].Volume != 20000 || ks[0] == k {
		t.Fatal("conversion mutated source")
	}
	if got := binary.LittleEndian.Uint32(bs[24:28]); got != 200 {
		t.Errorf("file volume=%d lots, want 200 lots", got)
	}
}
