package tdx

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
	"github.com/injoyai/tdx/v2/protocol/market"
)

func TestHistoryTradeRequiresDailyKline(t *testing.T) {
	for _, extended := range []bool{false, true} {
		for _, wholeDay := range []bool{false, true} {
			for _, state := range []string{"missing", "older-date", "newer-date", "present", "error"} {
				name := map[bool]string{false: "standard", true: "extended"}[extended] + "/" + map[bool]string{false: "page", true: "day"}[wholeDay] + "/" + state
				t.Run(name, func(t *testing.T) {
					var daily, trades atomic.Int32
					c := respondingTestClient(t, extended, func(h, b []byte) []byte {
						typ := binary.LittleEndian.Uint16(h[10:])
						if typ == protocol.TypeKline || typ == protocol.TypeExBars {
							daily.Add(1)
							if state == "error" {
								return nil
							}
							day := uint32(20261009)
							if state == "older-date" {
								day = 20261008
							}
							if state == "newer-date" {
								day = 20261010
							}
							if extended {
								if binary.LittleEndian.Uint16(b[10:]) != 4 {
									t.Error("incorrect extended daily category")
								}
								if state == "missing" || binary.LittleEndian.Uint32(b[14:18]) != 0 {
									return make([]byte, 20)
								}
								return testExtendedBar(day)
							}
							if b[8] != protocol.TypeKlineDay {
								t.Error("incorrect standard daily category")
							}
							if state == "missing" || binary.LittleEndian.Uint16(b[12:14]) != 0 {
								return []byte{0, 0}
							}
							return completionStandardBars([]uint32{day}, nil, false)
						}
						trades.Add(1)
						if extended {
							r := make([]byte, 32)
							binary.LittleEndian.PutUint16(r[14:], 1)
							binary.LittleEndian.PutUint16(r[16:], 570)
							return r
						}
						return []byte{1, 0, 0, 0, 0, 0, 0x3a, 2, 0xa8, 0x0f, 1, 0, 0}
					})
					code := "sz.000001"
					if extended {
						code = "hk/stock.00700"
					}
					var r *TradeResp
					var err error
					if wholeDay {
						r, err = c.GetHistoryTradeDay("20261009", code)
					} else {
						r, err = c.GetHistoryTrade("20261009", code, 100, 1)
					}
					if state == "error" {
						if r != nil || err == nil || extended && !errors.Is(err, io.ErrUnexpectedEOF) || daily.Load() != 1 || trades.Load() != 0 {
							t.Fatal("daily error must prevent trade request", r, err, trades.Load())
						}
						return
					}
					want := 0
					if state == "present" {
						want = 1
					}
					wantDaily := int32(1)
					if state == "newer-date" {
						wantDaily = 2 // 读到空页才确认没有更早的日线。
					}
					instrument, _ := protocol.ParseInstrument(code)
					if err != nil || r == nil || r.Count != want || len(r.List) != want || r.Date != "20261009" || r.Instrument != instrument || daily.Load() != wantDaily || trades.Load() != int32(want) {
						t.Fatal("daily guard failed", r, err, daily.Load(), trades.Load())
					}
				})
			}
		}
	}
}

func TestHistoryTradeDailyPagination(t *testing.T) {
	var daily, trades atomic.Int32
	c := respondingTestClient(t, false, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeKline {
			daily.Add(1)
			if binary.LittleEndian.Uint16(b[12:]) == 0 {
				days := make([]uint32, binary.LittleEndian.Uint16(b[14:16]))
				for j := range days {
					days[j] = 20261010
				}
				return completionStandardBars(days, nil, false)
			}
			return completionStandardBars([]uint32{20261008, 20261009}, nil, false)
		}
		trades.Add(1)
		return []byte{1, 0, 0, 0, 0, 0, 0x3a, 2, 0xa8, 0x0f, 1, 0, 0}
	})
	r, err := c.GetHistoryTradeDay("20261009", "sz.000001")
	if err != nil || r.Count != 1 || daily.Load() != 2 || trades.Load() != 1 {
		t.Fatal("daily pagination missed requested date", r, err, daily.Load(), trades.Load())
	}
}

func TestTradePaginationOverflow(t *testing.T) {
	for _, historical := range []bool{false, true} {
		t.Run(map[bool]string{false: "current", true: "historical"}[historical], func(t *testing.T) {
			var previous uint16
			c := respondingTestClient(t, false, func(h []byte, b []byte) []byte {
				if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeKline {
					return completionStandardBars([]uint32{20250102}, nil, false)
				}
				pos := 8
				if historical {
					pos = 12
				}
				start := binary.LittleEndian.Uint16(b[pos : pos+2])
				count := binary.LittleEndian.Uint16(b[pos+2 : pos+4])
				if start < previous {
					t.Error("pagination wrapped", previous, start)
				}
				previous = start
				out := protocol.Bytes(count)
				if historical {
					out = append(out, 0, 0, 0, 0)
				}
				for i := uint16(0); i < count; i++ {
					out = append(out, 0x3a, 2, 0xa8, 0x0f, 1, 0, 0)
					if !historical {
						out = append(out, 0)
					}
				}
				return out
			})
			var r *TradeResp
			var err error
			if historical {
				r, err = c.GetHistoryTradeDay("20250102", "sz.000001")
			} else {
				r, err = c.GetTradeAll("sz.000001")
			}
			if err == nil || !strings.Contains(err.Error(), "uint16") || r != nil {
				t.Fatal("expected pagination limit error", r, err)
			}
		})
	}
}

