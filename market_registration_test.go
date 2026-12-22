package tdx_test

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/injoyai/ios/v2"
	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/protocol"
)

const (
	testCash protocol.MarketID = "testex/cash"
	testFund protocol.MarketID = "testex/fund"
)

type testMarket struct{ info protocol.MarketSpec }

var _ protocol.Market = (*testMarket)(nil)

func (m *testMarket) Info() protocol.MarketSpec { return m.info }

func (*testMarket) Match(string) bool { return true }

func (*testMarket) Resolve(c protocol.MarketCode, _ protocol.InstrumentSnapshot) (protocol.Instrument, error) {
	var ex protocol.Exchange
	switch c.Symbol {
	case "Aa12", "Cc56":
		ex = 252
	case "Bb34":
		ex = 251
	default:
		return protocol.Instrument{}, fmt.Errorf("unexpected code %q", c.Symbol)
	}
	if c.Explicit() && c.Exchange != ex {
		return protocol.Instrument{}, fmt.Errorf("code %q belongs to %d", c.Symbol, ex)
	}
	return protocol.Instrument{Exchange: ex, Code: c.Symbol}, nil
}

func (m *testMarket) Rules(protocol.Instrument) (protocol.InstrumentRules, error) {
	r := protocol.ExtendedRules(protocol.SecurityStock)
	r.KlinePeriods = 1<<protocol.TypeKlineDay2 | 1<<protocol.TypeKlineMinute2
	r.RangePeriods = 0
	r.Day.VolumeScale, r.Minute.VolumeScale = 10, 2
	r.DayAmountScale, r.MinuteAmountScale = 100, 20
	r.DayFields = protocol.Fields{Price: true, Volume: true, Amount: true}
	r.IntradayFields = r.DayFields
	if m.info.Route.Exchange == 251 {
		r.Security = protocol.SecurityFund
		r.DayAmountScale, r.MinuteAmountScale = 4, 8
	}
	return r, nil
}

