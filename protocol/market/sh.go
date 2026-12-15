package market

const (
	MarketSH   ID       = "sh"
	ExchangeSH Exchange = 1
)

var shProducts = productRules{
	{ExchangeSH, isBlock, standardSecurityInfo(SecurityBlock)},
	{ExchangeSH, isSHETF, fundRules()},
	{ExchangeSH, isSHIndex, standardSecurityInfo(SecurityIndex)},
	{ExchangeSH, isSHBond, standardSecurityInfo(SecurityBond)},
	{ExchangeSH, sh{}.isStock, standardSecurityInfo(SecurityStock)},
}

type sh struct{}

var _ Market = sh{}

func (sh) Info() MarketInfo {
	return MarketInfo{
		Prefix: "sh", Name: "上海", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Products: shProducts.info(),
		Routes: []RouteInfo{{
			ID: MarketSH, Exchange: ExchangeSH, Name: "上海", Protocol: ProtocolStandard,
			CodeSource: CodeListStandard, DiscoverBlocks: true, Session: DomesticSession,
		}},
	}
}

func (sh) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeSH, code, len(code.Symbol) == 6 && isDigits(code.Symbol))
}

func (sh) Rules(i Instrument) (InstrumentRules, error) {
	return shProducts.domesticRules(i, ExchangeSH)
}

func (sh) isStock(code string) bool { return len(code) == 6 && code[0] == '6' }

func init() { registerDomestic(sh{}) }
