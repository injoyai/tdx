package market

import (
	"errors"
	"fmt"
	"reflect"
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

// MinuteMiddleware 按市场声明的顺序处理分钟。通过 MinuteFunc 接入自定义函数。
type MinuteMiddleware interface {
	Middleware
	apply(*MinuteContext, *minuteActions) error
}

// MinuteFunc 可修正日内时间和业务量价，补线核验后只能修改价格和金额。
type MinuteFunc func(*MinuteContext) error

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

// 内置步骤需要在发起查询前识别，以决定是否读取本地快照和回退保存起点。
type minuteBuiltin string

const (
	SplitAuction  minuteBuiltin = "SplitAuction"
	TradeFallback minuteBuiltin = "TradeFallback"
)

type minuteActions struct {
	split, fill func() error
	checked     bool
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

type MinuteMiddlewares []MinuteMiddleware

func (m MinuteMiddlewares) Has(step minuteBuiltin) bool {
	return slices.Contains(m, MinuteMiddleware(step))
}

func (m MinuteMiddlewares) validate() error {
	for j, step := range m {
		// MinuteFunc 使用值接收者，接口也可能持有空指针或指向空函数的指针。
		v := reflect.Indirect(reflect.ValueOf(step))
		if !v.IsValid() || (v.Kind() == reflect.Func && v.IsNil()) {
			return fmt.Errorf("第 %d 个分钟中间件为空", j+1)
		}
		if builtin, ok := step.(minuteBuiltin); ok && m[:j].Has(builtin) {
			return fmt.Errorf("分钟中间件 %s 重复", builtin)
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
