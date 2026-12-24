package tdx

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/injoyai/tdx/v2/internal/route"
	"github.com/injoyai/tdx/v2/protocol"
)

// 统一入口按市场选择连接，原生连接直接提供 source。
// 选连接的查询入口使用值接收者，连接视图只保留在本次调用的副本中。
type queries struct {
	client *MarketClient
	source querySource
}

func (q *queries) context() context.Context {
	if q.client != nil {
		return q.client.requestContext()
	}
	if source, ok := q.source.(interface{ requestContext() context.Context }); ok {
		return source.requestContext()
	}
	return context.Background()
}

// 扩展市场可能需要在线确认归属，后续查询复用探测时的连接。
func (q *queries) resolveInstrument(code string) (protocol.Instrument, protocol.InstrumentRules, error) {
	if q.source != nil {
		return q.source.instrument(code)
	}
	r, err := route.Parse(code)
	if err != nil {
		return protocol.Instrument{}, protocol.InstrumentRules{}, err
	}
	if r.Protocol == protocol.ProtocolStandard {
		return instrumentRules(r.Instrument)
	}
	ex, err := q.client.extendedConn()
	if err != nil {
		return protocol.Instrument{}, protocol.InstrumentRules{}, err
	}
	q.source = ex
	return ex.resolve(r)
}

// 只有统一入口的标准市场需要等品种和单位校验通过后再建连。
func (q *queries) connect() error {
	if q.source != nil {
		return nil
	}
	st, err := q.client.standardConn()
	if err != nil {
		return err
	}
	q.source = st
	return nil
}

// 同一次分页始终使用首次确定的证券和规则，避免中途重新解析共享代码。
type klineRequest struct {
	category uint8
	code     string
	i        protocol.Instrument
	info     *protocol.InstrumentRules
	rule     protocol.KlineRule
}

func (q *queries) prepareKline(req *klineRequest, count uint16) error {
	if err := klineBounds(req.category, count); err != nil {
		return err
	}
	// 区间查询和历史分笔已确定证券及规则。
	if req.info == nil {
		if err := q.context().Err(); err != nil {
			return err
		}
		i, info, err := q.resolveInstrument(req.code)
		if err != nil {
			return err
		}
		req.i, req.info = i, &info
	}
	req.rule = req.info.Kline(req.category, protocol.KlinePage)
	if err := checkKlineRule(req.i, req.rule); err != nil {
		return err
	}
	return q.connect()
}

// GetKline 从最新端的指定偏移读取一页。
func (q queries) GetKline(category uint8, code string, start, count uint16) (*KlineResp, error) {
	req := &klineRequest{category: category, code: code}
	if err := q.prepareKline(req, count); err != nil {
		return nil, err
	}
	r, _, err := q.readKlinePage(req, uint32(start), count)
	return r, err
}

func (q *queries) readKlinePage(req *klineRequest, start uint32, count uint16) (*KlineResp, int, error) {
	if err := q.context().Err(); err != nil {
		return nil, 0, err
	}
	r, n, err := q.source.klinePage(req, start, count)
	if err != nil {
		return nil, 0, err
	}
	r.Count = len(r.List)
	r.Category = req.category
	switch req.category {
	case protocol.TypeKlineDay2:
		r.Category = protocol.TypeKlineDay
	case protocol.TypeKlineMinute2:
		r.Category = protocol.TypeKlineMinute
	}
	return r, n, nil
}

func (q *queries) GetKlineMinute(code string, start, count uint16) (*KlineResp, error) {
	return q.GetKline(protocol.TypeKlineMinute, code, start, count)
}

func (q *queries) GetKlineMinuteAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineMinute, code)
}

func (q *queries) GetKlineMinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKlineMinute, code, stop)
}

func (q *queries) GetKline5Minute(code string, start, count uint16) (*KlineResp, error) {
	return q.GetKline(protocol.TypeKline5Minute, code, start, count)
}

func (q *queries) GetKline5MinuteAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKline5Minute, code)
}

func (q *queries) GetKline5MinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKline5Minute, code, stop)
}

func (q *queries) GetKline15Minute(code string, start, count uint16) (*KlineResp, error) {
	return q.GetKline(protocol.TypeKline15Minute, code, start, count)
}

func (q *queries) GetKline15MinuteAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKline15Minute, code)
}

func (q *queries) GetKline15MinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKline15Minute, code, stop)
}

