package market

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
)

// MinuteBar 的量价单位与统一客户端一致。Time 和 Source 标识原始记录。
type MinuteBar struct {
	Time                   string // YYYY-MM-DD HH:MM
	Open, High, Low, Close float64
	Volume                 int64
	Amount                 *float64
	Source                 string // 空为原生，trade 为分笔合成
}

// MinuteContext 只在一次交易日处理期间有效。Trades 按需加载，只读。
type MinuteContext struct {
	Instrument Instrument
	Date       string // YYYY-MM-DD
	Bars       []MinuteBar
	Trades     func() ([]AuctionTrade, error)
}

type minuteActions struct {
	split, fill func() error
	checked     bool
}

func (f MinuteFunc) apply(c *MinuteContext, actions *minuteActions) error {
	// 对副本执行，避免错误改写共享记录、分钟键或已核验的成交量。
	next := *c
	next.Bars = slices.Clone(c.Bars)
	for j, bar := range next.Bars {
		if bar.Amount != nil {
			amount := *bar.Amount
			next.Bars[j].Amount = &amount
		}
	}
	if err := f(&next); err != nil {
		return err
	}
	if len(next.Bars) != len(c.Bars) {
		return errors.New("自定义分钟函数不能增删分钟")
	}
	for j, bar := range next.Bars {
		old := c.Bars[j]
		if old.Source != bar.Source {
			return fmt.Errorf("不能修改分钟 %s 的来源", old.Time)
		}
		if old.Time != bar.Time {
			const layout = "2006-01-02 15:04"
			at, err := time.Parse(layout, bar.Time)
			if actions.checked || err != nil || at.Format(layout) != bar.Time || at.Format(time.DateOnly) != c.Date ||
				(j > 0 && next.Bars[j-1].Time >= bar.Time) || (j+1 < len(next.Bars) && bar.Time >= next.Bars[j+1].Time) {
				return fmt.Errorf("不能将分钟 %s 改为 %s", old.Time, bar.Time)
			}
		}
		if actions.checked && old.Volume != bar.Volume {
			return fmt.Errorf("不能修改分钟 %s 已核验的成交量", old.Time)
		}
	}
	c.Bars = next.Bars
	return nil
}

func (step minuteBuiltin) apply(_ *MinuteContext, a *minuteActions) error {
	switch step {
	case SplitAuction:
		if a.split != nil {
			return a.split()
		}
	case TradeFallback:
		if a.fill != nil {
			if err := a.fill(); err != nil {
				return err
			}
			a.checked = true
		}
	}
	return nil
}

func (m MinuteMiddlewares) Has(step minuteBuiltin) bool {
	return slices.Contains(m, MinuteMiddleware(step))
}

func (m MinuteMiddlewares) validate() error {
	for j, step := range m {
		// 只接受可直接识别的值，避免指针绕过能力检查或在注册后被替换。
		switch v := step.(type) {
		case minuteBuiltin:
			if m[:j].Has(v) {
				return fmt.Errorf("分钟中间件 %s 重复", v)
			}
		case MinuteFunc:
			if v == nil {
				return fmt.Errorf("第 %d 个分钟中间件为空", j+1)
			}
		default:
			return fmt.Errorf("第 %d 个分钟中间件无效，请传入内置步骤或 MinuteFunc 值", j+1)
		}
	}
	return nil
}

// Run 按声明顺序执行，遇到错误立即停止。内置步骤由 SDK 提供当日操作。
func (m MinuteMiddlewares) Run(c *MinuteContext, split, fill func() error) error {
	if c == nil {
		return errors.New("分钟上下文不能为空")
	}
	actions := minuteActions{split: split, fill: fill}
	if err := m.validate(); err != nil {
		return err
	}
	for j, step := range m {
		if err := step.apply(c, &actions); err != nil {
			return fmt.Errorf("第 %d 个分钟中间件: %w", j+1, err)
		}
	}
	return nil
}

// 分钟配置的注册与读取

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
		if name, ok := step.(minuteBuiltin); ok && !route.supportsMinuteBuiltin(kind) {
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
func (r registeredRoute) supportsMinuteBuiltin(kind SecurityKind) bool {
	for _, market := range r.objects {
		if market.auction && (kind == "" || kind == market.kind) {
			return true
		}
	}
	return false
}

// SupportsAuction 判断当前对象是否支持拆出竞价分钟。是否启用由中间件决定。
func (m InstrumentRules) SupportsAuction(session TradingSession) bool {
	return m.AuctionMinute && m.Protocol == ProtocolStandard && session.AuctionMinute() &&
		m.Kline(TypeKlineMinute, KlinePage).Supported
}

func (m InstrumentRules) validateMinutes(session TradingSession) error {
	if err := m.MinuteMiddlewares.validate(); err != nil {
		return err
	}
	if !m.SupportsAuction(session) && (m.MinuteMiddlewares.Has(SplitAuction) || m.MinuteMiddlewares.Has(TradeFallback)) {
		return fmt.Errorf("当前品类的分钟线或交易时段不支持内置分钟中间件")
	}
	return nil
}

func (r registeredRoute) applyMinutes(rules *InstrumentRules, auction bool) {
	steps := slices.Clone(rules.MinuteMiddlewares)
	// 注册中间件只改变执行列表，不能改变同一市场内其他品种的协议和交易时段。
	base := r.minutes[""]
	rules.MinuteRevision = base.revision
	steps = base.apply(steps, auction)
	if rules.Security != "" {
		product := r.minutes[rules.Security]
		rules.MinuteRevision += product.revision
		steps = product.apply(steps, auction)
	}
	rules.MinuteMiddlewares = steps
}

func (reg minuteRegistration) apply(steps MinuteMiddlewares, auction bool) MinuteMiddlewares {
	for _, step := range reg.steps {
		// 共享路由下，各品种支持的内置能力仍由市场定义决定。
		if builtin, ok := step.(minuteBuiltin); ok && (!auction || steps.Has(builtin)) {
			continue
		}
		steps = append(steps, step)
	}
	return steps
}

// MinuteIdentity 返回路由及其品种的运行时分钟中间件配置标识。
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
