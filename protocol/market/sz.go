package market

import "strings"

const MarketSZ ID = "sz"

type sz struct{ domestic }

func (sz) Info() MarketSpec {
	def := exchangeDefs[ExchangeSZ]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Route: RouteInfo{
			ID: MarketSZ, Exchange: ExchangeSZ, Name: def.name, Protocol: ProtocolStandard,
			CodeSource: CodeListStandard, Session: DomesticSession,
		},
	}
}

type szFund struct{ sz }

func (szFund) Match(code string) bool {
	if len(code) != 6 {
		return false
	}
	// 深交所不动产基金分两段分配，181000 不在其中。
	return code[:2] == "15" || code[:2] == "16" ||
		(code >= "180101" && code <= "180999") ||
		(code >= "181001" && code <= "181999")
}

func (szFund) Rules(Instrument) (InstrumentRules, error) {
	return domesticFundRules().withLunchFix(), nil
}

type szIndex struct{ sz }

func (szIndex) Match(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:3] == "399"
}

func (szIndex) Rules(Instrument) (InstrumentRules, error) {
	return IndexRules().withLunchFix(), nil
}

type szBond struct{ sz }

// Match 匹配深市可转债号段 123、125、126、127、128。
func (szBond) Match(code string) bool {
	if len(code) != 6 {
		return false
	}
	return strings.HasPrefix(code, "123") ||
		strings.HasPrefix(code, "125") ||
		strings.HasPrefix(code, "126") ||
		strings.HasPrefix(code, "127") ||
		strings.HasPrefix(code, "128")
}

func (szBond) Rules(Instrument) (InstrumentRules, error) {
	return BondRules().withLunchFix(), nil
}

type szStock struct{ sz }

func (szStock) Match(code string) bool {
	return len(code) == 6 && (code[0] == '0' || code[:2] == "30")
}

func (szStock) Rules(Instrument) (InstrumentRules, error) {
	return StockRules().withLunchFix(), nil
}

type szBShare struct{ sz }

func (szBShare) Match(code string) bool {
	return len(code) == 6 && strings.HasPrefix(code, "20")
}

func (szBShare) Rules(Instrument) (InstrumentRules, error) {
	return standardBaseRules(SecurityBShare).withLunchFix(), nil
}

func init() {
	registerMarket(szFund{}, szIndex{}, szBond{}, szStock{}, szBShare{})
	if err := MarketSZ.Use(CompactCode); err != nil {
		panic(err)
	}
	if err := ID("sz/stock").Use(BareStock); err != nil {
		panic(err)
	}
}
