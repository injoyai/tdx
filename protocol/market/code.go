package market

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// DecodeCode 解析协议市场编号和证券代码主体。
// 对尚未接入统一 Client 的原始协议市场，也接受市场.代码格式。
func DecodeCode(code string) (Exchange, string, error) {
	i, err := parseInstrument(code, true, InstrumentSnapshot{})
	return i.Exchange, i.Code, err
}

func rawInstrument(ex Exchange, code string) (Instrument, error) {
	switch ex {
	case ExchangeSHO, ExchangeSZO, ExchangeOF, ExchangeHG, ExchangeNQ:
		if len(code) == 0 || len(code) > 6 || isStockSymbol(code) {
			return Instrument{}, fmt.Errorf("市场 %s 的代码 %q 无效", ex, code)
		}
	default:
		if len(code) != 6 || !isDigits(code) {
			return Instrument{}, fmt.Errorf("市场 %d 的代码 %q 须为六位数字", ex, code)
		}
	}
	return Instrument{Exchange: ex, Code: code}, nil
}

// isDigits 是否全部为数字
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// isStockSymbol 是否美股代码(1~5位字母,可含 . / - 等特殊字符,如 BRK.B)
func isStockSymbol(s string) bool {
	if s == "" || len(s) > 5 {
		return false
	}
	for _, c := range s {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '.' || c == '-' {
			continue
		}
		return false
	}
	return true
}

// standardKind 仅对标准行情协议的证券进行分类。
func standardKind(code string) (Exchange, SecurityKind) {
	i, err := ParseInstrument(code)
	if err != nil {
		return 0, SecurityOther
	}
	rules, ok := i.Rules()
	if !ok || rules.Protocol != ProtocolStandard {
		return 0, SecurityOther
	}
	return i.Exchange, rules.Security
}

func IsStock(code string) bool {
	_, kind := standardKind(code)
	return kind == SecurityStock
}

func IsConvertibleBond(code string) bool {
	ex, kind := standardKind(code)
	return (ex == ExchangeSH || ex == ExchangeSZ) && kind == SecurityBond
}

func IsSZStock(code string) bool {
	ex, kind := standardKind(code)
	return ex == ExchangeSZ && kind == SecurityStock
}

func IsSHStock(code string) bool {
	ex, kind := standardKind(code)
	return ex == ExchangeSH && kind == SecurityStock
}

func IsBJStock(code string) bool {
	ex, kind := standardKind(code)
	return ex == ExchangeBJ && kind == SecurityStock
}

func IsETF(code string) bool {
	ex, kind := standardKind(code)
	return (ex == ExchangeSH || ex == ExchangeSZ) && kind == SecurityFund
}

// IsIndex 判断证券是否为指数，标准行情协议和本地文件中的板块指数也算在内。
func IsIndex(code string) bool {
	_, kind := standardKind(code)
	return kind == SecurityIndex || kind == SecurityBlock
}

// AddPrefix 可为 A 股、B 股、基金、指数、板块和可转债推断市场前缀。BareStock 仅匹配 A 股。
func AddPrefix(code string) string {
	if len(code) != 6 || !isDigits(code) {
		return code
	}
	// 同时命中深圳股票和上海指数时优先深圳，例如 000001。
	for _, ex := range [...]Exchange{ExchangeSZ, ExchangeSH, ExchangeBJ} {
		i := Instrument{Exchange: ex, Code: code}
		if i.Kind() != SecurityOther {
			return i.String()
		}
	}
	return code
}

// 只允许在内置市场的路由上启用直拼，在股票品类上启用裸码。
func (f codeFormat) register(id ID) error {
	marketMu.Lock()
	defer marketMu.Unlock()
	meta, ok := marketRoutes[id]
	if !ok {
		return fmt.Errorf("未定义的行情市场 %s", id)
	}
	route := exchangeRoutes[meta.Exchange]
	switch {
	case route.shortCodes && f == CompactCode && id == route.ID:
		route.compact = true
		exchangeRoutes[meta.Exchange] = route
		return nil
	case route.shortCodes && f == BareStock && productMarkets[id].Kind == SecurityStock:
		for _, object := range route.objects {
			if object.kind == SecurityStock {
				bareStocks[id] = object.Market
				return nil
			}
		}
	}
	return fmt.Errorf("市场 %s 不支持代码格式 %s", id, f)
}

func matchCode(input string) (ID, string) {
	marketMu.RLock()
	defer marketMu.RUnlock()
	if n := len(input) - domesticCodeLen; n > 0 {
		// 只有路由键可以直拼，品类键不能省略分隔符。
		id := ID(input[:n])
		if route, ok := marketRoutes[id]; ok && route.ID == id && exchangeRoutes[route.Exchange].compact {
			return id, input[n:]
		}
	}
	var stock ID
	if len(input) == domesticCodeLen && isDigits(input) {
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

// CodeEntry 记录不带市场前缀的代码和名称。
type CodeEntry struct {
	Code string
	Name string
}

func (entries codeMiddleware) register(m ID) error {
	product, ok := m.Product()
	route, _ := routeFor(product.Exchange)
	if !ok || product.Kind != SecurityIndex || route.CodeSource != CodeListZHBReport {
		return fmt.Errorf("市场 %s 不支持指数名录导入", m)
	}
	for j, entry := range entries {
		if _, err := m.ParseInstrument(entry.Code); err != nil {
			return fmt.Errorf("第 %d 条指数记录: %w", j+1, err)
		}
		if strings.TrimSpace(entry.Name) == "" || !utf8.ValidString(entry.Name) {
			return fmt.Errorf("第 %d 条指数记录名称无效", j+1)
		}
	}

	// 校验时需要查询市场规则。校验通过后才加写锁，合并到最新的路由快照。
	marketMu.Lock()
	defer marketMu.Unlock()
	route = exchangeRoutes[product.Exchange]
	var codes []CodeEntry
	if len(entries) != 0 {
		codes = slices.Clone(route.indexCodes)
		positions := make(map[string]int, len(codes)+len(entries))
		for j, code := range codes {
			positions[code.Code] = j
		}
		for _, entry := range entries {
			if j, ok := positions[entry.Code]; ok {
				codes[j] = entry
			} else {
				positions[entry.Code] = len(codes)
				codes = append(codes, entry)
			}
		}
	}
	route.indexCodes = codes
	exchangeRoutes[product.Exchange] = route
	return nil
}

// SupplementalCodes 按导入顺序返回补充名录的副本。
func (e Exchange) SupplementalCodes() []CodeEntry {
	route, _ := routeFor(e)
	return slices.Clone(route.indexCodes)
}
