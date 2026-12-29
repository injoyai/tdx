package market

import "regexp"

type taFund struct{}

func (taFund) Info() MarketSpec {
	def := exchangeDefs[ExchangeTA]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name,
		Route: RouteInfo{ID: MarketTA, Exchange: ExchangeTA, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (m taFund) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeTA, code, m.Match(code.Symbol))
}

// 名录还包含纯数字代码和带字母后缀的份额，单位净值规则只覆盖 S 开头、数字结尾的这一类。
var taSymbol = regexp.MustCompile(`^S[A-Z]{0,3}[0-9]+$`)

func (taFund) Match(code string) bool {
	return len(code) == 6 && taSymbol.MatchString(code)
}

func (taFund) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeTA); err != nil {
		return InstrumentRules{}, err
	}
	// 日线四价均为单位净值，长周期取首、最高、最低和末次净值。
	rules := ExtendedRules(SecurityFund)
	rules.KlinePeriods = 1<<TypeKlineDay2 | 1<<TypeKlineWeek | 1<<TypeKlineMonth | 1<<TypeKlineQuarter | 1<<TypeKlineYear
	rules.RangePeriods = 0
	rules.IntradayFields = Fields{}
	return rules, nil
}

func init() { registerMarket(taFund{}) }
