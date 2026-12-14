package market

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// minuteOverride 只在配置时复制。空品种键作用于整条路由，品种配置在其后应用。
type minuteOverride struct {
	replace  bool
	steps    MinuteMiddlewares
	revision uint64
}

// UseMinute 在市场或品种的现有分钟中间件后追加步骤。
func (m ID) UseMinute(steps ...MinuteMiddleware) error {
	return m.updateMinute(&minuteOverride{steps: steps})
}

// SetMinuteMiddlewares 替换指定市场或品种的分钟中间件。无参数表示清空。
func (m ID) SetMinuteMiddlewares(steps ...MinuteMiddleware) error {
	return m.updateMinute(&minuteOverride{replace: true, steps: steps})
}

// ResetMinuteMiddlewares 撤销该键的运行时配置，恢复继承的规则。
func (m ID) ResetMinuteMiddlewares() error {
	return m.updateMinute(nil)
}

func (m ID) updateMinute(change *minuteOverride) error {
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
	old := route.minutes[kind]
	if change == nil {
		if !old.replace && len(old.steps) == 0 {
			return nil
		}
		change = &minuteOverride{}
	} else if change.replace {
		change.steps = slices.Clone(change.steps)
	} else {
		if len(change.steps) == 0 {
			return nil
		}
		change.replace = old.replace
		change.steps = slices.Concat(old.steps, change.steps)
	}
	if err := change.steps.validate(); err != nil {
		return err
	}
	// 已取出的路由仍引用旧配置。恢复默认也递增版本，避免拉取时先改后还原漏检。
	route.minutes = maps.Clone(route.minutes)
	if route.minutes == nil {
		route.minutes = make(map[SecurityKind]minuteOverride)
	}
	change.revision = old.revision + 1
	route.minutes[kind] = *change
	exchangeRoutes[meta.Exchange] = route
	return nil
}

func (r registeredRoute) applyMinutes(rules *InstrumentRules) {
	steps := slices.Clone(rules.MinuteMiddlewares)
	// 注册中间件只改变执行列表，不能改变同一市场内其他品种的协议和交易时段。
	domestic := r.Protocol == ProtocolStandard && r.Session.AuctionMinute() &&
		(rules.Security == SecurityStock || rules.Security == SecurityFund)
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

func (o minuteOverride) apply(steps MinuteMiddlewares, domestic bool) MinuteMiddlewares {
	if o.replace {
		steps = nil
	}
	for _, step := range o.steps {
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
	var groups map[SecurityKind][]string
	for kind, override := range route.minutes {
		if !override.replace && len(override.steps) == 0 {
			continue
		}
		if groups == nil {
			groups = make(map[SecurityKind][]string)
		}
		var steps []string
		if override.replace {
			steps = append(steps, "replace")
		}
		for _, step := range override.steps {
			if name, ok := step.(minuteBuiltin); ok {
				steps = append(steps, string(name))
			} else {
				steps = append(steps, "func")
			}
		}
		groups[kind] = steps
	}
	if len(groups) == 0 {
		return ""
	}
	data, _ := json.Marshal(groups)
	return string(data)
}