func TestOtherPaginationLimits(t *testing.T) {
	for _, mode := range []string{"code", "stock", "index", "until", "extended"} {
		t.Run(mode, func(t *testing.T) {
			c := respondingTestClient(t, mode == "extended", func(h, b []byte) []byte {
				if mode == "extended" {
					sample := testExtendedBar(20250102)
					out := append([]byte(nil), sample[:20]...)
					count := binary.LittleEndian.Uint16(b[18:20])
					binary.LittleEndian.PutUint16(out[18:], count)
					for j := uint16(0); j < count; j++ {
						out = append(out, sample[20:]...)
					}
					return out
				}
				if binary.LittleEndian.Uint16(h[10:12]) == protocol.TypeCode {
					return append(protocol.Bytes(uint16(1000)), make([]byte, 1000*29)...)
				}
				record := make([]byte, 16)
				binary.LittleEndian.PutUint32(record, 20250102)
				if mode == "index" {
					record = append(record, 0, 0, 0, 0)
				}
				count := binary.LittleEndian.Uint16(b[14:16])
				out := protocol.Bytes(count)
				latest := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
				start := int(binary.LittleEndian.Uint16(b[12:14]))
				for i := uint16(0); i < count; i++ {
					if mode == "until" {
						y, m, d := latest.AddDate(0, 0, int(i)-int(count)-start).Date()
						binary.LittleEndian.PutUint32(record, uint32(y*10000+int(m)*100+d))
					}
					out = append(out, record...)
				}
				return out
			})
			var err error
			switch mode {
			case "extended":
				_, err = c.GetKlineAll(protocol.TypeKlineDay, "hk/stock.00700")
			case "code":
				_, err = c.GetCodeAll(protocol.ExchangeSZ)
			case "index":
				_, err = c.GetKlineAll(protocol.TypeKlineDay, "sh.000001")
			case "stock":
				_, err = c.GetKlineAll(protocol.TypeKlineDay, "sz.000001")
			case "until":
				seen := 0
				r, e := c.GetKlineUntil(protocol.TypeKlineDay, "sz.000001", func(Kline) bool {
					seen++
					return seen == 65535
				})
				if e != nil || r.Count != 65535 || len(r.List) != 65535 {
					t.Fatal("valid boundary stop failed", e)
				}
				return
			}
			if mode == "extended" {
				if err == nil || !strings.Contains(err.Error(), "连续重复页") {
					t.Fatal("expected repeated extended page error", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "uint16") {
				t.Fatal("expected pagination limit error", err)
			}
		})
	}
}

func completionStandardBars(days []uint32, minutes []uint16, index bool) []byte {
	b := protocol.Bytes(uint16(len(days)))
	for j, day := range days {
		if minutes == nil {
			b = append(b, protocol.Bytes(day)...)
		} else {
			year, month, date := int(day)/10000, int(day)/100%100, int(day)%100
			b = append(b, protocol.Bytes(uint16((year-2004)*2048+month*100+date))...)
			b = append(b, protocol.Bytes(minutes[j])...)
		}
		if j == 0 {
			b = append(b, 0x90, 0x9c, 1)
		} else {
			b = append(b, 0)
		}
		b = append(b, 0, 0, 0)
		b = append(b, protocol.Bytes(math.Float32bits(100))...)
		b = append(b, protocol.Bytes(math.Float32bits(1000))...)
		if index {
			b = append(b, 3, 0, 2, 0)
		}
	}
	return b
}

func completionStandardBar(day uint32, minute uint16, quantity, amount float32) []byte {
	b := protocol.Bytes(uint16(1))
	year, month, date := int(day)/10000, int(day)/100%100, int(day)%100
	b = append(b, protocol.Bytes(uint16((year-2004)*2048+month*100+date))...)
	b = append(b, protocol.Bytes(minute)...)
	b = append(b, 0x90, 0x9c, 1)
	b = append(b, 0, 0, 0)
	b = append(b, protocol.Bytes(math.Float32bits(quantity))...)
	b = append(b, protocol.Bytes(math.Float32bits(amount))...)
	return b
}

func TestStandardMinuteLunchCorrection(t *testing.T) {
	const day = 20250106
	const date = "2025-01-06 "
	c := respondingTestClient(t, false, func(_, b []byte) []byte {
		switch binary.LittleEndian.Uint16(b[12:]) {
		case 0:
			return completionStandardBars([]uint32{day, day}, []uint16{780, 781}, false)
		case 2:
			// 重叠页中的 13:00 参与原始时间去重，保留新页版本。
			return completionStandardBars([]uint32{day, day}, []uint16{689, 780}, false)
		default:
			return []byte{0, 0}
		}
	})
	check := func(r *KlineResp, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if r.Count != 3 || len(r.List) != 3 {
			t.Fatalf("unexpected lunch bars: %+v", r)
		}
		for j, clock := range []string{"11:29", "11:30", "13:01"} {
			k := r.List[j]
			if k.Time != date+clock || k.Standard == nil || protocol.KlineTime(k.Standard.Time, r.Category) != k.Time {
				t.Fatalf("bar %d: %+v", j, k)
			}
		}
	}
	const code = "sz.000001"
	check(c.GetKlineMinuteAll(code))
	check(c.GetKlineRange(code, "20250106", "20250106"))
	var raw Kline
	check(c.GetKlineMinuteUntil(code, func(k Kline) bool {
		if k.Time == date+"13:00" {
			raw = k
		}
		return k.Time == date+"11:29"
	}))
	if raw.Standard == nil || protocol.KlineTime(raw.Standard.Time, protocol.TypeKlineMinute) != raw.Time {
		t.Fatalf("stop lost original timestamp: %+v", raw)
	}
	r, err := c.GetKlineMinuteUntil(code, func(k Kline) bool { return k.Time == date+"13:00" })
	if err != nil || r.Count != 2 || r.List[0].Time != date+"13:00" {
		t.Fatalf("stop boundary: %+v %v", r, err)
	}
}

func TestStandardMinuteLunchThroughClose(t *testing.T) {
	const day = 20250106
	days, minutes := []uint32{day}, []uint16{689}
	for m := uint16(780); m <= 900; m++ {
		days, minutes = append(days, day), append(minutes, m)
	}
	c := respondingTestClient(t, false, func(_, b []byte) []byte {
		if binary.LittleEndian.Uint16(b[12:]) != 0 {
			return []byte{0, 0}
		}
		return completionStandardBars(days, minutes, false)
	})
	const code = "sh.600000"
	page, err := c.GetKlineMinute(code, 0, 122)
	if err != nil || page.List[1].Time != "2025-01-06 13:00" {
		t.Fatal(page, err)
	}
	r, err := c.GetKlineMinuteAll(code)
	if err != nil || r.Count != 122 || r.List[1].Time != "2025-01-06 11:30" || r.List[121].Time != "2025-01-06 15:00" {
		t.Fatal(r, err)
	}
}

func TestStandardMinuteLunchAcrossPages(t *testing.T) {
	// 旧解码器只改写运行日的 13:00。两页用不同成交额标记，核对去重后保留的记录。
	now := time.Now().In(protocol.Location())
	day := uint32(now.Year()*10000 + int(now.Month())*100 + now.Day())
	date := now.Format(time.DateOnly)
	c := respondingTestClient(t, false, func(_, b []byte) []byte {
		switch binary.LittleEndian.Uint16(b[12:]) {
		case 0:
			return completionStandardBars([]uint32{day, day}, []uint16{780, 781}, false)
		case 2:
			return completionStandardBar(day, 690, 100, 500)
		default:
			return []byte{0, 0}
		}
	})
	want := []string{date + " 11:30", date + " 13:00", date + " 13:01"}
	check := func(r *KlineResp, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if r.Count != 3 || len(r.List) != 3 {
			t.Fatalf("lost lunch bar: %+v", r.List)
		}
		for j, k := range r.List {
			if k.Time != want[j] || k.Standard == nil || protocol.KlineTime(k.Standard.Time, r.Category) != want[j] ||
				k.Amount == nil || *k.Amount != []float64{500, 1000, 1000}[j] {
				t.Fatalf("bar %d: %+v", j, k)
			}
		}
	}
	check(c.GetKlineMinuteAll("sz.000001"))
	var seen []string
	check(c.GetKlineMinuteUntil("sz.000001", func(k Kline) bool {
		seen = append(seen, k.Time)
		return k.Time == want[0]
	}))
	slices.Reverse(want)
	if !slices.Equal(seen, want) {
		t.Fatalf("stop saw %v, want %v", seen, want)
	}
}

func TestMinuteKlinesUseBusinessFields(t *testing.T) {
	c := respondingTestClient(t, false, func(_, _ []byte) []byte {
		return completionStandardBars([]uint32{20261009, 20261009}, []uint16{571, 573}, false)
	})
	r, err := c.GetKlineMinuteUntil("sh.600000", func(k Kline) bool { return k.Time == "2026-10-09 09:31" })
	if err != nil || r.Count != 2 {
		t.Fatal(r, err)
	}
	amount := 2200.0
	r.List[0] = Kline{Time: "2026-10-09 09:32", Open: 11, High: 12, Low: 10, Close: 11, Volume: 200, Amount: &amount, Standard: r.List[0].Standard}
	ks, err := r.Klines()
	if err != nil || len(ks) != 2 {
		t.Fatal(ks, err)
	}
	first := ks[0]
	if first.Time.Format(protocol.TimeLayout) != "2026-10-09 09:32" || first.Open != 11 || first.High != 12 ||
		first.Low != 10 || first.Close != 11 || first.Volume != 200 || first.Amount != 2200 || ks[:1].VWAP() != 11 || ks[1].Last != 11 {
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

func TestMinuteVolumeKeepsRemainder(t *testing.T) {
	c := respondingTestClient(t, false, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeKline {
			if binary.LittleEndian.Uint16(b[12:14]) != 0 {
				return []byte{0, 0}
			}
			if b[8] == protocol.TypeKlineDay {
				return testStandardBar(false)
			}
			return completionStandardBar(20261009, 572, 150, 1500)
		}
		return []byte{1, 0, 0, 0, 0, 0, 0x35, 2, 0xa8, 0x0f, 1, 0, 0}
	})
	normal, err := c.GetKlineUntil(protocol.TypeKlineMinute, "sz.000001", func(Kline) bool { return false })
	if err != nil || len(normal.List) != 1 {
		t.Fatal("normal minute", normal, err)
	}
	minute, err := c.GetKlineMinuteUntil("sz.000001", func(Kline) bool { return false })
	if err != nil || len(minute.List) != 1 {
		t.Fatal("minute shortcut", minute, err)
	}
	for _, r := range []*KlineResp{normal, minute} {
		k := r.List[0]
		if k.Time != "2026-10-09 09:32" || k.Volume != 150 || k.Amount == nil || *k.Amount != 1500 {
			t.Fatalf("minute volume truncated: %s %d %v", k.Time, k.Volume, k.Amount)
		}
		ks, err := r.Klines()
		if err != nil || ks[0].Volume != 150 || ks.VWAP() != 10 || k.Standard.Volume != 150 {
			t.Fatal("分钟零股或原始协议量错误", ks, err)
		}
	}
}

func splitFirstMinute(t *testing.T, c CommonClient, r *KlineResp, err error) *KlineResp {
	t.Helper()
	if err != nil || r.Count != 1 || len(r.List) != 1 {
		t.Fatal("expected one native minute", r, err)
	}
	first := r.List[0]
	date, _, _ := strings.Cut(first.Time, " ")
	trades, err := c.GetHistoryTradeDay(strings.ReplaceAll(date, "-", ""), r.Instrument.QueryCode())
	if err != nil {
		t.Fatal(err)
	}
	auction, rest, err := SplitAuction(r.Instrument, first, trades.List)
	if err != nil {
		t.Fatal(err)
	}
	return &KlineResp{Instrument: r.Instrument, Category: r.Category, Count: 2, List: []Kline{auction, rest}}
}

func TestMinute241AuctionConservesVolume(t *testing.T) {
	c := respondingTestClient(t, false, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeKline {
			if binary.LittleEndian.Uint16(b[12:14]) != 0 {
				return []byte{0, 0}
			}
			if b[8] == protocol.TypeKlineDay {
				return testStandardBar(false)
			}
			return completionStandardBar(20261009, 571, 250, 2500)
		}
		return []byte{1, 0, 0, 0, 0, 0, 0x35, 2, 0xa8, 0x0f, 1, 0, 0} // 历史9:25成交1手、10元。
	})
	const code = "sz.000001"
	const first = "2026-10-09 09:31"
	raw, err := c.GetKlineUntil(protocol.TypeKlineMinute, code, func(Kline) bool { return true })
	if err != nil || raw.Count != 1 || raw.List[0].Time != first || raw.List[0].Volume != 250 {
		t.Fatal("generic query must preserve the first minute", raw, err)
	}
	var seen []string
	r, err := c.GetKlineMinuteUntil(code, func(k Kline) bool {
		seen = append(seen, k.Time)
		return k.Time == first
	})
	if !slices.Equal(seen, []string{first}) {
		t.Fatal("stop must see only the native minute", seen)
	}
	r = splitFirstMinute(t, c, r, err)
	if r.List[0].Time != "2026-10-09 09:30" || r.List[0].Volume != 100 || r.List[0].Amount == nil || *r.List[0].Amount != 1000 {
		t.Fatal("auction volume changed", r.List[0])
	}
	if r.List[1].Time != first || r.List[1].Volume != 150 || r.List[1].Amount == nil || *r.List[1].Amount != 1500 {
		t.Fatal("first minute remainder changed", r.List[1])
	}
	if r.List[0].Volume+r.List[1].Volume != 250 || *r.List[0].Amount+*r.List[1].Amount != 2500 {
		t.Fatal("auction total not conserved", r)
	}
}

// TestMinute241WithoutAuction 固定无竞价成交时仍生成 09:30 记录，
// 且拆分不修改 stop 回调已保存的首分钟记录。
func TestMinute241WithoutAuction(t *testing.T) {
	c := respondingTestClient(t, false, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeKline {
			if binary.LittleEndian.Uint16(b[12:14]) != 0 {
				return []byte{0, 0}
			}
			if b[8] == protocol.TypeKlineDay {
				return testStandardBar(false)
			}
			return completionStandardBar(20261009, 571, 250, 2500)
		}
		return []byte{0, 0, 0, 0, 0, 0} // 无竞价成交
	})
	var held Kline
	var saved protocol.Kline
	r, err := c.GetKlineMinuteUntil("sz.000001", func(k Kline) bool {
		if strings.HasSuffix(k.Time, " 09:31") {
			held, saved = k, *k.Standard
		}
		return false
	})
	r = splitFirstMinute(t, c, r, err)
	bar, rest := r.List[0], r.List[1]
	if bar.Time != "2026-10-09 09:30" || bar.Volume != 0 || bar.Amount == nil || *bar.Amount != 0 {
		t.Fatal("empty auction bar changed", bar)
	}
	if rest.Time != "2026-10-09 09:31" || rest.Volume != 250 || rest.Amount == nil || *rest.Amount != 2500 {
		t.Fatal("first minute changed without auction", rest)
	}
	if held.Standard == nil || *held.Standard != saved || held.Volume != 250 {
		t.Fatal("split mutated the record saved by stop", held)
	}
	raw, err := r.StandardResponse()
	if err != nil {
		t.Fatal(err)
	}
	if k := protocol.Klines(raw.List).Merge(2)[0]; k.Open != 10 || k.Low != 10 || k.Close != 10 || k.Amount != 2500 {
		t.Fatalf("空竞价不应参与四价计算: %+v", k)
	}
}

func TestMinute241KeepsAuctionWhenItExceedsNativeVolume(t *testing.T) {
	c := respondingTestClient(t, false, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeKline {
			if binary.LittleEndian.Uint16(b[12:14]) != 0 {
				return []byte{0, 0}
			}
			if b[8] == protocol.TypeKlineDay {
				return testStandardBar(false)
			}
			return completionStandardBar(20261009, 571, 50, 500)
		}
		return []byte{1, 0, 0, 0, 0, 0, 0x35, 2, 0xa8, 0x0f, 1, 0, 0} // 历史9:25成交1手、10元。
	})
	var held Kline
	var saved protocol.Kline
	r, err := c.GetKlineMinuteUntil("sz.000001", func(k Kline) bool {
		if strings.HasSuffix(k.Time, " 09:31") {
			held, saved = k, *k.Standard
		}
		return false
	})
	r = splitFirstMinute(t, c, r, err)
	bar, rest := r.List[0], r.List[1]
	if bar.Volume != 100 || bar.Amount == nil || *bar.Amount != 1000 || bar.Standard.Volume != 100 {
		t.Fatal("首分钟量额不足时仍应保留竞价分笔", bar)
	}
	if rest.Volume != 0 || rest.Amount == nil || *rest.Amount != 0 || rest.Standard.Volume != 0 || rest.Standard.Amount != 0 {
		t.Fatal("连续成交余额不能为负", rest)
	}
	if held.Standard == nil || *held.Standard != saved || held.Volume != 50 || held.Amount == nil || *held.Amount != 500 {
		t.Fatal("split mutated the record saved by stop", held)
	}
}

