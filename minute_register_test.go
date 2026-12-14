package tdx

import (
	"encoding/binary"
	"testing"

	"github.com/injoyai/tdx/v2/protocol"
)

func TestMinuteRegistrationSnapshot(t *testing.T) {
	const id = protocol.MarketSH
	t.Cleanup(func() {
		if err := id.ResetMinuteMiddlewares(); err != nil {
			t.Error(err)
		}
	})
	c := respondingTestClient(t, false, func(_, b []byte) []byte {
		if binary.LittleEndian.Uint16(b[12:]) != 0 {
			return []byte{0, 0}
		}
		return completionStandardBars([]uint32{20250106, 20250107}, []uint16{572, 572}, false)
	})
	stop := func(Kline) bool { return false }
	calls := 0
	// 回调中更新配置不应死锁，第二天仍使用本次查询开始处理时的规则。
	err := id.UseMinute(protocol.MinuteFunc(func(day *protocol.MinuteContext) error {
		calls++
		day.Bars[0].High = 42
		return id.SetMinuteMiddlewares()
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
	if err != nil || got.Count != 2 || calls != 2 || got.List[0].High != raw.List[0].High || got.List[1].High != raw.List[1].High {
		t.Fatal(got, err, calls)
	}
}

func enableTestAuction(t *testing.T) {
	t.Helper()
	if err := protocol.MarketSZ.SetMinuteMiddlewares(protocol.SplitAuction); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := protocol.MarketSZ.ResetMinuteMiddlewares(); err != nil {
			t.Error(err)
		}
	})
}
