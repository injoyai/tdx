package market

const (
	MarketSZ   ID       = "sz"
	ExchangeSZ Exchange = 0
)

var szProducts = productRules{
	{ExchangeSZ, isSZETF, fundRules()},
	{ExchangeSZ, isSZIndex, standardSecurityInfo(SecurityIndex)},
	{ExchangeSZ, isSZBond, standardSecurityInfo(SecurityBond)},
	{ExchangeSZ, sz{}.isStock, standardSecurityInfo(SecurityStock)},
}

type sz struct{}

var _ Market = sz{}

func (sz) Info() MarketInfo {
	return MarketInfo{
		Prefix: "sz", Name: "深圳", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Products: szProducts.info(),
		Routes: []RouteInfo{{
			ID: MarketSZ, Exchange: ExchangeSZ, Name: "深圳", Protocol: ProtocolStandard,
			CodeSource: CodeListStandard, Session: DomesticSession,
		}},
	}
}

func (sz) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeSZ, code, len(code.Symbol) == 6 && isDigits(code.Symbol))
}

func (sz) Rules(i Instrument) (InstrumentRules, error) {
	return szProducts.domesticRules(i, ExchangeSZ)
}

func (sz) isStock(code string) bool {
	return len(code) == 6 && (code[0] == '0' || code[:2] == "30")
}

func init() { registerDomestic(sz{}) }
