package pull

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/storage"
	"github.com/injoyai/tdx/v2/internal/markettest"
	"github.com/injoyai/tdx/v2/protocol"
)

type rangeClient struct {
	*minuteMiddlewareClient
	calls [][3]string
	rows  []tdx.Kline
	err   error
}

func (c *rangeClient) GetKlineRange(code, from, to string) (*tdx.KlineResp, error) {
	c.calls = append(c.calls, [3]string{code, from, to})
	return &tdx.KlineResp{List: c.rows, Count: len(c.rows)}, c.err
}

type clockRangeClient struct {
	rangeClient
	history []string
	live    int
}

func (c *clockRangeClient) GetTradeAll(string) (*tdx.TradeResp, error) {
	c.live++
	return &tdx.TradeResp{Count: 1, List: []tdx.Trade{{Time: "22:31:00"}}}, nil
}

func (c *clockRangeClient) GetHistoryTradeDay(date, code string) (*tdx.TradeResp, error) {
	c.history = append(c.history, date)
	return &tdx.TradeResp{Date: date, Count: 1, List: []tdx.Trade{{Date: date, Time: "09:31:00"}}}, nil
}

func TestMinuteRangeTradeClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		i, err := protocol.ParseInstrument("us.AAPL")
		if err != nil {
			t.Fatal(err)
		}
		rules, _ := i.Rules()
		rules.MinuteMiddlewares = []protocol.MinuteMiddleware{protocol.MinuteFunc(func(day *protocol.MinuteContext) error {
			ticks, err := day.Trades()
			if err != nil {
				return err
			}
			if len(ticks) != 1 || ticks[0].Time != "09:31:00" {
				t.Errorf("%s: unexpected trades %+v", day.Date, ticks)
			}
			return nil
		})}
		start := time.Date(2026, 12, 14, 0, 0, 0, 0, protocol.Location())
		s := &Service{start: start, end: start, cfg: &Config{EndAt: "20261214"}}
		c := &clockRangeClient{}
		c.rows = []tdx.Kline{{Time: "2026-12-14 09:31"}}
		// 北京 23:00 和次日 01:00 同属纽约 14 日，次日 14:00 才已跨过纽约午夜。
		for _, hours := range []int{23, 25, 38} {
			time.Sleep(time.Until(start.Add(time.Duration(hours) * time.Hour)))
			if _, err := fetchMinuteRange(s, fixedPool[tdx.ExClient]{c}, i, rules, nil); err != nil {
				t.Fatal(err)
			}
		}
		if c.live != 2 || !reflect.DeepEqual(c.history, []string{"20261214"}) {
			t.Errorf("live=%d history=%v", c.live, c.history)
		}
	})
}