func TestApplicationMarketRegistration(t *testing.T) {
	const rejected protocol.MarketID = "rejectex"
	route := func(prefix string, id protocol.MarketID, ex protocol.Exchange) *testMarket {
		return &testMarket{info: protocol.MarketSpec{
			Prefix: prefix, Name: "Test Exchange", TimeZone: "UTC", CloseTime: "15:00", Version: "1",
			Route: protocol.RouteInfo{ID: id, Exchange: ex, Protocol: protocol.ProtocolExtended, CodeSource: protocol.CodeListExtended},
		}}
	}
	cash, fund := route("testex", testCash, 252), route("testex", testFund, 251)
	if _, known := testCash.Exchange(); !known {
		first := route(rejected.String(), "rejectex/cash", 252)
		bad := route(rejected.String(), "rejectex/other", protocol.ExchangeCSI)
		if err := protocol.Register(first, bad); err == nil {
			t.Fatal("registration with a conflicting second route succeeded")
		}
		for _, id := range []protocol.MarketID{rejected, first.info.Route.ID} {
			if slices.Contains(protocol.Markets(), id) {
				t.Fatal("failed registration published a route", id)
			}
		}
		if _, ok := protocol.Exchange(252).Route(); ok {
			t.Fatal("failed registration published a wire number")
		}
		// This also exercises reuse of the first route's wire number.
		if err := protocol.Register(cash, fund); err != nil {
			t.Fatal(err)
		}
	}
	if err := protocol.Register(cash, fund); err == nil {
		t.Fatal("duplicate market object accepted")
	}
	for _, tc := range []struct {
		input string
		id    protocol.MarketID
		ex    protocol.Exchange
		code  string
	}{
		{"testex.Aa12", testCash, 252, "Aa12"},
		{"TESTEX.Aa12", testCash, 252, "Aa12"},
		{"testex/stock.Aa12", testCash, 252, "Aa12"},
		{"TestEx/FUND.Bb34", testFund, 251, "Bb34"},
		{"testex.Bb34", testFund, 251, "Bb34"},
		{"testex/fund.Bb34", testFund, 251, "Bb34"},
		{"testex/cash.Cc56", testCash, 252, "Cc56"},
	} {
		i, err := protocol.ParseInstrument(tc.input)
		if err != nil || i.Exchange != tc.ex || i.Code != tc.code {
			t.Fatal(tc.input, i, err)
		}
		if id, err := i.Market(); err != nil || id != tc.id {
			t.Fatal(tc.input, id, err)
		}
	}
	for _, input := range []string{"Aa12", "Bb34.TESTEX", "Bb34.251", "testexAa12", "testexBb34", "testex/fundBb34"} {
		if _, err := protocol.ParseInstrument(input); err == nil {
			t.Errorf("protocol accepted %q without a market separator", input)
		}
	}
	for _, input := range []string{"testex/cash.Bb34", "testex/stock.Bb34"} {
		if _, err := protocol.ParseInstrument(input); err == nil {
			t.Fatal("explicit route accepted an instrument from another route", input)
		}
	}

	source := newMarketFixture(t)
	for _, tc := range []struct {
		input string
		id    protocol.MarketID
		day   float64
		min   float64
	}{
		{"testex/cash.Aa12", testCash, 125, 25},
		{"testex.Bb34", testFund, 5, 10},
	} {
		for _, period := range []struct {
			category uint8
			at       string
			volume   int64
			amount   float64
		}{
			{protocol.TypeKlineDay, "2026-01-05", 4560, tc.day},
			{protocol.TypeKlineMinute, "2026-01-05 09:31", 912, tc.min},
		} {
			resp, err := source.GetKline(period.category, tc.input, 0, 1)
			if err != nil || resp.Count != 1 || resp.List[0].Time != period.at ||
				resp.List[0].Volume != period.volume || resp.List[0].Amount == nil || *resp.List[0].Amount != period.amount ||
				resp.List[0].Extended == nil || resp.List[0].Extended.Amount != period.amount {
				t.Fatal(tc.input, period, resp, err)
			}
			if id, err := resp.Instrument.Market(); err != nil || id != tc.id {
				t.Fatal(id, err)
			}
		}
	}
}

func newMarketFixture(t *testing.T) *tdx.ExConn {
	t.Helper()
	// Fixed 7727 payloads: one bar, OHLC 10.25/11.25/9.25/10.5, quantity 456, amount 1.25.
	day, _ := hex.DecodeString("000000000000000000000000000000000000010009253501000024410000344100001441000028410000a03fc801000000002c41")
	minute, _ := hex.DecodeString("000000000000000000000000000000000000010069b03b02000024410000344100001441000028410000a03fc801000000002c41")
	routes := map[byte]string{252: "Aa12", 251: "Bb34"}
	a, b := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer b.Close()
		for {
			var header [12]byte
			if _, err := io.ReadFull(b, header[:]); err != nil {
				return
			}
			body := make([]byte, int(binary.LittleEndian.Uint16(header[6:8]))-2)
			if _, err := io.ReadFull(b, body); err != nil {
				return
			}
			if binary.LittleEndian.Uint32(header[1:5]) == 0 {
				continue
			}
			var payload []byte
			switch typ := binary.LittleEndian.Uint16(header[10:12]); typ {
			case protocol.TypeExBars:
				symbol := strings.TrimRight(string(body[1:10]), "\x00")
				if code, ok := routes[body[0]]; !ok || code != symbol {
					t.Errorf("unexpected bar route %d/%s", body[0], symbol)
					return
				}
				switch {
				case binary.LittleEndian.Uint32(body[14:18]) != 0:
					payload = make([]byte, 20)
				case body[10] == protocol.TypeKlineDay2:
					payload = day
				case body[10] == protocol.TypeKlineMinute2:
					payload = minute
				default:
					t.Errorf("unexpected wire category %d", body[10])
					return
				}
			default:
				t.Errorf("unexpected request %x", typ)
				return
			}
			response := make([]byte, 16+len(payload))
			copy(response, []byte{0xb1, 0xcb, 0x74, 0, 0x1c})
			copy(response[5:9], header[1:5])
			copy(response[10:12], header[10:12])
			binary.LittleEndian.PutUint16(response[12:14], uint16(len(payload)))
			binary.LittleEndian.PutUint16(response[14:16], uint16(len(payload)))
			copy(response[16:], payload)
			if _, err := b.Write(response); err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() { a.Close(); b.Close(); <-done })
	ex, err := tdx.DialExWith(func(context.Context) (ios.ReadWriteCloser, string, error) {
		return a, "offline-market", nil
	}, tdx.WithRedial(false), tdx.WithLevel(tdx.LevelNone))
	if err != nil {
		t.Fatal(err)
	}
	ex.SetTimeout(time.Second)
	t.Cleanup(func() { ex.Close() })
	return ex
}

