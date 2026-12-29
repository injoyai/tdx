package tdx

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/injoyai/ios/v2/client"
	"github.com/injoyai/tdx/v2/protocol"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func marketTestClient(t *testing.T, std, ex func([]byte, []byte) []byte) *MarketClient {
	t.Helper()
	c := newMarketClient()
	c.standard.dial = func(context.Context) (*StConn, error) {
		if std == nil {
			t.Error("unexpected standard connection")
			return nil, io.ErrClosedPipe
		}
		return respondingStConn(t, std), nil
	}
	c.extended.dial = func(context.Context) (*ExConn, error) {
		if ex == nil {
			t.Error("unexpected extended connection")
			return nil, io.ErrClosedPipe
		}
		return respondingExConn(t, ex), nil
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func testStandardBar(index bool) []byte {
	// 一根日线，价格 10 元，量 100，额 1000；指数另带涨跌家数。
	b := []byte{1, 0}
	b = append(b, protocol.Bytes(uint32(20261009))...)
	b = append(b, 0x90, 0x9c, 0x01, 0, 0, 0) // 10000 厘
	b = append(b, protocol.Bytes(math.Float32bits(100))...)
	b = append(b, protocol.Bytes(math.Float32bits(1000))...)
	if index {
		b = append(b, 3, 0, 2, 0)
	}
	return b
}

func testExtendedBar(day uint32) []byte {
	b := make([]byte, 52)
	binary.LittleEndian.PutUint16(b[18:20], 1)
	binary.LittleEndian.PutUint32(b[20:24], day)
	for p, v := range map[int]float32{24: 10.25, 28: 11.25, 32: 9.25, 36: 10.5, 48: 10.75} {
		binary.LittleEndian.PutUint32(b[p:p+4], math.Float32bits(v))
	}
	binary.LittleEndian.PutUint32(b[40:44], 123)
	binary.LittleEndian.PutUint32(b[44:48], 456)
	return b
}

func TestMarketClientKlineRouting(t *testing.T) {
	c := marketTestClient(t, func(h, b []byte) []byte {
		if h[0] != 0x0c || binary.LittleEndian.Uint16(h[10:12]) != protocol.TypeKline || b[8] != 9 {
			t.Error("wrong standard request", h, b)
		}
		return testStandardBar(string(b[2:8]) == "000001" && b[0] == 1)
	}, func(h, b []byte) []byte {
		if h[0] != 1 || binary.LittleEndian.Uint16(h[10:12]) != protocol.TypeExBars {
			t.Error("wrong extended request", h)
		}
		want := uint16(4)

		if binary.LittleEndian.Uint16(b[10:12]) != want {
			t.Error("wrong day category", b)
		}
		bar := testExtendedBar(20261009)
		if code := string(b[1:6]); (code == "02800" || code == "00823") && b[0] != byte(protocol.ExchangeHKFund) {
			t.Error("Hong Kong fund sent to wrong market", b[0])
		}
		if b[0] == byte(protocol.ExchangeHK) || b[0] == byte(protocol.ExchangeHKFund) || b[0] == byte(protocol.ExchangeUS) {
			binary.LittleEndian.PutUint32(bar[40:44], math.Float32bits(478800))
		}
		return bar
	})
	for _, tc := range []struct {
		code string
		vol  int64
	}{
		{"sz.000001", 10000},
		{"sh.000001", 1000000},
		{"hk/stock.00700", 45600},
		{"hk/fund.02800", 45600},
		{"hk/fund.00823", 45600},
		{"cff.IF2609", 456}, {"us.AAPL", 456},
	} {
		r, err := c.GetKlineDay(tc.code, 0, 1)
		if err != nil || r.Count != 1 || r.List[0].Volume != tc.vol {
			t.Fatal(tc.code, r, err)
		}
		k := r.List[0]
		if len(k.Time) != 10 {
			t.Fatal("daily source date must not include a fabricated close time", k.Time)
		}
		if k.Standard != nil {
			if k.Close != 10 || k.Amount == nil || *k.Amount != 1000 {
				t.Fatal("standard prices/amount changed", k)
			}
		} else if tc.code == "hk/stock.00700" || tc.code == "hk/fund.02800" || tc.code == "hk/fund.00823" || tc.code == "us.AAPL" {
			if k.Close != 10.5 || k.Amount == nil || *k.Amount != 478800 {
				t.Fatal(tc.code, "daily amount missing or incorrect", k)
			}
		} else if k.Close != 10.5 || k.Extended.Position != 123 || k.Extended.Price != 10.75 || k.Amount != nil {
			t.Fatal("lost futures fields or mislabeled position as amount", k)
		}
	}
}

func TestMarketClientExtendedIndexRouting(t *testing.T) {
	for _, tc := range []struct {
		code, wire string
		market     byte
	}{
		{"wi.A_IXIC", "A_IXIC", 12},
		{"wi.B_SDAX.K", "B_SDAX.K", 12},
		{"qhz.IMCI", "IMCI", 42},
	} {
		t.Run(tc.code, func(t *testing.T) {
			var wire atomic.Uint32
			c := marketTestClient(t, nil, func(h, b []byte) []byte {
				wire.Store(uint32(binary.LittleEndian.Uint16(b[10:12])))
				if binary.LittleEndian.Uint16(h[10:12]) != protocol.TypeExBars ||
					b[0] != tc.market || strings.TrimRight(string(b[1:10]), "\x00") != tc.wire {
					t.Error("wrong index request", h, b)
				}
				bar := testExtendedBar(20261117)
				clear(bar[40:52])
				if b[10] == protocol.TypeKlineMinute2 {
					binary.LittleEndian.PutUint16(bar[20:22], (2026-2004)*2048+1117)
					binary.LittleEndian.PutUint16(bar[22:24], 15*60)
				}
				return bar
			})
			for _, period := range []struct {
				category, wire uint8
				sourceTime     string
			}{
				{protocol.TypeKlineDay, 4, "2026-11-17"},
				{protocol.TypeKlineMinute, 8, "2026-11-17 15:00"},
			} {
				r, err := c.GetKline(period.category, tc.code, 0, 1)
				if err != nil || r.Count != 1 || r.Category != period.category || wire.Load() != uint32(period.wire) || r.Instrument.String() != tc.code {
					t.Fatal(r, err)
				}
				row := r.List[0]
				if row.Time != period.sourceTime || row.Open != 10.25 || row.Close != 10.5 ||
					row.Volume != 0 || row.Amount != nil || row.Extended == nil {
					t.Fatal(row)
				}
			}
		})
	}
}

func testQuoteResponse(b []byte) []byte {
	n := int(binary.LittleEndian.Uint16(b[8:10]))
	out := append([]byte{1, 0x36}, protocol.Bytes(uint16(n))...)
	for j := 0; j < n; j++ {
		prefix := b[10+7*j : 17+7*j]
		out = append(out, prefix...)
		out = append(out, 0, 0)                // 活跃度
		out = append(out, 0xa8, 0x0f)          // 10 元
		out = append(out, make([]byte, 12)...) // 4 价差 + 时间/保留/量/现量 + 金额
		out = append(out, make([]byte, 24)...) // 内外盘/保留 + 五档 20 个变长整数
		out = append(out, make([]byte, 10)...) // 末尾保留字段
	}
	return out
}

func TestMarketClientMixedQuotesAndMetadata(t *testing.T) {
	useTestHKStore(t)
	var codeRequests atomic.Int32
	c := marketTestClient(t, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:12]) == protocol.TypeCode {
			if protocol.Uint16(b[2:]) != 0 {
				return []byte{0, 0}
			}
			codeRequests.Add(1)
			data := make([]byte, 31)
			binary.LittleEndian.PutUint16(data, 1)
			copy(data[2:8], "110075")
			data[22] = 4 // 转债价格精度校准：10 元原始值除以 100
			return data
		}
		return testQuoteResponse(b)
	}, func(_ []byte, b []byte) []byte {
		data := make([]byte, 150)
		copy(data[:10], b)
		if b[0] == protocol.ExchangeHKFund.Uint8() {
			return data
		}
		binary.LittleEndian.PutUint32(data[30:34], math.Float32bits(500))
		return data
	})
	for _, inputs := range [][]string{
		{"hk.00700", "sz000001", "us.AAPL", "sh110075", "sz.000001"},
		{"HK.00700", "SZ000001", "Us.AAPL", "SH110075", "Sz.000001"},
	} {
		r, err := c.GetQuote(inputs...)
		if err != nil || len(r) != len(inputs) {
			t.Fatal(r, err)
		}
		for j, input := range []string{"hk/stock.00700", "sz.000001", "us.AAPL", "sh.110075", "sz.000001"} {
			i, _ := protocol.ParseInstrument(input)
			if r[j].Instrument != i {
				t.Fatal("mixed quote order lost", r)
			}
		}
		if r[0].Price != 500 || r[1].Price != 10 || r[3].Price != 0.1 || r[4].Price != 10 {
			t.Fatal("price calibration or duplicate quotes changed", r)
		}
	}
	if codeRequests.Load() != 1 {
		t.Fatal("code precision metadata was fetched more than once", codeRequests.Load())
	}
}

func TestQuotePrecisionCacheAcrossExchanges(t *testing.T) {
	var requests [2]atomic.Int32
	c := marketTestClient(t, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:12]) != protocol.TypeCode {
			return testQuoteResponse(b)
		}
		if protocol.Uint16(b[2:]) != 0 {
			return []byte{0, 0}
		}
		ex := protocol.Exchange(b[0])
		requests[int(ex)].Add(1)
		data := make([]byte, 31)
		binary.LittleEndian.PutUint16(data, 1)
		if ex == protocol.ExchangeSH {
			copy(data[2:8], "110075")
			data[22] = 4
		} else {
			copy(data[2:8], "123001")
			data[22] = 0 // 零位精度同样必须缓存，不能当作缺失。
		}
		return data
	}, nil)
	for _, codes := range [][]string{{"sh.110075"}, {"sz.123001"}, {"sh.110075", "sz.123001"}} {
		quotes, err := c.GetQuote(codes...)
		if err != nil {
			t.Fatal(err)
		}
		for i, code := range codes {
			want := 0.1
			if code == "sz.123001" {
				want = 1000
			}
			if quotes[i].Price != want {
				t.Fatalf("%s price = %v, want %v", code, quotes[i].Price, want)
			}
		}
	}
	if _, err := c.GetQuote("sh.110076"); err == nil {
		t.Fatal("missing precision metadata was accepted")
	}
	quotes, err := c.GetQuote("sz.123001")
	if err != nil || len(quotes) != 1 || quotes[0].Price != 1000 {
		t.Fatal("refreshing Shanghai metadata affected Shenzhen", quotes, err)
	}
	if requests[protocol.ExchangeSH].Load() != 2 || requests[protocol.ExchangeSZ].Load() != 1 {
		t.Fatal("metadata cache reused or refreshed the wrong exchange", requests[0].Load(), requests[1].Load())
	}
}

