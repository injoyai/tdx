package market

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Middleware 表示通过 ID.Use 注册的市场中间件。
type Middleware interface {
	register(ID) error
}

// 证券代码简写

type codeFormat string

const (
	// CompactCode 允许市场简称与六位代码直接拼接，例如 sh600000。
	CompactCode codeFormat = "CompactCode"
	// BareStock 允许省略市场前缀，六位数字须唯一匹配一个市场的股票号段。
	BareStock codeFormat = "BareStock"
)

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

// 指数名录补充

type codeMiddleware []CodeEntry

// WithCodes 按顺序合并补充的指数名录。同码原位更新名称，空列表清除所有补充项。
func WithCodes(entries []CodeEntry) Middleware {
	return codeMiddleware(slices.Clone(entries))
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

// 证券归属与存储

type assignmentMarket interface {
	configureStore(AssignmentStore) error
	importAssignments([]Instrument) error
}

type assignmentMiddleware func(assignmentMarket) error

// FileStore 将归属保存到指定目录的 <市场简称>.json。
// Use 在替换当前存储前检查配置并加载文件，失败时保留原存储。
func FileStore(dir string) Middleware { return WithStore(newFileStore(dir)) }

// WithStore 从存储加载证券归属，成功后替换共享归属表。
// 传入 nil 时，市场改用空的内存归属表。
func WithStore(store AssignmentStore) Middleware {
	return assignmentMiddleware(func(m assignmentMarket) error {
		return m.configureStore(store)
	})
}

// WithInstruments 按输入顺序将指定市场的证券归属合并到共享表中。
func WithInstruments(items []Instrument) Middleware {
	return assignmentMiddleware(func(m assignmentMarket) error {
		return m.importAssignments(items)
	})
}

func (step assignmentMiddleware) register(id ID) error {
	ex, ok := id.Exchange()
	if !ok {
		return fmt.Errorf("未定义的行情市场 %s", id)
	}
	route, _ := routeFor(ex)
	// 同一市场下的指数等路由不参与数字代码归属判定。
	m, ok := route.resolver().(assignmentMarket)
	if !route.Snapshot || !ok {
		return fmt.Errorf("市场 %s 不支持证券归属中间件", route.ID)
	}
	return step(m)
}