func splitTestAuction(t *testing.T, v Kline, trades []Trade) (Kline, Kline) {
	t.Helper()
	i, err := protocol.ParseInstrument("sz.000001")
	if err != nil {
		t.Fatal(err)
	}
	auction, rest, err := SplitAuction(i, v, trades)
	if err != nil {
		t.Fatal(err)
	}
	return auction, rest
}

func TestMinute241StandardVolumeAlreadyNormalized(t *testing.T) {
	for _, tc := range []struct {
		minuteScale, tradeScale, auction int64
	}{
		{10, 100, 100},
		{100, 1, 100},
		{100, 1, 150}, // 竞价有不足一个分钟量单位的余数
	} {
		rules := protocol.StockRules()
		rules.Minute.VolumeScale, rules.Trade.VolumeScale = tc.minuteScale, tc.tradeScale
		price, amount := 10.0, 2000.0
		first := Kline{
			Time: "2026-11-20 09:31", Open: price, High: price, Low: price, Close: price,
			Volume: 200, Amount: &amount, Standard: &protocol.Kline{Volume: 200},
		}
		i := protocol.Instrument{Exchange: protocol.ExchangeSH, Code: "600000"}
		rule, err := market.NewAuctionRule(i.Exchange, rules)
		if err != nil {
			t.Fatal(err)
		}
		trades := []Trade{{
			Date: "20261120", Time: "09:25:00", Price: &price, Volume: tc.auction,
			Standard: &protocol.Trade{Volume: tc.auction},
		}}
		auction, rest := splitAuction(rule, rule.Start(first.Time), first, trades)
		if auction.Volume != tc.auction || rest.Volume != 200-tc.auction {
			t.Fatal("unexpected auction split", auction, rest)
		}
		resp := KlineResp{Instrument: i, List: []Kline{auction, rest}}
		raw, err := resp.StandardResponse()
		if err != nil {
			t.Fatal(err)
		}
		want := tc.auction
		if a, b := raw.List[0].Volume, raw.List[1].Volume; a != want || a+b != first.Standard.Volume {
			t.Errorf("%+v: got %d + %d, want %d + %d", tc, a, b, want, first.Standard.Volume-want)
		}
	}
}

func TestMinute241CorrectedVolumeExceedsRaw(t *testing.T) {
	rules := protocol.StockRules()
	rules.Minute.VolumeScale, rules.Trade.VolumeScale = 10, 100
	price, amount := 10.0, 500.0
	raw := protocol.Kline{Last: 9, Open: price, High: price, Low: price, Close: price, Volume: 5, Amount: amount,
		Time: time.Date(2026, 11, 20, 9, 31, 0, 0, protocol.Location())}
	first := Kline{
		Time: "2026-11-20 09:31", Open: price, High: price, Low: price, Close: price, Volume: 50, Amount: &amount,
		Standard: &raw,
	}
	saved := raw
	i := protocol.Instrument{Exchange: protocol.ExchangeSH, Code: "600000"}
	rule, err := market.NewAuctionRule(i.Exchange, rules)
	if err != nil {
		t.Fatal(err)
	}
	corrected := 1000.0
	first.Volume, first.Amount = 100, &corrected
	trades := []Trade{{Date: "20261120", Time: "09:25:00", Price: &price, Volume: 100, Standard: &protocol.Trade{Volume: 100}}}
	auction, rest := splitAuction(rule, rule.Start(first.Time), first, trades)
	if auction.Volume != 100 || *auction.Amount != 1000 || auction.Standard.Volume != 100 ||
		rest.Volume != 0 || *rest.Amount != 0 || rest.Standard.Volume != 0 || raw != saved || amount != 500 {
		t.Fatalf("原始量不足不应阻止按业务量拆分或改变输入: %+v %+v", auction, rest)
	}
	r := KlineResp{Instrument: i, Category: protocol.TypeKlineMinute, List: []Kline{auction, rest}}
	ks, err := r.Klines()
	if err != nil || ks[0].Last != 9 || ks[1].Last != 10 || ks.Merge(2)[0].Open != 10 {
		t.Fatalf("应保留前收并以竞价收盘价衔接连续成交: %v %v", ks, err)
	}
	r.List[0].Open, r.List[0].High, r.List[0].Low, r.List[0].Close = 8, 8, 8, 8
	ks, err = r.Klines()
	if err != nil || ks[1].Last != 8 || ks.Merge(2)[0].Open != 8 || auction.Standard.Close != 10 {
		t.Fatalf("业务价格修正应参与合并，协议竞价保持不变: %v %v", ks, err)
	}
}

func TestMinute241AuctionOrder(t *testing.T) {
	price, amount := 10.0, 2000.0
	first := Kline{
		Time: "2026-10-09 09:31", Open: price, High: price, Low: price, Close: price,
		Volume: 200, Amount: &amount, Standard: &protocol.Kline{Volume: 200, Amount: amount, Order: 11},
	}
	trades := []Trade{
		{Time: "09:24:59", Price: &price, Volume: 100, Standard: &protocol.Trade{Number: 3}},
		{Time: "09:25:00", Price: &price, Volume: 100, Standard: &protocol.Trade{Number: 7}},
		{Time: "09:30:00", Price: &price, Volume: 100, Standard: &protocol.Trade{Number: 4}},
	}
	auction, rest := splitTestAuction(t, first, trades)
	if auction.Standard.Order != 7 || rest.Standard.Order != 4 || first.Standard.Order != 11 {
		t.Fatalf("竞价、连续成交、原生单数 = %d, %d, %d", auction.Standard.Order, rest.Standard.Order, first.Standard.Order)
	}
	trades[1].Standard = nil
	auction, rest = splitTestAuction(t, first, trades)
	if auction.Volume != 100 || auction.Standard.Order != 0 || rest.Standard.Order != 11 {
		t.Fatal("竞价单数缺失时不能借用其他分笔的单数", auction.Standard, rest.Standard)
	}
}

func TestMinute241RebuildsContinuousPricesFromTrades(t *testing.T) {
	amount, auctionPrice, first, last := 3000.0, 9.0, 10.0, 11.0
	original := Kline{
		Time: "2026-10-09 09:31", Open: 9, High: 11, Low: 9, Close: 11, Volume: 300, Amount: &amount,
		Standard: &protocol.Kline{Open: 9, High: 11, Low: 9, Close: 11, Volume: 300, Amount: 3000},
	}
	trades := []Trade{
		{Time: "09:25:00", Price: &auctionPrice, Volume: 100, Standard: &protocol.Trade{Time: "09:25", Volume: 100}},
		{Time: "09:30:00", Price: &first, Volume: 100},
		{Time: "09:30:00", Price: &last, Volume: 100},
	}
	auction, rest := splitTestAuction(t, original, trades)
	if auction.Time != "2026-10-09 09:30" || auction.Open != 9 || auction.Volume != 100 || rest.Open != 10 || rest.Low != 10 ||
		rest.High != 11 || rest.Close != 11 || rest.Volume != 200 || *rest.Amount != 2100 ||
		rest.Standard.Open != 10 || rest.Standard.Low != 10 {
		t.Fatal(auction, rest)
	}
	auction, rest = splitTestAuction(t, original, trades[:2])
	if auction.Volume != 100 || rest.Volume != 200 || *rest.Amount != 2100 ||
		rest.Open != 10 || rest.High != 11 || rest.Low != 10 || rest.Close != 11 {
		t.Fatal("连续分笔不足时仍应拆分并保留原生收盘价和竞价以外的极值", auction, rest)
	}

	mismatchedAmount := 2800.0
	original.Amount = &mismatchedAmount
	original.Standard.Amount = mismatchedAmount
	saved := *original.Standard
	auction, rest = splitTestAuction(t, original, trades)
	if auction.Volume != 100 || *auction.Amount != 900 || rest.Volume != 200 || *rest.Amount != 1900 ||
		rest.Standard.Amount != 1900 || *original.Standard != saved {
		t.Fatal("应从原生成交额扣除竞价金额且保持输入不变", auction, rest)
	}
}

func TestSplitAuctionUsesExplicitAmount(t *testing.T) {
	price, amount, total := 10.0, 999.0, 2100.0
	first := Kline{Time: "2026-10-09 09:31", Open: 10, High: 11, Low: 10, Close: 11, Volume: 200, Amount: &total}
	trades := []Trade{{
		Time: "09:25:00", Price: &price, Volume: 100, Amount: &amount,
		Standard: &protocol.Trade{Time: "09:25", Price: price, Volume: 100, Amount: 1000},
	}}
	auction, rest := splitTestAuction(t, first, trades)
	if *auction.Amount != 999 || *rest.Amount != 1101 {
		t.Fatalf("竞价金额 %g，连续成交金额 %g", *auction.Amount, *rest.Amount)
	}
}

