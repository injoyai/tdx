package market

import (
	"sync"
	"testing"
)

// appendMinutes 每次发布新映射，串行测试只需保存原映射的引用。
func saveMinutes(t *testing.T) {
	t.Helper()
	marketMu.RLock()
	saved := make(map[Exchange]map[SecurityKind]minuteRegistration, len(exchangeRoutes))
	for ex, route := range exchangeRoutes {
		saved[ex] = route.minutes
	}
	marketMu.RUnlock()
	t.Cleanup(func() {
		marketMu.Lock()
		defer marketMu.Unlock()
		for ex, minutes := range saved {
			route := exchangeRoutes[ex]
			route.minutes = minutes
			exchangeRoutes[ex] = route
		}
	})
}

func TestMarketMinuteRegistration(t *testing.T) {
	const stock ID = "sh/stock"
	saveMinutes(t)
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
	input := []Middleware{SplitAuction}
	must(MarketSH.Use(input...))
	input[0] = nil
	check("sh.600000", "s")
	check("sh.510300", "s")
	check("sh.000001", "")
	check("sh.110075", "")
	check("sz.000001", "")

	fund := Instrument{Exchange: ExchangeSH, Code: "510300"}
	before, _ := fund.Rules()
	must(stock.Use(TradeFallback))
	if after, _ := fund.Rules(); before.MinuteRevision != after.MinuteRevision {
		t.Fatal("股票配置影响了基金版本")
	}
	check("sh/stock.600000", "sf")
	check("sh.600000", "sf")
	check("sh.510300", "s")

	// 同一内置步骤在市场和品种同时注册时只执行一次。
	must(MarketSH.Use(TradeFallback))
	check("sh.600000", "sf")
	check("sh.510300", "sf")
	identity := MarketSH.MinuteIdentity()
	must(MarketSH.Use())
	if MarketSH.MinuteIdentity() != identity || MarketSH.Use(nil) == nil || MarketSH.Use(MinuteFunc(nil)) == nil ||
		MarketSZ.Use(SplitAuction, SplitAuction) == nil || ID("missing-market").Use() == nil {
		t.Fatal("空调用改变配置或无效配置未被拒绝")
	}
	check("sh.600000", "sf")
	check("sz.000001", "")
}

func TestMarketMinuteConcurrentAppend(t *testing.T) {
	const id ID = "sz/stock"
	saveMinutes(t)
	i, err := ParseInstrument("sz.000001")
	if err != nil {
		t.Fatal(err)
	}
	if err := id.Use(SplitAuction); err != nil {
		t.Fatal(err)
	}
	fn := MinuteFunc(func(c *MinuteContext) error { c.Bars[0].Volume++; return nil })
	const n = 32
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if err := id.Use(fn); err != nil {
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

func enableTestMinutes(t *testing.T, steps ...Middleware) {
	t.Helper()
	saveMinutes(t)
	for _, id := range []ID{MarketSH, MarketSZ, MarketBJ} {
		if err := id.Use(steps...); err != nil {
			t.Fatal(err)
		}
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

func TestMarketUseValidatesBatchBeforeAppend(t *testing.T) {
	saveMinutes(t)
	step := SplitAuction
	if MarketHK.Use(&step) == nil {
		t.Fatal("pointer bypassed auction capability check")
	}
	for _, id := range []ID{MarketHK, MarketUS, "sh/index", "sh/bond", "missing"} {
		if err := id.Use(SplitAuction); err == nil {
			t.Fatalf("%s accepted unsupported auction splitting", id)
		}
	}
	const id ID = "sh/stock"
	var split MinuteMiddleware = SplitAuction
	if err := id.Use(split); err != nil {
		t.Fatal(err)
	}
	before := id.MinuteIdentity()
	for _, steps := range [][]Middleware{
		{TradeFallback, nil},
		{TradeFallback, MinuteFunc(nil)},
		{TradeFallback, (*MinuteFunc)(nil)},
		{TradeFallback, new(MinuteFunc)},
		{TradeFallback, SplitAuction},
		{TradeFallback, WithStore(nil)},
	} {
		if err := id.Use(steps...); err == nil || id.MinuteIdentity() != before {
			t.Fatal("invalid batch changed minute settings", err)
		}
	}
}

type auctionMarket struct {
	allCodes
	domestic
	rules InstrumentRules
}

func (auctionMarket) Info() MarketSpec {
	return MarketSpec{Prefix: "dayonly", Route: RouteInfo{
		ID: "dayonly", Exchange: 223, Protocol: ProtocolStandard, Session: DomesticSession,
	}}
}

func (m auctionMarket) Rules(Instrument) (InstrumentRules, error) { return m.rules, nil }

func TestAuctionRegistrationChecksMinuteSupport(t *testing.T) {
	const id ID = "dayonly"
	if _, ok := id.Exchange(); !ok {
		m := auctionMarket{rules: StockRules()}
		m.rules.KlinePeriods = 1 << TypeKlineDay
		for _, rules := range []InstrumentRules{m.rules, BondRules()} {
			rules.MinuteMiddlewares = MinuteMiddlewares{SplitAuction}
			if err := Register(auctionMarket{rules: rules}); err == nil {
				t.Fatalf("registered unsupported auction for %s", rules.Security)
			}
		}
		if err := Register(m); err != nil {
			t.Fatal(err)
		}
	}
	i, err := ParseInstrument("dayonly/stock.123456")
	if err != nil {
		t.Fatal(err)
	}
	// 复用六位代码语法和股票规则的应用市场不能参与内置简写。
	if id.Use(CompactCode) == nil || ID("dayonly/stock").Use(BareStock) == nil {
		t.Fatal("应用市场意外启用了代码简写")
	}
	if _, err := ParseInstrument("dayonly123456"); err == nil {
		t.Fatal("应用市场接受了直拼代码")
	}
	if stock, err := ParseInstrument("600000"); err != nil || stock.Exchange != ExchangeSH {
		t.Fatal("应用市场改变了裸码归属", stock, err)
	}
	for _, key := range []ID{id, "dayonly/stock"} {
		if key.Use(SplitAuction) == nil || key.Use(TradeFallback) == nil {
			t.Fatalf("%s accepted a minute middleware without minute bars", key)
		}
	}
	if rules, ok := i.Rules(); !ok || rules.SupportsAuction(DomesticSession) || len(rules.MinuteMiddlewares) != 0 {
		t.Fatal("inconsistent registered auction capability", rules)
	}
}
