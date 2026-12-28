package market

import "strings"

const MarketCSI ID = "csi"

type csiIndex struct{ allCodes }

func (csiIndex) Info() MarketSpec {
	def := exchangeDefs[ExchangeCSI]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Route: RouteInfo{ID: MarketCSI, Exchange: ExchangeCSI, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (csiIndex) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	_, _, valid := symbolParts(code.Symbol, "")
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeCSI, code, valid && len(code.Symbol) >= 6 && len(code.Symbol) <= 9)
}

func (csiIndex) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeCSI); err != nil {
		return InstrumentRules{}, err
	}
	rules := ExtendedRules(SecurityIndex)
	// 市场 62 的日线和日内 K 线以百万股记录量，以百万元记录额。
	const million = 1_000_000
	fields := Fields{Price: true, Volume: true, Amount: true}
	rules.DayFields, rules.IntradayFields = fields, fields
	rules.Day.VolumeScale, rules.Minute.VolumeScale = million, million
	rules.DayAmountScale, rules.MinuteAmountScale, rules.RangeAmountScale = million, million, million
	return rules, nil
}

func init() { registerMarket(csiIndex{}) }
