package storage

import (
	"errors"

	"github.com/injoyai/tdx/v2/extend/model"
)

// BarStore 是行情持久化边界，不要求 SQL、文件或指定 ORM。
// 所有方法须支持并发调用，并严格按 Code.Market/Code.Code 隔离证券。
// Identity 是稳定的存储命名空间，用于任务去重；不同数据集不能共用身份，不能包含密码。
// 查询按源时间升序返回，空端点不限范围；无行情返回空、无最后时间返回空字符串。
// SaveDay/SaveMinute 原子删除指定证券 Time>=from 的尾部后插入 rows；分钟只影响指定年。
// 分笔覆盖与分钟数据同事务更新。coverage 非空时合并有效且相容的区间。
// 普通写入改变已核验记录时，分笔覆盖只保留第一个变更之前的有效前缀。
// 空数据不删除行情或写完成标记。注入的存储由调用方关闭。
type BarStore interface {
	// 完成标记使用 Unix 秒，独立于行情源时间；pull 保存本轮已处理的更新窗口边界。
	// 缺少记录时返回 has=false。
	// LoadUpdate 只读；SaveUpdate 须支持首次写入和覆盖已有标记。
	// pull:definition: 前缀下的标记使用负 int64 指纹，不是任务完成时间。
	LoadUpdate(key string) (unix int64, has bool, err error)
	SaveUpdate(key string, unix int64) error
	Identity() string
	LastDayTime(model.Code) (string, error)
	QueryDay(code model.Code, start, end string) ([]*model.KlineDay, error)
	SaveDay(code model.Code, from string, rows []*model.KlineDay) error
	LastMinuteTime(code model.Code, year int) (string, error)
	QueryMinute(code model.Code, start, end string) ([]*model.KlineMinute, error)
	SaveMinute(code model.Code, year int, from string, rows []*model.KlineMinute, coverage *model.MinuteCoverage) error
	QueryMinuteCoverage(code model.Code, year int) (*model.MinuteCoverage, error)
	LoadMinuteEmptyScan(code model.Code, year int) (*model.MinuteEmptyScan, error)
	SaveMinuteEmptyScan(code model.Code, year int, scan model.MinuteEmptyScan) error
}

// ErrDayTailChanged 表示日线末条记录已变化，调用方须重新读取后再试。
var ErrDayTailChanged = errors.New("日线末条记录已变化")

// DayTailStore 为增量日线提供可选的条件写入。LastDay 返回最新记录的快照，
// 无记录时返回 nil。ReplaceDayTail 在同一事务中比较当前最新记录与 previous 的
// 全部字段（包括金额是否为空），一致才按 SaveDay 的语义写入，否则返回 ErrDayTailChanged。
// previous 为 nil 表示预期空库。from 不得早于 previous，rows 不得早于 from。空批次不写入。
type DayTailStore interface {
	LastDay(code model.Code) (*model.KlineDay, error)
	ReplaceDayTail(code model.Code, from string, previous *model.KlineDay, rows []*model.KlineDay) error
}

// ErrMinuteRangeChanged 表示快照已变化，调用方须重新读取后再试。
var ErrMinuteRangeChanged = errors.New("分钟范围或覆盖状态已变化")

// MinuteRange 是分钟替换批次。From 包含，Before 不包含。
// Previous 按时间升序包含该区间读到的全部记录，PreviousCoverage 是读到的覆盖状态。
// Rows 是该区间的完整替换结果。Coverage 为空时按普通写入处理覆盖失效。
// 原生历史扫描完成时 Coverage 只设置 From，与替换起点相同，Before 为次年零点。
type MinuteRange struct {
	From, Before               string
	Previous, Rows             []*model.KlineMinute
	PreviousCoverage, Coverage *model.MinuteCoverage
}

// MinuteRangeStore 为分钟同步和指定日期回补提供有界写入。实现须在同一事务内比较分钟快照
// 和覆盖状态，再替换指定区间并保存覆盖。快照不符时返回 ErrMinuteRangeChanged，
// 区间外记录不参与替换。Rows 为空时不写入。
type MinuteRangeStore interface {
	ReplaceMinuteRange(code model.Code, year int, batch MinuteRange) error
}

// DefinitionStore optionally provides an atomic definition claim for a BarStore
// shared by multiple processes. key identifies the market and token is its
// negative binding fingerprint.
// Implementations must preserve a matching claim and reject a different claim.
type DefinitionStore interface {
	BindDefinition(key string, token int64) (matches bool, err error)
}
