package market

const (
	MarketSHF   ID       = "shf"
	ExchangeSHF Exchange = 30
	ExchangeINE Exchange = ExchangeSHF // 上海能源与上期所共用协议编号
)

type shfFuture struct{ allCodes }

func (shfFuture) Info() MarketSpec {
	return MarketSpec{
		Prefix: "shf", Name: "上海期货", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Route: RouteInfo{ID: MarketSHF, Exchange: ExchangeSHF, Name: "上海期货", Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (shfFuture) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, digit, valid := symbolParts(code.Symbol, "")
	return validateInstrument(ExchangeSHF, code, valid && letter && digit)
}

func (shfFuture) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeSHF); err != nil {
		return InstrumentRules{}, err
	}
	return futuresRules(SecurityFuture), nil
}

func init() { registerMarket(shfFuture{}) }
