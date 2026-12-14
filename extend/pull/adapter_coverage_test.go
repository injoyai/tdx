package pull

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/storage"
	"github.com/injoyai/tdx/v2/extend/storage/sqlite"
	"github.com/injoyai/tdx/v2/protocol"
)

func minuteTestStore(t *testing.T) *sqlite.PullStore {
	t.Helper()
	store, err := sqlite.NewPull(t.TempDir(), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func minuteTestService(t *testing.T, cfg Config) *Service {
	t.Helper()
	cfg.Store = minuteTestStore(t)
	service, err := New(&cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { service.Close() })
	return service
}

func coverageTestService(t *testing.T, start string) (*Service, model.Code) {
	t.Helper()
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	return minuteTestService(t, Config{StartAt: start, Codes: []string{code.Key()}}), code
}

func coverageTestMinutes(t *testing.T, day time.Time) []*model.KlineMinute {
	t.Helper()
	rows, err := tradesToMinutes(day, fallbackTrades(), 1000, protocol.StandardRules(protocol.SecurityStock))
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestMinuteLegacyCoverageNativeScan(t *testing.T) {
	s := minuteTestService(t, Config{StartAt: "20251230", Codes: []string{"sz.000001"}})
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	day := s.Start()
	full := append(coverageTestMinutes(t, day), coverageTestMinutes(t, day.AddDate(0, 0, 1))...)
	var partial []*model.KlineMinute
	for _, row := range full {
		row.Source = ""
		if row.Time != "2025-12-31 13:01" {
			partial = append(partial, row)
		}
	}
	old := &model.MinuteCoverage{From: "2025-12-30 00:00", Through: "2026-01-01 00:00", TradeFallback: true}
	if err := s.store.SaveMinute(code, 2025, old.From, full, old); err != nil {
		t.Fatal(err)
	}
	var start string
	fetch := func(from string) ([]*model.KlineMinute, error) {
		start = from
		// 跨年分页可能连带返回上一年的不完整记录。
		return partial, nil
	}
	if err := pullMinutes(s, code, day.AddDate(0, 0, 6), fetch, nil); err != nil {
		t.Fatal(err)
	}
	rows, err := s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 482 || start != old.Through {
		t.Fatalf("关闭补线后扫描起点=%s，保留 %d 根，err=%v", start, len(rows), err)
	}
	mark, err := s.QueryMinuteCoverage(code, 2025)
	if err != nil || mark == nil || *mark != *old {
		t.Fatalf("原生扫描不应改变旧分笔核验状态，得到 %+v，err=%v", mark, err)
	}
}

func TestMinuteCoverageRetriesIncompleteYearEnd(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s, code := coverageTestService(t, "20261230")
	first := s.Start()
	last := first.AddDate(0, 0, 1)
	date := last.Format(time.DateOnly)
	year := first.Year()
	gap := &model.KlineMinute{Time: date + " 09:31", Volume: 500}
	native := coverageTestMinutes(t, first)
	for _, row := range native {
		row.Source = ""
	}
	fetch := func(string) ([]*model.KlineMinute, error) { return append(native, gap), nil }
	var tradeDays []string
	unavailable := errors.New("分笔尚不可用")
	tradeErr := unavailable
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: first.Format(time.DateOnly), Volume: 1000}, {Time: date, Volume: 1000}}, nil
		},
		trades: testDayTrades(func(day time.Time) (protocol.Trades, error) {
			tradeDays = append(tradeDays, day.Format(time.DateOnly))
			return fallbackTrades(), tradeErr
		}),
	}
	check := func(wantThrough string, wantRows int, wantVolume int64, wantComplete bool) {
		t.Helper()
		mark, err := s.QueryMinuteCoverage(code, year)
		if err != nil || mark == nil || !mark.IntradayVolumeChecked || mark.Through != wantThrough {
			t.Fatalf("覆盖=%+v, err=%v, 期望截止=%s", mark, err, wantThrough)
		}
		rows, err := s.QueryMinute(code, date+" 00:00", date+" 15:00")
		var volume int64
		for _, row := range rows {
			volume += row.Volume
		}
		if err != nil || len(rows) != wantRows || volume != wantVolume {
			t.Fatalf("分钟数=%d, 股数=%d, err=%v", len(rows), volume, err)
		}
		done, err := s.MinuteYearComplete(code, year, first.Format(protocol.TimeLayout))
		if err != nil || done != wantComplete {
			t.Fatalf("年度完成=%v, err=%v", done, err)
		}
		t.Logf("覆盖截止=%s, 年末分钟数=%d, 股数=%d, 年度完成=%v", mark.Through, len(rows), volume, done)
	}
	if err := pullMinutes(s, code, last.Add(16*time.Hour), fetch, fallback); err != nil {
		t.Fatal(err)
	}
	beforeGap := last.Format(protocol.TimeLayout)
	check(beforeGap, 1, 500, false)
	if len(tradeDays) != 0 {
		t.Fatalf("当天请求了历史分笔: %v", tradeDays)
	}
	afterRollover := last.AddDate(0, 0, 4).Add(16 * time.Hour)
	if err := pullMinutes(s, code, afterRollover, fetch, fallback); !errors.Is(err, unavailable) {
		t.Fatalf("跨年应复查年末缺口: %v", err)
	}
	check(beforeGap, 1, 500, false)
	tradeErr = nil
	if err := pullMinutes(s, code, afterRollover, fetch, fallback); err != nil {
		t.Fatal(err)
	}
	check(last.AddDate(0, 0, 1).Format(protocol.TimeLayout), 241, 1000, true)
	if len(tradeDays) != 2 || tradeDays[0] != date || tradeDays[1] != date {
		t.Fatalf("应只复查缺口日: %v", tradeDays)
	}
}

