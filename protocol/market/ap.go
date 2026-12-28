package market

import "strings"

type apStock struct{ allCodes }

func (apStock) Info() MarketSpec {
	def := exchangeDefs[ExchangeAP]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Hong_Kong", CloseTime: "18:30",
		Route: RouteInfo{
			ID: MarketAP, Exchange: ExchangeAP, Name: def.name,
			Protocol: ProtocolExtended, CodeSource: CodeListExtended, QuoteListCategory: 2,
		},
	}
}

func (apStock) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	// 同一新股在富途和辉立独立成交，发包和存储都须保留券商后缀。
	code.Symbol = strings.ToUpper(code.Symbol)
	s := code.Symbol
	return validateInstrument(ExchangeAP, code, len(s) == 6 && isHKCode(s[:5]) && (s[5] == 'F' || s[5] == 'H'))
}

func (apStock) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeAP); err != nil {
		return InstrumentRules{}, err
	}
	// 日线、分钟线、报价、分时和分笔按股计，周线及以上按百股计。
	rules := equityRules(SecurityStock, 1, SharesPerLot)
	rules.RangePeriods = 0
	return rules, nil
}

func init() { registerMarket(apStock{}) }