func TestFundQuoteUsesMarketPrecisionWithoutCodeList(t *testing.T) {
	c := marketTestClient(t, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:12]) != protocol.TypeQuote {
			t.Errorf("已知基金报价精度时发送了额外请求 %x", h)
			return nil
		}
		return testQuoteResponse(b)
	}, nil)
	rows, err := c.GetQuote("sh.510300", "sh.501018", "sz.159919", "sz.160119", "sz.000001")
	if err != nil || len(rows) != 5 {
		t.Fatal(rows, err)
	}
	for j, want := range []float64{1, 1, 1, 1, 10} {
		if rows[j].Price != want {
			t.Errorf("%s price = %v, want %v", rows[j].Instrument, rows[j].Price, want)
		}
	}
}

func TestMarketClientTicks(t *testing.T) {
	c := marketTestClient(t, func(h, _ []byte) []byte {
		switch binary.LittleEndian.Uint16(h[10:12]) {
		case protocol.TypeKline:
			return testStandardBar(false)
		case protocol.TypeHistoryMinute:
			return []byte{1, 0, 0, 0, 0, 0, 0xa8, 0x0f, 0, 2}
		case protocol.TypeTrade:
			return []byte{1, 0, 0x3a, 2, 0xa8, 0x0f, 1, 3, 1, 0}
		default:
			return []byte{1, 0, 0, 0, 0, 0, 0x3a, 2, 0xa8, 0x0f, 1, 1, 0}
		}
	}, func(h, request []byte) []byte {
		typ := binary.LittleEndian.Uint16(h[10:12])
		if typ == protocol.TypeExBars {
			return testExtendedBar(20261009)
		}
		if typ == protocol.TypeExMinute || typ == protocol.TypeExHistMinute {
			header := 12
			if typ == protocol.TypeExHistMinute {
				header = 20
			}
			b := make([]byte, header+18)
			binary.LittleEndian.PutUint16(b[header-2:header], 1)
			binary.LittleEndian.PutUint16(b[header:header+2], 570)
			binary.LittleEndian.PutUint32(b[header+2:header+6], math.Float32bits(500))
			binary.LittleEndian.PutUint32(b[header+6:header+10], math.Float32bits(499))
			binary.LittleEndian.PutUint32(b[header+10:header+14], 123)
			binary.LittleEndian.PutUint32(b[header+14:], 123)
			return b
		}
		b := make([]byte, 32)
		binary.LittleEndian.PutUint16(b[14:16], 1)
		binary.LittleEndian.PutUint16(b[16:18], 570)
		binary.LittleEndian.PutUint32(b[18:22], 500000)
		binary.LittleEndian.PutUint32(b[22:26], 100)
		market := request[0]
		if typ == protocol.TypeExHistTrade {
			market = request[4]
		}
		var nature uint16
		switch protocol.Exchange(market) {
		case protocol.ExchangeHK:
			nature = 256
		case protocol.ExchangeHKFund:
			nature = 512
		case protocol.ExchangeCFF:
			nature = 10000
		}
		binary.LittleEndian.PutUint16(b[30:32], nature)
		return b
	})
	for _, code := range []string{"sz.000001", "hk/stock.00700", "hk/fund.02800", "cff.IF2609", "us.AAPL"} {
		for _, historical := range []bool{false, true} {
			minute, err := c.GetMinute(code)
			if historical {
				minute, err = c.GetHistoryMinute("20261009", code)
			}
			if err != nil || minute.Count != 1 {
				t.Fatal(minute, err)
			}
			trade, err := c.GetTrade(code, 0, 1)
			if historical {
				trade, err = c.GetHistoryTrade("20261009", code, 0, 1)
			}
			wantDirection := -1
			if code == "us.AAPL" || code == "hk/fund.02800" {
				wantDirection = 0
			}
			if err != nil || trade.Count != 1 || trade.List[0].Direction != wantDirection ||
				minute.List[0].Amount != nil || (code != "sz.000001" && trade.List[0].Amount != nil) {
				t.Fatal(trade, err)
			}
			wantMinute, wantTrade := int64(123), int64(100)
			if code == "sz.000001" {
				wantMinute, wantTrade = 200, 100
			}
			if minute.List[0].Volume != wantMinute || trade.List[0].Volume != wantTrade {
				t.Fatal("tick minimum units changed", code, minute, trade)
			}
			if code != "sz.000001" {
				if minute.List[0].Price != 500 || minute.List[0].Extended.OpenInterest != 123 ||
					trade.List[0].Price == nil || *trade.List[0].Price != 500 || trade.List[0].Extended.Price != 500000 {
					t.Fatal("extended fields/scales changed", minute, trade)
				}
				if wantDirection == 0 && trade.List[0].Extended.NatureName != "" {
					t.Fatal("unsupported direction has a trade nature", trade.List[0].Extended)
				}
			} else if trade.List[0].Price == nil || *trade.List[0].Price != 10 ||
				trade.List[0].Amount == nil || *trade.List[0].Amount != 1000 ||
				trade.List[0].Standard.Volume != wantTrade || minute.List[0].Standard.Number != wantMinute {
				t.Fatal("standard tick fields changed", minute, trade)
			}
		}
	}
}

func TestMarketClientCodesFilterGlobalPages(t *testing.T) {
	var pages atomic.Int32
	c := marketTestClient(t, nil, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:12]) == protocol.TypeExCount {
			data := make([]byte, 23)
			binary.LittleEndian.PutUint32(data[19:23], 801)
			return data
		}
		pages.Add(1)
		start := binary.LittleEndian.Uint32(b[:4])
		n := int(binary.LittleEndian.Uint16(b[4:6]))
		if (start != 0 && start != 800) || (start == 800 && n != 1) {
			t.Error("wrong global page", start, n)
		}
		data := make([]byte, 6+n*64)
		binary.LittleEndian.PutUint16(data[4:6], uint16(n))
		for j := 0; j < n; j++ {
			p := 6 + j*64
			data[p+1] = 74
			copy(data[p+5:p+14], "AAPL")
		}
		data[7] = 31 // 每页一个港股，其余为美股
		copy(data[11:20], "00700\x00\x00\x00\x00")
		return data
	})
	r, err := c.GetCodeAll(protocol.ExchangeHK)
	if err != nil || r.Count != 2 || pages.Load() != 2 {
		t.Fatal(r, err, pages.Load())
	}
	n, err := c.GetCount(protocol.ExchangeHK)
	if err != nil || n != 2 {
		t.Fatal("returned global ExCount as market count", n, err)
	}
}