func TestMinuteCoverageTruncatesAfterUnverifiedRewrite(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s, code := coverageTestService(t, "20261230")
	first := s.Start()
	last := first.AddDate(0, 0, 1)
	date := last.Format(time.DateOnly)
	from := first.Format(protocol.TimeLayout)
	year := first.Year()
	through := last.AddDate(0, 0, 1).Format(protocol.TimeLayout)
	rows := append(coverageTestMinutes(t, first), coverageTestMinutes(t, last)...)
	if err := s.SaveMinuteFallbackComplete(code, year, from, through, rows); err != nil {
		t.Fatal(err)
	}
	writeFrom := date + " 13:01"
	check := func(wantThrough string, wantRows int) {
		t.Helper()
		mark, err := s.QueryMinuteCoverage(code, year)
		if err != nil || mark == nil || mark.From != from || mark.Through != wantThrough {
			t.Fatalf("覆盖=%+v, err=%v", mark, err)
		}
		rows, err := s.QueryMinute(code, "", "")
		if err != nil || len(rows) != wantRows {
			t.Fatalf("分钟数=%d, err=%v", len(rows), err)
		}
		t.Logf("覆盖=%s 至 %s, 分钟数=%d", mark.From, mark.Through, len(rows))
	}
	if err := s.SaveMinute(code, year, writeFrom, rows[241+121:]); err != nil {
		t.Fatal(err)
	}
	check(through, 482)
	bad := []*model.KlineMinute{{Time: writeFrom, Volume: 450}, {Time: writeFrom, Volume: 500}}
	if err := s.SaveMinute(code, year, writeFrom, bad); err == nil {
		t.Fatal("重复时间应当回滚")
	}
	check(through, 482)
	native := &model.KlineMinute{Time: writeFrom, Volume: 400}
	if err := s.SaveMinute(code, year, writeFrom, []*model.KlineMinute{native}); err != nil {
		t.Fatal(err)
	}
	check(writeFrom, 241+122)
	done, err := s.MinuteYearComplete(code, year, from)
	if err != nil || done {
		t.Fatalf("重写后年度完成=%v, err=%v", done, err)
	}
	var tradeDays []string
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: first.Format(time.DateOnly), Volume: 1000}, {Time: date, Volume: 1000}}, nil
		},
		trades: testDayTrades(func(day time.Time) (protocol.Trades, error) {
			tradeDays = append(tradeDays, day.Format(time.DateOnly))
			return fallbackTrades(), nil
		}),
	}
	if err := pullMinutes(s, code, last.AddDate(0, 0, 4), func(string) ([]*model.KlineMinute, error) {
		return []*model.KlineMinute{native}, nil
	}, fallback); err != nil {
		t.Fatal(err)
	}
	check(through, 482)
	if len(tradeDays) != 1 || tradeDays[0] != date {
		t.Fatalf("只需重新核验被重写的交易日: %v", tradeDays)
	}
}

