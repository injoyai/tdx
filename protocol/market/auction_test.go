package market

import (
	"slices"
	"testing"
)

func TestAuctionSplitTradeStart(t *testing.T) {
	rules := StockRules()
	rule, err := NewAuctionRule(ExchangeSH, rules)
	if err != nil {
		t.Fatal(err)
	}
	price, amount := 10.0, 2000.0
	first := AuctionBar{Open: price, High: price, Low: price, Close: price, Volume: 200, Amount: &amount, Order: 11}
	early := AuctionTrade{Time: "09:24:59", Price: &price, Volume: 100, Order: 3}
	valid := AuctionTrade{Time: "09:25:00", Price: &price, Volume: 100, Order: 7}
	open := AuctionTrade{Time: "09:30:00", Price: &price, Volume: 100}

	auction, rest := rule.Split(first, slices.Values([]AuctionTrade{early, open}))
	if auction.Volume != 0 || auction.Amount == nil || *auction.Amount != 0 || rest != first {
		t.Errorf("竞价前分笔改变原生首分钟: %+v %+v", auction, rest)
	}
	auction, rest = rule.Split(first, slices.Values([]AuctionTrade{early, valid, open}))
	if auction.Order != 7 || rest.Order != 4 ||
		auction.Volume != 100 || auction.Amount == nil || *auction.Amount != 1000 ||
		rest.Volume != 100 || rest.Amount == nil || *rest.Amount != 1000 {
		t.Fatalf("竞价前分笔干扰有效拆分: %+v %+v", auction, rest)
	}
}

func TestAuctionSplitByTime(t *testing.T) {
	rule, err := NewAuctionRule(ExchangeSH, StockRules())
	if err != nil {
		t.Fatal(err)
	}
	p, q, r := 10.0, 11.0, 12.0
	amount, reported := 4500.0, 999.0
	first := AuctionBar{Open: 9, High: 14, Low: 8, Close: 13, Volume: 400, Amount: &amount, Order: 9}
	trades := []AuctionTrade{
		{Time: "09:25:00", Price: &p, Volume: 100, Amount: &reported, Order: 2},
		{Time: "09:25:01", Price: &q, Volume: 100, Order: 3},
		{Time: "09:30:00", Volume: 100},
		{Time: "09:30:01", Price: &r, Volume: 300},
		{Time: "09:31:00", Price: &q, Volume: 100},
	}
	a, b := rule.Split(first, slices.Values(trades))
	if a.Open != p || a.Low != p || a.Close != q || a.High != q || a.Volume != 200 || *a.Amount != 2099 || a.Order != 5 ||
		b.Open != r || b.High != 14 || b.Low != 8 || b.Close != 13 || b.Volume != 200 || *b.Amount != 2401 || b.Order != 4 {
		t.Fatalf("只按时段拆分，原生四价、成交量及金额与分笔不一致: %+v %+v", a, b)
	}

	first.Amount = nil
	a, b = rule.Split(first, slices.Values(trades[:2]))
	if a.Volume != 200 || *a.Amount != 2099 || b.Volume != 200 || b.Amount != nil ||
		b.Open != first.Open || b.High != first.High || b.Low != first.Low || b.Close != first.Close {
		t.Fatalf("无连续分笔和原生成交额也能拆分: %+v %+v", a, b)
	}
}

func TestMinuteGrid(t *testing.T) {
	s := DomesticSession
	grid := s.MinuteGrid()
	if len(grid) != 241 || grid[0] != s.Open {
		t.Fatal(grid)
	}
	for j, m := range grid[1:] {
		want, err := s.MinuteOfDay(j)
		if err != nil || m != want {
			t.Fatalf("minute %d: %d, want %d, err %v", j, m, want, err)
		}
	}
	for _, m := range grid {
		at, ok := s.TradeMinute(m)
		if !ok || !slices.Contains(grid, at) {
			t.Fatalf("trade %d outside grid: %d", m, at)
		}
	}
	if grid := (TradingSession{Open: 570}).MinuteGrid(); grid != nil {
		t.Fatal("unsupported session returned auction grid")
	}
}
