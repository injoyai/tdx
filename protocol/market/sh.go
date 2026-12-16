package market

import "strings"

const (
	MarketSH   ID       = "sh"
	ExchangeSH Exchange = 1
)

type sh struct{ domestic }

func (sh) Info() MarketSpec {
	return MarketSpec{
		Prefix: "sh", Name: "上海", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Route: RouteInfo{
			ID: MarketSH, Exchange: ExchangeSH, Name: "上海", Protocol: ProtocolStandard,
			CodeSource: CodeListStandard, DiscoverBlocks: true, Session: DomesticSession,
		},
	}
}

type shBlock struct{ sh }

// Match 匹配沪市板块指数，880xxx 为概念、风格、地区，881xxx 为行业。
func (shBlock) Match(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:3] == "880" || code[:3] == "881"
}

func (shBlock) Rules(Instrument) (InstrumentRules, error) {
	rules := standardBaseRules(SecurityBlock)
	rules.Kind = KindIndex
	rules.Quote.NoDepth = true
	// 类型 4 精确到手，类型 9 只精确到百手。
	rules.Day = KlineInfo{TypeKlineDay2, SharesPerLot}
	rules.Minute.VolumeScale = 0
	rules.IntradayFields.Volume = false
	rules.LongVolumeScale = 1
	return rules.withLunchFix(), nil
}

type shFund struct{ sh }

func (shFund) Match(code string) bool {
	if len(code) != 6 {
		return false
	}
	switch code[:2] {
	case "50", "51", "52", "53", "56", "58":
		return true
	}
	return code[:3] == "551" // 科创债 ETF
}

func (shFund) Rules(Instrument) (InstrumentRules, error) {
	return domesticFundRules().withLunchFix(), nil
}

type shIndex struct{ sh }

func (shIndex) Match(code string) bool {
	if len(code) != 6 {
		return false
	}
	// 通达信另用 999997 至 999999 表示 B 股指数、A 股指数和上证指数。
	return code[:3] == "000" || (code >= "999997" && code <= "999999")
}

func (shIndex) Rules(Instrument) (InstrumentRules, error) {
	return IndexRules().withLunchFix(), nil
}

type shBond struct{ sh }

// Match 匹配沪市可转债号段 110、111、113、118。
func (shBond) Match(code string) bool {
	if len(code) != 6 {
		return false
	}
	return strings.HasPrefix(code, "110") ||
		strings.HasPrefix(code, "111") ||
		strings.HasPrefix(code, "113") ||
		strings.HasPrefix(code, "118")
}

func (shBond) Rules(Instrument) (InstrumentRules, error) {
	return BondRules().withLunchFix(), nil
}

type shStock struct{ sh }

func (shStock) Match(code string) bool { return len(code) == 6 && code[0] == '6' }

func (shStock) Rules(Instrument) (InstrumentRules, error) {
	return StockRules().withLunchFix(), nil
}

type shBShare struct{ sh }

func (shBShare) Match(code string) bool {
	return len(code) == 6 && strings.HasPrefix(code, "900")
}

func (shBShare) Rules(Instrument) (InstrumentRules, error) {
	rules := standardBaseRules(SecurityBShare)
	// 沪市 B 股报价、分时和分笔按千分之一美元编码，K 线已是原币价格。
	rules.Quote.PriceDecimals = 3
	rules.TimeShare.PriceDivisor, rules.Trade.PriceDivisor = 10, 10
	return rules.withLunchFix(), nil
}

func init() {
	registerMarket(shBlock{}, shFund{}, shIndex{}, shBond{}, shStock{}, shBShare{})
	if err := MarketSH.Use(CompactCode); err != nil {
		panic(err)
	}
	if err := ID("sh/stock").Use(BareStock); err != nil {
		panic(err)
	}
}
