package market

import "strings"

const MarketInternationalIndex ID = "global/index"

type wiIndex struct{ allCodes }

func (wiIndex) Info() MarketSpec {
	def := exchangeDefs[ExchangeWI]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name,
		Route: RouteInfo{ID: MarketInternationalIndex, Exchange: ExchangeWI, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (wiIndex) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, _, valid := symbolParts(code.Symbol, "._")
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeWI, code, valid && letter)
}

func (wiIndex) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeWI); err != nil {
		return InstrumentRules{}, err
	}
	// 部分国际指数同一源日期内跨午夜，保留报文交易顺序。
	rules := ExtendedRules(SecurityIndex)
	rules.MinuteClockWrap = true
	return rules, nil
}

func init() { registerMarket(wiIndex{}) }
