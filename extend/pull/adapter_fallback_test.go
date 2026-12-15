package pull

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/protocol"
)

func tradesToMinutes(day time.Time, trades protocol.Trades, volume int64, rules protocol.InstrumentRules) ([]*model.KlineMinute, error) {
	ks, err := trades.CheckedMinutes(day.Format("20060102"), volume, rules)
	if err != nil {
		return nil, err
	}
	return syntheticMinutes(ks, rules), nil
}

func fallbackTrades() protocol.Trades {
	return protocol.Trades{
		{Time: "09:30", Price: 12, Volume: 2},
		{Time: "09:25", Price: 10, Volume: 1},
		{Time: "09:30", Price: 11, Volume: 3},
		{Time: "13:00", Price: 13, Volume: 4},
	}
}

func TestStandardDayTradesRejectsMixedDates(t *testing.T) {
	const date = "20250106"
	resp := &tdx.TradeResp{Date: date, Count: 2, List: []tdx.Trade{
		{Date: date, Standard: &protocol.Trade{Time: "09:30"}},
		{Date: date, Standard: &protocol.Trade{Time: "09:31"}},
	}}
	if rows, err := resp.StandardDayTrades(date); err != nil || len(rows) != 2 || rows[1] != resp.List[1].Standard {
		t.Fatal(rows, err)
	}
	if _, err := resp.StandardDayTrades("20250107"); err == nil {
		t.Fatal("accepted wrong response date")
	}
	for _, wrong := range []string{"", "20250105"} {
		resp.List[1].Date = wrong
		if _, err := resp.StandardDayTrades(date); err == nil {
			t.Fatal("accepted missing or mixed date")
		}
	}
}

func TestMinuteFallbackMarketScale(t *testing.T) {
	day := time.Date(2025, 1, 6, 0, 0, 0, 0, protocol.Location())
	rules := protocol.StockRules()
	rules.Trade.VolumeScale, rules.Day.VolumeScale = 10, 10
	rows, err := tradesToMinutes(day, fallbackTrades(), 100, rules)
	if err != nil || len(rows) != 241 {
		t.Fatal(len(rows), err)
	}
	var volume int64
	var amount float64
	for _, row := range rows {
		if row.Amount == nil {
			t.Fatal("缺少合成分钟成交额", row.Time)
		}
		volume += row.Volume
		amount += *row.Amount
	}
	if volume != 100 || amount != 1190 || rows[1].Volume != 50 || *rows[1].Amount != 570 {
		t.Fatalf("合成总量=%d 总额=%v，首分钟量=%d 额=%v", volume, amount, rows[1].Volume, *rows[1].Amount)
	}
	// 日线每单位 10 股，分笔每单位 5 股。日线原始槽位 2^24+1 舍入为 2^24。
	rules.Trade.VolumeScale = 5
	trades := protocol.Trades{{Time: "10:00", Price: 10, Volume: 2 * (1<<24 + 1)}}
	if _, err := tradesToMinutes(day, trades, (1<<24)*10, rules); err != nil {
		t.Fatal("未按日线倍率核对协议精度", err)
	}
}

func TestTradesToMinutesTimeAndValues(t *testing.T) {
	loc := time.FixedZone("test-CN", 8*3600)
	day := time.Date(2025, 1, 6, 0, 0, 0, 0, loc)
	trades := fallbackTrades()
	trades = append(trades, &protocol.Trade{Time: "15:18", Price: 13, Volume: 2})
	before := *trades[0]
	rows, err := tradesToMinutes(day, trades, 1000, protocol.StockRules())
	if err != nil || len(rows) != 241 {
		t.Fatal(len(rows), err)
	}
	if *trades[0] != before {
		t.Fatal("修改了原分笔")
	}
	at := func(h, m int) *model.KlineMinute {
		stamp := time.Date(2025, 1, 6, h, m, 0, 0, loc).Format("2006-01-02 15:04")
		for _, k := range rows {
			if k.Time == stamp {
				return k
			}
		}
		t.Fatalf("缺少 %02d:%02d 或发生时区偏移", h, m)
		return nil
	}
	if k := at(9, 30); k.Open != 10 || k.Close != 10 || k.Volume != 100 {
		t.Fatal(k)
	}
	if k := at(9, 31); k.Open != 12 || k.High != 12 || k.Low != 11 || k.Close != 11 || k.Volume != 500 || (k.Amount == nil || *k.Amount != 5700) {
		t.Fatal(k)
	}
	if k := at(9, 32); k.Close != 11 || k.Volume != 0 || (k.Amount == nil || *k.Amount != 0) {
		t.Fatal("空分钟未沿用既有填充规则", k)
	}
	if k := at(13, 1); k.Close != 13 || k.Volume != 400 {
		t.Fatal(k)
	}
	var volume int64
	var amount float64
	for _, k := range rows {
		if k.Source != model.MinuteSourceTrade {
			t.Fatal("缺少来源", k)
		}
		volume += k.Volume
		if k.Amount == nil {
			t.Fatal("synthetic amount missing")
		}
		amount += *k.Amount
	}
	if volume != 1000 || amount != 11900 {
		t.Fatal(volume, amount)
	}
	if _, err := tradesToMinutes(day, trades, 1200, protocol.StockRules()); err == nil {
		t.Fatal("只有含盘后的合计量与日线相符时应保留缺口")
	}
	for _, bad := range []protocol.Trades{
		nil, {nil}, {{Time: "00:00", Price: 1, Volume: 10}},
		{{Time: "2025-01-05 10:00", Price: 1, Volume: 10}},
		{{Time: "10:60", Price: 1, Volume: 10}},
		{{Time: "10:00", Price: 1}},
	} {
		if _, err := tradesToMinutes(day, bad, 1000, protocol.StockRules()); err == nil {
			t.Fatal("无效或空分笔被当成完整数据")
		}
	}
}

