package market

import "regexp"

type sgeMetal struct{ allCodes }

func (sgeMetal) Info() MarketSpec {
	def := exchangeDefs[ExchangeSGE]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Route: RouteInfo{ID: MarketSGE, Exchange: ExchangeSGE, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

// 合约代码区分大小写，纯度的小数点和延期合约的括号、加号均参与发包。
var sgeSymbol = regexp.MustCompile(`^((i?Au|Ag|Pt)[0-9]{2}\.[0-9]{1,2}|(Au|PGC)[0-9]{1,3}g|(m?Au|Ag)\(T\+D\)|NYAuTN[0-9]{2})$`)

func (sgeMetal) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeSGE, code, sgeSymbol.MatchString(code.Symbol))
}

func (sgeMetal) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeSGE); err != nil {
		return InstrumentRules{}, err
	}
	// 日结名录同时包含现货和延期合约。成交量按千克返回，长周期量槽以百千克计。
	rules := ExtendedRules(SecurityOther)
	rules.KlinePeriods = 1<<TypeKlineDay2 | 1<<TypeKlineWeek | 1<<TypeKlineMonth | 1<<TypeKlineQuarter | 1<<TypeKlineYear
	rules.RangePeriods = 0
	rules.IntradayFields = Fields{}
	rules.DayFields = Fields{Price: true, Volume: true, Amount: true}
	rules.LongFields = rules.DayFields
	rules.Day.VolumeScale, rules.LongVolumeScale = 1, 100
	rules.DayAmountScale, rules.LongAmountScale = 1, 1
	return rules, nil
}

func init() { registerMarket(sgeMetal{}) }
