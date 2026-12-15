package market

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// CodeEntry is a bare code and its display name, without quote metadata.
type CodeEntry struct {
	Code string
	Name string
}

type codeMiddleware []CodeEntry

// WithCodes merges supplemental index records in order. Reimporting a code
// updates its name in place. An empty list clears all supplements.
func WithCodes(entries []CodeEntry) Middleware {
	return codeMiddleware(slices.Clone(entries))
}

func (entries codeMiddleware) apply(m ID) error {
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

// SupplementalCodes returns a copy of the configured supplements in import order.
func (e Exchange) SupplementalCodes() []CodeEntry {
	route, _ := routeFor(e)
	return slices.Clone(route.indexCodes)
}