func TestTradesToMinutesMatchesEncodedDailyVolume(t *testing.T) {
	const actualLots = int64(38_800_681)
	code := "sh.510300"
	wire := protocol.Bytes(uint16(1))
	wire = append(wire, protocol.Bytes(uint32(20251204))...)
	wire = append(wire, 0, 0, 0, 0)
	wire = append(wire, protocol.Bytes(math.Float32bits(float32(actualLots)))...)
	wire = append(wire, protocol.Bytes(math.Float32bits(10_000_000_000))...)
	resp, err := protocol.MKline.Decode(wire, protocol.KlineCache{Code: code, Type: protocol.TypeKlineDay})
	if err != nil {
		t.Fatal(err)
	}
	inst, err := protocol.ParseInstrument(code)
	if err != nil {
		t.Fatal(err)
	}
	rule, ok := inst.Rules()
	if !ok {
		t.Fatal("missing market rule")
	}
	dailyVolume, err := rule.StandardKlineBusinessVolume(resp.List[0].WireVolume(), protocol.TypeKlineDay, rule.Kind)
	if err != nil || dailyVolume != 3_880_068_000 {
		t.Fatalf("decoded daily volume = %d, err = %v", dailyVolume, err)
	}
	day := time.Date(2025, 12, 4, 0, 0, 0, 0, protocol.Location())
	var trades protocol.Trades
	for minute := 0; minute < 120; minute++ {
		trades = append(trades, &protocol.Trade{
			Time:  day.Add(9*time.Hour + 30*time.Minute + time.Duration(minute)*time.Minute).Format("15:04"),
			Price: 3.1, Volume: int(actualLots / 120),
		})
	}
	trades[0].Volume += int(actualLots % 120)
	bars, err := tradesToMinutes(day, trades, dailyVolume, rule)
	if err != nil || len(bars) != 241 {
		t.Fatalf("complete trades: %d bars, err = %v", len(bars), err)
	}
	stored := make(map[string]*model.KlineMinute, len(bars))
	var sum int64
	for _, bar := range bars {
		stored[bar.Time] = bar
		sum += bar.Volume
	}
	checked := &model.MinuteCoverage{
		From: "2025-12-04 00:00", Through: "2025-12-04 15:01", TradeFallback: true, IntradayVolumeChecked: true,
	}
	if sum != protocol.ToShares(actualLots) || !hasMinuteDay(stored, day, minuteDayCovered(checked, day.Format(time.DateOnly))) {
		t.Fatalf("actual shares were not preserved or reusable: %d", sum)
	}
	// 完整原生日可以直接复用；上面的合成和下面的反例仍须核对日线编码精度。
	for _, bar := range stored {
		bar.Source = ""
	}
	if !hasMinuteDay(stored, day, false) {
		t.Fatal("完整原生分钟未复用")
	}
	trades[0].Volume -= 4
	if _, err := tradesToMinutes(day, trades, dailyVolume, rule); err == nil {
		t.Fatal("volume outside the encoded daily value was accepted")
	}
}

func TestMinuteFallbackDoesNotCountAfterCloseSharesAsIntraday(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s := minuteTestService(t, Config{StartAt: "20251209", Codes: []string{"sh.600519"}})
	code := model.Code{Market: protocol.MarketSH, Code: "sh600519"}
	day := s.Start()
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: day.Format(time.DateOnly), Volume: 1000}}, nil
		},
		trades: testDayTrades(func(d time.Time) (protocol.Trades, error) {
			return protocol.Trades{
				{Time: "10:00", Price: 10, Volume: 8},
				{Time: "15:18", Price: 10, Volume: 2},
			}, nil
		}),
	}
	now := time.Date(2026, 1, 6, 16, 0, 0, 0, protocol.Location())
	if err := pullMinutes(s, code, now, func(string) ([]*model.KlineMinute, error) { return nil, nil }, fallback); err == nil {
		t.Fatal("盘后成交掩盖了盘中缺失的 200 股")
	}
	if rows, err := s.QueryMinute(code, "", ""); err != nil || len(rows) != 0 {
		t.Fatal("盘中量无法核对时应保留缺口", rows, err)
	}
	if coverage, err := s.QueryMinuteCoverage(code, 2025); err != nil || coverage != nil {
		t.Fatal("盘中量无法核对时不应写覆盖标记", coverage, err)
	}
}

