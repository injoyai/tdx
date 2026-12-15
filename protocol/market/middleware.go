package market

import "fmt"

// Middleware is a market configuration accepted by ID.Use.
type Middleware interface {
	marketMiddleware()
}

func (minuteBuiltin) marketMiddleware()        {}
func (MinuteFunc) marketMiddleware()           {}
func (assignmentMiddleware) marketMiddleware() {}
func (codeMiddleware) marketMiddleware()       {}
func (codeFormat) marketMiddleware()           {}

// Use appends a batch of minute steps or applies one market configuration.
// Register minute steps at startup. They are shared by all clients for the
// lifetime of the process. An empty call leaves the configuration unchanged.
// Each non-minute configuration requires a separate call.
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

// WithStore loads the store and replaces the shared assignment table on
// success. A nil store resets the market to an empty in-memory table.
func WithStore(store AssignmentStore) Middleware {
	return assignmentMiddleware(func(m assignmentMarket) error {
		return m.configureStore(store)
	})
}

// WithInstruments merges the selected market's assignments once, in input order.
func WithInstruments(items []Instrument) Middleware {
	return assignmentMiddleware(func(m assignmentMarket) error {
		return m.importAssignments(items)
	})
}
