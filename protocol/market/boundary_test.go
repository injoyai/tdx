package market

import (
	"slices"
	"testing"
)

// TestRulesBoundary 固定共享构造函数的各市场公开结果，作为后续注册表改造的对照基线。
// 样本覆盖同一构造函数的目标市场、同市场其他路由，以及共用构造函数的其他市场。
func TestRulesBoundary(t *testing.T) {
	enableTestMinutes(t, SplitAuction)
	for _, tc := range []struct {
		code              string
		security          SecurityKind
		protocol          MarketProtocol
		day, minute, long int64
		splitAuction      bool
		tradeDivisor      float64
		tradeNature       TradeNature
		quoteSupported    bool
		dayAmount         bool
		extendedAmount    bool
	}{
		{"sh.600000", SecurityStock, ProtocolStandard, 100, 100, 100, true, 1, TradeNeutral, true, true, true},
		{"sz.000001", SecurityStock, ProtocolStandard, 100, 100, 100, true, 1, TradeNeutral, true, true, true},
		{"bj.920001", SecurityStock, ProtocolStandard, 100, 100, 100, true, 1, TradeNeutral, true, true, true},
		{"sh.900901", SecurityBShare, ProtocolStandard, 100, 100, 100, false, 10, TradeNeutral, true, true, true},
		{"sz.200012", SecurityBShare, ProtocolStandard, 100, 100, 100, false, 1, TradeNeutral, true, true, true},
		{"sh.000001", SecurityIndex, ProtocolStandard, 100, 0, 100, false, 1, TradeNeutral, true, true, true},
		{"sh.510300", SecurityFund, ProtocolStandard, 100, 100, 100, true, 10, TradeNeutral, true, true, true},
		{"sz.159915", SecurityFund, ProtocolStandard, 100, 100, 100, true, 10, TradeNeutral, true, true, true},
		{"sh.110075", SecurityBond, ProtocolStandard, 10, 10, 1000, false, 10, TradeNeutral, true, true, true},
		{"sh.880001", SecurityBlock, ProtocolStandard, 100, 0, 1, false, 1, TradeNeutral, true, true, true},
		{"hk/stock.00700", SecurityStock, ProtocolExtended, 100, 100, 10000, false, 1000, TradeHK, true, true, true},
		{"hk/fund.00823", SecurityFund, ProtocolExtended, 100, 100, 10000, false, 1000, TradeHK, true, true, true},
		{"hk.HSI", SecurityIndex, ProtocolExtended, 0, 0, 0, false, 0, TradeNeutral, false, true, true},
		{"us.AAPL", SecurityOther, ProtocolExtended, 1, 1, 100, false, 1000, TradeNeutral, true, true, true},
		{"cff.IF2609", SecurityFuture, ProtocolExtended, 1, 1, 1, false, 1000, TradeFutures, true, false, false},
		{"qhz.IMCI", SecurityIndex, ProtocolExtended, 1, 1, 1, false, 0, TradeFutures, true, false, false},
	} {
		t.Run(tc.code, func(t *testing.T) {
			i, err := ParseInstrument(tc.code)
			if err != nil {
				t.Fatal(err)
			}
			rules, ok := i.Rules()
			if !ok {
				t.Fatalf("%s 未提供行情规则", tc.code)
			}
			if rules.Security != tc.security || rules.Protocol != tc.protocol {
				t.Fatalf("security/protocol: %s/%s", rules.Security, rules.Protocol)
			}
			if rules.Day.VolumeScale != tc.day || rules.Minute.VolumeScale != tc.minute ||
				rules.LongVolumeScale != tc.long {
				t.Fatalf("volume scales: day=%d minute=%d long=%d",
					rules.Day.VolumeScale, rules.Minute.VolumeScale, rules.LongVolumeScale)
			}
			if rules.MinuteMiddlewares.Has(SplitAuction) != tc.splitAuction {
				t.Fatalf("split auction: %v", rules.MinuteMiddlewares.Has(SplitAuction))
			}
			if rules.SupportsAuction(DomesticSession) != tc.splitAuction || rules.SupportsAuction(TradingSession{}) {
				t.Fatal("unexpected auction eligibility")
			}
			auction, err := i.Auction()
			if err != nil || (auction != nil) != tc.splitAuction {
				t.Fatalf("auction rule: %v, %v", auction, err)
			}
			const first = "2026-10-09 09:31"
			want := first
			if tc.splitAuction {
				want = "2026-10-09 09:30"
			}
			if got := auction.Start(first); got != want {
				t.Errorf("first minute starts at %s, want %s", got, want)
			}
			for _, at := range []string{"2026-10-09 09:30", "2026-10-09 09:32", "2026-10-09 13:01"} {
				if got := auction.Start(at); got != at {
					t.Errorf("%s changed to %s", at, got)
				}
			}
			if rules.Trade.PriceDivisor != tc.tradeDivisor || rules.Trade.Nature != tc.tradeNature {
				t.Fatalf("trade: divisor=%v nature=%v", rules.Trade.PriceDivisor, rules.Trade.Nature)
			}
			if rules.Quote.Supported != tc.quoteSupported {
				t.Fatalf("quote supported: %v", rules.Quote.Supported)
			}
			if rules.DayFields.Amount != tc.dayAmount {
				t.Fatalf("day amount field: %v", rules.DayFields.Amount)
			}
			if got := rules.HasExtendedKlineAmount(TypeKlineDay2); got != tc.extendedAmount {
				t.Fatalf("extended amount: %v", got)
			}
		})
	}
}