func TestMinuteFallbackRejectsMismatchedMergedDay(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s := minuteTestService(t, Config{StartAt: "20250106", Codes: []string{"sz.000001"}})
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	day := s.Start()
	now := time.Date(2026, 1, 6, 16, 0, 0, 0, protocol.Location())
	native := &model.KlineMinute{Time: "2025-01-06 09:31", Close: 99, Volume: 900}
	if err := s.SaveMinute(code, 2025, native.Time, []*model.KlineMinute{native}); err != nil {
		t.Fatal(err)
	}
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: day.Format(time.DateOnly), Volume: 1000}}, nil
		},
		trades: testDayTrades(func(d time.Time) (protocol.Trades, error) { return fallbackTrades(), nil }),
	}
	fetch := func(string) ([]*model.KlineMinute, error) { return nil, nil }
	if err := pullMinutes(s, code, now, fetch, fallback); err == nil || !strings.Contains(err.Error(), "原生 900 股，分笔 500 股") {
		t.Fatal("合并后量不符应报错", err)
	}
	coverage, err := s.QueryMinuteCoverage(code, 2025)
	if err != nil || coverage != nil {
		t.Fatal("合并后量不符仍写入覆盖标记", coverage, err)
	}
	rows, err := s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 1 || rows[0].Volume != 900 || rows[0].Source != "" {
		t.Fatal("校验失败应保留原生记录与缺口", rows, err)
	}

	native.Volume = 500
	if err := s.SaveMinute(code, 2025, native.Time, []*model.KlineMinute{native}); err != nil {
		t.Fatal(err)
	}
	if err := pullMinutes(s, code, now, fetch, fallback); err != nil {
		t.Fatal(err)
	}
	coverage, err = s.QueryMinuteCoverage(code, 2025)
	if err != nil || coverage == nil || !coverage.IntradayVolumeChecked {
		t.Fatal("修正后应写入已校验标记", coverage, err)
	}
	rows, err = s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 241 || rows[1].Close != 99 || rows[1].Source != "" {
		t.Fatal("修正后应补齐并保留原生记录", len(rows), err)
	}
	var sum int64
	for _, row := range rows {
		sum += row.Volume
	}
	if sum != 1000 {
		t.Fatalf("修正后入库分钟量 %d，预期 1,000 股", sum)
	}
}

func TestMinuteFallbackRepeatsAuctionBackfill(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	amount := 5700.0
	c := &rangeClient{minuteMiddlewareClient: &minuteMiddlewareClient{requests: map[string]int{}}, rows: []tdx.Kline{
		{Time: "2025-01-06 09:31", Open: 12, High: 12, Low: 11, Close: 11, Volume: 500, Amount: &amount},
	}}
	cfg := Config{StartAt: "20250106", EndAt: "20250106", Codes: []string{code.Key()}, Pool: fixedPool[tdx.StClient]{c}}
	s := minuteTestService(t, cfg)
	recheck := func() error {
		clear(c.requests)
		return s.UpdateWithOptions(t.Context(), UpdateOptions{AllowEarly: true, Recheck: true})
	}
	if err := recheck(); err != nil {
		t.Fatal(err)
	}
	before, err := s.QueryMinute(code, "", "")
	if err != nil || len(before) != 241 || before[0].Source != model.MinuteSourceTrade || before[0].Volume != 100 ||
		before[1].Source != "" || before[1].Volume != 500 {
		t.Fatal("未按原生首分钟和合成竞价补齐", len(before), err)
	}
	checkRows := func() {
		t.Helper()
		if after, err := s.QueryMinute(code, "", ""); err != nil || !reflect.DeepEqual(after, before) {
			t.Fatal("重复回补改变了原有分钟", len(after), err)
		}
	}
	if err := recheck(); err != nil || len(c.requests) != 0 || len(c.calls) != 2 {
		t.Fatal("相同的已核验分钟应直接复用", err, c.requests, c.calls)
	}
	checkRows()
	amount += 1000
	if err := recheck(); err == nil || !strings.Contains(err.Error(), "集合竞价") {
		t.Fatal("首分钟金额变化应报告冲突", err)
	}
	checkRows()
	amount -= 1000

	// 同年其他交易日失败时，已写入的合成日可能没有覆盖标记。
	s = minuteTestService(t, cfg)
	if err := s.SaveMinute(code, 2025, before[0].Time, before); err != nil {
		t.Fatal(err)
	}
	c.fail = errors.New("分笔不可用")
	if err := recheck(); !errors.Is(err, c.fail) {
		t.Fatal("缺少核验标记时必须重新请求分笔", err)
	}
	checkRows()
	if mark, err := s.QueryMinuteCoverage(code, 2025); err != nil || mark != nil {
		t.Fatal("核验失败仍推进了覆盖", mark, err)
	}
	c.fail = nil
	if err := recheck(); err != nil || c.requests["20250106"] != 1 {
		t.Fatal("分笔恢复后应重新核验合成日", err, c.requests)
	}
	checkRows()
}

func TestMinuteFallbackRechecksLegacyCoverage(t *testing.T) {
	for _, marker := range []struct {
		name     string
		coverage *model.MinuteCoverage
	}{
		{name: "missing"},
		{name: "native", coverage: &model.MinuteCoverage{From: "2025-12-09 00:00"}},
		{name: "legacy", coverage: &model.MinuteCoverage{From: "2025-12-09 00:00", Through: "2026-01-01 00:00", TradeFallback: true}},
		{name: "later", coverage: &model.MinuteCoverage{From: "2025-12-10 00:00", Through: "2026-01-01 00:00", TradeFallback: true, IntradayVolumeChecked: true}},
		{name: "excludes close", coverage: &model.MinuteCoverage{From: "2025-12-09 00:00", Through: "2025-12-09 15:00", TradeFallback: true, IntradayVolumeChecked: true}},
	} {
		t.Run(marker.name, func(t *testing.T) {
			testMinuteFallbackRechecksLegacyCoverage(t, marker.coverage)
		})
	}
}

