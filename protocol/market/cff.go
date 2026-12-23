package market

import "regexp"

const (
	MarketCFF   ID       = "cff"
	ExchangeCFF Exchange = 47
)

type cffIndex struct{ future }

// 股指现货用股指品种前缀加成分股数量，区别于合约的 YYMM 和连续代码的 L 序号。
var cffIndexCode = regexp.MustCompile(`(?i)^I[CFHM][1-9]0{1,3}$`)

func (cffIndex) Match(code string) bool { return cffIndexCode.MatchString(code) }

func (cffIndex) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeCFF); err != nil {
		return InstrumentRules{}, err
	}
	rules := futuresRules(SecurityIndex)
	rules.Quote.VolumeScale = SharesPerLot
	rules.Quote.NoDepth = true
	return rules, nil
}

// 只有协议市场号、没有证券代码时沿用合约默认规则。
func (cffIndex) defaults() routeDefaults {
	return routeDefaults{unclassified: func() InstrumentRules { return futuresRules(SecurityFuture) }}
}

func init() {
	f := future{id: MarketCFF, exchange: ExchangeCFF, name: "中金期货", quoteListCategory: 3}
	registerMarket(cffIndex{f}, f)
}
