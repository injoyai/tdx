package tdx

import (
	"encoding/binary"
	"testing"

	"github.com/injoyai/tdx/v2/internal/markettest"
	"github.com/injoyai/tdx/v2/protocol"
)

func TestMinuteRegistrationSnapshot(t *testing.T) {
	const id = protocol.MarketSH
	t.Cleanup(markettest.SnapshotMinutes())
	c := respondingTestClient(t, false, func(_, b []byte) []byte {
		if binary.LittleEndian.Uint16(b[12:]) != 0 {
			return []byte{0, 0}
		}
		return completionStandardBars([]uint32{20250106, 20250107}, []uint16{572, 572}, false)
	})
	stop := func(Kline) bool { return false }
	calls := 0
	// 回调中更新配置不应死锁，第二天仍使用本次查询开始处理时的规则。
	err := id.Use(protocol.MinuteFunc(func(day *protocol.MinuteContext) error {
		calls++
		day.Bars[0].High = 42
		if calls == 1 {
			return id.Use(protocol.MinuteFunc(func(day *protocol.MinuteContext) error {
				day.Bars[0].High = 43
				return nil
			}))
		}
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.GetKlineUntil(protocol.TypeKlineMinute, "sh.600000", stop)
	if err != nil || raw.Count != 2 || calls != 0 {
		t.Fatal(raw, err, calls)
	}
	got, err := c.GetKlineMinuteUntil("sh.600000", stop)
	if err != nil || got.Count != 2 || calls != 2 || got.List[0].High != 42 || got.List[1].High != 42 {
		t.Fatal(got, err, calls)
	}
	got, err = c.GetKlineMinuteUntil("sh.600000", stop)
	if err != nil || got.Count != 2 || calls != 4 || got.List[0].High != 43 || got.List[1].High != 43 {
		t.Fatal(got, err, calls)
	}
}

func enableTestAuction(t *testing.T) {
	t.Helper()
	t.Cleanup(markettest.SnapshotMinutes())
	if err := protocol.MarketSZ.Use(protocol.SplitAuction); err != nil {
		t.Fatal(err)
	}
}

func TestMinuteKlinesUseBusinessFields(t *testing.T) {
	t.Cleanup(markettest.SnapshotMinutes())
	err := protocol.MarketSH.Use(protocol.MinuteFunc(func(day *protocol.MinuteContext) error {
		v := 2200.0
		day.Bars[0] = protocol.MinuteBar{Time: day.Date + " 09:32", Open: 11, High: 12, Low: 10, Close: 11, Volume: 200, Amount: &v}
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	c := respondingTestClient(t, false, func(_, _ []byte) []byte {
		return completionStandardBars([]uint32{20261009, 20261009}, []uint16{571, 573}, false)
	})
	r, err := c.GetKlineMinuteUntil("sh.600000", func(k Kline) bool { return k.Time == "2026-10-09 09:31" })
	if err != nil || r.Count != 2 {
		t.Fatal(r, err)
	}
	ks, err := r.Klines()
	if err != nil || len(ks) != 2 {
		t.Fatal(ks, err)
	}
	first := ks[0]
	if first.Time.Format(protocol.TimeLayout) != "2026-10-09 09:32" || first.Open != 11 || first.High != 12 ||
		first.Low != 10 || first.Close != 11 || first.Volume != 2 || first.Amount != 2200 || ks[:1].VWAP() != 11 || ks[1].Last != 11 {
		t.Fatal(ks)
	}
	raw, err := r.StandardResponse()
	if err != nil || raw.List[0].Time.Format(protocol.TimeLayout) != "2026-10-09 09:31" ||
		raw.List[0].Close != 10 || raw.List[0].Amount != 1000 || raw.List[1].Last != 10 {
		t.Fatal(raw, err)
	}
	r.List[0].Amount = nil
	if got, err := r.Klines(); err == nil || got != nil {
		t.Fatal("missing business amount accepted", got, err)
	}
}