func testMinuteFallbackRechecksLegacyCoverage(t *testing.T, old *model.MinuteCoverage) {
	enableTestMinutes(t, protocol.TradeFallback)
	t.Helper()
	s := minuteTestService(t, Config{StartAt: "20251209", Codes: []string{"sz.000001"}})
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	day := s.Start()
	incomplete := protocol.Trades{{Time: "10:00", Price: 10, Volume: 8}}
	rows, err := tradesToMinutes(day, incomplete, 800, protocol.StockRules())
	if err != nil {
		t.Fatal(err)
	}
	// 模拟旧合成结果把盘后 200 股计入 15:00，当日总量恰好等于日线。
	rows[len(rows)-1].Volume = 200
	if err := s.SaveMinute(code, 2025, rows[0].Time, rows); err != nil {
		t.Fatal(err)
	}
	if old != nil {
		// 用完整原生数据隔离次日；本用例只检查前一日的旧合成记录。
		nextDay := day.AddDate(0, 0, 1)
		native, err := tradesToMinutes(nextDay, fallbackTrades(), 1000, protocol.StockRules())
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range native {
			row.Source = ""
		}
		if err := s.store.SaveMinute(code, 2025, native[0].Time, native, old); err != nil {
			t.Fatal(err)
		}
	}
	incomplete = append(incomplete, &protocol.Trade{Time: "15:18", Price: 10, Volume: 2})
	now := time.Date(2026, 1, 6, 16, 0, 0, 0, protocol.Location())
	haveDaily := false
	complete := false
	calls := 0
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			if !haveDaily {
				return nil, nil
			}
			return []tdx.Kline{{Time: day.Format(time.DateOnly), Volume: 1000}}, nil
		},
		trades: testDayTrades(func(d time.Time) (protocol.Trades, error) {
			calls++
			if !complete {
				return incomplete, nil
			}
			return fallbackTrades(), nil
		}),
	}
	fetch := func(string) ([]*model.KlineMinute, error) { return nil, nil }
	if old != nil && !old.TradeFallback {
		// 原生窗口覆盖到旧合成日，但仍保留了当天的其他合成分钟。
		native := &model.KlineMinute{Time: day.Add(9*time.Hour + 31*time.Minute).Format(protocol.TimeLayout), Volume: 500, Close: 11}
		fetch = func(string) ([]*model.KlineMinute, error) { return []*model.KlineMinute{native}, nil }
	}
	if err := pullMinutes(s, code, now, fetch, fallback); err == nil || !strings.Contains(err.Error(), "缺少可用于复核的日线") || calls != 0 {
		t.Fatal("缺少日线时不能认证旧合成日", calls, err)
	}
	haveDaily = true
	if err := pullMinutes(s, code, now, fetch, fallback); err == nil || calls != 1 {
		t.Fatal("旧合成日没有按盘中量复核", calls, err)
	}
	coverage, err := s.QueryMinuteCoverage(code, 2025)
	if err != nil || (old == nil) != (coverage == nil) || (old != nil && *old != *coverage) {
		t.Fatal("残缺分笔认证了旧数据", coverage, err)
	}
	closeTime := day.Add(15 * time.Hour).Format(protocol.TimeLayout)
	result, err := s.QueryMinute(code, rows[0].Time, closeTime)
	if err != nil || !reflect.DeepEqual(result, rows) {
		t.Fatal("复核失败应保留该日已有分钟", len(result), err)
	}
	complete = true
	if err := pullMinutes(s, code, now, fetch, fallback); err != nil {
		t.Fatal(err)
	}
	coverage, err = s.QueryMinuteCoverage(code, 2025)
	if err != nil || coverage == nil || !coverage.IntradayVolumeChecked || coverage.From != day.Format(protocol.TimeLayout) {
		t.Fatal("成功重查未写覆盖标记", coverage, err)
	}
	result, err = s.QueryMinute(code, rows[0].Time, closeTime)
	if err != nil || len(result) != 241 || result[240].Volume != 0 {
		t.Fatal("旧合成行未刷新", len(result), err)
	}
	if err := pullMinutes(s, code, now, fetch, fallback); err != nil || calls != 2 {
		t.Fatal("已复核的历史日被重复查询", calls, err)
	}
}