func TestMarketClientLazyLifecycleAndFailures(t *testing.T) {
	c := newMarketClient()
	var dials atomic.Int32
	std := respondingStConn(t, func(_, _ []byte) []byte { return []byte{5, 0} })
	c.standard.dial = func(context.Context) (*StConn, error) { dials.Add(1); return std, nil }
	c.extended.dial = func(context.Context) (*ExConn, error) {
		t.Error("unused extended protocol was connected")
		return nil, io.ErrClosedPipe
	}
	c.SetTimeout(time.Second)
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if n, err := c.GetCount(protocol.ExchangeSZ); err != nil || n != 5 {
				t.Error(n, err)
			}
		}()
	}
	wg.Wait()
	if dials.Load() != 1 || std.waitTimeout != time.Second {
		t.Fatal("lazy connection was duplicated or lost timeout")
	}
	for n := 0; n < 4; n++ {
		wg.Add(1)
		go func() { defer wg.Done(); c.Close() }()
	}
	wg.Wait()
	if _, err := c.GetCount(protocol.ExchangeSZ); !errors.Is(err, net.ErrClosed) || dials.Load() != 1 {
		t.Fatal("closed facade reopened", err)
	}
	f := marketTestClient(t, func(_ []byte, b []byte) []byte {
		return testQuoteResponse(b)
	}, func(_, _ []byte) []byte { return nil })
	if r, err := f.GetQuote("sz.000001", "hk/stock.00700"); err == nil || r != nil {
		t.Fatal("mixed failure returned partial quotes", r, err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if f.standard.link == nil || f.extended.link == nil {
		t.Fatal("mixed request did not reach both connections")
	}
	for _, link := range []*conn{f.standard.link.conn, f.extended.link.conn} {
		select {
		case <-link.Done():
		default:
			t.Error("facade left a connection running")
		}
	}
}

func TestMarketClientValidationBeforeDial(t *testing.T) {
	c := marketTestClient(t, nil, nil)
	oversized := make([]string, 9361)
	for j := range oversized {
		oversized[j] = "sz.000001"
	}
	checks := []func() error{
		func() error { _, e := c.GetKlineDay("hk.1234567890", 0, 1); return e },
		func() error { _, e := c.GetKlineDay("sz.000001", 0, 801); return e },
		func() error { _, e := c.GetKline(12, "sz.000001", 0, 1); return e },
		func() error { _, e := c.GetHistoryMinute("20260230", "hk.00700"); return e },
		func() error { _, e := c.GetHistoryTrade("", "hk.00700", 0, 1); return e },
		func() error { _, e := c.GetTrade("sz.000001", 0, 0); return e },
		func() error { _, e := c.GetQuote("sz.000001", "hk.invalid$"); return e },
		func() error { _, e := c.GetCodeAll(255); return e },
		func() error { _, e := c.GetQuote(oversized...); return e },
	}
	for j, check := range checks {
		if err := check(); err == nil {
			t.Errorf("validation %d passed", j)
		}
	}
	for _, code := range []string{"ANT", "SHOP", "BRK.B", "usANT", "cff/IF2609", "CSI000300", "sh/index.600000", "sh/stock.000001", "00001", "399001", "hk00700", "SH/INDEX.600000", "600000.sh", "600000.1", "00700.31"} {
		if _, err := c.GetQuote(code); err == nil {
			t.Errorf("GetQuote(%q) accepted an invalid security code", code)
		}
	}
}

func TestMarketClientMinuteCategories(t *testing.T) {
	c := marketTestClient(t, func(_ []byte, b []byte) []byte {
		if b[8] != 7 {
			t.Error("standard minute category", b[8])
		}
		return []byte{0, 0}
	}, func(_ []byte, b []byte) []byte {
		if binary.LittleEndian.Uint16(b[10:12]) != 8 {
			t.Error("extended minute category", b)
		}
		return make([]byte, 20)
	})
	for _, code := range []string{"sz.000001", "sh.000001", "hk/stock.00700", "cff.IF2609", "us.AAPL"} {
		r, err := c.GetKlineMinute(code, 0, 1)
		if err != nil || r.Count != 0 {
			t.Fatal(code, r, err)
		}
	}
}

func TestMarketClientDialFailureDoesNotPoisonOtherProtocol(t *testing.T) {
	c := newMarketClient()
	std := respondingStConn(t, func(_, _ []byte) []byte { return []byte{2, 0} })
	c.standard.dial = func(context.Context) (*StConn, error) { return std, nil }
	c.extended.dial = func(context.Context) (*ExConn, error) { return nil, io.ErrClosedPipe }
	defer c.Close()
	if _, err := c.GetKlineDay("hk.00700", 0, 1); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	if n, err := c.GetCount(protocol.ExchangeSZ); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}

func TestMarketClientCapturedHKDay(t *testing.T) {
	const raw = "1f30303730300000000004000100000000000100912835010180cf4367e6d4436766cf436766d443064e0050c11d0300d07c0f4a"
	data, err := hex.DecodeString(raw)
	if err != nil {
		t.Fatal(err)
	}
	c := marketTestClient(t, nil, func(_ []byte, b []byte) []byte {
		if b[0] != 31 || binary.LittleEndian.Uint16(b[10:12]) != 4 {
			t.Error("captured request mismatch")
		}
		return data
	})
	r, err := c.GetKlineDay("hk/stock.00700", 0, 1)
	if err != nil || r.Count != 1 || r.List[0].Volume != 20422500 {
		t.Fatal("captured Tencent cross-validation sample changed", r, err)
	}
	// HKEX Daily Quotations, 2026-10-09, HKD turnover rounded to wire precision.
	const hkexAmount = 8_610_387_928
	if amount := r.List[0].Amount; amount == nil || *amount != float64(float32(hkexAmount)) {
		t.Fatalf("HK00700 day amount = %v, want %v HKD", amount, float64(float32(hkexAmount)))
	}
	t.Logf("2026-10-09 HK00700: volume=%d shares, amount=%.0f HKD", r.List[0].Volume, *r.List[0].Amount)
}

func extendedKlineAmountClient(t *testing.T, bits uint32) *MarketClient {
	t.Helper()
	return marketTestClient(t, nil, func(h, b []byte) []byte {
		bar := testExtendedBar(0)
		category := uint8(binary.LittleEndian.Uint16(b[10:12]))
		if protocol.IsIntraday(category) {
			binary.LittleEndian.PutUint16(bar[20:22], (2026-2004)*2048+1117)
			binary.LittleEndian.PutUint16(bar[22:24], 15*60+58)
		} else {
			binary.LittleEndian.PutUint32(bar[20:24], 20261117)
		}
		binary.LittleEndian.PutUint32(bar[40:44], bits)
		if binary.LittleEndian.Uint16(h[10:12]) == protocol.TypeExBarsRange {
			return bar[6:] // 区间协议的响应头短 6 字节，记录布局一致。
		}
		return bar
	})
}

func TestExtendedKlineSharedPosition(t *testing.T) {
	checkAmountError := func(got *KlineResp, err error) {
		t.Helper()
		if got != nil || err == nil || !strings.Contains(err.Error(), "us.AAPL") ||
			!strings.Contains(err.Error(), "2026-11-17 15:58") || !strings.Contains(err.Error(), "成交额无效") {
			t.Errorf("expected invalid amount with instrument and bar time, got %v, %v", got, err)
		}
	}
	check := func(r *KlineResp) {
		t.Helper()
		if r.List[0].Extended.Amount != 0 {
			t.Errorf("持仓被解读为成交额: %v", r.List[0].Extended.Amount)
		}
		if _, err := json.Marshal(r); err != nil {
			t.Error(err)
		}
	}
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		bits := math.Float32bits(float32(value))
		c := extendedKlineAmountClient(t, bits)
		checkAmountError(c.GetKline(protocol.TypeKlineMinute, "us.AAPL", 0, 1))
		checkAmountError(c.GetKlineRange("us.AAPL", "20261117", "20261117"))
		got, err := c.GetKline(protocol.TypeKlineMinute, "cff.IF2609", 0, 1)
		if err != nil || len(got.List) != 1 || got.List[0].Amount != nil || got.List[0].Extended.Position != bits {
			t.Fatalf("lost position %08x: %v, %v", bits, got, err)
		}
		check(got)
		got, err = c.GetKlineRange("cff.IF2609", "20261117", "20261117")
		if err != nil || len(got.List) != 1 || got.List[0].Amount != nil || got.List[0].Extended.Position != bits || got.List[0].Extended.Price != 10.75 {
			t.Fatalf("lost range position %08x: %v, %v", bits, got, err)
		}
		check(got)
	}
}

func TestMarketClientExtendedKlineAmount(t *testing.T) {
	const amount float32 = 34_495_488 // 腾讯控股 2026-11-17 15:58 的通达信原值。
	c := extendedKlineAmountClient(t, math.Float32bits(amount))
	for _, tc := range []struct {
		code     string
		category uint8
		hasRange bool
		known    bool
		volume   int64
	}{
		{"hk/stock.00700", protocol.TypeKlineMinute, true, true, 45_600},
		{"hk/stock.00700", protocol.TypeKline5Minute, false, true, 45_600},
		{"hk/stock.00700", protocol.TypeKline15Minute, false, true, 45_600},
		{"hk/stock.00700", protocol.TypeKlineWeek, false, true, 4_560_000},
		{"hk/stock.00700", protocol.TypeKlineMonth, false, true, 4_560_000},
		{"hk/stock.00700", protocol.TypeKlineQuarter, false, true, 4_560_000},
		{"hk/stock.00700", protocol.TypeKlineYear, false, true, 4_560_000},
		{"hk/fund.02800", protocol.TypeKlineMinute, true, true, 45_600},
		{"hk/fund.02800", protocol.TypeKlineWeek, false, true, 4_560_000},
		{"us.AAPL", protocol.TypeKlineMinute2, true, true, 456},
		{"us.AAPL", protocol.TypeKline30Minute, false, true, 456},
		{"us.AAPL", protocol.TypeKline60Minute, false, true, 456},
		{"us.AAPL", protocol.TypeKlineWeek, false, true, 45_600},
		{"us.AAPL", protocol.TypeKlineMonth, false, true, 45_600},
		{"us.AAPL", protocol.TypeKlineQuarter, false, true, 45_600},
		{"us.AAPL", protocol.TypeKlineYear, false, true, 45_600},
		{"cff.IF2609", protocol.TypeKlineMinute, true, false, 456},
		{"cff.IF2609", protocol.TypeKlineWeek, false, false, 456},
	} {
		check := func(r *KlineResp, err error) {
			t.Helper()
			if err != nil || r.Count != 1 {
				t.Fatalf("%s category %d: count or error: %v %v", tc.code, tc.category, r, err)
			}
			got := r.List[0].Amount
			if raw := r.List[0].Extended; raw.Position != math.Float32bits(amount) || (!tc.known && raw.Amount != 0) || (tc.known && raw.Amount != float64(amount)) {
				t.Fatalf("%s category %d: position or raw amount changed: %+v", tc.code, tc.category, raw)
			}
			if !tc.known && got != nil || tc.known && (got == nil || *got != float64(amount)) {
				t.Fatalf("%s category %d: unexpected amount: %v, expected available: %t", tc.code, tc.category, got, tc.known)
			}
			if r.List[0].Volume != tc.volume {
				t.Fatalf("%s category %d: volume %d, want %d", tc.code, tc.category, r.List[0].Volume, tc.volume)
			}
		}
		check(c.GetKline(tc.category, tc.code, 0, 1))
		if tc.hasRange {
			check(c.GetKlineRange(tc.code, "20261117", "20261117"))
		}
	}
}

func TestMarketClientKlinePagination(t *testing.T) {
	var calls atomic.Int32
	latest := time.Date(2026, 10, 9, 0, 0, 0, 0, time.UTC)
	c := marketTestClient(t, nil, func(_, b []byte) []byte {
		calls.Add(1)
		start := int(binary.LittleEndian.Uint32(b[14:18]))
		n := 700
		if start != 0 {
			n = 1
		}
		data := make([]byte, 20+n*32)
		binary.LittleEndian.PutUint16(data[18:20], uint16(n))
		for j := 0; j < n; j++ {
			y, m, d := latest.AddDate(0, 0, j+1-start-n).Date()
			bar := testExtendedBar(uint32(y*10000 + int(m)*100 + d))
			binary.LittleEndian.PutUint32(bar[44:48], uint32(1000-start-n+j))
			copy(data[20+j*32:], bar[20:])
		}
		return data
	})
	r, err := c.GetKlineUntil(9, "hk/stock.00700", func(k Kline) bool { return k.Volume == 29900 })
	if err != nil || r.Count != 701 || r.List[0].Volume != 29900 || r.List[700].Volume != 99900 || calls.Load() != 2 {
		t.Fatal("pagination order/inclusive boundary changed", r, err)
	}
}

func TestMarketClientSlowDialKeepsOtherProtocolUsable(t *testing.T) {
	c := newMarketClient()
	std := respondingStConn(t, func(_, _ []byte) []byte { return []byte{2, 0} })
	c.standard.dial = func(context.Context) (*StConn, error) { return std, nil }
	if _, err := c.GetCount(protocol.ExchangeSZ); err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	dialDone := make(chan error, 1)
	c.extended.dial = func(context.Context) (*ExConn, error) {
		close(started)
		<-release
		return nil, io.ErrClosedPipe
	}
	go func() { _, err := c.GetKlineDay("hk/stock.00700", 0, 1); dialDone <- err }()
	<-started
	t.Cleanup(func() { close(release); <-dialDone; c.Close() })
	queryDone := make(chan error, 1)
	go func() { _, err := c.GetCount(protocol.ExchangeSZ); queryDone <- err }()
	select {
	case err := <-queryDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("slow extended dial blocked the existing standard connection")
	}
	setDone := make(chan struct{})
	go func() { c.SetTimeout(3 * time.Second); close(setDone) }()
	select {
	case <-setDone:
	case <-time.After(time.Second):
		t.Fatal("slow extended dial blocked SetTimeout")
	}
}

