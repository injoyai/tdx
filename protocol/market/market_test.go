package market

import "testing"

func TestHongKongMarketRoutes(t *testing.T) {
	m := prefixMarkets["hk"]
	info := m.Info()
	if info.Prefix != "hk" || len(info.Routes) != 3 {
		t.Fatalf("unexpected Hong Kong market: %+v", info)
	}
	for _, ex := range []Exchange{ExchangeHK, ExchangeHKFund, ExchangeHI} {
		route, ok := ex.Route()
		if !ok || route.Protocol != ProtocolExtended || ex.String() != "hk" {
			t.Fatalf("missing Hong Kong route %d: %+v", ex, route)
		}
	}
	rules, err := m.Rules(Instrument{Exchange: ExchangeHI, Code: "HSI"})
	if err != nil {
		t.Fatal(err)
	}
	page := rules.Kline(TypeKlineDay, KlinePage)
	ranged := rules.Kline(TypeKlineMinute, KlineRange)
	if page.Category != TypeKlineDay2 || page.VolumeScale != 0 ||
		page.AmountField != AmountInAmount || page.AmountScale != 1_000_000 {
		t.Errorf("unexpected page rule: %+v", page)
	}
	if !ranged.Supported || ranged.Category != TypeKlineMinute || ranged.VolumeScale != 0 ||
		ranged.AmountField != AmountInPosition || ranged.AmountScale != 1_000_000 {
		t.Errorf("unexpected range rule: %+v", ranged)
	}
}

func TestExtendedMinuteCategories(t *testing.T) {
	rules := ExtendedRules(SecurityStock)
	if !rules.RangePeriods.Supports(TypeKlineMinute) {
		t.Fatal("missing range wire category")
	}
	for _, category := range []uint8{TypeKlineMinute, TypeKlineMinute2} {
		if page := rules.Kline(category, KlinePage); !page.Supported || page.Category != TypeKlineMinute2 {
			t.Fatalf("page alias %d: %+v", category, page)
		}
		for _, periods := range []Periods{1 << TypeKlineMinute, 1 << TypeKlineMinute2, 0} {
			rules.RangePeriods = periods
			r := rules.Kline(category, KlineRange)
			if r.Supported != (periods != 0) || r.Category != TypeKlineMinute {
				t.Fatalf("range alias %d, periods %d: %+v", category, periods, r)
			}
		}
	}
	rules.RangePeriods = AllPeriods
	if rules.Kline(TypeKline5Minute, KlineRange).Supported {
		t.Fatal("range accepted a non-minute period")
	}
	// 仅声明区间的市场无需填写分页周期。
	rangeOnly := InstrumentRules{
		Protocol: ProtocolExtended, RangePeriods: 1 << TypeKlineMinute,
		Minute: KlineInfo{VolumeScale: 10}, IntradayFields: Fields{Price: true, Volume: true},
	}
	if r := rangeOnly.Kline(TypeKlineMinute2, KlineRange); !r.Supported || r.Fields != rangeOnly.IntradayFields || r.VolumeScale != 10 {
		t.Fatalf("range fields depended on paging: %+v", r)
	}
}

func TestFundDefaultsAndDomesticRules(t *testing.T) {
	base := StandardRulesFor(SecurityFund)
	if !base.Quote.UseCodeDecimals || base.TimeShare.PriceDivisor != 1 || base.Trade.PriceDivisor != 10 {
		t.Fatalf("unexpected standard fund defaults: %+v", base)
	}
	for _, code := range []string{"sh/fund.510300", "sz/fund.159915"} {
		i, err := ParseInstrument(code)
		if err != nil {
			t.Fatal(err)
		}
		r, ok := i.Rules()
		if !ok || r.Quote.UseCodeDecimals || r.Quote.PriceDecimals != 3 ||
			r.TimeShare.PriceDivisor != 10 || r.Trade.PriceDivisor != 10 {
			t.Fatalf("%s: %+v", code, r)
		}
	}
}