func TestMinuteFallbackResumesWithWholeDayVolumeCheck(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s := minuteTestService(t, Config{StartAt: "20260105", Codes: []string{"sh.600519"}})
	code := model.Code{Market: protocol.MarketSH, Code: "sh600519"}
	day := s.Start()
	bars, err := tradesToMinutes(day, fallbackTrades(), 1000, protocol.StockRules())
	if err != nil {
		t.Fatal(err)
	}
	cutoff := day.Add(11 * time.Hour)
	var prefix []*model.KlineMinute
	for _, bar := range bars {
		if bar.Time > cutoff.Format(protocol.TimeLayout) {
			break
		}
		native := *bar
		native.Source = ""
		prefix = append(prefix, &native)
	}
	prefix[1].Volume = 900
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: day.Format(time.DateOnly), Volume: 1000}}, nil
		},
		trades: testDayTrades(func(d time.Time) (protocol.Trades, error) { return fallbackTrades(), nil }),
	}
	if err := pullMinutes(s, code, cutoff, func(string) ([]*model.KlineMinute, error) {
		return prefix, nil
	}, fallback); err != nil {
		t.Fatal(err)
	}
	before, err := s.QueryMinuteCoverage(code, 2026)
	if err != nil || before != nil {
		t.Fatal(before, err)
	}
	now := day.AddDate(0, 0, 1).Add(16 * time.Hour)
	fetch := func(string) ([]*model.KlineMinute, error) { return nil, nil }
	if err := pullMinutes(s, code, now, fetch, fallback); err == nil || !strings.Contains(err.Error(), "原生 1000 股，分笔 600 股") {
		t.Fatal("续跑应拒绝合并后不守恒的交易日", err)
	}
	after, err := s.QueryMinuteCoverage(code, 2026)
	if err != nil || after != nil {
		t.Fatal("失败后原有覆盖区间发生变化", before, after, err)
	}
	start, end := day.Format(protocol.TimeLayout), day.Add(15*time.Hour).Format(protocol.TimeLayout)
	stored, err := s.QueryMinute(code, start, end)
	if err != nil || len(stored) != len(prefix) || stored[1].Volume != 900 {
		t.Fatal("失败后没有保留原生分钟和缺口", len(stored), err)
	}

	// 原生分钟在后续更正，随后仍从日初重新核验。
	prefix[1].Volume = 500
	if err := s.SaveMinute(code, 2026, prefix[0].Time, prefix); err != nil {
		t.Fatal(err)
	}
	if err := pullMinutes(s, code, now, fetch, fallback); err != nil {
		t.Fatal(err)
	}
	stored, err = s.QueryMinute(code, start, end)
	if err != nil || len(stored) != 241 || stored[1].Volume != 500 || stored[1].Source != "" || stored[240].Source != model.MinuteSourceTrade {
		t.Fatal("续跑后未完整保留原生和合成分钟", len(stored), err)
	}
	var total int64
	for _, row := range stored {
		total += row.Volume
	}
	after, err = s.QueryMinuteCoverage(code, 2026)
	if total != 1000 || err != nil || after == nil || !after.IntradayVolumeChecked || after.Through != minuteDay(now, now.Location()).Format(protocol.TimeLayout) {
		t.Fatal("续跑后的整日成交量或覆盖范围不一致", total, after, err)
	}
}

func TestMinuteFallbackCompletesPartialNativeBoundary(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s := minuteTestService(t, Config{StartAt: "20260105", Codes: []string{"sh.600519"}})
	code := model.Code{Market: protocol.MarketSH, Code: "sh600519"}
	day := s.Start()
	native := &model.KlineMinute{Time: "2026-01-05 13:01", Close: 13, Volume: 400}
	fetch := func(string) ([]*model.KlineMinute, error) { return []*model.KlineMinute{native}, nil }
	haveDaily := false
	var calls int
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			if !haveDaily {
				return nil, nil
			}
			return []tdx.Kline{{Time: day.Format(time.DateOnly), Volume: 1000}}, nil
		},
		trades: testDayTrades(func(date time.Time) (protocol.Trades, error) {
			calls++
			return fallbackTrades(), nil
		}),
	}
	now := day.AddDate(0, 0, 2)
	if err := pullMinutes(s, code, now, fetch, fallback); err == nil || !strings.Contains(err.Error(), "缺少可用于复核的日线") {
		t.Fatal("缺少边界日日线时不能标记完成", err)
	}
	if coverage, err := s.QueryMinuteCoverage(code, 2026); err != nil || coverage != nil {
		t.Fatal(coverage, err)
	}
	if rows, err := s.QueryMinute(code, "", ""); err != nil || len(rows) != 1 || rows[0].Time != native.Time || calls != 0 {
		t.Fatal("缺少日线时只保留原生数据", rows, calls, err)
	}
	haveDaily = true
	if err := pullMinutes(s, code, now, fetch, fallback); err != nil {
		t.Fatal(err)
	}
	rows, err := s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 241 || rows[0].Time != "2026-01-05 09:30" || rows[240].Time != "2026-01-05 15:00" ||
		rows[121].Time != native.Time || rows[121].Source != "" || rows[121].Volume != 400 || calls != 1 {
		t.Fatal("边界日应补齐、保留原生并只查一次分笔", len(rows), calls, err)
	}
	coverage, err := s.QueryMinuteCoverage(code, 2026)
	if err != nil || !minuteDayCovered(coverage, day.Format(time.DateOnly)) {
		t.Fatal("补齐后没有认证边界日", coverage, err)
	}
}