func TestMarketClientCloseDuringDialDiscardsLateConnection(t *testing.T) {
	c := newMarketClient()
	std := respondingStConn(t, func(_, _ []byte) []byte { return []byte{2, 0} })
	ex := respondingExConn(t, func(_, _ []byte) []byte { return make([]byte, 20) })
	c.standard.dial = func(context.Context) (*StConn, error) { return std, nil }
	if _, err := c.GetCount(protocol.ExchangeSZ); err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	dialDone := make(chan error, 1)
	c.extended.dial = func(context.Context) (*ExConn, error) { close(started); <-release; return ex, nil }
	go func() { _, err := c.GetKlineDay("hk/stock.00700", 0, 1); dialDone <- err }()
	<-started
	closeDone := make(chan error, 1)
	go func() { closeDone <- c.Close() }()
	var released sync.Once
	releaseDial := func() { released.Do(func() { close(release) }) }
	t.Cleanup(func() { releaseDial(); c.Close() })
	select {
	case <-std.Done():
	case <-time.After(time.Second):
		t.Fatal("Close did not release the existing connection during a slow dial")
	}
	select {
	case <-closeDone:
		t.Fatal("Close returned before the pending dial could be cleaned up")
	default:
	}
	releaseDial()
	if err := <-dialDone; !errors.Is(err, net.ErrClosed) {
		t.Fatal("late connection was published", err)
	}
	if err := <-closeDone; err != nil {
		t.Fatal(err)
	}
	select {
	case <-ex.Done():
	default:
		t.Fatal("late connection leaked")
	}
	if c.extended.link != nil {
		t.Fatal("closed facade retained the late connection")
	}
}

func TestMarketClientTimeoutChangedDuringDial(t *testing.T) {
	c := newMarketClient()
	ex := respondingExConn(t, func(_, _ []byte) []byte { return make([]byte, 20) })
	started, release := make(chan struct{}), make(chan struct{})
	c.extended.dial = func(context.Context) (*ExConn, error) { close(started); <-release; return ex, nil }
	dialDone := make(chan error, 1)
	go func() { _, err := c.connection(protocol.ExchangeHK); dialDone <- err }()
	<-started
	var released sync.Once
	releaseDial := func() { released.Do(func() { close(release) }) }
	t.Cleanup(func() { releaseDial(); c.Close() })
	setDone := make(chan struct{})
	go func() { c.SetTimeout(3 * time.Second); close(setDone) }()
	select {
	case <-setDone:
	case <-time.After(time.Second):
		t.Fatal("SetTimeout blocked during dial")
	}
	releaseDial()
	if err := <-dialDone; err != nil {
		t.Fatal(err)
	}
	if ex.waitTimeout != 3*time.Second {
		t.Fatal("new connection lost the latest timeout", ex.waitTimeout)
	}
}

func TestMarketClientCloseDuringTypedNilDial(t *testing.T) {
	c := newMarketClient()
	started, release := make(chan struct{}), make(chan struct{})
	c.standard.dial = func(context.Context) (*StConn, error) {
		close(started)
		<-release
		return (*StConn)(nil), nil
	}
	queryDone := make(chan error, 1)
	go func() { _, err := c.GetCount(protocol.ExchangeSZ); queryDone <- err }()
	<-started
	closeDone := make(chan error, 1)
	go func() { closeDone <- c.Close() }()
	// Wait until Close has marked the facade closed before releasing the dial.
	for {
		c.mu.Lock()
		closed := c.closed
		c.mu.Unlock()
		if closed {
			break
		}
		time.Sleep(time.Millisecond)
	}
	close(release)
	if err := <-queryDone; !errors.Is(err, net.ErrClosed) {
		t.Fatal(err)
	}
	if err := <-closeDone; err != nil {
		t.Fatal(err)
	}
}

func interfaceFinanceResponse(b []byte) []byte {
	r := make([]byte, 145)
	r[2] = b[2]
	copy(r[3:9], b[3:9])
	binary.LittleEndian.PutUint32(r[9:], math.Float32bits(2))
	binary.LittleEndian.PutUint16(r[15:], 1)
	binary.LittleEndian.PutUint32(r[25:], math.Float32bits(3))
	binary.LittleEndian.PutUint32(r[29:], math.Float32bits(1966))
	binary.LittleEndian.PutUint32(r[33:], math.Float32bits(-1.5))
	binary.LittleEndian.PutUint32(r[37:], math.Float32bits(12.5))
	binary.LittleEndian.PutUint32(r[49:], math.Float32bits(0.25))
	binary.LittleEndian.PutUint32(r[53:], math.Float32bits(4.5))
	binary.LittleEndian.PutUint32(r[69:], math.Float32bits(6))
	binary.LittleEndian.PutUint32(r[77:], math.Float32bits(-0.5))
	binary.LittleEndian.PutUint32(r[85:], math.Float32bits(96))
	binary.LittleEndian.PutUint32(r[89:], math.Float32bits(18))
	binary.LittleEndian.PutUint32(r[93:], math.Float32bits(8.75))
	binary.LittleEndian.PutUint32(r[109:], math.Float32bits(4))
	binary.LittleEndian.PutUint32(r[113:], math.Float32bits(-2.5))
	binary.LittleEndian.PutUint32(r[125:], math.Float32bits(8))
	binary.LittleEndian.PutUint32(r[129:], math.Float32bits(7.5))
	binary.LittleEndian.PutUint32(r[137:], math.Float32bits(3.125))
	binary.LittleEndian.PutUint32(r[141:], math.Float32bits(9))
	return r
}

func TestFinanceRejectsMismatchedResponse(t *testing.T) {
	for _, tc := range []struct {
		market uint8
		code   string
	}{
		{protocol.ExchangeSH.Uint8(), "600000"},
		{protocol.ExchangeSZ.Uint8(), "600519"},
	} {
		c := respondingStConn(t, func(_, b []byte) []byte {
			r := interfaceFinanceResponse(b)
			r[2] = tc.market
			copy(r[3:9], tc.code)
			return r
		})
		if got, err := c.GetFinanceInfo("sh/stock.600519"); err == nil || got != nil {
			t.Errorf("accepted finance response %d.%s: %v, %v", tc.market, tc.code, got, err)
		}
	}
}

func TestFinanceRejectsWrongResponseType(t *testing.T) {
	c := respondingStConn(t, func(h, _ []byte) []byte {
		binary.LittleEndian.PutUint16(h[10:12], protocol.TypeCount)
		return []byte{1, 0}
	})
	if got, err := c.GetFinanceInfo("sh.600519"); err == nil || got != nil {
		t.Fatal(got, err)
	}
}

func TestFinanceRejectsBondBeforeWrite(t *testing.T) {
	var requests atomic.Int32
	c := respondingStConn(t, func(_, b []byte) []byte {
		requests.Add(1)
		return interfaceFinanceResponse(b)
	})
	if got, err := c.GetFinanceInfo("sz127045"); err == nil || got != nil || requests.Load() != 0 {
		t.Fatal(got, err, requests.Load())
	}
}

func TestClientInterfaceRoutesStandardCapabilities(t *testing.T) {
	for _, i := range []protocol.Instrument{
		{Exchange: protocol.ExchangeSZ, Code: "000001"},
		{Exchange: protocol.ExchangeSH, Code: "600000"},
	} {
		t.Run(i.String(), func(t *testing.T) { testClientInterfaceRoutesStandardCapabilities(t, i) })
	}
}

