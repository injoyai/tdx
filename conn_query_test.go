package tdx

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/injoyai/tdx/v2/protocol"
)

// TestQuoteListValidationShared 固定两个批量报价入口使用相同的协议与布局校验顺序，
// 且校验失败时不建立连接、不发送请求。
func TestQuoteListValidationShared(t *testing.T) {
	ex := respondingExConn(t, func(h, b []byte) []byte {
		t.Error("校验失败后仍发送批量报价请求", h)
		return nil
	})
	mc := marketTestClient(t, nil, nil)
	for _, tc := range []struct {
		name             string
		market, category uint8
		want             string
	}{
		{"未接入", 250, 2, "行情市场 250 尚未接入统一 Client"},
		{"标准市场", 1, 2, "市场行情列表需要扩展市场"},
		{"未声明布局", 74, 2, "行情市场 74 未声明批量报价类别"},
		{"类别不匹配", 31, 3, "行情市场 31 的报价类别为 2，不接受类别 3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, exErr := ex.GetQuoteList(tc.market, tc.category, 0, 1)
			_, mcErr := mc.GetQuoteList(tc.market, tc.category, 0, 1)
			if exErr == nil || exErr.Error() != tc.want {
				t.Fatalf("ExConn 错误 = %v，期望 %q", exErr, tc.want)
			}
			if mcErr == nil || mcErr.Error() != tc.want {
				t.Fatalf("MarketClient 错误 = %v，期望 %q", mcErr, tc.want)
			}
		})
	}
}

func TestQuoteListChecksResponse(t *testing.T) {
	for _, tc := range []struct {
		name    string
		markets []byte
		count   uint16
		valid   bool
	}{
		{"empty", nil, 1, true},
		{"short", []byte{31}, 2, true},
		{"mixed markets", []byte{31, 49}, 2, false},
		{"too many rows", []byte{31, 31}, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := respondingExConn(t, func(_, _ []byte) []byte {
				body := protocol.Bytes(uint16(len(tc.markets)))
				for j, market := range tc.markets {
					row := make([]byte, 300)
					row[0] = market
					copy(row[1:], fmt.Sprintf("%05d", j+1))
					body = append(body, row...)
				}
				return body
			})
			rows, err := c.GetQuoteList(31, 2, 0, tc.count)
			if tc.valid {
				if err != nil || len(rows) != len(tc.markets) {
					t.Fatal(len(rows), err)
				}
			} else if err == nil || rows != nil {
				t.Fatal("accepted invalid quote page", len(rows), err)
			}
		})
	}
}

func TestMarketClientQuoteListUsesExtendedConnection(t *testing.T) {
	want := protocol.MEx.FrameQuoteList(31, 7, 1)
	c := marketTestClient(t, nil, func(h, b []byte) []byte {
		if protocol.Uint16(h[10:]) != want.Type || !bytes.Equal(b, want.Data) {
			t.Errorf("unexpected quote list request: %x %x", h, b)
		}
		data := make([]byte, 2+300)
		data[0], data[2] = 1, 31
		copy(data[3:], "00700")
		return data
	})
	rows, err := c.GetQuoteList(31, 2, 7, 1)
	if err != nil || len(rows) != 1 || rows[0].Market != 31 || rows[0].Code != "00700" {
		t.Fatal(rows, err)
	}
}

