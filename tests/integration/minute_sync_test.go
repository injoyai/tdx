package integration_test

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/pull"
	"github.com/injoyai/tdx/v2/extend/storage/sqlite"
	"github.com/injoyai/tdx/v2/protocol"
)

type minuteSyncClient struct {
	tdx.ExClient
	rows   []tdx.Kline
	ranges [][3]string
}

func (*minuteSyncClient) Close() error { return nil }

func (c *minuteSyncClient) GetKlineMinuteUntil(code string, stop func(tdx.Kline) bool) (*tdx.KlineResp, error) {
	if code != "us.AAPL" {
		return nil, fmt.Errorf("unexpected code %s", code)
	}
	// 从最新一根向前扫描，停止记录也随结果返回。
	rows := c.rows
	for i := len(rows) - 1; i >= 0; i-- {
		if stop(rows[i]) {
			rows = rows[i:]
			break
		}
	}
	return &tdx.KlineResp{List: rows, Count: len(rows)}, nil
}

func (c *minuteSyncClient) GetKlineRange(code, from, to string) (*tdx.KlineResp, error) {
	c.ranges = append(c.ranges, [3]string{code, from, to})
	return &tdx.KlineResp{List: c.rows, Count: len(c.rows)}, nil
}

func TestMinuteFullAndIncrementalBackfillAgree(t *testing.T) {
	client := &minuteSyncClient{}
	pool, err := tdx.NewPool(func() (tdx.ExClient, error) { return client, nil }, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	code := model.Code{Market: protocol.MarketUS, Code: "AAPL"}
	year := time.Now().In(protocol.Location()).Year()
	history := fmt.Sprintf("%04d-12-30", year-2)
	current := fmt.Sprintf("%04d-01-05", year)
	start := fmt.Sprintf("%04d1230", year-2)
	zero, amount := 0.0, 318.75
	full := []tdx.Kline{
		{Time: history + " 22:31", Open: 9, High: 10, Low: 9, Close: 10, Volume: 1},
		{Time: history + " 22:32", Open: 10, High: 10, Low: 10, Close: 10, Amount: &zero},
		{Time: current + " 00:00", Open: 11, High: 12, Low: 10, Close: 11, Volume: 7},
		{Time: current + " 05:00", Open: 12, High: 13, Low: 11, Close: 12, Volume: 9},
		{Time: current + " 22:31", Open: 13, High: 14, Low: 12, Close: 13, Volume: 11},
		{Time: current + " 23:59", Open: 14, High: 16, Low: 13, Close: 15.25, Volume: 21, Amount: &amount},
	}
	open := func(dir string) *sqlite.PullStore {
		t.Helper()
		db, err := sqlite.NewPull(dir, 2)
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	update := func(dir, end string, rows []tdx.Kline) {
		t.Helper()
		db := open(dir)
		defer db.Close()
		client.rows = rows
		s, err := pull.New(&pull.Config{
			Store: db, ExPool: pool, Codes: []string{"us.AAPL"}, Minute: true,
			StartAt: start, EndAt: end, Retry: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if err := s.UpdateWithOptions(t.Context(), pull.UpdateOptions{AllowEarly: true, Recheck: true}); err != nil {
			t.Fatal(err)
		}
	}
	// 每次重新打开 SQLite，逐字段核对实际写入和年度覆盖，避免两条路径同时漏数据。
	check := func(dir string, want []tdx.Kline) {
		t.Helper()
		db := open(dir)
		defer db.Close()
		rows, err := db.QueryMinute(code, "", "")
		if err != nil || len(rows) != len(want) {
			t.Fatalf("读取 %d 根，期望 %d 根，err=%v", len(rows), len(want), err)
		}
		for j, k := range want {
			expected := model.KlineMinute{Time: k.Time, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, Volume: k.Volume, Amount: k.Amount}
			if !reflect.DeepEqual(*rows[j], expected) {
				t.Fatalf("row %d got %+v, want %+v", j, rows[j], expected)
			}
		}
		mark, err := db.QueryMinuteCoverage(code, year-2)
		if err != nil || mark == nil || *mark != (model.MinuteCoverage{From: history + " 00:00"}) {
			t.Fatalf("历史覆盖 %+v, err=%v", mark, err)
		}
		if mark, err := db.QueryMinuteCoverage(code, year); err != nil || mark != nil {
			t.Fatalf("当年覆盖 %+v, err=%v", mark, err)
		}
	}
	once, staged := t.TempDir(), t.TempDir()
	update(once, "", full)
	check(once, full)

	// 首次同步只收到晚间记录。后续增量补到同一源日期的凌晨，并修正末根。
	partial := []tdx.Kline{full[0], full[4], full[5]}
	partial[2].Close, partial[2].Volume, partial[2].Amount = 14, 1, nil
	update(staged, "", partial)
	check(staged, partial)
	update(staged, "", []tdx.Kline{full[2], full[3], full[5]})
	check(staged, []tdx.Kline{full[0], full[2], full[3], full[4], full[5]})

	// 历史年已标记完成，显式回补仍须执行，重复回补不丢失响应之外的记录。
	for range 2 {
		update(staged, start, full[1:2])
		check(staged, full)
	}
	wantRange := [3]string{"us.AAPL", start, start}
	if !reflect.DeepEqual(client.ranges, [][3]string{wantRange, wantRange}) {
		t.Fatalf("回补请求 %v", client.ranges)
	}
}
