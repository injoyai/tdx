package httpclient

import (
	"testing"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
)

func TestGbbqHTTPEffectiveDay(t *testing.T) {
	day := time.Date(2026, 10, 12, 0, 0, 0, 0, protocol.Location())
	old := &protocol.Gbbq{Code: "sz.000001", Time: day.Add(-9 * time.Hour), Category: 5, C3: 100, C4: 200}
	current := &protocol.Gbbq{Code: "sz.000001", Time: day.Add(15 * time.Hour), Category: 5, C3: 300, C4: 400}
	g := fetchTestGbbq(t, []*protocol.Gbbq{old, current})
	for _, tc := range []struct {
		at   time.Time
		want int64
	}{
		{day.Add(-time.Minute), 100}, {day, 300}, {day.Add(9*time.Hour + 30*time.Minute), 300}, {current.Time, 300},
		{day.Add(-time.Minute).UTC(), 100}, {day.UTC(), 300},
	} {
		if got := g.GetEquity("sz.000001", tc.at); got == nil || got.Float != tc.want {
			t.Fatalf("equity at %s = %+v, want %d", tc.at, got, tc.want)
		}
	}
}

func TestGbbqHTTPCodeForms(t *testing.T) {
	at := time.Date(2026, 10, 19, 0, 0, 0, 0, protocol.Location())
	g := fetchTestGbbq(t, []*protocol.Gbbq{{Code: "sz.000001", Time: at, Category: 5, C3: 100, C4: 200}})
	for _, code := range []string{"000001", "sz.000001", "sz/stock.000001", "SZ000001", "Sz.000001", "SZ/Stock.000001"} {
		if got := g.GetEquity(code, at); got == nil || got.Float != 100 {
			t.Fatalf("%s: %+v", code, got)
		}
	}
	for _, code := range []string{"hk.00001", "invalid", "", "000001.SZ", "00001", "sz/index.000001"} {
		if got := g.GetEquity(code, at); got != nil {
			t.Fatalf("invalid code %s: %+v", code, got)
		}
	}
}