// TestQuoteListCategoryDeclared 保证批量报价类别来自路由声明，而不是调用方猜测。
func TestQuoteListCategoryDeclared(t *testing.T) {
	for ex, want := range map[Exchange]uint8{
		ExchangeHK: 2, ExchangeHKFund: 2,
		ExchangeCFF: 3, ExchangeQHZ: 3,
		ExchangeUS: 0, ExchangeSH: 0,
	} {
		route, ok := ex.Route()
		if !ok {
			t.Fatalf("市场 %d 未注册", ex)
		}
		if route.QuoteListCategory != want {
			t.Fatalf("市场 %d 报价类别=%d，期望 %d", ex, route.QuoteListCategory, want)
		}
	}
}

// TestRouteReturnsIsolatedReport 固定路由返回值不与注册表共享报表配置，
// 调用方修改返回值不能影响后续查询。
func TestRouteReturnsIsolatedReport(t *testing.T) {
	route, ok := ExchangeBJ.Route()
	if !ok || route.Report == nil {
		t.Fatal("北交所路由缺少报表配置")
	}
	route.Report.Member = "missing.cfg"
	again, ok := ExchangeBJ.Route()
	if !ok || again.Report == nil {
		t.Fatal("北交所路由缺少报表配置")
	}
	if again.Report.Member != "tdxbjmore.cfg" {
		t.Fatalf("注册表报表配置被外部修改为 %q", again.Report.Member)
	}
}

func TestBShareCodes(t *testing.T) {
	for _, code := range []string{"sh.900901", "sz.200012", "sz.201872"} {
		if AddPrefix(code[3:]) != code || IsStock(code) {
			t.Fatalf("unexpected B share classification for %s", code)
		}
	}
	for _, code := range []string{"900901", "200012", "sh/stock.900901", "sz/stock.200012", "sh/bshare.600000", "sz/bshare.900901"} {
		if _, err := ParseInstrument(code); err == nil {
			t.Errorf("unexpectedly accepted %s", code)
		}
	}
}

func TestUnclassifiedRules(t *testing.T) {
	for _, code := range []string{"sh.019001", "sz131810", "bj.000001"} {
		i, err := ParseInstrument(code)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range []Instrument{i, {Exchange: i.Exchange}} {
			r, ok := item.Rules()
			if !ok || r.Security != SecurityOther || r.Day.VolumeScale != 0 ||
				r.Minute.VolumeScale != 0 || r.LongVolumeScale != 0 || r.Quote.VolumeScale != 0 ||
				r.TimeShare.VolumeScale != 0 || r.Trade.VolumeScale != 0 {
				t.Fatalf("%s 未分类证券规则发生变化", item)
			}
		}
	}
}

func TestDomesticProductRanges(t *testing.T) {
	for _, tc := range []struct {
		key   ID
		codes []string
	}{
		{"sh/fund", []string{"551000", "551900", "551999"}},
		{"sz/fund", []string{"180101", "180999", "181001", "181999"}},
		{"sz/bshare", []string{"201872", "209999"}},
		{"sh/index", []string{"999997", "999998", "999999"}},
	} {
		for _, code := range tc.codes {
			i, err := tc.key.ParseInstrument(code)
			if err != nil || i.CodeKey() != tc.key.String()+"."+code {
				t.Errorf("%s.%s: %v, %v", tc.key, code, i, err)
			}
			if _, err := ParseInstrument(code); err == nil {
				t.Errorf("accepted bare code %s", code)
			}
		}
	}
	for _, code := range []string{"sh.550999", "sh.552000", "sh.999996", "sz.180100", "sz.181000", "sz.182000", "sz.199999", "sz.210000"} {
		if i, err := ParseInstrument(code); err != nil || i.Kind() != SecurityOther {
			t.Errorf("%s: kind=%s, err=%v", code, i.Kind(), err)
		}
	}
}

