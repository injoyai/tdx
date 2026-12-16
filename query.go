package tdx

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
	"github.com/injoyai/tdx/v2/protocol/market"
)

func (q *queries) GetKlineMinute(code string, start, count uint16) (*KlineResp, error) {
	return q.source.GetKline(protocol.TypeKlineMinute, code, start, count)
}

func (q *queries) GetKlineMinuteAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineMinute, code)
}

func (q *queries) GetKline5Minute(code string, start, count uint16) (*KlineResp, error) {
	return q.source.GetKline(protocol.TypeKline5Minute, code, start, count)
}

func (q *queries) GetKline5MinuteAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKline5Minute, code)
}

func (q *queries) GetKline5MinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKline5Minute, code, stop)
}

func (q *queries) GetKline15Minute(code string, start, count uint16) (*KlineResp, error) {
	return q.source.GetKline(protocol.TypeKline15Minute, code, start, count)
}

func (q *queries) GetKline15MinuteAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKline15Minute, code)
}

func (q *queries) GetKline15MinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKline15Minute, code, stop)
}

func (q *queries) GetKline30Minute(code string, start, count uint16) (*KlineResp, error) {
	return q.source.GetKline(protocol.TypeKline30Minute, code, start, count)
}

func (q *queries) GetKline30MinuteAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKline30Minute, code)
}

func (q *queries) GetKline30MinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKline30Minute, code, stop)
}

func (q *queries) GetKline60Minute(code string, start, count uint16) (*KlineResp, error) {
	return q.source.GetKline(protocol.TypeKline60Minute, code, start, count)
}

func (q *queries) GetKline60MinuteAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKline60Minute, code)
}

func (q *queries) GetKline60MinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKline60Minute, code, stop)
}

func (q *queries) GetKlineDay(code string, start, count uint16) (*KlineResp, error) {
	return q.source.GetKline(protocol.TypeKlineDay, code, start, count)
}

func (q *queries) GetKlineDayAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineDay, code)
}

func (q *queries) GetKlineDayUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKlineDay, code, stop)
}

func (q *queries) GetKlineWeek(code string, start, count uint16) (*KlineResp, error) {
	return q.source.GetKline(protocol.TypeKlineWeek, code, start, count)
}

func (q *queries) GetKlineWeekAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineWeek, code)
}

func (q *queries) GetKlineWeekUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKlineWeek, code, stop)
}

func (q *queries) GetKlineMonth(code string, start, count uint16) (*KlineResp, error) {
	return q.source.GetKline(protocol.TypeKlineMonth, code, start, count)
}

func (q *queries) GetKlineMonthAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineMonth, code)
}

func (q *queries) GetKlineMonthUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKlineMonth, code, stop)
}

func (q *queries) GetKlineQuarter(code string, start, count uint16) (*KlineResp, error) {
	return q.source.GetKline(protocol.TypeKlineQuarter, code, start, count)
}

func (q *queries) GetKlineQuarterAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineQuarter, code)
}

func (q *queries) GetKlineQuarterUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKlineQuarter, code, stop)
}

func (q *queries) GetKlineYear(code string, start, count uint16) (*KlineResp, error) {
	return q.source.GetKline(protocol.TypeKlineYear, code, start, count)
}

func (q *queries) GetKlineYearAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineYear, code)
}

func (q *queries) GetKlineYearUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKlineYear, code, stop)
}

// GetKlineUntil 由近到远分页，只对每个时间点保留的版本检查停止条件。
func (q *queries) GetKlineUntil(category uint8, code string, stop func(Kline) bool) (*KlineResp, error) {
	if stop == nil {
		return nil, errors.New("K线停止条件不能为空")
	}
	return q.readKlinePages(category, code, stop, "")
}

