package acceptance_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/metadata"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/pull"
	"github.com/injoyai/tdx/v2/extend/storage/sqlite"
	"github.com/injoyai/tdx/v2/protocol"
)

type snapshotSource struct{ tdx.StClient }

func (snapshotSource) GetCodeAll(ex protocol.Exchange) (*tdx.CodeResp, error) {
	if ex != 238 && ex != 239 {
		return &tdx.CodeResp{}, nil
	}
	return &tdx.CodeResp{Count: 1, List: []tdx.Code{
		{Standard: &protocol.Code{Code: "600000"}},
	}}, nil
}

type snapshotMarket protocol.MarketSpec

func (m snapshotMarket) Info() protocol.MarketSpec { return protocol.MarketSpec(m) }

func (snapshotMarket) Match(string) bool { return true }

func (snapshotMarket) Resolve(c protocol.MarketCode, _ protocol.InstrumentSnapshot) (protocol.Instrument, error) {
	if len(c.Symbol) != 6 {
		return protocol.Instrument{}, errors.New("invalid standard symbol")
	}
	return protocol.Instrument{Exchange: c.Exchange, Code: c.Symbol}, nil
}

func (snapshotMarket) Rules(protocol.Instrument) (protocol.InstrumentRules, error) {
	return protocol.StockRules(), nil
}

func TestFetchCodesKeepsStandardRoutes(t *testing.T) {
	const one, two protocol.MarketID = "stdmeta/stock", "stdmeta/other"
	const exOne, exTwo protocol.Exchange = 239, 238
	if _, known := one.Exchange(); !known {
		a := snapshotMarket{Prefix: "stdmeta", Route: protocol.RouteInfo{ID: one, Exchange: exOne, Protocol: protocol.ProtocolStandard}}
		b := snapshotMarket{Prefix: "stdmeta", Route: protocol.RouteInfo{ID: two, Exchange: exTwo, Protocol: protocol.ProtocolStandard}}
		conflict := a
		conflict.Route.ID = "stdmeta"
		if err := protocol.Register(conflict, b); err == nil {
			t.Fatal("shared prefix hides explicit route")
		}
		if err := protocol.Register(a, b); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := one.Product(); ok {
		t.Fatal("the stock route name must not claim an ambiguous product")
	}
	s, err := pull.New(&pull.Config{Pool: singlePool[tdx.StClient]{snapshotSource{}}, Retry: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	all, err := s.FetchCodes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Both routes advertise the same symbol. Full keys must preserve each wire market.
	cache, err := metadata.NewCodes(all.Rows)
	if err != nil {
		t.Fatal(err)
	}
	firstCode, secondCode := "stdmeta/stock.600000", "stdmeta/other.600000"
	first, second := cache.Get(firstCode), cache.Get(secondCode)
	if first == nil || second == nil || first.Exchange != one.String() || second.Exchange != two.String() ||
		first.FullCode() != firstCode || second.FullCode() != secondCode {
		t.Fatal(first, second)
	}

	backend, err := sqlite.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	if err := backend.ReplaceCodes(ctx, all); err != nil {
		t.Fatal(err)
	}
	empty := model.CodeSnapshot{Exchanges: []protocol.Exchange{exTwo}, FetchedAt: all.FetchedAt.Add(time.Minute)}
	if err := backend.ReplaceCodes(ctx, empty); err != nil {
		t.Fatal(err)
	}
	rest, err := backend.LoadCodes(ctx, []protocol.Exchange{exOne, exTwo})
	if err != nil || len(rest.Rows) != 1 || rest.Rows[0].FullCode() != firstCode || !rest.FetchedAt.Equal(all.FetchedAt) {
		t.Fatal(rest, err)
	}
	filtered, err := backend.LoadCodes(ctx, []protocol.Exchange{exTwo})
	if err != nil || len(filtered.Rows) != 0 || !filtered.FetchedAt.Equal(empty.FetchedAt) {
		t.Fatal(filtered, err)
	}

	all.Exchanges = []protocol.Exchange{exOne}
	if err := all.Validate(); err == nil {
		t.Fatal("snapshot accepted rows from outside its route scope")
	}
}
