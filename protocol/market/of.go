package market

type ofFund struct{ allCodes }

func (ofFund) Info() MarketSpec {
	def := exchangeDefs[ExchangeOF]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name,
		Route: RouteInfo{ID: MarketOF, Exchange: ExchangeOF, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (ofFund) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeOF, code, len(code.Symbol) == 6 && isDigits(code.Symbol))
}

func (ofFund) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeOF); err != nil {
		return InstrumentRules{}, err
	}
	// 开高低收来自估值日的单位净值，按报文原值读取，无成交量额和日内行情。
	rules := ExtendedRules(SecurityFund)
	rules.KlinePeriods = 1<<TypeKlineDay2 | 1<<TypeKlineWeek | 1<<TypeKlineMonth | 1<<TypeKlineQuarter | 1<<TypeKlineYear
	rules.RangePeriods = 0
	rules.IntradayFields = Fields{}
	return rules, nil
}

func init() { registerMarket(ofFund{}) }