func TestMinute241MatchesNativeAmountPrecision(t *testing.T) {
	price := 10.123
	for _, totalVolume := range []int64{100, 200} {
		wireAmount := float64(float32(price * float64(totalVolume)))
		original := Kline{
			Time: "2026-10-09 09:31", Open: price, High: price, Low: price, Close: price,
			Volume: totalVolume, Amount: &wireAmount,
			Standard: &protocol.Kline{Volume: totalVolume, Amount: wireAmount},
		}
		trades := []Trade{{Time: "09:25:00", Price: &price, Volume: 100, Standard: &protocol.Trade{Volume: 100}}}
		auction, rest := splitTestAuction(t, original, trades)
		if auction.Volume != 100 || rest.Volume != totalVolume-100 || *auction.Amount+*rest.Amount != wireAmount {
			t.Fatalf("原生成交额精度下应拆分且量额守恒，原生量 %d: %+v %+v", totalVolume, auction, rest)
		}
		if rest.Volume == 0 && (*rest.Amount != 0 || rest.Standard.Amount != 0) {
			t.Fatal("仅有竞价成交时 09:31 金额应为零", rest)
		}
	}

	auctionPrice, tradePrice := 10.123, 10.124
	amount := float64(float32(2024.7))
	first := Kline{
		Time: "2026-10-09 09:31", Open: auctionPrice, High: tradePrice, Low: auctionPrice, Close: tradePrice,
		Volume: 200, Amount: &amount, Standard: &protocol.Kline{Volume: 200, Amount: amount},
	}
	auction, rest := splitTestAuction(t, first, []Trade{
		{Time: "09:25:00", Price: &auctionPrice, Volume: 100},
		{Time: "09:30:00", Price: &tradePrice, Volume: 100},
	})
	if auction.Volume != 100 || rest.Volume != 100 || rest.Open != tradePrice ||
		*auction.Amount+*rest.Amount != amount || rest.Standard.Amount != *rest.Amount {
		t.Fatalf("只舍入原生总额的 ETF 首分钟应能拆分: %+v %+v", auction, rest)
	}

	price = 1561.23
	const auctionVolume, totalVolume = 1_000_000, 1_000_100
	wireAmount := float64(float32(price * totalVolume))
	original := Kline{
		Time: "2026-10-09 09:31", Open: price, High: price, Low: price, Close: price,
		Volume: totalVolume, Amount: &wireAmount,
	}
	trades := []Trade{{Time: "09:25:00", Price: &price, Volume: auctionVolume}}
	auction, rest = splitTestAuction(t, original, trades)
	if auction.Volume != auctionVolume || rest.Volume != totalVolume-auctionVolume ||
		*rest.Amount != price*(totalVolume-auctionVolume) || *auction.Amount+*rest.Amount != wireAmount {
		t.Fatal("总额舍入应留在金额较大的一侧，保留小额连续成交", auction, rest)
	}
}

func TestMinute241RoundsExactAmountAtFloat32Midpoint(t *testing.T) {
	const auctionShares, continuousShares = 41700, 1600600
	const exactAmount = (1005*auctionShares + 1022*continuousShares) / 100
	t.Run("matching", func(t *testing.T) {
		checkMinute241Midpoint(t, float32(exactAmount), auctionShares, continuousShares, 10.22, 419085)
	})
	t.Run("mismatch", func(t *testing.T) {
		checkMinute241Midpoint(t, float32(exactAmount)+2, auctionShares, continuousShares, 10.22, 419085)
	})
}

func checkMinute241Midpoint(t *testing.T, wireAmount float32, auctionShares, continuousShares int64, open, auctionAmount float64) {
	t.Helper()
	client := respondingTestClient(t, false, func(header, body []byte) []byte {
		if binary.LittleEndian.Uint16(header[10:]) != protocol.TypeKline {
			return []byte{2, 0, 0, 0, 0, 0, 0x35, 2, 0xad, 0x0f, 0xa1, 6, 0, 0, 0x3a, 2, 17, 0x86, 0xfa, 1, 0, 0}
		}
		if body[8] == protocol.TypeKlineDay {
			return completionStandardBars([]uint32{20260105}, nil, false)
		}
		if binary.LittleEndian.Uint16(body[12:14]) != 0 {
			return []byte{0, 0}
		}
		native := completionStandardBar(20260105, 571, 1642300, wireAmount)
		prices := append(native[:6:6], 0x82, 0x9d, 1, 0xaa, 2, 0xaa, 2, 0)
		return append(prices, native[len(native)-8:]...)
	})
	resp, err := client.GetKlineMinuteUntil("sz.000001", func(Kline) bool { return false })
	resp = splitFirstMinute(t, client, resp, err)
	auction, rest := resp.List[0], resp.List[1]
	t.Logf("%s: %d 股 / %.6f 元；%s: 开盘 %.2f，%d 股 / %.6f 元", auction.Time, auction.Volume, *auction.Amount, rest.Time, rest.Open, rest.Volume, *rest.Amount)
	if auction.Volume != auctionShares || rest.Volume != continuousShares || rest.Open != open ||
		*auction.Amount != auctionAmount || *auction.Amount+*rest.Amount != float64(wireAmount) {
		t.Fatal("原生金额精度差异不能阻止拆分，拆分后应保留总额", auction, rest)
	}
}

func completionRange() []byte {
	b := make([]byte, 14+32)
	binary.LittleEndian.PutUint16(b[12:], 1)
	binary.LittleEndian.PutUint16(b[14:], uint16((2026-2004)*2048+1000+9))
	binary.LittleEndian.PutUint16(b[16:], 571)
	for p := 18; p < 34; p += 4 {
		binary.LittleEndian.PutUint32(b[p:], math.Float32bits(10))
	}
	binary.LittleEndian.PutUint32(b[34:], math.Float32bits(456000))
	binary.LittleEndian.PutUint32(b[38:], 456)
	binary.LittleEndian.PutUint32(b[42:], math.Float32bits(9))
	return b
}

func TestExtendedKlineRangeContinuesAtBoundary(t *testing.T) {
	type minute struct {
		date  uint32
		clock uint16
		close float32
	}
	type reply struct {
		from, to uint32
		bars     []minute
		fail     bool
	}
	early := minute{20160115, 13*60 + 41, 10}
	before := minute{20160121, 10*60 + 39, 10}
	boundary := minute{20160121, 10*60 + 40, 11}
	retained := minute{20160121, 10*60 + 40, 12}
	later := minute{20160121, 10*60 + 41, 13}
	last := minute{20160122, 9*60 + 31, 14}
	for _, tc := range []struct {
		name    string
		replies []reply
		want    []string
		closes  []float64
		wantErr string
	}{
		{
			name: "tail ends inside day",
			replies: []reply{
				{from: 20160115, to: 20160122, bars: []minute{early, boundary}},
				{from: 20160115, to: 20160115, bars: []minute{early}},
				{from: 20160121, to: 20160122, bars: []minute{retained, later, last}},
				{from: 20160121, to: 20160121, bars: []minute{later, retained}},
				{from: 20160122, to: 20160122, bars: []minute{last}},
			},
			want:   []string{"2016-01-15 13:41", "2016-01-21 10:40", "2016-01-21 10:41", "2016-01-22 09:31"},
			closes: []float64{10, 12, 13, 14},
		},
		{
			name: "head starts inside day",
			replies: []reply{
				{from: 20160115, to: 20160122, bars: []minute{later, last}},
				{from: 20160115, to: 20160121, bars: []minute{early, retained, later}},
				{from: 20160115, to: 20160115, bars: []minute{early}},
				{from: 20160121, to: 20160121, bars: []minute{retained, later}},
				{from: 20160122, to: 20160122, bars: []minute{last}},
			},
			want:   []string{"2016-01-15 13:41", "2016-01-21 10:40", "2016-01-21 10:41", "2016-01-22 09:31"},
			closes: []float64{10, 12, 13, 14},
		},
		{
			name: "single returned date and empty intervals",
			replies: []reply{
				{from: 20160115, to: 20160122, bars: []minute{boundary}},
				{from: 20160115, to: 20160120},
				{from: 20160121, to: 20160121, bars: []minute{retained, later}},
				{from: 20160122, to: 20160122},
			},
			want:   []string{"2016-01-21 10:40", "2016-01-21 10:41"},
			closes: []float64{12, 13},
		},
		{
			name: "continuation fails",
			replies: []reply{
				{from: 20160115, to: 20160122, bars: []minute{early, boundary}},
				{from: 20160115, to: 20160115, bars: []minute{early}},
				{from: 20160121, to: 20160122, fail: true},
			},
			wantErr: io.ErrUnexpectedEOF.Error(),
		},
		{
			name: "empty continuation retries known boundary day",
			replies: []reply{
				{from: 20160115, to: 20160122, bars: []minute{early, boundary}},
				{from: 20160115, to: 20160115, bars: []minute{early}},
				{from: 20160121, to: 20160122},
				{from: 20160121, to: 20160121, bars: []minute{retained, later}},
				{from: 20160122, to: 20160122, bars: []minute{last}},
			},
			want:   []string{"2016-01-15 13:41", "2016-01-21 10:40", "2016-01-21 10:41", "2016-01-22 09:31"},
			closes: []float64{10, 12, 13, 14},
		},
		{
			name: "known boundary day also empty",
			replies: []reply{
				{from: 20160115, to: 20160122, bars: []minute{early, boundary}},
				{from: 20160115, to: 20160115, bars: []minute{early}},
				{from: 20160121, to: 20160122},
				{from: 20160121, to: 20160121},
			},
			wantErr: "2016-01-21 单日复核返回空响应",
		},
		{
			name: "nonempty boundary day misses a known minute",
			replies: []reply{
				{from: 20160115, to: 20160122, bars: []minute{early, boundary}},
				{from: 20160115, to: 20160115, bars: []minute{early}},
				{from: 20160121, to: 20160122, bars: []minute{later, last}},
				{from: 20160121, to: 20160121, bars: []minute{before, later}},
			},
			wantErr: "单日复核缺少已读取的分钟 2016-01-21 10:40",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			c := respondingTestClient(t, true, func(h, b []byte) []byte {
				n := int(requests.Add(1)) - 1
				from := binary.LittleEndian.Uint32(b[12:16])
				to := binary.LittleEndian.Uint32(b[16:20])
				if n >= len(tc.replies) {
					t.Errorf("unexpected range %d..%d", from, to)
					return make([]byte, 14)
				}
				reply := tc.replies[n]
				if binary.LittleEndian.Uint16(h[10:12]) != protocol.TypeExBarsRange || from != reply.from || to != reply.to {
					t.Errorf("request %d range %d..%d, want %d..%d", n, from, to, reply.from, reply.to)
				}
				if reply.fail {
					return []byte{0}
				}
				data := make([]byte, 14+32*len(reply.bars))
				binary.LittleEndian.PutUint16(data[12:14], uint16(len(reply.bars)))
				sample := completionRange()[14:]
				for j, bar := range reply.bars {
					record := data[14+32*j : 14+32*(j+1)]
					copy(record, sample)
					date := (bar.date/10000-2004)*2048 + bar.date%10000
					binary.LittleEndian.PutUint16(record[0:2], uint16(date))
					binary.LittleEndian.PutUint16(record[2:4], bar.clock)
					binary.LittleEndian.PutUint32(record[16:20], math.Float32bits(bar.close))
				}
				return data
			})
			r, err := c.GetKlineRange("hk/stock.00700", "20160115", "20160122")
			if int(requests.Load()) != len(tc.replies) {
				t.Errorf("requests=%d, want %d", requests.Load(), len(tc.replies))
			}
			if tc.wantErr != "" {
				if r != nil || err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("response=%v error=%v, want no partial result and error containing %q", r, err, tc.wantErr)
				}
				if tc.wantErr == io.ErrUnexpectedEOF.Error() && !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("error should wrap unexpected EOF: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if r.Count != len(tc.want) || len(r.List) != len(tc.want) {
				t.Fatalf("count=%d rows=%v, want %v", r.Count, r.List, tc.want)
			}
			for j, row := range r.List {
				if row.Time != tc.want[j] || row.Close != tc.closes[j] || row.Extended == nil || row.Extended.Close != row.Close {
					t.Errorf("row %d time=%s close=%v, want %s close=%v", j, row.Time, row.Close, tc.want[j], tc.closes[j])
				}
			}
		})
	}
}