func TestMinuteCoverageAcceptsCompleteNativeCorrection(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s, code := coverageTestService(t, "20260105")
	day := s.Start()
	date := day.Format(time.DateOnly)
	rows := coverageTestMinutes(t, day)
	for _, row := range rows {
		row.Source = ""
	}
	fetch := func(string) ([]*model.KlineMinute, error) { return rows, nil }
	tradeCalls := 0
	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: date, Volume: 1200}}, nil
		},
		trades: testDayTrades(func(time.Time) (protocol.Trades, error) {
			tradeCalls++
			return nil, errors.New("原历史分笔已不可用")
		}),
	}
	if err := pullMinutes(s, code, day.Add(16*time.Hour), fetch, fallback); err != nil {
		t.Fatal(err)
	}
	corrected := *rows[len(rows)-1]
	corrected.Volume = 100
	rows[len(rows)-1] = &corrected
	if err := pullMinutes(s, code, day.AddDate(0, 0, 1).Add(16*time.Hour), fetch, fallback); err != nil {
		t.Fatal(err)
	}
	stored, err := s.QueryMinute(code, date+" 00:00", date+" 15:00")
	if err != nil || len(stored) != 241 || stored[240].Source != "" || stored[240].Volume != 100 || tradeCalls != 0 {
		t.Fatalf("原生更正未落库: 分钟数=%d, 分笔请求=%d, err=%v", len(stored), tradeCalls, err)
	}
	mark, err := s.QueryMinuteCoverage(code, day.Year())
	if err != nil || !minuteDayCovered(mark, date) {
		t.Fatalf("覆盖=%+v, err=%v", mark, err)
	}
	t.Logf("分钟数=%d, 收盘分钟=%s, 更正后股数=%d, 分笔请求=%d", len(stored), stored[240].Time, stored[240].Volume, tradeCalls)
}

func TestMinuteCoverageRejectsOffGridMinutes(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	for _, fullDay := range []bool{false, true} {
		name := "partial"
		if fullDay {
			name = "complete"
		}
		t.Run(name, func(t *testing.T) {
			s, code := coverageTestService(t, "20260105")
			day := s.Start()
			date := day.Format(time.DateOnly)
			now := day.AddDate(1, 0, 0)
			trades := protocol.Trades{
				{Time: "09:25", Volume: 1, Price: 10},
				{Time: "09:30", Volume: 5, Price: 10},
				{Time: "11:29", Volume: 4, Price: 10},
			}
			f := &minuteFallback{
				days: func(time.Time) ([]tdx.Kline, error) {
					return []tdx.Kline{{Time: date, Volume: 1000}}, nil
				},
				trades: testDayTrades(func(time.Time) (protocol.Trades, error) { return trades, nil }),
			}
			good := []*model.KlineMinute{{Time: date + " 09:31", Volume: 500, Close: 10}}
			if fullDay {
				var err error
				good, err = tradesToMinutes(day, trades, 1000, protocol.StandardRules(protocol.SecurityStock))
				if err != nil {
					t.Fatal(err)
				}
				for _, row := range good {
					row.Source = ""
				}
			}
			bad := append(append([]*model.KlineMinute(nil), good...), &model.KlineMinute{Time: date + " 13:00", Volume: 400, Close: 10})
			check := func(wantRows int, wantVolume int64, wantDone bool) {
				t.Helper()
				rows, err := s.QueryMinute(code, date+" 00:00", date+" 23:59")
				if err != nil {
					t.Fatal(err)
				}
				var volume int64
				for _, row := range rows {
					volume += row.Volume
				}
				done, err := s.MinuteYearComplete(code, day.Year(), day.Format(protocol.TimeLayout))
				if err != nil || len(rows) != wantRows || volume != wantVolume || done != wantDone {
					t.Fatalf("分钟=%d, 股数=%d, 年度完成=%v, err=%v", len(rows), volume, done, err)
				}
				t.Logf("分钟=%d, 股数=%d, 年度完成=%v", len(rows), volume, done)
			}
			if err := pullMinutes(s, code, now, func(string) ([]*model.KlineMinute, error) {
				return bad, nil
			}, f); err == nil || !strings.Contains(err.Error(), date+" 13:00") {
				t.Errorf("异常分钟应报告源时间: %v", err)
			}
			wantVolume := int64(500)
			if fullDay {
				wantVolume = 1000
			}
			check(len(good), wantVolume, false)
			if err := pullMinutes(s, code, now, func(string) ([]*model.KlineMinute, error) {
				return good, nil
			}, f); err != nil {
				t.Fatal(err)
			}
			check(241, 1000, true)
		})
	}
}

