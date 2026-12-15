package market

const (
	MarketCFF   ID       = "cff"
	ExchangeCFF Exchange = 47
)

type cffFuture struct{ allCodes }

func (cffFuture) Info() MarketSpec {
	return MarketSpec{
		Prefix: "cff", Name: "中金期货", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Route: RouteInfo{ID: MarketCFF, Exchange: ExchangeCFF, Name: "中金期货", Protocol: ProtocolExtended, CodeSource: CodeListExtended, QuoteListCategory: 3},
	}
}

func (cffFuture) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, digit, valid := symbolParts(code.Symbol, "")
	return validateInstrument(ExchangeCFF, code, valid && letter && digit)
}

func (cffFuture) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeCFF); err != nil {
		return InstrumentRules{}, err
	}
	return futuresRules(SecurityFuture), nil
}

func init() { registerMarket(cffFuture{}) }
