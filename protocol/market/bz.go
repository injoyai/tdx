package market

import "strings"

type bzIndex struct{ allCodes }

func (bzIndex) Info() MarketSpec {
	def := exchangeDefs[ExchangeBZ]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:00",
		Route: RouteInfo{ID: MarketBZ, Exchange: ExchangeBZ, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (bzIndex) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	code.Symbol = strings.ToUpper(code.Symbol)
	// 华证名录含六位数字代码和以 T 开头的全收益指数。
	valid := len(code.Symbol) == 6 && (isDigits(code.Symbol) || code.Symbol[0] == 'T' && isDigits(code.Symbol[1:]))
	return validateInstrument(ExchangeBZ, code, valid)
}

func (bzIndex) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeBZ); err != nil {
		return InstrumentRules{}, err
	}
	rules := ExtendedRules(SecurityIndex)
	fields := Fields{Price: true, Volume: true, Amount: true}
	rules.DayFields, rules.IntradayFields, rules.LongFields = fields, fields, fields
	// 日内和日线的量槽以百万股计，周线及以上以亿股计。各周期金额槽均以百万计。
	const million = 1_000_000
	rules.Day.VolumeScale, rules.Minute.VolumeScale, rules.LongVolumeScale = million, million, 100_000_000
	rules.DayAmountScale, rules.MinuteAmountScale = million, million
	rules.LongAmountScale, rules.RangeAmountScale = million, million
	// 统一接口未开放报价、分时和分笔，底层解码保留原始数量。
	rules.Quote.Fields.Volume, rules.Quote.VolumeScale = true, 1
	rules.TimeShare.Fields.Volume, rules.TimeShare.VolumeScale = true, 1
	rules.Trade.Fields.Volume, rules.Trade.VolumeScale = true, 1
	return rules, nil
}

func init() { registerMarket(bzIndex{}) }
