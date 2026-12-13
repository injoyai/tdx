package pull

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/protocol"
)

// minuteFallback 仅供股票/ETF 使用；协议请求仍由已有客户端接口完成。
type minuteFallback struct {
	days   func(from time.Time) ([]tdx.Kline, error)
	trades func(day time.Time) (protocol.Trades, error)
}

type minuteFill struct {
	rows    []*model.KlineMinute
	through string
}

type minuteRepair struct {
	offGrid []string
	native  map[string]*model.KlineMinute
	blocked bool
}

// fill 从交易日零点开始，补已结束交易日的缺口并复核旧合成日。
// 本地数据参与合并，原生数据优先。
func (f *minuteFallback) fill(code model.Code, fromValue, endValue string,
	local, native []*model.KlineMinute, coverage *model.MinuteCoverage) (minuteFill, error) {
	instrument, err := code.Instrument()
	if err != nil {
		return minuteFill{}, err
	}
	rules, ok := instrument.Rules()
	route, _ := instrument.Exchange.Route()
	if !ok || !rules.TradeFallback || !route.Session.AuctionMinute() ||
		!rules.Trade.Fields.Price || !rules.Trade.Fields.Volume || rules.Trade.VolumeScale <= 0 ||
		!rules.DayFields.Volume || rules.Day.VolumeScale <= 0 {
		return minuteFill{}, fmt.Errorf("pull: %s 的交易时段或量价规则不支持 241 根分笔补线", code.Key())
	}
	from, err := time.ParseInLocation(protocol.TimeLayout, fromValue, protocol.Location())
	if err != nil {
		return minuteFill{}, err
	}
	end, err := time.ParseInLocation(protocol.TimeLayout, endValue, protocol.Location())
	if err != nil {
		return minuteFill{}, err
	}
	rows := make(map[string]*model.KlineMinute, len(local)+len(native))
	limit := minuteDay(end, from.Location())
	refresh := make(map[string]struct{})
	limitDate := limit.Format(time.DateOnly)
	offGrid := make(map[string]string)
	repairs := make(map[string]*minuteRepair)
	checkClock := func(at string) bool {
		clock := at[11:]
		if (clock >= "09:30" && clock <= "11:30") || (clock >= "13:01" && clock <= "15:00") {
			return true
		}
		date := at[:10]
		if first, exists := offGrid[date]; !exists || at < first {
			offGrid[date] = at
		}
		return false
	}
	for _, k := range local {
		rows[k.Time] = k
		if checkClock(k.Time) {
			continue
		}
		date := k.Time[:10]
		refresh[date] = struct{}{}
		if repairs[date] == nil {
			repairs[date] = &minuteRepair{native: make(map[string]*model.KlineMinute)}
		}
		repairs[date].offGrid = append(repairs[date].offGrid, k.Time)
	}
	for _, k := range native {
		date := k.Time[:10]
		repair := repairs[date]
		if !checkClock(k.Time) {
			if repair != nil {
				repair.blocked = true
			}
			continue
		}
		if repair != nil {
			if repair.native[k.Time] != nil {
				repair.blocked = true
			}
			repair.native[k.Time] = k
		}
		if old := rows[k.Time]; date < limitDate && minuteDayCovered(coverage, date) &&
			(old == nil || old.Volume != k.Volume || old.Source != k.Source) {
			refresh[date] = struct{}{}
		}
		rows[k.Time] = k
	}
	for date, repair := range repairs {
		if date >= limitDate || repair.blocked || len(repair.native) != 241 {
			delete(repairs, date)
		}
	}

	checkedThrough := endValue
	if end.After(limit) && (offGrid[limitDate] != "" || !hasMinuteDay(rows, limit, false)) {
		checkedThrough = limit.Format(protocol.TimeLayout)
	}
	// 同一天只检查一次；已读到的原生分钟也可能在历史窗口内部缺失。
	complete := make(map[string]bool)
	pending := make(map[string]struct{})
	hasTradeOrVolume := make(map[string]bool)
	for at, row := range rows {
		date := at[:10]
		if date >= limitDate || offGrid[date] != "" {
			continue
		}
		if row.Source == model.MinuteSourceTrade || row.Volume != 0 {
			hasTradeOrVolume[date] = true
		}
		if _, seen := complete[date]; seen {
			continue
		}
		day, err := time.ParseInLocation(time.DateOnly, date, from.Location())
		if err != nil {
			return minuteFill{}, err
		}
		_, changed := refresh[date]
		if hasMinuteDay(rows, day, !changed && minuteDayCovered(coverage, date)) {
			complete[date] = true
			delete(refresh, date)
		} else {
			complete[date] = false
			pending[date] = struct{}{}
		}
	}

	// 旧库可能缺失核验标记。任何需要复核的已有交易日都要在失败时
	// 恢复原记录，不能让本轮原生分钟与旧合成分钟混合提交。
	for _, k := range local {
		date := k.Time[:10]
		if _, recheck := pending[date]; recheck || offGrid[date] != "" {
			refresh[date] = struct{}{}
		}
	}
	fill := minuteFill{through: checkedThrough}
	var failures []error
	result := func() (minuteFill, error) {
		if len(refresh) > 0 {
			for _, k := range native {
				if _, failed := refresh[k.Time[:10]]; failed {
					delete(rows, k.Time)
				}
			}
			for _, k := range local {
				if _, failed := refresh[k.Time[:10]]; failed {
					rows[k.Time] = k
				}
			}
		}
		fill.rows = make([]*model.KlineMinute, 0, len(rows))
		for _, k := range rows {
			fill.rows = append(fill.rows, k)
		}
		sort.Slice(fill.rows, func(i, j int) bool { return fill.rows[i].Time < fill.rows[j].Time })
		for _, at := range slices.Sorted(maps.Values(offGrid)) {
			failures = append(failures, fmt.Errorf("pull: %s 分钟 %s 超出 241 根交易钟面", code.Key(), at))
		}
		return fill, errors.Join(failures...)
	}
	historyCovered := coverage != nil && coverage.TradeFallback && coverage.IntradayVolumeChecked &&
		coverage.From <= fromValue && coverage.Through >= limit.Format(protocol.TimeLayout)
	if len(repairs) == 0 && len(pending) == 0 && (!from.Before(limit) || historyCovered) {
		return result()
	}
	days, err := f.days(from)
	if err != nil {
		failures = append(failures, fmt.Errorf("pull: %s 获取兜底交易日: %w", code.Key(), err))
		return result()
	}
	volumes := make(map[time.Time]int64)
	for _, k := range days {
		day, err := time.ParseInLocation(time.DateOnly, k.Time, from.Location())
		if err != nil {
			failures = append(failures, err)
			return result()
		}
		if repair := repairs[k.Time]; repair != nil {
			delete(repairs, k.Time)
			volume := minuteDayVolume(repair.native, day, false)
			if volume <= 0 || k.Volume <= 0 || !sameDailyVolume(volume, k.Volume, rules.Day.VolumeScale) {
				failures = append(failures, fmt.Errorf("pull: %s %s 原生分钟与日线量无法核对，分钟 %d 股，日线 %d 股", code.Key(), k.Time, volume, k.Volume))
				continue
			}
			// 只移除已由完整原生交易日取代的异常行。
			for _, at := range repair.offGrid {
				delete(rows, at)
			}
			delete(refresh, k.Time)
			delete(offGrid, k.Time)
			complete[k.Time] = true
			continue
		}
		if day.Before(from) || !day.Before(limit) || offGrid[k.Time] != "" || complete[k.Time] || volumes[day] > 0 {
			continue
		}
		if k.Volume <= 0 {
			// 零量日线与已有零量原生分钟一致时，无须补线。
			if k.Volume == 0 && !hasTradeOrVolume[k.Time] {
				delete(pending, k.Time)
				delete(refresh, k.Time)
			}
			continue
		}
		volumes[day] = k.Volume
	}
	for _, day := range slices.SortedFunc(maps.Keys(volumes), time.Time.Compare) {
		volume := volumes[day]
		date := day.Format(time.DateOnly)
		delete(pending, date)
		trades, err := f.trades(day)
		if err != nil {
			failures = append(failures, fmt.Errorf("pull: %s %s 分笔拉取: %w", code.Key(), day.Format("20060102"), err))
			continue
		}
		ks, err := tradesToMinutes(day, trades, volume, rules)
		if err == nil {
			err = mergeTradeMinutes(rows, ks)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("pull: %s %s 分笔补分钟: %w", code.Key(), day.Format("20060102"), err))
		} else {
			delete(refresh, date)
		}
	}
	for _, date := range slices.Sorted(maps.Keys(pending)) {
		failures = append(failures, fmt.Errorf("pull: %s %s 分钟缺少可用于复核的日线", code.Key(), date))
	}
	return result()
}

