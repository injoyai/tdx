package integration_test

import (
	"encoding/binary"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend"
	"github.com/injoyai/tdx/v2/extend/local"
	"github.com/injoyai/tdx/v2/extend/metadata"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/pull"
	"github.com/injoyai/tdx/v2/extend/storage/sqlite"
	"github.com/injoyai/tdx/v2/protocol"
)

type consistencyClient struct{ tdx.ExClient }

func (*consistencyClient) Close() error { return nil }

func (*consistencyClient) GetInstruments() ([]protocol.ExInstrument, error) {
	return []protocol.ExInstrument{{Market: 49, Code: "00823"}}, nil
}

func (c *consistencyClient) GetKlineMinuteUntil(code string, stop func(tdx.Kline) bool) (*tdx.KlineResp, error) {
	return c.GetKlineUntil(protocol.TypeKlineMinute2, code, stop)
}

func (*consistencyClient) GetKlineUntil(category uint8, code string, stop func(tdx.Kline) bool) (*tdx.KlineResp, error) {
	i, _ := protocol.ParseInstrument(code)
	k := &protocol.ExKline{Datetime: "2026-10-20 15:00", Open: 10, High: 10, Low: 10, Close: 10, Position: 100000, Trade: 100, Amount: float64(math.Float32frombits(100000))}
	if !protocol.IsIntraday(category) {
		k.Datetime = k.Datetime[:10]
	}
	return &tdx.KlineResp{Instrument: i, Count: 1, List: []tdx.Kline{{Time: k.Datetime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, Volume: 100, Extended: k}}}, nil
}

func consistencyDay(n int) time.Time { return time.Date(2026, 10, n, 15, 0, 0, 0, protocol.Location()) }

func (*consistencyClient) GetGbbqAll() (map[string][]*protocol.Gbbq, error) {
	return map[string][]*protocol.Gbbq{"sz.000001": {{Code: "sz.000001", Time: consistencyDay(20), Category: 1, C1: 10}}}, nil
}

func (*consistencyClient) GetKlineDayAll(code string) (*tdx.KlineResp, error) {
	i, err := protocol.ParseInstrument(code)
	if err != nil {
		return nil, err
	}
	r := &tdx.KlineResp{Instrument: i}
	for _, d := range []int{19, 20, 21} {
		k := &protocol.Kline{Time: consistencyDay(d), Open: 10, High: 10, Low: 10, Close: 10}
		r.List = append(r.List, tdx.Kline{Time: k.Time.Format(time.DateOnly), Volume: k.Volume, Standard: k})
	}
	r.Count = len(r.List)
	return r, nil
}

func TestConsistencyAdjustmentCodeForms(t *testing.T) {
	g, err := metadata.NewGbbq([]*model.Gbbq{{Code: "sz.000001", Time: consistencyDay(20), Category: 1, C1: 10}})
	if err != nil {
		t.Fatal(err)
	}
	response, err := (&consistencyClient{}).GetKlineDayAll("sz.000001")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := response.Klines()
	want := g.QFQ("sz.000001", raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"sz/stock.000001", "sz.000001"} {
		got := g.QFQ(code, raw)
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Close != want[0].Close {
			t.Errorf("%s: first adjusted close=%v; sz.000001=%v", code, got[0].Close, want[0].Close)
		}
	}
}

func TestConsistencyCalendarReverseSameWindow(t *testing.T) {
	w, err := metadata.NewWorkday(model.WorkdaySnapshot{Market: protocol.MarketSH, Source: "fixture", From: "2026-10-19", Through: "2026-10-21", Dates: []string{"2026-10-19", "2026-10-20", "2026-10-21"}})
	if err != nil {
		t.Fatal(err)
	}
	var forward, reverse []string
	for d := range w.Iter(consistencyDay(19), consistencyDay(21)) {
		forward = append(forward, d.Format(time.DateOnly))
	}
	for d := range w.Iter(consistencyDay(19), consistencyDay(21), true) {
		reverse = append(reverse, d.Format(time.DateOnly))
	}
	if !reflect.DeepEqual(forward, []string{"2026-10-19", "2026-10-20"}) {
		t.Fatal(forward)
	}
	if !reflect.DeepEqual(reverse, []string{"2026-10-20", "2026-10-19"}) {
		t.Errorf("forward=%v; reverse=%v", forward, reverse)
	}
	for _, end := range []time.Time{consistencyDay(19).Add(-time.Hour), consistencyDay(19), consistencyDay(19).Add(time.Hour), consistencyDay(21).Add(-time.Hour), consistencyDay(21).Add(time.Nanosecond)} {
		var want []time.Time
		seq := w.Iter(consistencyDay(19), end)
		for at := range seq {
			want = append(want, at)
		}
		var again []time.Time
		for at := range seq {
			again = append(again, at)
		}
		if !reflect.DeepEqual(want, again) {
			t.Fatal("iterator cannot be reused", end)
		}
		for i, j := 0, len(want)-1; i < j; i, j = i+1, j-1 {
			want[i], want[j] = want[j], want[i]
		}
		var got []time.Time
		for at := range w.Iter(consistencyDay(19), end, true) {
			got = append(got, at)
		}
		if !reflect.DeepEqual(want, got) {
			t.Fatalf("window ending %s: reverse=%v want=%v", end, got, want)
		}
	}
}