func TestExtendedKlineRangeContinuationDeadline(t *testing.T) {
	for _, tc := range []struct {
		name     string
		dial     time.Duration
		deadline time.Duration
		want     time.Duration
		requests int32
	}{
		{name: "default", want: time.Minute, requests: 2},
		{name: "caller deadline", deadline: 90 * time.Second, want: 90 * time.Second, requests: 2},
		{name: "default starts after dial", dial: 25 * time.Second, want: 85 * time.Second, requests: 2},
		{name: "caller deadline spans dial and query", dial: 25 * time.Second, deadline: 90 * time.Second, want: 90 * time.Second, requests: 2},
		{name: "caller deadline cancels dial", dial: 25 * time.Second, deadline: 15 * time.Second, want: 15 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var requests atomic.Int32
				release := make(chan struct{})
				defer close(release)
				c := respondingTestClient(t, true, func(_, _ []byte) []byte {
					if requests.Add(1) > 1 {
						<-release
					}
					return completionRange()
				})
				var client CommonClient = c.protocolClient
				if tc.dial > 0 {
					market := newMarketClient()
					t.Cleanup(func() { _ = market.Close() })
					market.extended.dial = func(ctx context.Context) (*ExConn, error) {
						select {
						case <-time.After(tc.dial):
							return c.protocolClient.(*ExConn), nil
						case <-ctx.Done():
							return nil, ctx.Err()
						}
					}
					client = market
				}
				client.SetTimeout(2 * time.Minute)
				if tc.deadline > 0 {
					ctx, cancel := context.WithTimeout(t.Context(), tc.deadline)
					defer cancel()
					client = WithContext(ctx, client)
				}
				started := time.Now()
				r, err := client.GetKlineRange("hk/stock.00700", "20261009", "20261010")
				if elapsed := time.Since(started); r != nil || !errors.Is(err, context.DeadlineExceeded) || requests.Load() != tc.requests || elapsed != tc.want {
					t.Fatalf("response=%v error=%v requests=%d elapsed=%v, want %d requests after %v", r, err, requests.Load(), elapsed, tc.requests, tc.want)
				}
			})
		})
	}
}

func TestStandardKlineRangeChecksPageBeyondBoundary(t *testing.T) {
	var requests atomic.Int32
	c := respondingTestClient(t, false, func(_, b []byte) []byte {
		requests.Add(1)
		switch start := binary.LittleEndian.Uint16(b[12:14]); start {
		case 0:
			return completionStandardBars([]uint32{20261124, 20261127}, []uint16{571, 571}, false)
		case 2:
			return completionStandardBars([]uint32{20261123, 20261124, 20261125, 20261126}, []uint16{571, 571, 571, 571}, false)
		case 6:
			return completionStandardBars([]uint32{20261122}, []uint16{571}, false)
		default:
			t.Errorf("unexpected offset %d", start)
			return completionStandardBars(nil, nil, false)
		}
	})
	r, err := c.GetKlineRange("sz.000001", "20261125", "20261127")
	if err != nil {
		t.Fatal(err)
	}
	var times []string
	for _, row := range r.List {
		times = append(times, row.Time)
	}
	want := []string{"2026-11-25 09:31", "2026-11-26 09:31", "2026-11-27 09:31"}
	if !slices.Equal(times, want) || r.Count != len(want) || requests.Load() != 3 {
		t.Fatalf("count=%d times=%v requests=%d", r.Count, times, requests.Load())
	}
}

func TestStandardKlineRangeAtOffsetLimit(t *testing.T) {
	const minutesPerSession = 240
	const olderSessions = 5
	const pageSize = 700
	const lastPageOffset = 65535 / pageSize * pageSize
	const latest = olderSessions*minutesPerSession + lastPageOffset - 1
	from := time.Date(2021, 3, 1, 0, 0, 0, 0, time.UTC)
	var times []time.Time
	for day := from.AddDate(0, 0, -7); len(times) <= latest; day = day.AddDate(0, 0, 1) {
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			continue
		}
		for minute := 0; minute < minutesPerSession; minute++ {
			clock := 9*60 + 31 + minute
			if minute >= 120 {
				clock += 90
			}
			times = append(times, day.Add(time.Duration(clock)*time.Minute))
		}
	}
	for _, tc := range []struct {
		name, date string
		wantErr    bool
	}{
		{name: "entire page before start", date: "20210301"},
		{name: "page still intersects range", date: "20210226", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			c := respondingTestClient(t, false, func(_, b []byte) []byte {
				requests.Add(1)
				start := int(binary.LittleEndian.Uint16(b[12:14]))
				count := int(binary.LittleEndian.Uint16(b[14:16]))
				days, minutes := make([]uint32, count), make([]uint16, count)
				for j := range days {
					at := times[latest-start-count+j+1]
					days[j] = uint32(at.Year()*10000 + int(at.Month())*100 + at.Day())
					minutes[j] = uint16(60*at.Hour() + at.Minute())
				}
				return completionStandardBars(days, minutes, false)
			})
			r, err := c.GetKlineRange("sz.000001", tc.date, tc.date)
			if requests.Load() != 94 {
				t.Fatalf("requests=%d, want 94", requests.Load())
			}
			if tc.wantErr {
				if r != nil || err == nil || !strings.Contains(err.Error(), "偏移超过协议 uint16 上限") {
					t.Fatalf("has result=%t error=%v, want offset error and no result", r != nil, err)
				}
				return
			}
			if err != nil || r == nil {
				t.Fatalf("has result=%t error=%v, want %d minutes", r != nil, err, minutesPerSession)
			}
			if r.Count != minutesPerSession || len(r.List) != minutesPerSession {
				t.Fatalf("count=%d rows=%d, want %d minutes", r.Count, len(r.List), minutesPerSession)
			}
			first, last := r.List[0], r.List[len(r.List)-1]
			if first.Time != "2021-03-01 09:31" || last.Time != "2021-03-01 15:00" || first.Standard.Last != 10 {
				t.Fatalf("first=%s previous close=%v last=%s", first.Time, first.Standard.Last, last.Time)
			}
		})
	}
}

func TestUnifiedConvenienceAndRange(t *testing.T) {
	for _, extended := range []bool{false, true} {
		t.Run(map[bool]string{false: "standard", true: "extended"}[extended], func(t *testing.T) {
			var sent atomic.Int32
			code := "sh.000001"
			if extended {
				code = "hk/stock.00700"
			}
			c := respondingTestClient(t, extended, func(h, b []byte) []byte {
				sent.Add(1)
				typ := binary.LittleEndian.Uint16(h[10:])
				if typ == protocol.TypeExBarsRange {
					if b[10] != 7 || binary.LittleEndian.Uint32(b[12:]) != 20261009 || binary.LittleEndian.Uint32(b[16:]) != 20261009 {
						t.Error("range protocol changed", b)
					}
					return completionRange()
				}
				if typ == protocol.TypeExBars {
					if binary.LittleEndian.Uint32(b[14:18]) != 0 {
						return make([]byte, 20)
					}
					bar := testExtendedBar(20261009)
					if protocol.IsIntraday(uint8(binary.LittleEndian.Uint16(b[10:12]))) {
						binary.LittleEndian.PutUint16(bar[20:22], (2026-2004)*2048+1009)
						binary.LittleEndian.PutUint16(bar[22:24], 9*60+31)
					}
					return bar
				}
				if typ != protocol.TypeKline {
					t.Error("unexpected query", h)
					return nil
				}
				if binary.LittleEndian.Uint16(b[12:14]) != 0 {
					return []byte{0, 0}
				}
				index := b[0] == 1
				if b[8] == protocol.TypeKlineMinute {
					return completionStandardBars([]uint32{20261008, 20261009, 20261009, 20261010}, []uint16{900, 571, 900, 571}, index)
				}
				if b[8] <= protocol.TypeKline60Minute {
					return completionStandardBars([]uint32{20261009}, []uint16{571}, index)
				}
				return testStandardBar(index)
			})
			for _, fn := range []func(string, uint16, uint16) (*KlineResp, error){c.GetKline5Minute, c.GetKline15Minute, c.GetKline30Minute, c.GetKline60Minute, c.GetKlineDay, c.GetKlineWeek, c.GetKlineMonth, c.GetKlineQuarter, c.GetKlineYear} {
				r, err := fn(code, 0, 1)
				if err != nil || r.Count != 1 {
					t.Fatal(r, err)
				}
				if !extended {
					row := r.List[0]
					want := int64(1_000_000)
					if protocol.IsIntraday(r.Category) {
						want = 0
					}
					if row.Standard.UpCount != 3 || row.Volume != want || row.Standard.Volume != want {
						t.Fatal("incorrect index decoding or volume conversion", r)
					}
				}
			}
			for _, fn := range []func(string) (*KlineResp, error){c.GetKline5MinuteAll, c.GetKline15MinuteAll, c.GetKline30MinuteAll, c.GetKline60MinuteAll, c.GetKlineDayAll, c.GetKlineWeekAll, c.GetKlineMonthAll, c.GetKlineQuarterAll, c.GetKlineYearAll} {
				r, err := fn(code)
				if err != nil || r.Count != 1 {
					t.Fatal(r, err)
				}
			}
			r, err := c.GetKlineRange(code, "20261009", "20261009")
			want := 2
			if extended {
				want = 1
			}
			if err != nil || r.Count != want || r.List[0].Time != "2026-10-09 09:31" {
				t.Fatal(r, err)
			}
			rules, ok := r.Instrument.Rules()
			if !ok || r.Category != protocol.TypeKlineMinute || r.Category != rules.Kline(protocol.TypeKlineMinute, protocol.KlineRange).Category {
				t.Fatalf("range category disagrees with the wire format or market rules: %d", r.Category)
			}
			if extended {
				row := r.List[0]
				if row.Extended.Position != math.Float32bits(456000) || row.Extended.Price != 9 || row.Amount == nil || *row.Amount != 456000 {
					t.Fatal("range fields lost", r)
				}
				if _, err = r.StandardResponse(); err == nil {
					t.Fatal("extended result converted to standard")
				}
			} else {
				raw, err := r.StandardResponse()
				if err != nil || raw.List[0].UpCount != 3 {
					t.Fatal(raw, err)
				}
				if r.List[0].Volume != 0 || raw.List[0].Volume != 0 ||
					r.List[0].Amount == nil || *r.List[0].Amount != 1000 {
					t.Fatal("incorrect index range volume or amount", r)
				}
			}
			before := sent.Load()
			for _, dates := range [][2]string{{"20261010", "20261009"}, {"20260230", "20261009"}} {
				if _, err = c.GetKlineRange(code, dates[0], dates[1]); err == nil {
					t.Fatal("invalid range accepted")
				}
			}
			if _, err = c.GetKlineUntil(9, code, nil); err == nil {
				t.Fatal("nil stop accepted")
			}
			wrong := "hk/stock.00700"
			if extended {
				wrong = "sz.000001"
			}
			if _, err = c.GetKlineRange(wrong, "20261009", "20261009"); err == nil {
				t.Fatal("wrong protocol accepted")
			}
			if sent.Load() != before {
				t.Fatal("invalid query sent frame")
			}
		})
	}
	// The bound common methods must have identical callable contracts.
	c, m := new(StConn), new(MarketClient)
	ct, mt := reflect.TypeOf(c), reflect.TypeOf(m)
	for n := 0; n < ct.NumMethod(); n++ {
		cm := ct.Method(n)
		mm, ok := mt.MethodByName(cm.Name)
		if !ok || len(cm.Name) < 8 || cm.Name[:8] != "GetKline" {
			continue
		}
		a, b := cm.Type, mm.Type
		if a.NumIn() != b.NumIn() || a.NumOut() != b.NumOut() {
			t.Fatal(cm.Name)
		}
		for j := 1; j < a.NumIn(); j++ {
			if a.In(j) != b.In(j) {
				t.Fatal("input differs", cm.Name)
			}
		}
		for j := 0; j < a.NumOut(); j++ {
			if a.Out(j) != b.Out(j) {
				t.Fatal("output differs", cm.Name)
			}
		}
	}
}

