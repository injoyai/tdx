package market

const (
	MarketCZC   ID       = "czc"
	ExchangeCZC Exchange = 28
)

type czcFuture struct{ allCodes }

func (czcFuture) Info() MarketSpec {
	return MarketSpec{
		Prefix: "czc", Name: "郑州期货", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Route: RouteInfo{ID: MarketCZC, Exchange: ExchangeCZC, Name: "郑州期货", Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (czcFuture) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, digit, valid := symbolParts(code.Symbol, "")
	return validateInstrument(ExchangeCZC, code, valid && letter && digit)
}

func (czcFuture) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeCZC); err != nil {
		return InstrumentRules{}, err
	}
	return futuresRules(SecurityFuture), nil
}

func init() { registerMarket(czcFuture{}) }
