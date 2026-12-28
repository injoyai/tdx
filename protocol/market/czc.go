package market

const MarketCZC ID = "czc"

func init() {
	registerMarket(future{id: MarketCZC, exchange: ExchangeCZC})
}
