package market

const MarketQHZ ID = "qhz"

type qhzIndex struct{ allCodes }

func (qhzIndex) Info() MarketSpec {
	def := exchangeDefs[ExchangeQHZ]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Route: RouteInfo{ID: MarketQHZ, Exchange: ExchangeQHZ, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended, QuoteListCategory: 3},
	}
}

func (qhzIndex) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, _, valid := symbolParts(code.Symbol, "")
	return validateInstrument(ExchangeQHZ, code, valid && letter)
}

func (qhzIndex) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeQHZ); err != nil {
		return InstrumentRules{}, err
	}
	// 期货类指数的夜盘、凌晨和日盘也可能共用源日期。
	rules := futuresRules(SecurityIndex)
	rules.Trade.PriceDivisor = 0
	rules.Trade.Fields.Price = false
	return rules, nil
}

func init() { registerMarket(qhzIndex{}) }