func TestConsistencyIncomeDateZone(t *testing.T) {
	ks := protocol.Klines{{Time: consistencyDay(19), Close: 10}, {Time: consistencyDay(20), Close: 11}}
	for _, loc := range []*time.Location{protocol.Location(), time.UTC} {
		start := time.Date(2026, 10, 19, 0, 0, 0, 0, loc)
		got, err := extend.DoIncomes(ks, start, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 {
			t.Errorf("start date %s: got %d results, expected 1", start, len(got))
			continue
		}
		if rate, available := got[0].RiseRate(); !available || rate != 0.1 {
			t.Errorf("%s: rate=%v available=%v", loc, rate, available)
		}
	}
}

func TestConsistencyCodeCacheCanonicalOutput(t *testing.T) {
	c, err := metadata.NewCodes(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Update(model.CodeModels{{Exchange: "sz", Code: "000001", Name: "sample"}}); err != nil {
		t.Error(err)
	}
	i, _ := protocol.ParseInstrument("sz.000001")
	if got := c.GetName(i.String()); got != "sample" {
		t.Errorf("GetName(%q)=%q; GetName(sz.000001)=%q", i.String(), got, c.GetName("sz.000001"))
	}
}

func TestConsistencyUnknownExtendedAmountStorage(t *testing.T) {
	p, err := tdx.NewPool(func() (tdx.ExClient, error) { return &consistencyClient{}, nil }, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	s, err := pull.New(&pull.Config{Store: testStore(t.TempDir()), Codes: []string{"cff.IF2609"}, StartAt: "20261019", Day: true, ExPool: p})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	code, err := pull.ParseCode("cff.IF2609")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := pull.Get(code.Market.String())
	if err := u.FetchDay(s, code); err != nil {
		t.Fatal(err)
	}
	rows, err := s.QueryDay(code, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatal(len(rows))
	}
	if rows[0].Amount != nil {
		t.Errorf("position bits=100000 stored as monetary Amount=%v", rows[0].Amount)
	}
	if err := u.FetchMinute(s, code); err != nil {
		t.Fatal(err)
	}
	minutes, err := s.QueryMinute(code, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(minutes) != 1 || minutes[0].Amount != nil {
		t.Fatal("unconfirmed minute amount stored", minutes)
	}
}

func TestConsistencyHongKongFundStorage(t *testing.T) {
	p, err := tdx.NewPool(func() (tdx.ExClient, error) { return &consistencyClient{}, nil }, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	store, err := sqlite.NewPull(t.TempDir(), 2)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s, err := pull.New(&pull.Config{Store: store, Codes: []string{"hk.00823"}, StartAt: "20261019", Day: true, ExPool: p})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	code, err := s.ParseCode("hk.00823")
	if err != nil || code.Market != protocol.MarketHKFund {
		t.Fatal(code, err)
	}
	if err := s.Update(true); err != nil {
		t.Fatal(err)
	}
	rows, err := s.QueryDay(code, "", "")
	if err != nil || len(rows) != 1 || rows[0].Close != 10 {
		t.Fatal(rows, err)
	}
	if got := store.DayFile(code); !strings.HasSuffix(got, filepath.Join("hk", "fund", "day", "00823.db")) {
		t.Fatal(got)
	}
	stock, err := s.QueryDay(model.Code{Market: protocol.MarketHK, Code: "00823"}, "", "")
	if err != nil || len(stock) != 0 {
		t.Fatal("stored in wrong market", stock, err)
	}
}

func TestSQLiteOvernightMinuteAggregation(t *testing.T) {
	store, err := sqlite.NewPull(t.TempDir(), 2)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	code := model.Code{Market: protocol.MarketSHF, Code: "SC2701"}
	instrument, err := code.Instrument()
	if err != nil {
		t.Fatal(err)
	}
	const date = "2026-12-14 "
	rows := []*model.KlineMinute{
		{Time: date + "23:59", Open: 10, High: 12, Low: 9, Close: 11, Volume: 2},
		{Time: date + "00:00", Open: 11, High: 14, Low: 10, Close: 13, Volume: 3},
		{Time: date + "09:01", Open: 15, High: 15, Low: 15, Close: 15, Volume: 1},
	}
	if err := store.SaveMinute(code, 2026, "", rows, nil); err != nil {
		t.Fatal(err)
	}
	ms, err := store.QueryMinute(code, date+"00:00", date+"23:59")
	if err != nil || len(ms) != 3 || ms[0].Time != date+"00:00" || ms[2].Time != date+"23:59" {
		t.Fatalf("SQLite 分钟顺序异常: %v, %v", ms, err)
	}
	got, err := pull.MinuteToSessions(instrument, ms, 5, []pull.TradingSession{
		{StartMinute: 21 * 60, EndMinute: 2*60 + 30},
		{StartMinute: 9 * 60, EndMinute: 10*60 + 15},
	})
	if err != nil || len(got) != 2 {
		t.Fatalf("跨午夜聚合得到 %d 根，期望 2 根: %v", len(got), err)
	}
	night := model.KlineMinute{Time: date + "00:00", Open: 10, High: 14, Low: 9, Close: 13, Volume: 5}
	if *got[0] != night || *got[1] != *rows[2] {
		t.Fatalf("夜盘与日盘聚合结果异常: %+v %+v", *got[0], *got[1])
	}
}

func TestConsistencyMinuteAggregation(t *testing.T) {
	// 前五分钟无已知价格，第二组只有一笔成交，第三组沿用成交价。
	bars, err := (protocol.Trades{{Time: "09:37", Price: 10, Volume: 1, Number: 2}}).Klines("20260105")
	if err != nil {
		t.Fatal(err)
	}
	bars = bars[1:16] // 去掉独立的竞价，让四个入口使用相同的分组。
	var minutes []*model.KlineMinute
	for _, k := range bars {
		minutes = append(minutes, &model.KlineMinute{
			Time: k.Time.Format(protocol.TimeLayout), Open: k.Open, High: k.High, Low: k.Low, Close: k.Close,
			Volume: protocol.ToShares(k.Volume), Amount: &k.Amount, Source: model.MinuteSourceTrade,
		})
	}
	grid, err := bars.Merge241(5)
	if err != nil || len(grid) != 49 {
		t.Fatalf("Merge241 got %d bars, %v", len(grid), err)
	}
	stock := protocol.Instrument{Exchange: protocol.ExchangeSZ, Code: "000001"}
	sessions, err := pull.MinuteToSessions(stock, minutes, 5, []pull.TradingSession{{StartMinute: 570, EndMinute: 690}})
	if err != nil {
		t.Fatal(err)
	}
	fixed, period := bars.Merge(5), pull.MinuteToPeriod(minutes, 5)
	if len(fixed) != 3 || len(period) != 3 || len(sessions) != 3 {
		t.Fatalf("unexpected counts %d/%d/%d", len(fixed), len(period), len(sessions))
	}
	for i, price := range []float64{0, 10, 10} {
		k := fixed[i]
		if *k != *grid[i+1] || k.Time != bars[i*5+4].Time || k.Open != price || k.High != price || k.Low != price || k.Close != price {
			t.Fatalf("group %d: Merge=%+v Merge241=%+v", i, k, grid[i+1])
		}
		for _, m := range []*model.KlineMinute{period[i], sessions[i]} {
			if m.Time != k.Time.Format(protocol.TimeLayout) || m.Open != k.Open || m.High != k.High || m.Low != k.Low || m.Close != k.Close ||
				m.Volume != protocol.ToShares(k.Volume) || m.Amount == nil || *m.Amount != k.Amount || m.Source != model.MinuteSourceTrade {
				t.Fatalf("group %d: protocol=%+v pull=%+v", i, k, m)
			}
		}
	}
}

func TestConsistencyIndexConsumers(t *testing.T) {
	k := &protocol.Kline{Time: consistencyDay(19), Open: 10.8, High: 10.8, Low: 10.8, Close: 10.8, Volume: 20000, Amount: 216000}
	r := &tdx.KlineResp{Instrument: protocol.Instrument{Exchange: protocol.ExchangeSH, Code: "000001"}, List: []tdx.Kline{{Standard: k, Volume: k.Volume}}}
	raw, err := r.StandardResponse()
	if err != nil {
		t.Fatal(err)
	}
	if raw.List[0] != k || raw.List[0].Volume != 20000 {
		t.Fatal("raw HTTP contract changed")
	}
	ks, err := r.Klines()
	if err != nil {
		t.Fatal(err)
	}
	if got := ks.VWAP(); got != 10.8 {
		t.Errorf("20000 shares, amount 216000 yuan: VWAP=%v, want 10.8 yuan", got)
	}
	bs, err := local.WriteDay("sh.000001", ks)
	if err != nil {
		t.Fatal(err)
	}
	if k.Volume != 20000 || ks[0] == k {
		t.Fatal("conversion mutated source")
	}
	if got := binary.LittleEndian.Uint32(bs[24:28]); got != 200 {
		t.Errorf("file volume=%d lots, want 200 lots", got)
	}
}
