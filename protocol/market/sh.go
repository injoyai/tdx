package market

import "strings"

const (
	MarketSH   ID       = "sh"
	ExchangeSH Exchange = 1
)

var shProducts = productRules{
	{ExchangeSH, sh{}.isBlock, blockRules()},
	{ExchangeSH, sh{}.isFund, fundRules()},
	{ExchangeSH, sh{}.isIndex, indexRules()},
	{ExchangeSH, sh{}.isBond, bondRules()},
	{ExchangeSH, sh{}.isStock, stockRules()},
}

type sh struct{}

var _ Market = sh{}

func (sh) Info() MarketInfo {
	return MarketInfo{
		Prefix: "sh", Name: "上海", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Products: shProducts.info(),
		Routes: []RouteInfo{{
			ID: MarketSH, Exchange: ExchangeSH, Name: "上海", Protocol: ProtocolStandard,
			CodeSource: CodeListStandard, DiscoverBlocks: true, Session: DomesticSession,
		}},
	}
}

func (sh) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeSH, code, len(code.Symbol) == 6 && isDigits(code.Symbol))
}

func (sh) Rules(i Instrument) (InstrumentRules, error) {
	return shProducts.domesticRules(i, ExchangeSH)
}

func blockRules() InstrumentRules {
	rules := standardBaseRules(SecurityBlock)
	rules.Kind = KindIndex
	rules.Quote.NoDepth = true
	// 类型 4 精确到手，类型 9 只精确到百手。
	rules.Day = KlineInfo{TypeKlineDay2, SharesPerLot}
	rules.Minute.VolumeScale = 0
	rules.IntradayFields.Volume = false
	rules.LongVolumeScale = 1
	return rules
}

func (sh) isStock(code string) bool { return len(code) == 6 && code[0] == '6' }

func (sh) isIndex(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:3] == "000" || code == "999999"
}

func (sh) isFund(code string) bool {
	if len(code) != 6 {
		return false
	}
	switch code[:2] {
	case "50", "51", "52", "53", "56", "58": //55不是
		return true
	}

	return false
}

// isBond 匹配沪市可转债号段 110、111、113、118。
func (sh) isBond(code string) bool {
	if len(code) != 6 {
		return false
	}
	return strings.HasPrefix(code, "110") ||
		strings.HasPrefix(code, "111") ||
		strings.HasPrefix(code, "113") ||
		strings.HasPrefix(code, "118")
}

// isBlock 匹配沪市板块指数，880xxx 为概念、风格、地区，881xxx 为行业。
func (sh) isBlock(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:3] == "880" || code[:3] == "881"
}

func init() { registerDomestic(sh{}) }