func TestCodeListsAndReports(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range []string{protocol.FileTdxBjMore, protocol.FileTdxZs, protocol.FileTdxBk, protocol.FileTdxStat, protocol.FileTdxStat2, protocol.FileXgsg, protocol.FileSpBlock} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if name == protocol.FileTdxBjMore {
			if _, err = w.Write([]byte("44|920001|2|BJ|1|\n44|899601|2|Reported|1|\n")); err != nil {
				t.Fatal(err)
			}
		}
		if name == protocol.FileTdxStat {
			if _, err = io.WriteString(w, "1|600000||6.61|20261210\n0|002717||-0.33|20261012\n0|301639|||\n"); err != nil {
				t.Fatal(err)
			}
		}
		if name == protocol.FileTdxStat2 {
			if _, err = io.WriteString(w, "1|600000|20261210|2615.49||24838.58||||||||880846\n"+
				"0|000001|20261210|1.25e2||2.5E-5||||||||880846\n"+
				"0|002717|20261012|216.36||146.70||||||||880751\n"+
				"0|301639||||||||||||\n"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	exchanges := make(chan uint16, 10)
	var archive atomic.Value
	archive.Store(append([]byte(nil), buf.Bytes()...))
	c := respondingStConn(t, func(h, b []byte) []byte {
		switch binary.LittleEndian.Uint16(h[10:]) {
		case protocol.TypeBlockInfo:
			raw := archive.Load().([]byte)
			return append(protocol.Bytes(uint32(len(raw))), raw...)
		case protocol.TypeCode:
			if protocol.Uint16(b[2:]) != 0 {
				return []byte{0, 0}
			}
			ex := binary.LittleEndian.Uint16(b)
			exchanges <- ex
			codes := []string{"600000", "510300", "000001", "880001", "900901", "551000", "999997", "999998", "60000X"}
			if ex == 0 {
				codes = []string{"000001", "159001", "399001", "200012", "201872", "180101", "181001"}
			}
			data := make([]byte, 2+29*len(codes))
			binary.LittleEndian.PutUint16(data, uint16(len(codes)))
			for i, code := range codes {
				copy(data[2+29*i:], code)
			}
			return data
		default:
			t.Errorf("unexpected request %x", h)
			return nil
		}
	})
	for _, tc := range []struct {
		name string
		get  func() ([]string, error)
		want []string
	}{
		{"stocks", c.GetStockCodeAll, []string{"sh.600000", "sz.000001", "bj.920001"}},
		{"etfs", c.GetETFCodeAll, []string{"sh.510300", "sh.551000", "sz.159001", "sz.180101", "sz.181001"}},
		{"indexes", c.GetIndexCodeAll, []string{"sh.000001", "sh.880001", "sh.999997", "sh.999998", "sz.399001", "bj.899601", "bj.899050"}},
	} {
		got, err := tc.get()
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatal(tc.name, got, err)
		}
		if got := []uint16{<-exchanges, <-exchanges}; !reflect.DeepEqual(got, []uint16{1, 0}) {
			t.Fatal("changed standard exchange range/order", got)
		}
		t.Logf("fixture %s: %v", tc.name, got)
	}
	for _, get := range []func() error{
		func() error { _, err := c.GetTdxZs(); return err }, func() error { _, err := c.GetTdxBk(); return err },
		func() error { _, err := c.GetXgsg(); return err }, func() error { _, err := c.GetSpBlock(); return err },
	} {
		if err := get(); err != nil {
			t.Fatal(err)
		}
	}
	indicators, err := c.GetTdxStat()
	if err != nil || len(indicators) != 3 || indicators[0].Date != "20261210" || indicators[1].Date != "20261012" || indicators[2].Date != "" {
		t.Fatalf("个股统计应保留各行原始日期: %+v, %v", indicators, err)
	}
	stats, err := c.GetTdxStat2()
	if err != nil || len(stats) != 4 {
		t.Fatal(stats, err)
	}
	if stats[0].Date != "20261210" || stats[2].Date != "20261012" || stats[2].Amount != 2_163_600 || stats[3].Date != "" {
		t.Fatalf("成交额应保留各行原始日期: %+v", stats)
	}
	s := stats[0]
	if s.Amount != 26_154_900 || s.AmountPrev != 248_385_800 || s.Fields[3] != "2615.49" || s.Fields[5] != "24838.58" {
		t.Fatalf("成交额应为元，原始列应保留万元值: %+v", s)
	}
	if s := stats[1]; s.Amount != 1_250_000 || s.AmountPrev != 0.25 {
		t.Fatalf("科学计数法成交额换算错误: %+v", s)
	}
	buf.Reset()
	z = zip.NewWriter(&buf)
	if _, err := z.Create("unrelated"); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	archive.Store(append([]byte(nil), buf.Bytes()...))
	for _, tc := range []struct {
		name string
		get  func() error
	}{
		{protocol.FileTdxZs, func() error { _, e := c.GetTdxZs(); return e }},
		{protocol.FileTdxBk, func() error { _, e := c.GetTdxBk(); return e }},
		{protocol.FileTdxStat, func() error { _, e := c.GetTdxStat(); return e }},
		{protocol.FileTdxStat2, func() error { _, e := c.GetTdxStat2(); return e }},
		{protocol.FileXgsg, func() error { _, e := c.GetXgsg(); return e }},
		{protocol.FileSpBlock, func() error { _, e := c.GetSpBlock(); return e }},
	} {
		want := fmt.Sprintf("%s 中缺少 %s", protocol.ReportZHB, tc.name)
		if err := tc.get(); err == nil || err.Error() != want {
			t.Fatal(tc.name, err, want)
		}
	}
}

func TestProtocolClientQueries(t *testing.T) {
	for _, extended := range []bool{false, true} {
		name, code, wrong := "standard", "sz.000001", "hk/stock.00700"
		if extended {
			name, code, wrong = "extended", wrong, code
		}
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			var daily, history atomic.Int32
			native := respondingTestClient(t, extended, func(h, b []byte) []byte {
				requests.Add(1)
				typ := binary.LittleEndian.Uint16(h[10:])
				if h[0] != 0x0c && !extended || h[0] != 0x01 && extended {
					t.Errorf("wrong request prefix %x", h[0])
				}
				switch typ {
				case protocol.TypeQuote:
					return testQuoteResponse(b)
				case protocol.TypeExQuote:
					data := make([]byte, 150)
					copy(data, b)
					return data
				case protocol.TypeKline:
					daily.Add(1)
					if binary.LittleEndian.Uint16(b[12:14]) != 0 {
						return []byte{0, 0}
					}
					return testStandardBar(false)
				case protocol.TypeExBars:
					daily.Add(1)
					if binary.LittleEndian.Uint32(b[14:18]) != 0 {
						return make([]byte, 20)
					}
					return testExtendedBar(20261009)
				case protocol.TypeHistoryTrade:
					history.Add(1)
					return []byte{1, 0, 0, 0, 0, 0, 0x3a, 2, 0xa8, 0x0f, 1, 1, 0}
				case protocol.TypeExHistTrade:
					history.Add(1)
					data := make([]byte, 32)
					binary.LittleEndian.PutUint16(data[14:], 1)
					return data
				default:
					t.Errorf("unexpected request type %x", typ)
					return nil
				}
			})
			var api CommonClient = native.protocolClient
			quotes, err := api.GetQuote(code, code)
			if err != nil || len(quotes) != 2 || quotes[0].Instrument != quotes[1].Instrument {
				t.Fatal("quote order/duplicates changed", quotes, err)
			}
			bars, err := api.GetKlineDayAll(code)
			if err != nil || bars.Count != 1 {
				t.Fatal("shared pagination failed", bars, err)
			}
			before := daily.Load()
			trades, err := api.GetHistoryTradeDay("20261009", code)
			if err != nil || trades.Count != 1 || trades.List[0].Date != "20261009" || daily.Load()-before != 1 || history.Load() != 1 {
				t.Fatal("history check/date changed", trades, err, daily.Load(), history.Load())
			}
			beforeRequests := requests.Load()
			for _, call := range []func() error{
				func() error { _, err := api.GetQuote(wrong); return err },
				func() error { _, err := api.GetKlineDayAll(wrong); return err },
				func() error { _, err := api.GetHistoryMinute("20261009", wrong); return err },
				func() error { _, err := api.GetHistoryTrade("20261009", wrong, 0, 1); return err },
				func() error { _, err := api.GetKlineRange(wrong, "20261009", "20261009"); return err },
			} {
				if err := call(); err == nil {
					t.Fatal("other protocol accepted")
				}
			}
			if requests.Load() != beforeRequests {
				t.Fatal("unsupported query sent a packet")
			}
			if err := api.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := api.GetMarkets(); !errors.Is(err, net.ErrClosed) {
				t.Fatal("closed implementation remained usable", err)
			}
		})
	}
}