func TestMinuteRangeConfig(t *testing.T) {
	store := minuteTestStore(t)
	cfg := Config{Store: store, Codes: []string{"us.AAPL"}, StartAt: "20240229", EndAt: "20240229"}
	for _, end := range []string{"2024-02-29", "20240230", "20240228", "99991231"} {
		bad := cfg
		bad.EndAt = end
		if _, err := New(&bad); err == nil {
			t.Fatal("accepted end", end)
		}
	}
	bad := cfg
	bad.Day = true
	if _, err := New(&bad); err == nil {
		t.Fatal("unbounded daily update accepted")
	}
	bad = cfg
	bad.Store = testStore(t.Name())
	if _, err := New(&bad); err == nil || !strings.Contains(err.Error(), "MinuteRangeStore") {
		t.Fatal(err)
	}
	newService := func() *Service {
		t.Helper()
		s, err := New(&cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	a := newService()
	cfg.EndAt = "20240301"
	b := newService()
	if a.updateKey("pull") == b.updateKey("pull") || a.Config().EndAt != "20240229" || a.day || !a.minute {
		t.Fatal("range scope or configuration not isolated")
	}
	cfg.StartAt = ""
	if got := newService().Start().Format("20060102"); got != "20220301" {
		t.Fatal(got)
	}
}

func TestMinuteRangeBackfill(t *testing.T) {
	c := &rangeClient{rows: []tdx.Kline{
		{Time: "2024-12-30 23:59", Close: 99},
		{Time: "2024-12-31 00:00", Close: 10},
		{Time: "2025-01-01 23:59", Close: 20},
		{Time: "2025-01-02 00:00", Close: 99},
	}}
	s := minuteTestService(t, Config{Codes: []string{"us.AAPL"}, ExPool: fixedPool[tdx.ExClient]{c}, StartAt: "20241231", EndAt: "20250101"})
	code := model.Code{Market: protocol.MarketUS, Code: "AAPL"}
	first := []*model.KlineMinute{{Time: "2024-12-30 23:59", Close: 1}, {Time: "2024-12-31 00:00", Close: 2}, {Time: "2024-12-31 12:34", Close: 3}}
	last := []*model.KlineMinute{{Time: "2025-01-02 00:00", Close: 4}}
	if err := s.SaveMinuteComplete(code, 2024, "2024-01-01 00:00", first); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveMinute(code, 2025, "", last); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveMinuteEmptyScan(code, 2025, "2025-01-01 00:00", time.Now()); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.Update(true); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(c.calls, [][3]string{{"us.AAPL", "20241231", "20250101"}}) {
		t.Fatal(c.calls)
	}
	want := []*model.KlineMinute{first[0], minuteRow(c.rows[1]), first[2], minuteRow(c.rows[2]), last[0]}
	check := func() {
		t.Helper()
		got, err := s.QueryMinute(code, "", "")
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("rows=%+v err=%v", got, err)
		}
		if mark, err := s.QueryMinuteCoverage(code, 2025); err != nil || mark != nil {
			t.Fatal(mark, err)
		}
		if mark, err := s.QueryMinuteCoverage(code, 2024); err != nil || mark == nil || mark.From != "2024-01-01 00:00" {
			t.Fatal(mark, err)
		}
	}
	check()
	c.rows = nil
	if err := s.UpdateWithOptions(context.Background(), UpdateOptions{AllowEarly: true, Recheck: true}); err != nil || len(c.calls) != 2 {
		t.Fatal(err, c.calls)
	}
	check()
	c.err = errors.New("range failed")
	c.rows = []tdx.Kline{{Time: "2024-12-31 00:00", Close: 77}}
	if err := s.UpdateWithOptions(context.Background(), UpdateOptions{AllowEarly: true, Recheck: true}); !errors.Is(err, c.err) {
		t.Fatal(err)
	}
	check()
}

func TestMinuteRangeFillsGapBeforeLastBar(t *testing.T) {
	c := &rangeClient{rows: []tdx.Kline{
		{Time: "2025-01-06 14:59", Close: 10},
		{Time: "2025-01-06 15:00", Close: 11},
	}}
	s := minuteTestService(t, Config{
		Codes: []string{"sh.880741"}, Pool: fixedPool[tdx.StClient]{c},
		Minute: true, StartAt: "20250106", EndAt: "20250106",
	})
	code := model.Code{Market: protocol.MarketSH, Code: "sh880741"}
	last := minuteRow(c.rows[1])
	if err := s.SaveMinute(code, 2025, "", []*model.KlineMinute{last}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateWithOptions(t.Context(), UpdateOptions{AllowEarly: true, Recheck: true}); err != nil {
		t.Fatal(err)
	}
	got, err := s.QueryMinute(code, "", "")
	if err != nil || !reflect.DeepEqual(got, []*model.KlineMinute{minuteRow(c.rows[0]), last}) {
		t.Fatalf("回补后应同时保留 14:59 和 15:00，得到 %v，错误 %v", got, err)
	}
}

func TestMinuteRangeSnapshot(t *testing.T) {
	s := minuteTestService(t, Config{Codes: []string{"us.AAPL"}, StartAt: "20250106", EndAt: "20250106"})
	code := model.Code{Market: protocol.MarketUS, Code: "AAPL"}
	now := time.Date(2025, 1, 9, 12, 0, 0, 0, protocol.Location())
	latest := []*model.KlineMinute{{Time: "2025-01-09 00:00", Close: 1}}
	if err := s.SaveMinute(code, 2025, "", latest); err != nil {
		t.Fatal(err)
	}
	err := pullMinutes(s, code, now, func(from string) ([]*model.KlineMinute, error) {
		if from != "2025-01-06 00:00" {
			t.Fatal(from)
		}
		if err := s.SaveMinute(code, 2025, from, append([]*model.KlineMinute{{Time: from, Close: 2}}, latest...)); err != nil {
			t.Fatal(err)
		}
		return []*model.KlineMinute{{Time: from, Close: 3}}, nil
	}, nil)
	if !errors.Is(err, storage.ErrMinuteRangeChanged) {
		t.Fatal(err)
	}
	got, err := s.QueryMinute(code, "", "")
	if err != nil || len(got) != 2 || got[0].Close != 2 || got[1].Close != 1 {
		t.Fatal(err, got)
	}
}

func TestMinuteRangeMiddleware(t *testing.T) {
	for _, name := range []string{"split", "fallback"} {
		t.Run(name, func(t *testing.T) {
			steps := []protocol.MarketMiddleware{protocol.SplitAuction}
			want := 2
			if name == "fallback" {
				steps = append(steps, protocol.TradeFallback)
				want = 241
			}
			enableTestMinutes(t, steps...)
			a := 6700.0
			c := &rangeClient{minuteMiddlewareClient: &minuteMiddlewareClient{requests: map[string]int{}}, rows: []tdx.Kline{
				{Time: "2025-01-06 09:31", Open: 10, High: 12, Low: 10, Close: 11, Volume: 600, Amount: &a},
				{Time: "2025-01-07 09:31", Volume: 600},
			}}
			s := minuteTestService(t, Config{Codes: []string{"sz.000001"}, Pool: fixedPool[tdx.StClient]{c}, Minute: true, StartAt: "20250106", EndAt: "20250106"})
			code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
			u := stdUnit{name: code.Market}
			result, err := u.FetchMinuteResult(s, code)
			if err != nil || result.Saved != want || len(c.requests) != 1 || c.requests["20250106"] != 1 || len(c.calls) != 1 {
				t.Fatal(result, err, c.requests, c.calls)
			}
			got, err := s.QueryMinute(code, "", "")
			if err != nil || len(got) != want || got[0].Time != "2025-01-06 09:30" || got[0].Volume != 100 || got[1].Volume != 500 {
				t.Fatal(err, got)
			}
			mark, err := s.QueryMinuteCoverage(code, 2025)
			if err != nil || (name == "fallback" && (mark == nil || mark.Through != "2025-01-07 00:00" || !mark.TradeFallback)) || (name == "split" && mark != nil) {
				t.Fatal(err, mark)
			}
		})
	}
}

func TestMinuteAuctionLayoutChange(t *testing.T) {
	for _, mode := range []string{"backfill", "fallback", "incremental", "historical"} {
		t.Run(mode, func(t *testing.T) {
			reset := markettest.SnapshotMinutes()
			t.Cleanup(reset)
			if err := protocol.MarketSZ.Use(protocol.SplitAuction); err != nil {
				t.Fatal(err)
			}
			amount := 6700.0
			client := &rangeClient{minuteMiddlewareClient: &minuteMiddlewareClient{requests: map[string]int{}}, rows: []tdx.Kline{
				{Time: "2025-01-06 09:31", Open: 10, High: 12, Low: 10, Close: 11, Volume: 600, Amount: &amount},
			}}
			code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
			cfg := Config{Store: minuteTestStore(t), Codes: []string{code.Key()}, Pool: fixedPool[tdx.StClient]{client}, Minute: true, StartAt: "20250106", EndAt: "20250106"}
			open := func() *Service {
				s, err := New(&cfg)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { s.Close() })
				return s
			}
			s := open()
			if err := s.Update(true); err != nil {
				t.Fatal(err)
			}
			before, err := s.QueryMinute(code, "", "")
			if err != nil || len(before) != 2 || before[0].Volume != 100 || before[1].Volume != 500 ||
				before[0].Amount == nil || before[1].Amount == nil || *before[0].Amount+*before[1].Amount != amount {
				t.Fatal(before, err)
			}
			reset()
			switch mode {
			case "fallback":
				if err := protocol.MarketSZ.Use(protocol.TradeFallback); err != nil {
					t.Fatal(err)
				}
			case "incremental", "historical":
				cfg.EndAt = ""
			}
			s = open()
			if mode == "incremental" || mode == "historical" {
				now := s.Start().Add(10 * time.Hour)
				if mode == "historical" {
					now = now.AddDate(1, 0, 0)
				}
				err = pullMinutes(s, code, now, func(from string) ([]*model.KlineMinute, error) {
					return []*model.KlineMinute{minuteRow(client.rows[0])}, nil
				}, nil)
			} else {
				err = s.UpdateWithOptions(t.Context(), UpdateOptions{AllowEarly: true, Recheck: true})
			}
			if err == nil || !strings.Contains(err.Error(), "集合竞价") {
				t.Fatalf("应报告拆分口径冲突，得到 %v", err)
			}
			if after, err := s.QueryMinute(code, "", ""); err != nil || !reflect.DeepEqual(after, before) {
				t.Fatalf("竞价和首分钟应保留原值，得到 %+v, %v", after, err)
			}
			if mark, err := s.QueryMinuteCoverage(code, 2025); err != nil || mark != nil {
				t.Fatal("冲突时不应扩大覆盖范围", mark, err)
			}
		})
	}
}

func TestMinuteLunchBackfill(t *testing.T) {
	const date = "2025-01-06 "
	at := func(clock string, volume int64) *model.KlineMinute {
		amount := float64(volume) * 10
		return &model.KlineMinute{Time: date + clock, Open: 10, High: 11, Low: 9, Close: 10, Volume: volume, Amount: &amount}
	}
	early, prev, raw, fixed, next := at("11:28", 100), at("11:29", 200), at("13:00", 300), at("11:30", 300), at("13:01", 400)
	original := []*model.KlineMinute{early, prev, raw}
	corrected := []*model.KlineMinute{prev, fixed, next}
	want := []*model.KlineMinute{early, prev, fixed, next}
	independent := []*model.KlineMinute{prev, fixed, raw, next}
	changed := *fixed
	changed.Close++
	trade := at("09:31", 100)
	trade.Source = model.MinuteSourceTrade
	tomorrow := &model.KlineMinute{Time: "2025-01-07 09:31", Volume: 500}
	for _, tc := range []struct {
		name            string
		old, rows, want []*model.KlineMinute
		conflict        bool
	}{
		{"correct", original, corrected, want, false},
		{"keep entire synthetic date", []*model.KlineMinute{trade, prev, raw},
			[]*model.KlineMinute{prev, fixed, next, tomorrow}, []*model.KlineMinute{trade, prev, raw, tomorrow}, false},
		{"same key missing right neighbor", original, original[1:], original, false},
		{"shorter response after correction", want, original[1:], want, false},
		{"two actual bars", original[1:], independent, independent, false},
		{"previously independent", independent, corrected, independent, false},
		{"different values", original, []*model.KlineMinute{prev, &changed, next}, original, true},
		{"missing context", original, corrected[1:], original, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := minuteTestService(t, Config{Codes: []string{"sz.000001"}, StartAt: "20250106", EndAt: "20250107"})
			code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
			if err := s.SaveMinute(code, 2025, "", tc.old); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				err := pullMinutes(s, code, s.Start().AddDate(1, 0, 0), func(string) ([]*model.KlineMinute, error) {
					return append([]*model.KlineMinute(nil), tc.rows...), nil
				}, nil)
				if (err != nil) != tc.conflict {
					t.Fatalf("conflict=%v, err=%v", tc.conflict, err)
				}
				got, err := s.QueryMinute(code, "", "")
				if err != nil || !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("got %d rows, want %d rows, err=%v", len(got), len(tc.want), err)
				}
			}
		})
	}
}
