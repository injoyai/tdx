package pull

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/storage/sqlite"
	"github.com/injoyai/tdx/v2/protocol"
)

type customClient struct{ unifiedClient }

func (*customClient) GetInstruments() ([]protocol.ExInstrument, error) {
	return []protocol.ExInstrument{{Market: 252, Code: "Aa12"}, {Market: 251, Code: "Bb34"}}, nil
}

func (*customClient) GetBlockDataWithIndex(string) ([]*protocol.Block, error) {
	return nil, nil
}

type periodMarket struct{ protocol.Market }

func (periodMarket) Rules(i protocol.Instrument) (protocol.InstrumentRules, error) {
	rules := protocol.InstrumentRules{
		Security: protocol.SecurityIndex, KlinePeriods: 1 << protocol.TypeKline5Minute,
		IntradayFields: protocol.Fields{Price: true},
	}
	if i.Code == "RANGE" {
		rules.KlinePeriods = 0
		rules.RangePeriods = 1 << protocol.TypeKlineMinute
	}
	return rules, nil
}

func TestPullKlinePeriods(t *testing.T) {
	const id protocol.MarketID = "periodex"
	if _, known := id.Exchange(); !known {
		m, err := protocol.NewMarket(protocol.MarketDef{Key: id, Exchange: 241, CodePattern: "FIVE|RANGE"})
		if err != nil {
			t.Fatal(err)
		}
		if err := protocol.Register(periodMarket{m}); err != nil {
			t.Fatal(err)
		}
	}
	service := func(t *testing.T, c tdx.ExClient, symbol, end string, day bool) *Service {
		t.Helper()
		return minuteTestService(t, Config{
			ExPool: fixedPool[tdx.ExClient]{c}, Codes: []string{"periodex." + symbol},
			StartAt: "20250101", EndAt: end, Day: day, Minute: !day, Retry: 1,
			Schedules: map[protocol.MarketID]Schedule{id: {TimeZone: "UTC", CloseTime: "15:00"}},
		})
	}
	for _, tc := range []struct {
		name, symbol, end string
		day               bool
	}{
		{"day", "FIVE", "", true},
		{"minute", "FIVE", "", false},
		{"bounded", "FIVE", "20250105", false},
		{"range without end", "RANGE", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &unifiedClient{day: "2025-01-05"}
			s := service(t, c, tc.symbol, tc.end, tc.day)
			if err := s.Update(true); err == nil || !strings.Contains(err.Error(), "不支持") || c.code != "" {
				t.Errorf("unsupported period: request=%q err=%v", c.code, err)
			}
			code := model.Code{Market: id, Code: tc.symbol}
			if rows, err := s.QueryDay(code, "", ""); err != nil || len(rows) != 0 {
				t.Errorf("unexpected day rows: %d, %v", len(rows), err)
			}
			if rows, err := s.QueryMinute(code, "", ""); err != nil || len(rows) != 0 {
				t.Errorf("unexpected minute rows: %d, %v", len(rows), err)
			}
			if coverage, err := s.QueryMinuteCoverage(code, 2025); err != nil || coverage != nil {
				t.Errorf("unexpected coverage: %+v, %v", coverage, err)
			}
			if _, marked, err := s.store.LoadUpdate(s.updateKey("pull:periodex")); err != nil || marked {
				t.Errorf("update marked=%v, %v", marked, err)
			}
		})
	}
	t.Run("range with end", func(t *testing.T) {
		c := &rangeClient{rows: []tdx.Kline{{Time: "2025-01-05 09:35", Close: 10}}}
		s := service(t, c, "RANGE", "20250105", false)
		if err := s.Update(true); err != nil || len(c.calls) != 1 {
			t.Fatal(c.calls, err)
		}
		rows, err := s.QueryMinute(model.Code{Market: id, Code: "RANGE"}, "", "")
		if err != nil || len(rows) != 1 || rows[0].Time != c.rows[0].Time {
			t.Fatal(rows, err)
		}
	})
}

