package acceptance_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/pull"
	"github.com/injoyai/tdx/v2/extend/storage/sqlite"
	"github.com/injoyai/tdx/v2/protocol"
)

type minuteMarket struct{ snapshotMarket }

var rejectedMinute = errors.New("拒绝本次分钟修订")

func (minuteMarket) Rules(protocol.Instrument) (protocol.InstrumentRules, error) {
	rules := protocol.StandardRules(protocol.SecurityStock)
	rules.MinuteMiddlewares = []protocol.MinuteMiddleware{
		protocol.MinuteFunc(func(c *protocol.MinuteContext) error {
			if len(c.Bars) == 1 && c.Bars[0].Time == c.Date+" 09:31" {
				trades, err := c.Trades()
				if err != nil {
					return err
				}
				if len(trades) != 1 {
					return fmt.Errorf("分笔数 %d", len(trades))
				}
			}
			for j := range c.Bars {
				c.Bars[j].High++
			}
			return nil
		}),
		protocol.MinuteFunc(func(c *protocol.MinuteContext) error {
			for j := range c.Bars {
				c.Bars[j].High *= 2
			}
			return nil
		}),
		protocol.TradeFallback,
		protocol.MinuteFunc(func(c *protocol.MinuteContext) error {
			if len(c.Bars) == 241 {
				if c.Bars[240].Source != model.MinuteSourceTrade {
					return errors.New("合成记录缺失")
				}
				if c.Bars[0].Volume > 100 {
					return rejectedMinute
				}
				c.Bars[240].High = 23
			}
			return nil
		}),
	}
	return rules, nil
}

type minuteSource struct {
	tdx.StClient
	calls int
	lots  int
}

func (s *minuteSource) GetKlineUntil(category uint8, _ string, _ func(tdx.Kline) bool) (*tdx.KlineResp, error) {
	k := tdx.Kline{Time: "2025-01-06", Volume: int64(s.lots) * 100}
	if category == protocol.TypeKlineMinute {
		k.Time += " 09:31"
		k.Volume = 0
		k.High = 10
	}
	return &tdx.KlineResp{List: []tdx.Kline{k}, Count: 1}, nil
}

func (s *minuteSource) GetHistoryTradeDay(date, code string) (*tdx.TradeResp, error) {
	s.calls++
	i, err := protocol.ParseInstrument(code)
	if err != nil {
		return nil, err
	}
	tr := &protocol.Trade{Time: "09:25", Price: 10, Volume: s.lots}
	return &tdx.TradeResp{Instrument: i, Date: date, Count: 1, List: []tdx.Trade{{Date: date, Time: "09:25:00", Price: &tr.Price, Volume: int64(s.lots) * 100, Standard: tr}}}, nil
}

// 外部市场只注册规则，客户端和 pull 共用同一组函数。
func TestExternalMinuteMiddleware(t *testing.T) {
	const id protocol.MarketID = "mfunc"
	const query = "mfunc.123456"
	if _, ok := id.Exchange(); !ok {
		m := minuteMarket{snapshotMarket{protocol.MarketInfo{
			Prefix: id.String(), TimeZone: "Asia/Shanghai", CloseTime: "15:00",
			Routes: []protocol.RouteInfo{{ID: id, Exchange: 236, Protocol: protocol.ProtocolStandard, Session: protocol.DomesticSession}},
		}}}
		if err := protocol.Register(m); err != nil {
			t.Fatal(err)
		}
	}
	c, _ := startZZQClient(t)
	raw, err := c.GetKlineUntil(protocol.TypeKlineMinute, query, func(tdx.Kline) bool { return false })
	if err != nil || raw.Count != 1 || raw.List[0].High != 10 {
		t.Fatal(raw, err)
	}
	var stopHigh float64
	got, err := c.GetKlineMinuteUntil(query, func(k tdx.Kline) bool { stopHigh = k.High; return true })
	if err != nil || got.Count != 1 || got.List[0].High != 22 || stopHigh != 10 || got.List[0].Standard.High != 10 {
		t.Fatal(got, stopHigh, err)
	}
	store, err := sqlite.NewPull(t.TempDir(), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	src := &minuteSource{lots: 1}
	s, err := pull.New(&pull.Config{Pool: singlePool[tdx.StClient]{src}, Store: store, Codes: []string{query}, StartAt: "20250106", Minute: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	u, ok := pull.Get(id.String())
	if !ok {
		t.Fatal("缺少市场")
	}
	code := model.Code{Market: id, Code: "mfunc123456"}
	for attempt, lots := range []int{2, 1} {
		src.lots = lots
		err = u.FetchMinute(s, code)
		if (lots == 1 && err != nil) || (lots == 2 && !errors.Is(err, rejectedMinute)) {
			t.Fatal(lots, err)
		}
		rows, err := s.QueryMinute(code, "", "")
		if err != nil || src.calls != attempt+1 {
			t.Fatal(src.calls, err)
		}
		if lots == 2 {
			if len(rows) != 0 {
				t.Fatalf("失败时写入 %d 根", len(rows))
			}
			if coverage, err := s.QueryMinuteCoverage(code, 2025); err != nil || coverage != nil {
				t.Fatal(coverage, err)
			}
			continue
		}
		if len(rows) != 241 || rows[0].Volume != 100 || rows[1].High != 22 || rows[240].High != 23 {
			t.Fatal(len(rows), src.calls)
		}
	}
}