func testClientInterfaceRoutesStandardCapabilities(t *testing.T, i protocol.Instrument) {
	t.Helper()
	code := i.CodeKey()
	market := i.Exchange.Uint8()
	api := NewClient(WithRedial(false))
	m, ok := api.(*MarketClient)
	if !ok {
		t.Fatal("factory did not return unified implementation")
	}
	t.Cleanup(func() { api.Close() })
	var std, ex atomic.Int32
	m.standard.dial = func(context.Context) (*StConn, error) {
		return respondingStConn(t, func(h, b []byte) []byte {
			std.Add(1)
			switch binary.LittleEndian.Uint16(h[10:]) {
			case protocol.TypeQuote:
				return testQuoteResponse(b)
			case protocol.TypeFinance:
				if b[2] != market || string(b[3:9]) != i.Code {
					t.Error("wrong finance market or code", b)
				}
				return interfaceFinanceResponse(b)
			case protocol.TypeF10Category:
				if binary.LittleEndian.Uint16(b) != uint16(market) || string(b[2:8]) != i.Code {
					t.Error("wrong F10 category market or code", b)
				}
				r := make([]byte, 154)
				r[0] = 1
				copy(r[2:], "About")
				copy(r[66:], "info.txt")
				binary.LittleEndian.PutUint32(r[146:], 7)
				binary.LittleEndian.PutUint32(r[150:], 4)
				return r
			case protocol.TypeF10:
				if binary.LittleEndian.Uint16(b) != uint16(market) || string(b[2:8]) != i.Code || string(b[10:18]) != "info.txt" || binary.LittleEndian.Uint32(b[90:]) != 7 || binary.LittleEndian.Uint32(b[94:]) != 4 {
					t.Error("F10 request changed", b)
				}
				r := make([]byte, 16)
				copy(r, b[:8])
				binary.LittleEndian.PutUint16(r[10:], 4)
				copy(r[12:], "info")
				return r
			case protocol.TypeGbbq:
				return make([]byte, 11)
			case protocol.TypeCallAuction:
				return []byte{0, 0}
			case protocol.TypeBlockInfo:
				return []byte{4, 0, 0, 0, 'd', 'a', 't', 'a'}
			default:
				t.Error("unexpected standard frame", h)
				return nil
			}
		}), nil
	}
	m.extended.dial = func(context.Context) (*ExConn, error) {
		return respondingExConn(t, func(h, b []byte) []byte {
			ex.Add(1)
			if binary.LittleEndian.Uint16(h[10:]) != protocol.TypeExQuote {
				t.Error("standard operation sent to extension")
			}
			r := make([]byte, 150)
			copy(r, b)
			binary.LittleEndian.PutUint32(r[30:], math.Float32bits(10))
			return r
		}), nil
	}
	api.SetTimeout(time.Second)
	quotes, err := api.GetQuote("sz.000001", "hk/stock.00700")
	if err != nil || len(quotes) != 2 {
		t.Fatal(quotes, err)
	}
	f, err := api.GetFinanceInfo(code)
	if err != nil || f.LiuTongGuBen != 20_000 || f.ZongGuBen != 30_000 ||
		f.Industry != 1 || f.CSRCIndustryCode != 1966 ||
		f.TongQiJingLiRun != -1_500 || f.TongQiYingYeShouRu != 12_500 ||
		f.MeiGuShouYi != 0.25 || f.ShaoShuGuDongQuanYi != -500 || f.JingZiChan != 96_000 ||
		f.ZhuYingShouRu != 18_000 || f.YingYeChengBen != 8_750 ||
		f.JingYingXianJinLiu != 4_000 || f.ZongXianJinLiu != -2_500 || f.ShuiHouLiRun != 8_000 ||
		f.MeiGuJingZiChan != 3.125 || f.BaoLiu2 != 9 ||
		f.ZongZiChan != 4_500 || f.GuDongRenShu != 6 || f.JingLiRun != 7_500 {
		t.Fatal(f, err)
	}
	cats, err := api.GetF10Category(i.String())
	if err != nil || len(cats) != 1 || cats[0].Start != 7 || cats[0].Length != 4 {
		t.Fatal(cats, err)
	}
	info, err := api.GetF10(i.QueryCode(), protocol.F10CategoryName(cats[0].Name))
	if err != nil || info.Code != i.Code || len(info.Other) != 1 || info.Other[0].Category != "About" || info.Other[0].Text != "info" {
		t.Fatal(info, err)
	}
	if _, err = api.GetGbbq("sz.000001"); err != nil {
		t.Fatal(err)
	}
	if _, err = api.GetCallAuction("sz.000001"); err != nil {
		t.Fatal(err)
	}
	raw, err := api.GetReportFile("sample.txt")
	if err != nil || string(raw) != "data" {
		t.Fatal(raw, err)
	}
	if std.Load() != 8 || ex.Load() != 1 {
		t.Fatal("wrong routing", std.Load(), ex.Load())
	}
	if err = api.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = api.GetFinanceInfo(code); err == nil {
		t.Fatal("closed facade queried finance")
	}
	if std.Load() != 8 {
		t.Fatal("query wrote after Close")
	}
}

func TestGetF10(t *testing.T) {
	gbk := func(s string) []byte {
		b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	contents := [][]byte{
		gbk("【1.基本资料】\n│公司名称│示例股份│"),
		gbk("公司报道☆ ◇600000 示例股份 更新日期：2026-12-26◇\n  2026-12-25 12:30│报道标题\n正文"),
	}
	cats := make([]byte, 2+152*len(contents))
	cats[0] = byte(len(contents))
	for i, name := range []string{"公司概况", "公司报道"} {
		cat := cats[2+152*i:]
		copy(cat, gbk(name))
		copy(cat[64:], "file.txt")
		binary.LittleEndian.PutUint32(cat[144:], uint32(100*i))
		binary.LittleEndian.PutUint32(cat[148:], uint32(len(contents[i])))
	}
	var dirs, requests atomic.Int32
	var c Client = marketTestClient(t, func(h, b []byte) []byte {
		if protocol.Uint16(h[10:]) == protocol.TypeF10Category {
			dirs.Add(1)
			return cats
		}
		requests.Add(1)
		offset := protocol.Uint32(b[90:94])
		if offset != 0 && offset != 100 {
			t.Errorf("unexpected offset %d", offset)
			return nil
		}
		payload := contents[offset/100]
		r := make([]byte, 12+len(payload))
		copy(r, b[:8])
		binary.LittleEndian.PutUint16(r[10:], uint16(len(payload)))
		copy(r[12:], payload)
		return r
	}, nil)
	defer c.Close()
	f, err := c.GetF10("sh.600000")
	if err != nil || f.Profile.CompanyName != "示例股份" || len(f.News.Items) != 1 || f.News.Items[0].Title != "报道标题" || len(f.Categories) != 2 || f.Finance != nil {
		t.Fatal(f, err)
	}
	f, err = c.GetF10("sh.600000", protocol.F10CategoryNews)
	if err != nil || f.Profile != nil || f.News == nil || len(f.News.Items) != 1 || f.News.Items[0].Text != "正文" ||
		len(f.Categories) != 1 || f.Categories[0].Name != protocol.F10CategoryNews {
		t.Fatal(f, err)
	}
	// 参数顺序和重复项不影响目录顺序，也不会重复请求正文。
	selected := []protocol.F10CategoryName{protocol.F10CategoryNews, protocol.F10CategoryProfile, protocol.F10CategoryNews}
	f, err = c.GetF10("sh.600000", selected...)
	if err != nil || f.Profile == nil || f.News == nil || f.Finance != nil || len(f.Categories) != 2 ||
		f.Categories[0].Name != protocol.F10CategoryProfile || f.Categories[1].Name != protocol.F10CategoryNews {
		t.Fatal(f, err)
	}
	if f, err = c.GetF10("sh.600000", protocol.F10CategoryProfile, "错误分类"); err == nil || f != nil {
		t.Fatal(f, err)
	}
	if dirs.Load() != 4 || requests.Load() != 5 {
		t.Fatalf("directories=%d content=%d", dirs.Load(), requests.Load())
	}
}

func TestGetF10ProfileSegments(t *testing.T) {
	gbk := func(s string) []byte {
		b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	const start = 100
	text := gbk("【基本资料】\n│证券代码│600519│公司名称│示例公司│\n【发行和交易】\n│发行价格(元)│31.39│")
	split := len(gbk("【基本资料】\n│证券代码│600519│公司名称│")) + 1
	cats := make([]byte, 2+2*152)
	cats[0] = 2
	copy(cats[2:], gbk("财务分析"))
	cat := cats[2+152:]
	copy(cat, gbk("公司概况"))
	copy(cat[64:], "600519.txt")
	binary.LittleEndian.PutUint32(cat[144:], start)
	binary.LittleEndian.PutUint32(cat[148:], uint32(len(text)))

	for _, mode := range []string{"client", "conn", "SendFrame", "missing", "empty", "oversize", "wrong-code", "wrong-text"} {
		t.Run(mode, func(t *testing.T) {
			respond := func(h, b []byte) []byte {
				if protocol.Uint16(b[:2]) != 1 || string(b[2:8]) != "600519" {
					t.Error("wrong security")
				}
				if protocol.Uint16(h[10:]) == protocol.TypeF10Category {
					if mode == "missing" {
						return []byte{0, 0}
					}
					return cats
				}
				offset := int(protocol.Uint32(b[90:94])) - start
				if string(b[10:20]) != "600519.txt" || int(protocol.Uint32(b[94:98])) != len(text)-offset ||
					(offset != 0 && offset != split) {
					t.Errorf("unexpected request %x", b)
					return nil
				}
				chunk := text[:split]
				if offset == split {
					chunk = text[split:]
					switch mode {
					case "empty":
						chunk = nil
					case "oversize":
						chunk = text
					}
				}
				r := make([]byte, 12+len(chunk)+1)
				copy(r, b[:8])
				binary.LittleEndian.PutUint16(r[10:], uint16(len(chunk)))
				copy(r[12:], chunk)
				if mode == "wrong-code" {
					copy(r[2:], "600000")
				}
				if mode == "wrong-text" {
					copy(r[12:], strings.Replace(string(chunk), "600519", "600000", 1))
				}
				return r
			}
			if mode == "SendFrame" {
				c := respondingStConn(t, respond)
				defer c.Close()
				cache := &protocol.F10Cache{
					Instrument: protocol.Instrument{Exchange: protocol.ExchangeSH, Code: "600519"},
					Category:   protocol.F10Entry{Name: "公司概况", Filename: "600519.txt", Start: start, Length: uint32(len(text))},
				}
				for n := 1; n <= 2; n++ {
					frame, err := cache.Frame()
					if err != nil {
						t.Fatal(err)
					}
					result, err := c.SendFrame(frame, cache)
					if err != nil {
						t.Fatal(err)
					}
					f := result.(*protocol.F10)
					if n == 1 && f != nil {
						t.Fatalf("首帧尚未收齐，得到 %+v", f)
					}
					if n == 2 && (f == nil || f.Profile == nil || f.Profile.CompanyName != "示例公司") {
						t.Fatalf("第二帧未得到完整的公司概况，得到 %+v", f)
					}
				}
				return
			}
			var c StClient
			if mode == "client" {
				c = marketTestClient(t, respond, nil)
			} else {
				c = respondingStConn(t, respond)
			}
			defer c.Close()
			f, err := c.GetF10("sh.600519", protocol.F10CategoryProfile)
			if mode != "client" && mode != "conn" {
				if err == nil || f != nil {
					t.Fatal(f, err)
				}
				return
			}
			if err != nil || f == nil || f.Profile == nil || f.Finance != nil || len(f.Categories) != 1 {
				t.Fatal(f, err)
			}
			if p := f.Profile; p.CompanyName != "示例公司" || p.IssuePrice == nil || *p.IssuePrice != 31.39 {
				t.Fatal(p)
			}
		})
	}
}

func TestClientInterfaceRejectsInvalidStandardRequestsBeforeDial(t *testing.T) {
	unified := NewClient()
	defer unified.Close()
	m := unified.(*MarketClient)
	var dials atomic.Int32
	m.standard.dial = func(context.Context) (*StConn, error) { dials.Add(1); return nil, io.ErrClosedPipe }
	if _, err := unified.GetFinanceInfo("hk.00700"); err == nil {
		t.Fatal("HK finance accepted")
	}
	if _, err := unified.GetFinanceInfo("sh/bond.113052"); err == nil {
		t.Fatal("convertible bond finance accepted")
	}
	if _, err := unified.GetF10("sz.too-long", protocol.F10CategoryProfile); err == nil {
		t.Fatal("invalid code accepted")
	}
	if _, err := unified.GetF10("hk.00700"); err == nil {
		t.Fatal("HK F10 accepted")
	}
	if _, err := unified.GetF10Category("hk.00700"); err == nil {
		t.Fatal("HK F10 directory accepted")
	}
	if _, err := unified.GetGbbq("us.AAPL"); err == nil {
		t.Fatal("US equity data accepted")
	}
	if dials.Load() != 0 {
		t.Fatal("invalid request opened a connection")
	}
	if r, err := unified.GetReportFile("a"); r != nil || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("dial failure swallowed", r, err)
	}
}

func TestClientInterfaceCloseStopsReconnection(t *testing.T) {
	native := pipeTestClient(t, false, func(s net.Conn) {
		for {
			h, _, err := readTestFrame(s)
			if err != nil {
				return
			}
			if binary.LittleEndian.Uint32(h[1:]) == 0 {
				continue
			}
			if writeTestResponse(s, h, []byte{1, 0}) != nil {
				return
			}
		}
	}, WithRedial(true))
	var api CommonClient = native.protocolClient
	if _, err := api.GetCount(protocol.ExchangeSZ); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for j := 0; j < 8; j++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- api.Close() }()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("interface Close did not end lifecycle")
	}
	for j := 0; j < 8; j++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-native.native.Runner2.Done():
	default:
		t.Fatal("Close left reconnect loop running")
	}
	if _, err := api.GetMarkets(); err == nil {
		t.Fatal("closed native interface remained usable")
	}
}

