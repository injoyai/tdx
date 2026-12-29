package market

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type Exchange uint8

// 市场编号取自通达信量化市场类型和扩展行情服务器市场表。
// 枚举仅标识市场，行情可用性由 Route 和品种规则决定。
// https://help.tdx.com.cn/quant/docs/markdown/Dict.html
const (
	ExchangeSZ     Exchange = 0
	ExchangeSH     Exchange = 1
	ExchangeBJ     Exchange = 2
	ExchangeCZCO   Exchange = 4
	ExchangeDCEO   Exchange = 5
	ExchangeSHFO   Exchange = 6
	ExchangeCFFO   Exchange = 7
	ExchangeSHO    Exchange = 8
	ExchangeSZO    Exchange = 9
	ExchangeFE     Exchange = 10
	ExchangeFX     Exchange = 11
	ExchangeWI     Exchange = 12
	ExchangeCO     Exchange = 16
	ExchangeNY     Exchange = 17
	ExchangeCB     Exchange = 18
	ExchangePR     Exchange = 23
	ExchangePJ     Exchange = 24
	ExchangePH     Exchange = 25
	ExchangePQ     Exchange = 26
	ExchangeHI     Exchange = 27
	ExchangeCZC    Exchange = 28
	ExchangeDCE    Exchange = 29
	ExchangeSHF    Exchange = 30
	ExchangeINE    Exchange = ExchangeSHF // 上海能源与上期所共用协议编号
	ExchangeHK     Exchange = 31
	ExchangeOF     Exchange = 33
	ExchangeFB     Exchange = 34
	ExchangeHG     Exchange = 38
	ExchangeQHZ    Exchange = 42
	ExchangeHB     Exchange = 43
	ExchangeNQ     Exchange = 44
	ExchangeSGE    Exchange = 46
	ExchangeCFF    Exchange = 47
	ExchangeKG     Exchange = 48
	ExchangeHKFund Exchange = 49
	ExchangeGY     Exchange = 54
	ExchangeTA     Exchange = 56
	ExchangeTB     Exchange = 57
	ExchangeTC     Exchange = 58
	ExchangeMA     Exchange = 60
	ExchangeCSI    Exchange = 62
	ExchangeEG     Exchange = 65
	ExchangeGFE    Exchange = 66
	ExchangeGFEO   Exchange = 67
	ExchangeTZ     Exchange = 68
	ExchangeBZ     Exchange = 69 // 扩展行情的华证指数，68 为风控指数
	ExchangeUZ     Exchange = 70
	ExchangeDE     Exchange = 73
	ExchangeUS     Exchange = 74
	ExchangeSE     Exchange = 78
	ExchangeIB     Exchange = 90
	ExchangeFD     Exchange = 91
	ExchangeAP     Exchange = 98
	ExchangeCM     Exchange = 100
	ExchangeCNI    Exchange = 102
	ExchangeMZ     Exchange = 105
)

