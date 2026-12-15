package market

const (
	MarketDCE   ID       = "dce"
	ExchangeDCE Exchange = 29
)

type dceFuture struct{ allCodes }

func (dceFuture) Info() MarketSpec {
	return MarketSpec{
		Prefix: "dce", Name: "大连期货", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Route: RouteInfo{ID: MarketDCE, Exchange: ExchangeDCE, Name: "大连期货", Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (dceFuture) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, digit, valid := symbolParts(code.Symbol, "")
	return validateInstrument(ExchangeDCE, code, valid && letter && digit)
}

func (dceFuture) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeDCE); err != nil {
		return InstrumentRules{}, err
	}
	return futuresRules(SecurityFuture), nil
}

func init() { registerMarket(dceFuture{}) }
