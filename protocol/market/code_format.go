package market

import "fmt"

type codeFormat string

const (
	// CompactCode 允许市场简称与六位代码直接拼接，例如 sh600000。
	CompactCode codeFormat = "CompactCode"
	// BareStock 允许省略市场前缀，六位数字须唯一匹配一个市场的股票号段。
	BareStock codeFormat = "BareStock"
)

type domesticMarket interface {
	Market
	unclassified() InstrumentRules
}

func registerDomestic(objects ...Market) {
	registerMarket(objects...)
	id := ID(objects[0].Info().Prefix)
	if err := id.Use(CompactCode); err != nil {
		panic(err)
	}
	if err := (id + "/stock").Use(BareStock); err != nil {
		panic(err)
	}
}

// 简写用于确定市场，必须在选择行情路由之前查找。与市场注册共用 marketMu。
var (
	compactMarkets = map[ID]bool{}
	bareStocks     = map[ID]Market{}
)

func (f codeFormat) apply(id ID) error {
	marketMu.Lock()
	defer marketMu.Unlock()
	route, ok := marketRoutes[id]
	if !ok {
		return fmt.Errorf("未定义的行情市场 %s", id)
	}
	registered := exchangeRoutes[route.Exchange]
	_, ok = registered.resolver().(domesticMarket)
	switch {
	case ok && f == CompactCode && route.ID == id:
		compactMarkets[id] = true
	case ok && f == BareStock && productMarkets[id].Kind == SecurityStock:
		for _, object := range registered.objects {
			if object.kind == SecurityStock {
				bareStocks[id] = object.Market
				break
			}
		}
	default:
		return fmt.Errorf("市场 %s 不支持代码格式 %s", id, f)
	}
	return nil
}

func matchCode(input string) (ID, string) {
	marketMu.RLock()
	defer marketMu.RUnlock()
	if len(input) == 8 {
		if id := ID(input[:2]); compactMarkets[id] {
			return id, input[2:]
		}
	}
	var stock ID
	if len(input) == 6 && isDigits(input) {
		for id, m := range bareStocks {
			if m.Match(input) {
				if stock != "" {
					return "", "" // 匹配多个市场时必须显式指定前缀。
				}
				stock = id
			}
		}
	}
	return stock, input
}
