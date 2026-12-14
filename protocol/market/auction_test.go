package market

import (
	"slices"
	"testing"
)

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