func TestClientUnifiedBjCodes(t *testing.T) {
	c := bjReportClient(t, "44|920000|2|First|1|\n44|920001|2|Second|1|\n")
	all, err := c.GetCodeAll(protocol.ExchangeBJ)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("BJ count=%d", all.Count)
	wantCodes := []protocol.Code{
		{Code: "920000", Name: "First"}, {Code: "920001", Name: "Second"},
		{Code: "899050", Name: "北证50"}, {Code: "899601", Name: "北证专精特新"},
	}
	if all.Count != len(wantCodes) || len(all.List) != len(wantCodes) {
		t.Fatal(all)
	}
	for j, want := range wantCodes {
		item := all.List[j]
		kind := protocol.SecurityStock
		if j >= 2 {
			kind = protocol.SecurityIndex
		}
		if item.Instrument.Exchange != protocol.ExchangeBJ || item.Instrument.Code != want.Code || item.Instrument.Kind() != kind ||
			item.Name != want.Name || item.Standard == nil || *item.Standard != want {
			t.Fatalf("code %d: %+v", j, item)
		}
	}
	if n, err := c.GetCount(protocol.ExchangeBJ); err != nil || n != all.Count {
		t.Fatal(n, err)
	}
	page, err := c.GetCode(protocol.ExchangeBJ, 1, 2)
	if err != nil || page.Count != 2 || !reflect.DeepEqual(page.List, all.List[1:3]) {
		t.Fatal(page, err)
	}
	page, err = c.GetCode(protocol.ExchangeBJ, 3, 2)
	if err != nil || page.Count != 1 || !reflect.DeepEqual(page.List, all.List[3:]) {
		t.Fatal(page, err)
	}
}

func TestBjReportedIndex(t *testing.T) {
	c := bjReportClient(t, "44|899601|2|Reported|1|\n44|920001|2|Stock|1|\n")
	all, err := c.GetCodeAll(protocol.ExchangeBJ)
	if err != nil || all.Count != 3 || len(all.List) != 3 ||
		all.List[0].Instrument.Code != "899601" || all.List[0].Instrument.Kind() != protocol.SecurityIndex ||
		all.List[0].Name != "Reported" || all.List[0].Standard == nil || all.List[0].Standard.Name != "Reported" ||
		all.List[1].Instrument.Code != "920001" || all.List[2].Instrument.Code != "899050" {
		t.Fatal(all, err)
	}
}

func TestBjIndexCodeMiddleware(t *testing.T) {
	const indexes = protocol.MarketID("bj/index")
	defaults := protocol.ExchangeBJ.SupplementalCodes()
	clear := protocol.WithCodes(nil)
	t.Cleanup(func() {
		if err := indexes.Use(clear); err != nil {
			t.Error(err)
		}
		if err := indexes.Use(protocol.WithCodes(defaults)); err != nil {
			t.Error(err)
		}
	})

	entries := []protocol.CodeEntry{{Code: "899999", Name: "测试指数"}}
	step := protocol.WithCodes(entries)
	entries[0].Name = "已修改"
	for _, m := range []protocol.MarketID{"bj", "bj/stock", "sh/index", "hk/index"} {
		if err := m.Use(step); err == nil {
			t.Fatalf("%s accepted index supplements", m)
		}
	}
	if err := indexes.Use(step); err != nil {
		t.Fatal(err)
	}
	c := bjReportClient(t, "44|920001|2|Stock|1|\n")
	all, err := c.GetCodeAll(protocol.ExchangeBJ)
	if err != nil || all.Count != 4 || all.List[3].Instrument.Code != "899999" || all.List[3].Name != "测试指数" {
		t.Fatal(all, err)
	}
	if err := indexes.Use(protocol.WithCodes(entries)); err != nil {
		t.Fatal(err)
	}
	want := append(defaults, entries[0])
	for _, bad := range []protocol.CodeEntry{
		{Code: "920001", Name: "Stock"}, {Code: "bj.899050", Name: "Prefix"},
		{Code: "89900X", Name: "Invalid"}, {Code: "899998", Name: "  "},
	} {
		if err := indexes.Use(protocol.WithCodes([]protocol.CodeEntry{{Code: "899999", Name: "不可发布"}, bad})); err == nil {
			t.Fatalf("accepted invalid entry %+v", bad)
		}
		if got := protocol.ExchangeBJ.SupplementalCodes(); !reflect.DeepEqual(got, want) {
			t.Fatal("partial or duplicate import", got)
		}
	}
	t.Run("concurrent imports", func(t *testing.T) {
		const n = 16
		var wg sync.WaitGroup
		for j := range n {
			wg.Go(func() {
				entry := protocol.CodeEntry{Code: strconv.Itoa(899900 + j), Name: "测试指数"}
				if err := indexes.Use(protocol.WithCodes([]protocol.CodeEntry{entry})); err != nil {
					t.Error(err)
				}
				snapshot := protocol.ExchangeBJ.SupplementalCodes()
				snapshot[0].Name = "只改副本"
			})
		}
		wg.Wait()
		got := protocol.ExchangeBJ.SupplementalCodes()
		if len(got) != len(want)+n || !reflect.DeepEqual(got[:len(want)], want) {
			t.Fatal("lost imports or shared snapshot", got)
		}
	})
	if err := indexes.Use(clear); err != nil {
		t.Fatal(err)
	}
	if n, err := c.GetCount(protocol.ExchangeBJ); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestBjRejectsEmptyReport(t *testing.T) {
	for _, raw := range []string{"", " \r\n", "  # comment\r\n\r\n"} {
		c := bjReportClient(t, raw)
		if got, err := c.GetCodeAll(protocol.ExchangeBJ); err == nil || got != nil || !strings.Contains(err.Error(), protocol.FileTdxBjMore) {
			t.Errorf("GetCodeAll(%q) = %+v, %v", raw, got, err)
		}
		if got, err := c.GetCode(protocol.ExchangeBJ, 0, 1); err == nil || got != nil {
			t.Errorf("GetCode(%q) = %+v, %v", raw, got, err)
		}
		if n, err := c.GetCount(protocol.ExchangeBJ); err == nil || n != 0 {
			t.Errorf("GetCount(%q) = %d, %v", raw, n, err)
		}
	}
}

func TestBjIndexQueryWithoutReport(t *testing.T) {
	c := respondingStConn(t, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) != protocol.TypeKline || b[0] != protocol.ExchangeBJ.Uint8() {
			t.Error("unexpected index request", h, b)
			return nil
		}
		return testStandardBar(true)
	})
	for _, code := range []string{"899050", "899601"} {
		got, err := c.GetKlineDay("bj."+code, 0, 1)
		if err != nil || got.Count != 1 || got.Instrument.Code != code || got.Instrument.Kind() != protocol.SecurityIndex {
			t.Fatal(got, err)
		}
	}
}

