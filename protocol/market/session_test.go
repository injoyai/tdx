package market

import (
	"math"
	"testing"
	"time"
)

func TestTradingSessionClock(t *testing.T) {
	for _, tc := range []struct {
		name    string
		session TradingSession
		index   int
		want    string
	}{
		{"domestic first", DomesticSession, 0, "09:31"},
		{"domestic last morning", DomesticSession, 119, "11:30"},
		{"domestic first afternoon", DomesticSession, 120, "13:01"},
		{"domestic last", DomesticSession, 239, "15:00"},
		{"continuous 121st", TradingSession{Open: 570}, 120, "11:31"},
		{"continuous first", TradingSession{Open: 570}, 0, "09:31"},
		{"continuous last", TradingSession{Open: 23*60 + 58}, 0, "23:59"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.session.HourMinute(tc.index)
			if err != nil || got != tc.want {
				t.Fatal(got, tc.want, err)
			}
		})
	}
}

func TestTradingSessionCapabilities(t *testing.T) {
	if !DomesticSession.Valid() || !DomesticSession.HasLunchBreak() {
		t.Fatal("domestic session should be valid with a lunch break")
	}
	if !DomesticSession.AuctionMinute() {
		t.Fatal("domestic session should support the 241 layout")
	}
	continuous := TradingSession{Open: 570}
	if !continuous.Valid() || continuous.HasLunchBreak() {
		t.Fatal("continuous session should be valid without a lunch break")
	}
	if continuous.AuctionMinute() {
		t.Fatal("continuous session must not claim domestic-only layouts")
	}
	if _, err := (TradingSession{}).HourMinute(0); err == nil {
		t.Fatal("zero session accepted")
	}
	if _, err := DomesticSession.HourMinute(-1); err == nil {
		t.Fatal("negative index accepted")
	}
	if _, err := DomesticSession.HourMinute(24 * 60); err == nil {
		t.Fatal("clock beyond day accepted")
	}
	for _, s := range []TradingSession{DomesticSession, continuous} {
		if _, err := s.HourMinute(math.MaxInt); err == nil {
			t.Fatal("overflowing index accepted", s)
		}
	}
}

// TestRouteSessionAndTradeFallback 固定路由时段与“分笔补线”能力的独立声明。
func TestRouteSessionAndTradeFallback(t *testing.T) {
	enableTestMinutes(t, TradeFallback)
	for _, ex := range []Exchange{ExchangeSH, ExchangeSZ, ExchangeBJ} {
		route, ok := ex.Route()
		if !ok || route.Session != DomesticSession {
			t.Fatalf("%s route session: %+v", ex, route.Session)
		}
	}
	route, _ := ExchangeHK.Route()
	if route.Session.Valid() {
		t.Fatal("扩展协议路由不应声明按序号推导的时段")
	}
	for _, tc := range []struct {
		code     string
		fallback bool
	}{
		{"sh.600000", true},
		{"sz.000001", true},
		{"bj.920001", true},
		{"sh.510300", true},
		{"sh.000001", false},
		{"sh.110075", false},
		{"sh.880001", false},
		{"hk/stock.00700", false},
	} {
		i, err := ParseInstrument(tc.code)
		if err != nil {
			t.Fatal(err)
		}
		rules, ok := i.Rules()
		if !ok || rules.MinuteMiddlewares.Has(TradeFallback) != tc.fallback {
			t.Fatalf("%s fallback: %v (want %v)", tc.code, rules.MinuteMiddlewares.Has(TradeFallback), tc.fallback)
		}
	}
}

func TestKlineTimeFixMarkets(t *testing.T) {
	for _, code := range []string{
		"sh.600000", "sh.000300", "sh.510300", "sh.110075", "sh.880001", "sh.900901",
		"sz.000001", "sz.399001", "sz.159915", "sz.200012", "bj.920001", "bj.899050",
	} {
		i, err := ParseInstrument(code)
		if err != nil {
			t.Fatal(err)
		}
		rules, ok := i.Rules()
		if !ok || rules.KlineTimeFix(TypeKlineMinute) == nil || rules.KlineTimeFix(TypeKlineDay) != nil {
			t.Fatalf("%s: unexpected time rule", code)
		}
	}
	for _, code := range []string{"csi.000300", "hk/stock.00700", "cff.IF2612", "us.AAPL"} {
		i, err := ParseInstrument(code)
		if err != nil {
			t.Fatal(err)
		}
		rules, ok := i.Rules()
		if !ok || rules.KlineTimeFix(rules.Minute.Category) != nil {
			t.Fatalf("%s: unexpected time rule", code)
		}
	}
	if StandardRulesFor(SecurityStock).KlineTimeFix(TypeKlineMinute) != nil {
		t.Fatal("standard protocol alone must not enable lunch correction")
	}
}

func TestKlineTimeFixNeighbors(t *testing.T) {
	rules, ok := (Instrument{Exchange: ExchangeBJ, Code: "899050"}).Rules()
	if !ok {
		t.Fatal("missing market rules")
	}
	start := time.Date(2025, 1, 6, 13, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	end := start.Add(-90 * time.Minute)
	for category, minutes := range map[uint8]time.Duration{
		TypeKlineMinute: 1, TypeKlineMinute2: 1, TypeKline5Minute: 5,
		TypeKline15Minute: 15, TypeKline30Minute: 30, TypeKline60Minute: 60,
	} {
		fix := rules.KlineTimeFix(category)
		step := minutes * time.Minute
		prev, next := end.Add(-step), start.Add(step)
		if fix == nil || !fix(prev, start, next).Equal(end) {
			t.Fatalf("%d min: expected 11:30", minutes)
		}
		for _, times := range [][3]time.Time{
			{end, start, next}, {prev, end, next},
			{prev.Add(-step), start, next}, {prev, start, next.Add(step)},
			{prev.AddDate(0, 0, -1), start, next}, {prev, start, next.AddDate(0, 0, 1)},
		} {
			if got := fix(times[0], times[1], times[2]); !got.Equal(times[1]) {
				t.Fatalf("%d min: %v changed to %v", minutes, times, got)
			}
		}
	}
}