func TestUnifiedKlinePaginationLast(t *testing.T) {
	var requests atomic.Int32
	starts := []uint16{0, 2, 3}
	pages := [][]uint32{{20261008, 20261009}, {20261007}, nil}
	c := respondingTestClient(t, false, func(_, b []byte) []byte {
		start := binary.LittleEndian.Uint16(b[12:])
		if count := binary.LittleEndian.Uint16(b[14:16]); count != 700 {
			t.Errorf("unexpected standard K-line request: start=%d count=%d", start, count)
		}
		page := int(requests.Add(1)) - 1
		if page >= len(starts) || start != starts[page] {
			t.Errorf("unexpected standard K-line page: page=%d start=%d", page, start)
			return completionStandardBars(nil, nil, false)
		}
		return completionStandardBars(pages[page], nil, false)
	})
	var retained Kline
	r, err := c.GetKlineDayUntil("sz.000001", func(k Kline) bool {
		if k.Time == "2026-10-08" {
			retained = k
		}
		return false
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.Count != 3 || len(r.List) != 3 || int(requests.Load()) != len(starts) {
		t.Fatalf("got %d bars in %d requests, want 3 bars in %d requests", r.Count, requests.Load(), len(starts))
	}
	if r.List[0].Time != "2026-10-07" || r.List[1].Time != "2026-10-08" || r.List[2].Time != "2026-10-09" || r.List[1].Standard.Last != 10 {
		t.Fatal("cross-page order or previous close changed", r.List)
	}
	if retained.Standard == nil || retained.Standard.Last != 0 {
		t.Fatal("merge rewrote the previous close visible to the callback", retained.Standard)
	}
}

func TestUnifiedKlineOverlappingPages(t *testing.T) {
	for _, tc := range []struct {
		name  string
		until bool
		times []string
	}{
		{name: "all", times: []string{"2026-11-24", "2026-11-25", "2026-11-26", "2026-11-27"}},
		{name: "until conflict", until: true, times: []string{"2026-11-24", "2026-11-25", "2026-11-26", "2026-11-27"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			c := respondingTestClient(t, false, func(_, b []byte) []byte {
				page := requests.Add(1) - 1
				start := binary.LittleEndian.Uint16(b[12:14])
				if start != uint16(page)*3 {
					t.Errorf("page %d offset %d, want %d", page, start, page*3)
				}
				switch page {
				case 0:
					return completionStandardBars([]uint32{20261125, 20261126, 20261127}, nil, false)
				case 1, 2:
					days := []uint32{20261125, 20261126, 20261127}
					if page == 2 {
						days = []uint32{20261124, 20261125, 20261126}
					}
					bars := completionStandardBars(days, nil, false)
					bars[6]-- // 第一根开盘差少一厘，三条收盘均为 9.999。
					return bars
				default:
					return completionStandardBars(nil, nil, false)
				}
			})
			var r *KlineResp
			var err error
			wantRequests := int32(4)
			if tc.until {
				var visited []string
				wantRequests = 3
				r, err = c.GetKlineDayUntil("sz.000001", func(k Kline) bool {
					visited = append(visited, k.Time)
					return k.Close == 9.999
				})
				want := []string{"2026-11-27", "2026-11-26", "2026-11-25", "2026-11-24"}
				if !slices.Equal(visited, want) {
					t.Errorf("stop visited %v, want %v", visited, want)
				}
			} else {
				r, err = c.GetKlineDayAll("sz.000001")
			}
			if err != nil {
				t.Fatal(err)
			}
			var times []string
			for j, k := range r.List {
				times = append(times, k.Time)
				if k.Time >= "2026-11-25" && k.Close != 10 {
					t.Errorf("%s kept older page close %v", k.Time, k.Close)
				}
				if j > 0 && k.Standard.Last != r.List[j-1].Standard.Close {
					t.Errorf("%s previous close = %v, want %v", k.Time, k.Standard.Last, r.List[j-1].Standard.Close)
				}
			}
			if !slices.Equal(times, tc.times) || r.Count != len(times) || requests.Load() != wantRequests {
				t.Fatalf("count=%d times=%v requests=%d", r.Count, times, requests.Load())
			}
		})
	}
}

func TestKlineUntilKeepsPreviousCloseAtBoundary(t *testing.T) {
	for _, tc := range []struct {
		name  string
		pages [][]uint32
	}{
		{name: "duplicate in boundary page", pages: [][]uint32{{20261124, 20261125, 20261125, 20261126}}},
		{name: "interleaved pages", pages: [][]uint32{{20261123, 20261126, 20261127}, {20261124, 20261125, 20261126}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			c := respondingTestClient(t, false, func(_, _ []byte) []byte {
				page := int(requests.Add(1)) - 1
				if page >= len(tc.pages) {
					t.Error("requested more history after matching")
					return completionStandardBars(nil, nil, false)
				}
				days := tc.pages[page]
				bars := completionStandardBars(days, nil, false)
				if days[0] == 20261124 {
					bars[6] -= 2 // 第一根收盘 9.998，此后逐根增加一厘。
					for j := 1; j < len(days); j++ {
						bars[24+16*(j-1)] = 1
					}
				}
				return bars
			})
			r, err := c.GetKlineDayUntil("sz.000001", func(k Kline) bool { return k.Time == "2026-11-25" })
			if err != nil {
				t.Fatal(err)
			}
			wantCount := 1 + len(tc.pages)
			if requests.Load() != int32(len(tc.pages)) || r.Count != wantCount || len(r.List) != wantCount {
				t.Fatalf("count=%d list=%d requests=%d", r.Count, len(r.List), requests.Load())
			}
			first := r.List[0]
			if first.Time != "2026-11-25" || first.Standard.Last != 9.998 {
				t.Fatalf("first time=%q previous close=%v", first.Time, first.Standard.Last)
			}
			if len(tc.pages) == 1 && first.Close != 10 {
				t.Fatalf("kept close=%v, want the last version in the page", first.Close)
			}
		})
	}
}

type benchmarkKlineSource struct {
	querySource
	bars []Kline
}

func (s benchmarkKlineSource) instrument(code string) (protocol.Instrument, protocol.InstrumentRules, error) {
	return instrumentInfo(code)
}

func (s benchmarkKlineSource) klinePage(_ *klineRequest, start uint32, count uint16) (*KlineResp, int, error) {
	end := max(0, len(s.bars)-int(start))
	page := slices.Clone(s.bars[max(0, end-int(count)):end])
	return &KlineResp{List: page}, len(page), nil
}

func BenchmarkKlineLongPagination(b *testing.B) {
	bars := make([]Kline, 64000)
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for j := range bars {
		bars[j].Time = start.Add(time.Duration(j) * time.Minute).Format(protocol.TimeLayout)
	}
	q := queries{source: benchmarkKlineSource{bars: bars}}
	b.ReportAllocs()
	for b.Loop() {
		r, err := q.GetKlineAll(protocol.TypeKlineMinute, "sz.000001")
		if err != nil {
			b.Fatal(err)
		}
		if r.Count != 64000 {
			b.Fatalf("got %d rows, want 64000", r.Count)
		}
	}
}

func TestExtendedOvernightOrder(t *testing.T) {
	const day = "2026-12-14 "
	want := []string{day + "23:59", day + "00:00", day + "00:01"}
	for _, code := range []string{"wi.A_NDX", "qhz.IMCI", "shf.SC2701", "shfo.AL920RS0"} {
		t.Run(code, func(t *testing.T) {
			c := respondingTestClient(t, true, func(h, b []byte) []byte {
				header := 20
				var clocks []uint16
				switch binary.LittleEndian.Uint16(h[10:]) {
				case protocol.TypeExBars:
					switch binary.LittleEndian.Uint32(b[14:]) {
					case 0:
						clocks = []uint16{0, 0, 1}
					case 3:
						clocks = []uint16{1438, 1439, 0}
					default:
						t.Error("continued past stop")
					}
				case protocol.TypeExBarsRange:
					header = 14
					from, to := binary.LittleEndian.Uint32(b[12:]), binary.LittleEndian.Uint32(b[16:])
					switch {
					case from != to:
						clocks = []uint16{0, 1} // 宽区间仅含凌晨尾段。
					case from == 20261214:
						clocks = []uint16{1439, 0, 1}
					}
				}
				data := make([]byte, header+32*len(clocks))
				binary.LittleEndian.PutUint16(data[header-2:], uint16(len(clocks)))
				for j, clock := range clocks {
					row := data[header+j*32:]
					copy(row, completionRange()[14:])
					binary.LittleEndian.PutUint16(row, (2026-2004)*2048+1214)
					binary.LittleEndian.PutUint16(row[2:], clock)
					binary.LittleEndian.PutUint32(row[16:], math.Float32bits(float32(10+j)))
				}
				return data
			})
			var visited []string
			page, err := c.GetKlineMinuteUntil(code, func(k Kline) bool {
				visited = append(visited, k.Time)
				return k.Time == want[0]
			})
			slices.Reverse(visited)
			if err != nil || !slices.Equal(visited, want) {
				t.Fatalf("visited %v, err %v", visited, err)
			}
			interval, err := c.GetKlineRange(code, "20261213", "20261214")
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range []*KlineResp{page, interval} {
				if r.Count != len(want) || len(r.List) != r.Count {
					t.Fatalf("got %+v", r)
				}
				for j, k := range r.List {
					if k.Time != want[j] {
						t.Fatalf("row %d: %s, want %s", j, k.Time, want[j])
					}
				}
				if r.List[1].Close != 11 {
					t.Fatal("lost preferred midnight version", r.List[1])
				}
			}
		})
	}
}

func TestExtendedKlineMarketTime(t *testing.T) {
	for _, tc := range []struct {
		date       string
		raw, local []string
	}{
		{"2026-10-30", []string{"21:31", "23:59", "00:00", "04:00"}, []string{"09:31", "11:59", "12:00", "16:00"}},
		{"2026-12-14", []string{"22:31", "23:59", "00:00", "05:00"}, []string{"09:31", "10:59", "11:00", "16:00"}},
	} {
		t.Run(tc.date, func(t *testing.T) {
			date, err := time.Parse(time.DateOnly, tc.date)
			if err != nil {
				t.Fatal(err)
			}
			c := respondingTestClient(t, true, func(h, b []byte) []byte {
				header := 20
				if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeExBarsRange {
					header = 14
				} else if binary.LittleEndian.Uint32(b[14:]) != 0 {
					return make([]byte, header)
				}
				data := make([]byte, header+32*len(tc.raw))
				binary.LittleEndian.PutUint16(data[header-2:], uint16(len(tc.raw)))
				for j, raw := range tc.raw {
					at, _ := time.Parse("15:04", raw)
					row := data[header+j*32:]
					copy(row, completionRange()[14:])
					binary.LittleEndian.PutUint16(row, uint16((date.Year()-2004)*2048+int(date.Month())*100+date.Day()))
					binary.LittleEndian.PutUint16(row[2:], uint16(at.Hour()*60+at.Minute()))
				}
				return data
			})
			check := func(r *KlineResp, err error, first int) {
				t.Helper()
				if err != nil || r.Count != len(tc.raw)-first || len(r.List) != r.Count {
					t.Fatalf("response=%+v, err=%v", r, err)
				}
				for j, row := range r.List {
					raw := row.Extended.Datetime
					if raw != tc.date+" "+tc.raw[j+first] || row.Time != tc.date+" "+tc.local[j+first] {
						t.Fatalf("row %d: raw %s, SDK %s", j, raw, row.Time)
					}
				}
			}
			const code = "us.MSFT"
			r, err := c.GetKlineMinute(code, 0, 4)
			check(r, err, 0)
			d := date.Format("20060102")
			r, err = c.GetKlineRange(code, d, d)
			check(r, err, 0)
			r, err = c.GetKlineMinuteUntil(code, func(k Kline) bool { return k.Time <= tc.date+" "+tc.local[1] })
			check(r, err, 1)
		})
	}
}

func TestExtendedMinuteWideOffset(t *testing.T) {
	const total = 65805
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	oldest := time.Date(2025, 1, 1, 0, 0, 0, 0, ny)
	for _, mode := range []string{"all", "until", "error"} {
		t.Run(mode, func(t *testing.T) {
			var requests atomic.Int32
			c := marketTestClient(t, nil, func(h, b []byte) []byte {
				offset := int(binary.LittleEndian.Uint32(b[14:18]))
				want := min(700*int(requests.Add(1)-1), total)
				if offset != want || binary.LittleEndian.Uint16(h[10:]) != protocol.TypeExBars ||
					binary.LittleEndian.Uint16(b[10:]) != uint16(protocol.TypeKlineMinute2) {
					t.Errorf("offset=%d want=%d, header=%x body=%x", offset, want, h, b)
					return make([]byte, 20)
				}
				if mode == "error" && offset > math.MaxUint16 {
					return []byte{1}
				}
				end := total - offset
				n := min(end, int(binary.LittleEndian.Uint16(b[18:])))
				data := make([]byte, 20+32*n)
				binary.LittleEndian.PutUint16(data[18:], uint16(n))
				for j := range n {
					at := oldest.Add(time.Duration(end-n+j) * time.Minute)
					row := data[20+j*32:]
					binary.LittleEndian.PutUint16(row, uint16((at.Year()-2004)*2048+int(at.Month())*100+at.Day()))
					clock := at.In(protocol.Location())
					binary.LittleEndian.PutUint16(row[2:], uint16(clock.Hour()*60+clock.Minute()))
					binary.LittleEndian.PutUint32(row[16:], math.Float32bits(10.5))
					binary.LittleEndian.PutUint32(row[24:], uint32(end-n+j+1))
				}
				return data
			})
			var r *KlineResp
			var err error
			first, calls := 0, int32(96)
			if mode == "until" {
				first, calls = 2, 95
				r, err = WithContext(context.Background(), c).GetKlineMinuteUntil("us.AAPL", func(k Kline) bool { return k.Volume == 3 })
			} else {
				r, err = c.GetKlineMinuteAll("us.AAPL")
			}
			if mode == "error" {
				if err == nil || r != nil || requests.Load() != 95 {
					t.Fatalf("partial=%v err=%v requests=%d", r != nil, err, requests.Load())
				}
				return
			}
			if err != nil || r.Count != total-first || len(r.List) != r.Count || requests.Load() != calls {
				t.Fatalf("err=%v requests=%d, want %d rows in %d requests", err, requests.Load(), total-first, calls)
			}
			for j, bar := range r.List {
				at := oldest.Add(time.Duration(first+j) * time.Minute).Format(protocol.TimeLayout)
				if bar.Time != at || bar.Volume != int64(first+j+1) || bar.Close != 10.5 || bar.Extended == nil {
					t.Fatalf("bar %d: %+v, want time %s", j, bar, at)
				}
			}
		})
	}
}

func TestExtendedKlineShortPage(t *testing.T) {
	const total = 703
	oldest := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		starts []uint32
		want   int
	}{
		{"all", []uint32{0, 700, 702, total}, total},
		{"until", []uint32{0, 700}, total - 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			c := marketTestClient(t, nil, func(h, b []byte) []byte {
				start := binary.LittleEndian.Uint32(b[14:18])
				count := binary.LittleEndian.Uint16(b[18:20])
				page := int(requests.Add(1)) - 1
				if count != 700 {
					t.Errorf("extended page size=%d, want 700", count)
				}
				if binary.LittleEndian.Uint16(h[10:12]) != protocol.TypeExBars || page >= len(tc.starts) || start != tc.starts[page] {
					t.Errorf("unexpected K-line request: page=%d start=%d count=%d", page, start, count)
					return make([]byte, 20)
				}
				end := total - int(start)
				n := min(700, end)
				if start == 700 {
					n = 2 // 模拟历史尚未读完时的短页。
				}
				data := make([]byte, 20, 20+32*n)
				binary.LittleEndian.PutUint16(data[18:20], uint16(n))
				for i := end - n; i < end; i++ {
					year, month, day := oldest.AddDate(0, 0, i).Date()
					data = append(data, testExtendedBar(uint32(year*10000 + int(month)*100 + day))[20:]...)
				}
				return data
			})
			var r *KlineResp
			var err error
			if tc.name == "until" {
				boundary := oldest.AddDate(0, 0, 1).Format(time.DateOnly)
				r, err = c.GetKlineDayUntil("hk/stock.00700", func(k Kline) bool { return k.Time <= boundary })
			} else {
				r, err = c.GetKlineDayAll("hk/stock.00700")
			}
			if err != nil {
				t.Fatal(err)
			}
			if r.Count != tc.want || len(r.List) != tc.want || int(requests.Load()) != len(tc.starts) {
				t.Fatalf("got %d bars (%d in list) in %d requests, want %d bars in %d requests", r.Count, len(r.List), requests.Load(), tc.want, len(tc.starts))
			}
			for i, k := range r.List {
				if want := oldest.AddDate(0, 0, total-tc.want+i).Format(time.DateOnly); k.Time != want {
					t.Fatalf("bar %d date=%s, want %s", i, k.Time, want)
				}
			}
		})
	}
}

