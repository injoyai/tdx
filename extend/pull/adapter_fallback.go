package pull

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/protocol"
)

// 分笔补线与 Trades.Klines 使用同一份市场分钟表。
var fallbackMinutes = func() []string {
	minutes := protocol.DomesticSession.MinuteGrid()
	clocks := make([]string, len(minutes))
	for j, m := range minutes {
		clocks[j] = fmt.Sprintf("%02d:%02d", m/60, m%60)
	}
	return clocks
}()

// minuteFallback 为声明了分笔补线的品种提供按日查询和待拆分的原生首分钟。
type minuteFallback struct {
	rules  *protocol.InstrumentRules
	days   func(from time.Time) ([]tdx.Kline, error)
	trades func(day time.Time) (*tdx.TradeResp, error)
	first  map[string]tdx.Kline
}

type minuteFill struct {
	rows    []*model.KlineMinute
	through string
	extra   int
}

// fill 按交易日合并。整天没有原生分钟的日期由日线提供，盘中日只处理竞价。
func (f *minuteFallback) fill(code model.Code, fromValue, endValue string,
	local, native []*model.KlineMinute, coverage *model.MinuteCoverage) (minuteFill, error) {
	i, err := code.Instrument()
	if err != nil {
		return minuteFill{}, err
	}
	var rules protocol.InstrumentRules
	if f.rules != nil {
		rules = *f.rules
	} else {
		var ok bool
		rules, ok = i.Rules()
		if !ok {
			return minuteFill{}, fmt.Errorf("pull: %s 缺少品种规则", code.Key())
		}
	}
	route, _ := i.Exchange.Route()
	if !rules.MinuteMiddlewares.Has(protocol.TradeFallback) || !route.Session.AuctionMinute() ||
		!rules.Trade.Fields.Price || !rules.Trade.Fields.Volume || rules.Trade.VolumeScale <= 0 ||
		!rules.DayFields.Volume || rules.Day.VolumeScale <= 0 {
		return minuteFill{}, fmt.Errorf("pull: %s 的交易时段或量价规则不支持分笔补线", code.Key())
	}
	from, err := time.ParseInLocation(protocol.TimeLayout, fromValue, protocol.Location())
	if err != nil {
		return minuteFill{}, err
	}
	end, err := time.ParseInLocation(protocol.TimeLayout, endValue, protocol.Location())
	if err != nil {
		return minuteFill{}, err
	}
	limit := minuteDay(end, from.Location())
	limitDate := limit.Format(time.DateOnly)
	type batch struct{ local, native []*model.KlineMinute }
	batches := make(map[string]*batch)
	get := func(date string) *batch {
		if batches[date] == nil {
			batches[date] = &batch{}
		}
		return batches[date]
	}
	for _, k := range local {
		b := get(k.Time[:10])
		b.local = append(b.local, k)
	}
	for _, k := range native {
		b := get(k.Time[:10])
		b.native = append(b.native, k)
	}
	// 已认证的范围只需在原生更正或发现缺口时回查日线。
	daily := sync.OnceValues(func() (map[string]int64, error) {
		days, err := f.days(from)
		if err != nil {
			return nil, fmt.Errorf("获取兜底交易日: %w", err)
		}
		volumes := make(map[string]int64)
		for _, k := range days {
			day, err := time.ParseInLocation(time.DateOnly, k.Time, from.Location())
			if err != nil {
				return nil, err
			}
			if !day.Before(from) && day.Before(limit) && volumes[k.Time] <= 0 {
				volumes[k.Time] = k.Volume
			}
		}
		return volumes, nil
	})
	var failures []error
	historyCovered := coverage != nil && coverage.TradeFallback && coverage.IntradayVolumeChecked &&
		coverage.From <= fromValue && coverage.Through >= limit.Format(protocol.TimeLayout)
	if from.Before(limit) && !historyCovered {
		volumes, err := daily()
		if err != nil {
			failures = append(failures, err)
		}
		for date, v := range volumes {
			if v > 0 {
				get(date)
			}
		}
	}
	fill := minuteFill{through: endValue}
	if end.After(limit) {
		fill.through = limit.Format(protocol.TimeLayout)
	}
	for _, date := range slices.Sorted(maps.Keys(batches)) {
		b := batches[date]
		day, err := time.ParseInLocation(time.DateOnly, date, from.Location())
		if err != nil {
			return minuteFill{}, err
		}
		processor := tdx.MinuteDay{Instrument: i, Rules: &rules, Date: date, LoadTrades: func() (*tdx.TradeResp, error) { return f.trades(day) }}
		processor.Bars = make([]protocol.MinuteBar, len(b.native), len(b.native)+1)
		for j, row := range b.native {
			processor.Bars[j] = protocol.MinuteBar(*row)
		}
		if first, ok := f.first[date]; ok {
			processor.First = &first
		}
		var rows map[string]*model.KlineMinute
		var fillErr error
		err = processor.Run(func(ctx *protocol.MinuteContext, synthesize func(int64) (protocol.Klines, error)) error {
			native := make([]*model.KlineMinute, len(ctx.Bars))
			for j := range ctx.Bars {
				native[j] = (*model.KlineMinute)(&ctx.Bars[j])
			}
			fill.extra += len(native) - len(b.native)
			var volume int64
			rows, volume, fillErr = mergeMinuteDay(day, date < limitDate, b.local, native, coverage, rules, daily)
			if fillErr == nil && volume > 0 {
				var synthetic protocol.Klines
				synthetic, fillErr = synthesize(volume)
				if fillErr == nil {
					fillErr = mergeTradeMinutes(rows, syntheticMinutes(synthetic, rules))
				}
			}
			if fillErr != nil {
				return fillErr
			}
			// 后续中间件按时间顺序处理已合并的分钟。
			ctx.Bars = make([]protocol.MinuteBar, 0, len(rows))
			for _, row := range rows {
				ctx.Bars = append(ctx.Bars, protocol.MinuteBar(*row))
			}
			sort.Slice(ctx.Bars, func(i, j int) bool { return ctx.Bars[i].Time < ctx.Bars[j].Time })
			return nil
		})
		if err != nil {
			if fillErr == nil {
				return minuteFill{}, fmt.Errorf("pull: %s %s 分钟中间件: %w", code.Key(), date, err)
			}
			failures = append(failures, fmt.Errorf("pull: %s %s: %w", code.Key(), date, err))
			// 复核失败时保留完整旧快照，避免新原生行混入旧合成日。
			if len(b.local) > 0 {
				fill.rows = append(fill.rows, b.local...)
				continue
			}
			for _, row := range rows {
				fill.rows = append(fill.rows, row)
			}
			continue
		}
		if date == limitDate && hasMinuteDay(rows, day, false) {
			fill.through = endValue
		}
		for j := range processor.Bars {
			fill.rows = append(fill.rows, (*model.KlineMinute)(&processor.Bars[j]))
		}
	}
	sort.Slice(fill.rows, func(i, j int) bool { return fill.rows[i].Time < fill.rows[j].Time })
	return fill, errors.Join(failures...)
}

