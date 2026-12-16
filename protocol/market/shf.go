package market

const (
	MarketSHF   ID       = "shf"
	ExchangeSHF Exchange = 30
	ExchangeINE Exchange = ExchangeSHF // 上海能源与上期所共用协议编号
)

func init() {
	registerMarket(future{id: MarketSHF, exchange: ExchangeSHF, name: "上海期货"})
}
