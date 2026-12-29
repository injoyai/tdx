package market

import "strings"

type hg struct{ allCodes }

func (hg) Info() MarketSpec {
	def := exchangeDefs[ExchangeHG]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name,
		Route: RouteInfo{ID: MarketHG, Exchange: ExchangeHG, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (hg) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	_, _, valid := symbolParts(code.Symbol, "_-")
	valid = valid && len(code.Symbol) >= 3 && code.Symbol[1] == '_' && isDigits(code.Symbol[:1])
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeHG, code, valid)
}

func (hg) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeHG); err != nil {
		return InstrumentRules{}, err
	}
	// 日线以观测日期记录指标原值。月线和季线可能把不同年份的观测值合并到一根。
	rules := ExtendedRules(SecurityOther)
	rules.KlinePeriods = 1<<TypeKlineDay2 | 1<<TypeKlineWeek | 1<<TypeKlineYear
	rules.RangePeriods = 0
	rules.IntradayFields = Fields{}
	return rules, nil
}

func init() { registerMarket(hg{}) }
