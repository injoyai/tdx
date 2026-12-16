package tdx

import (
	"encoding/binary"
	"os"
	"os/exec"
	"testing"
	"testing/synctest"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
)

// Use 只追加进程内的配置。跨包测试在独立进程里注册，退出后配置自然释放。
func inMinuteTestProcess(t *testing.T) bool {
	t.Helper()
	if os.Getenv("TDX_MINUTE_TEST") == t.Name() {
		return true
	}
	t.Parallel()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
	cmd.Env = append(os.Environ(), "TDX_MINUTE_TEST="+t.Name())
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatal(err)
	}
	return false
}

type liveMinuteSource struct {
	marketMinuteSource
	ticks []Trade
	loads int
}

func (s *liveMinuteSource) tradePage(date string, _ protocol.Instrument, _ *protocol.InstrumentRules, start, count uint16) (*TradeResp, error) {
	s.loads++
	return &TradeResp{Date: date, Count: len(s.ticks), List: s.ticks}, nil
}

func TestMinuteTradesAcrossSourceMidnight(t *testing.T) {
	if !inMinuteTestProcess(t) {
		return
	}
	synctest.Test(t, func(t *testing.T) {
		// 纽约 10 月 9 日仍在交易，北京已跨日。
		time.Sleep(time.Date(2026, 10, 10, 0, 1, 0, 0, protocol.Location()).Sub(time.Now()))
		src := &liveMinuteSource{ticks: []Trade{{Time: "23:59:30"}, {Time: "00:00:15"}}}
		q := queries{source: src}
		err := protocol.MarketUS.Use(protocol.MinuteFunc(func(day *protocol.MinuteContext) error {
			for range 2 {
				ticks, err := day.Trades()
				if err != nil {
					return err
				}
				if len(ticks) != 2 || ticks[0].Time != "11:59:30" || ticks[1].Time != "12:00:15" {
					t.Fatalf("unexpected local trades: %+v", ticks)
				}
			}
			return nil
		}))
		if err != nil {
			t.Fatal(err)
		}
		_, err = q.GetKlineMinuteUntil("us.AAPL", func(Kline) bool { return true })
		if err != nil || src.loads != 1 || src.ticks[0].Time != "23:59:30" || src.ticks[1].Time != "00:00:15" {
			t.Fatal(err, src.loads, src.ticks)
		}
	})
}

func TestMinuteRegistrationSnapshot(t *testing.T) {
	if !inMinuteTestProcess(t) {
		return
	}
	const id = protocol.MarketSH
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

func enableTestAuction(t *testing.T) bool {
	t.Helper()
	if !inMinuteTestProcess(t) {
		return false
	}
	if err := protocol.MarketSZ.Use(protocol.SplitAuction); err != nil {
		t.Fatal(err)
	}
	return true
}

func TestMinuteKlinesUseBusinessFields(t *testing.T) {
	if !inMinuteTestProcess(t) {
		return
	}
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