func TestGbbqChecksResponseIdentity(t *testing.T) {
	response := func(market byte, code string, count int) []byte {
		data := make([]byte, 11+29*count)
		data[0], data[2] = 1, market
		copy(data[3:9], code)
		binary.LittleEndian.PutUint16(data[9:], uint16(count))
		for j := range count {
			row := data[11+29*j:]
			copy(row, data[2:9])
			binary.LittleEndian.PutUint32(row[8:], 20260102)
			row[12] = 1
		}
		return data
	}
	var reply atomic.Value
	c := marketTestClient(t, func(_, _ []byte) []byte { return reply.Load().([]byte) }, nil)
	rowMarket := response(1, "600000", 2)
	rowMarket[11] = 0
	rowCode := response(1, "600000", 2)
	copy(rowCode[11+29+1:], "600001")
	for name, data := range map[string][]byte{
		"wrong market":     response(0, "600000", 1),
		"wrong code":       response(1, "600001", 1),
		"wrong empty":      response(1, "600001", 0),
		"first row market": rowMarket,
		"second row code":  rowCode,
	} {
		reply.Store(data)
		if got, err := c.GetGbbq("sh600000"); err == nil || got != nil {
			t.Errorf("%s: accepted mismatched response %+v, %v", name, got, err)
		}
	}
	for _, data := range [][]byte{make([]byte, 11), response(1, "600000", 0)} {
		reply.Store(data)
		if got, err := c.GetGbbq("sh.600000"); err != nil || got.Count != 0 || len(got.List) != 0 {
			t.Fatal("empty response", got, err)
		}
	}
	reply.Store(response(1, "600000", 2))
	got, err := c.GetGbbq("sh/stock.600000")
	if err != nil || got.Count != 2 || len(got.List) != 2 || got.List[0].Code != "sh.600000" || got.List[1].Code != "sh.600000" {
		t.Fatal("subsequent valid response", got, err)
	}
}

func bjReportClient(t *testing.T, data string) *testClient {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, err := z.Create(protocol.FileTdxBjMore)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}
	// 同一压缩包放入无关成员，验证市场只取自己声明的文件。
	other, err := z.Create(protocol.FileTdxZs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = other.Write([]byte("decoy")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	return respondingTestClient(t, false, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) != protocol.TypeBlockInfo || binary.LittleEndian.Uint32(b) != 0 {
			t.Error("BJ codes did not use report source")
		}
		return append(protocol.Bytes(uint32(buf.Len())), buf.Bytes()...)
	})
}