func TestMinuteFallbackRevalidatesNativeVolumeChanges(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s := minuteTestService(t, Config{StartAt: "20260105", Codes: []string{"sh.600519"}})
	code := model.Code{Market: protocol.MarketSH, Code: "sh600519"}
	day := s.Start()
	dailyVolume := int64(1000)
	var calls int
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: day.Format(time.DateOnly), Volume: dailyVolume}}, nil
		},
		trades: testDayTrades(func(date time.Time) (protocol.Trades, error) {
			calls++
			trades := fallbackTrades()
			trades[3].Volume = int((dailyVolume - 600) / 100)
			return trades, nil
		}),
	}
	if err := pullMinutes(s, code, day.AddDate(0, 0, 1), func(string) ([]*model.KlineMinute, error) { return nil, nil }, fallback); err != nil {
		t.Fatal(err)
	}
	before, err := s.QueryMinuteCoverage(code, 2026)
	if err != nil || !minuteDayCovered(before, day.Format(time.DateOnly)) {
		t.Fatal(before, err)
	}
	native := &model.KlineMinute{Time: "2026-01-05 13:01", Close: 13, Volume: 900}
	fetch := func(string) ([]*model.KlineMinute, error) { return []*model.KlineMinute{native}, nil }
	now := day.AddDate(0, 0, 2)
	if err := pullMinutes(s, code, now, fetch, fallback); err == nil || !strings.Contains(err.Error(), "原生 900 股，分笔 400 股") {
		t.Fatal("原生更正破坏盘中量守恒时应拒绝", err)
	}
	after, err := s.QueryMinuteCoverage(code, 2026)
	if err != nil || after == nil || *after != *before {
		t.Fatal("复核失败应保留原有覆盖", before, after, err)
	}
	rows, err := s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 241 || rows[121].Source != model.MinuteSourceTrade || rows[121].Volume != 400 || calls != 2 {
		t.Fatal("复核失败应保留原有合成日", len(rows), calls, err)
	}
	dailyVolume = 1500
	if err := pullMinutes(s, code, now, fetch, fallback); err != nil {
		t.Fatal(err)
	}
	rows, err = s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 241 || rows[121].Source != "" || rows[121].Volume != 900 || calls != 3 {
		t.Fatal("复核成功应采用原生更正", len(rows), calls, err)
	}
	after, err = s.QueryMinuteCoverage(code, 2026)
	if err != nil || !minuteDayCovered(after, day.Format(time.DateOnly)) || after.Through <= before.Through {
		t.Fatal("复核成功应延长覆盖", before, after, err)
	}
}

func TestMinuteFallbackRecoveryAndCoverage(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s := minuteTestService(t, Config{StartAt: "20250106", Codes: []string{"sz.000001"}})
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	day := s.Start()
	day2 := day.AddDate(0, 0, 1)
	suspended := day.AddDate(0, 0, 2).Format(time.DateOnly)
	zero := &model.KlineMinute{Time: suspended + " 09:31", Close: 99}
	now := time.Date(2026, 1, 6, 16, 0, 0, 0, protocol.Location())
	current := &model.KlineMinute{Time: minuteDay(now, protocol.Location()).Add(9*time.Hour + 31*time.Minute).Format("2006-01-02 15:04"), Close: 20}
	// 旧标记和本地原生记录必须保留，但不能因此跳过分笔兜底。
	nativeOld := &model.KlineMinute{Time: day.Add(9*time.Hour + 31*time.Minute).Format("2006-01-02 15:04"), Close: 99, Volume: 500}
	if err := s.SaveMinuteComplete(code, 2025, day.Format("2006-01-02 15:04"), []*model.KlineMinute{nativeOld}); err != nil {
		t.Fatal(err)
	}
	calls := map[string]int{}
	fail := true
	want := errors.New("trade page failed")
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{
				{Time: day.Format(time.DateOnly), Volume: 1000}, {Time: day2.Format(time.DateOnly), Volume: 1000},
				{Time: suspended, Volume: 0},                    // 停牌不请求
				{Time: now.Format(time.DateOnly), Volume: 1000}, // 原生范围不请求
			}, nil
		},
		trades: testDayTrades(func(d time.Time) (protocol.Trades, error) {
			calls[d.Format("2006-01-02 15:04")]++
			if fail && d.Equal(day2) {
				return nil, want
			}
			return fallbackTrades(), nil
		}),
	}
	fetch := func(string) ([]*model.KlineMinute, error) { return []*model.KlineMinute{zero, current}, nil }
	if err := pullMinutes(s, code, now, fetch, fallback); !errors.Is(err, want) {
		t.Fatal(err)
	}
	rows, err := s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 243 {
		t.Fatal("失败丢失了可用数据", len(rows), err)
	}
	for _, k := range rows {
		if k.Time == nativeOld.Time && (k.Close != 99 || k.Source != "") {
			t.Fatal("合成覆盖原生", k)
		}
	}
	c, err := s.QueryMinuteCoverage(code, 2025)
	if err != nil || c == nil || c.TradeFallback {
		t.Fatal("失败标记完成", c, err)
	}
	if c, err := s.QueryMinuteCoverage(code, 2026); err != nil || c == nil || !c.TradeFallback {
		t.Fatal("其他年份被失败日期连带影响", c, err)
	}
	fail = false
	if err := pullMinutes(s, code, now, fetch, fallback); err != nil {
		t.Fatal(err)
	}
	if calls[day.Format("2006-01-02 15:04")] != 2 || calls[day2.Format("2006-01-02 15:04")] != 2 || len(calls) != 2 {
		t.Fatal("失败年份内的合成日期应复核，停牌日应跳过", calls)
	}
	rows, err = s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 484 {
		t.Fatal(len(rows), err)
	}
	c, err = s.QueryMinuteCoverage(code, 2025)
	end := time.Date(2026, 1, 1, 0, 0, 0, 0, protocol.Location()).Format("2006-01-02 15:04")
	if err != nil || c == nil || !c.TradeFallback || c.From != day.Format("2006-01-02 15:04") || c.Through != end {
		t.Fatal(c, err)
	}
	if err := pullMinutes(s, code, now, func(from string) ([]*model.KlineMinute, error) {
		if from != minuteDay(now, now.Location()).Format(protocol.TimeLayout) {
			t.Fatal("已完成历史仍重扫", from)
		}
		return []*model.KlineMinute{current}, nil
	}, fallback); err != nil {
		t.Fatal(err)
	}
	if calls[day.Format("2006-01-02 15:04")] != 2 || calls[day2.Format("2006-01-02 15:04")] != 2 {
		t.Fatal(calls)
	}
}

