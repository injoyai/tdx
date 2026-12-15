package market

import "strings"

const (
	MarketSZ   ID       = "sz"
	ExchangeSZ Exchange = 0
)

var szProducts = productRules{
	{ExchangeSZ, sz{}.isFund, fundRules()},
	{ExchangeSZ, sz{}.isIndex, indexRules()},
	{ExchangeSZ, sz{}.isBond, bondRules()},
	{ExchangeSZ, sz{}.isStock, stockRules()},
}

type sz struct{}

var _ Market = sz{}

func (sz) Info() MarketInfo {
	return MarketInfo{
		Prefix: "sz", Name: "深圳", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Products: szProducts.info(),
		Routes: []RouteInfo{{
			ID: MarketSZ, Exchange: ExchangeSZ, Name: "深圳", Protocol: ProtocolStandard,
			CodeSource: CodeListStandard, Session: DomesticSession,
		}},
	}
}

func (sz) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeSZ, code, len(code.Symbol) == 6 && isDigits(code.Symbol))
}

func (sz) Rules(i Instrument) (InstrumentRules, error) {
	return szProducts.domesticRules(i, ExchangeSZ)
}

func (sz) isStock(code string) bool {
	return len(code) == 6 && (code[0] == '0' || code[:2] == "30")
}

func (sz) isIndex(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:3] == "399"
}

func (sz) isFund(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:2] == "15" || code[:2] == "16"
}

// isBond 匹配深市可转债号段 123、125、126、127、128。
func (sz) isBond(code string) bool {
	if len(code) != 6 {
		return false
	}
	return strings.HasPrefix(code, "123") ||
		strings.HasPrefix(code, "125") ||
		strings.HasPrefix(code, "126") ||
		strings.HasPrefix(code, "127") ||
		strings.HasPrefix(code, "128")
}

func init() { registerDomestic(sz{}) }