func mergeMinuteDay(day time.Time, historical bool, local, native []*model.KlineMinute, coverage *model.MinuteCoverage,
	rules protocol.InstrumentRules, daily func() (map[string]int64, error)) (map[string]*model.KlineMinute, int64, error) {
	date := day.Format(time.DateOnly)
	rows := make(map[string]*model.KlineMinute, len(local)+len(native))
	var oldOffGrid, newOffGrid string
	check := func(k *model.KlineMinute, off *string) bool {
		if _, ok := slices.BinarySearch(fallbackMinutes, k.Time[11:]); ok {
			return true
		}
		if *off == "" || k.Time < *off {
			*off = k.Time
		}
		return false
	}
	for _, k := range local {
		if check(k, &oldOffGrid) {
			rows[k.Time] = k
		}
	}
	oldFirst := rows[date+" "+fallbackMinutes[1]]
	checked := minuteDayCovered(coverage, date)
	for _, k := range native {
		if !check(k, &newOffGrid) {
			continue
		}
		if old := rows[k.Time]; old == nil || old.Volume != k.Volume || old.Source != k.Source {
			checked = false
		}
		rows[k.Time] = k
	}
	if newOffGrid != "" {
		if oldOffGrid != "" {
			newOffGrid = min(oldOffGrid, newOffGrid)
		}
		return rows, 0, fmt.Errorf("分钟 %s 超出交易时段", newOffGrid)
	}
	if oldOffGrid != "" {
		// 只有无重复且整日成交量核对通过的完整原生响应才可替换旧异常日。
		original := make(map[string]*model.KlineMinute, len(native))
		for _, k := range native {
			original[k.Time] = k
		}
		if !historical || len(native) != len(fallbackMinutes) || len(original) != len(native) {
			return rows, 0, fmt.Errorf("分钟 %s 超出交易时段", oldOffGrid)
		}
		volumes, err := daily()
		volume := minuteDayVolume(original, day, false)
		if err != nil || volume <= 0 || volumes[date] <= 0 || !rules.MatchesDayVolume(volume, volumes[date]) {
			return rows, 0, errors.Join(err, fmt.Errorf("分钟 %s 超出交易时段，原生分钟与日线量无法核对，分钟 %d 股，日线 %d 股", oldOffGrid, volume, volumes[date]))
		}
		return original, 0, nil
	}
	if err := checkAuctionOverlap(local, native, nil); err != nil {
		// 仅补线时，合成竞价可以与原样返回的原生首分钟共存。
		// 缺少整日核验标记时仍走下方的日线、分笔复核。
		auction := rows[date+" "+fallbackMinutes[0]]
		if !historical || auction == nil || auction.Source != model.MinuteSourceTrade ||
			oldFirst == nil || oldFirst.Source != "" || !reflect.DeepEqual(oldFirst, rows[oldFirst.Time]) {
			return rows, 0, err
		}
	}
	if !historical || hasMinuteDay(rows, day, checked) {
		return rows, 0, nil
	}
	volumes, err := daily()
	if err != nil {
		return rows, 0, err
	}
	volume, ok := volumes[date]
	if ok && volume == 0 {
		for _, row := range rows {
			if row.Source == model.MinuteSourceTrade || row.Volume != 0 {
				ok = false
				break
			}
		}
		if ok {
			return rows, 0, nil
		}
	}
	if !ok || volume <= 0 {
		return rows, 0, errors.New("分钟缺少可用于复核的日线")
	}
	return rows, volume, nil
}