func (q *queries) readKlinePages(category uint8, code string, stop func(Kline) bool, from string) (*KlineResp, error) {
	const pageSize = 700
	var out *KlineResp
	var pages [][]Kline
	var boundary string
	var seen map[string]struct{}
	var wireOrder bool
	var repeated bool
	var skipped int
	for start := uint64(0); ; {
		if start > math.MaxUint32 {
			return nil, errors.New("K线分页偏移超过协议 uint32 上限，历史未完整读取")
		}
		if err := q.context().Err(); err != nil {
			return nil, err
		}
		r, err := q.source.klinePage(category, code, uint32(start), pageSize)
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = &KlineResp{Instrument: r.Instrument, Category: r.Category}
			code = pinInstrumentCode(code, r.Instrument)
			if protocol.IsIntraday(r.Category) {
				rules, _ := r.Instrument.Rules()
				wireOrder = rules.MinuteClockWraps()
				if wireOrder {
					// 跨午夜时不能用页首尾的钟面值判断两页是否重叠。
					seen = make(map[string]struct{})
				}
			}
		}
		count := len(r.List) + r.Skipped
		// 服务端可能返回非末页的短页，读到空页才确认历史耗尽。
		if count == 0 {
			break
		}
		start += uint64(count)
		bars := r.List
		if len(bars) == 0 {
			// 空占位不代表历史结束，但也不能让异常的全占位响应无限推进。
			skipped += count
			if skipped > math.MaxUint16 {
				return nil, errors.New("扩展K线连续占位超过 65535 条，历史未完整读取")
			}
			continue
		}
		skipped = 0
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
				return nil, fmt.Errorf("扩展K线连续重复页，偏移 %d，历史未完整读取", start-uint64(count))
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
	return q.getMinute("", code)
}

func (q *queries) GetHistoryMinute(date, code string) (*MinuteResp, error) {
	if _, err := parseMarketDate(date); err != nil {
		return nil, err
	}
	return q.getMinute(date, code)
}

func (q *queries) getMinute(date, code string) (*MinuteResp, error) {
	return q.source.minutePage(date, code)
}

func (q *queries) GetTrade(code string, start, count uint16) (*TradeResp, error) {
	return q.getTrade("", code, start, count, false)
}

func (q *queries) GetHistoryTrade(date, code string, start, count uint16) (*TradeResp, error) {
	if _, err := parseMarketDate(date); err != nil {
		return nil, err
	}
	return q.getTrade(date, code, start, count, true)
}

func (q *queries) tradeInstrument(code string) (protocol.Instrument, error) {
	i, rules, err := q.source.instrument(code)
	if err != nil {
		return i, err
	}
	return i, checkTickRule(i, "分笔", rules.Trade)
}

func (q *queries) getTrade(date, code string, start, count uint16, checkDay bool) (*TradeResp, error) {
	if _, err := protocol.QuoteProtocol(code); err != nil {
		return nil, err
	}
	limit := uint16(1800)
	if date != "" {
		limit = 2000
	}
	if count == 0 || count > limit {
		return nil, fmt.Errorf("分笔单次数量必须为1..%d", limit)
	}
	i, err := q.tradeInstrument(code)
	if err != nil {
		return nil, err
	}
	code = pinInstrumentCode(code, i)
	if date != "" && checkDay {
		day, _ := time.Parse("20060102", date)
		target := day.Format(time.DateOnly)
		// 无对应日线时，服务器仍可能返回异常分笔，必须先确认交易日期。
		days, err := q.GetKlineDayUntil(code, func(k Kline) bool {
			d, _, _ := strings.Cut(k.Time, " ")
			return d <= target
		})
		if err != nil {
			return nil, fmt.Errorf("%s %s 查询分笔前检查日线: %w", code, date, err)
		}
		code = pinInstrumentCode(code, days.Instrument)
		out := &TradeResp{Instrument: days.Instrument, Date: date}
		if len(days.List) == 0 {
			return out, nil
		}
		sourceDate, _, _ := strings.Cut(days.List[0].Time, " ")
		if sourceDate != target {
			return out, nil
		}
	}
	return q.source.tradePage(date, code, start, count)
}

// TradingCalendar 由调用方提供证券对应市场的交易日；中国市场历史日历使用 metadata.Workday。
type TradingCalendar interface {
	Range(start, end time.Time, visit func(time.Time) bool)
}

func (q *queries) GetTradeAll(code string) (*TradeResp, error) {
	return q.tradeAll("", code, false)
}
func (q *queries) GetHistoryTradeDay(date, code string) (*TradeResp, error) {
	if _, err := parseMarketDate(date); err != nil {
		return nil, err
	}
	return q.tradeAll(date, code, true)
}

