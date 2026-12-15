package pull

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/internal/markettest"
	"github.com/injoyai/tdx/v2/protocol"
)

type minuteMiddlewareClient struct {
	tdx.Client
	requests    map[string]int
	minuteCalls int
	fail        error
}

func (c *minuteMiddlewareClient) GetKlineUntil(category uint8, code string, stop func(tdx.Kline) bool) (*tdx.KlineResp, error) {
	var rows []tdx.Kline
	switch category {
	case protocol.TypeKlineMinute:
		c.minuteCalls++
		amount := 6700.0
		rows = []tdx.Kline{{Time: "2025-01-06 09:31", Open: 10, High: 12, Low: 10, Close: 11, Volume: 600, Amount: &amount}}
	case protocol.TypeKlineDay:
		rows = []tdx.Kline{{Time: "2025-01-06", Volume: 1000}, {Time: "2025-01-07", Volume: 1000}, {Time: "2025-01-08", Volume: 0}}
	default:
		return nil, fmt.Errorf("unexpected category %d", category)
	}
	return &tdx.KlineResp{List: rows, Count: len(rows)}, nil
}

func (c *minuteMiddlewareClient) GetHistoryTradeDay(date, code string) (*tdx.TradeResp, error) {
	c.requests[date]++
	if c.requests[date] != 1 {
		return nil, fmt.Errorf("重复查询分笔 %s", date)
	}
	if c.fail != nil {
		return nil, c.fail
	}
	day, err := time.ParseInLocation("20060102", date, protocol.Location())
	if err != nil {
		return nil, err
	}
	return testDayTrades(func(time.Time) (protocol.Trades, error) {
		ts := fallbackTrades()
		ts[0], ts[1] = ts[1], ts[0]
		return ts, nil
	})(day)
}

func TestMinuteMiddlewareSharedTrades(t *testing.T) {
	enableTestMinutes(t, protocol.SplitAuction, protocol.TradeFallback)
	c := &minuteMiddlewareClient{requests: map[string]int{}}
	s := minuteTestService(t, Config{StartAt: "20250106", Codes: []string{"sz.000001"}, Pool: fixedPool[tdx.StClient]{c}})
	u := stdUnit{name: protocol.MarketSZ}
	code := model.Code{Market: u.name, Code: "sz000001"}
	wantErr := errors.New("history unavailable")
	c.fail = wantErr
	if _, err := u.FetchMinuteResult(s, code); !errors.Is(err, wantErr) {
		t.Fatal(err)
	}
	if len(c.requests) != 1 || c.requests["20250106"] != 1 {
		t.Fatal(c.requests)
	}
	if rows, err := s.QueryMinute(code, "", ""); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	if mark, err := s.QueryMinuteCoverage(code, 2025); err != nil || mark != nil {
		t.Fatal(mark, err)
	}
	c.fail = nil
	clear(c.requests)
	result, err := u.FetchMinuteResult(s, code)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.requests) != 2 || c.requests["20250106"] != 1 || c.requests["20250107"] != 1 {
		t.Fatal(c.requests)
	}
	rows, err := s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 482 || result.Fetched != 2 || result.Saved != 482 {
		t.Fatal(len(rows), result, err)
	}
	if rows[0].Time != "2025-01-06 09:30" || rows[0].Volume != 100 || rows[0].Source != "" ||
		rows[1].Time != "2025-01-06 09:31" || rows[1].Volume != 500 || rows[1].Source != "" ||
		rows[1].Open != 12 || rows[1].Amount == nil || *rows[1].Amount != 5700 {
		t.Fatal(rows[0], rows[1])
	}
	if rows[121].Source != model.MinuteSourceTrade || rows[121].Volume != 400 || rows[241].Source != model.MinuteSourceTrade || rows[241].Volume != 100 {
		t.Fatal(rows[121], rows[241])
	}
	if mark, err := s.QueryMinuteCoverage(code, 2025); err != nil || !minuteDayCovered(mark, "2025-01-07") {
		t.Fatal(mark, err)
	}
	t.Logf("requests=%v fetched=%d saved=%d", c.requests, result.Fetched, result.Saved)
}

func TestMinuteRegistrationChangeDuringFetch(t *testing.T) {
	enableTestMinutes(t, protocol.SplitAuction)
	const id = protocol.MarketBJ
	s := minuteTestService(t, Config{StartAt: "20250106", Codes: []string{"bj.920001"}})
	code := model.Code{Market: id, Code: "bj920001"}
	now := time.Date(2025, 1, 6, 10, 0, 0, 0, protocol.Location())
	_, err := pullMinutesResult(s, code, now, func(string) ([]*model.KlineMinute, error) {
		if err := id.Use(protocol.TradeFallback); err != nil {
			t.Fatal(err)
		}
		return []*model.KlineMinute{{Time: "2025-01-06 09:31", Volume: 100}}, nil
	}, nil)
	if err == nil {
		t.Fatal("配置切换时仍然提交了旧批次")
	}
	if rows, err := s.QueryMinute(code, "", ""); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
}

type changingMinuteClient struct {
	*minuteMiddlewareClient
	continuous bool
}

func (c *changingMinuteClient) GetKlineMinuteUntil(code string, stop func(tdx.Kline) bool) (*tdx.KlineResp, error) {
	var err error
	if c.continuous {
		err = protocol.MarketSZ.Use(protocol.MinuteFunc(func(*protocol.MinuteContext) error { return nil }))
	} else {
		err = protocol.MarketSZ.Use(protocol.SplitAuction, protocol.TradeFallback)
	}
	if err != nil {
		return nil, err
	}
	return c.minuteMiddlewareClient.GetKlineMinuteUntil(code, stop)
}