func TestMinuteCoveragePreservesStoredOffGridMinutes(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s, code := coverageTestService(t, "20260105")
	day := s.Start()
	date := day.Format(time.DateOnly)
	rows := coverageTestMinutes(t, day)
	offGrid := &model.KlineMinute{Time: date + " 13:00", Volume: 400}
	if err := s.SaveMinute(code, day.Year(), rows[0].Time, append(rows, offGrid)); err != nil {
		t.Fatal(err)
	}
	f := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: date, Volume: 1000}}, nil
		},
		trades: testDayTrades(func(time.Time) (protocol.Trades, error) {
			t.Error("有钟面异常的交易日不应拉取分笔")
			return nil, nil
		}),
	}
	err := pullMinutes(s, code, day.AddDate(1, 0, 0), func(string) ([]*model.KlineMinute, error) { return nil, nil }, f)
	if err == nil || !strings.Contains(err.Error(), offGrid.Time) {
		t.Fatalf("未报告库内异常分钟 %s: %v", offGrid.Time, err)
	}
	existing, err := s.QueryMinute(code, offGrid.Time, offGrid.Time)
	if err != nil || len(existing) != 1 || existing[0].Volume != offGrid.Volume {
		t.Fatalf("库内异常原始记录应保留: %v, err=%v", existing, err)
	}
	mark, err := s.QueryMinuteCoverage(code, day.Year())
	if err != nil || mark != nil {
		t.Fatalf("库内异常分钟不应获得覆盖标记: %+v, err=%v", mark, err)
	}
}

func TestMinuteCoverageRecoversStoredOffGridMinutes(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s, code := coverageTestService(t, "20260105")
	day := s.Start()
	date := day.Format(time.DateOnly)
	previous := &model.KlineMinute{Time: day.AddDate(0, 0, -1).Format(time.DateOnly) + " 15:00", Volume: 600}
	early := &model.KlineMinute{Time: date + " 09:29", Volume: 100}
	noon := &model.KlineMinute{Time: date + " 13:00", Volume: 400}
	stored := append([]*model.KlineMinute{previous, early, noon}, coverageTestMinutes(t, day)...)
	if err := s.SaveMinute(code, day.Year(), previous.Time, stored); err != nil {
		t.Fatal(err)
	}
	native := coverageTestMinutes(t, day)
	for _, row := range native {
		row.Source = ""
		row.Close = 99
	}
	var daily []tdx.Kline
	f := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) { return daily, nil },
		trades: testDayTrades(func(time.Time) (protocol.Trades, error) {
			t.Fatal("修复已有整日原生分钟不需要分笔")
			return nil, nil
		}),
	}
	update := func(rows []*model.KlineMinute) error {
		return pullMinutes(s, code, day.AddDate(1, 0, 0), func(string) ([]*model.KlineMinute, error) { return rows, nil }, f)
	}
	check := func(count int, volume int64, source string, complete bool) {
		t.Helper()
		rows, err := s.QueryMinute(code, date+" 00:00", date+" 23:59")
		if err != nil || len(rows) != count {
			t.Fatalf("整日分钟数=%d, err=%v, 预期=%d", len(rows), err, count)
		}
		var total int64
		for i, row := range rows {
			total += row.Volume
			if complete && (row.Time != native[i].Time || row.Close != native[i].Close || row.Source != source) {
				t.Fatalf("未采用原生记录: %+v", row)
			}
			if !complete && row.Time != early.Time && row.Time != noon.Time && row.Source != model.MinuteSourceTrade {
				t.Fatalf("证据不足时原有合成记录被替换: %+v", row)
			}
		}
		done, err := s.MinuteYearComplete(code, day.Year(), day.Format(protocol.TimeLayout))
		if err != nil || total != volume || rows[len(rows)-1].Source != source || done != complete {
			t.Fatalf("整日股数=%d, 末条来源=%q, 年度完成=%t, err=%v", total, rows[len(rows)-1].Source, done, err)
		}
		earlier, err := s.QueryMinute(code, previous.Time, previous.Time)
		if err != nil || len(earlier) != 1 || earlier[0].Volume != previous.Volume {
			t.Fatalf("扫描范围前的记录发生变化: %+v, err=%v", earlier, err)
		}
		t.Logf("分钟=%d, 股数=%d, 年度完成=%t", len(rows), total, done)
	}
	expectFailure := func(rows []*model.KlineMinute) {
		t.Helper()
		if err := update(rows); err == nil || !strings.Contains(err.Error(), early.Time) {
			t.Fatalf("应报告库内异常时间 %s: %v", early.Time, err)
		}
		check(243, 1500, model.MinuteSourceTrade, false)
	}
	expectFailure(native)
	daily = []tdx.Kline{{Time: date, Volume: 1100}}
	expectFailure(native)
	daily[0].Volume = 1000
	expectFailure(native[1:])
	expectFailure(append(append([]*model.KlineMinute(nil), native...), native[0]))
	expectFailure(append(append([]*model.KlineMinute(nil), native...), noon))

	for range 2 {
		if err := update(native); err != nil {
			t.Fatal(err)
		}
		check(241, 1000, "", true)
	}
}

