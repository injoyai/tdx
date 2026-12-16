package market

import "fmt"

// TradingSession describes the intraday clock used by layouts that derive
// minute timestamps from record order. Values are minutes after midnight and
// mark the open, the end of the morning bars, and the end of a lunch break.
// It also supplies the auction grid shared by minute queries and trade aggregation.
type TradingSession struct {
	Open       int // 连续竞价开始，即首根分钟之前的时刻
	LunchStart int // 上午最后一根分钟的结束时刻；0 表示无午休
	LunchEnd   int // 下午第一根分钟之前的时刻
}

// DomesticSession is the shared Shanghai/Shenzhen/Beijing continuous session:
// 09:30-11:30 and 13:00-15:00, producing 09:31-11:30 and 13:01-15:00 bars.
var DomesticSession = TradingSession{Open: 570, LunchStart: 690, LunchEnd: 780}

// Valid reports whether the session can derive a bar clock from record order.
func (s TradingSession) Valid() bool {
	if s.Open <= 0 || s.Open >= 24*60 {
		return false
	}
	if s.LunchStart == 0 {
		return true
	}
	return s.LunchStart > s.Open && s.LunchStart < s.LunchEnd && s.LunchEnd < 24*60
}

// HasLunchBreak reports whether the session pauses between morning and afternoon bars.
func (s TradingSession) HasLunchBreak() bool { return s.LunchStart > 0 }

// AuctionMinute reports whether the 241-bar layout (09:30 auction plus
// 09:31-11:30 and 13:01-15:00) matches this session.
func (s TradingSession) AuctionMinute() bool { return s == DomesticSession }

// MinuteOfDay derives the minute-of-day for the index-th bar after the open.
func (s TradingSession) MinuteOfDay(index int) (int, error) {
	if !s.Valid() {
		return 0, fmt.Errorf("无效交易时段 %+v", s)
	}
	if index < 0 {
		return 0, fmt.Errorf("分钟序号 %d 不能为负", index)
	}
	base := s.Open
	if s.HasLunchBreak() && index >= s.LunchStart-s.Open {
		base += s.LunchEnd - s.LunchStart
	}
	last := 24*60 - 1
	if s.AuctionMinute() {
		last = domesticClose
	}
	if index >= last-base {
		return 0, fmt.Errorf("分钟序号 %d 超出交易时段 %+v", index, s)
	}
	return base + index + 1, nil
}

// HourMinute formats the index-th bar clock as HH:MM.
func (s TradingSession) HourMinute(index int) (string, error) {
	value, err := s.MinuteOfDay(index)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%02d:%02d", value/60, value%60), nil
}

// MinuteGrid 按时间升序返回含独立竞价的全天分钟表，单位为从零点起的分钟数。
// 目前只有沪深北共用的交易时段声明了收盘和竞价布局。
func (s TradingSession) MinuteGrid() []int {
	if !s.AuctionMinute() {
		return nil
	}
	var out []int
	for minute := s.Open; minute <= domesticClose; minute++ {
		if minute <= s.LunchStart || minute > s.LunchEnd {
			out = append(out, minute)
		}
	}
	return out
}

const (
	domesticAuctionStart = 9*60 + 25
	domesticClose        = 15 * 60
)

// TradeMinute 将 09:25 起的竞价和盘中分笔归入分钟表，午休和收盘边界不向后跨。
func (s TradingSession) TradeMinute(minute int) (int, bool) {
	if !s.AuctionMinute() || minute < domesticAuctionStart || minute > domesticClose {
		return 0, false
	}
	if minute <= s.LunchStart {
		return min(max(minute+1, s.Open), s.LunchStart), true
	}
	if minute < s.LunchEnd {
		return 0, false
	}
	return min(minute+1, domesticClose), true
}

// IsAfterHoursTrade 判断从零点起的分钟数是否落在沪深北盘后成交时段。
// 盘后量仅用于核对差异，不计入分钟线。
func (s TradingSession) IsAfterHoursTrade(minute int) bool {
	return s.AuctionMinute() && minute >= 15*60+5 && minute <= 15*60+30
}
