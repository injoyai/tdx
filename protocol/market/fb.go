package market

type fbFund struct{ allCodes }

func (fbFund) Info() MarketSpec {
	def := exchangeDefs[ExchangeFB]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name,
		Route: RouteInfo{ID: MarketFB, Exchange: ExchangeFB, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (fbFund) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeFB, code, len(code.Symbol) == 6 && isDigits(code.Symbol))
}

func (fbFund) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeFB); err != nil {
		return InstrumentRules{}, err
	}
	// 七日年化收益率按百分数原值返回，1.275 表示 1.275%。日线包含周末。
	rules := ExtendedRules(SecurityFund)
	rules.KlinePeriods = 1<<TypeKlineDay2 | 1<<TypeKlineWeek | 1<<TypeKlineMonth | 1<<TypeKlineQuarter | 1<<TypeKlineYear
	rules.RangePeriods = 0
	rules.IntradayFields = Fields{}
	return rules, nil
}

func init() { registerMarket(fbFund{}) }
