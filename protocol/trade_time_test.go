package protocol

import (
	"math"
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

func TestTradeKlinesExcludeOutsideSession(t *testing.T) {
	for _, at := range []string{"08:00", "09:24", "11:31", "12:00", "12:59", "15:01", "15:30"} {
		trades := Trades{{Time: at, Price: 10, Volume: 1}}
		if ks, err := trades.Klines("20251009"); err != nil || len(ks) != 0 {
			t.Errorf("%s 生成 %d 根分钟线, err %v", at, len(ks), err)
		}
	}
}

func TestTradeBarUnits(t *testing.T) {
	// 第一笔零价，第二笔价格整数 1200、数量 3 手。
	data := []byte{2, 0, 0, 0, 0, 0, 0x35, 2, 0, 1, 0, 0, 0x35, 2, 0xb0, 0x12, 3, 0, 0}
	for _, tc := range []struct {
		rule   TickRule
		price  float64
		volume int64
		amount float64
	}{{StockRules().Trade, 12, 300, 3600}, {FundRules().Trade, 1.2, 300, 360}, {BondRules().Trade, 1.2, 30, 36}, {IndexRules().Trade, 12, 0, 400}} {
		page, err := DecodeTradePage(data, true, tc.rule)
		if err != nil || page.List[1].Volume != tc.volume {
			t.Fatal(page, err)
		}
		ks, err := page.List.Klines("20261218")
		if err != nil || len(ks) != 241 {
			t.Fatal(len(ks), err)
		}
		for _, k := range []*Kline{page.List.Kline(time.Time{}, 0), ks[0]} {
			if k.Volume != tc.volume || k.Amount != tc.amount || k.Open != tc.price || k.Low != tc.price || k.High != tc.price || k.Close != tc.price {
				t.Fatal(k)
			}
		}
		if tc.volume > 0 && ks.VWAP() != tc.price {
			t.Fatalf("零价分笔影响均价: got %v, want %v", ks.VWAP(), tc.price)
		}
		if k := page.List[:1].Kline(time.Time{}, 0); k.Volume != 0 || k.Amount != page.List[0].Amount || k.HasPrice() {
			t.Fatal(k)
		}
	}
}

func TestCheckedMinutesUnits(t *testing.T) {
	stock, _ := (Instrument{Exchange: ExchangeSH, Code: "600000"}).Rules()
	bond, _ := (Instrument{Exchange: ExchangeSH, Code: "113052"}).Rules()
	single := stock
	single.Trade.VolumeScale = 1
	for _, tc := range []struct {
		name   string
		rules  InstrumentRules
		trades Trades
		volume int64
	}{
		{"stock", stock, Trades{{Time: "09:25", Price: 10, Volume: 100, Amount: 1000}, {Time: "15:05", Price: 10, Volume: 100, Amount: 1000}}, 100},
		{"single", single, Trades{{Time: "09:25", Price: 10, Volume: 100, Amount: 1000}}, 100},
		{"combined", single, Trades{{Time: "09:25", Price: 9, Volume: 50, Amount: 450}, {Time: "09:29", Price: 11, Volume: 50, Amount: 550}}, 100},
		{"bond", bond, Trades{{Time: "09:25", Price: 100, Volume: 10, Amount: 1000}}, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ks, err := tc.trades.CheckedMinutes("20251009", tc.volume, tc.rules)
			if err != nil || len(ks) != 241 {
				t.Fatal(len(ks), err)
			}
			if ks[0].Volume != tc.volume || ks[0].Amount != 1000 || ks[240].Volume != 0 {
				t.Fatal(ks[0], ks[240])
			}
		})
	}
}

func TestCheckedMinutesSession(t *testing.T) {
	rules, _ := (Instrument{Exchange: ExchangeSH, Code: "600000"}).Rules()
	trades := Trades{
		{Time: "15:00", Price: 11, Volume: 100, Amount: 1100},
		{Time: "14:59", Price: 10, Volume: 100, Amount: 1000},
		{Time: "15:30", Price: 12, Volume: 100, Amount: 1200},
	}
	ks, err := trades.CheckedMinutes("20251009", 200, rules)
	if err != nil || len(ks) != 241 {
		t.Fatal(len(ks), err)
	}
	if last := ks[240]; last.Open != 10 || last.Close != 11 || last.Volume != 200 {
		t.Fatal(last)
	}
	trades[2].Time = "12:00"
	if _, err := trades.CheckedMinutes("20251009", 200, rules); err == nil {
		t.Fatal("午休分笔不能按盘后成交处理")
	}
}

func TestCheckedMinutesOddSharesAndOverflow(t *testing.T) {
	rules, ok := (Instrument{Exchange: ExchangeSH, Code: "600000"}).Rules()
	if !ok {
		t.Fatal("缺少股票规则")
	}
	rules.Trade.VolumeScale = 1
	trades := Trades{{Time: "09:25", Price: 10, Volume: 50}, {Time: "09:30", Price: 10, Volume: 50}}
	if ks, err := trades.CheckedMinutes("20251009", 100, rules); err != nil || len(ks) != 241 || ks[0].Volume != 50 || ks[1].Volume != 50 {
		t.Error("零股应按分钟保留", err)
	}
	trades = Trades{{Time: "09:25", Price: 10, Volume: 50, Amount: math.MaxFloat64}, {Time: "09:25", Price: 10, Volume: 50, Amount: math.MaxFloat64}}
	if ks, err := trades.CheckedMinutes("20251009", 100, rules); err == nil || len(ks) != 0 {
		t.Error("未拒绝金额溢出")
	}
	trades = Trades{{Time: "09:25", Price: 10, Volume: math.MaxInt64}, {Time: "09:30", Price: 10, Volume: 1}}
	if ks, err := trades.CheckedMinutes("20251009", 100, rules); err == nil || len(ks) != 0 {
		t.Error("未拒绝成交量溢出")
	}
}

func TestTradesKeepTradingDayAndSession(t *testing.T) {
	previous := time.Local
	time.Local = time.UTC
	defer func() { time.Local = previous }()
	trades := Trades{
		{Time: "09:29", Price: 10, Volume: 10000},
		{Time: "09:30", Price: 11, Volume: 100},
		{Time: "11:30", Price: 12, Volume: 200},
		{Time: "13:00", Price: 13, Volume: 300},
		{Time: "14:59", Price: 13, Volume: 500},
		{Time: "15:00", Price: 14, Volume: 100},
		{Time: "15:18", Price: 15, Volume: 900},
	}
	ks, err := trades.Klines("20261020")
	if err != nil || len(ks) != 241 || ks[240].Close != 14 {
		t.Fatal(len(ks), err)
	}
	next, err := (Trades{{Time: "09:29", Price: 14, Volume: 400}}).Klines("20261021")
	if err != nil || len(next) != 241 || next[0].Last != 0 {
		t.Fatal(len(next), err)
	}
	ks = append(ks, next...)
	for _, tc := range []struct {
		index  int
		clock  string
		volume int64
	}{
		{0, "2026-10-20 09:30", 10000}, {1, "2026-10-20 09:31", 100},
		{120, "2026-10-20 11:30", 200}, {121, "2026-10-20 13:01", 300},
		{240, "2026-10-20 15:00", 600}, {241, "2026-10-21 09:30", 400},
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
		rows, err := (Trades{{Time: "10:00", Price: price, Volume: 1000}}).Klines("20250106")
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
		if rows[31].Last != 0 || rows[31].Close != price || rows[31].Volume != 1000 || rows[32].Last != price || rows[32].Close != price || rows[32].Volume != 0 {
			t.Fatal(rows[31:33])
		}
	}
}
