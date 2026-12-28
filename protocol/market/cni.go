package market

import "strings"

const MarketCNI ID = "cni"

type cniIndex struct{ allCodes }

func (cniIndex) Info() MarketSpec {
	// 同一路由还包含覆盖港股的指数，日内报文可到北京时间 16:00。
	def := exchangeDefs[ExchangeCNI]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "16:00",
		Route: RouteInfo{ID: MarketCNI, Exchange: ExchangeCNI, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (cniIndex) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, _, valid := symbolParts(code.Symbol, "")
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeCNI, code, valid && (letter || len(code.Symbol) == 6 || len(code.Symbol) == 8))
}

func (cniIndex) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeCNI); err != nil {
		return InstrumentRules{}, err
	}
	rules := ExtendedRules(SecurityIndex)
	fields := Fields{Price: true, Volume: true, Amount: true}
	rules.DayFields, rules.IntradayFields, rules.LongFields = fields, fields, fields
	// 量槽在日内和日线以百万股计，周线及以上以亿股计。金额均以原币种的百万为单位。
	const million = 1_000_000
	rules.Day.VolumeScale, rules.Minute.VolumeScale, rules.LongVolumeScale = million, million, 100_000_000
	rules.DayAmountScale, rules.MinuteAmountScale = million, million
	rules.LongAmountScale, rules.RangeAmountScale = million, million
	return rules, nil
}

func init() { registerMarket(cniIndex{}) }
