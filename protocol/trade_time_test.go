package protocol

import (
	"strings"
	"testing"
	"time"
)

func TestTradeSourceMinute(t *testing.T) {
	cache := TradeCache{Code: "sz.000001"}
	live, err := MTrade.Decode([]byte{1, 0, 0x3a, 2, 0xa8, 0x0f, 1, 3, 1, 0}, cache)
	if err != nil {
		t.Fatal(err)
	}
	history, err := MHistoryTrade.Decode([]byte{1, 0, 0, 0, 0, 0, 0x3a, 2, 0xa8, 0x0f, 1, 1, 0}, cache)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []*TradeResp{live, history} {
		if len(r.List) != 1 || r.List[0].Time != "09:30" || !strings.HasPrefix(r.List[0].String(), "09:30 ") {
			t.Fatalf("unexpected trade time: %+v", r)
		}
	}
}

func TestTradeKlinesRequireDateAndMinute(t *testing.T) {
	for _, date := range []string{"", "20250230", "00000101", "2025-01-06"} {
		if ks, err := (Trades{{Time: "09:30"}}).Klines(date); err == nil || len(ks) != 0 {
			t.Fatal("accepted invalid date", date)
		}
	}
	bad := Trades{nil, {}, {Time: "9:30"}, {Time: "09:60"}, {Time: "09:31:00"}, {Time: "24:00"}}
	for _, row := range bad {
		if ks, err := (Trades{{Time: "09:30"}, row}).Klines("20251009"); err == nil || len(ks) != 0 {
			t.Fatal("accepted invalid trade", row)
		}
	}
	for _, rows := range []Trades{nil, {{Time: "15:18", Price: 10, Volume: 2}}} {
		if ks, err := rows.Klines("20251009"); err != nil || len(ks) != 0 {
			t.Fatal("generated bars without intraday trades", err)
		}
	}
}

func TestTradesKeepTradingDayAndSession(t *testing.T) {
	previous := time.Local
	time.Local = time.UTC
	defer func() { time.Local = previous }()
	trades := Trades{
		{Time: "09:29", Price: 10, Volume: 100},
		{Time: "09:30", Price: 11, Volume: 1},
		{Time: "11:30", Price: 12, Volume: 2},
		{Time: "13:00", Price: 13, Volume: 3},
		{Time: "14:59", Price: 13, Volume: 5},
		{Time: "15:00", Price: 14, Volume: 1},
		{Time: "15:18", Price: 15, Volume: 9},
	}
	ks, err := trades.Klines("20261020")
	if err != nil || len(ks) != 241 || ks[240].Close != 14 {
		t.Fatal(len(ks), err)
	}
	next, err := (Trades{{Time: "09:29", Price: 14, Volume: 4}}).Klines("20261021")
	if err != nil || len(next) != 241 || next[0].Last != 0 {
		t.Fatal(len(next), err)
	}
	ks = append(ks, next...)
	for _, tc := range []struct {
		index  int
		clock  string
		volume int64
	}{
		{0, "2026-10-20 09:30", 100}, {1, "2026-10-20 09:31", 1},
		{120, "2026-10-20 11:30", 2}, {121, "2026-10-20 13:01", 3},
		{240, "2026-10-20 15:00", 6}, {241, "2026-10-21 09:30", 4},
	} {
		k := ks[tc.index]
		_, offset := k.Time.Zone()
		if k.Time.Format("2006-01-02 15:04") != tc.clock || k.Volume != tc.volume || offset != 8*3600 {
			t.Fatalf("row %d: %s volume=%d, want %s volume=%d east-eight", tc.index, k.Time, k.Volume, tc.clock, tc.volume)
		}
	}
	if trades[0].Time != "09:29" {
		t.Fatal("input trade mutated")
	}
}

func TestTradeMinutesNeverUseFuturePrice(t *testing.T) {
	for _, price := range []float64{10, 17} {
		rows, err := (Trades{{Time: "10:00", Price: price, Volume: 10}}).Klines("20250106")
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 241 {
			t.Fatal(len(rows))
		}
		for _, row := range rows[:31] {
			if row.Last != 0 || row.Open != 0 || row.High != 0 || row.Low != 0 || row.Close != 0 || row.Volume != 0 || row.Amount != 0 {
				t.Fatal("首笔成交以前出现量价", row)
			}
		}
		if rows[31].Last != 0 || rows[31].Close != price || rows[31].Volume != 10 || rows[32].Last != price || rows[32].Close != price || rows[32].Volume != 0 {
			t.Fatal(rows[31:33])
		}
	}
}
