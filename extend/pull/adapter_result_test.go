package pull

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/storage"
	"github.com/injoyai/tdx/v2/protocol"
)

type failingYearStore struct {
	storage.BarStore
	year int
	err  error
}

func (s *failingYearStore) SaveMinute(c model.Code, year int, from string, rows []*model.KlineMinute, coverage *model.MinuteCoverage) error {
	if year == s.year {
		return s.err
	}
	return s.BarStore.SaveMinute(c, year, from, rows, coverage)
}

func TestFetchResultFilteringAndPartialSave(t *testing.T) {
	c := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	failure := errors.New("write failed")
	store := &failingYearStore{BarStore: testStore(t.Name()), year: 2025, err: failure}
	s, err := New(&Config{Store: store, Codes: []string{"sz.000001"}, StartAt: "20240102"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	day, err := pullDaysResult(s, c, dayResponse(t, "2024-01-02", tdx.Kline{Time: "2024-01-01"}, tdx.Kline{Time: "2024-01-03"}, tdx.Kline{Time: "2024-01-02"}))
	if err != nil || !day.Known || day.Fetched != 3 || day.Saved != 2 || day.LatestTime != "2024-01-03" {
		t.Fatal(day, err)
	}
	data := []*model.KlineMinute{{Time: "2024-01-05 09:31"}, {Time: "2025-01-06 09:31"}}
	now := time.Date(2026, 9, 4, 16, 0, 0, 0, protocol.Location())
	result, err := pullMinutesResult(s, c, now, func(string) ([]*model.KlineMinute, error) { return data, nil }, nil)
	if !errors.Is(err, failure) || !result.Known || result.Fetched != 2 || result.Saved != 1 || result.LatestTime != data[1].Time {
		t.Fatal(result, err)
	}
	rows, err := s.QueryMinute(c, "", "")
	if err != nil || len(rows) != 1 || rows[0].Time != data[0].Time {
		t.Fatal(rows, err)
	}
}

func TestMinuteResultEmptyAndFuture(t *testing.T) {
	s, err := New(&Config{Store: testStore(t.Name()), Codes: []string{"sz.000001"}, StartAt: "20260101"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	c := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	calls := 0
	fetch := func(string) ([]*model.KlineMinute, error) { calls++; return nil, nil }
	result, err := pullMinutesResult(s, c, time.Date(2026, 9, 4, 16, 0, 0, 0, protocol.Location()), fetch, nil)
	if err != nil || calls != 1 || result != (FetchResult{Known: true}) {
		t.Fatal(result, err)
	}
	result, err = pullMinutesResult(s, c, time.Date(2025, 9, 4, 16, 0, 0, 0, protocol.Location()), fetch, nil)
	if err != nil || calls != 1 || result.SkipReason != SkipFuture {
		t.Fatal(result, err)
	}
}

func TestBuiltinResultsAndRecheckKeepHistoricalCoverage(t *testing.T) {
	for _, input := range []string{"sz.000001", "sh.880001", "hk.00700", "hk.HSI", "us.AAPL", "cff.IF2609"} {
		t.Run(input, func(t *testing.T) {
			year := time.Now().In(protocol.Location()).Year()
			dayTime := fmt.Sprintf("%04d-01-05", year)
			client := &unifiedClient{day: dayTime}
			pool, err := tdx.NewPool(func() (tdx.Client, error) { return client, nil }, 1)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { pool.Close() })
			var events []Event
			s, err := New(&Config{Store: testStore(t.Name()), Codes: []string{input}, StartAt: fmt.Sprintf("%04d0101", year-2), Pool: pool, ExPool: pool,
				OnEvent: func(e Event) { events = append(events, e) }})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.Close() })
			code, err := s.ParseCode(input)
			if err != nil {
				t.Fatal(err)
			}
			u, _ := Get(code.Market.String())
			unit, ok := u.(ResultUnit)
			if !ok {
				t.Fatal("built-in Unit has no results", u.Name())
			}
			day, err := unit.FetchDayResult(s, code)
			if err != nil || day != (FetchResult{Known: true, Fetched: 1, Saved: 1, LatestTime: dayTime}) {
				t.Fatal(day, err)
			}
			for range 2 {
				events = nil
				if err := s.UpdateWithOptions(context.Background(), UpdateOptions{AllowEarly: true, Recheck: true}); err != nil {
					t.Fatal(err)
				}
				if len(events) != 3 || events[1].Stage != StageMinute || events[1].Result.Fetched != 1 || events[1].Result.Saved != 1 || events[1].Result.LatestTime != dayTime+" 09:31" || events[2].Status != StatusSuccess {
					t.Fatal(events)
				}
			}
			// Rechecking the current window does not rewrite historical state.
			for _, year := range []int{year - 2, year - 1} {
				scan, err := s.MinuteYearRecentlyEmpty(code, year, time.Date(year, 1, 1, 0, 0, 0, 0, protocol.Location()).Format(protocol.TimeLayout), time.Now())
				if err != nil || !scan {
					t.Fatal("historical empty scan lost", year, scan, err)
				}
			}
		})
	}
}

func TestMinuteAuctionResume(t *testing.T) {
	enableTestMinutes(t, protocol.SplitAuction)
	const auction, first = "2026-01-05 09:30", "2026-01-05 09:31"
	pair := func(volume int64) []*model.KlineMinute {
		amount := float64(volume) * 10
		rest := 3000 - amount
		return []*model.KlineMinute{
			{Time: auction, Volume: volume, Amount: &amount},
			{Time: first, Volume: 300 - volume, Amount: &rest},
		}
	}
	for _, tc := range []struct {
		input     string
		old, next int64
		from      string
		saved     int
	}{
		{"sz.000001", 0, 100, first, 2},
		{"sz.000001", 100, 0, first, 2},
		{"sz.000001", 100, 100, first, 2},
		{"sh.510300", 0, 100, first, 2},
		{"bj.920001", 100, 0, first, 2},
		{"sh.000001", 100, 100, first, 1},
		{"hk/stock.00700", 100, 100, first, 1},
		{"us.AAPL", 100, 100, "2026-01-05 00:00", 2},
	} {
		t.Run(fmt.Sprintf("%s/%d-to-%d", tc.input, tc.old, tc.next), func(t *testing.T) {
			c, err := ParseCode(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			s := minuteTestService(t, Config{Codes: []string{tc.input}, StartAt: "20260101"})
			if err := s.SaveMinute(c, 2026, auction, pair(tc.old)); err != nil {
				t.Fatal(err)
			}
			now := time.Date(2026, 1, 5, 9, 32, 0, 0, protocol.Location())
			result, err := pullMinutesResult(s, c, now, func(from string) ([]*model.KlineMinute, error) {
				if from != tc.from {
					t.Fatalf("raw minute boundary = %q, want %q", from, tc.from)
				}
				return pair(tc.next), nil
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			rows, err := s.QueryMinute(c, "", "")
			if err != nil || len(rows) != 2 || rows[0].Time != auction || rows[1].Time != first || rows[0].Amount == nil || rows[1].Amount == nil {
				t.Fatal(rows, err)
			}
			total := rows[0].Volume + rows[1].Volume
			amount := *rows[0].Amount + *rows[1].Amount
			t.Logf("saved=%d 09:30=%d 09:31=%d volume=%d amount=%g", result.Saved, rows[0].Volume, rows[1].Volume, total, amount)
			if result.Saved != tc.saved || rows[0].Volume != tc.next || total != 300 || amount != 3000 {
				t.Fatal("unexpected incremental minute batch")
			}
		})
	}
}

func TestMinuteAuctionRollback(t *testing.T) {
	enableTestMinutes(t, protocol.SplitAuction)
	c := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	s := minuteTestService(t, Config{Codes: []string{c.Key()}, StartAt: "20260101"})
	const auction, first = "2026-01-05 09:30", "2026-01-05 09:31"
	old := []*model.KlineMinute{{Time: auction, Volume: 100}, {Time: first, Volume: 200}}
	if err := s.SaveMinute(c, 2026, auction, old); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 5, 9, 32, 0, 0, protocol.Location())
	result, err := pullMinutesResult(s, c, now, func(string) ([]*model.KlineMinute, error) {
		// 重复主键让 SQLite 在删尾后的写入阶段失败。
		return []*model.KlineMinute{{Time: auction}, {Time: first, Volume: 300}, {Time: first}}, nil
	}, nil)
	if err == nil || result.Saved != 0 {
		t.Fatal("expected failed batch", result, err)
	}
	rows, err := s.QueryMinute(c, "", "")
	if err != nil || len(rows) != 2 || rows[0].Time != auction || rows[0].Volume != 100 || rows[1].Time != first || rows[1].Volume != 200 {
		t.Fatal("old auction pair not preserved", rows, err)
	}
}

func TestMinuteAuctionOverlapOnlyChecksPairedTimes(t *testing.T) {
	const day = "2026-01-05 "
	zero := 0.0
	open := &model.KlineMinute{Time: day + "09:30", Volume: 100}
	first := &model.KlineMinute{Time: day + "09:31", Volume: 200}
	for _, tc := range []struct {
		name            string
		local, incoming []*model.KlineMinute
	}{
		{"zero placeholder", []*model.KlineMinute{{Time: open.Time, Amount: &zero}}, []*model.KlineMinute{first}},
		{"complete pair", []*model.KlineMinute{open, first}, []*model.KlineMinute{open, first}},
		{"later page", []*model.KlineMinute{open, first}, []*model.KlineMinute{{Time: day + "09:32"}}},
		{"different day", []*model.KlineMinute{open, first}, []*model.KlineMinute{{Time: "2026-01-06 09:31"}}},
	} {
		if err := checkAuctionOverlap(tc.local, tc.incoming, nil); err != nil {
			t.Error(tc.name, err)
		}
	}
}