func (q *queries) GetKline30Minute(code string, start, count uint16) (*KlineResp, error) {
	return q.GetKline(protocol.TypeKline30Minute, code, start, count)
}

func (q *queries) GetKline30MinuteAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKline30Minute, code)
}

func (q *queries) GetKline30MinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKline30Minute, code, stop)
}

func (q *queries) GetKline60Minute(code string, start, count uint16) (*KlineResp, error) {
	return q.GetKline(protocol.TypeKline60Minute, code, start, count)
}

func (q *queries) GetKline60MinuteAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKline60Minute, code)
}

func (q *queries) GetKline60MinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKline60Minute, code, stop)
}

func (q *queries) GetKlineDay(code string, start, count uint16) (*KlineResp, error) {
	return q.GetKline(protocol.TypeKlineDay, code, start, count)
}

func (q *queries) GetKlineDayAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineDay, code)
}

func (q *queries) GetKlineDayUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKlineDay, code, stop)
}

func (q *queries) GetKlineWeek(code string, start, count uint16) (*KlineResp, error) {
	return q.GetKline(protocol.TypeKlineWeek, code, start, count)
}

func (q *queries) GetKlineWeekAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineWeek, code)
}

func (q *queries) GetKlineWeekUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKlineWeek, code, stop)
}

func (q *queries) GetKlineMonth(code string, start, count uint16) (*KlineResp, error) {
	return q.GetKline(protocol.TypeKlineMonth, code, start, count)
}

func (q *queries) GetKlineMonthAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineMonth, code)
}

func (q *queries) GetKlineMonthUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKlineMonth, code, stop)
}

func (q *queries) GetKlineQuarter(code string, start, count uint16) (*KlineResp, error) {
	return q.GetKline(protocol.TypeKlineQuarter, code, start, count)
}

func (q *queries) GetKlineQuarterAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineQuarter, code)
}

func (q *queries) GetKlineQuarterUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKlineQuarter, code, stop)
}

func (q *queries) GetKlineYear(code string, start, count uint16) (*KlineResp, error) {
	return q.GetKline(protocol.TypeKlineYear, code, start, count)
}

func (q *queries) GetKlineYearAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineYear, code)
}

func (q *queries) GetKlineYearUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKlineYear, code, stop)
}

// GetKlineUntil 由近到远分页，只对每个时间点保留的版本检查停止条件。
func (q queries) GetKlineUntil(category uint8, code string, stop func(Kline) bool) (*KlineResp, error) {
	if stop == nil {
		return nil, errors.New("K线停止条件不能为空")
	}
	return q.readKlinePages(&klineRequest{category: category, code: code}, stop, "")
}

func (q queries) standardRange(code string, i protocol.Instrument, info *protocol.InstrumentRules, from, to time.Time) (*KlineResp, error) {
	if err := checkKlineRule(i, info.Kline(protocol.TypeKlineMinute, protocol.KlineRange)); err != nil {
		return nil, err
	}
	req := &klineRequest{category: protocol.TypeKlineMinute, code: code, i: i, info: info}
	fromDay := from.Format(time.DateOnly)
	out, err := q.readKlinePages(req, nil, fromDay)
	if err != nil {
		return nil, err
	}
	return filterKlineRange(out, fromDay, to.Format(time.DateOnly)), nil
}

const klinePageSize = 700

