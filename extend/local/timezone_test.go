package local

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
)

func TestAdaptersUseExchangeTimezone(t *testing.T) {
	old := time.Local
	time.Local = time.UTC
	defer func() { time.Local = old }()
	at := time.Date(2026, 10, 20, 9, 31, 0, 0, protocol.Location())
	data, err := WriteMinute5("sz.000001", protocol.Klines{{Time: at, Open: 10, High: 10, Low: 10, Close: 10, Volume: 100, Amount: 1000}})
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join("..", "..", "output", "unification-optimization", "fixtures")
	if err := os.MkdirAll(base, 0755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(base, "timezone-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	file := filepath.Join(dir, "vipdoc", "sz", "fzline", "sz000001.lc5")
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	local, err := ReadMinute5(dir, "sz.000001")
	if err != nil {
		t.Fatal(err)
	}
	day, err := WriteDay("sz.000001", protocol.Klines{{Time: at, Open: 10, High: 10, Low: 10, Close: 10, Volume: 100}})
	if err != nil {
		t.Fatal(err)
	}
	dayfile := filepath.Join(dir, "vipdoc", "sz", "lday", "sz000001.day")
	if err := os.MkdirAll(filepath.Dir(dayfile), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dayfile, day, 0600); err != nil {
		t.Fatal(err)
	}
	daily, err := ReadDay(dir, "sz.000001")
	if err != nil {
		t.Fatal(err)
	}
	wantDay := time.Date(2026, 10, 20, 0, 0, 0, 0, protocol.Location())
	if len(daily) != 1 || !daily[0].Time.Equal(wantDay) {
		t.Fatalf("local day time=%v, want %s", daily, wantDay)
	}
	online := protocol.GetTime([4]byte(data[:4]), protocol.TypeKline5Minute)
	if !local[0].Time.Equal(online) {
		t.Errorf("same minute clock: local=%s, protocol=%s, Unix delta=%d seconds", local[0].Time, online, local[0].Time.Unix()-online.Unix())
	}
	trades := protocol.Trades{{Time: at.Format("15:04"), Price: 10, Volume: 100, Amount: 1000}}
	bars, err := trades.Klines(at.Format("20060102"))
	if err != nil || len(bars) != 241 {
		t.Fatal(len(bars), err)
	}
	if bars[0].Time.Format(time.DateOnly) != at.Format(time.DateOnly) {
		t.Errorf("Trades.Klines: input=%s, first=%s; day changed", at, bars[0].Time)
	}
}