// Two application markets share one wire exchange and storage key.
type mixedKindMarket struct {
	info protocol.MarketSpec
	kind protocol.SecurityKind
	code string
}

func (m *mixedKindMarket) Info() protocol.MarketSpec { return m.info }

func (m *mixedKindMarket) Match(code string) bool { return code == m.code }

func (m *mixedKindMarket) Resolve(c protocol.MarketCode, _ protocol.InstrumentSnapshot) (protocol.Instrument, error) {
	if c.Symbol != "ABC" && c.Symbol != "IX" {
		return protocol.Instrument{}, fmt.Errorf("invalid symbol %s", c.Symbol)
	}
	return protocol.Instrument{Exchange: c.Exchange, Code: c.Symbol}, nil
}

func (m *mixedKindMarket) Rules(protocol.Instrument) (protocol.InstrumentRules, error) {
	return protocol.ExtendedRules(m.kind), nil
}

type snapshotMarket struct{ mixedKindMarket }

func (m *snapshotMarket) Resolve(c protocol.MarketCode, snapshot protocol.InstrumentSnapshot) (protocol.Instrument, error) {
	// Lowercase aliases need a lookup. The first candidate has a different resolver.
	if symbol := strings.ToUpper(c.Symbol); symbol != c.Symbol {
		return snapshot.Resolve(protocol.InstrumentLookup{
			Prefix: m.info.Prefix, Code: symbol, Exchanges: []protocol.Exchange{225, 224},
		})
	}
	return m.mixedKindMarket.Resolve(c, snapshot)
}