func minuteDay(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
}

func minuteDayCovered(coverage *model.MinuteCoverage, date string) bool {
	return coverage != nil && coverage.TradeFallback && coverage.IntradayVolumeChecked &&
		coverage.From <= date+" 09:30" && coverage.Through > date+" 15:00"
}

// hasMinuteDay 要求钟面齐全且有有效盘中量。只有已核验的合成记录能直接复用。
func hasMinuteDay(rows map[string]*model.KlineMinute, day time.Time, allowTrade bool) bool {
	return minuteDayVolume(rows, day, allowTrade) > 0
}

func minuteDayVolume(rows map[string]*model.KlineMinute, day time.Time, allowTrade bool) int64 {
	var sum int64
	for minute := 570; minute <= 900; minute++ {
		if minute > 690 && minute <= 780 {
			continue
		}
		at := day.Add(time.Duration(minute) * time.Minute)
		row := rows[at.Format(protocol.TimeLayout)]
		if row == nil || row.Volume < 0 || row.Volume > math.MaxInt64-sum || (!allowTrade && row.Source == model.MinuteSourceTrade) {
			return 0
		}
		sum += row.Volume
	}
	return sum
}

// 标准股票和基金的日线数量槽按 float32 存储手数。用同一精度比较，
// 同时保留合成和入库记录中的原始股数。
func sameDailyVolume(shares, daily, dayScale int64) bool {
	return float32(float64(shares)/float64(dayScale)) == float32(float64(daily)/float64(dayScale))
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

// tradesToMinutes 复用 Trades.Klines 的 241 根规则；合成值是近似值。
// 按请求交易日的时区校验时间，不重新标记分笔的时区。
func tradesToMinutes(day time.Time, trades protocol.Trades, dailyVolume int64, rules protocol.InstrumentRules) ([]*model.KlineMinute, error) {
	if len(trades) == 0 {
		return nil, errors.New("历史分笔为空，保留缺口")
	}
	scale := rules.Trade.VolumeScale
	normalized := make(protocol.Trades, 0, len(trades))
	var allLots, sessionLots int64
	for _, trade := range trades {
		if trade == nil {
			return nil, errors.New("历史分笔包含空记录")
		}
		at := trade.Time.In(day.Location())
		y, m, d := at.Date()
		minute := at.Hour()*60 + at.Minute()
		inSession := (minute >= 565 && minute <= 690) || (minute >= 780 && minute <= 900)
		afterClose := minute >= 15*60+5 && minute <= 15*60+30
		if y != day.Year() || m != day.Month() || d != day.Day() ||
			!(trade.Price > 0) || math.IsInf(trade.Price, 0) || trade.Volume < 0 ||
			(!inSession && !afterClose) || int64(trade.Volume) > math.MaxInt64/scale-allLots ||
			int64(trade.Volume) > math.MaxInt64/protocol.SharesPerLot {
			return nil, errors.New("历史分笔日期、时间或量价无效")
		}
		allLots += int64(trade.Volume)
		if afterClose {
			continue
		}
		copy := *trade
		copy.Time = at.Truncate(time.Minute)
		normalized = append(normalized, &copy)
		sessionLots += int64(trade.Volume)
	}
	if sessionLots == 0 {
		return nil, errors.New("历史分笔没有有效成交量，保留缺口")
	}
	sessionVolume, totalVolume := sessionLots*scale, allLots*scale
	// 只有盘中分笔能进入 241 根。盘后量与缺少的盘中量可能恰好相抵，
	// 因此含盘后合计仅用于诊断。
	if !sameDailyVolume(sessionVolume, dailyVolume, rules.Day.VolumeScale) {
		return nil, fmt.Errorf("盘中分笔成交量与日线不一致，盘中 %d 股，含盘后 %d 股，日线 %d 股", sessionVolume, totalVolume, dailyVolume)
	}
	sort.SliceStable(normalized, func(i, j int) bool { return normalized[i].Time.Before(normalized[j].Time) })
	ks := normalized.Klines()
	out := make([]*model.KlineMinute, 0, len(ks))
	for _, k := range ks {
		volume, amount := tradeBarValues(k, rules.Trade)
		out = append(out, &model.KlineMinute{
			Time: k.Time.Format(protocol.TimeLayout), Open: k.Open, High: k.High,
			Low: k.Low, Close: k.Close, Volume: volume,
			Amount: &amount, Source: model.MinuteSourceTrade,
		})
	}
	return out, nil
}
