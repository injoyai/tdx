package protocol

import "github.com/injoyai/tdx/v2/protocol/market"

type (
	Market           = market.Market
	MarketID         = market.ID
	RouteInfo        = market.RouteInfo
	ProductInfo      = market.ProductInfo
	CodeSource       = market.CodeSource
	CodeEntry        = market.CodeEntry
	MarketCode       = market.Code
	KlineAmount      = market.KlineAmount
	MarketInfo       = market.MarketInfo
	MarketSpec       = market.MarketSpec
	MarketDef        = market.Definition
	InstrumentRules  = market.InstrumentRules
	MarketMiddleware = market.Middleware
	KlineRule        = market.KlineRule
	KlineMode        = market.KlineMode
	TickRule         = market.TickRule
	TradeNature      = market.TradeNature
	QuoteRule        = market.QuoteRule
	Fields           = market.Fields
	Periods          = market.Periods
	MarketProtocol   = market.MarketProtocol
	KlineInfo        = market.KlineInfo
	Exchange         = market.Exchange
	Instrument       = market.Instrument
	SecurityKind     = market.SecurityKind
	TradingSession   = market.TradingSession
	CodeReport       = market.CodeReport
	ReportCode       = market.ReportCode
)

var DomesticSession = market.DomesticSession

const (
	CompactCode              = market.CompactCode
	BareStock                = market.BareStock
	TradeNeutral             = market.TradeNeutral
	TradeHK                  = market.TradeHK
	TradeFutures             = market.TradeFutures
	AllPeriods               = market.AllPeriods
	KlinePage                = market.KlinePage
	KlineRange               = market.KlineRange
	NoKlineAmount            = market.NoKlineAmount
	AmountInAmount           = market.AmountInAmount
	AmountInPosition         = market.AmountInPosition
	CodeListZHBReport        = market.CodeListZHBReport
	CodeListStandard         = market.CodeListStandard
	CodeListExtended         = market.CodeListExtended
	ReportTdxBjMore          = market.ReportTdxBjMore
	MarketSH                 = market.MarketSH
	MarketSZ                 = market.MarketSZ
	MarketBJ                 = market.MarketBJ
	MarketHK                 = market.MarketHK
	MarketHKFund             = market.MarketHKFund
	MarketHKIndex            = market.MarketHKIndex
	MarketCSI                = market.MarketCSI
	MarketCNI                = market.MarketCNI
	MarketUS                 = market.MarketUS
	MarketInternationalIndex = market.MarketInternationalIndex
	MarketCFF                = market.MarketCFF
	MarketCZC                = market.MarketCZC
	MarketDCE                = market.MarketDCE
	MarketSHF                = market.MarketSHF
	MarketGFE                = market.MarketGFE
	MarketQHZ                = market.MarketQHZ
	MarketCZCO               = market.MarketCZCO
	MarketDCEO               = market.MarketDCEO
	MarketSHFO               = market.MarketSHFO
	MarketCFFO               = market.MarketCFFO
	MarketSHO                = market.MarketSHO
	MarketSZO                = market.MarketSZO
	MarketOF                 = market.MarketOF
	MarketFB                 = market.MarketFB
	MarketHG                 = market.MarketHG
	MarketNQ                 = market.MarketNQ
	MarketSGE                = market.MarketSGE
	MarketGFEO               = market.MarketGFEO
	MarketTZ                 = market.MarketTZ
	MarketBZ                 = market.MarketBZ
	MarketUZ                 = market.MarketUZ
	MarketIB                 = market.MarketIB
	MarketFE                 = market.MarketFE
	MarketFX                 = market.MarketFX
	MarketCO                 = market.MarketCO
	MarketNY                 = market.MarketNY
	MarketCB                 = market.MarketCB
	MarketPR                 = market.MarketPR
	MarketPJ                 = market.MarketPJ
	MarketPH                 = market.MarketPH
	MarketPQ                 = market.MarketPQ
	MarketHB                 = market.MarketHB
	MarketKG                 = market.MarketKG
	MarketGY                 = market.MarketGY
	MarketTA                 = market.MarketTA
	MarketTB                 = market.MarketTB
	MarketTC                 = market.MarketTC
	MarketMA                 = market.MarketMA
	MarketEG                 = market.MarketEG
	MarketDE                 = market.MarketDE
	MarketSE                 = market.MarketSE
	MarketFD                 = market.MarketFD
	MarketAP                 = market.MarketAP
	MarketCM                 = market.MarketCM
	MarketMZ                 = market.MarketMZ
	ExchangeAP               = market.ExchangeAP
	ExchangeBJ               = market.ExchangeBJ
	ExchangeBZ               = market.ExchangeBZ
	ExchangeCB               = market.ExchangeCB
	ExchangeCFF              = market.ExchangeCFF
	ExchangeCFFO             = market.ExchangeCFFO
	ExchangeCM               = market.ExchangeCM
	ExchangeCNI              = market.ExchangeCNI
	ExchangeCO               = market.ExchangeCO
	ExchangeCSI              = market.ExchangeCSI
	ExchangeCZC              = market.ExchangeCZC
	ExchangeCZCO             = market.ExchangeCZCO
	ExchangeDCE              = market.ExchangeDCE
	ExchangeDCEO             = market.ExchangeDCEO
	ExchangeDE               = market.ExchangeDE
	ExchangeEG               = market.ExchangeEG
	ExchangeFB               = market.ExchangeFB
	ExchangeFD               = market.ExchangeFD
	ExchangeFE               = market.ExchangeFE
	ExchangeFX               = market.ExchangeFX
	ExchangeGFE              = market.ExchangeGFE
	ExchangeGFEO             = market.ExchangeGFEO
	ExchangeGY               = market.ExchangeGY
	ExchangeHB               = market.ExchangeHB
	ExchangeHG               = market.ExchangeHG
	ExchangeHI               = market.ExchangeHI
	ExchangeHK               = market.ExchangeHK
	ExchangeHKFund           = market.ExchangeHKFund
	ExchangeIB               = market.ExchangeIB
	ExchangeINE              = market.ExchangeINE
	ExchangeKG               = market.ExchangeKG
	ExchangeMA               = market.ExchangeMA
	ExchangeMZ               = market.ExchangeMZ
	ExchangeNQ               = market.ExchangeNQ
	ExchangeNY               = market.ExchangeNY
	ExchangeOF               = market.ExchangeOF
	ExchangePH               = market.ExchangePH
	ExchangePJ               = market.ExchangePJ
	ExchangePQ               = market.ExchangePQ
	ExchangePR               = market.ExchangePR
	ExchangeQHZ              = market.ExchangeQHZ
	ExchangeSE               = market.ExchangeSE
	ExchangeSGE              = market.ExchangeSGE
	ExchangeSH               = market.ExchangeSH
	ExchangeSHF              = market.ExchangeSHF
	ExchangeSHFO             = market.ExchangeSHFO
	ExchangeSHO              = market.ExchangeSHO
	ExchangeSZ               = market.ExchangeSZ
	ExchangeSZO              = market.ExchangeSZO
	ExchangeTA               = market.ExchangeTA
	ExchangeTB               = market.ExchangeTB
	ExchangeTC               = market.ExchangeTC
	ExchangeTZ               = market.ExchangeTZ
	ExchangeUS               = market.ExchangeUS
	ExchangeUZ               = market.ExchangeUZ
	ExchangeWI               = market.ExchangeWI
	ProtocolExtended         = market.ProtocolExtended
	ProtocolStandard         = market.ProtocolStandard
	SecurityBlock            = market.SecurityBlock
	SecurityBond             = market.SecurityBond
	SecurityFund             = market.SecurityFund
	SecurityFuture           = market.SecurityFuture
	SecurityIndex            = market.SecurityIndex
	SecurityOther            = market.SecurityOther
	SecurityStock            = market.SecurityStock
	SecurityBShare           = market.SecurityBShare
)