func (q *queries) readKlinePages(req *klineRequest, stop func(Kline) bool, from string) (*KlineResp, error) {
	if err := q.prepareKline(req, klinePageSize); err != nil {
		return nil, err
	}
	var out *KlineResp
	var pages [][]Kline
	var boundary string
	var seen map[string]struct{}
	var wireOrder bool
	var repeated bool
	var offset uint64
	var placeholders int
	for {
		if offset > math.MaxUint32 {
			return nil, errors.New("K线分页偏移超过协议 uint32 上限，历史未完整读取")
		}
		start := uint32(offset)
		r, n, err := q.readKlinePage(req, start, klinePageSize)
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = &KlineResp{Instrument: r.Instrument, Category: r.Category}
			if protocol.IsIntraday(r.Category) {
				wireOrder = req.info.MinuteClockWraps()
				if wireOrder {
					// 跨午夜时不能用页首尾的钟面值判断两页是否重叠。
					seen = make(map[string]struct{})
				}
			}
		}
		if n == 0 {
			break
		}
		// 偏移按报文记录数推进，整页占位时也要继续读取。
		offset += uint64(n)
		bars := r.List
		if len(bars) == 0 {
			placeholders += n
			if placeholders > math.MaxUint16 {
				return nil, errors.New("扩展K线连续占位超过 65535 条，历史未完整读取")
			}
			continue
		}
		placeholders = 0
		if !wireOrder && !slices.IsSortedFunc(bars, compareKlineTime) {
			slices.SortStableFunc(bars, compareKlineTime)
		}
		newest := bars[len(bars)-1].Time
		// 日期区间需要继续读取跨界页。整页早于起始日时，保留已读前收并停止分页。
		pastRange := from != "" && newest < from
		// 未发生跨页重叠时，各页时间范围分离，只需检查页内重复。
		if seen == nil && len(pages) > 0 && newest >= pages[len(pages)-1][0].Time {
			seen = make(map[string]struct{})
			for _, page := range pages {
				for _, bar := range page {
					seen[bar.Time] = struct{}{}
				}
			}
		}
		// 先收到的页优先。同一页从后往前去重，保留原页中最后一根。
		first := len(bars)
		var nextTime string
		for j := len(bars) - 1; j >= 0; j-- {
			bar := bars[j]
			if j+1 < len(bars) && bar.Time == nextTime {
				continue
			}
			nextTime = bar.Time
			if seen != nil {
				if _, exists := seen[bar.Time]; exists {
					continue
				}
				seen[bar.Time] = struct{}{}
			}
			first--
			if first != j {
				bars[first] = bar
			}
			if stop != nil && boundary == "" && stop(bar) {
				boundary = bar.Time
				// 按报文位置截断，保留命中记录之后的凌晨和日盘。
				if wireOrder {
					break
				}
			}
		}
		if first < len(bars) {
			pages = append(pages, bars[first:])
			repeated = false
		} else if bars[0].Extended != nil {
			// 容许整页交叠一次。扩展服务端若忽略偏移，不能一直查到四字节上限。
			if repeated {
				return nil, fmt.Errorf("扩展K线连续重复页，偏移 %d，历史未完整读取", start)
			}
			repeated = true
		}
		if boundary != "" || pastRange {
			break
		}
	}
	if from != "" {
		boundary = from
	}
	out.List = mergeKlinePages(pages, boundary, wireOrder)
	out.fixKlineTimes()
	out.Count = len(out.List)
	return out, nil
}

// 只用合页、去重和裁剪后留下的相邻记录，避免改写停止边界或覆盖另一页的真实时间。
func (r *KlineResp) fixKlineTimes() {
	if len(r.List) < 3 || !protocol.IsIntraday(r.Category) {
		return
	}
	rules, ok := r.Instrument.Rules()
	if !ok {
		return
	}
	fix := rules.KlineTimeFix(r.Category)
	if fix == nil {
		return
	}
	for j := 1; j+1 < len(r.List); j++ {
		bar := &r.List[j]
		prev, current, next := r.List[j-1].Standard, bar.Standard, r.List[j+1].Standard
		if prev == nil || current == nil || next == nil {
			continue
		}
		if at := fix(prev.Time, current.Time, next.Time); !at.Equal(current.Time) {
			// stop 可能保留了原始记录，不能通过共享指针改变回调看到的时间。
			updated := *current
			updated.Time = at
			bar.Standard = &updated
			bar.Time = protocol.KlineTime(at, r.Category)
		}
	}
}

func compareKlineTime(a, b Kline) int { return strings.Compare(a.Time, b.Time) }

func mergeKlinePages(pages [][]Kline, boundary string, wireOrder bool) []Kline {
	// 从旧页到新页只拼接一次。跨午夜的扩展日内线已按报文顺序去重和裁剪。
	var list []Kline
	if len(pages) == 1 {
		list = pages[0]
	} else {
		slices.Reverse(pages)
		list = slices.Concat(pages...)
	}
	if wireOrder {
		return list
	}
	if !slices.IsSortedFunc(list, compareKlineTime) {
		slices.SortFunc(list, compareKlineTime)
	}
	first := 0
	if boundary != "" {
		first, _ = slices.BinarySearchFunc(list, boundary, func(bar Kline, at string) int {
			return strings.Compare(bar.Time, at)
		})
	}
	// 保留到裁剪点之前的记录，用于衔接结果首根的昨收。
	for j := first; j < len(list); j++ {
		if current := list[j].Standard; current != nil {
			var last float64
			if j > 0 && list[j-1].Standard != nil {
				last = list[j-1].Standard.Close
			}
			if current.Last != last {
				// stop 回调可能保留了单页记录，跨页衔接只改合并结果。
				updated := *current
				updated.Last = last
				list[j].Standard = &updated
			}
		}
	}
	return list[first:]
}

