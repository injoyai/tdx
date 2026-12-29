package market

type tcFund struct{}

func (tcFund) Info() MarketSpec {
	def := exchangeDefs[ExchangeTC]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name,
		Route: RouteInfo{ID: MarketTC, Exchange: ExchangeTC, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (m tcFund) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeTC, code, m.Match(code.Symbol))
}

func (tcFund) Match(code string) bool {
	// 同市场含字母的产品没有可核实的七日年化收益率口径。
	return len(code) == 6 && isDigits(code)
}

func (tcFund) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeTC); err != nil {
		return InstrumentRules{}, err
	}
	// 七日年化收益率按百分数原值返回，日线包含周末。
	rules := ExtendedRules(SecurityFund)
	rules.KlinePeriods = 1<<TypeKlineDay2 | 1<<TypeKlineWeek | 1<<TypeKlineMonth | 1<<TypeKlineQuarter | 1<<TypeKlineYear
	rules.RangePeriods = 0
	rules.IntradayFields = Fields{}
	return rules, nil
}

func init() { registerMarket(tcFund{}) }