func (q *queries) tradeAll(date, code string, checkDay bool) (*TradeResp, error) {
	size := 1800
	if date != "" {
		size = 2000
	}
	var out *TradeResp
	for start := 0; start <= 65535; start += size {
		if err := q.context().Err(); err != nil {
			return nil, err
		}
		r, err := q.getTrade(date, code, uint16(start), uint16(size), checkDay && start == 0)
		if err != nil {
			return nil, err
		}
		if r.Count > size {
			return nil, errors.New("分笔响应数量超过请求数量")
		}
		if out == nil {
			out = &TradeResp{Instrument: r.Instrument, Date: r.Date}
			code = pinInstrumentCode(code, r.Instrument)
		}
		out.List = append(r.List, out.List...)
		out.Count = len(out.List)
		if r.Count < size {
			return out, nil
		}
	}
	return nil, errors.New("分笔分页偏移超过协议 uint16 上限，历史未完整读取")
}

func (q *queries) GetHistoryTradeFull(code string, calendar TradingCalendar) (*TradeResp, error) {
	return q.GetHistoryTradeBefore(code, calendar, time.Now())
}

// GetHistoryTradeBefore 按给定日历获取最早可用月线所在月份起的整日分笔；before 沿用日历的结束边界。
func (q *queries) GetHistoryTradeBefore(code string, calendar TradingCalendar, before time.Time) (*TradeResp, error) {
	if calendar == nil {
		return nil, errors.New("交易日历不能为空")
	}
	if v := reflect.ValueOf(calendar); v.Kind() == reflect.Pointer && v.IsNil() {
		return nil, errors.New("交易日历不能为空")
	}
	if before.IsZero() {
		return nil, errors.New("结束时间不能为空")
	}
	i, err := q.tradeInstrument(code)
	if err != nil {
		return nil, err
	}
	code = pinInstrumentCode(code, i)
	r, err := q.GetKlineMonthAll(code)
	if err != nil {
		return nil, err
	}
	out := &TradeResp{Instrument: r.Instrument, List: []Trade{}}
	if r.Count == 0 {
		return out, nil
	}
	code = pinInstrumentCode(code, r.Instrument)
	firstDate, _, _ := strings.Cut(r.List[0].Time, " ")
	route, _ := i.Exchange.Route()
	if route.Protocol == protocol.ProtocolStandard {
		before = before.In(protocol.Location())
	}
	first, err := time.ParseInLocation(time.DateOnly, firstDate, before.Location())
	if err != nil {
		return nil, fmt.Errorf("上市月份日期无效: %w", err)
	}
	start := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, before.Location())
	// 一轮历史查询共用日线日期校验，避免逐日从最新页重新扫描。
	days, err := q.GetKlineDayUntil(code, func(k Kline) bool {
		date, _, _ := strings.Cut(k.Time, " ")
		return date <= start.Format(time.DateOnly)
	})
	if err != nil {
		return nil, fmt.Errorf("%s 查询分笔前检查日线: %w", code, err)
	}
	dates := make(map[string]bool, len(days.List))
	for _, k := range days.List {
		date, _, _ := strings.Cut(k.Time, " ")
		dates[strings.ReplaceAll(date, "-", "")] = true
	}
	calendar.Range(start, before, func(day time.Time) bool {
		if err = q.context().Err(); err != nil {
			return false
		}
		if route.Protocol == protocol.ProtocolStandard {
			day = day.In(protocol.Location())
		}
		date := day.Format("20060102")
		if !dates[date] {
			return true
		}
		var trades *TradeResp
		for retry := 0; retry < 3; retry++ {
			trades, err = q.tradeAll(date, code, false)
			if err == nil {
				break
			}
		}
		if err != nil {
			return false
		}
		out.List = append(out.List, trades.List...)
		return true
	})
	if err != nil {
		return nil, err
	}
	out.Count = len(out.List)
	return out, nil
}

// Pin the market determined by the first page for the rest of a multi-request query.
func pinInstrumentCode(code string, i protocol.Instrument) string {
	if _, shared := protocol.LookupInstrument(code); shared {
		return i.QueryCode()
	}
	return code
}