// NewMarket constructs a 7727 market from a configuration value.
func NewMarket(def MarketDef) (Market, error) { return market.New(def) }

// Register 原子注册同一市场简称下的所有品类对象。
func Register(objects ...Market) error { return market.Register(objects...) }

// WithCodes imports additional index codes for a report-backed market, e.g.
// MarketID("bj/index"). An empty list clears all supplements, including defaults.
func WithCodes(entries []CodeEntry) MarketMiddleware { return market.WithCodes(entries) }

// StockRules 返回标准股票的基础规则。
func StockRules() InstrumentRules { return market.StockRules() }

// FundRules 返回标准基金的基础规则。
func FundRules() InstrumentRules { return market.FundRules() }

// IndexRules 返回标准指数的基础规则。
func IndexRules() InstrumentRules { return market.IndexRules() }

// BondRules 返回标准可转债的基础规则。
func BondRules() InstrumentRules { return market.BondRules() }

// ExtendedRules returns the base rules for an existing 7727 layout. The caller
// declares which quantity, amount and other optional fields its market supplies.
func ExtendedRules(kind SecurityKind) InstrumentRules { return market.ExtendedRules(kind) }

// Products returns registered exchange/kind keys, including shared wire markets.
func Products() []MarketID { return market.Products() }

// Markets returns configuration and storage keys, one per wire route.
func Markets() []MarketID { return market.Markets() }

// StandardExchanges returns exchanges supported by the standard protocol.
func StandardExchanges() []Exchange { return market.StandardExchanges() }

// ParseExchange parses an exchange abbreviation, name, or wire identifier.
func ParseExchange(s string) (Exchange, error) { return market.ParseExchange(s) }

// ParseInstrument 将带市场前缀的证券代码或已注册的简写解析为协议市场编号和代码主体。
// 例如 SH600000 和 600000 均解析为上海市场的 600000。
func ParseInstrument(s string) (Instrument, error) { return market.ParseInstrument(s) }

func standardMarketInfo(code string) InstrumentRules {
	if i, err := ParseInstrument(code); err == nil {
		if info, ok := i.Rules(); ok && info.Protocol == ProtocolStandard {
			return info
		}
	}
	return market.StandardRules()
}
