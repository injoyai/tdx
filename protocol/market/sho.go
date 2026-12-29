package market

type shoOption struct{ allCodes }

func (shoOption) Info() MarketSpec {
	def := exchangeDefs[ExchangeSHO]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:00",
		Route: RouteInfo{ID: MarketSHO, Exchange: ExchangeSHO, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (shoOption) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	// 名录的 Code 是合约编码，Name 是含标的、方向和行权价的交易代码。
	s := code.Symbol
	return validateInstrument(ExchangeSHO, code, len(s) == 8 && s[0] == '1' && isDigits(s))
}

func (shoOption) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeSHO); err != nil {
		return InstrumentRules{}, err
	}
	rules := ExtendedRules(SecurityOther)
	// 持仓槽保留原值。分钟和日线以张计，周线及以上以百张计。
	fields := Fields{Price: true, Volume: true}
	rules.DayFields, rules.IntradayFields, rules.LongFields = fields, fields, fields
	rules.Day.VolumeScale, rules.Minute.VolumeScale, rules.LongVolumeScale = 1, 1, 100
	// 统一接口未开放报价、分时和分笔，底层直接解码仍须保留报文张数。
	rules.Quote.Fields.Volume, rules.Quote.VolumeScale = true, 1
	rules.TimeShare.Fields.Volume, rules.TimeShare.VolumeScale = true, 1
	rules.Trade.Fields.Volume, rules.Trade.VolumeScale = true, 1
	rules.Trade.Nature = TradeFutures
	return rules, nil
}

func init() { registerMarket(shoOption{}) }
