package market

import (
	"regexp"
	"strings"
)

const MarketUS ID = "us/stock"

type usOther struct{ allCodes }

func (usOther) Info() MarketSpec {
	def := exchangeDefs[ExchangeUS]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "America/New_York", CloseTime: "20:00",
		SourceTimeZone: "Asia/Shanghai",
		Route:          RouteInfo{ID: MarketUS, Exchange: ExchangeUS, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

// 市场 74 的品种名录还使用符号后缀。保留原符号发包，不将其解释为品种类别。
var usSuffixedSymbol = regexp.MustCompile(`^[A-Za-z]+(\+[A-Za-z-]?|\^-?|=|-)$`)

func (usOther) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, _, valid := symbolParts(code.Symbol, ".-")
	accepted := valid && letter || len(code.Symbol) <= 9 && usSuffixedSymbol.MatchString(code.Symbol)
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeUS, code, accepted)
}

func (usOther) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeUS); err != nil {
		return InstrumentRules{}, err
	}
	rules := equityRules(SecurityOther, 1, 100)
	rules.Quote.NoDepth = true
	return rules, nil
}

func init() { registerMarket(usOther{}) }
