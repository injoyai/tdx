package market

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/injoyai/tdx/v2/internal/markettest"
)

// 空品种键作用于整条路由，品种配置在其后应用。
type minuteRegistration struct {
	steps    MinuteMiddlewares
	revision uint64
}

func (m ID) appendMinutes(steps MinuteMiddlewares) error {
	marketMu.Lock()
	defer marketMu.Unlock()
	meta, ok := marketRoutes[m]
	if !ok {
		return fmt.Errorf("未定义的行情市场 %s", m)
	}
	route := exchangeRoutes[meta.Exchange]
	var kind SecurityKind
	if m != route.ID {
		kind = productMarkets[m].Kind
	}
	if len(steps) == 0 {
		return nil
	}
	for _, step := range steps {
		if name, ok := step.(minuteBuiltin); ok && !supportsMinuteBuiltin(route.Protocol, route.Session, kind) {
			return fmt.Errorf("市场 %s 不支持分钟中间件 %s", m, name)
		}
	}
	reg := route.minutes[kind]
	reg.steps = slices.Concat(reg.steps, steps)
	if err := reg.steps.validate(); err != nil {
		return err
	}
	// 查询可能仍持有旧路由。校验整批通过后一次发布新配置。
	route.minutes = maps.Clone(route.minutes)
	if route.minutes == nil {
		route.minutes = make(map[SecurityKind]minuteRegistration)
	}
	reg.revision++
	route.minutes[kind] = reg
	exchangeRoutes[meta.Exchange] = route
	return nil
}

// 空品种代表整条路由。取出单个证券的规则时仍按实际品种过滤。
func supportsMinuteBuiltin(protocol MarketProtocol, session TradingSession, kind SecurityKind) bool {
	return protocol == ProtocolStandard && session.AuctionMinute() &&
		(kind == "" || kindDefaults[kind].auctionMinute)
}

// SupportsAuction 判断品种和交易时段能否拆出竞价分钟。是否启用由中间件决定。
func (m InstrumentRules) SupportsAuction(session TradingSession) bool {
	return m.Security != "" && supportsMinuteBuiltin(m.Protocol, session, m.Security)
}

func (r registeredRoute) applyMinutes(rules *InstrumentRules) {
	steps := slices.Clone(rules.MinuteMiddlewares)
	// 注册中间件只改变执行列表，不能改变同一市场内其他品种的协议和交易时段。
	domestic := rules.SupportsAuction(r.Session)
	base := r.minutes[""]
	rules.MinuteRevision = base.revision
	steps = base.apply(steps, domestic)
	if rules.Security != "" {
		product := r.minutes[rules.Security]
		rules.MinuteRevision += product.revision
		steps = product.apply(steps, domestic)
	}
	rules.MinuteMiddlewares = steps
}

func (reg minuteRegistration) apply(steps MinuteMiddlewares, domestic bool) MinuteMiddlewares {
	for _, step := range reg.steps {
		// 共享路由下，各品种支持的内置能力仍由市场定义决定。
		if builtin, ok := step.(minuteBuiltin); ok && (!domestic || steps.Has(builtin)) {
			continue
		}
		steps = append(steps, step)
	}
	return steps
}

// MinuteIdentity 返回路由及其品种的运行时中间件配置，供 pull 区分更新任务。
// 进程内版本号不参与持久化。自定义函数只记录位置，无法推断闭包的业务语义。
func (m ID) MinuteIdentity() string {
	ex, ok := m.Exchange()
	if !ok {
		return ""
	}
	route, _ := routeFor(ex)
	if len(route.minutes) == 0 {
		return ""
	}
	groups := make(map[SecurityKind][]string, len(route.minutes))
	for kind, reg := range route.minutes {
		steps := make([]string, 0, len(reg.steps))
		for _, step := range reg.steps {
			if name, ok := step.(minuteBuiltin); ok {
				steps = append(steps, string(name))
			} else {
				steps = append(steps, "func")
			}
		}
		groups[kind] = steps
	}
	data, _ := json.Marshal(groups)
	return string(data)
}

// 跨包测试仅恢复分钟注册。已发布的映射只读，保存其引用即可。
func init() {
	markettest.SnapshotMinutes = func() func() {
		marketMu.RLock()
		saved := make(map[Exchange]map[SecurityKind]minuteRegistration, len(exchangeRoutes))
		for ex, route := range exchangeRoutes {
			saved[ex] = route.minutes
		}
		marketMu.RUnlock()
		return func() {
			marketMu.Lock()
			defer marketMu.Unlock()
			for ex, minutes := range saved {
				route := exchangeRoutes[ex]
				route.minutes = minutes
				exchangeRoutes[ex] = route
			}
		}
	}
}
