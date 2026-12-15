package market

const (
	MarketCFF   ID       = "cff"
	ExchangeCFF Exchange = 47
)

var cffProducts = productRules{{ExchangeCFF, nil, futuresRules(SecurityFuture)}}

type cff struct{}

var _ Market = cff{}

func (cff) Info() MarketInfo {
	return MarketInfo{
		Prefix: "cff", Name: "中金期货", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Products: cffProducts.info(),
		Routes:   []RouteInfo{{ID: MarketCFF, Exchange: ExchangeCFF, Name: "中金期货", Protocol: ProtocolExtended, CodeSource: CodeListExtended, QuoteListCategory: 3}},
	}
}

func (cff) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, digit, valid := symbolParts(code.Symbol, "")
	return validateInstrument(ExchangeCFF, code, valid && letter && digit)
}

func (cff) Rules(i Instrument) (InstrumentRules, error) {
	return cffProducts.rules(i)
}

func init() { registerMarket(cff{}) }