func TestMarketClientUsesProtocolImplementations(t *testing.T) {
	m := marketTestClient(t, func(_, _ []byte) []byte { return nil }, func(_, _ []byte) []byte { return nil })
	std, err := m.connection(protocol.ExchangeSH)
	if err != nil {
		t.Fatal(err)
	}
	st, ok := std.(*StConn)
	if !ok || st.conn != m.standard.link.conn || st.quoteState != m.standard.link.quoteState {
		t.Fatalf("standard route lost connection or quote state: %T", std)
	}
	ex, err := m.connection(protocol.ExchangeHK)
	if err != nil {
		t.Fatal(err)
	}
	extended, ok := ex.(*ExConn)
	if !ok || extended.conn != m.extended.link.conn {
		t.Fatalf("extended route lost connection: %T", ex)
	}
}

func TestMarketClientRejectsNilConnection(t *testing.T) {
	m := newMarketClient()
	defer m.Close()
	m.standard.dial = func(context.Context) (*StConn, error) { return nil, nil }
	if link, err := m.connection(protocol.ExchangeSZ); err == nil || link != nil {
		t.Fatal("failed dial exposed a non-nil interface", link, err)
	}
	if _, err := m.GetCount(protocol.ExchangeSZ); err == nil || m.standard.link != nil {
		t.Fatal("empty standard connection was published", err)
	}
	m.extended.dial = func(context.Context) (*ExConn, error) { return nil, nil }
	if _, err := m.GetInstruments(); err == nil || m.extended.link != nil {
		t.Fatal("empty extended connection was published", err)
	}
}

func TestUnifiedMarketDiscovery(t *testing.T) {
	standard := protocol.StandardExchanges()
	std := respondingStConn(t, func(_, _ []byte) []byte { t.Error("static markets sent request"); return nil })
	r, err := std.GetMarkets()
	if err != nil || len(r) != len(standard) || len(r) < 3 || r[2].ShortName != "bj" || r[2].Extended != nil {
		t.Fatal(r, err)
	}
	for i, ex := range standard {
		if r[i].Market != uint16(ex) || r[i].Protocol != protocol.ProtocolStandard {
			t.Fatal(r[i], ex)
		}
	}
	c := marketTestClient(t, nil, func(h, _ []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) != protocol.TypeExMarkets {
			t.Error("unexpected request")
		}
		return testMarketTable()
	})
	r, err = c.GetMarkets()
	n := len(standard)
	if err != nil || len(r) != n+1 || r[n].Market != 200 || r[n].Protocol != protocol.ProtocolExtended || r[n].Extended.Category != 13 {
		t.Fatal(r, err)
	}
	if c.standard.link != nil {
		t.Fatal("discovery opened standard connection")
	}
	if _, err = c.GetCodeAll(200); err == nil {
		t.Fatal("discovered market silently enabled routing")
	}
	c.Close()
	if _, err = c.GetMarkets(); !errors.Is(err, net.ErrClosed) {
		t.Fatal(err)
	}
	std.Close()
	if _, err = std.GetMarkets(); !errors.Is(err, net.ErrClosed) {
		t.Fatal(err)
	}
	failed := newMarketClient()
	t.Cleanup(func() { failed.Close() })
	failed.extended.dial = func(context.Context) (*ExConn, error) { return nil, io.ErrUnexpectedEOF }
	if r, err = failed.GetMarkets(); !errors.Is(err, io.ErrUnexpectedEOF) || r != nil {
		t.Fatal("returned incomplete discovery", r, err)
	}
}

func TestMarketDiscoverySeparatesProtocols(t *testing.T) {
	c := marketTestClient(t, nil, func(_, _ []byte) []byte {
		// 扩展临时股与标准上海均使用编号 1。
		data := make([]byte, 2+64)
		binary.LittleEndian.PutUint16(data, 1)
		data[2], data[35] = 1, 1
		copy(data[36:38], "TP")
		return data
	})
	rows, err := c.GetMarkets()
	if err != nil {
		t.Fatal(err)
	}
	names := make(map[protocol.MarketProtocol]string)
	for _, row := range rows {
		if row.Market == 1 {
			names[row.Protocol] = row.ShortName
		}
	}
	if names[protocol.ProtocolStandard] != "sh" || names[protocol.ProtocolExtended] != "TP" {
		t.Fatalf("market 1 abbreviations: %v", names)
	}
}

func TestMarketDiscoveryTZAndBZ(t *testing.T) {
	c := marketTestClient(t, nil, func(_, _ []byte) []byte {
		data := make([]byte, 2+64*2)
		binary.LittleEndian.PutUint16(data, 2)
		for j, name := range []string{"TZ", "BZ"} {
			entry := data[2+64*j:]
			entry[0], entry[33] = 5, byte(68+j)
			copy(entry[34:36], name)
		}
		return data
	})
	rows, err := c.GetMarkets()
	start := len(protocol.StandardExchanges())
	if err != nil || len(rows) != start+2 {
		t.Fatal(rows, err)
	}
	for j, want := range []string{"tz", "bz"} {
		row := rows[start+j]
		if row.Protocol != protocol.ProtocolExtended || row.Market != uint16(68+j) || row.ShortName != want ||
			row.Extended == nil || row.Extended.ShortName != strings.ToUpper(want) {
			t.Fatalf("unexpected market %d: %+v", 68+j, row)
		}
	}
}

func TestUnifiedHongKongMarketAbbreviations(t *testing.T) {
	exchanges := []protocol.Exchange{protocol.ExchangeHK, protocol.ExchangeHKFund, protocol.ExchangeHI}
	wireNames := []string{"HK", "HF", "HI"}
	c := marketTestClient(t, nil, func(_, _ []byte) []byte {
		data := make([]byte, 2+64*len(exchanges))
		binary.LittleEndian.PutUint16(data, uint16(len(exchanges)))
		for n, ex := range exchanges {
			entry := data[2+n*64:]
			entry[0], entry[33] = 13, ex.Uint8()
			copy(entry[34:36], wireNames[n])
		}
		return data
	})
	got, err := c.GetMarkets()
	start := len(protocol.StandardExchanges())
	if err != nil || len(got) != start+len(exchanges) {
		t.Fatal(got, err)
	}
	for n, ex := range exchanges {
		row := got[start+n]
		if row.Market != uint16(ex) || row.ShortName != "hk" || row.Extended.ShortName != wireNames[n] {
			t.Fatalf("abbreviation for %d: %+v", ex, row)
		}
	}
}

func TestMarketClientCloseCancelsInitialRetry(t *testing.T) {
	previous, previousEx := Hosts, ExHosts
	listener := localDialListener(t)
	addr := listener.Addr().String()
	listener.Close()
	Hosts, ExHosts = Addrs{addr}, Addrs{addr}
	t.Cleanup(func() { Hosts, ExHosts = previous, previousEx })
	for _, exchange := range []protocol.Exchange{protocol.ExchangeSZ, protocol.ExchangeHK} {
		t.Run(exchange.String(), func(t *testing.T) {
			started := make(chan struct{})
			var once sync.Once
			c := newMarketClient(func(native *client.Client) {
				native.OnReconnect(func(int) (time.Duration, error) {
					once.Do(func() { close(started) })
					return time.Hour, nil
				})
			}, WithDebug(false), WithLevel(LevelNone))
			queryDone := make(chan error, 1)
			go func() { _, err := c.connection(exchange); queryDone <- err }()
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("initial retry did not start")
			}
			closeDone := make(chan error, 1)
			go func() { closeDone <- c.Close() }()
			select {
			case err := <-closeDone:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				t.Fatal("Close did not cancel initial retry")
			}
			select {
			case err := <-queryDone:
				if !errors.Is(err, net.ErrClosed) {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				t.Fatal("initial query did not return")
			}
		})
	}
}

func TestMinuteStandardResponse(t *testing.T) {
	p := &protocol.PriceNumber{Time: "09:31", Price: 12.345, Number: 7}
	r := &MinuteResp{Count: 99, List: []Minute{{Standard: p}}}
	out, err := r.StandardResponse()
	if err != nil || out.Count != 1 || len(out.List) != 1 || out.List[0] != *p {
		t.Fatal(out, err)
	}
	for _, r := range []*MinuteResp{
		{Instrument: protocol.Instrument{Exchange: protocol.ExchangeHK}},
		{List: []Minute{{}}},
		{List: make([]Minute, 65536)},
	} {
		if out, err := r.StandardResponse(); out != nil || err == nil {
			t.Fatal("invalid conversion accepted", out, err)
		}
	}
	out, err = (&MinuteResp{}).StandardResponse()
	if err != nil || out.Count != 0 || len(out.List) != 0 {
		t.Fatal("empty result changed", out, err)
	}
}

