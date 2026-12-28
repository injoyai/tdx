package market

const MarketBJ ID = "bj"

type bj struct{ domestic }

func (bj) Info() MarketSpec {
	def := exchangeDefs[ExchangeBJ]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Route: RouteInfo{
			ID: MarketBJ, Exchange: ExchangeBJ, Name: def.name, Protocol: ProtocolStandard,
			CodeSource: CodeListZHBReport,
			// 标准协议不支持北交所代码分页，改取 zhb.zip 中的北交所名录。
			Report:  &CodeReport{Member: "tdxbjmore.cfg", Parser: ReportTdxBjMore},
			Session: DomesticSession,
		},
	}
}

type bjIndex struct{ bj }

func (bjIndex) Match(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:3] == "899"
}

func (bjIndex) Rules(Instrument) (InstrumentRules, error) {
	return IndexRules().withLunchFix(), nil
}

type bjStock struct{ bj }

func (bjStock) Match(code string) bool { return len(code) == 6 && code[:2] == "92" }

func (bjStock) Rules(Instrument) (InstrumentRules, error) {
	return StockRules().withLunchFix(), nil
}

func init() {
	registerMarket(bjIndex{}, bjStock{})
	if err := MarketBJ.Use(CompactCode); err != nil {
		panic(err)
	}
	if err := ID("bj/stock").Use(BareStock); err != nil {
		panic(err)
	}

	// 通达信没有单独的北交所指数名录接口，tdxbjmore.cfg 也未完整收录指数。
	// 默认名录和应用导入走同一入口，报表已有的记录优先。
	if err := ID("bj/index").Use(WithCodes([]CodeEntry{
		{Code: "899050", Name: "北证50"},
		{Code: "899601", Name: "北证专精特新"},
	})); err != nil {
		panic(err)
	}
}