func TestMinuteFallbackWritesOnlyItsSnapshot(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	for _, tc := range []struct {
		name        string
		clock       string
		publish     bool
		wantRetry   bool
		dailyVolume int64
	}{
		{"stored-after-cutoff", "15:00", false, false, 1000},
		{"published-at-cutoff", "09:31", true, false, 1000},
		{"published-before-cutoff", "09:30", true, true, 1000},
		{"retained-after-failed-repair", "15:00", false, false, 1200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, code := coverageTestService(t, "20260105")
			day := s.Start()
			date := day.Format(time.DateOnly)
			next := day.AddDate(0, 0, 1)
			now := next.Add(9*time.Hour + 30*time.Minute)
			native := coverageTestMinutes(t, day)
			for _, row := range native {
				row.Source = ""
			}
			abnormal := &model.KlineMinute{Time: date + " 13:00", Volume: 400}
			later := &model.KlineMinute{Time: next.Format(time.DateOnly) + " " + tc.clock, Volume: 900, Close: 11}
			stored := append(append([]*model.KlineMinute(nil), native...), abnormal)
			if !tc.publish {
				stored = append(stored, later)
			}
			if err := s.SaveMinute(code, day.Year(), date+" 00:00", stored); err != nil {
				t.Fatal(err)
			}
			publish := tc.publish
			f := &minuteFallback{
				days: func(time.Time) ([]tdx.Kline, error) {
					if publish {
						publish = false
						if err := s.SaveMinute(code, day.Year(), later.Time, []*model.KlineMinute{later}); err != nil {
							return nil, err
						}
					}
					return []tdx.Kline{{Time: date, Volume: tc.dailyVolume}}, nil
				},
			}
			fetch := func(string) ([]*model.KlineMinute, error) { return native, nil }
			check := func(wantRows int, wantCovered bool) {
				t.Helper()
				preserved, err := s.QueryMinute(code, later.Time, later.Time)
				if err != nil || len(preserved) != 1 || preserved[0].Volume != later.Volume || preserved[0].Close != later.Close {
					t.Fatalf("后续分钟丢失或被修改: %+v, err=%v", preserved, err)
				}
				recovered, err := s.QueryMinute(code, date+" 00:00", date+" 23:59")
				if err != nil || len(recovered) != wantRows {
					t.Fatalf("修复日分钟=%d, 期望=%d, err=%v", len(recovered), wantRows, err)
				}
				mark, err := s.QueryMinuteCoverage(code, day.Year())
				if err != nil || minuteDayCovered(mark, date) != wantCovered {
					t.Fatalf("修复日覆盖=%+v, err=%v", mark, err)
				}
				t.Logf("修复日分钟=%d, 后续 %s 分钟股数=%d, 已核验=%t", len(recovered), later.Time, preserved[0].Volume, wantCovered)
			}
			err := pullMinutes(s, code, now, fetch, f)
			if tc.dailyVolume != 1000 {
				if err == nil || !strings.Contains(err.Error(), "日线量无法核对") {
					t.Fatalf("未报告复核失败: %v", err)
				}
				check(242, false)
				return
			}
			if tc.wantRetry {
				if !errors.Is(err, storage.ErrMinuteRangeChanged) {
					t.Fatalf("范围内写入应使旧快照失效: %v", err)
				}
				check(242, false)
				err = pullMinutes(s, code, now, fetch, f)
			}
			if err != nil {
				t.Fatal(err)
			}
			check(241, true)
		})
	}
}

func TestMinuteFallbackNeedsRangeWriter(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s, err := New(&Config{Store: testStore(t.Name()), StartAt: "20260105", Codes: []string{"sz.000001"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	now := s.Start().Add(16 * time.Hour)
	fetch := func(string) ([]*model.KlineMinute, error) {
		t.Fatal("后端不支持有界写入时不应继续拉取")
		return nil, nil
	}
	if err := pullMinutes(s, code, now, fetch, &minuteFallback{}); err == nil || !strings.Contains(err.Error(), "MinuteRangeStore") {
		t.Fatalf("未报告缺少有界写入能力: %v", err)
	}
}

func TestMinuteFetchPreservesConcurrentCorrection(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s, code := coverageTestService(t, "20260105")
	day := s.Start()
	fetched := coverageTestMinutes(t, day)
	for _, row := range fetched {
		row.Source = ""
		row.Open, row.High, row.Low, row.Close = 10, 10, 10, 10
	}
	if err := s.SaveMinute(code, day.Year(), fetched[0].Time, fetched); err != nil {
		t.Fatal(err)
	}
	newer := *fetched[len(fetched)-1]
	newer.Open, newer.High, newer.Low, newer.Close = 11, 11, 11, 11

	fallback := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: day.Format(time.DateOnly), Volume: 1000}}, nil
		},
		trades: testDayTrades(func(day time.Time) (protocol.Trades, error) { return fallbackTrades(), nil }),
	}
	pullErr := pullMinutes(s, code, day.AddDate(0, 0, 1), func(string) ([]*model.KlineMinute, error) {
		// Simulate a newer writer committing after the source snapshot was fixed but before fetch returns it.
		if err := s.SaveMinute(code, day.Year(), newer.Time, []*model.KlineMinute{&newer}); err != nil {
			return nil, err
		}
		return fetched, nil
	}, fallback)
	stored, err := s.QueryMinute(code, newer.Time, newer.Time)
	if err != nil || len(stored) != 1 {
		t.Fatalf("read back: %v, %v", stored, err)
	}
	t.Logf("committed by newer writer=%g, stored after synchronization=%g, pullError=%v", newer.Close, stored[0].Close, pullErr)
	if !errors.Is(pullErr, storage.ErrMinuteRangeChanged) || stored[0].Close != newer.Close {
		t.Fatal("stale native response overwrote a newer concurrent correction")
	}
}

