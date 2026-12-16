package market

import "slices"

// Middleware 表示通过 ID.Use 注册的市场中间件。
type Middleware interface {
	marketMiddleware()
}

func (minuteBuiltin) marketMiddleware()        {}
func (MinuteFunc) marketMiddleware()           {}
func (assignmentMiddleware) marketMiddleware() {}
func (codeMiddleware) marketMiddleware()       {}
func (codeFormat) marketMiddleware()           {}

// 证券代码简写

type codeFormat string

const (
	// CompactCode 允许市场简称与六位代码直接拼接，例如 sh600000。
	CompactCode codeFormat = "CompactCode"
	// BareStock 允许省略市场前缀，六位数字须唯一匹配一个市场的股票号段。
	BareStock codeFormat = "BareStock"
)

// 指数名录补充

type codeMiddleware []CodeEntry

// WithCodes 按顺序合并补充的指数名录。同码原位更新名称，空列表清除所有补充项。
func WithCodes(entries []CodeEntry) Middleware {
	return codeMiddleware(slices.Clone(entries))
}

// 证券归属与存储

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

// 分钟处理

// MinuteMiddleware 按市场声明的顺序处理分钟。通过 MinuteFunc 接入自定义函数。
type MinuteMiddleware interface {
	Middleware
	apply(*MinuteContext, *minuteActions) error
}

// MinuteFunc 可修正日内时间和业务量价，补线核验后只能修改价格和金额。
type MinuteFunc func(*MinuteContext) error

// 内置步骤按名称检查品种支持情况并去重。
type minuteBuiltin string

const (
	SplitAuction  minuteBuiltin = "SplitAuction"
	TradeFallback minuteBuiltin = "TradeFallback"
)

type MinuteMiddlewares []MinuteMiddleware