// 简称和名称在行情接入前即可使用。共享简称只由默认路由声明，
// 例如港股指数和基金沿用香港主板的 hk，各自保留独立名称。
var exchangeDefs = map[Exchange]struct{ prefix, name string }{
	ExchangeSZ:     {"sz", "深圳"},
	ExchangeSH:     {"sh", "上海"},
	ExchangeBJ:     {"bj", "北京"},
	ExchangeCZCO:   {"czco", "郑州期货期权"},
	ExchangeDCEO:   {"dceo", "大连期货期权"},
	ExchangeSHFO:   {"shfo", "上海期货期权"},
	ExchangeCFFO:   {"cffo", "中金所期权"},
	ExchangeSHO:    {"sho", "上海个股期权"},
	ExchangeSZO:    {"szo", "深圳个股期权"},
	ExchangeFE:     {"fe", "基本汇率"},
	ExchangeFX:     {"fx", "交叉汇率"},
	ExchangeWI:     {"wi", "国际指数"},
	ExchangeCO:     {"co", "纽约COMEX"},
	ExchangeNY:     {"ny", "纽约NYMEX"},
	ExchangeCB:     {"cb", "芝加哥CBOT"},
	ExchangePR:     {"pr", "香港金融期货"},
	ExchangePJ:     {"pj", "香港金融期权"},
	ExchangePH:     {"ph", "香港股票期货"},
	ExchangePQ:     {"pq", "香港股票期权"},
	ExchangeHI:     {"", "港股指数"},
	ExchangeCZC:    {"czc", "郑州期货"},
	ExchangeDCE:    {"dce", "大连期货"},
	ExchangeSHF:    {"shf", "上海期货"},
	ExchangeHK:     {"hk", "香港交易所"},
	ExchangeOF:     {"of", "开放式基金净值"},
	ExchangeFB:     {"fb", "货币型基金"},
	ExchangeHG:     {"hg", "国内宏观指标"},
	ExchangeQHZ:    {"qhz", "期货类指数"},
	ExchangeHB:     {"hb", "B股转H股"},
	ExchangeNQ:     {"nq", "新三板"},
	ExchangeSGE:    {"sge", "上海黄金日结行情"},
	ExchangeCFF:    {"cff", "中金期货"},
	ExchangeKG:     {"kg", "香港创业板"},
	ExchangeHKFund: {"", "香港基金"},
	ExchangeGY:     {"gy", "国债预发行"},
	ExchangeTA:     {"ta", "阳光私募基金"},
	ExchangeTB:     {"tb", "券商集合理财"},
	ExchangeTC:     {"tc", "券商货币理财"},
	ExchangeMA:     {"ma", "主力期货合约"},
	ExchangeCSI:    {"csi", "中证指数"},
	ExchangeEG:     {"eg", "广州套利期货"},
	ExchangeGFE:    {"gfe", "广州期货"},
	ExchangeGFEO:   {"gfeo", "广州期货期权"},
	ExchangeTZ:     {"tz", "风控指数"},
	ExchangeBZ:     {"bz", "华证指数"},
	ExchangeUZ:     {"uz", "扩展市场板块"},
	ExchangeDE:     {"de", "德国股票"},
	ExchangeUS:     {"us", "美国股票"},
	ExchangeSE:     {"se", "新加坡股票"},
	ExchangeIB:     {"ib", "债券类"},
	ExchangeFD:     {"fd", "资金市场"},
	ExchangeAP:     {"ap", "港股暗盘"},
	ExchangeCM:     {"cm", "代码镜像"},
	ExchangeCNI:    {"cni", "国证指数"},
	ExchangeMZ:     {"mz", "更多其它指数"},
}

func defaultExchangeNames() map[string]Exchange {
	names := make(map[string]Exchange, 2*len(exchangeDefs))
	for ex, def := range exchangeDefs {
		if def.prefix != "" {
			names[def.prefix] = ex
		}
		names[marketNameKey(def.name)] = ex
	}
	return names
}

func (e Exchange) Uint8() uint8 { return uint8(e) }

// String 返回证券代码前缀。港股股票、基金和指数共用 hk。
func (e Exchange) String() string {
	if route, ok := routeFor(e); ok {
		return route.owner.info.Prefix
	}
	if def, ok := exchangeDefs[e]; ok && def.prefix != "" {
		return def.prefix
	}
	return "unknown"
}

func (e Exchange) Name() string {
	if route, ok := routeFor(e); ok {
		return route.Name
	}
	if def, ok := exchangeDefs[e]; ok {
		return def.name
	}
	return "未知"
}

// Route returns the protocol metadata associated with the wire exchange.
// 返回值与注册表隔离，报表配置为独立副本。
func (e Exchange) Route() (RouteInfo, bool) {
	route, ok := routeFor(e)
	if !ok {
		return RouteInfo{}, false
	}
	return cloneRoute(route.RouteInfo), true
}

// SupplementalCodes 按导入顺序返回补充名录的副本。
func (e Exchange) SupplementalCodes() []CodeEntry {
	route, _ := routeFor(e)
	return slices.Clone(route.indexCodes)
}

// ParseExchange 把字符串转为Exchange类型,支持:
//   - 数字字符串: "0"/"1"/"2"/"44" 等,对应市场编码数值(必须落在 0-255)
//   - 小写缩写: "sz"/"sh"/"bj"/"nq" 等,对应 String() 输出
//   - 中文名称: "深圳"/"上海"/"北京"/"新三板" 等,对应 Name() 输出
//
// 单独传入 hk 时返回港股主板；可用 27 或港股指数指定指数市场。
// 无法识别时返回 error。数值越界必须报错，不能按 uint8 回绕到其他市场。
func ParseExchange(s string) (Exchange, error) {
	s = marketNameKey(strings.TrimSpace(s))
	// 注册时已为协议编号保留数字名称，命中简称或名称时无需尝试数字转换。
	marketMu.RLock()
	e, ok := exchangeNames[s]
	marketMu.RUnlock()
	if ok {
		return e, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("无法识别的市场: %q", s)
	}
	if n < 0 || n > 255 {
		return 0, fmt.Errorf("市场编号 %q 超出协议编号范围 0-255", s)
	}
	return Exchange(n), nil
}
