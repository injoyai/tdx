package market

const (
	MarketCZC   ID       = "czc"
	ExchangeCZC Exchange = 28
)

func init() {
	registerMarket(future{id: MarketCZC, exchange: ExchangeCZC, name: "郑州期货"})
}
