package pull

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/storage"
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
	s := minuteTestService(t, Config{Codes: []string{"us.AAPL"}, ExPool: fixedPool{c}, StartAt: "20241231", EndAt: "20250101"})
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
			s := minuteTestService(t, Config{Codes: []string{"sz.000001"}, Pool: fixedPool{c}, Minute: true, StartAt: "20250106", EndAt: "20250106"})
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
