package market

import "fmt"

// Middleware 表示通过 ID.Use 注册的市场中间件。
type Middleware interface {
	marketMiddleware()
}

func (minuteBuiltin) marketMiddleware()        {}
func (MinuteFunc) marketMiddleware()           {}
func (assignmentMiddleware) marketMiddleware() {}
func (codeMiddleware) marketMiddleware()       {}
func (codeFormat) marketMiddleware()           {}

// Use 注册市场中间件。不传参数时保留现有配置。
// 分钟中间件可按顺序批量追加，建议在启动时注册，进程内所有客户端共享。
// 其他中间件每次只能注册一个。
func (m ID) Use(steps ...Middleware) error {
	if len(steps) == 1 {
		switch step := steps[0].(type) {
		case codeFormat:
			return step.apply(m)
		case codeMiddleware:
			return step.apply(m)
		case assignmentMiddleware:
			ex, ok := m.Exchange()
			if !ok {
				return fmt.Errorf("未定义的行情市场 %s", m)
			}
			route, _ := routeFor(ex)
			return step.applyMarket(route)
		}
	}
	minutes := make(MinuteMiddlewares, len(steps))
	for j, step := range steps {
		if step == nil {
			return fmt.Errorf("第 %d 个市场中间件为空", j+1)
		}
		minute, ok := step.(MinuteMiddleware)
		if !ok {
			return fmt.Errorf("非分钟中间件需要单独调用 Use")
		}
		minutes[j] = minute
	}
	return m.appendMinutes(minutes)
}

type assignmentMarket interface {
	configureStore(AssignmentStore) error
	importAssignments([]Instrument) error
}

type assignmentMiddleware func(assignmentMarket) error

func (step assignmentMiddleware) applyMarket(route registeredRoute) error {
	// 同一市场下的指数等路由不参与数字代码归属判定。
	m, ok := route.owner.Market.(assignmentMarket)
	if !route.Snapshot || !ok {
		return fmt.Errorf("市场 %s 不支持证券归属中间件", route.ID)
	}
	return step(m)
}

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
