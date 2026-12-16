package protocol

import "github.com/injoyai/tdx/v2/protocol/market"

// DecodeCode 返回协议市场编号和证券代码主体。支持市场.代码和已注册的完整市场键.代码。
// 市场键不区分大小写。沪深北支持简称直拼六位数字，A 股还可省略市场前缀，如 600000。
// 与 ParseInstrument 相比，DecodeCode 也支持尚未接入统一 Client 的原始协议市场。
func DecodeCode(code string) (Exchange, string, error) { return market.DecodeCode(code) }

// IsStock 判断是否属于标准行情的 stock 品类，不含独立分类的 B 股。
func IsStock(code string) bool { return market.IsStock(code) }

// IsConvertibleBond reports whether code belongs to a current convertible-bond code range.
func IsConvertibleBond(code string) bool { return market.IsConvertibleBond(code) }

func IsSZStock(code string) bool { return market.IsSZStock(code) }

func IsSHStock(code string) bool { return market.IsSHStock(code) }

func IsBJStock(code string) bool { return market.IsBJStock(code) }

// IsETF 是否是基金,示例sz.159558
func IsETF(code string) bool { return market.IsETF(code) }

// IsIndex 是否是指数,sh.000001,sz.399001,bj.899100
// 板块指数(880xxx 行业/概念, 881xxx 地域)归属上海交易所(ExchangeSH), 也视为指数。
func IsIndex(code string) bool { return market.IsIndex(code) }

// AddPrefix 显式按沪深北号段推断市场，返回点分隔代码。查询不自动调用，000001 默认按深圳股票处理。
func AddPrefix(code string) string { return market.AddPrefix(code) }