func TestUpdateRetriesMinuteSnapshotConflict(t *testing.T) {
	s := testService(t)
	s.day, s.minute, s.retry = false, true, 3
	s.cfg.RetryDelay = time.Millisecond
	u := &updateTestUnit{minFailures: 1, err: storage.ErrMinuteRangeChanged}
	s.units = []Unit{u}
	if err := s.Update(true); err != nil || u.minCalls != 2 {
		t.Fatalf("分钟尝试次数=%d, err=%v", u.minCalls, err)
	}
}

func TestNativeHistoryPreservesIncompleteDays(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s, code := coverageTestService(t, "20251229")
	day := s.Start().AddDate(0, 0, 1)
	f := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: day.Format(time.DateOnly), Volume: 1000}}, nil
		},
		trades: testDayTrades(func(d time.Time) (protocol.Trades, error) { return fallbackTrades(), nil }),
	}
	empty := func(string) ([]*model.KlineMinute, error) { return nil, nil }
	if err := pullMinutes(s, code, day.Add(40*time.Hour), empty, f); err != nil {
		t.Fatal(err)
	}
	read := func() []*model.KlineMinute {
		t.Helper()
		rows, err := s.QueryMinute(code, "2025-12-30 00:00", "2025-12-30 23:59")
		if err != nil || len(rows) != 241 {
			t.Fatal(len(rows), err)
		}
		return rows
	}
	before := read()
	native := coverageTestMinutes(t, day)
	for _, row := range native {
		row.Source = ""
	}
	now := day.AddDate(0, 0, 7)
	for _, gap := range []int{121, 0, 240, -1} {
		fetch := func(from string) ([]*model.KlineMinute, error) {
			if from != s.Start().Format(protocol.TimeLayout) {
				t.Fatal("过早跳过旧年度", from)
			}
			var batch []*model.KlineMinute
			for i, row := range native {
				if i != gap {
					batch = append(batch, row)
				}
			}
			// 缺失开盘分钟时仅返回当天剩余部分，其他情况也刷新前一天。
			if gap != 0 {
				batch = append(batch, &model.KlineMinute{Time: "2025-12-29 14:59", Close: 11})
			}
			return append(batch, &model.KlineMinute{Time: "2026-01-05 09:31", Volume: 100}), nil
		}
		if err := pullMinutes(s, code, now, fetch, nil); err != nil {
			t.Fatal(err)
		}
		want := before
		if gap < 0 {
			want = native
		}
		if !reflect.DeepEqual(read(), want) {
			t.Fatalf("缺口 %d 时旧合成日有误", gap)
		}
		if done, err := s.MinuteYearComplete(code, 2025, s.Start().Format(protocol.TimeLayout)); err != nil || done != (gap < 0) {
			t.Fatal(gap, done, err)
		}
	}
}

