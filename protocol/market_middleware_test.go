package protocol_test

import (
	"sync"
	"testing"

	"github.com/injoyai/tdx/v2/protocol"
)

func TestCodeFormatMiddleware(t *testing.T) {
	format := protocol.CompactCode
	if protocol.MarketSH.Use(&format) == nil {
		t.Fatal("代码格式不能通过指针注册")
	}
	for _, id := range []protocol.MarketID{"sh/index", "sz/fund", "hk/stock", "us", "missing"} {
		if id.Use(protocol.CompactCode) == nil || id.Use(protocol.BareStock) == nil {
			t.Fatalf("%s accepted domestic stock formats", id)
		}
	}
	const stock protocol.MarketID = "sh/stock"
	if stock.Use(protocol.CompactCode) == nil || protocol.MarketSH.Use(protocol.BareStock) == nil ||
		protocol.MarketSH.Use(protocol.CompactCode, protocol.SplitAuction) == nil {
		t.Fatal("accepted a format at the wrong scope or in a mixed batch")
	}

	// 并发重复注册默认规则后，同一股票仍应唯一匹配原市场。
	var wg sync.WaitGroup
	for _, id := range []protocol.MarketID{protocol.MarketSH, protocol.MarketSZ, protocol.MarketBJ} {
		wg.Go(func() {
			if err := id.Use(protocol.CompactCode); err != nil {
				t.Error(err)
			}
			if err := (id + "/stock").Use(protocol.BareStock); err != nil {
				t.Error(err)
			}
			for _, input := range []string{"600000", "SH600000"} {
				if i, err := protocol.ParseInstrument(input); err != nil || i.CodeKey() != "sh/stock.600000" {
					t.Errorf("%s: %v, %v", input, i, err)
				}
			}
		})
	}
	wg.Wait()
}

type assignmentStore struct {
	loads, saves int
	key          string
	codes        map[string]protocol.Exchange
}

func (s *assignmentStore) Load(key string) (map[string]protocol.Exchange, error) {
	s.loads++
	s.key = key
	return s.codes, nil
}

func (s *assignmentStore) Save(key string, codes map[string]protocol.Exchange) error {
	s.saves++
	s.key, s.codes = key, codes
	return nil
}

func TestMarketAssignmentMiddleware(t *testing.T) {
	t.Cleanup(func() {
		if err := protocol.MarketHK.Use(protocol.WithStore(nil)); err != nil {
			t.Error(err)
		}
	})
	store := &assignmentStore{codes: map[string]protocol.Exchange{"98991": protocol.ExchangeHK}}
	items := []protocol.ExInstrument{{Market: 49, Code: "98991"}}
	for _, id := range []protocol.MarketID{protocol.MarketSH, protocol.MarketUS, protocol.MarketHKIndex, "missing"} {
		if id.Use(protocol.WithStore(store)) == nil || id.Use(protocol.WithInstruments(items)) == nil {
			t.Fatalf("%s accepted assignment middleware", id)
		}
	}
	if protocol.MarketHK.Use(protocol.WithStore(store), protocol.MinuteFunc(func(*protocol.MinuteContext) error { return nil })) == nil {
		t.Fatal("mixed batch must be rejected before storage I/O")
	}
	if store.loads != 0 || store.saves != 0 {
		t.Fatal("unsupported routes accessed storage")
	}
	if err := protocol.MarketHKFund.Use(protocol.WithStore(store)); err != nil {
		t.Fatal(err)
	}
	if store.loads != 1 || store.key != "hk" {
		t.Fatal("unexpected load", store)
	}
	check := func(want protocol.Exchange) {
		t.Helper()
		got, err := protocol.ResolveInstrument("hk.98991", nil)
		if err != nil || got.Exchange != want {
			t.Fatal(got, err)
		}
	}
	delete(store.codes, "98991")
	check(protocol.ExchangeHK)
	var missing *assignmentStore
	if protocol.MarketHK.Use(nil) == nil || protocol.MarketHK.Use(protocol.FileStore("")) == nil ||
		protocol.MarketHK.Use(protocol.WithStore(missing)) == nil {
		t.Fatal("accepted invalid middleware")
	}
	check(protocol.ExchangeHK)
	if err := protocol.MarketHK.Use(protocol.WithInstruments(items)); err != nil {
		t.Fatal(err)
	}
	if store.loads != 1 || store.saves != 1 || store.key != "hk" || store.codes["98991"] != protocol.ExchangeHKFund {
		t.Fatal("stock and fund must use the same assignment store", store)
	}
	delete(store.codes, "98991")
	check(protocol.ExchangeHKFund)
}
