package market

type hbStock struct{ allCodes }

func (hbStock) Info() MarketSpec {
	def := exchangeDefs[ExchangeHB]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Hong_Kong", CloseTime: "16:10",
		Route: RouteInfo{
			ID: MarketHB, Exchange: ExchangeHB, Name: def.name,
			Protocol: ProtocolExtended, CodeSource: CodeListExtended, QuoteListCategory: 2,
		},
	}
}

func (hbStock) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeHB, code, len(code.Symbol) == 6 && isDigits(code.Symbol))
}

func (hbStock) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeHB); err != nil {
		return InstrumentRules{}, err
	}
	// 日线和日内 K 线按股计，周线及以上、报价、分时和分笔按百股计。
	rules := equityRules(SecurityStock, 1, SharesPerLot)
	rules.Quote.VolumeScale, rules.TimeShare.VolumeScale, rules.Trade.VolumeScale = SharesPerLot, SharesPerLot, SharesPerLot
	return rules, nil
}

func init() { registerMarket(hbStock{}) }
