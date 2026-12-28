package market

type szoOption struct{ allCodes }

func (szoOption) Info() MarketSpec {
	def := exchangeDefs[ExchangeSZO]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:00",
		Route: RouteInfo{ID: MarketSZO, Exchange: ExchangeSZO, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (szoOption) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	// 深交所分别为 ETF 期权和个股期权分配八位合约编码。调整合约仍用名录的 Code 查询。
	s := code.Symbol
	valid := len(s) == 8 && isDigits(s) &&
		((s >= "90000001" && s <= "91999999") || (s >= "92000001" && s <= "99999999"))
	return validateInstrument(ExchangeSZO, code, valid)
}

func (szoOption) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeSZO); err != nil {
		return InstrumentRules{}, err
	}
	rules := ExtendedRules(SecurityOther)
	// 持仓槽不作成交额。分钟和日线以张计，周线及以上以百张计。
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

func init() { registerMarket(szoOption{}) }
