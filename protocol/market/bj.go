package market

const (
	MarketBJ   ID       = "bj"
	ExchangeBJ Exchange = 2
)

var bjProducts = productRules{
	{ExchangeBJ, bj{}.isIndex, indexRules()},
	{ExchangeBJ, bj{}.isStock, stockRules()},
}

type bj struct{}

var _ Market = bj{}

func (bj) Info() MarketInfo {
	return MarketInfo{
		Prefix: "bj", Name: "北京", TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Products: bjProducts.info(),
		Routes: []RouteInfo{{
			ID: MarketBJ, Exchange: ExchangeBJ, Name: "北京", Protocol: ProtocolStandard,
			CodeSource: CodeListZHBReport,
			// 标准协议不支持北交所代码分页，改取 zhb.zip 中的北交所名录。
			Report:  &CodeReport{Member: "tdxbjmore.cfg", Parser: ReportTdxBjMore},
			Session: DomesticSession,
		}},
	}
}

func (bj) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeBJ, code, len(code.Symbol) == 6 && isDigits(code.Symbol))
}

func (bj) Rules(i Instrument) (InstrumentRules, error) {
	return bjProducts.domesticRules(i, ExchangeBJ)
}

func (bj) isStock(code string) bool { return len(code) == 6 && code[:2] == "92" }

func (bj) isIndex(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:3] == "899"
}

func init() {
	registerDomestic(bj{})
	// 通达信没有单独的北交所指数名录接口，tdxbjmore.cfg 也未完整收录指数。
	// 默认名录和应用导入走同一入口，报表已有的记录优先。
	if err := ID("bj/index").Use(WithCodes([]CodeEntry{
		{Code: "899050", Name: "北证50"},
		{Code: "899601", Name: "北证专精特新"},
	})); err != nil {
		panic(err)
	}
}
