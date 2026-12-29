package market

import (
	"encoding/json"
	"maps"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRegisterDefinition(t *testing.T) {
	def := Definition{Key: "testex", Exchange: 252, CodePattern: "[A-Z][a-z][0-9]|[A-Z][a-z][0-9]{2}"}
	for _, mutate := range []func(*Definition){
		func(d *Definition) { d.Key = "TestEx" },
		func(d *Definition) { d.Key = "hi" },
		func(d *Definition) { d.Key = "sh" },
		func(d *Definition) { d.Key = "cni" },
		func(d *Definition) { d.Key = "hg" },
		func(d *Definition) { d.Key = "fd" },
		func(d *Definition) { d.Exchange = ExchangeSH },
		func(d *Definition) { d.Exchange = ExchangeCNI },
		func(d *Definition) { d.Exchange = ExchangeHG },
		func(d *Definition) { d.Exchange = ExchangeFD },
		func(d *Definition) { d.CodePattern = "[" },
		func(d *Definition) { d.DayVolumeScale = -1 },
		func(d *Definition) { d.AmountScale = math.NaN() },
		func(d *Definition) { d.SourceTimeZone = "UTC" },
		func(d *Definition) { d.TimeZone, d.CloseTime, d.SourceTimeZone = "UTC", "16:00", "Local" },
		func(d *Definition) { d.TimeZone, d.CloseTime, d.SourceTimeZone = "UTC", "16:00", "Invalid/Clock" },
		func(d *Definition) { d.TimeZone, d.CloseTime, d.SourceTimeZone = "Invalid/Market", "16:00", "UTC" },
	} {
		bad := def
		mutate(&bad)
		if err := registerDef(bad); err == nil {
			t.Fatalf("invalid registration accepted %+v", bad)
		}
	}
	if _, exists := def.Key.Exchange(); !exists {
		var successes atomic.Int32
		var tasks sync.WaitGroup
		for i := 0; i < 8; i++ {
			tasks.Add(1)
			go func() {
				defer tasks.Done()
				if registerDef(def) == nil {
					successes.Add(1)
				}
				_, _ = ParseInstrument("testex.Aa12")
				_ = Markets()
			}()
		}
		tasks.Wait()
		if successes.Load() != 1 {
			t.Fatalf("successful registrations = %d", successes.Load())
		}
	}
	for _, input := range []string{"testex.Aa12"} {
		got, err := ParseInstrument(input)
		if err != nil || got != (Instrument{Exchange: 252, Code: "Aa12"}) {
			t.Fatal(input, got, err)
		}
	}
	for _, input := range []string{"Aa12.TESTEX", "Aa12.252", "testexAa12", "testex.Aa123", "testex.xAa12", "testex../Aa12"} {
		if _, err := ParseInstrument(input); err == nil {
			t.Fatal("invalid code accepted", input)
		}
	}
	conflict := def
	conflict.Key = "another"
	if err := registerDef(conflict); err == nil {
		t.Fatal("duplicate wire market accepted")
	}
	if _, exists := conflict.Key.Exchange(); exists {
		t.Fatal("failed registration published partial state")
	}
	info, _ := def.Key.Info()
	info.Routes[0].Name = "changed"
	again, _ := def.Key.Info()
	if again.Routes[0].Name == "changed" {
		t.Fatal("definition was mutated through a returned value")
	}
}

func TestSourceTimeZoneDeclaration(t *testing.T) {
	def := Definition{Key: "testclock", Exchange: 207, CodePattern: "[A-Z]+",
		TimeZone: "Asia/Tokyo", CloseTime: "16:00", SourceTimeZone: "UTC"}
	if _, ok := def.Key.Exchange(); !ok {
		if err := registerDef(def); err != nil {
			t.Fatal(err)
		}
	}
	info, ok := def.Key.Info()
	if !ok || info.SourceTimeZone != def.SourceTimeZone || info.TimeZone != def.TimeZone {
		t.Fatalf("clock declaration: %+v", info)
	}
	for _, change := range []struct {
		zone, clock, close string
		same               bool
	}{
		{"Asia/Tokyo", "UTC", "17:00", true},
		{"Asia/Tokyo", "Asia/Shanghai", "16:00", false},
		{"Asia/Shanghai", "UTC", "16:00", false},
	} {
		other := def
		other.TimeZone, other.SourceTimeZone, other.CloseTime = change.zone, change.clock, change.close
		m, err := New(other)
		if err != nil {
			t.Fatal(err)
		}
		changed, _, err := collectMarkets([]Market{m})
		if err != nil {
			t.Fatal(err)
		}
		if (applicationIdentity(changed, []Market{m}) == def.Key.Identity()) != change.same {
			t.Errorf("unexpected identity for %+v", other)
		}
		// 手写市场同样依赖共享的时区声明，不一定包含配置对象。
		custom := []Market{namedMarket{Market: m, info: m.Info()}}
		if (applicationIdentity(changed, custom) == applicationIdentity(info, custom)) != change.same {
			t.Errorf("unexpected manual market identity for %+v", other)
		}
	}
	for _, tc := range []struct {
		code, raw, want string
		category        uint8
	}{
		{"testclock.A", "2026-01-01 23:30", "2026-01-01 08:30", TypeKline5Minute},
		{"us.AAPL", "2025-12-31 00:00", "2025-12-31 11:00", TypeKline60Minute},
		{"us.AAPL", "2026-10-30", "2026-10-30", TypeKlineDay},
		{"hk.HSI", "2026-10-30 09:31", "2026-10-30 09:31", TypeKlineMinute},
		{"shf.cu2609", "2026-01-05 23:59", "2026-01-05 23:59", TypeKlineMinute},
		{"us.AAPL", "2026-03-08 12:30", "", TypeKlineMinute},
		{"us.AAPL", "2026-11-01 12:30", "", TypeKlineMinute},
	} {
		i, err := ParseInstrument(tc.code)
		if err != nil {
			t.Fatal(err)
		}
		rules, ok := i.Rules()
		got, err := rules.KlineTime(tc.category, tc.raw)
		if !ok || got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("%s %s got %q err=%v, want %q", tc.code, tc.raw, got, err, tc.want)
		}
		if !IsIntraday(tc.category) {
			continue
		}
		label, err := time.Parse("2006-01-02 15:04", tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		want := ""
		if tc.want != "" {
			want = tc.want[11:] + ":31"
		}
		got, err = rules.TradeTime(label, label.Hour(), label.Minute(), 31)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%s %s trade got %q err=%v, want %q", tc.code, tc.raw, got, err, want)
		}
	}
}