func (q *queries) GetKlineMinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	resp, err := q.GetKlineUntil(protocol.TypeKlineMinute, code, stop)
	if err != nil {
		return nil, err
	}
	rules, ok := resp.Instrument.Rules()
	if !ok {
		return nil, fmt.Errorf("市场 %d 缺少品种规则", resp.Instrument.Exchange)
	}
	if len(rules.MinuteMiddlewares) == 0 {
		return resp, nil
	}
	rule, err := rules.Auction(resp.Instrument.Exchange)
	if err != nil {
		return nil, err
	}
	code = resp.Instrument.QueryCode()
	ks := make([]Kline, 0, len(resp.List)+1)
	for rest := resp.List; len(rest) > 0; {
		if err := q.context().Err(); err != nil {
			return nil, err
		}
		date, _, _ := strings.Cut(rest[0].Time, " ")
		n := 1
		prefix := date + " "
		for n < len(rest) && strings.HasPrefix(rest[n].Time, prefix) {
			n++
		}
		rows := rest[:n]
		rest = rest[n:]
		day := MinuteDay{Instrument: resp.Instrument, Rules: &rules, Date: date, Bars: make([]protocol.MinuteBar, n, n+1), LoadTrades: func() (*TradeResp, error) {
			if date == time.Now().In(rules.MinuteLocation(protocol.Location())).Format(time.DateOnly) {
				return q.GetTradeAll(code)
			}
			return q.GetHistoryTradeDay(strings.ReplaceAll(date, "-", ""), code)
		}}
		for j, k := range rows {
			day.Bars[j] = minuteBar(k)
			if rule.Start(k.Time) != k.Time {
				day.First = &rows[j]
			}
		}
		if err := day.Run(nil); err != nil {
			return nil, err
		}
		// 按位置带回协议原始字段。自定义函数可以校正业务时间，不能再按时间匹配。
		for j, bar := range day.Bars {
			if day.auction != nil && j == day.auctionIndex {
				ks = append(ks, withMinute(*day.auction, bar))
				continue
			}
			k := rows[0]
			rows = rows[1:]
			if day.auction != nil && j == day.auctionIndex+1 {
				k = *day.First
			}
			ks = append(ks, withMinute(k, bar))
		}
	}
	resp.List = ks
	resp.Count = len(ks)
	return resp, nil
}

// 只向市场规则提供统一量价，按需读取首分钟分笔，避免复制整日记录。
func splitAuction(rule *market.AuctionRule, minuteScale int64, at string, v Kline, trades []Trade) (Kline, Kline) {
	auction, continuous := rule.Split(market.AuctionBar{
		Open: v.Open, High: v.High, Low: v.Low, Close: v.Close, Volume: v.Volume, Amount: v.Amount,
	}, func(yield func(market.AuctionTrade) bool) {
		for _, tr := range trades {
			if !yield(market.AuctionTrade{Time: tr.Time, Price: tr.Price, Volume: tr.Volume, Amount: tr.Amount}) {
				break
			}
		}
	})
	var stamp time.Time
	var last float64
	if v.Standard != nil {
		stamp, last = v.Standard.Time.Add(-time.Minute), v.Standard.Last
	}
	// 前置中间件可修正业务量，但不能用修正量透支原首分钟的协议量。
	volume := auction.Volume / minuteScale
	if auction.Volume == 0 || (v.Standard != nil && volume > v.Standard.Volume) {
		// 没有可拆出的成交。沿用空分笔的无价标记，前收不作为竞价价格。
		empty := protocol.Trades(nil).Kline(stamp, 0)
		empty.Last = last
		return Kline{Time: at, Amount: new(float64), Standard: empty}, v
	}
	raw := &protocol.Kline{
		Time: stamp, Last: last, Volume: volume, Amount: *auction.Amount,
		Open: auction.Open, High: auction.High, Low: auction.Low, Close: auction.Close,
	}
	bar := Kline{
		Time: at, Open: auction.Open, High: auction.High, Low: auction.Low, Close: auction.Close,
		Volume: auction.Volume, Amount: auction.Amount, Standard: raw,
	}
	if tr := trades[0].Standard; tr != nil {
		raw.Order = tr.Number
	}
	rest := v
	rest.Open, rest.High, rest.Low, rest.Close = continuous.Open, continuous.High, continuous.Low, continuous.Close
	rest.Volume, rest.Amount = continuous.Volume, continuous.Amount
	if v.Standard != nil {
		standard := *v.Standard
		standard.Last = auction.Close
		standard.Open, standard.High, standard.Low, standard.Close = rest.Open, rest.High, rest.Low, rest.Close
		standard.Volume -= raw.Volume
		standard.Order = max(0, standard.Order-raw.Order)
		if rest.Amount != nil {
			standard.Amount = *rest.Amount
		} else {
			standard.Amount = max(0, standard.Amount-raw.Amount)
		}
		rest.Standard = &standard
	}
	return bar, rest
}
