package pull

import (
	"fmt"
	"sort"
	"time"

	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/protocol"
)

// CalendarPeriod 为日历对齐的日线合并周期。
type CalendarPeriod string

const (
	CalendarWeek    CalendarPeriod = "week" // ISO 周，周一开始
	CalendarMonth   CalendarPeriod = "month"
	CalendarQuarter CalendarPeriod = "quarter"
	CalendarYear    CalendarPeriod = "year"
)

// DayToCalendar 按源日期的日历周/月/季/年合并，不填补缺失交易日。
// 输入无需排序；不修改输入。源日期取最后实际记录。
func DayToCalendar(ks []*model.KlineDay, period CalendarPeriod) ([]*model.KlineDay, error) {
	switch period {
	case CalendarWeek, CalendarMonth, CalendarQuarter, CalendarYear:
	default:
		return nil, fmt.Errorf("pull: 不支持的日历周期 %q", period)
	}
	if err := model.ValidateDays("", ks); err != nil {
		return nil, err
	}
	input := append([]*model.KlineDay(nil), ks...)
	sort.SliceStable(input, func(i, j int) bool { return input[i].Time < input[j].Time })
	key := func(k *model.KlineDay) string {
		t, _ := time.Parse(time.DateOnly, k.Time)
		y, m, _ := t.Date()
		switch period {
		case CalendarWeek:
			y, w := t.ISOWeek()
			return fmt.Sprintf("%d-W%d", y, w)
		case CalendarMonth:
			return fmt.Sprintf("%d-%d", y, m)
		case CalendarQuarter:
			return fmt.Sprintf("%d-Q%d", y, (int(m)-1)/3)
		default:
			return fmt.Sprint(y)
		}
	}
	var out []*model.KlineDay
	for start := 0; start < len(input); {
		end, group := start+1, key(input[start])
		for end < len(input) && key(input[end]) == group {
			end++
		}
		k := *DayToPeriod(input[start:end], end-start)[0]
		out = append(out, &k)
		start = end
	}
	return out, nil
}

// TradingSession 表示与输入分钟线使用同一钟面的一段连续交易时段，分钟数从 00:00 起算。
// EndMinute<StartMinute 表示跨午夜（例如 21:00 到次日 02:30）；结束可为 1440。
// 开始时刻的独立记录（如 A 股集合竞价 09:30）单独保留，其余按收盘时刻 (start,end] 分桶。
type TradingSession struct {
	StartMinute int
	EndMinute   int
}

// MinuteToSessions 按源日期时分和交易时段对齐 N 分钟线，不跨时段、不填造缺失分钟。
// 按交易顺序传入时段。声明 MinuteClockWrap 的品种以源日期分组，午夜后仍属于同一日期。
// 其他品种按自然时间排序，跨午夜时段归入开始日。输出保留每组末根的原始时间。
// 输入无需排序，不修改输入；时段外数据报错，避免悄悄丢量。
func MinuteToSessions(instrument protocol.Instrument, ks []*model.KlineMinute, n int, sessions []TradingSession) ([]*model.KlineMinute, error) {
	if n <= 0 {
		return nil, fmt.Errorf("pull: 分钟周期必须大于零")
	}
	if len(sessions) == 0 {
		return nil, fmt.Errorf("pull: 交易时段不能为空")
	}
	rules, ok := instrument.Rules()
	if !ok {
		return nil, fmt.Errorf("pull: 无法获取 %s 的品种规则", instrument)
	}
	wrap := rules.MinuteClockWraps()
	type slot struct {
		session, elapsed int
	}
	var clock [1440]slot
	for i, s := range sessions {
		if s.StartMinute < 0 || s.StartMinute >= 1440 || s.EndMinute < 0 || s.EndMinute > 1440 || s.StartMinute == s.EndMinute {
			return nil, fmt.Errorf("pull: 无效交易时段 %+v", s)
		}
		end := s.EndMinute
		if end < s.StartMinute {
			end += 1440
		}
		for m := s.StartMinute; m <= end; m++ {
			// 全天时段的首尾是同一分钟，只检查一次，避免将自身误判为重叠。
			if m == end && m-s.StartMinute == 1440 {
				continue
			}
			if clock[m%1440].session != 0 {
				return nil, fmt.Errorf("pull: 交易时段重叠")
			}
			clock[m%1440] = slot{session: i + 1, elapsed: m - s.StartMinute}
		}
	}
	type minute struct {
		bar  *model.KlineMinute
		date string
		slot
	}
	input := make([]minute, len(ks))
	for i, k := range ks {
		if k == nil {
			return nil, fmt.Errorf("pull: nil 分钟线")
		}
		t, err := time.Parse(protocol.TimeLayout, k.Time)
		if err != nil || t.Format(protocol.TimeLayout) != k.Time {
			return nil, fmt.Errorf("pull: 无效源时间 %q", k.Time)
		}
		m := t.Hour()*60 + t.Minute()
		s := clock[m]
		if s.session == 0 {
			return nil, fmt.Errorf("pull: %s 不在配置的交易时段内", k.Time)
		}
		date := k.Time[:10]
		// 只有按自然日记时的来源，凌晨段才需要回到前一天找时段起点。
		if !wrap && m < sessions[s.session-1].StartMinute {
			date = t.AddDate(0, 0, -1).Format(time.DateOnly)
		}
		input[i] = minute{bar: k, date: date, slot: s}
	}
	sort.SliceStable(input, func(i, j int) bool {
		a, b := input[i], input[j]
		if !wrap {
			return a.bar.Time < b.bar.Time
		}
		if a.date != b.date {
			return a.date < b.date
		}
		if a.session != b.session {
			return a.session < b.session
		}
		return a.elapsed < b.elapsed
	})
	type bucket struct {
		date           string
		session, index int
	}
	var previous bucket
	var group []*model.KlineMinute
	var out []*model.KlineMinute
	for _, k := range input {
		index := -1 // 开始时刻单独保留
		if k.elapsed > 0 {
			index = (k.elapsed - 1) / n
		}
		current := bucket{k.date, k.session, index}
		if len(group) > 0 && current != previous {
			out = append(out, mergeMinutes(group))
			group = group[:0]
		}
		group = append(group, k.bar)
		previous = current
	}
	if len(group) > 0 {
		out = append(out, mergeMinutes(group))
	}
	return out, nil
}
