package market

import "strings"

type deStock struct{ allCodes }

func (deStock) Info() MarketSpec {
	def := exchangeDefs[ExchangeDE]
	return MarketSpec{
		// 17:30 是常规盘末根标签，盘后成交仍可更新该记录。
		Prefix: def.prefix, Name: def.name, TimeZone: "Europe/Berlin", CloseTime: "17:30",
		SourceTimeZone: "Asia/Shanghai",
		Route: RouteInfo{
			ID: MarketDE, Exchange: ExchangeDE, Name: def.name,
			Protocol: ProtocolExtended, CodeSource: CodeListExtended,
		},
	}
}

func (deStock) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, _, valid := symbolParts(code.Symbol, "")
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeDE, code, valid && letter)
}

func (deStock) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeDE); err != nil {
		return InstrumentRules{}, err
	}
	// 日线和分钟线按股计，周线及以上按百股计。
	rules := quantityRules(SecurityStock, 1, SharesPerLot)
	// 只开放 K 线，底层报价、分时和分笔保留报文数量。
	rules.Quote = QuoteRule{Fields: Fields{Volume: true}, VolumeScale: 1}
	rules.TimeShare = TickRule{Fields: Fields{Volume: true}, VolumeScale: 1}
	rules.Trade = rules.TimeShare
	return rules, nil
}

func init() { registerMarket(deStock{}) }