func TestClientReportCodeMissingMember(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, err := z.Create(protocol.FileTdxZs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write([]byte("decoy")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	c := respondingStConn(t, func(_, _ []byte) []byte {
		return append(protocol.Bytes(uint32(buf.Len())), buf.Bytes()...)
	})
	_, err = c.GetCount(protocol.ExchangeBJ)
	if err == nil || !strings.Contains(err.Error(), "2") || !strings.Contains(err.Error(), protocol.FileTdxBjMore) {
		t.Fatalf("缺少成员错误未包含市场与文件名: %v", err)
	}
}

func testCodePage(start uint16) []byte {
	codes := []string{"000001", "000002", "000003"}
	if int(start) >= len(codes) {
		return []byte{0, 0}
	}
	codes = codes[start:]
	b := make([]byte, 2+len(codes)*29)
	binary.LittleEndian.PutUint16(b, uint16(len(codes)))
	for j, code := range codes {
		p := 2 + j*29
		copy(b[p:], code)
		binary.LittleEndian.PutUint16(b[p+6:], 100)
		copy(b[p+8:], "NAME")
		b[p+20] = 4
	}
	return b
}

func testInstrumentPage(start uint32, count uint16) []byte {
	items := []protocol.ExInstrument{{Market: 31, Code: "00700", Name: "Tencent", Category: 2}, {Market: 74, Code: "AAPL", Name: "Apple", Category: 13}, {Market: 31, Code: "00005", Name: "HSBC", Category: 2}}
	if uint64(start) >= uint64(len(items)) {
		return make([]byte, 6)
	}
	items = items[int(start):min(int(start)+int(count), len(items))]
	b := make([]byte, 6+64*len(items))
	binary.LittleEndian.PutUint16(b[4:], uint16(len(items)))
	for j, it := range items {
		p := 6 + j*64
		b[p], b[p+1] = it.Category, it.Market
		copy(b[p+5:], it.Code)
		copy(b[p+14:], it.Name)
		copy(b[p+31:], "desc")
	}
	return b
}

func testMarketTable() []byte {
	b := make([]byte, 2+64)
	binary.LittleEndian.PutUint16(b, 1)
	b[2] = 13
	copy(b[3:], "Other")
	b[35] = 200 // 发现未接入的市场时仍保留原始编号。
	copy(b[36:], "OT")
	return b
}

func TestStandardCodeAllShortPages(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pages   []int
		want    int
		wantErr bool
	}{
		{"empty", []int{0}, 0, false},
		{"short", []int{2, 1, 0}, 3, false},
		{"fullThenShort", []int{1000, 2, 1, 0}, 1003, false},
		{"truncatedAfterShort", []int{2, -1}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			start := 0
			c := respondingStConn(t, func(h, b []byte) []byte {
				i := int(calls.Add(1)) - 1
				if i >= len(tc.pages) || protocol.Uint16(h[10:]) != protocol.TypeCode || int(protocol.Uint16(b[2:])) != start {
					t.Errorf("unexpected request %d at expected offset %d: %x %x", i, start, h, b)
					return []byte{0, 0}
				}
				n := tc.pages[i]
				if n < 0 {
					return []byte{1, 0} // 声明一条记录但缺少记录内容。
				}
				data := make([]byte, 2+29*n)
				binary.LittleEndian.PutUint16(data, uint16(n))
				for j := range n {
					copy(data[2+29*j:], fmt.Sprintf("%06d", start+j+1))
				}
				start += n
				return data
			})
			got, err := c.GetCodeAll(protocol.ExchangeSZ)
			if int(calls.Load()) != len(tc.pages) {
				t.Errorf("requests = %d, want %d", calls.Load(), len(tc.pages))
			}
			if tc.wantErr {
				if err == nil || got != nil {
					t.Fatalf("expected failure without partial results, got %v, %v", got, err)
				}
				return
			}
			if err != nil || got == nil {
				t.Fatal(got, err)
			}
			if got.Count != tc.want || len(got.List) != tc.want {
				t.Fatalf("count = %d, len = %d, want %d", got.Count, len(got.List), tc.want)
			}
			for i, row := range got.List {
				if row.Instrument.Code != fmt.Sprintf("%06d", i+1) {
					t.Fatalf("unexpected code at %d: %s", i, row.Instrument.Code)
				}
			}
		})
	}
}

func TestClientUnifiedCodes(t *testing.T) {
	for _, ex := range []bool{false, true} {
		t.Run(map[bool]string{false: "standard", true: "extended"}[ex], func(t *testing.T) {
			var sent atomic.Int32
			c := respondingTestClient(t, ex, func(h, b []byte) []byte {
				sent.Add(1)
				switch binary.LittleEndian.Uint16(h[10:]) {
				case protocol.TypeCount:
					return []byte{3, 0}
				case protocol.TypeCode:
					return testCodePage(binary.LittleEndian.Uint16(b[2:]))
				case protocol.TypeExCount:
					r := make([]byte, 23)
					binary.LittleEndian.PutUint32(r[19:], 3)
					return r
				case protocol.TypeExInstrument:
					return testInstrumentPage(binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint16(b[4:]))
				default:
					t.Error("unexpected request", h)
					return nil
				}
			})
			exchange, wrong, want := protocol.ExchangeSZ, protocol.ExchangeHK, 3
			if ex {
				exchange, wrong, want = wrong, exchange, 2
			}
			n, err := c.GetCount(exchange)
			if err != nil || n != want {
				t.Fatal(n, err)
			}
			all, err := c.GetCodeAll(exchange)
			if err != nil || all.Count != want || len(all.List) != want {
				t.Fatal(all, err)
			}
			page, err := c.GetCode(exchange, 1, 1)
			if err != nil || page.Count != 1 || len(page.List) != 1 {
				t.Fatal(page, err)
			}
			item := page.List[0]
			if item.Instrument.Exchange != exchange {
				t.Fatal(item)
			}
			if ex {
				if item.Instrument.Code != "00005" || item.Extended.Category != 2 || item.Extended.Desc != "desc" {
					t.Fatal("global offset was used as market offset", item)
				}
				page, err = c.GetCode(exchange, ^uint32(0), 1)
			} else {
				if item.Instrument.Code != "000002" || item.Standard.Multiple != 100 || item.Standard.Decimal != 4 {
					t.Fatal("standard metadata lost", item)
				}
				page, err = c.GetCode(exchange, 3, 1)
			}
			if err != nil || page.Count != 0 || len(page.List) != 0 {
				t.Fatal(page, err)
			}
			before := sent.Load()
			for _, call := range []func() error{
				func() error { _, e := c.GetCode(exchange, 0, 0); return e },
				func() error { _, e := c.GetCode(exchange, 0, 1001); return e },
				func() error { _, e := c.GetCode(wrong, 0, 1); return e },
				func() error { _, e := c.GetCount(wrong); return e },
				func() error { _, e := c.GetCodeAll(wrong); return e },
				func() error { _, e := c.GetCodeAll(255); return e },
			} {
				if e := call(); e == nil {
					t.Fatal("invalid query accepted")
				}
			}
			if !ex {
				if _, e := c.GetCode(exchange, 65536, 1); e == nil {
					t.Fatal("offset overflow accepted")
				}
			}
			if sent.Load() != before {
				t.Fatal("invalid query sent a request")
			}
		})
	}
}

