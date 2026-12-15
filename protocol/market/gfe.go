package market

const (
	MarketGFE   ID       = "gfe"
	ExchangeGFE Exchange = 66
)

type gfeFuture struct{ allCodes }

func (gfeFuture) Info() MarketSpec {
	return MarketSpec{
		Prefix: "gfe", Name: "广州期货", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Route: RouteInfo{ID: MarketGFE, Exchange: ExchangeGFE, Name: "广州期货", Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (gfeFuture) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, digit, valid := symbolParts(code.Symbol, "")
	return validateInstrument(ExchangeGFE, code, valid && letter && digit)
}

func (gfeFuture) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeGFE); err != nil {
		return InstrumentRules{}, err
	}
	return futuresRules(SecurityFuture), nil
}

func init() { registerMarket(gfeFuture{}) }