func TestRegisteredMarketPull(t *testing.T) {
	const id protocol.MarketID = "testex"
	if _, known := id.Exchange(); !known {
		m, err := protocol.NewMarket(protocol.MarketDef{
			Key: id, Exchange: 252, Security: protocol.SecurityStock, CodePattern: "[A-Z][a-z][0-9]{2}",
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := protocol.Register(m); err != nil {
			t.Fatal(err)
		}
	}
	client := &customClient{}
	for _, mode := range []string{"disabled", "discover", "explicit", "missing schedule", "bounded"} {
		t.Run(mode, func(t *testing.T) {
			store, err := sqlite.NewPull(t.TempDir(), 3)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			cfg := &Config{
				Store: store, Pool: fixedPool[tdx.StClient]{client}, ExPool: fixedPool[tdx.ExClient]{client}, StartAt: "20260101",
				ListCodes: func(context.Context) ([]model.Code, error) { return nil, nil },
			}
			if mode == "discover" || mode == "explicit" || mode == "bounded" {
				cfg.Schedules = map[protocol.MarketID]Schedule{id: {TimeZone: "UTC", CloseTime: "15:00"}}
			}
			if mode == "explicit" || mode == "missing schedule" || mode == "bounded" {
				cfg.Codes = []string{"testex/stock.Aa12"}
			}
			if mode == "bounded" {
				// MarketDef 不提供区间协议，只能走普通分页。
				cfg.EndAt = "20260105"
			}
			s, err := New(cfg)
			if mode == "missing schedule" {
				if err == nil {
					t.Fatal("missing schedule accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if mode == "explicit" {
				u, _ := Get(id.String())
				value, err := s.schedule(u)
				at, boundaryErr := value.boundary(time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC))
				if err != nil || boundaryErr != nil || !at.Equal(time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)) {
					t.Fatal("schedule override not applied", value, at, err, boundaryErr)
				}
			}
			client.code = ""
			if err := s.Update(true); err != nil {
				t.Fatal(err)
			}
			if mode == "disabled" {
				if client.code != "" {
					t.Fatal("unconfigured market ran")
				}
				return
			}
			if client.code != "testex.Aa12" {
				t.Fatal("wrong query code", client.code)
			}
			code := model.Code{Market: id, Code: "Aa12"}
			days, err := s.QueryDay(code, "", "")
			if err != nil || (mode == "bounded" && len(days) != 0) ||
				(mode != "bounded" && (len(days) != 1 || days[0].Volume != 12345)) {
				t.Fatal(days, err)
			}
			minutes, err := s.QueryMinute(code, "", "")
			if err != nil || len(minutes) != 1 || minutes[0].Time != "2026-01-05 09:31" || minutes[0].Volume != 12345 {
				t.Fatal(minutes, err)
			}
		})
	}
}

func TestProtocolUnitNameConflict(t *testing.T) {
	const id protocol.MarketID = "occupiedunit"
	if _, known := id.Exchange(); !known {
		custom := &mockUnit{name: "OccupiedUnit"}
		Register(custom)
		t.Cleanup(func() {
			registry.Lock()
			delete(registry.units, custom.Name())
			registry.Unlock()
		})
		if u, ok := Get(id.String()); !ok || u != custom {
			t.Fatal("custom unit not available")
		}
		m, err := protocol.NewMarket(protocol.MarketDef{Key: id, Exchange: 245, CodePattern: "X[0-9]"})
		if err != nil {
			t.Fatal(err)
		}
		if err := protocol.Register(m); err != nil {
			t.Fatal(err)
		}
	}
	if u, ok := Get("OccupiedUnit"); !ok || u.Name() != id.String() {
		t.Fatal("protocol unit did not take precedence", u)
	}
	count := 0
	for _, u := range Units() {
		if strings.EqualFold(u.Name(), id.String()) {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("visible units with name %s: %d", id, count)
	}
	if c, err := ParseCode("occupiedunit.X1"); err != nil || c.Market != id || c.Code != "X1" {
		t.Fatal(c, err)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("custom unit registered over protocol route")
		}
	}()
	Register(&mockUnit{name: "OccupiedUnit"})
}
