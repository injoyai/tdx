package market

const (
	MarketCFF   ID       = "cff"
	ExchangeCFF Exchange = 47
)

func init() {
	registerMarket(future{id: MarketCFF, exchange: ExchangeCFF, name: "中金期货", quoteListCategory: 3})
}
