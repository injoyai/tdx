package market

import "strings"

type tzIndex struct{}

func (tzIndex) Info() MarketSpec {
	def := exchangeDefs[ExchangeTZ]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:00",
		Route: RouteInfo{ID: MarketTZ, Exchange: ExchangeTZ, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (m tzIndex) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeTZ, code, m.Match(code.Symbol))
}

func (tzIndex) Match(code string) bool {
	// UV 加三位数字表示 ETF 期权认购成交量与认沽成交量之比。
	return len(code) == 5 && strings.HasPrefix(code, "UV") && isDigits(code[2:])
}

func (tzIndex) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeTZ); err != nil {
		return InstrumentRules{}, err
	}
	rules := ExtendedRules(SecurityIndex)
	fields := Fields{Price: true, Volume: true, Amount: true}
	rules.DayFields, rules.IntradayFields, rules.LongFields = fields, fields, fields
	// 成交量合计认购与认沽，日内和日线以万张计，周线及以上以百万张计。金额单位均为百万元。
	const million = 1_000_000
	rules.Day.VolumeScale, rules.Minute.VolumeScale, rules.LongVolumeScale = 10_000, 10_000, million
	rules.DayAmountScale, rules.MinuteAmountScale = million, million
	rules.LongAmountScale, rules.RangeAmountScale = million, million
	// 统一接口未开放报价、分时和分笔，底层解码保留原始数量。
	rules.Quote.Fields.Volume, rules.Quote.VolumeScale = true, 1
	rules.TimeShare.Fields.Volume, rules.TimeShare.VolumeScale = true, 1
	rules.Trade.Fields.Volume, rules.Trade.VolumeScale = true, 1
	return rules, nil
}

func init() { registerMarket(tzIndex{}) }
