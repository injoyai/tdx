package market

const MarketSHF ID = "shf"

func init() {
	registerMarket(future{id: MarketSHF, exchange: ExchangeSHF})
}