func TestKlinesVolumeValidation(t *testing.T) {
	for _, tc := range []struct {
		volume, raw, want int64
		valid             bool
	}{
		{12300, 123, 12300, true},   // 股票原始量为百股，统一量为股。
		{12300, 12300, 12300, true}, // 原始解码已是最小单位的记录。
		{0, 0, 0, true},
		{12301, 123, 12301, true},
		{-100, 0, 0, false},
	} {
		r := &KlineResp{List: []Kline{{Volume: tc.volume, Standard: &protocol.Kline{Volume: tc.raw}}}}
		ks, err := r.Klines()
		if (err == nil) != tc.valid {
			t.Fatalf("volume=%d: %v", tc.volume, err)
		}
		if tc.valid && (ks[0].Volume != tc.want || r.List[0].Standard.Volume != tc.raw || r.List[0].Volume != tc.volume) {
			t.Fatal("incorrect or mutating conversion", ks)
		}
	}
}

func TestKlinesBeyondLegacyResponseCount(t *testing.T) {
	raw := &protocol.Kline{Volume: 20000, Close: 10.8, Amount: 216000}
	r := &KlineResp{List: make([]Kline, 65536)}
	for i := range r.List {
		r.List[i] = Kline{Volume: 20000, Standard: raw}
	}
	ks, err := r.Klines()
	if err != nil || len(ks) != len(r.List) {
		t.Fatalf("slice conversion failed: count=%d err=%v", len(ks), err)
	}
	if ks[0] == raw || ks[0].Volume != 20000 || raw.Volume != 20000 || ks[0].Close != 10.8 {
		t.Fatal("conversion changed raw fields", ks[0], raw)
	}
	if _, err := r.StandardResponse(); err == nil {
		t.Fatal("legacy uint16 response accepted too many records")
	}
	for _, bad := range []*KlineResp{
		{Instrument: protocol.Instrument{Exchange: protocol.ExchangeHK}},
		{List: []Kline{{Volume: 100}}},
	} {
		if _, err := bad.Klines(); err == nil {
			t.Fatal("unsupported source accepted")
		}
	}
}

func TestMarketClientDomesticCodeFormats(t *testing.T) {
	for _, tc := range []struct {
		market protocol.Exchange
		symbol string
		index  bool
		inputs []string
	}{
		{protocol.ExchangeSZ, "000001", false, []string{"000001", "SZ000001", "sz.000001", "sz/stock.000001"}},
		{protocol.ExchangeSH, "600000", false, []string{"600000", "sh600000", "sh.600000", "sh/stock.600000"}},
		{protocol.ExchangeBJ, "920000", false, []string{"920000", "bj920000", "bj.920000", "bj/stock.920000"}},
		{protocol.ExchangeSH, "000001", true, []string{"sh000001", "sh.000001", "sh/index.000001"}},
	} {
		want := protocol.Instrument{Exchange: tc.market, Code: tc.symbol}
		t.Run(want.String(), func(t *testing.T) {
			c := marketTestClient(t, func(h, b []byte) []byte {
				if binary.LittleEndian.Uint16(h[10:12]) != protocol.TypeKline || len(b) < 8 ||
					binary.LittleEndian.Uint16(b) != uint16(tc.market) || string(b[2:8]) != tc.symbol {
					t.Errorf("unexpected request type %x payload %x", h[10:12], b)
				}
				return testStandardBar(tc.index)
			}, nil)
			for _, input := range tc.inputs {
				r, err := c.GetKlineDay(input, 0, 1)
				if err != nil || r.Count != 1 || r.Instrument != want {
					t.Fatalf("GetKlineDay(%q): %v, %v", input, r, err)
				}
			}
		})
	}
}

func TestMarketClientCodeFormats(t *testing.T) {
	useTestHKStore(t)
	for _, tc := range []struct {
		market byte
		symbol string
		inputs []string
	}{
		{31, "00700", []string{"hk/stock.00700", "hk.00700"}},
		{49, "02800", []string{"hk/fund.02800", "hk.02800"}},
		{27, "HSI", []string{"hk/index.HSI", "hk.HSI"}},
		{74, "BRK.B", []string{"us/stock.BRK.B", "us.BRK.B"}},
	} {
		for _, input := range tc.inputs {
			t.Run(input, func(t *testing.T) {
				c := marketTestClient(t, nil, func(h, b []byte) []byte {
					if strings.HasPrefix(input, "hk.") && len(tc.symbol) == 5 && binary.LittleEndian.Uint16(h[10:12]) == protocol.TypeExQuote {
						data := make([]byte, 150)
						copy(data, b)
						if b[0] == tc.market {
							binary.LittleEndian.PutUint32(data[30:], math.Float32bits(10))
						}
						return data
					}
					if binary.LittleEndian.Uint16(h[10:12]) != protocol.TypeExBars ||
						b[0] != tc.market || strings.TrimRight(string(b[1:10]), "\x00") != tc.symbol {
						t.Errorf("unexpected request type %x payload %x", h[10:12], b)
					}
					return testExtendedBar(20261009)
				})
				r, err := c.GetKlineDay(input, 0, 1)
				if err != nil || r.Count != 1 || r.List[0].Close != 10.5 {
					t.Fatalf("GetKlineDay(%q): %v, %v", input, r, err)
				}
			})
		}
	}
}