func TestMinuteFallbackEmptyAndNativeFailure(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s := minuteTestService(t, Config{StartAt: "20260105", Codes: []string{"sz.000001"}})
	c := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	now := s.Start().AddDate(0, 0, 2).Add(16 * time.Hour)
	calls := 0
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			calls++
			return []tdx.Kline{{Time: s.Start().Format(time.DateOnly), Volume: 1000}}, nil
		},
		trades: testDayTrades(func(time.Time) (protocol.Trades, error) { return nil, nil }),
	}
	network := errors.New("native network failed")
	if err := pullMinutes(s, c, now, func(string) ([]*model.KlineMinute, error) { return nil, network }, fallback); !errors.Is(err, network) || calls != 0 {
		t.Fatal("网络失败进入兜底", err, calls)
	}
	native := &model.KlineMinute{Time: minuteDay(now, protocol.Location()).Add(10 * time.Hour).Format("2006-01-02 15:04"), Close: 10}
	if err := pullMinutes(s, c, now, func(string) ([]*model.KlineMinute, error) { return []*model.KlineMinute{native}, nil }, fallback); err == nil {
		t.Fatal("空分笔未报告缺口")
	}
	rows, err := s.QueryMinute(c, "", "")
	if err != nil || len(rows) != 1 || rows[0].Source != "" {
		t.Fatal("空分笔生成了假 K 线", rows, err)
	}
	if coverage, err := s.QueryMinuteCoverage(c, 2026); err != nil || coverage != nil {
		t.Fatal("空分笔标记完成", coverage, err)
	}
	// 新原生数据可以替换已有合成值。
	native.Source = model.MinuteSourceTrade
	if err := s.SaveMinute(c, 2026, native.Time, []*model.KlineMinute{native}); err != nil {
		t.Fatal(err)
	}
	replacement := &model.KlineMinute{Time: native.Time, Close: 88}
	from := minuteDay(now, protocol.Location())
	fill, err := fallback.fill(c, from.Format(protocol.TimeLayout), now.Format(protocol.TimeLayout), []*model.KlineMinute{native}, []*model.KlineMinute{replacement}, nil)
	rows = fill.rows
	if err != nil || len(rows) != 1 || rows[0].Close != 88 || rows[0].Source != "" {
		t.Fatal("原生未替换合成", rows, err)
	}
}

func TestMinuteFallbackYearRollover(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s := minuteTestService(t, Config{StartAt: "20251230", Codes: []string{"sz.000001"}})
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	day := s.Start()
	now := day.AddDate(0, 0, 4).Add(16 * time.Hour)
	ks, err := tradesToMinutes(day, fallbackTrades(), 1000, protocol.StockRules())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveMinuteFallbackComplete(code, 2025, day.Format("2006-01-02 15:04"), day.Add(16*time.Hour).Format("2006-01-02 15:04"), ks); err != nil {
		t.Fatal(err)
	}
	calls := 0
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: day.Format(time.DateOnly), Volume: 1000}, {Time: day.AddDate(0, 0, 1).Format(time.DateOnly), Volume: 1000}}, nil
		},
		trades: testDayTrades(func(d time.Time) (protocol.Trades, error) {
			calls++
			if !d.Equal(day.AddDate(0, 0, 1)) {
				t.Fatal("重复拉取已完成日期", d)
			}
			return fallbackTrades(), nil
		}),
	}
	// 原生分钟完全为空时，也应通过分笔补齐上一年的剩余交易日。
	if err := pullMinutes(s, code, now, func(from string) ([]*model.KlineMinute, error) {
		if from != day.Format(protocol.TimeLayout) {
			t.Fatal("跨年跳过未覆盖的年末", from)
		}
		return nil, nil
	}, fallback); err != nil {
		t.Fatal(err)
	}
	rows, err := s.QueryMinute(code, day.Format("2006-01-02 15:04"), now.Format("2006-01-02 15:04"))
	if err != nil || len(rows) != 482 || calls != 1 {
		t.Fatal("跨年补拉失败", len(rows), calls, err)
	}
	coverage, err := s.QueryMinuteCoverage(code, 2025)
	if err != nil || coverage == nil || coverage.Through != time.Date(2026, 1, 1, 0, 0, 0, 0, day.Location()).Format("2006-01-02 15:04") {
		t.Fatal("跨年覆盖范围未更新", coverage, err)
	}
}

