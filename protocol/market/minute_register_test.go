package market

import (
	"sync"
	"testing"
)

func TestMarketMinuteRegistration(t *testing.T) {
	const stock ID = "sh/stock"
	for _, id := range []ID{MarketSH, stock} {
		t.Cleanup(func() {
			if err := id.ResetMinuteMiddlewares(); err != nil {
				t.Error(err)
			}
		})
	}
	check := func(code, want string) {
		t.Helper()
		i, err := ParseInstrument(code)
		if err != nil {
			t.Fatal(err)
		}
		rules, ok := i.Rules()
		if !ok {
			t.Fatal(code)
		}
		c := &MinuteContext{}
		var got string
		if err := rules.MinuteMiddlewares.Run(c, func() error { got += "s"; return nil }, func() error { got += "f"; return nil }); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s: got %q want %q", code, got, want)
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check("sh.600000", "")
	check("sh.510300", "")
	must(MarketSH.UseMinute(SplitAuction, TradeFallback))
	check("sh.600000", "sf")
	must(MarketSH.SetMinuteMiddlewares(TradeFallback))
	check("sh.600000", "f")
	check("sh.510300", "f")
	check("sh.000001", "")
	check("sh.110075", "")
	check("sz.000001", "")
	fund := Instrument{Exchange: ExchangeSH, Code: "510300"}
	before, _ := fund.Rules()
	must(stock.SetMinuteMiddlewares())
	if after, _ := fund.Rules(); before.MinuteRevision != after.MinuteRevision {
		t.Fatal("股票配置影响了基金版本")
	}
	check("sh.600000", "")
	check("sh.510300", "f")
	must(stock.UseMinute(SplitAuction))
	check("sh/stock.600000", "s")
	must(stock.ResetMinuteMiddlewares())
	check("sh.600000", "f")
	input := []MinuteMiddleware{SplitAuction}
	must(MarketSH.SetMinuteMiddlewares(input...))
	input[0] = nil
	if MarketSH.UseMinute(nil) == nil || MarketSH.SetMinuteMiddlewares(MinuteFunc(nil)) == nil ||
		MarketSH.SetMinuteMiddlewares(SplitAuction, SplitAuction) == nil || ID("missing-market").SetMinuteMiddlewares() == nil {
		t.Fatal("无效配置未被拒绝")
	}
	check("sh.600000", "s")
	must(MarketSH.UseMinute(TradeFallback))
	check("sh.600000", "sf")
	must(MarketSH.SetMinuteMiddlewares())
	check("sh.600000", "")
	must(MarketSH.ResetMinuteMiddlewares())
	check("sh.600000", "")
}

func TestMarketMinuteConcurrentAppend(t *testing.T) {
	const id ID = "sz/stock"
	t.Cleanup(func() {
		if err := id.ResetMinuteMiddlewares(); err != nil {
			t.Error(err)
		}
	})
	i, err := ParseInstrument("sz.000001")
	if err != nil {
		t.Fatal(err)
	}
	if err := id.UseMinute(SplitAuction); err != nil {
		t.Fatal(err)
	}
	fn := MinuteFunc(func(c *MinuteContext) error { c.Bars[0].Volume++; return nil })
	const n = 32
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if err := id.UseMinute(fn); err != nil {
				t.Error(err)
			}
			rules, _ := i.Rules()
			rules.MinuteMiddlewares[0] = nil
		})
	}
	wg.Wait()
	rules, _ := i.Rules()
	c := &MinuteContext{Bars: []MinuteBar{{}}}
	if err := rules.MinuteMiddlewares.Run(c, nil, nil); err != nil || c.Bars[0].Volume != n || !rules.MinuteMiddlewares.Has(SplitAuction) {
		t.Fatal(c.Bars, err)
	}
}

func enableTestMinutes(t *testing.T, steps ...MinuteMiddleware) {
	t.Helper()
	for _, id := range []ID{MarketSH, MarketSZ, MarketBJ} {
		if err := id.SetMinuteMiddlewares(steps...); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := id.ResetMinuteMiddlewares(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestDefaultMinuteMiddlewaresEmpty(t *testing.T) {
	for _, code := range []string{"sh.600000", "sh.510300", "sz.000001", "sz.159915", "bj.920001", "sh.000001", "sh.110075", "hk/stock.00700", "us.AAPL"} {
		i, err := ParseInstrument(code)
		if err != nil {
			t.Fatal(err)
		}
		rules, ok := i.Rules()
		if !ok || len(rules.MinuteMiddlewares) != 0 {
			t.Fatal(code, rules.MinuteMiddlewares)
		}
		if a, err := i.Auction(); a != nil || err != nil {
			t.Fatal(code, a, err)
		}
	}
}