func TestRegisteredMarketQueries(t *testing.T) {
	const id protocol.MarketID = "configuredex"
	if _, known := id.Exchange(); !known {
		m, err := protocol.NewMarket(protocol.MarketDef{
			Key: id, Exchange: 249, CodePattern: "[A-Z][a-z][0-9]{2}",
			DayVolumeScale: 10, MinuteVolumeScale: 2, AmountScale: 100,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := protocol.Register(m); err != nil {
			t.Fatal(err)
		}
	}
	c := marketTestClient(t, nil, func(h, body []byte) []byte {
		if body[0] != 249 || string(body[1:5]) != "Aa12" {
			t.Errorf("wrong custom route: %x", body)
		}
		if binary.LittleEndian.Uint32(body[14:18]) > 0 {
			return make([]byte, 20)
		}
		bar := testExtendedBar(20260105)
		binary.LittleEndian.PutUint32(bar[40:], math.Float32bits(1.25))
		if protocol.IsIntraday(body[10]) {
			binary.LittleEndian.PutUint16(bar[20:], (2026-2004)*2048+105)
			binary.LittleEndian.PutUint16(bar[22:], 571)
		}
		return bar
	})
	for _, input := range []string{"configuredex.Aa12"} {
		day, err := c.GetKlineDayAll(input)
		if err != nil || day.Count != 1 || day.List[0].Volume != 4560 ||
			day.List[0].Amount == nil || *day.List[0].Amount != 125 {
			t.Fatal(input, day, err)
		}
		minute, err := c.GetKlineMinuteAll(input)
		if err != nil || minute.Count != 1 || minute.List[0].Volume != 912 ||
			minute.List[0].Time != "2026-01-05 09:31" || minute.List[0].Amount == nil || *minute.List[0].Amount != 125 {
			t.Fatal(input, minute, err)
		}
	}
	if _, err := c.GetKlineWeek("configuredex.Aa12", 0, 1); err == nil {
		t.Fatal("undeclared period accepted")
	}
}

type standardRouteMarket protocol.MarketSpec

func (m standardRouteMarket) Info() protocol.MarketSpec { return protocol.MarketSpec(m) }

func (standardRouteMarket) Match(string) bool { return true }

func (standardRouteMarket) Resolve(c protocol.MarketCode, _ protocol.InstrumentSnapshot) (protocol.Instrument, error) {
	if len(c.Symbol) != 6 || strings.Trim(c.Symbol, "0123456789") != "" {
		return protocol.Instrument{}, errors.New("invalid standard symbol")
	}
	return protocol.Instrument{Exchange: c.Exchange, Code: c.Symbol}, nil
}

func (standardRouteMarket) Rules(protocol.Instrument) (protocol.InstrumentRules, error) {
	r := protocol.StockRules()
	r.Quote.UseCodeDecimals = true
	return r, nil
}

func TestNamelessMarketDoesNotCaptureBareCodes(t *testing.T) {
	const id protocol.MarketID = "emptyex"
	check := func() {
		t.Helper()
		for code, want := range map[string]string{"600000": "sh.600000", "000001": "sz.000001", "920000": "bj.920000"} {
			if i, err := protocol.ParseInstrument(code); err != nil || i.QueryCode() != want {
				t.Errorf("bare code %q resolved to %v, %v, want %s", code, i, err, want)
			}
		}
		for _, code := range []string{"899050", "HKL"} {
			if i, err := protocol.ParseInstrument(code); err == nil {
				t.Errorf("bare code %q resolved to %v", code, i)
			}
		}
	}
	check()
	if _, known := id.Exchange(); !known {
		m := standardRouteMarket{Prefix: "emptyex", Route: protocol.RouteInfo{ID: id, Exchange: 247, Protocol: protocol.ProtocolStandard}}
		if err := protocol.Register(m); err != nil {
			t.Fatal(err)
		}
	}
	check()
	i, err := protocol.ParseInstrument("emptyex.600000")
	if err != nil || i.Exchange != 247 || i.Code != "600000" {
		t.Fatal(i, err)
	}
	if _, err := protocol.ParseExchange(""); err == nil {
		t.Fatal("empty alias resolved to a market")
	}
}

func TestStandardQuotePreservesWireRoute(t *testing.T) {
	const primary, secondary protocol.MarketID = "stprobe/one", "stprobe/two"
	if _, known := primary.Exchange(); !known {
		if err := protocol.Register(
			standardRouteMarket{Prefix: "stprobe", Route: protocol.RouteInfo{ID: primary, Exchange: 239, Protocol: protocol.ProtocolStandard}},
			standardRouteMarket{Prefix: "stprobe", Route: protocol.RouteInfo{ID: secondary, Exchange: 238, Protocol: protocol.ProtocolStandard}},
		); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := protocol.MarketID("stprobe/stock").Product(); ok {
		t.Fatal("ambiguous stock key points to just one of two standard routes")
	}
	var codeRequests atomic.Int32
	c := marketTestClient(t, func(h, b []byte) []byte {
		switch binary.LittleEndian.Uint16(h[10:12]) {
		case protocol.TypeCode:
			if protocol.Uint16(b[2:]) != 0 {
				return []byte{0, 0}
			}
			codeRequests.Add(1)
			payload := make([]byte, 31)
			payload[0] = 1
			copy(payload[2:], "123456")
			switch b[0] {
			case 238:
				payload[22] = 4
			case 239:
				payload[22] = 2
			default:
				t.Errorf("wrong metadata route: %x", b)
			}
			return payload
		case protocol.TypeQuote:
			if len(b) != 31 || b[10] != 238 || b[17] != 239 || b[24] != 238 {
				t.Errorf("wrong quote packet: %x", b)
			}
			return testQuoteResponse(b)
		default:
			t.Errorf("unexpected request %x", h)
			return nil
		}
	}, nil)
	for range 2 {
		rows, err := c.GetQuote("stprobe/two.123456", "stprobe/one.123456", "stprobe/two.123456")
		if err != nil || len(rows) != 3 {
			t.Fatal(rows, err)
		}
		for j, want := range []struct {
			ex    protocol.Exchange
			price float64
		}{{238, 0.1}, {239, 10}, {238, 0.1}} {
			if rows[j].Instrument.Exchange != want.ex || rows[j].Price != want.price {
				t.Errorf("row %d: %+v; want %+v", j, rows[j], want)
			}
		}
	}
	if got := codeRequests.Load(); got != 2 {
		t.Fatalf("decimal requests = %d; want one per route", got)
	}

	routeClient := marketTestClient(t, func(h, b []byte) []byte {
		switch typ := binary.LittleEndian.Uint16(h[10:12]); typ {
		case protocol.TypeKline:
			if b[0] != 238 {
				t.Errorf("kline wire market = %d, want 238", b[0])
			}
			return testStandardBar(false)
		case protocol.TypeHistoryMinute:
			if b[4] != 238 {
				t.Errorf("history minute wire market = %d, want 238", b[4])
			}
			return make([]byte, 6)
		case protocol.TypeTrade:
			if b[0] != 238 {
				t.Errorf("trade wire market = %d, want 238", b[0])
			}
			return make([]byte, 2)
		case protocol.TypeHistoryTrade:
			if b[4] != 238 {
				t.Errorf("history trade wire market = %d, want 238", b[4])
			}
			return make([]byte, 6)
		case protocol.TypeCallAuction:
			if b[0] != 238 {
				t.Errorf("call auction wire market = %d, want 238", b[0])
			}
			return make([]byte, 2)
		case protocol.TypeGbbq:
			if b[2] != 238 {
				t.Errorf("gbbq wire market = %d, want 238", b[2])
			}
			return make([]byte, 11)
		default:
			t.Errorf("unexpected request %x", h)
			return nil
		}
	}, nil)
	const secondCode = "stprobe/two.123456"
	if k, err := routeClient.GetKlineDay(secondCode, 0, 1); err != nil || k.Instrument.Exchange != 238 {
		t.Fatal(k, err)
	}
	if m, err := routeClient.GetMinute(secondCode); err != nil || m.Instrument.Exchange != 238 {
		t.Fatal(m, err)
	}
	if m, err := routeClient.GetHistoryMinute("20261009", secondCode); err != nil || m.Instrument.Exchange != 238 {
		t.Fatal(m, err)
	}
	if tr, err := routeClient.GetTrade(secondCode, 0, 10); err != nil || tr.Instrument.Exchange != 238 {
		t.Fatal(tr, err)
	}
	if tr, err := routeClient.GetHistoryTrade("20261009", secondCode, 0, 10); err != nil || tr.Instrument.Exchange != 238 {
		t.Fatal(tr, err)
	}
	if _, err := routeClient.GetCallAuction(secondCode); err != nil {
		t.Fatal(err)
	}
	if _, err := routeClient.GetGbbq(secondCode); err != nil {
		t.Fatal(err)
	}
}

type tradeRuleMarket struct{}

func (tradeRuleMarket) Info() protocol.MarketSpec {
	return protocol.MarketSpec{Prefix: "ticktest", Route: protocol.RouteInfo{
		ID: "ticktest", Exchange: 219, Protocol: protocol.ProtocolExtended, CodeSource: protocol.CodeListExtended,
	}}
}

func (tradeRuleMarket) Match(string) bool { return true }

func (tradeRuleMarket) Resolve(c protocol.MarketCode, _ protocol.InstrumentSnapshot) (protocol.Instrument, error) {
	return protocol.Instrument{Exchange: c.Exchange, Code: c.Symbol}, nil
}

func (tradeRuleMarket) Rules(i protocol.Instrument) (protocol.InstrumentRules, error) {
	r := protocol.ExtendedRules(protocol.SecurityStock)
	r.Trade = protocol.TickRule{Supported: true, Fields: protocol.Fields{Price: true, Volume: true}, PriceDivisor: 1000, VolumeScale: 1}
	if i.Code == "ABC" {
		r.Trade.Nature = protocol.TradeHK
	}
	return r, nil
}

func TestExtendedTradeNatureByInstrument(t *testing.T) {
	if _, ok := protocol.MarketID("ticktest").Exchange(); !ok {
		if err := protocol.Register(tradeRuleMarket{}); err != nil {
			t.Fatal(err)
		}
	}
	c := respondingExConn(t, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeExBars {
			if binary.LittleEndian.Uint32(b[14:]) == 0 {
				return testExtendedBar(20261009)
			}
			return make([]byte, 20)
		}
		m := make([]byte, 32)
		binary.LittleEndian.PutUint16(m[14:], 1)
		binary.LittleEndian.PutUint16(m[16:], 571)
		binary.LittleEndian.PutUint16(m[30:], 256)
		return m
	})
	for _, tc := range []struct {
		code string
		dir  int
		name string
	}{{"ticktest.ABC", -1, "S"}, {"ticktest.DEF", 0, ""}} {
		for _, get := range []func() (*TradeResp, error){
			func() (*TradeResp, error) { return c.GetTrade(tc.code, 0, 1) },
			func() (*TradeResp, error) { return c.GetHistoryTrade("20261009", tc.code, 0, 1) },
		} {
			r, err := get()
			if err != nil || len(r.List) != 1 {
				t.Fatal(tc.code, r, err)
			}
			k := r.List[0]
			if k.Direction != tc.dir || k.Extended.Direction != tc.dir || k.Extended.NatureName != tc.name || k.Extended.Nature != 256 {
				t.Fatal(tc.code, r.Date, k, k.Extended)
			}
		}
	}
}

type countingMarket struct {
	standardRouteMarket
	calls atomic.Int32
}

func (m *countingMarket) Resolve(code protocol.MarketCode, snapshot protocol.InstrumentSnapshot) (protocol.Instrument, error) {
	m.calls.Add(1)
	return m.standardRouteMarket.Resolve(code, snapshot)
}

func (m *countingMarket) Rules(i protocol.Instrument) (protocol.InstrumentRules, error) {
	r, err := m.standardRouteMarket.Rules(i)
	r.Trade.PriceDivisor = 10
	return r, err
}

var countedMarket = &countingMarket{standardRouteMarket: standardRouteMarket{
	Prefix: "counted", Route: protocol.RouteInfo{ID: "counted", Exchange: 213, Protocol: protocol.ProtocolStandard},
}}

func TestClientResolutionCount(t *testing.T) {
	if _, ok := countedMarket.Route.ID.Exchange(); !ok {
		if err := protocol.Register(countedMarket); err != nil {
			t.Fatal(err)
		}
	}
	c := marketTestClient(t, func(h, b []byte) []byte {
		typ := binary.LittleEndian.Uint16(h[10:])
		switch typ {
		case protocol.TypeHistoryMinute:
			return make([]byte, 6)
		case protocol.TypeKline:
			return testStandardBar(false)
		case protocol.TypeTrade, protocol.TypeHistoryTrade:
			header, fields := 2, 5
			if typ == protocol.TypeHistoryTrade {
				header, fields = 6, 4
				if binary.LittleEndian.Uint32(b) != 20261009 {
					t.Errorf("分笔日期错误 %x", b)
				}
				b = b[4:]
			}
			if b[0] != countedMarket.Route.Exchange.Uint8() || b[1] != 0 || string(b[2:8]) != "123456" {
				t.Errorf("分笔证券错误 %x", b)
			}
			count := binary.LittleEndian.Uint16(b[10:])
			if binary.LittleEndian.Uint16(b[8:]) != 0 {
				count = 1
			}
			// 首页满页，第二页一条。每页首笔价格差为 1000 分，后续为零。
			data := make([]byte, header+int(count)*(2+fields)+1)
			binary.LittleEndian.PutUint16(data, count)
			copy(data[header:], []byte{0x3a, 2, 0xa8, 0x0f, 1})
			return data
		default:
			t.Errorf("unexpected request %x", typ)
			return nil
		}
	}, nil)
	const code = "counted.123456"
	// 标准分时的字符串封包接口还会校验一次代码。
	for _, tc := range []struct {
		name  string
		query func() error
		want  int32
	}{
		{"K线", func() error { _, err := c.GetKlineDay(code, 0, 1); return err }, 1},
		{"分时", func() error { _, err := c.GetMinute(code); return err }, 2},
	} {
		countedMarket.calls.Store(0)
		if err := tc.query(); err != nil {
			t.Fatal(tc.name, err)
		}
		if got := countedMarket.calls.Load(); got > tc.want {
			t.Errorf("%s 调用 Resolve %d 次，预期最多 %d 次", tc.name, got, tc.want)
		}
	}
	for _, tc := range []struct {
		name  string
		query func() (*TradeResp, error)
		want  int
	}{
		{"实时单页", func() (*TradeResp, error) { return c.GetTrade(code, 0, 1) }, 1},
		{"历史单页", func() (*TradeResp, error) { return c.GetHistoryTrade("20261009", code, 0, 1) }, 1},
		{"实时分页", func() (*TradeResp, error) { return c.GetTradeAll(code) }, 1801},
		{"历史分页", func() (*TradeResp, error) { return c.GetHistoryTradeDay("20261009", code) }, 2001},
	} {
		countedMarket.calls.Store(0)
		r, err := tc.query()
		if err != nil {
			t.Fatal(tc.name, err)
		}
		if r.Count != tc.want || len(r.List) != tc.want {
			t.Fatalf("%s Count=%d len=%d，预期 %d", tc.name, r.Count, len(r.List), tc.want)
		}
		for _, row := range r.List {
			if row.Price == nil || *row.Price != 1 || row.Standard == nil || row.Standard.Price != 1 {
				t.Fatalf("%s 未按品种规则换算价格 %+v", tc.name, row)
			}
		}
		if got := countedMarket.calls.Load(); got != 1 {
			t.Errorf("%s 调用 Resolve %d 次，预期 1 次", tc.name, got)
		}
	}
}