func TestProductRegistration(t *testing.T) {
	info, ok := MarketSH.Info()
	if !ok || len(info.Products) != 6 || len(info.Routes) != 1 {
		t.Fatalf("SH products or routes: %+v", info)
	}
	first := info.Products[0]
	info.Products[0].Kind = SecurityOther
	again, ok := MarketSH.Info()
	if !ok || again.Products[0] != first {
		t.Fatal("product changed through returned slice")
	}
	ids := Products()
	if !slices.IsSorted(ids) || !slices.Equal(ids, slices.Compact(slices.Clone(ids))) {
		t.Fatalf("unexpected product order or duplicates: %v", ids)
	}
	for _, tc := range []struct {
		id   ID
		ex   Exchange
		kind SecurityKind
		code string
	}{
		{"sh/stock", ExchangeSH, SecurityStock, "600000"},
		{"sh/bshare", ExchangeSH, SecurityBShare, "900901"},
		{"sh/index", ExchangeSH, SecurityIndex, "000001"},
		{"sh/fund", ExchangeSH, SecurityFund, "510300"},
		{"sh/bond", ExchangeSH, SecurityBond, "110075"},
		{"sh/block", ExchangeSH, SecurityBlock, "880001"},
		{"sz/stock", ExchangeSZ, SecurityStock, "000001"},
		{"sz/bshare", ExchangeSZ, SecurityBShare, "200012"},
		{"sz/index", ExchangeSZ, SecurityIndex, "399001"},
		{"sz/fund", ExchangeSZ, SecurityFund, "159915"},
		{"sz/bond", ExchangeSZ, SecurityBond, "123126"},
		{"bj/stock", ExchangeBJ, SecurityStock, "920001"},
		{"bj/index", ExchangeBJ, SecurityIndex, "899050"},
		{"hk/stock", ExchangeHK, SecurityStock, "00700"},
		{"hk/index", ExchangeHI, SecurityIndex, "HSI"},
		{"hk/fund", ExchangeHKFund, SecurityFund, "02800"},
		{"csi/index", ExchangeCSI, SecurityIndex, "000300"},
		{"wi/index", ExchangeWI, SecurityIndex, "A_IXIC"},
		{"qhz/index", ExchangeQHZ, SecurityIndex, "IMCI"},
		{"cff/future", ExchangeCFF, SecurityFuture, "IF2609"},
		{"czc/future", ExchangeCZC, SecurityFuture, "SR2609"},
		{"dce/future", ExchangeDCE, SecurityFuture, "A2609"},
		{"shf/future", ExchangeSHF, SecurityFuture, "cu2609"},
		{"gfe/future", ExchangeGFE, SecurityFuture, "LC2609"},
	} {
		p, ok := tc.id.Product()
		if !ok || p.Exchange != tc.ex || p.Kind != tc.kind || !slices.Contains(ids, tc.id) {
			t.Fatalf("%s: product %+v, registered %t", tc.id, p, ok)
		}
		i, err := tc.id.ParseInstrument(tc.code)
		if err != nil || i.Exchange != tc.ex || i.CodeKey() != tc.id.String()+"."+tc.code {
			t.Fatalf("%s: instrument %+v, err %v", tc.id, i, err)
		}
		rules, ok := i.Rules()
		wantWrap := tc.kind == SecurityFuture || tc.ex == ExchangeWI || tc.ex == ExchangeQHZ
		if !ok || rules.Security != tc.kind || rules.MinuteClockWraps() != wantWrap {
			t.Fatalf("%s: unexpected rules %+v", tc.id, rules)
		}
	}
	us, err := MarketUS.ParseInstrument("AAPL")
	rules, ok := us.Rules()
	if _, product := MarketUS.Product(); product || err != nil || !ok || rules.Security != SecurityOther || rules.MinuteClockWraps() {
		t.Fatalf("mixed US route: %+v, err %v", rules, err)
	}
}

// TestRulesProtocolFromRoute 固定规则中的协议类型由路由声明提供。
func TestRulesProtocolFromRoute(t *testing.T) {
	for _, code := range []string{"sh.600000", "sz.000001", "hk.HSI", "us.AAPL", "cff.IF2609"} {
		i, err := ParseInstrument(code)
		if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		route, ok := i.Exchange.Route()
		if !ok {
			t.Fatalf("%s: 路由未注册", code)
		}
		rules, ok := i.Rules()
		if !ok {
			t.Fatalf("%s: 规则缺失", code)
		}
		if rules.Protocol != route.Protocol {
			t.Fatalf("%s: 规则协议 %s 与路由协议 %s 不一致", code, rules.Protocol, route.Protocol)
		}
	}
}