func minuteDay(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
}

func minuteDayCovered(coverage *model.MinuteCoverage, date string) bool {
	return coverage != nil && coverage.TradeFallback && coverage.IntradayVolumeChecked &&
		coverage.From <= date+" "+fallbackMinutes[0] && coverage.Through > date+" "+fallbackMinutes[len(fallbackMinutes)-1]
}

// hasMinuteDay 要求钟面齐全且有有效盘中量。只有已核验的合成记录能直接复用。
func hasMinuteDay(rows map[string]*model.KlineMinute, day time.Time, allowTrade bool) bool {
	return minuteDayVolume(rows, day, allowTrade) > 0
}

func minuteDayVolume(rows map[string]*model.KlineMinute, day time.Time, allowTrade bool) int64 {
	var sum int64
	date := day.Format(time.DateOnly) + " "
	for _, clock := range fallbackMinutes {
		row := rows[date+clock]
		if row == nil || row.Volume < 0 || row.Volume > math.MaxInt64-sum || (!allowTrade && row.Source == model.MinuteSourceTrade) {
			return 0
		}
		sum += row.Volume
	}
	return sum
}

// 调用方已拒绝钟面外的日期。这里核对所有将保留的原生分钟
// 与被替代的分笔分钟总量，因此最终写入的整日量与合成量相同。
func mergeTradeMinutes(rows map[string]*model.KlineMinute, trades []*model.KlineMinute) error {
	var nativeVolume, replacedVolume int64
	for _, k := range trades {
		old := rows[k.Time]
		if old == nil || old.Source == model.MinuteSourceTrade {
			continue
		}
		if old.Volume < 0 || old.Volume > math.MaxInt64-nativeVolume {
			return fmt.Errorf("原生分钟 %s 的成交量无效或汇总溢出", k.Time)
		}
		nativeVolume += old.Volume
		replacedVolume += k.Volume
	}
	if nativeVolume != replacedVolume {
		return fmt.Errorf("原生分钟与对应分笔分钟合计不一致，原生 %d 股，分笔 %d 股", nativeVolume, replacedVolume)
	}
	for _, k := range trades {
		if old := rows[k.Time]; old == nil || old.Source == model.MinuteSourceTrade {
			rows[k.Time] = k
		}
	}
	return nil
}

func syntheticMinutes(ks protocol.Klines, rules protocol.InstrumentRules) []*model.KlineMinute {
	out := make([]*model.KlineMinute, 0, len(ks))
	for _, k := range ks {
		volume, amount := tradeBarValues(k, rules.Trade)
		out = append(out, &model.KlineMinute{
			Time: k.Time.Format(protocol.TimeLayout), Open: k.Open, High: k.High,
			Low: k.Low, Close: k.Close, Volume: volume,
			Amount: &amount, Source: model.MinuteSourceTrade,
		})
	}
	return out
}
