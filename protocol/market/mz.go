package market

type mzIndex struct{}

func (mzIndex) Info() MarketSpec {
	def := exchangeDefs[ExchangeMZ]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name,
		Route: RouteInfo{ID: MarketMZ, Exchange: ExchangeMZ, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (m mzIndex) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeMZ, code, m.Match(code.Symbol))
}

func (mzIndex) Match(code string) bool {
	// 六位数字是中证商品指数代码。名录中的字母代码存在重码，不能套用这组规则。
	return len(code) == 6 && isDigits(code)
}

func (mzIndex) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeMZ); err != nil {
		return InstrumentRules{}, err
	}
	// 四价按指数点位原值返回，收盘槽对应收盘点位。
	rules := ExtendedRules(SecurityIndex)
	rules.KlinePeriods = 1<<TypeKlineDay2 | 1<<TypeKlineWeek | 1<<TypeKlineMonth | 1<<TypeKlineQuarter | 1<<TypeKlineYear
	rules.RangePeriods = 0
	rules.IntradayFields = Fields{}
	return rules, nil
}

func init() { registerMarket(mzIndex{}) }