func TestUnifiedKlineFields(t *testing.T) {
	resp := reflect.TypeFor[KlineResp]()
	for i := range resp.NumField() {
		field := resp.Field(i)
		if !field.IsExported() || field.Name == "Skipped" {
			t.Fatalf("KlineResp contains internal state: %s", field.Name)
		}
	}
	if _, ok := reflect.PointerTo(resp).MethodByName("Next"); ok {
		t.Fatal("KlineResp exposes pagination")
	}
	if _, ok := reflect.TypeFor[Kline]().FieldByName("RangeExtended"); ok {
		t.Fatal("Kline exposes a separate range object")
	}
}

func TestExtendedDayPaginationSkipsPlaceholders(t *testing.T) {
	const total = 704
	oldest := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	starts := []uint32{0, 700, 702, total, 0, 700, 702, total, 0, 700, 702}
	var requests atomic.Int32
	c := marketTestClient(t, nil, func(_, b []byte) []byte {
		start := binary.LittleEndian.Uint32(b[14:18])
		page := int(requests.Add(1)) - 1
		if page >= len(starts) || start != starts[page] {
			t.Errorf("unexpected offset for request %d: %d", page, start)
			return make([]byte, 20)
		}
		n := min(700, total-int(start))
		if start == 700 {
			n = 2 // 整页均为占位记录。
		}
		data := make([]byte, 20+32*n)
		binary.LittleEndian.PutUint16(data[18:20], uint16(n))
		for j := range n {
			if start == 700 || (start == 0 && j == 436) {
				continue
			}
			year, month, day := oldest.AddDate(0, 0, total-int(start)-n+j).Date()
			copy(data[20+32*j:], testExtendedBar(uint32(year*10000 + int(month)*100 + day))[20:])
		}
		return data
	})

	const code = "hk/stock.00277"
	for i, want := range []int{699, 0, 2, 0} {
		page, err := c.GetKlineDay(code, uint16(starts[i]), 700)
		if err != nil {
			t.Fatal(err)
		}
		if page == nil || page.Count != want || len(page.List) != want || page.Category != protocol.TypeKlineDay {
			t.Fatalf("expected %d valid day bars, got %+v", want, page)
		}
	}
	all, err := c.GetKlineDayAll(code)
	if err != nil {
		t.Fatal(err)
	}
	if all.Count != 701 || len(all.List) != 701 || all.Category != protocol.TypeKlineDay {
		t.Fatalf("history count=%d, list length=%d", all.Count, len(all.List))
	}
	var j int
	for i := range total {
		if i == 2 || i == 3 || i == 4+436 {
			continue
		}
		if want := oldest.AddDate(0, 0, i).Format(time.DateOnly); all.List[j].Time != want {
			t.Fatalf("bar %d date=%s, want %s", j, all.List[j].Time, want)
		}
		j++
	}
	boundary := oldest.AddDate(0, 0, 1).Format(time.DateOnly)
	until, err := c.GetKlineDayUntil(code, func(k Kline) bool { return k.Time <= boundary })
	if err != nil || until.Count != 700 || !reflect.DeepEqual(until.List, all.List[1:]) {
		t.Fatalf("unexpected history through %s: %v", boundary, err)
	}
	if got := int(requests.Load()); got != len(starts) {
		t.Fatalf("got %d requests, want %d", got, len(starts))
	}
}

