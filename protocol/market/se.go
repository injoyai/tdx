package market

import "strings"

// 同一名录混有股票、基金和权证，代码不用于推断品类。
type seOther struct{ allCodes }

func (seOther) Info() MarketSpec {
	def := exchangeDefs[ExchangeSE]
	return MarketSpec{
		// 17:00 是常规盘末根标签，仍可能包含之后的成交。
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Singapore", CloseTime: "17:00",
		Route: RouteInfo{
			ID: MarketSE, Exchange: ExchangeSE, Name: def.name,
			Protocol: ProtocolExtended, CodeSource: CodeListExtended,
		},
	}
}

func (seOther) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, _, valid := symbolParts(code.Symbol, "")
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeSE, code, valid && letter)
}

func (seOther) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeSE); err != nil {
		return InstrumentRules{}, err
	}
	// 日线和分钟线按股或份计，周线及以上的数量槽以百为单位。
	rules := quantityRules(SecurityOther, 1, 100)
	// 日线及以上的金额为原币种。部分分钟的量额比超出高低价区间。
	rules.DayFields.Amount, rules.LongFields.Amount = true, true
	rules.DayAmountScale, rules.LongAmountScale = 1, 1
	// 只开放 K 线，底层报价、分时和分笔保留报文数量。
	rules.Quote = QuoteRule{Fields: Fields{Volume: true}, VolumeScale: 1}
	rules.TimeShare = TickRule{Fields: Fields{Volume: true}, VolumeScale: 1}
	rules.Trade = rules.TimeShare
	return rules, nil
}

func init() { registerMarket(seOther{}) }
