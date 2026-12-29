package market

import "strings"

type fe struct{ allCodes }

func (fe) Info() MarketSpec {
	def := exchangeDefs[ExchangeFE]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name,
		Route: RouteInfo{ID: MarketFE, Exchange: ExchangeFE, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (fe) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	_, digit, valid := symbolParts(code.Symbol, "")
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeFE, code, valid && !digit && len(code.Symbol) == 6)
}

func (fe) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeFE); err != nil {
		return InstrumentRules{}, err
	}
	rules := ExtendedRules(SecurityOther)
	// 午夜后仍沿用同一交易日期，合页时按报文顺序保留分钟线。
	rules.MinuteClockWrap = true
	rules.Quote = QuoteRule{Supported: true, Fields: Fields{Price: true}}
	return rules, nil
}

func init() { registerMarket(fe{}) }