func TestManualProductRules(t *testing.T) {
	// 应用市场可以直接构造 InstrumentRules，或在默认规则上指定实际品种。
	bond := InstrumentRules{
		Protocol: ProtocolStandard, Security: SecurityBond,
		Day: KlineInfo{TypeKlineDay2, 10}, LongVolumeScale: 1000,
	}
	if bond.SupportsFinance() || bond.KlineVolumeScale(TypeKlineDay) != 1000 ||
		bond.Kline(TypeKlineDay, KlinePage).VolumeScale != 10 {
		t.Fatal("lost bond defaults for explicitly declared rules")
	}
	r := InstrumentRules{Protocol: ProtocolExtended, Security: SecurityFuture}
	if !r.MinuteClockWraps() {
		t.Fatal("missing overnight futures behavior")
	}
	r = StandardRulesFor(SecurityStock)
	if !r.SupportsAuction(DomesticSession) || r.MinuteMiddlewares.Has(SplitAuction) {
		t.Fatal("auction eligibility must be independent of enabled middleware")
	}
	r.Security = SecurityIndex
	if r.SupportsAuction(DomesticSession) {
		t.Fatal("index inherited stock auction behavior")
	}
}

func TestIndexTickFields(t *testing.T) {
	i, err := ResolveInstrument("sh.000001", nil)
	if err != nil {
		t.Fatal(err)
	}
	r, ok := i.Rules()
	if !ok || r.Security != SecurityIndex || r.Quote.VolumeScale != 100 ||
		r.TimeShare.AmountScale != 10_000 || r.Trade.AmountScale != 100 {
		t.Fatalf("unexpected index rules: %+v", r)
	}
}

func TestDeclaredPeriodsAndAliases(t *testing.T) {
	rules := standardSecurityInfo(SecurityStock)
	rules.KlinePeriods = 1 << TypeKlineDay
	for _, category := range []uint8{TypeKlineDay, TypeKlineDay2} {
		if r := rules.Kline(category, KlinePage); !r.Supported || !r.Fields.Volume || r.Category != TypeKlineDay {
			t.Fatalf("daily alias %d: %+v", category, r)
		}
	}
	for _, category := range []uint8{TypeKlineMinute, TypeKlineWeek, 12, 255} {
		r := rules.Kline(category, KlinePage)
		if r.Supported || r.Fields != (Fields{}) {
			t.Fatalf("undeclared period %d: %+v", category, r)
		}
	}
	if !rules.Kline(TypeKlineMinute2, KlineRange).Supported {
		t.Fatal("minute range must use its own declared period")
	}
	if rules.Kline(TypeKline5Minute, KlineRange).Supported ||
		rules.Kline(TypeKlineDay, KlineMode(255)).Supported {
		t.Fatal("accepted an unsupported layout or range period")
	}
}

func TestMarketQueryCapabilities(t *testing.T) {
	for _, tc := range []struct {
		code       string
		ticks      bool
		dayAmount  bool
		dayVolume  bool
		tradePrice bool
	}{
		{"sh.000001", true, true, true, true},
		{"sh.600000", true, true, true, true},
		{"hk/fund.00823", true, true, true, true},
		{"hk.HSI", false, true, false, false},
		{"wi.A_IXIC", false, false, false, false},
		{"cff.IF2609", true, false, true, true},
		{"qhz.IMCI", true, false, true, false},
		{"us.AAPL", true, true, true, true},
	} {
		t.Run(tc.code, func(t *testing.T) {
			i, err := ParseInstrument(tc.code)
			if err != nil {
				t.Fatal(err)
			}
			rules, ok := i.Rules()
			if !ok || rules.Quote.Supported != tc.ticks || rules.TimeShare.Supported != tc.ticks ||
				rules.Trade.Supported != tc.ticks || rules.Trade.Fields.Price != tc.tradePrice {
				t.Fatalf("unexpected query support: %+v", rules)
			}
			day := rules.Kline(TypeKlineDay, KlinePage)
			if !day.Supported || !day.Fields.Price || day.Fields.Amount != tc.dayAmount || day.Fields.Volume != tc.dayVolume {
				t.Fatalf("unexpected daily fields: %+v", day)
			}
		})
	}
}