func TestBlockDownloadIntegrity(t *testing.T) {
	for _, mode := range []string{"complete", "empty", "truncated", "oversized"} {
		t.Run(mode, func(t *testing.T) {
			c := respondingStConn(t, func(h, b []byte) []byte {
				if binary.LittleEndian.Uint16(h[10:12]) == protocol.TypeBlockMeta {
					return protocol.Bytes(uint32(16))
				}
				start := binary.LittleEndian.Uint32(b[:4])
				if mode == "empty" || (mode == "truncated" && start > 0) {
					return []byte{0, 0, 0, 0}
				}
				if mode == "oversized" {
					return make([]byte, 4+17)
				}
				return []byte{4, 0, 0, 0, 'a', 'b', 'c', 'd'}
			})
			bs, err := c.GetBlockFileRaw(protocol.BlockFileGN)
			if mode == "complete" {
				if err != nil || string(bs) != "abcdabcdabcdabcd" {
					t.Fatal(string(bs), err)
				}
			} else if err == nil || bs != nil {
				t.Fatal("incomplete download reported success", len(bs), err)
			} else if mode != "oversized" && !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatal("expected unexpected EOF", err)
			}
		})
	}
}

func TestExtendedTradeClock(t *testing.T) {
	for _, tc := range []struct {
		code             string
		day              uint32
		nature           uint16
		live, historical [2]string
	}{
		{"us.AAPL", 20261030, 1, [2]string{"23:59:00", "00:00:00"}, [2]string{"11:59:00", "12:00:00"}},
		{"us.AAPL", 20261214, 2, [2]string{"23:59:00", "00:00:00"}, [2]string{"10:59:00", "11:00:00"}},
		{"shf.SC2701", 20261214, 10031, [2]string{"23:59:31", "00:00:31"}, [2]string{"23:59:31", "00:00:31"}},
	} {
		c := respondingExConn(t, func(h, _ []byte) []byte {
			if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeExBars {
				return testExtendedBar(tc.day)
			}
			b := make([]byte, 48)
			b[14] = 2
			binary.LittleEndian.PutUint16(b[16:], 1439)
			binary.LittleEndian.PutUint16(b[30:], tc.nature)
			binary.LittleEndian.PutUint16(b[46:], tc.nature)
			return b
		})
		for _, date := range []string{"", fmt.Sprint(tc.day)} {
			var r *TradeResp
			var err error
			want := tc.live
			if date == "" {
				r, err = c.GetTrade(tc.code, 0, 2)
			} else {
				want = tc.historical
				r, err = c.GetHistoryTrade(date, tc.code, 0, 2)
			}
			if err != nil || r.Date != date || len(r.List) != 2 {
				t.Fatal(tc.code, date, r, err)
			}
			for j, k := range r.List {
				if k.Date != date || k.Time != want[j] || k.Extended == nil || k.Extended.Nature != tc.nature ||
					k.Extended.Hour*60+k.Extended.Minute != []int{1439, 0}[j] {
					t.Errorf("%s %q tick %d: %+v, want %s", tc.code, date, j, k, want[j])
				}
			}
		}
	}
}

func TestHistoryTradeClockAcrossPages(t *testing.T) {
	c := respondingExConn(t, func(h, req []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeExBars {
			return testExtendedBar(20261214)
		}
		// 最新一页的源时分全为 00:00，上一页的最后一笔为 23:59。
		if binary.LittleEndian.Uint32(req[14:]) == 0 {
			n := binary.LittleEndian.Uint16(req[18:])
			b := make([]byte, 16+16*int(n))
			binary.LittleEndian.PutUint16(b[14:], n)
			return b
		}
		b := make([]byte, 32)
		b[14] = 1
		binary.LittleEndian.PutUint16(b[16:], 1439)
		return b
	})
	r, err := c.GetHistoryTradeDay("20261214", "us.AAPL")
	if err != nil || r.Count != 2001 || len(r.List) != r.Count {
		t.Fatal(r, err)
	}
	for j, k := range r.List {
		want := "11:00:00"
		if j == 0 {
			want = "10:59:00"
		}
		if k.Date != "20261214" || k.Time != want {
			t.Fatalf("tick %d: %s %s, want 20261214 %s", j, k.Date, k.Time, want)
		}
	}
}

