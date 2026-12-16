package market

const (
	MarketGFE   ID       = "gfe"
	ExchangeGFE Exchange = 66
)

func init() {
	registerMarket(future{id: MarketGFE, exchange: ExchangeGFE, name: "广州期货"})
}
