package tdx

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
)

func (q *queries) GetKlineMinute(code string, start, count uint16) (*KlineResp, error) {
	return q.source.GetKline(protocol.TypeKlineMinute, code, start, count)
}

func (q *queries) GetKlineMinuteAll(code string) (*KlineResp, error) {
	return q.GetKlineAll(protocol.TypeKlineMinute, code)
}

func (q *queries) GetKlineMinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error) {
	return q.GetKlineUntil(protocol.TypeKlineMinute, code, stop)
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
	for start := 0; ; {
		if start > 65535 {
			return nil, errors.New("K线分页偏移超过协议 uint16 上限，历史未完整读取")
		}
		if err := q.context().Err(); err != nil {
			return nil, err
		}
		r, err := q.source.GetKline(category, code, uint16(start), pageSize)
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = &KlineResp{Instrument: r.Instrument, Category: r.Category}
			code = pinInstrumentCode(code, r.Instrument)
		}
		count := len(r.List) + r.Skipped
		// 服务端可能返回非末页的短页，读到空页才确认历史耗尽。
		if count == 0 {
			break
		}
		start += count
		bars := r.List
		if len(bars) == 0 {
			continue
		}
		if !slices.IsSortedFunc(bars, compareKlineTime) {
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
			}
		}
		if first < len(bars) {
			pages = append(pages, bars[first:])
		}
		if boundary != "" || pastRange {
			break
		}
	}
	if from != "" {
		boundary = from
	}
	out.List = mergeKlinePages(pages, boundary)
	out.Count = len(out.List)
	return out, nil
}

func compareKlineTime(a, b Kline) int { return strings.Compare(a.Time, b.Time) }