func TestNativeHistoryChecksSyntheticPrefixBeforeCompletion(t *testing.T) {
	for _, start := range []string{"20251229", "20251231"} {
		t.Run(start, func(t *testing.T) {
			s, code := coverageTestService(t, start)
			day := time.Date(2025, 12, 29, 0, 0, 0, 0, protocol.Location())
			first := coverageTestMinutes(t, day)
			middle := coverageTestMinutes(t, day.AddDate(0, 0, 1))
			last := coverageTestMinutes(t, day.AddDate(0, 0, 2))
			for _, rows := range [][]*model.KlineMinute{first, last} {
				for _, row := range rows {
					row.Source = ""
				}
			}
			want := append(append(first, middle...), last...)
			if err := s.SaveMinute(code, 2025, "", want); err != nil {
				t.Fatal(err)
			}
			// 第一轮仅返回最后一天的修订值。前两天应参与范围判断，但不应重写。
			last[0].Close++
			now := day.AddDate(0, 0, 7)
			from := s.Start().Format(protocol.TimeLayout)
			scan := func(batch []*model.KlineMinute, complete bool) {
				t.Helper()
				result, err := pullMinutesResult(s, code, now, func(at string) ([]*model.KlineMinute, error) {
					if at != from {
						t.Fatalf("扫描起点 %s，预期 %s", at, from)
					}
					return batch, nil
				}, nil)
				if err != nil || result.Saved != len(batch) {
					t.Fatal(result, err)
				}
				rows, err := s.QueryMinute(code, "", "")
				if err != nil || !reflect.DeepEqual(rows, want) {
					t.Fatal("请求前缀或原生修订值有误", len(rows), err)
				}
				if done, err := s.MinuteYearComplete(code, 2025, from); err != nil || done != complete {
					t.Fatalf("年度完成=%t，预期 %t，err=%v", done, complete, err)
				}
			}
			scan(last, start == "20251231")
			if start == "20251229" {
				// 第二轮补齐 30 日即可完成，未返回的 29 日只有原生记录。
				for _, row := range middle {
					row.Source = ""
				}
				scan(append(middle, last...), true)
			}
		})
	}
}

func TestNativeHistoryRetainsUnreturnedMinutes(t *testing.T) {
	s, code := coverageTestService(t, "20251230")
	old := []*model.KlineMinute{{Time: "2025-12-30 09:32", Close: 12}, {Time: "2025-12-31 15:00", Close: 13}}
	if err := s.SaveMinute(code, 2025, "", old); err != nil {
		t.Fatal(err)
	}
	fetch := func(string) ([]*model.KlineMinute, error) {
		return []*model.KlineMinute{{Time: "2025-12-30 09:33"}, {Time: "2025-12-30 09:31"}}, nil
	}
	if err := pullMinutes(s, code, s.Start().AddDate(0, 0, 7), fetch, nil); err != nil {
		t.Fatal(err)
	}
	rows, err := s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 4 || !reflect.DeepEqual([]*model.KlineMinute{rows[1], rows[3]}, old) {
		t.Fatal(rows, err)
	}
}

func TestMinuteRecheckKeepsFailedDayAndCommitsOtherDays(t *testing.T) {
	enableTestMinutes(t, protocol.TradeFallback)
	s, code := coverageTestService(t, "20251230")
	day := s.Start()
	old := coverageTestMinutes(t, day)
	if err := s.SaveMinute(code, 2025, "", old); err != nil {
		t.Fatal(err)
	}
	now := day.AddDate(0, 0, 7)
	network := errors.New("trades unavailable")
	bad := &model.KlineMinute{Time: "2025-12-30 13:01", Volume: 900, Close: 13}
	f := &minuteFallback{
		days: func(time.Time) ([]tdx.Kline, error) {
			return []tdx.Kline{{Time: "2025-12-30", Volume: 1000}, {Time: "2025-12-31", Volume: 1000}}, nil
		},
		trades: testDayTrades(func(d time.Time) (protocol.Trades, error) { return fallbackTrades(), nil }),
	}
	fetch := func(string) ([]*model.KlineMinute, error) { return []*model.KlineMinute{bad}, nil }
	for _, fail := range []bool{false, true} {
		if fail {
			f.trades = testDayTrades(func(d time.Time) (protocol.Trades, error) {
				if d.Equal(day) {
					return nil, network
				}
				return fallbackTrades(), nil
			})
		}
		err := pullMinutes(s, code, now, fetch, f)
		if fail && !errors.Is(err, network) || !fail && (err == nil || !strings.Contains(err.Error(), "原生 900 股，分笔 400 股")) {
			t.Fatal(err)
		}
		rows, err := s.QueryMinute(code, "", "")
		if err != nil || len(rows) != 482 || !reflect.DeepEqual(rows[:241], old) || !reflect.DeepEqual(rows[241:], coverageTestMinutes(t, day.AddDate(0, 0, 1))) {
			t.Fatal("失败日应恢复，其他日期仍可提交", len(rows), err)
		}
		if mark, err := s.QueryMinuteCoverage(code, 2025); err != nil || mark != nil {
			t.Fatal(mark, err)
		}
	}
	bad.Volume = 400
	f.trades = testDayTrades(func(d time.Time) (protocol.Trades, error) { return fallbackTrades(), nil })
	if err := pullMinutes(s, code, now, fetch, f); err != nil {
		t.Fatal(err)
	}
	rows, err := s.QueryMinute(code, bad.Time, bad.Time)
	if err != nil || len(rows) != 1 || !reflect.DeepEqual(rows[0], bad) {
		t.Fatal(rows, err)
	}
}