func TestKlineSinglePageOffsetAndCategory(t *testing.T) {
	st := respondingStConn(t, func(_, b []byte) []byte {
		if binary.LittleEndian.Uint16(b[12:]) != math.MaxUint16 || b[8] != protocol.TypeKlineDay {
			t.Errorf("unexpected standard request %x", b)
		}
		return testStandardBar(false)
	})
	page, err := st.GetKline(protocol.TypeKlineDay2, "sz.000001", math.MaxUint16, 2)
	if err != nil || page.Category != protocol.TypeKlineDay {
		t.Fatal(page, err)
	}
	ex := respondingExConn(t, func(_, b []byte) []byte {
		start := binary.LittleEndian.Uint32(b[14:])
		if start != math.MaxUint16 || binary.LittleEndian.Uint16(b[18:]) != 3 || b[10] != protocol.TypeKlineMinute2 {
			t.Errorf("unexpected extended request %x", b)
		}
		return append(make([]byte, 18), completionRange()[12:]...)
	})
	page, err = ex.GetKline(protocol.TypeKlineMinute2, "hk/stock.00700", math.MaxUint16, 3)
	if err != nil || page.Count != 1 || page.Category != protocol.TypeKlineMinute {
		t.Fatal(page, err)
	}
}

func TestKlineCancelBetweenPages(t *testing.T) {
	var calls atomic.Int32
	ex := respondingExConn(t, func(_, _ []byte) []byte {
		calls.Add(1)
		return testExtendedBar(20261009)
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r, err := ex.WithContext(ctx).GetKlineDayUntil("hk/stock.00700", func(Kline) bool {
		cancel()
		return false
	})
	if r != nil || !errors.Is(err, context.Canceled) || calls.Load() != 1 {
		t.Fatal("canceled pagination", r, err, calls.Load())
	}
}

func TestExtendedDayPaginationOnlyPlaceholders(t *testing.T) {
	var calls atomic.Int32
	c := marketTestClient(t, nil, func(_, b []byte) []byte {
		if calls.Add(1) > 94 {
			t.Error("continued scanning an unbounded placeholder stream")
			return make([]byte, 20)
		}
		count := binary.LittleEndian.Uint16(b[18:])
		data := make([]byte, 20+32*int(count))
		binary.LittleEndian.PutUint16(data[18:], count)
		return data
	})
	if r, err := c.GetKlineDayAll("us.AAPL"); err == nil || !strings.Contains(err.Error(), "连续占位") || r != nil || calls.Load() != 94 {
		t.Fatalf("partial=%t err=%v calls=%d", r != nil, err, calls.Load())
	}
}

func TestUnifiedTradePaging(t *testing.T) {
	for _, extended := range []bool{false, true} {
		for _, historical := range []bool{false, true} {
			t.Run(map[bool]string{false: "standard", true: "extended"}[extended]+map[bool]string{false: "today", true: "history"}[historical], func(t *testing.T) {
				var calls atomic.Int32
				var daily atomic.Int32
				c := respondingTestClient(t, extended, func(h, b []byte) []byte {
					if typ := binary.LittleEndian.Uint16(h[10:]); typ == protocol.TypeKline || typ == protocol.TypeExBars {
						daily.Add(1)
						if extended {
							return testExtendedBar(20261009)
						}
						return testStandardBar(false)
					}
					calls.Add(1)
					offset := 8
					if historical {
						offset = 12
					}
					if extended {
						offset = 10
						if historical {
							offset = 14
						}
					}
					start := binary.LittleEndian.Uint16(b[offset:])
					count := binary.LittleEndian.Uint16(b[offset+2:])
					if extended {
						count = binary.LittleEndian.Uint16(b[offset+4:])
					}
					n := int(count)
					if start != 0 {
						n = 1
					}
					minute := uint16(600)
					if start != 0 {
						minute = 570
					}
					if extended {
						r := make([]byte, 16+n*16)
						binary.LittleEndian.PutUint16(r[14:], uint16(n))
						for j := 0; j < n; j++ {
							p := 16 + 16*j
							binary.LittleEndian.PutUint16(r[p:], minute)
							binary.LittleEndian.PutUint32(r[p+2:], 500000)
							binary.LittleEndian.PutUint32(r[p+6:], 123)
						}
						return r
					}
					r := protocol.Bytes(uint16(n))
					if historical {
						r = append(r, 0, 0, 0, 0)
					}
					for j := 0; j < n; j++ {
						r = append(r, protocol.Bytes(minute)...)
						if j == 0 {
							r = append(r, 0xa8, 0x0f)
						} else {
							r = append(r, 0)
						}
						r = append(r, 1)
						if !historical {
							r = append(r, 3)
						}
						r = append(r, 0, 0)
					}
					return r
				})
				code := "sz.000001"
				if extended {
					code = "hk/stock.00700"
				}
				var r *TradeResp
				var err error
				if historical {
					r, err = c.GetHistoryTradeDay("20261009", code)
				} else {
					r, err = c.GetTradeAll(code)
				}
				n := 1801
				if historical {
					n = 2001
				}
				if err != nil || r.Count != n || calls.Load() != 2 || r.List[0].Time != "09:30:00" || r.List[n-1].Time != "10:00:00" {
					t.Fatal("paging order changed", r, err)
				}
				if historical && (r.List[0].Date != "20261009" || r.List[n-1].Date != "20261009") {
					t.Fatal("history date lost")
				}
				if !extended {
					raw, err := r.StandardResponse()
					if err != nil {
						t.Fatal(err)
					}
					for i, k := range raw.List {
						if k.Time+":00" != r.List[i].Time || r.List[i].Date != r.Date || (!historical && r.Date != "") {
							t.Fatal("trade time or request date changed", i, k, r.List[i])
						}
					}
				}
				wantDaily := int32(0)
				if historical {
					wantDaily = 1
				}
				if daily.Load() != wantDaily {
					t.Fatal("daily guard repeated for each trade page", daily.Load())
				}
				if extended && (r.List[0].Price == nil || *r.List[0].Price != 500 || r.List[0].Extended.Price != 500000) {
					t.Fatal("extended scale changed")
				}
			})
		}
	}
	c := newMarketClient()
	defer c.Close()
	c.standard.dial = func(context.Context) (*StConn, error) { return nil, io.ErrClosedPipe }
	if r, err := c.GetTradeAll("sz.000001"); r != nil || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("partial result returned", r, err)
	}
}

func TestHistoryTradeDayPageFailure(t *testing.T) {
	var daily, trades atomic.Int32
	c := respondingTestClient(t, true, func(h, b []byte) []byte {
		switch typ := binary.LittleEndian.Uint16(h[10:]); typ {
		case protocol.TypeExBars:
			daily.Add(1)
			if category := binary.LittleEndian.Uint16(b[10:]); category != 4 {
				t.Errorf("expected daily bars, got category %d", category)
			}
			return testExtendedBar(20261009)
		case protocol.TypeExHistTrade:
			trades.Add(1)
			const count = 2000
			if start := binary.LittleEndian.Uint32(b[14:]); start != 0 {
				if start != count {
					t.Errorf("second page offset = %d", start)
				}
				return nil
			}
			r := make([]byte, 16+16*count)
			binary.LittleEndian.PutUint16(r[14:], count)
			for j := range count {
				binary.LittleEndian.PutUint16(r[16+16*j:], 570)
			}
			return r
		default:
			t.Errorf("unexpected request %x", typ)
			return nil
		}
	})
	r, err := c.GetHistoryTradeDay("20261009", "hk/stock.00700")
	if r != nil || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("failed page returned partial history", r, err)
	}
	if daily.Load() != 1 || trades.Load() != 2 {
		t.Fatalf("daily requests = %d, trade requests = %d", daily.Load(), trades.Load())
	}
}

func TestUnifiedAuctionMinute(t *testing.T) {
	c := respondingTestClient(t, false, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeKline {
			if binary.LittleEndian.Uint16(b[12:14]) != 0 {
				return []byte{0, 0}
			}
			if b[8] == protocol.TypeKlineDay {
				return testStandardBar(false)
			}
			return completionStandardBars([]uint32{20261009}, []uint16{571}, false)
		}
		return []byte{1, 0, 0, 0, 0, 0, 0x35, 2, 0xa8, 0x0f, 1, 0, 0} // 历史9:25成交1手、10元。
	})
	r, err := c.GetKlineMinuteUntil("sz.000001", func(Kline) bool { return false })
	r = splitFirstMinute(t, c, r, err)
	if r.List[0].Time != "2026-10-09 09:30" || r.List[0].Volume != 100 || r.List[1].Volume != 0 || r.List[1].Standard.Last != 10 {
		t.Fatal("auction split changed", r, err)
	}
	if r.List[0].Standard.Amount != 1000 || *r.List[0].Amount != 1000 {
		t.Fatal("auction amount units changed", r)
	}
	ks, err := r.Klines()
	if err != nil || len(ks) != 2 || ks[0].Volume != 100 || ks[1].Volume != 0 || ks.VWAP() != 10 ||
		ks[0].Time.Format(protocol.TimeLayout) != r.List[0].Time || ks[1].Last != ks[0].Close {
		t.Fatal("auction conversion", ks, err)
	}
}

type marketMinuteSource struct {
	querySource
	calls int
}

func (s *marketMinuteSource) instrument(code string) (protocol.Instrument, protocol.InstrumentRules, error) {
	return instrumentInfo(code)
}

func (s *marketMinuteSource) klinePage(req *klineRequest, start uint32, count uint16) (*KlineResp, int, error) {
	s.calls++
	i := req.i
	if req.category != protocol.TypeKlineMinute || start != 0 {
		return nil, 0, errors.New("unexpected minute page")
	}
	return &KlineResp{Instrument: i, List: []Kline{{Time: "2026-10-09 09:31", Close: 10}}}, 1, nil
}

func TestMarketMinuteWithoutAuction(t *testing.T) {
	for _, code := range []string{"sh.600000", "sh.510300", "sz.000001", "sz.159915", "bj.920001", "hk/stock.00700", "sh.000001", "sz.123126", "sh.880001", "bj.899050", "us.AAPL", "cff.IF2609"} {
		t.Run(code, func(t *testing.T) {
			source := &marketMinuteSource{}
			q := queries{source: source}
			stop := func(Kline) bool { return true }
			want, err := q.GetKlineUntil(protocol.TypeKlineMinute, code, stop)
			if err != nil {
				t.Fatal(err)
			}
			got, err := q.GetKlineMinuteUntil(code, stop)
			if err != nil || source.calls != 2 || !reflect.DeepEqual(got, want) {
				t.Fatal("expected only ordinary minute pagination", got, err, source.calls)
			}
		})
	}
}
