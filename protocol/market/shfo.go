package market

import "regexp"

type shfoOption struct{ allCodes }

func (shfoOption) Info() MarketSpec {
	def := exchangeDefs[ExchangeSHFO]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:00",
		Route: RouteInfo{ID: MarketSHFO, Exchange: ExchangeSHFO, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

// 名录的 Code 由两位品种简称和六位编码组成，带行权价的合约名在 Name 中。
var shfoSymbol = regexp.MustCompile(`^[A-Z]{2}[0-9A-Z]{6}$`)

func (shfoOption) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeSHFO, code, shfoSymbol.MatchString(code.Symbol))
}

func (shfoOption) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeSHFO); err != nil {
		return InstrumentRules{}, err
	}
	rules := ExtendedRules(SecurityOther)
	// 夜盘和日盘共用交易日期，跨午夜时仍按报文顺序返回。
	rules.MinuteClockWrap = true
	// 持仓槽不作成交额。分钟和日线以手计，周线及以上以百手计。
	fields := Fields{Price: true, Volume: true}
	rules.DayFields, rules.IntradayFields, rules.LongFields = fields, fields, fields
	rules.Day.VolumeScale, rules.Minute.VolumeScale, rules.LongVolumeScale = 1, 1, 100
	// 统一接口未开放报价、分时和分笔，底层解码保留原有数量与方向。
	rules.Quote.Fields.Volume, rules.Quote.VolumeScale = true, 1
	rules.TimeShare.Fields.Volume, rules.TimeShare.VolumeScale = true, 1
	rules.Trade.Fields.Volume, rules.Trade.VolumeScale = true, 1
	rules.Trade.Nature = TradeFutures
	return rules, nil
}

func init() { registerMarket(shfoOption{}) }