func TestFuturesMinuteSnapshot(t *testing.T) {
	code := model.Code{Market: protocol.MarketSHF, Code: "SC2701"}
	for _, tc := range []struct {
		name       string
		now        time.Time
		historical bool
	}{
		{"current", time.Date(2026, 1, 2, 15, 0, 0, 0, protocol.Location()), false},
		{"next source year", time.Date(2025, 12, 31, 21, 0, 0, 0, protocol.Location()), false},
		{"historical", time.Date(2027, 1, 2, 15, 0, 0, 0, protocol.Location()), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := minuteTestService(t, Config{StartAt: "20251231", Codes: []string{code.Key()}})
			const night = "2026-01-02 23:59"
			early := &model.KlineMinute{Time: "2026-01-02 00:00", Close: 2}
			old := &model.KlineMinute{Time: night, Close: 1}
			corrected := &model.KlineMinute{Time: night, Close: 4}
			if err := s.SaveMinute(code, 2026, "", []*model.KlineMinute{early, old}); err != nil {
				t.Fatal(err)
			}
			result, err := pullMinutesResult(s, code, tc.now, func(string) ([]*model.KlineMinute, error) {
				// 远端请求尚未返回时，另一写入方更正夜盘。
				return []*model.KlineMinute{old}, s.SaveMinute(code, 2026, night, []*model.KlineMinute{corrected})
			}, nil)
			if !errors.Is(err, storage.ErrMinuteRangeChanged) || result.Saved != 0 {
				t.Fatalf("快照冲突时不应提交 %+v, %v", result, err)
			}
			if cov, err := s.QueryMinuteCoverage(code, 2026); err != nil || cov != nil {
				t.Fatal("冲突后错误标记完成", cov, err)
			}
			day := &model.KlineMinute{Time: "2026-01-02 09:01", Close: 3}
			if err := pullMinutes(s, code, tc.now, func(string) ([]*model.KlineMinute, error) {
				return []*model.KlineMinute{day}, nil
			}, nil); err != nil {
				t.Fatal(err)
			}
			rows, err := s.QueryMinute(code, "", "")
			if err != nil || !reflect.DeepEqual(rows, []*model.KlineMinute{early, day, corrected}) {
				t.Fatalf("重试未保留凌晨、日盘和更正后的夜盘 %+v, %v", rows, err)
			}
			if done, err := s.MinuteYearComplete(code, 2026, "2026-01-01 00:00"); err != nil || done != tc.historical {
				t.Fatal("历史扫描标记错误", done, err)
			}
		})
	}
}

type appendBeforeReplaceStore struct {
	storage.BarStore
	ranges storage.MinuteRangeStore
	tail   *model.KlineMinute
}

func (s *appendBeforeReplaceStore) ReplaceMinuteRange(code model.Code, year int, batch storage.MinuteRange) error {
	if err := s.SaveMinute(code, year, s.tail.Time, []*model.KlineMinute{s.tail}, nil); err != nil {
		return err
	}
	return s.ranges.ReplaceMinuteRange(code, year, batch)
}

func TestFuturesMinuteConcurrentAppend(t *testing.T) {
	db := minuteTestStore(t)
	tail := &model.KlineMinute{Time: "2026-12-14 21:01", Close: 3}
	store := &appendBeforeReplaceStore{BarStore: db, ranges: db, tail: tail}
	code := model.Code{Market: protocol.MarketSHF, Code: "SC2701"}
	s, err := New(&Config{Store: store, StartAt: "20261201", Codes: []string{code.Key()}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	night := &model.KlineMinute{Time: "2026-12-11 23:59", Close: 1}
	if err := s.SaveMinute(code, 2026, "", []*model.KlineMinute{night}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 14, 15, 30, 0, 0, protocol.Location())
	err = pullMinutes(s, code, now, func(string) ([]*model.KlineMinute, error) {
		return []*model.KlineMinute{{Time: "2026-12-11 00:00", Close: 2}}, nil
	}, nil)
	if !errors.Is(err, storage.ErrMinuteRangeChanged) {
		t.Fatalf("并发追加应阻止旧快照写入，得到 %v", err)
	}
	rows, err := db.QueryMinute(code, "", "")
	if err != nil || !reflect.DeepEqual(rows, []*model.KlineMinute{night, tail}) {
		t.Fatalf("并发追加被覆盖 %+v, %v", rows, err)
	}
}
