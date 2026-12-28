package market

const MarketDCE ID = "dce"

func init() {
	registerMarket(future{id: MarketDCE, exchange: ExchangeDCE})
}