func TestCustomPrefixPreservesDotsInSymbol(t *testing.T) {
	if _, known := (ID("aa")).Exchange(); !known {
		if err := registerDef(Definition{Key: "aa", Exchange: 246, CodePattern: "[A-Za-z.]+"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ParseInstrument("AAPL.US"); err == nil {
		t.Fatal("accepted a market suffix")
	}
	got, err := ParseInstrument("us.AAPL")
	if err != nil || got.Exchange != ExchangeUS || got.Code != "AAPL" {
		t.Fatal(got, err)
	}
	got, err = ParseInstrument("aa.AAPL.US")
	if err != nil || got.Exchange != 246 || got.Code != "AAPL.US" {
		t.Fatal(got, err)
	}
}

func registerDef(def Definition) error {
	m, err := New(def)
	if err != nil {
		return err
	}
	return Register(m)
}

type namedMarket struct {
	Market
	info MarketSpec
}

func (m namedMarket) Info() MarketSpec { return m.info }

// 临时注册有原始协议默认值的编号，结束后恢复注册表。
func preserveRegistry(t *testing.T) {
	marketMu.RLock()
	prefixes, routes := maps.Clone(prefixMarkets), maps.Clone(marketRoutes)
	products, exchanges := maps.Clone(productMarkets), maps.Clone(exchangeRoutes)
	ids, names := slices.Clone(markets), maps.Clone(exchangeNames)
	stocks := maps.Clone(bareStocks)
	marketMu.RUnlock()
	t.Cleanup(func() {
		marketMu.Lock()
		defer marketMu.Unlock()
		prefixMarkets, marketRoutes = prefixes, routes
		productMarkets, exchangeRoutes = products, exchanges
		markets, exchangeNames = ids, names
		bareStocks = stocks
	})
}

func TestRegisterReplacesRawExchangeName(t *testing.T) {
	preserveRegistry(t)
	oldName := ExchangeFD.Name()
	m, err := New(Definition{Key: "fd", Exchange: ExchangeFD, CodePattern: "[A-Z]+"})
	if err != nil {
		t.Fatal(err)
	}
	info := m.Info()
	info.Route.Name = "自定义名称"
	if err := Register(namedMarket{Market: m, info: info}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{" FD ", info.Route.Name} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeFD {
			t.Errorf("ParseExchange(%q) = %d, %v", name, ex, err)
		}
	}
	if _, err := ParseExchange(oldName); err == nil {
		t.Errorf("注册后仍可通过旧名称 %q 查询", oldName)
	}
}

func TestRegisterKnownExchange(t *testing.T) {
	preserveRegistry(t)
	def := Definition{Key: "uz", Exchange: ExchangeUZ, CodePattern: "[A-Z]+"}
	if err := registerDef(def); err != nil {
		t.Fatal(err)
	}
	route, ok := ExchangeUZ.Route()
	if !ok || route.ID != def.Key || route.Name != "扩展市场板块" {
		t.Fatalf("注册未沿用市场定义: %+v", route)
	}
	if ex, code, err := DecodeCode("UZ.TEST"); err != nil || ex != ExchangeUZ || code != "TEST" {
		t.Fatalf("未使用注册的代码规则: %d %q %v", ex, code, err)
	}
}

type kindMarket struct {
	Market
	kind SecurityKind
}

func (m kindMarket) Rules(i Instrument) (InstrumentRules, error) {
	rules, err := m.Market.Rules(i)
	rules.Security = m.kind
	return rules, err
}

func TestRegisterRejectsAmbiguousRouteNames(t *testing.T) {
	newMarket := func(t *testing.T, key string, id ID, name string, ex Exchange) namedMarket {
		t.Helper()
		m, err := New(Definition{Key: ID(key), Exchange: ex, CodePattern: "[A-Z]+"})
		if err != nil {
			t.Fatal(err)
		}
		info := m.Info()
		info.Route.ID, info.Route.Name = id, name
		return namedMarket{Market: m, info: info}
	}
	for _, tc := range []struct {
		name, token, alias string
		exchange           Exchange
		aliasFirst         bool
	}{
		{"alias-first", "collision-alias-first", "COLLISION-ALIAS-FIRST", 249, true},
		{"route-first", "collision-route-first", "COLLISION-ROUTE-FIRST", 253, false},
		{"unicode-alias-first", "index-first", "İNDEX-FIRST", 241, true},
		{"unicode-route-first", "index-second", "İNDEX-SECOND", 243, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			alias := newMarket(t, "alias-"+tc.name, ID("alias-"+tc.name), tc.alias, tc.exchange)
			route := newMarket(t, "route-"+tc.name, ID(tc.token), "其他市场 "+tc.name, tc.exchange+1)
			first, second := alias, route
			if !tc.aliasFirst {
				first, second = route, alias
			}
			want := first.info.Route.Exchange
			if _, registered := routeFor(want); !registered {
				if err := Register(first); err != nil {
					t.Fatal(err)
				}
			}
			if err := Register(second); err == nil {
				t.Error("冲突的市场注册成功")
			}
			for _, input := range []string{first.info.Prefix + ".TEST", first.info.Route.ID.String() + ".TEST"} {
				got, err := ParseInstrument(input)
				if err != nil || got.Exchange != want || got.Code != "TEST" {
					t.Errorf("%q 路由=%+v err=%v，预期市场 %d", input, got, err, want)
				}
			}
			if tc.aliasFirst {
				got, err := ParseExchange(tc.alias)
				if err != nil || got != want {
					t.Errorf("市场别名 %q = %d, err=%v，预期 %d", tc.alias, got, err, want)
				}
			}
			if _, exists := routeFor(second.info.Route.Exchange); exists {
				t.Error("失败的注册留下了路由")
			}
			if _, err := ParseExchange(second.info.Prefix); err == nil {
				t.Error("失败的注册留下了市场简称")
			}
		})
	}
	t.Run("product-first", func(t *testing.T) {
		alias := newMarket(t, "shadow", "shadow", "CSI/INDEX", 230)
		if err := Register(alias); err == nil {
			t.Fatal("accepted a route name shadowing csi/index")
		}
		if _, ok := routeFor(230); ok {
			t.Fatal("rejected alias published a wire route")
		}
	})
	t.Run("product-alias-first", func(t *testing.T) {
		alias := newMarket(t, "owner", "owner", "DEMO/Stock", 231)
		if _, ok := routeFor(231); !ok {
			if err := Register(alias); err != nil {
				t.Fatal(err)
			}
		}
		m, err := New(Definition{Key: "demo", Exchange: 232, Security: SecurityStock, CodePattern: "[A-Z]+"})
		if err != nil {
			t.Fatal(err)
		}
		if err := Register(m); err == nil {
			t.Fatal("accepted a product shadowing a route name")
		}
		if _, ok := ID("demo/stock").Exchange(); ok {
			t.Fatal("rejected product published a key")
		}
	})
	t.Run("product-same-definition", func(t *testing.T) {
		m := newMarket(t, "shared", "shared/first", "SHARED/index", 233)
		second := newMarket(t, "shared", "shared/second", "", 234)
		if err := Register(m, kindMarket{second, SecurityIndex}); err == nil {
			t.Fatal("accepted a name pointing to another route's product")
		}
	})
	t.Run("same-definition", func(t *testing.T) {
		for _, id := range []ID{"shared-name", "multi-alias"} {
			m := newMarket(t, "multi-alias", "multi-alias/default", "Shared-Name", 247)
			second := newMarket(t, "multi-alias", id, "", 248)
			if err := Register(m, second); err == nil {
				t.Errorf("接受了有歧义的路由 %s", id)
			}
			if _, exists := routeFor(247); exists {
				t.Fatal("失败的注册留下了默认路由")
			}
		}
	})
}

func TestRegisterReservesProtocolNumbers(t *testing.T) {
	const exchange Exchange = 245
	m, err := New(Definition{Key: "numeric-alias", Exchange: exchange, CodePattern: "[0-9]+"})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"31", "031", "0", "256", "+31", "-1", " 31 "} {
		info := m.Info()
		info.Route.Name = name
		if err := Register(namedMarket{Market: m, info: info}); err == nil {
			t.Fatalf("接受了数字市场名称 %q", name)
		}
		if _, ok := routeFor(exchange); ok {
			t.Fatal("失败的注册留下了路由")
		}
	}
	for _, input := range []string{"00700.31", "00700.031"} {
		if i, err := ParseInstrument(input); err == nil {
			t.Fatalf("%q 解析为 %d", input, i.Exchange)
		}
	}
	if _, err := ParseInstrument("31.00700"); err == nil {
		t.Fatal("数字前缀被误当作市场别名")
	}
}

func TestKindKeyRegistrationIsAtomic(t *testing.T) {
	const key ID = "kindtest"
	if _, ok := key.Exchange(); ok {
		return
	}
	m, err := New(Definition{Key: key, Exchange: 224, CodePattern: "[A-Z]+", Security: SecurityStock})
	if err != nil {
		t.Fatal(err)
	}
	for _, kinds := range [][]SecurityKind{{"stock", "stock"}, {"bad/key"}, {"STOCK"}, {""}} {
		var objects []Market
		for _, kind := range kinds {
			objects = append(objects, kindMarket{m, kind})
		}
		if err := Register(objects...); err == nil {
			t.Fatalf("registered invalid kinds %v", kinds)
		}
	}
	info := m.Info()
	info.Route.Exchange = 225
	if err := Register(namedMarket{Market: m, info: info}); err == nil {
		t.Fatal("accepted product without its own wire route")
	}
	info = m.Info()
	info.Route.ID = "kindtest/base"
	other, err := New(Definition{Key: key, Exchange: 225, CodePattern: "[A-Z]+"})
	if err != nil {
		t.Fatal(err)
	}
	second := other.Info()
	second.Route.ID = "kindtest/stock"
	if err := Register(namedMarket{m, info}, namedMarket{other, second}); err == nil {
		t.Fatal("accepted a route sharing a checked key")
	}
	if _, ok := key.Exchange(); ok {
		t.Fatal("invalid registration published partial state")
	}
	if err := Register(m); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{"kindtest.ABC", "kindtest/stock.ABC"} {
		i, err := ParseInstrument(input)
		if err != nil || i.Exchange != 224 || i.QueryCode() != "kindtest.ABC" || i.CodeKey() != "kindtest/stock.ABC" {
			t.Fatal(input, i, err)
		}
	}
}

func TestDefinitionMinuteClockIdentity(t *testing.T) {
	for _, kind := range []SecurityKind{SecurityFuture, SecurityStock} {
		var previous string
		for _, wrap := range []bool{false, true} {
			def := Definition{Key: "testfuture", Exchange: 211, CodePattern: "[A-Z]+", Security: kind, MinuteClockWrap: wrap}
			m, err := New(def)
			if err != nil {
				t.Fatal(err)
			}
			info, _, err := collectMarkets([]Market{m})
			if err != nil {
				t.Fatal(err)
			}
			got := applicationIdentity(info, []Market{m})
			if got == previous {
				t.Fatalf("%s 跨午夜规则未计入定义标识 %s", kind, got)
			}
			previous = got
			var saved struct {
				Definitions []Definition
			}
			if err := json.Unmarshal([]byte(got), &saved); err != nil || len(saved.Definitions) != 1 || saved.Definitions[0] != def {
				t.Fatalf("定义标识未保留配置 %s: %v", got, err)
			}
		}
	}
}

func TestSharedDefinitionsPreserveIdentity(t *testing.T) {
	const id ID = "multidef"
	makeMarket := func(kind SecurityKind, pattern string, scale int64) Market {
		t.Helper()
		m, err := New(Definition{Key: id, Exchange: 222, Security: kind, CodePattern: pattern, DayVolumeScale: scale})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	stock := makeMarket(SecurityStock, "S.+", 1)
	index := makeMarket(SecurityIndex, "I.+", 100)
	if _, ok := id.Exchange(); !ok {
		if err := Register(stock, index); err != nil {
			t.Fatal(err)
		}
	}
	info, _ := id.Info()
	for _, changed := range [][]Market{
		{index, stock},
		{stock, makeMarket(SecurityIndex, "I.+", 1)},
		{makeMarket(SecurityStock, "S[0-9]+", 1), index},
	} {
		if id.Identity() == applicationIdentity(info, changed) {
			t.Fatal("matching order, code pattern or scale missing from definition identity")
		}
	}
	for code, scale := range map[string]int64{"multidef.S1": 1, "multidef/index.I1": 100} {
		i, err := ParseInstrument(code)
		if r, ok := i.Rules(); err != nil || !ok || r.Day.VolumeScale != scale {
			t.Fatalf("%s: %+v, %v", code, r, err)
		}
	}
	if _, err := ParseInstrument("multidef.X1"); err == nil {
		t.Fatal("unmatched symbol accepted by shared route")
	}
}