func TestMinuteRegistrationChangeRetry(t *testing.T) {
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	for _, continuous := range []bool{false, true} {
		t.Run(fmt.Sprintf("continuous=%t", continuous), func(t *testing.T) {
			t.Cleanup(markettest.SnapshotMinutes())
			c := &changingMinuteClient{&minuteMiddlewareClient{requests: map[string]int{}}, continuous}
			cfg := Config{
				StartAt: "20250106", Minute: true, Codes: []string{code.Key()},
				Pool: fixedPool[tdx.StClient]{c}, Retry: 3, RetryDelay: time.Millisecond,
			}
			var event Event
			if !continuous {
				cfg.OnEvent = func(e Event) {
					if e.Stage == StageMinute {
						event = e
					}
				}
			}
			s := minuteTestService(t, cfg)
			err := s.Update(true)
			rows, readErr := s.QueryMinute(code, "", "")
			if readErr != nil {
				t.Fatal(readErr)
			}
			if continuous {
				if err == nil || c.minuteCalls != cfg.Retry || len(rows) != 0 {
					t.Fatal("重试耗尽仍写入或尝试次数不符", err, c.minuteCalls, len(rows))
				}
				return
			}
			// 第二次必须按新规则重新选择补线路径，不能重用第一次未拆分的结果。
			if err != nil || c.minuteCalls != 2 || event.Attempts != 2 || len(rows) != 482 || rows[0].Time != "2025-01-06 09:30" {
				t.Fatal(err, c.minuteCalls, event, len(rows))
			}
		})
	}
}

func TestMinuteRegistrationFallbackSnapshot(t *testing.T) {
	enableTestMinutes(t, protocol.SplitAuction, protocol.TradeFallback)
	const id = protocol.MarketID("sz/stock")
	c := &minuteMiddlewareClient{requests: map[string]int{}}
	s := minuteTestService(t, Config{StartAt: "20250106", Codes: []string{"sz.000001"}, Pool: fixedPool[tdx.StClient]{c}})
	var dates []string
	if err := id.Use(protocol.MinuteFunc(func(day *protocol.MinuteContext) error {
		if len(day.Bars) != 241 {
			return fmt.Errorf("中间件未收到完整合并结果 %s", day.Date)
		}
		dates = append(dates, day.Date)
		if len(dates) == 1 {
			return id.Use(protocol.MinuteFunc(func(*protocol.MinuteContext) error {
				return errors.New("本次查询不应执行中途追加的步骤")
			}))
		}
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	u := stdUnit{name: protocol.MarketSZ}
	code := model.Code{Market: u.name, Code: "sz000001"}
	result, err := u.FetchMinuteResult(s, code)
	if err != nil || result.Saved != 482 || len(dates) != 2 || dates[0] != "2025-01-06" || dates[1] != "2025-01-07" {
		t.Fatal(result, dates, err)
	}
	i, err := code.Instrument()
	if err != nil {
		t.Fatal(err)
	}
	if rules, ok := i.Rules(); !ok || len(rules.MinuteMiddlewares) != 4 {
		t.Fatal("后续规则未更新")
	}
}

func enableTestMinutes(t *testing.T, steps ...protocol.MarketMiddleware) {
	t.Helper()
	t.Cleanup(markettest.SnapshotMinutes())
	for _, id := range []protocol.MarketID{protocol.MarketSH, protocol.MarketSZ, protocol.MarketBJ} {
		if err := id.Use(steps...); err != nil {
			t.Fatal(err)
		}
	}
}

func (c *minuteMiddlewareClient) GetKlineMinuteUntil(code string, stop func(tdx.Kline) bool) (*tdx.KlineResp, error) {
	return c.GetKlineUntil(protocol.TypeKlineMinute, code, stop)
}

func TestUpdateScopesMinuteMiddlewares(t *testing.T) {
	const id = protocol.MarketID("sz/stock")
	t.Cleanup(markettest.SnapshotMinutes())
	c := &minuteMiddlewareClient{requests: map[string]int{}}
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	s := minuteTestService(t, Config{StartAt: "20250106", Minute: true, Codes: []string{code.Key()}, Pool: fixedPool[tdx.StClient]{c}, Retry: 1})
	now := time.Date(2026, 1, 15, 17, 0, 0, 0, protocol.Location())
	update := func(calls int) {
		t.Helper()
		if err := s.update(now, false); err != nil {
			t.Fatal(err)
		}
		if c.minuteCalls != calls {
			t.Fatalf("分钟请求次数 %d，期望 %d", c.minuteCalls, calls)
		}
	}
	update(1)
	update(1)
	rows, err := s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 1 || rows[0].Time != "2025-01-06 09:31" || rows[0].Volume != 600 || len(c.requests) != 0 {
		t.Fatal(rows, c.requests, err)
	}

	// 同一服务、同一更新窗口，注册补线后必须重新检查之前的原生覆盖。
	if err := id.Use(protocol.SplitAuction, protocol.TradeFallback); err != nil {
		t.Fatal(err)
	}
	update(2)
	update(2)
	rows, err = s.QueryMinute(code, "", "")
	if err != nil || len(rows) != 482 || rows[0].Time != "2025-01-06 09:30" || c.requests["20250106"] != 1 || c.requests["20250107"] != 1 {
		t.Fatal(len(rows), c.requests, err)
	}
	if mark, err := s.QueryMinuteCoverage(code, 2025); err != nil || mark == nil || !mark.TradeFallback {
		t.Fatal(mark, err)
	}
}
