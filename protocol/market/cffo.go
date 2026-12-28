package market

import "regexp"

type cffoOption struct{ allCodes }

func (cffoOption) Info() MarketSpec {
	def := exchangeDefs[ExchangeCFFO]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:00",
		Route: RouteInfo{ID: MarketCFFO, Exchange: ExchangeCFFO, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

// 名录的 Code 是八位查询编码，Name 才是带行权价的交易所合约名。
var cffoSymbol = regexp.MustCompile(`^[HIM]O[0-9A-Z]{6}$`)

func (cffoOption) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeCFFO, code, cffoSymbol.MatchString(code.Symbol))
}

func (cffoOption) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeCFFO); err != nil {
		return InstrumentRules{}, err
	}
	rules := ExtendedRules(SecurityOther)
	// 日线与末分钟的持仓可能不同，分别保留原值，不作成交额。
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

func init() { registerMarket(cffoOption{}) }
