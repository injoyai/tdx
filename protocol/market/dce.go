package market

const (
	MarketDCE   ID       = "dce"
	ExchangeDCE Exchange = 29
)

func init() {
	registerMarket(future{id: MarketDCE, exchange: ExchangeDCE, name: "大连期货"})
}
