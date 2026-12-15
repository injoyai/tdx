package market

import (
	"regexp"
	"strings"
)

const (
	MarketUS   ID       = "us/stock"
	ExchangeUS Exchange = 74
)

var usProducts = productRules{{ExchangeUS, nil, usRules()}}

type us struct{}

var _ Market = us{}

func (us) Info() MarketInfo {
	return MarketInfo{
		Prefix: "us", Name: "美国股票", TimeZone: "America/New_York", CloseTime: "20:00",
		Products: usProducts.info(),
		Routes:   []RouteInfo{{ID: MarketUS, Exchange: ExchangeUS, Name: "美国股票", Protocol: ProtocolExtended, CodeSource: CodeListExtended}},
	}
}

// 市场 74 的品种名录还使用符号后缀。保留原符号发包，不将其解释为品种类别。
var usSuffixedSymbol = regexp.MustCompile(`^[A-Za-z]+(\+[A-Za-z-]?|\^-?|=|-)$`)

func (us) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, _, valid := symbolParts(code.Symbol, ".-")
	accepted := valid && letter || len(code.Symbol) <= 9 && usSuffixedSymbol.MatchString(code.Symbol)
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeUS, code, accepted)
}

func (us) Rules(i Instrument) (InstrumentRules, error) {
	return usProducts.rules(i)
}

func usRules() InstrumentRules {
	rules := equityRules(SecurityOther, 1, 100)
	rules.minuteClockWrap = true
	rules.Quote.NoDepth = true
	return rules
}

func init() { registerMarket(us{}) }
