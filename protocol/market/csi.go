package market

import "strings"

const (
	MarketCSI   ID       = "csi"
	ExchangeCSI Exchange = 62
)

var csiProducts = productRules{{ExchangeCSI, nil, csiIndexRules()}}

type csi struct{}

func (csi) Info() MarketInfo {
	return MarketInfo{
		Prefix: "csi", Name: "中证指数", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Products: csiProducts.info(),
		Routes:   []RouteInfo{{ID: MarketCSI, Exchange: ExchangeCSI, Name: "中证指数", Protocol: ProtocolExtended, CodeSource: CodeListExtended}},
	}
}

func (csi) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	_, _, valid := symbolParts(code.Symbol, "")
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeCSI, code, valid && len(code.Symbol) >= 6 && len(code.Symbol) <= 9)
}

func (csi) Rules(i Instrument) (InstrumentRules, error) {
	return csiProducts.rules(i)
}

func csiIndexRules() InstrumentRules {
	rules := ExtendedRules(SecurityIndex)
	// 市场 62 的日线和日内 K 线以百万股记录量，以百万元记录额。
	const million = 1_000_000
	fields := Fields{Price: true, Volume: true, Amount: true}
	rules.DayFields, rules.IntradayFields = fields, fields
	rules.Day.VolumeScale, rules.Minute.VolumeScale = million, million
	rules.DayAmountScale, rules.MinuteAmountScale, rules.RangeAmountScale = million, million, million
	return rules
}

func init() { registerMarket(csi{}) }