func TestSnapshotRetriesOriginalRoute(t *testing.T) {
	const cash, fund protocol.MarketID = "snapex/cash", "snapex/fund"
	if _, ok := cash.Exchange(); !ok {
		spec := protocol.MarketSpec{
			Prefix: "snapex",
			Route:  protocol.RouteInfo{ID: cash, Exchange: 224, Protocol: protocol.ProtocolExtended, CodeSource: protocol.CodeListExtended, Snapshot: true},
		}
		stock := &snapshotMarket{mixedKindMarket{info: spec, kind: protocol.SecurityStock, code: "ABC"}}
		index := &mixedKindMarket{info: spec, kind: protocol.SecurityIndex, code: "IX"}
		spec.Route.ID, spec.Route.Exchange = fund, 225
		if err := protocol.Register(stock, index, &mixedKindMarket{info: spec, kind: protocol.SecurityFund, code: "ABC"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := protocol.ResolveInstrument("snapex.abc", nil); err == nil {
		t.Error("resolved an alias without a snapshot")
	}
	a := protocol.ExInstrument{Market: 224, Code: "ABC"}
	b := protocol.ExInstrument{Market: 225, Code: "ABC"}
	for _, tc := range []struct {
		input string
		items []protocol.ExInstrument
		want  protocol.MarketID
	}{
		{"snapex.abc", []protocol.ExInstrument{a}, cash},
		{"snapex.abc", []protocol.ExInstrument{b}, fund},
		{"snapex.abc", nil, ""},
		{"snapex.abc", []protocol.ExInstrument{a, b}, ""},
		{"snapex/stock.abc", []protocol.ExInstrument{a}, cash},
		{"snapex/index.abc", []protocol.ExInstrument{a}, ""},
		{"snapex/cash.abc", []protocol.ExInstrument{b}, ""},
	} {
		got, err := protocol.ResolveInstrument(tc.input, func(protocol.InstrumentLookup) (protocol.InstrumentSnapshot, error) {
			return protocol.NewInstrumentSnapshot(tc.items), nil
		})
		if tc.want == "" {
			if err == nil {
				t.Errorf("%s with %v unexpectedly resolved to %v", tc.input, tc.items, got)
			}
		} else if err != nil || got.QueryCode() != tc.want.String()+".ABC" {
			t.Errorf("%s with %v: got %v, %v; want %s ABC", tc.input, tc.items, got, err, tc.want)
		}
		lookup, ok := protocol.LookupInstrument(tc.input)
		if !ok {
			t.Fatalf("missing lookup for %s", tc.input)
		}
		i, err := lookup.Probe(t.Context(), func(candidate protocol.Instrument) (bool, error) {
			return slices.ContainsFunc(tc.items, func(item protocol.ExInstrument) bool {
				return item.Market == candidate.Exchange.Uint8() && item.Code == candidate.Code
			}), nil
		})
		if (err == nil) != (tc.want != "") || (err == nil && i.QueryCode() != tc.want.String()+".ABC") {
			t.Errorf("probe %s with %v: got %v, %v; want %s", tc.input, tc.items, i, err, tc.want)
		}
	}
}

func TestApplicationSharedKindKeys(t *testing.T) {
	const id protocol.MarketID = "mixex"
	if _, ok := id.Exchange(); !ok {
		spec := protocol.MarketSpec{
			Prefix: id.String(),
			Route:  protocol.RouteInfo{ID: id, Exchange: 226, Protocol: protocol.ProtocolExtended, CodeSource: protocol.CodeListExtended},
		}
		stock := &mixedKindMarket{info: spec, kind: protocol.SecurityStock, code: "ABC"}
		index := &mixedKindMarket{info: spec, kind: protocol.SecurityIndex, code: "IX"}
		conflict := *index
		conflict.info.Route.Name = "conflicting name"
		if err := protocol.Register(stock, &conflict); err == nil {
			t.Fatal("accepted inconsistent definitions of exchange 226")
		}
		// A shared storage key must round-trip every kind on the route.
		for _, key := range []protocol.MarketID{"mixex/stock", "mixex/index"} {
			stock.info.Route.ID, index.info.Route.ID = key, key
			if err := protocol.Register(stock, index); err == nil {
				t.Fatalf("shared route accepted product key %s", key)
			}
			if _, ok := key.Product(); ok {
				t.Fatalf("failed registration published %s", key)
			}
		}
		stock.info, index.info = spec, spec
		if err := protocol.Register(stock, index); err != nil {
			t.Fatal(err)
		}
		stock.info.Route.ID = "changed"
	}
	info, ok := id.Info()
	if !ok || len(info.Routes) != 1 || info.Routes[0].ID != id || len(info.Products) != 2 {
		t.Fatalf("shared market info: %+v", info)
	}
	info.Products[0].Kind = protocol.SecurityOther
	if snapshot, _ := id.Info(); snapshot.Products[0].Kind == protocol.SecurityOther {
		t.Fatal("mutating the returned product list changed the registry")
	}
	for full, short := range map[string]string{"mixex/stock.ABC": "mixex.ABC", "mixex/index.IX": "mixex.IX"} {
		i, err := protocol.ParseInstrument(short)
		if err != nil || i.Exchange != 226 || i.CodeKey() != full {
			t.Fatal(i, err)
		}
		if got, err := protocol.ParseInstrument(full); err != nil || got != i {
			t.Fatalf("%s code round-trip: %v, %v", full, got, err)
		}
	}
	for _, input := range []string{"mixex/stock.IX", "mixex/index.ABC", "mixex/fund.IX", "mixex/other.ABC"} {
		if _, err := protocol.ParseInstrument(input); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
}
