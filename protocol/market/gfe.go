package market

const MarketGFE ID = "gfe"

func init() {
	registerMarket(future{id: MarketGFE, exchange: ExchangeGFE})
}
