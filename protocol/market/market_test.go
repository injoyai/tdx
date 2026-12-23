package market

import "testing"

func TestFuturesRoutes(t *testing.T) {
	for _, tc := range []struct {
		id       ID
		exchange Exchange
		category uint8
	}{
		{MarketCFF, ExchangeCFF, 3},
		{MarketCZC, ExchangeCZC, 0},
		{MarketDCE, ExchangeDCE, 0},
		{MarketSHF, ExchangeSHF, 0},
		{MarketGFE, ExchangeGFE, 0},
	} {
		i, err := tc.id.ParseInstrument("Ab12")
		if err != nil || i.Exchange != tc.exchange || i.Code != "Ab12" || i.Kind() != SecurityFuture {
			t.Errorf("%s 合约解析结果 %+v, %v", tc.id, i, err)
		}
		route, ok := tc.exchange.Route()
		if !ok || route.ID != tc.id || route.QuoteListCategory != tc.category {
			t.Errorf("%s 批量报价路由 %+v", tc.id, route)
		}
		for _, code := range []string{"ABC", "123"} {
			if _, err := tc.id.ParseInstrument(code); err == nil {
				t.Errorf("%s 接受了无效合约 %q", tc.id, code)
			}
		}
	}
}

func TestCFFQuoteRules(t *testing.T) {
	for _, code := range []string{"IF300", "IC500", "IH50", "IM1000"} {
		i, err := ParseInstrument("cff." + code)
		if err != nil || i.Kind() != SecurityIndex || i.CodeKey() != "cff/index."+code || i.StorageCode() != code {
			t.Fatalf("%s 现货指数归属错误: %v, %v", code, i, err)
		}
		if full, err := ParseInstrument(i.CodeKey()); err != nil || full != i {
			t.Fatalf("%s 完整品类键回读错误: %v, %v", code, full, err)
		}
		r, ok := i.Rules()
		if !ok || !r.Quote.NoDepth || r.Quote.VolumeScale != SharesPerLot {
			t.Fatalf("%s 指数报价规则错误: %+v", code, r.Quote)
		}
		if _, err := ParseInstrument("cff/future." + code); err == nil {
			t.Fatalf("%s 不应匹配期货合约", code)
		}
	}
	for _, code := range []string{"IF2701", "IM2610", "ICL0", "IHL9", "T2703"} {
		i, err := ParseInstrument("cff/future." + code)
		r, ok := i.Rules()
		if err != nil || !ok || r.Security != SecurityFuture || r.Quote.NoDepth || r.Quote.VolumeScale != 1 {
			t.Fatalf("%s 合约报价规则错误: %+v, %v", code, r.Quote, err)
		}
	}
}

func TestHongKongMarketRoutes(t *testing.T) {
	info, ok := MarketHK.Info()
	if !ok || info.Prefix != "hk" || len(info.Routes) != 3 {
		t.Fatalf("unexpected Hong Kong market: %+v", info)
	}
	for _, ex := range []Exchange{ExchangeHK, ExchangeHKFund, ExchangeHI} {
		route, ok := ex.Route()
		if !ok || route.Protocol != ProtocolExtended || ex.String() != "hk" {
			t.Fatalf("missing Hong Kong route %d: %+v", ex, route)
		}
	}
	rules, ok := (Instrument{Exchange: ExchangeHI, Code: "HSI"}).Rules()
	if !ok {
		t.Fatal("missing Hong Kong index rules")
	}
	page := rules.Kline(TypeKlineDay, KlinePage)
	ranged := rules.Kline(TypeKlineMinute, KlineRange)
	if page.Category != TypeKlineDay2 || page.VolumeScale != 0 ||
		page.AmountField != AmountInAmount || page.AmountScale != 1_000_000 {
		t.Errorf("unexpected page rule: %+v", page)
	}
	if !ranged.Supported || ranged.Category != TypeKlineMinute || ranged.VolumeScale != 0 ||
		ranged.AmountField != AmountInAmount || ranged.AmountScale != 1_000_000 {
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
	base := FundRules()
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
	bond := BondRules()
	if bond.SupportsFinance() || bond.KlineVolumeScale(TypeKlineDay) != 1000 ||
		bond.Kline(TypeKlineDay, KlinePage).VolumeScale != 10 {
		t.Fatal("unexpected bond rules")
	}
	bond.Finance, bond.Day9VolumeScale = true, 50
	if !bond.SupportsFinance() || bond.KlineVolumeScale(TypeKlineDay) != 50 {
		t.Fatal("security kind overrode explicit finance or volume settings")
	}
	r := ExtendedRules(SecurityFuture)
	if r.MinuteClockWraps() {
		t.Fatal("future kind alone must not enable overnight behavior")
	}
	r.MinuteClockWrap = true
	if !r.MinuteClockWraps() {
		t.Fatal("missing overnight futures behavior")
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
	if rules, ok := i.Rules(); !ok || rules.SupportsAuction(DomesticSession) {
		t.Fatal("inconsistent registered auction capability", rules)
	}
}

func TestAuctionNeedsEligibleMinuteRules(t *testing.T) {
	stock := StockRules()
	dayOnly := stock
	dayOnly.KlinePeriods = 1 << TypeKlineDay
	disabled := stock
	disabled.AuctionMinute = false
	for _, r := range []InstrumentRules{dayOnly, disabled, BondRules()} {
		if r.SupportsAuction(DomesticSession) {
			t.Fatalf("ineligible %s accepted auction", r.Security)
		}
		if a, err := NewAuctionRule(ExchangeSH, r); err == nil || a != nil {
			t.Fatalf("ineligible %s split auction: %+v, %v", r.Security, a, err)
		}
	}
	if a, err := NewAuctionRule(ExchangeSH, stock); err != nil || a == nil {
		t.Fatal(a, err)
	}
}

func TestOnlyFiveMinutePeriod(t *testing.T) {
	r := InstrumentRules{
		Protocol: ProtocolStandard, KlinePeriods: 1 << TypeKline5Minute,
		IntradayFields: Fields{Price: true}, DayFields: Fields{Amount: true},
	}
	if got := r.Kline(TypeKline5Minute, KlinePage); !got.Supported || got.Fields != r.IntradayFields {
		t.Fatalf("wrong five-minute fields: %+v", got)
	}
	for _, category := range []uint8{TypeKlineDay, TypeKlineDay2, TypeKlineMinute, TypeKlineMinute2} {
		if got := r.Kline(category, KlinePage); got.Supported || got.Category != category {
			t.Errorf("unsupported category %d incorrectly mapped to %+v", category, got)
		}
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
	rules := StockRules()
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
