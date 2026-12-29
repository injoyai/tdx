package market

import "strings"

type fx struct{ allCodes }

func (fx) Info() MarketSpec {
	def := exchangeDefs[ExchangeFX]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name,
		Route: RouteInfo{ID: MarketFX, Exchange: ExchangeFX, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (fx) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	_, digit, valid := symbolParts(code.Symbol, "")
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeFX, code, valid && !digit && len(code.Symbol) == 6)
}

func (fx) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeFX); err != nil {
		return InstrumentRules{}, err
	}
	// 保留名录中的报价方向和单位。午夜后的分钟线仍使用同一交易日期。
	rules := ExtendedRules(SecurityOther)
	rules.MinuteClockWrap = true
	rules.Quote = QuoteRule{Supported: true, Fields: Fields{Price: true}}
	return rules, nil
}

func init() { registerMarket(fx{}) }
