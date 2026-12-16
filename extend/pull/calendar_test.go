package pull

import (
	"testing"
	"time"

	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/protocol"
)

func TestCalendarWeekAndMetadata(t *testing.T) {
	loc := time.FixedZone("test", 8*3600)
	day := func(y int, m time.Month, d int) *model.KlineDay {
		return &model.KlineDay{Time: time.Date(y, m, d, 15, 0, 0, 0, loc).Format("2006-01-02"), Open: 1, High: 2, Low: 1, Close: 2, Volume: 100}
	}
	ks := []*model.KlineDay{day(2026, 1, 5), day(2025, 12, 29), day(2026, 1, 2)}
	out, err := DayToCalendar(ks, CalendarWeek)
	if err != nil || len(out) != 2 {
		t.Fatal(out, err)
	}
	if out[0].Volume != 200 || out[0].Time != ks[2].Time {
		t.Fatal("ISO 跨年周或元数据错误", out[0])
	}
	if ks[0].Time != time.Date(2026, 1, 5, 15, 0, 0, 0, loc).Format("2006-01-02") {
		t.Fatal("修改了输入顺序")
	}
	for period, want := range map[CalendarPeriod]int{CalendarMonth: 2, CalendarQuarter: 2, CalendarYear: 2} {
		out, err := DayToCalendar(ks, period)
		if err != nil || len(out) != want {
			t.Fatal(period, len(out), err)
		}
	}
	if out := DayToPeriod(ks, 1); out[0].Volume != 100 {
		t.Fatal("n=1 丢失字段")
	}
}

func TestMinuteSessions241TwoDays(t *testing.T) {
	loc := time.FixedZone("test", 8*3600)
	sessions := []TradingSession{{570, 690}, {780, 900}}
	var ks []*model.KlineMinute
	for day := 5; day <= 6; day++ {
		for _, minute := range []int{570} {
			ks = append(ks, &model.KlineMinute{Time: time.Date(2026, 1, day, 0, minute, 0, 0, loc).Format("2006-01-02 15:04"), Open: 1, High: 1, Low: 1, Close: 1, Volume: 10})
		}
		for _, session := range sessions {
			for m := session.StartMinute + 1; m <= session.EndMinute; m++ {
				ks = append(ks, &model.KlineMinute{Time: time.Date(2026, 1, day, 0, m, 0, 0, loc).Format("2006-01-02 15:04"), Open: 1, High: 1, Low: 1, Close: 1, Volume: 1})
			}
		}
	}
	stock := protocol.Instrument{Exchange: protocol.ExchangeSZ, Code: "000001"}
	out, err := MinuteToSessions(stock, ks, 5, sessions)
	if err != nil || len(out) != 98 {
		t.Fatal(len(out), err)
	}
	var volume int64
	for _, k := range out {
		volume += k.Volume
	}
	if volume != 500 || out[0].Volume != 10 || out[49].Volume != 10 {
		t.Fatal("跨日错位或量丢失", volume)
	}
	if out[25].Time[11:] != "13:05" {
		t.Fatal("午休后未重新对齐")
	}
}

func TestMinuteSessionsMissingAndOvernight(t *testing.T) {
	stock := protocol.Instrument{Exchange: protocol.ExchangeSZ, Code: "000001"}
	loc := time.FixedZone("test", 8*3600)
	base := time.Date(2026, 1, 5, 9, 30, 0, 0, loc)
	ks := []*model.KlineMinute{{Time: base.Add(time.Minute).Format("2006-01-02 15:04"), Volume: 1}, {Time: base.Add(5 * time.Minute).Format("2006-01-02 15:04"), Volume: 2}, {Time: base.Add(6 * time.Minute).Format("2006-01-02 15:04"), Volume: 3}}
	out, err := MinuteToSessions(stock, ks, 5, []TradingSession{{570, 690}})
	if err != nil || len(out) != 2 || out[0].Volume != 3 || out[1].Volume != 3 {
		t.Fatal("缺分钟导致桶偏移", out, err)
	}
	night := time.Date(2026, 1, 5, 21, 0, 0, 0, loc)
	ks = []*model.KlineMinute{{Time: night.Add(time.Minute).Format("2006-01-02 15:04"), Volume: 1}, {Time: night.Add(3 * time.Hour).Format("2006-01-02 15:04"), Volume: 2}, {Time: night.Add(3*time.Hour + time.Minute).Format("2006-01-02 15:04"), Volume: 3}}
	out, err = MinuteToSessions(stock, ks, 240, []TradingSession{{1260, 150}})
	if err != nil || len(out) != 1 || out[0].Volume != 6 {
		t.Fatal("夜盘跨午夜被拆开", out, err)
	}
	if _, err := MinuteToSessions(stock, ks, 5, []TradingSession{{570, 690}}); err == nil {
		t.Fatal("时段外应报错")
	}
	if _, err := MinuteToSessions(stock, nil, 5, []TradingSession{{570, 690}, {600, 900}}); err == nil {
		t.Fatal("时段重叠应报错")
	}
	if _, err := DayToCalendar(nil, "bad"); err == nil {
		t.Fatal("周期校验缺失")
	}
}

func TestMinuteSessionsSameDateOvernight(t *testing.T) {
	contract := protocol.Instrument{Exchange: protocol.ExchangeSHF, Code: "SC2701"}
	sessions := []TradingSession{{1260, 150}, {540, 615}}
	// 模拟按存储时间键升序读回的两天分钟，夜盘和凌晨共用源日期。
	var rows []*model.KlineMinute
	dates := []string{"2026-12-14", "2026-12-15"}
	for _, date := range dates {
		for i, clock := range []string{"00:00", "01:00", "01:01", "02:30", "09:01", "21:00", "21:01", "23:59"} {
			price := float64(i + 1)
			rows = append(rows, &model.KlineMinute{Time: date + " " + clock, Open: price, High: price, Low: price, Close: price, Volume: 1})
		}
	}
	got, err := MinuteToSessions(contract, rows, 240, sessions)
	if err != nil || len(got) != 8 {
		t.Fatalf("合并得到 %d 根，期望 8 根: %v", len(got), err)
	}
	for i, date := range dates {
		want := []model.KlineMinute{
			{Time: date + " 21:00", Open: 6, High: 6, Low: 6, Close: 6, Volume: 1},
			{Time: date + " 01:00", Open: 7, High: 8, Low: 1, Close: 2, Volume: 4},
			{Time: date + " 02:30", Open: 3, High: 4, Low: 3, Close: 4, Volume: 2},
			{Time: date + " 09:01", Open: 5, High: 5, Low: 5, Close: 5, Volume: 1},
		}
		for j, bar := range want {
			if row := got[i*len(want)+j]; *row != bar {
				t.Fatalf("合并结果 %+v，期望 %+v", *row, bar)
			}
		}
	}
	if rows[0].Time != "2026-12-14 00:00" {
		t.Fatal("修改了输入顺序")
	}
}
