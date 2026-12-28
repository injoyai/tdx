package market

type kgStock struct{ allCodes }

func (kgStock) Info() MarketSpec {
	def := exchangeDefs[ExchangeKG]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Hong_Kong", CloseTime: "16:10",
		Route: RouteInfo{
			ID: MarketKG, Exchange: ExchangeKG, Name: def.name,
			Protocol: ProtocolExtended, CodeSource: CodeListExtended, QuoteListCategory: 2,
		},
	}
}

func (kgStock) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeKG, code, isHKCode(code.Symbol))
}

func (kgStock) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeKG); err != nil {
		return InstrumentRules{}, err
	}
	// 创业板的日线和分钟线按股计，周、月、季、年线按百股计。
	rules := equityRules(SecurityStock, 1, SharesPerLot)
	rules.Trade.Nature = TradeHK
	return rules, nil
}

func init() { registerMarket(kgStock{}) }
