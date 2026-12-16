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
