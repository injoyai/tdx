package market

type tbFund struct{}

func (tbFund) Info() MarketSpec {
	def := exchangeDefs[ExchangeTB]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name,
		Route: RouteInfo{ID: MarketTB, Exchange: ExchangeTB, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (m tbFund) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeTB, code, m.Match(code.Symbol))
}

func (tbFund) Match(code string) bool {
	// 扩展名录也包含字母数字代码，单位净值规则只用于六位数字代码。
	return len(code) == 6 && isDigits(code)
}

func (tbFund) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeTB); err != nil {
		return InstrumentRules{}, err
	}
	// 日线四价均为当日单位净值，长周期取首、最高、最低和末次净值。
	rules := ExtendedRules(SecurityFund)
	rules.KlinePeriods = 1<<TypeKlineDay2 | 1<<TypeKlineWeek | 1<<TypeKlineMonth | 1<<TypeKlineQuarter | 1<<TypeKlineYear
	rules.RangePeriods = 0
	rules.IntradayFields = Fields{}
	return rules, nil
}

func init() { registerMarket(tbFund{}) }