func TestMinuteFallbackReusesCheckedDays(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s := minuteTestService(t, Config{StartAt: "20251230", Codes: []string{"sh.600519"}})
	code := model.Code{Market: protocol.MarketSH, Code: "sh600519"}
	day := s.Start()
	next := day.AddDate(0, 0, 1)
	fetch := func(string) ([]*model.KlineMinute, error) { return nil, nil }
	firstDayVolume := int64(1000)
	expired := errors.New("已核验日期的分笔已超出服务器历史窗口")
	var calls []time.Time
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{
				{Time: day.Format(time.DateOnly), Volume: firstDayVolume},
				{Time: next.Format(time.DateOnly), Volume: 1000},
			}, nil
		},
		trades: testDayTrades(func(d time.Time) (protocol.Trades, error) {
			calls = append(calls, d)
			if d.Equal(day) {
				if firstDayVolume != 1000 {
					return nil, expired
				}
				return append(fallbackTrades(), &protocol.Trade{
					Time: "15:18", Price: 13, Volume: 2,
				}), nil
			}
			return fallbackTrades(), nil
		}),
	}
	if err := pullMinutes(s, code, next.Add(10*time.Hour), fetch, fallback); err != nil {
		t.Fatal(err)
	}

	// 后续日线总量包含盘后成交，已有盘中认证仍可复用。
	firstDayVolume = 1200
	if err := pullMinutes(s, code, next.Add(16*time.Hour), fetch, fallback); err != nil || len(calls) != 1 {
		t.Fatal("日内增量从尾部续写时重复拉取已核验日", calls, err)
	}
	if err := pullMinutes(s, code, day.AddDate(0, 0, 4).Add(16*time.Hour), fetch, fallback); err != nil ||
		len(calls) != 2 || !calls[1].Equal(next) {
		t.Fatal("跨年应只拉取剩余的交易日", calls, err)
	}
	if complete, err := s.MinuteYearComplete(code, 2025, day.Format(protocol.TimeLayout)); err != nil || !complete {
		t.Fatal("跨年未延伸旧覆盖区间", complete, err)
	}
	if rows, err := s.QueryMinute(code, "", ""); err != nil || len(rows) != 482 {
		t.Fatal("延伸覆盖后应保留两天的分钟线", len(rows), err)
	}
}

func TestMinuteFallbackDisabledAfterPartialYear(t *testing.T) {
	cfg := &Config{Store: minuteTestStore(t), StartAt: "20251230", Codes: []string{"sz.000001"}}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Service 必须使用构造时的配置快照。
	cfg.Minute = true
	cfg.Codes[0] = "sh.000001"
	if got := s.Config(); got.Minute || got.Codes[0] != "sz.000001" {
		t.Fatal("Service 配置被调用方修改", got)
	}
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	day := s.Start()
	ks, err := tradesToMinutes(day, fallbackTrades(), 1000, protocol.StockRules())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveMinuteFallbackComplete(code, 2025, day.Format("2006-01-02 15:04"), day.Add(16*time.Hour).Format("2006-01-02 15:04"), ks); err != nil {
		t.Fatal(err)
	}
	if complete, err := s.MinuteYearComplete(code, 2025, day.Format("2006-01-02 15:04")); err != nil || complete {
		t.Fatal("部分兜底范围被当作整年完成", complete, err)
	}
	now := time.Date(2026, 1, 2, 16, 0, 0, 0, protocol.Location())
	called := false
	if err := pullMinutes(s, code, now, func(from string) ([]*model.KlineMinute, error) {
		called = true
		if from != day.Format(protocol.TimeLayout) {
			t.Fatal("关闭兜底后跳过部分覆盖范围", from)
		}
		return nil, nil
	}, nil); err != nil || !called {
		t.Fatal("关闭兜底后没有继续原生扫描", called, err)
	}
}

func TestMinuteFallbackIgnoresEmptyNativeScanCache(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s := minuteTestService(t, Config{StartAt: "20250106", Codes: []string{"sz.000001"}})
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	day := s.Start()
	now := time.Date(2026, 1, 6, 16, 0, 0, 0, protocol.Location())
	if err := s.SaveMinuteEmptyScan(code, 2025, day.Format("2006-01-02 15:04"), now); err != nil {
		t.Fatal(err)
	}
	calls := 0
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: day.Format(time.DateOnly), Volume: 1000}}, nil
		},
		trades: testDayTrades(func(d time.Time) (protocol.Trades, error) {
			calls++
			return fallbackTrades(), nil
		}),
	}
	err := pullMinutes(s, code, now, func(from string) ([]*model.KlineMinute, error) {
		if from != day.Format(protocol.TimeLayout) {
			t.Fatal("空原生历史缓存阻止了分笔兜底", from)
		}
		return []*model.KlineMinute{{Time: now.Add(-time.Hour).Format("2006-01-02 15:04"), Close: 20}}, nil
	}, fallback)
	if err != nil || calls != 1 {
		t.Fatal("未补缺失历史交易日", calls, err)
	}
	rows, err := s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 242 {
		t.Fatal("分笔兜底数据未写入", len(rows), err)
	}
}

func testDayTrades(load func(time.Time) (protocol.Trades, error)) func(time.Time) (*tdx.TradeResp, error) {
	return func(day time.Time) (*tdx.TradeResp, error) {
		ts, err := load(day)
		if err != nil {
			return nil, err
		}
		date := day.Format("20060102")
		resp := &tdx.TradeResp{Date: date, Count: len(ts)}
		for _, tr := range ts {
			resp.List = append(resp.List, tdx.Trade{Date: date, Time: tr.Time + ":00", Price: &tr.Price, Volume: int64(tr.Volume) * protocol.SharesPerLot, Standard: tr})
		}
		return resp, nil
	}
}