func TestExtendedMinuteClock(t *testing.T) {
	for _, tc := range []struct {
		code, date string
		clocks     []uint16
		want       []string
	}{
		{"us.AAPL", "20261030", []uint16{1290, 1439, 1440, 1679}, []string{"09:30", "11:59", "12:00", "15:59"}},
		{"us.AAPL", "20261214", []uint16{1350, 1439, 1440, 1739}, []string{"09:30", "10:59", "11:00", "15:59"}},
		{"us.AAPL", "", []uint16{1439, 1440}, []string{"23:59", "00:00"}},
		{"shf.SC2701", "20261214", []uint16{1260, 1439, 1440, 2339}, []string{"21:00", "23:59", "00:00", "14:59"}},
		{"hk/stock.00700", "20261214", []uint16{570}, []string{"09:30"}},
	} {
		t.Run(tc.code+"/"+tc.date, func(t *testing.T) {
			c := respondingExConn(t, func(h, _ []byte) []byte {
				header := 12
				if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeExHistMinute {
					header = 20
				}
				b := make([]byte, header+18*len(tc.clocks))
				binary.LittleEndian.PutUint16(b[header-2:], uint16(len(tc.clocks)))
				for j, clock := range tc.clocks {
					binary.LittleEndian.PutUint16(b[header+18*j:], clock)
				}
				return b
			})
			var r *MinuteResp
			var err error
			if tc.date == "" {
				r, err = c.GetMinute(tc.code)
			} else {
				r, err = c.GetHistoryMinute(tc.date, tc.code)
			}
			if err != nil || r.Date != tc.date || r.Count != len(tc.want) || len(r.List) != r.Count {
				t.Fatal(r, err)
			}
			for j, k := range r.List {
				if k.Time != tc.want[j] || k.Extended == nil || k.Extended.Hour*60+k.Extended.Minute != int(tc.clocks[j]) {
					t.Fatalf("row %d: %+v, want %s and raw %d", j, k, tc.want[j], tc.clocks[j])
				}
			}
		})
	}
}

func TestClientUnifiedQueries(t *testing.T) {
	for _, extended := range []bool{false, true} {
		name, code, wrong := "standard", "sz.000001", "hk/stock.00700"
		if extended {
			name, code, wrong = "extended", wrong, code
		}
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			c := respondingTestClient(t, extended, func(h, b []byte) []byte {
				requests.Add(1)
				typ := binary.LittleEndian.Uint16(h[10:12])
				switch typ {
				case protocol.TypeQuote:
					return testQuoteResponse(b)
				case protocol.TypeExQuote:
					data := make([]byte, 150)
					copy(data, b)
					binary.LittleEndian.PutUint32(data[30:34], math.Float32bits(10))
					return data
				case protocol.TypeKline:
					return testStandardBar(false)
				case protocol.TypeExBars:
					return testExtendedBar(20261009)
				case protocol.TypeHistoryMinute:
					return []byte{1, 0, 0, 0, 0, 0, 0xa8, 0x0f, 0, 2}
				case protocol.TypeExMinute, protocol.TypeExHistMinute:
					header := 12
					if typ == protocol.TypeExHistMinute {
						header = 20
					}
					data := make([]byte, header+18)
					binary.LittleEndian.PutUint16(data[header-2:header], 1)
					binary.LittleEndian.PutUint16(data[header:header+2], 570)
					binary.LittleEndian.PutUint32(data[header+2:header+6], math.Float32bits(10))
					return data
				case protocol.TypeTrade:
					return []byte{1, 0, 0x3a, 2, 0xa8, 0x0f, 1, 3, 1, 0}
				case protocol.TypeHistoryTrade:
					return []byte{1, 0, 0, 0, 0, 0, 0x3a, 2, 0xa8, 0x0f, 1, 1, 0}
				case protocol.TypeExTrade, protocol.TypeExHistTrade:
					data := make([]byte, 32)
					binary.LittleEndian.PutUint16(data[14:16], 1)
					binary.LittleEndian.PutUint16(data[16:18], 570)
					binary.LittleEndian.PutUint32(data[18:22], 10000)
					binary.LittleEndian.PutUint16(data[30:32], 256)
					return data
				case protocol.TypeExQuoteList:
					return []byte{0, 0}
				default:
					t.Errorf("unexpected request type %x", typ)
					return nil
				}
			})
			quotes, err := c.GetQuote(code)
			if err != nil || len(quotes) != 1 || quotes[0].Price != 10 {
				t.Fatal(quotes, err)
			}
			bars, err := c.GetKline(protocol.TypeKlineDay, code, 0, 1)
			if err != nil || bars.Count != 1 {
				t.Fatal(bars, err)
			}
			minute, err := c.GetMinute(code)
			if err != nil || minute.Count != 1 || minute.List[0].Price != 10 {
				t.Fatal(minute, err)
			}
			minute, err = c.GetHistoryMinute("20261009", code)
			if err != nil || minute.Count != 1 || minute.Date != "20261009" {
				t.Fatal(minute, err)
			}
			trade, err := c.GetTrade(code, 0, 1)
			if err != nil || trade.Count != 1 || trade.List[0].Direction != -1 {
				t.Fatal(trade, err)
			}
			trade, err = c.GetHistoryTrade("20261009", code, 0, 1)
			if err != nil || trade.Count != 1 || trade.Date != "20261009" {
				t.Fatal(trade, err)
			}
			if extended {
				if quotes[0].Extended == nil || bars.List[0].Extended == nil || minute.List[0].Extended == nil ||
					trade.List[0].Extended == nil || trade.List[0].Price == nil || *trade.List[0].Price != 10 {
					t.Fatal("lost extended data or normalized trade price")
				}
			} else if quotes[0].Standard == nil || bars.List[0].Standard == nil || minute.List[0].Standard == nil || trade.List[0].Standard == nil || trade.List[0].Price == nil || *trade.List[0].Price != 10 {
				t.Fatal("lost standard data")
			}
			before := requests.Load()
			for _, call := range []func() error{
				func() error { _, err := c.GetQuote(wrong); return err },
				func() error { _, err := c.GetKline(9, wrong, 0, 1); return err },
				func() error { _, err := c.GetMinute(wrong); return err },
				func() error { _, err := c.GetTrade(wrong, 0, 1); return err },
			} {
				if err := call(); err == nil {
					t.Fatal("single connection accepted the other protocol")
				}
			}
			if requests.Load() != before {
				t.Fatal("protocol mismatch sent a request")
			}
			if _, ok := any(c.transport()).(CommonClient); ok {
				t.Fatal("transport still implements the business interface")
			}

			if extended {
				list, err := c.protocolClient.(*ExConn).GetQuoteList(31, 2, 0, 1)
				if err != nil || len(list) != 0 {
					t.Fatal("GetQuoteList migration failed", list, err)
				}
			}
		})
	}
}