func mergeKlinePages(pages [][]Kline, boundary string) []Kline {
	// 从旧页到新页只拼接一次。正常分页拼接后已经严格升序。
	var list []Kline
	if len(pages) == 1 {
		list = pages[0]
	} else {
		slices.Reverse(pages)
		list = slices.Concat(pages...)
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
				current.Last = last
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

func (q *queries) GetKlineMinute241Until(code string, stop func(Kline) bool) (*KlineResp, error) {
	i, info, err := instrumentInfo(code)
	if err != nil {
		return nil, err
	}
	rule := info.Kline(protocol.TypeKlineMinute, protocol.KlinePage)
	if info.Protocol != protocol.ProtocolStandard || !rule.Supported || !rule.SplitAuction {
		return nil, fmt.Errorf("241分钟线仅适用于标准股票/ETF；其他品种使用 GetKlineMinuteUntil")
	}
	route, _ := i.Exchange.Route()
	if !route.Session.AuctionMinute() {
		return nil, fmt.Errorf("241分钟线不适用于市场 %d 的交易时段；该品种使用 GetKlineMinuteUntil", i.Exchange)
	}
	resp, err := q.GetKlineMinuteUntil(code, stop)
	if err != nil {
		return nil, err
	}
	if len(resp.List) == 0 {
		return resp, nil
	}
	ks := []Kline{}
	for _, record := range resp.List {
		if err := q.context().Err(); err != nil {
			return nil, err
		}
		if !strings.HasSuffix(record.Time, " 09:31") {
			ks = append(ks, record)
			continue
		}
		var tr *TradeResp
		day := strings.ReplaceAll(record.Time[:10], "-", "")
		if record.Time[:10] == time.Now().In(protocol.Location()).Format(time.DateOnly) {
			tr, err = q.GetTradeAll(code)
		} else {
			tr, err = q.GetHistoryTradeDay(day, code)
		}
		if err != nil {
			return nil, err
		}
		bar, rest := splitMinute241(record, tr.List)
		ks = append(ks, bar, rest)
	}
	resp.List = ks
	resp.Count = len(ks)
	return resp, nil
}

// splitMinute241 从首根 09:31 记录中拆出 09:30 竞价记录。
// 返回值均为副本，不修改输入记录及其 Standard 指针。
// 竞价金额按契约明确的统一口径计算：优先使用分笔现金额，否则用价格乘换算后的业务量，
// 不再套用标准协议固定每手百股算法，以遵循各市场已声明的数量倍率。
func splitMinute241(v Kline, trades []Trade) (bar Kline, rest Kline) {
	last := 0.0
	var at time.Time
	if v.Standard != nil {
		last = v.Standard.Last
		at = time.Date(v.Standard.Time.Year(), v.Standard.Time.Month(), v.Standard.Time.Day(), 9, 30, 0, 0, v.Standard.Time.Location())
	}
	zero := 0.0
	bar = Kline{
		Time: v.Time[:10] + " 09:30", Amount: &zero,
		Standard: &protocol.Kline{Time: at, Last: last},
	}
	rest = v
	if len(trades) == 0 || trades[0].Time >= "09:30:00" {
		return bar, rest
	}
	auction := trades[0]
	if auction.Price == nil || !(*auction.Price > 0) || math.IsInf(*auction.Price, 0) ||
		auction.Volume <= 0 || auction.Volume > v.Volume {
		return bar, rest
	}
	price := *auction.Price
	auctionTotal := minuteTradeAmount(auction)
	if auctionTotal == nil {
		return bar, rest
	}
	remaining := v.Volume - auction.Volume
	prices, continuousTotal := splitMinuteTrades(v, trades[1:], price, remaining)
	if continuousTotal == nil {
		return bar, rest
	}
	amount, _ := auctionTotal.Float64()
	continuousAmount, _ := continuousTotal.Float64()
	if math.IsInf(amount, 0) || math.IsInf(continuousAmount, 0) {
		return bar, rest
	}
	if v.Amount != nil {
		// float32 只编码整根分钟的总额。把这一次舍入留在金额较大的部分。
		encoded, _ := new(big.Rat).Add(auctionTotal, continuousTotal).Float32()
		if math.IsInf(*v.Amount, 0) || float64(encoded) != *v.Amount {
			return bar, rest
		}
		if amount >= continuousAmount {
			amount = *v.Amount - continuousAmount
		} else {
			continuousAmount = *v.Amount - amount
		}
	}
	bar.Open, bar.High, bar.Low, bar.Close, bar.Volume = price, price, price, price, auction.Volume
	bar.Amount = &amount
	raw := bar.Standard
	raw.Open, raw.High, raw.Low, raw.Close, raw.Amount = price, price, price, price, amount
	if auction.Standard != nil {
		raw.Order, raw.Volume = auction.Standard.Number, int64(auction.Standard.Volume)
	}
	rest.Open, rest.High, rest.Low, rest.Close = prices.Open, prices.High, prices.Low, prices.Close
	rest.Volume = remaining
	if v.Amount != nil {
		rest.Amount = &continuousAmount
	}
	if v.Standard != nil {
		standard := *v.Standard
		standard.Last = price
		standard.Open, standard.High, standard.Low, standard.Close = rest.Open, rest.High, rest.Low, rest.Close
		standard.Volume = max(0, standard.Volume-raw.Volume)
		standard.Order = max(0, standard.Order-raw.Order)
		if v.Amount != nil {
			standard.Amount = continuousAmount
		} else {
			standard.Amount = max(0, standard.Amount-amount)
		}
		rest.Standard = &standard
	}
	return bar, rest
}

func minuteTradeAmount(trade Trade) *big.Rat {
	if trade.Amount != nil {
		if *trade.Amount < 0 {
			return nil
		}
		return new(big.Rat).SetFloat64(*trade.Amount)
	}
	const millsPerYuan = 1000
	units := math.Round(*trade.Price * millsPerYuan)
	if !(units >= 1 && units < 1<<63) {
		return nil
	}
	price := big.NewRat(int64(units), millsPerYuan)
	return price.Mul(price, new(big.Rat).SetInt64(trade.Volume))
}

// splitMinuteTrades 要求分笔能还原原生首分钟。原分钟四价均为竞价时，
// 缺少分笔的余量也只能以该价格成交。
func splitMinuteTrades(v Kline, trades []Trade, auction float64, remaining int64) (Kline, *big.Rat) {
	equal := func(a, b float64) bool { return math.Abs(a-b) <= 1e-9 }
	if !equal(v.Open, auction) {
		return Kline{}, nil
	}
	flat := equal(v.High, auction) && equal(v.Low, auction) && equal(v.Close, auction)
	var continuous Kline
	var amount big.Rat
	for _, trade := range trades {
		if trade.Time < "09:30:00" {
			return Kline{}, nil // 还有其他尚未归入竞价栏的成交。
		}
		if trade.Time >= "09:31:00" {
			break
		}
		if trade.Price == nil || !(*trade.Price > 0) || trade.Volume <= 0 || trade.Volume > remaining-continuous.Volume {
			return Kline{}, nil
		}
		price := *trade.Price
		if math.IsInf(price, 0) || (flat && !equal(price, auction)) {
			return Kline{}, nil
		}
		turnover := minuteTradeAmount(trade)
		if turnover == nil {
			return Kline{}, nil
		}
		if continuous.Volume == 0 {
			continuous.Open, continuous.High, continuous.Low = price, price, price
		}
		continuous.High = max(continuous.High, price)
		continuous.Low = min(continuous.Low, price)
		continuous.Close = price
		continuous.Volume += trade.Volume
		amount.Add(&amount, turnover)
	}
	if flat {
		if gap := remaining - continuous.Volume; gap > 0 {
			turnover := minuteTradeAmount(Trade{Price: &auction, Volume: gap})
			if turnover == nil {
				return Kline{}, nil
			}
			amount.Add(&amount, turnover)
		}
		return v, &amount
	}
	if continuous.Volume != remaining || !equal(continuous.Close, v.Close) ||
		!equal(max(continuous.High, auction), v.High) || !equal(min(continuous.Low, auction), v.Low) {
		return Kline{}, nil
	}
	return continuous, &amount
}
