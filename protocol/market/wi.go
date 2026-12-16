package market

import "strings"

const (
	MarketInternationalIndex ID       = "global/index"
	ExchangeWI               Exchange = 12
)

type wiIndex struct{ allCodes }

func (wiIndex) Info() MarketSpec {
	return MarketSpec{
		Prefix: "wi", Name: "国际指数",
		Route: RouteInfo{ID: MarketInternationalIndex, Exchange: ExchangeWI, Name: "国际指数", Protocol: ProtocolExtended, CodeSource: CodeListExtended},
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