func TestTradePageRejectsExcessRows(t *testing.T) {
	c := respondingStConn(t, func(_, _ []byte) []byte {
		return []byte{2, 0, 0x3a, 2, 0x20, 1, 3, 1, 0, 0x3b, 2, 1, 1, 1, 1, 0}
	})
	if got, err := c.GetTrade("sz.000001", 0, 2); err != nil || got.Count != 2 {
		t.Fatal("valid page rejected", got, err)
	}
	if got, err := c.GetTrade("sz.000001", 0, 1); err == nil || got != nil {
		t.Fatal("excess trades accepted", got, err)
	}
}

func TestReportFileRejectsBrokenLastChunk(t *testing.T) {
	for _, tail := range [][]byte{{1}, {1, 0}, {1, 0, 0}, {2, 0, 0, 0, 'a'}, {0, 0, 0, 0, 'a'}} {
		c := respondingStConn(t, func(_, b []byte) []byte {
			if binary.LittleEndian.Uint32(b) != 0 {
				return tail
			}
			n := binary.LittleEndian.Uint32(b[4:])
			return append(protocol.Bytes(n), make([]byte, n)...)
		})
		if got, err := c.GetReportFile("sample"); err == nil || got != nil {
			t.Errorf("tail %x returned %d bytes, err=%v", tail, len(got), err)
		}
	}
}

func TestFileChunkLengthValidation(t *testing.T) {
	c := respondingStConn(t, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeBlockMeta {
			return protocol.Bytes(uint32(30001))
		}
		return append(protocol.Bytes(uint32(30001)), make([]byte, 30001)...)
	})
	for _, get := range []func(string) ([]byte, error){c.GetReportFile, c.GetBlockFileRaw} {
		if data, err := get("sample"); err == nil || data != nil {
			t.Fatal("oversized chunk accepted", len(data), err)
		}
	}
}

func TestFileChunkTermination(t *testing.T) {
	for _, size := range []int{0, 17, 30000, 30017} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			want := bytes.Repeat([]byte{7}, size)
			c := respondingStConn(t, func(h, b []byte) []byte {
				if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeBlockMeta {
					return protocol.Bytes(uint32(size))
				}
				start, count := int(binary.LittleEndian.Uint32(b)), int(binary.LittleEndian.Uint32(b[4:]))
				end := min(start+count, size)
				return append(protocol.Bytes(uint32(end-start)), want[start:end]...)
			})
			got, err := c.GetReportFile("sample")
			if err != nil || !bytes.Equal(got, want) {
				t.Fatal("report differs", len(got), err)
			}
			got, err = c.GetBlockFileRaw("sample")
			if size == 0 {
				if err == nil {
					t.Fatal("empty metadata accepted")
				}
			} else if err != nil || !bytes.Equal(got, want) {
				t.Fatal("block differs", len(got), err)
			}
		})
	}
	// 已知大小的文件不能将提前遇到空块当作成功 EOF。
	c := respondingStConn(t, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeBlockMeta {
			return protocol.Bytes(uint32(17))
		}
		return make([]byte, 4)
	})
	if _, err := c.GetBlockFileRaw("truncated"); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("missing data not reported", err)
	}
}

func TestGetBlockDataPropagatesParseErrors(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		size, count, components int
		valid                   bool
	}{
		{"complete", 386 + 2813, 1, 1, true},
		{"empty", 386, 0, 0, true},
		{"missing component region", 399, 1, 1, false},
		{"oversized component count", 386 + 2813, 1, 401, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := make([]byte, tc.size)
			binary.LittleEndian.PutUint16(data[384:], uint16(tc.count))
			if tc.count > 0 {
				copy(data[386:], "Sample")
				binary.LittleEndian.PutUint16(data[395:], uint16(tc.components))
				copy(data[399:], "1600000")
			}
			c := respondingStConn(t, func(h, request []byte) []byte {
				if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeBlockMeta {
					return protocol.Bytes(uint32(len(data)))
				}
				start, size := int(binary.LittleEndian.Uint32(request)), int(binary.LittleEndian.Uint32(request[4:]))
				chunk := data[start:min(start+size, len(data))]
				return append(protocol.Bytes(uint32(len(chunk))), chunk...)
			})
			got, err := c.GetBlockData("sample.dat")
			if !tc.valid {
				if err == nil || got != nil {
					t.Fatal("malformed block data reported as success", got, err)
				}
				return
			}
			if err != nil || len(got) != tc.count {
				t.Fatal("valid block data changed", got, err)
			}
			if tc.count > 0 && (got[0].Name != "Sample" || len(got[0].Codes) != 1 || got[0].Codes[0] != "1600000") {
				t.Fatal("block fields changed", got)
			}
		})
	}
}

func TestBjRejectsPartialReport(t *testing.T) {
	for _, bad := range []string{"44|920002|2", "44|920002|2|Second", "44||2|Second|1|", "44|920002|2||1|", "44|920002|1|Second|1|", "44|92000x|2|Second|1|"} {
		c := bjReportClient(t, "# comment\r\n44|920001|2|First|1|\r\n"+bad)
		if resp, err := c.GetCodeAll(protocol.ExchangeBJ); err == nil || !strings.Contains(err.Error(), protocol.FileTdxBjMore) || !strings.Contains(err.Error(), "第 3 行") || resp != nil {
			t.Fatalf("坏行 %q 未阻止快照发布: %+v %v", bad, resp, err)
		}
	}
}