func (q *queries) GetKlineAll(category uint8, code string) (*KlineResp, error) {
	return q.GetKlineUntil(category, code, func(Kline) bool { return false })
}

func (q *queries) GetMinute(code string) (*MinuteResp, error) {
	return q.minute("", code)
}

func (q *queries) GetHistoryMinute(date, code string) (*MinuteResp, error) {
	if _, err := parseMarketDay(date); err != nil {
		return nil, err
	}
	return q.minute(date, code)
}

func (q queries) minute(date, code string) (*MinuteResp, error) {
	i, info, err := q.resolveInstrument(code)
	if err != nil {
		return nil, err
	}
	if err := checkTickRule(i, "分时", info.TimeShare); err != nil {
		return nil, err
	}
	if err := q.connect(); err != nil {
		return nil, err
	}
	return q.source.minutePage(date, i, &info)
}

func (q *queries) GetTrade(code string, start, count uint16) (*TradeResp, error) {
	return q.getTrade("", code, start, count, false)
}

func (q *queries) GetHistoryTrade(date, code string, start, count uint16) (*TradeResp, error) {
	if _, err := parseMarketDay(date); err != nil {
		return nil, err
	}
	return q.getTrade(date, code, start, count, false)
}

func (q queries) getTrade(date, code string, start, count uint16, all bool) (*TradeResp, error) {
	limit := uint16(1800)
	if date != "" {
		limit = 2000
	}
	if all {
		if err := q.context().Err(); err != nil {
			return nil, err
		}
		count = limit
	}
	if count == 0 || count > limit {
		// 同时传错代码与数量时仍优先返回代码错误，且不触发建连。
		if _, err := protocol.QuoteProtocol(code); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("分笔单次数量必须为1..%d", limit)
	}
	i, info, err := q.resolveInstrument(code)
	if err != nil {
		return nil, err
	}
	if err := checkTickRule(i, "分笔", info.Trade); err != nil {
		return nil, err
	}
	if date != "" {
		req := &klineRequest{category: protocol.TypeKlineDay, code: code, i: i, info: &info}
		day, _ := time.Parse("20060102", date)
		target := day.Format(time.DateOnly)
		// 无对应日线时，服务器仍可能返回异常分笔，必须先确认交易日期。
		days, err := q.readKlinePages(req, func(k Kline) bool {
			d, _, _ := strings.Cut(k.Time, " ")
			return d <= target
		}, "")
		if err != nil {
			return nil, fmt.Errorf("%s %s 查询分笔前检查日线: %w", code, date, err)
		}
		out := &TradeResp{Instrument: days.Instrument, Date: date}
		if len(days.List) == 0 {
			return out, nil
		}
		sourceDate, _, _ := strings.Cut(days.List[0].Time, " ")
		if sourceDate != target {
			return out, nil
		}
	} else if err := q.connect(); err != nil {
		return nil, err
	}
	return q.tradePages(date, i, &info, start, count, all)
}

func (q *queries) tradePages(date string, i protocol.Instrument, info *protocol.InstrumentRules, start, count uint16, all bool) (*TradeResp, error) {
	var out *TradeResp
	for offset := int(start); offset <= math.MaxUint16; offset += int(count) {
		if err := q.context().Err(); err != nil {
			return nil, err
		}
		r, err := q.source.tradePage(date, i, info, uint16(offset), count)
		if err != nil {
			return nil, err
		}
		if r.Count > int(count) {
			return nil, errors.New("分笔响应数量超过请求数量")
		}
		if !all {
			return r, nil
		}
		if out == nil {
			out = &TradeResp{Instrument: r.Instrument, Date: r.Date}
		}
		out.List = append(r.List, out.List...)
		out.Count = len(out.List)
		if r.Count < int(count) {
			return out, nil
		}
	}
	return nil, errors.New("分笔分页偏移超过协议 uint16 上限，历史未完整读取")
}

func (q *queries) GetTradeAll(code string) (*TradeResp, error) {
	return q.getTrade("", code, 0, 0, true)
}

func (q *queries) GetHistoryTradeDay(date, code string) (*TradeResp, error) {
	if _, err := parseMarketDay(date); err != nil {
		return nil, err
	}
	return q.getTrade(date, code, 0, 0, true)
}
