package market

import (
	"math"
	"sync"
	"sync/atomic"
	"testing"
)

func TestRegisterDefinition(t *testing.T) {
	def := Definition{Key: "testex", Exchange: 252, CodePattern: "[A-Z][a-z][0-9]|[A-Z][a-z][0-9]{2}"}
	for _, mutate := range []func(*Definition){
		func(d *Definition) { d.Key = "TestEx" },
		func(d *Definition) { d.Key = "hi" },
		func(d *Definition) { d.Key = "sh" },
		func(d *Definition) { d.Key = "cni" },
		func(d *Definition) { d.Exchange = ExchangeSH },
		func(d *Definition) { d.Exchange = ExchangeCNI },
		func(d *Definition) { d.CodePattern = "[" },
		func(d *Definition) { d.DayVolumeScale = -1 },
		func(d *Definition) { d.AmountScale = math.NaN() },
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
	info MarketInfo
}

func (m namedMarket) Info() MarketInfo { return m.info }

func TestRegisterRejectsAmbiguousRouteNames(t *testing.T) {
	newMarket := func(t *testing.T, key string, id ID, name string, ex Exchange) namedMarket {
		t.Helper()
		m, err := New(Definition{Key: ID(key), Exchange: ex, CodePattern: "[A-Z]+"})
		if err != nil {
			t.Fatal(err)
		}
		info := m.Info()
		info.Routes[0].ID, info.Routes[0].Name = id, name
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
			want := first.info.Routes[0].Exchange
			if _, registered := routeFor(want); !registered {
				if err := Register(first); err != nil {
					t.Fatal(err)
				}
			}
			if err := Register(second); err == nil {
				t.Error("冲突的市场注册成功")
			}
			for _, input := range []string{first.info.Prefix + ".TEST", first.info.Routes[0].ID.String() + ".TEST"} {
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
			if _, exists := routeFor(second.info.Routes[0].Exchange); exists {
				t.Error("失败的注册留下了路由")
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
		m.info.Routes = append(m.info.Routes, RouteInfo{
			ID: "shared/second", Exchange: 234, Protocol: ProtocolExtended, CodeSource: CodeListExtended,
		})
		m.info.Products = []ProductInfo{{Exchange: 234, Kind: SecurityIndex}}
		if err := Register(m); err == nil {
			t.Fatal("accepted a name pointing to another route's product")
		}
	})
	t.Run("same-definition", func(t *testing.T) {
		for _, id := range []ID{"shared-name", "multi-alias"} {
			m := newMarket(t, "multi-alias", "multi-alias/default", "Shared-Name", 247)
			m.info.Routes = append(m.info.Routes, RouteInfo{
				ID: id, Exchange: 248, Protocol: ProtocolExtended, CodeSource: CodeListExtended,
			})
			if err := Register(m); err == nil {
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
		info.Routes[0].Name = name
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
		info := m.Info()
		info.Products = nil
		for _, kind := range kinds {
			info.Products = append(info.Products, ProductInfo{Exchange: 224, Kind: kind})
		}
		if err := Register(namedMarket{Market: m, info: info}); err == nil {
			t.Fatalf("registered invalid kinds %v", kinds)
		}
	}
	info := m.Info()
	info.Products[0].Exchange = 225
	if err := Register(namedMarket{Market: m, info: info}); err == nil {
		t.Fatal("accepted product without its own wire route")
	}
	info = m.Info()
	info.Routes[0].ID = "kindtest/base"
	info.Routes = append(info.Routes, RouteInfo{ID: "kindtest/stock", Exchange: 225, Protocol: ProtocolExtended, CodeSource: CodeListExtended})
	if err := Register(namedMarket{Market: m, info: info}); err == nil {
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
