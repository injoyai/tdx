package tdx

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/injoyai/tdx/v2/protocol"
)

func TestInstrumentsGlobalPaginationAndCompleteness(t *testing.T) {
	for _, mode := range []string{"complete", "empty", "missing", "first-missing", "early-short", "oversized"} {
		t.Run(mode, func(t *testing.T) {
			pages := 0
			c := marketTestClient(t, nil, func(h, b []byte) []byte {
				if binary.LittleEndian.Uint16(h[10:12]) == protocol.TypeExCount {
					data := make([]byte, 23)
					if mode != "empty" {
						binary.LittleEndian.PutUint32(data[19:23], 801)
					}
					return data
				}
				pages++
				start, n := binary.LittleEndian.Uint32(b[:4]), int(binary.LittleEndian.Uint16(b[4:6]))
				wantStart, wantCount := uint32(800), 1
				if mode == "early-short" {
					wantStart, wantCount = 799, 2
				}
				if (pages == 1 && (start != 0 || n != 800)) || (pages == 2 && (start != wantStart || n != wantCount)) || pages > 2 {
					t.Error("incorrect global pagination", start, n)
				}
				if mode == "early-short" && start == 0 {
					n--
				} else if mode == "first-missing" || (mode == "missing" || mode == "early-short") && start != 0 {
					n = 0
				}
				if mode == "oversized" {
					n++
				}
				return instrumentPage(n, protocol.ExchangeUS.Uint8(), "AAPL")
			})
			rows, err := c.GetInstruments()
			if mode == "missing" || mode == "first-missing" || mode == "early-short" || mode == "oversized" {
				if !errors.Is(err, io.ErrUnexpectedEOF) || rows != nil {
					t.Fatal("incomplete discovery returned partial success", len(rows), err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if mode == "empty" {
				if rows == nil || len(rows) != 0 || pages != 0 {
					t.Fatal("empty discovery queried a page", len(rows), pages)
				}
			} else if len(rows) != 801 || rows[800].Code != "AAPL" || pages != 2 {
				t.Fatal("global discovery lost instruments", len(rows), pages)
			}
		})
	}
}

func instrumentPage(n int, market uint8, code string) []byte {
	data := make([]byte, 6+n*64)
	binary.LittleEndian.PutUint16(data[4:6], uint16(n))
	for j := 0; j < n; j++ {
		p := 6 + j*64
		data[p+1] = market
		copy(data[p+5:p+14], code)
	}
	return data
}

func TestInstrumentsRejectConnectionChange(t *testing.T) {
	for _, position := range []string{"count", "last page", "after tail check"} {
		t.Run(position, func(t *testing.T) {
			var c *ExConn
			changeWriter := func() {
				c.waitMu.Lock()
				next := *c.writer
				next.server = "replacement connection"
				c.writer = &next
				c.waitMu.Unlock()
			}
			c = respondingExConn(t, func(h, b []byte) []byte {
				if binary.LittleEndian.Uint16(h[10:12]) == protocol.TypeExCount {
					if position == "count" {
						changeWriter()
					}
					data := make([]byte, 23)
					binary.LittleEndian.PutUint32(data[19:23], 801)
					if position == "after tail check" {
						binary.LittleEndian.PutUint32(data[19:], 2)
					}
					return data
				}
				if position == "after tail check" {
					if binary.LittleEndian.Uint32(b) == 0 {
						return instrumentPage(1, protocol.ExchangeUS.Uint8(), "AAPL")
					}
					return instrumentPage(0, 0, "")
				}
				n := int(binary.LittleEndian.Uint16(b[4:6]))
				if position == "last page" && binary.LittleEndian.Uint32(b[:4]) == 800 {
					changeWriter()
				}
				return instrumentPage(n, protocol.ExchangeUS.Uint8(), "AAPL")
			})
			if position == "after tail check" {
				// 尾页复查完成后、GetInstruments 返回前触发换线。
				WithLogger(slog.New(slog.NewTextHandler(frameTestWriter(func(b []byte) (int, error) {
					changeWriter()
					return len(b), nil
				}), nil)))(c.native)
			}
			rows, err := c.GetInstruments()
			if !errors.Is(err, io.ErrUnexpectedEOF) || rows != nil {
				t.Fatalf("changed connection returned %d rows, err=%v", len(rows), err)
			}
		})
	}
}

func TestInstrumentsReportedTail(t *testing.T) {
	const total, lastPage, end = 110910, 110400, 110893
	for _, tc := range []struct {
		mode   string
		checks int
	}{
		{"confirmed", 4},
		{"short-continues", 0},
		{"last-changed", 1},
		{"no-longer-empty", 2},
		{"later-data", 3},
		{"count-changed", 4},
		{"decode-error", 2},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			mode := tc.mode
			var log bytes.Buffer
			counts, checks := 0, 0
			c := respondingExConn(t, func(h, b []byte) []byte {
				if binary.LittleEndian.Uint16(h[10:12]) == protocol.TypeExCount {
					data := make([]byte, 23)
					n := uint32(total)
					counts++
					if counts > 1 {
						checks++
						if mode == "count-changed" {
							n = end
						}
					}
					binary.LittleEndian.PutUint32(data[19:23], n)
					return data
				}
				start, n := int(binary.LittleEndian.Uint32(b[:4])), int(binary.LittleEndian.Uint16(b[4:6]))
				switch {
				case start < lastPage && n == 800:
					return instrumentPage(n, protocol.ExchangeUS.Uint8(), "NVDA")
				case start == lastPage && n == total-lastPage:
					return instrumentPage(end-lastPage, 105, "SCH01805")
				case start == end && n == total-end:
					if mode == "short-continues" {
						return instrumentPage(n, 105, "SCH01806")
					}
				case start == end-1 && n == 1:
					checks++
					if mode == "last-changed" {
						return instrumentPage(1, 105, "SCH01806")
					}
					return instrumentPage(1, 105, "SCH01805")
				case start == end && n == 800:
					checks++
					if mode == "no-longer-empty" {
						return instrumentPage(1, 105, "SCH01806")
					}
					if mode == "decode-error" {
						return []byte{0} // Malformed page, distinct from a decoded empty page.
					}
				case start == total-1 && n == 1:
					checks++
					if mode == "later-data" {
						return instrumentPage(1, 105, "SCH01807")
					}
				default:
					t.Errorf("unexpected instrument request at %d for %d rows", start, n)
				}
				return instrumentPage(0, 0, "")
			})
			WithLogger(slog.New(slog.NewJSONHandler(&log, nil)))(c.native)

			rows, err := c.GetInstruments()
			switch mode {
			case "confirmed":
				if err != nil || len(rows) != end || rows[0].Code != "NVDA" || rows[end-1].Code != "SCH01805" {
					t.Fatalf("want %d readable rows, got %d: %v", end, len(rows), err)
				}
				for _, field := range []string{`"level":"WARN"`, `"server":"offline-test"`, `"reported_total":110910`, `"read_total":110893`} {
					if !strings.Contains(log.String(), field) {
						t.Errorf("warning is missing %s: %s", field, &log)
					}
				}
			case "short-continues":
				if err != nil || len(rows) != total || rows[total-1].Code != "SCH01806" || log.Len() != 0 {
					t.Fatalf("want %d rows and no warning, got %d: %v, log=%s", total, len(rows), err, &log)
				}
			default:
				if rows != nil || !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("want unexpected EOF and no rows, got %d rows: %v", len(rows), err)
				}
			}
			if checks != tc.checks {
				t.Errorf("want %d tail checks, got %d", tc.checks, checks)
			}
		})
	}
}

func useTestHKStore(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		if err := protocol.MarketHK.Use(protocol.WithStore(nil)); err != nil {
			t.Error(err)
		}
	})
	if err := protocol.MarketHK.Use(protocol.FileStore(dir)); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestMarketClientReusesOnlyCurrentProbeQuote(t *testing.T) {
	useTestHKStore(t)
	var requests atomic.Int32
	c := marketTestClient(t, func(_, b []byte) []byte { return testQuoteResponse(b) }, func(_, b []byte) []byte {
		n := requests.Add(1)
		q := make([]byte, 150)
		copy(q, b)
		if b[0] == 49 {
			binary.LittleEndian.PutUint32(q[14:], math.Float32bits(float32(n)))
		}
		return q
	})
	rows, err := c.GetQuote("hk.02800", "sz.000001", "hk.02800")
	if err != nil || len(rows) != 3 || requests.Load() != 3 || rows[0].PreClose != 2 ||
		rows[1].Instrument.Exchange != protocol.ExchangeSZ || rows[2].PreClose != 3 {
		t.Fatalf("expected two probes and a fresh quote for the duplicate: %+v, %v (%d requests)", rows, err, requests.Load())
	}
	rows, err = c.GetQuote("hk.02800")
	if err != nil || len(rows) != 1 || rows[0].PreClose != 4 || requests.Load() != 4 {
		t.Fatal("reused a previous request's quote", rows, err, requests.Load())
	}
}

func TestHongKongMarketRouting(t *testing.T) {
	useTestHKStore(t)
	var quotes atomic.Int32
	native := respondingExConn(t, func(header, body []byte) []byte {
		switch typ := binary.LittleEndian.Uint16(header[10:12]); typ {
		case protocol.TypeExQuote:
			quotes.Add(1)
			data := make([]byte, 150)
			copy(data, body)
			switch string(body[1:6]) {
			case "00823", "02800", "99998":
				if body[0] == 49 {
					binary.LittleEndian.PutUint32(data[14:], 0x42200000) // 前收 40
				}
			case "99997":
				binary.LittleEndian.PutUint32(data[14:], 0x42200000)
			case "99996":
				data[0] = 27 // 响应身份错误
			}
			return data
		case protocol.TypeExBars:
			code := string(body[1:6])
			if body[0] != 49 || (code != "99998" && code != "00823") {
				t.Errorf("wrong K-line identity: %x", body[:10])
			}
			if binary.LittleEndian.Uint32(body[14:18]) > 0 {
				return make([]byte, 20)
			}
			return testExtendedBar(20261118)
		default:
			t.Errorf("unexpected message type %x", typ)
			return nil
		}
	})
	unified := newMarketClient()
	t.Cleanup(func() { unified.Close() })
	unified.extended.dial = func(context.Context) (*ExConn, error) {
		return native, nil
	}
	// A cold lookup probes both markets. Context views and the unified client
	// share the route but each quote must still fetch fresh data.
	first, err := native.GetQuote("hk.00823")
	if err != nil || len(first) != 1 || first[0].Instrument.Exchange != protocol.ExchangeHKFund || quotes.Load() != 2 {
		t.Fatal(first, err, quotes.Load())
	}
	var workers sync.WaitGroup
	inputs := []string{"hk.00823", "hk/fund.00823", "hk/fund.00823", "hk.00823", "hk.00823", "hk/fund.00823"}
	for n, input := range inputs {
		workers.Go(func() {
			var client ExClient = native
			if n%2 == 0 {
				client = unified
			}
			view := WithContext(context.Background(), client)
			got, err := view.GetQuote(input)
			if err != nil || len(got) != 1 || got[0].Instrument.Exchange != protocol.ExchangeHKFund ||
				got[0].Extended.Market != 49 || got[0].Instrument.String() != "hk.00823" {
				t.Errorf("%s: %+v, %v", input, got, err)
			}
		})
	}
	workers.Wait()
	if quotes.Load() != int32(len(inputs)+2) {
		t.Fatalf("expected one quote request per resolved code, got %d", quotes.Load())
	}
	bars, err := native.GetKlineDayAll("hk.99998")
	if err != nil || len(bars.List) != 1 || bars.Instrument.Exchange != protocol.ExchangeHKFund {
		t.Fatal(bars, err)
	}
	empty, err := native.GetHistoryTrade("20261114", "hk.00823", 0, 1)
	if err != nil || empty.Count != 0 || empty.Instrument.Exchange != protocol.ExchangeHKFund {
		t.Fatal(empty, err)
	}
	got, err := native.GetQuote("hk.02800", "hk/fund.02800")
	if err != nil || len(got) != 2 || got[0].Extended.Market != 49 || got[1].Extended.Market != 49 {
		t.Fatal(got, err)
	}
	got, err = native.GetQuote("hk.99998")
	if err != nil || len(got) != 1 || got[0].Instrument.Exchange != protocol.ExchangeHKFund {
		t.Fatal(got, err)
	}
	// Initial probes (2), concurrent quotes, 99998 day probes (2),
	// 02800 probes and explicit quote (3), then one cached-route quote.
	if quotes.Load() != int32(len(inputs)+8) {
		t.Fatalf("expected two probes per unresolved query and one request per known quote, got %d", quotes.Load())
	}
	for _, tc := range []struct{ input, want string }{
		{"hk.99997", "同时在通达信市场 31 和 49 返回有效报价"},
		{"hk.99999", "未取得可确认市场的报价（候选市场 31、49）"},
		{"hk.99996", "扩展行情响应品种与请求不一致"},
	} {
		got, err := native.GetQuote(tc.input)
		if err == nil || !strings.Contains(err.Error(), tc.want) || got != nil {
			t.Fatalf("%s: %+v %v", tc.input, got, err)
		}
	}
}

func TestHongKongProbeRejectsNonFiniteQuote(t *testing.T) {
	dir := useTestHKStore(t)
	c := respondingExConn(t, func(_, body []byte) []byte {
		data := make([]byte, 150)
		copy(data, body)
		if body[0] == protocol.ExchangeHK.Uint8() {
			binary.LittleEndian.PutUint32(data[14:], math.Float32bits(float32(math.NaN())))
		}
		return data
	})
	const code = "hk.97987"
	if got, err := c.GetQuote(code); err == nil || got != nil {
		t.Error("accepted a non-finite quote", got, err)
	}
	if i, err := protocol.ResolveInstrument(code, nil); err == nil {
		t.Error("cached invalid assignment", i)
	}
	if _, err := os.Stat(filepath.Join(dir, "hk.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error("unexpected assignment file", err)
	}
}

func TestHongKongRouteCache(t *testing.T) {
	dir := useTestHKStore(t)
	var requests atomic.Int32
	var market atomic.Uint32
	serve := func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) != protocol.TypeExQuote {
			t.Errorf("unexpected request %x", h)
		}
		requests.Add(1)
		data := make([]byte, 150)
		copy(data, b)
		if uint32(b[0]) == market.Load() {
			binary.LittleEndian.PutUint32(data[14:], 0x42200000)
		}
		return data
	}
	c := respondingExConn(t, serve)
	second := respondingExConn(t, serve)
	const code = "hk.98991"
	if _, err := c.GetQuote(code); err == nil || requests.Load() != 2 {
		t.Fatal("empty quotes must not confirm a market", err, requests.Load())
	}
	market.Store(31)
	var wg sync.WaitGroup
	for n := range 8 {
		wg.Go(func() {
			client := c
			if n%2 == 1 {
				client = second
			}
			view := WithContext(context.Background(), client)
			got, err := view.GetQuote(code)
			if err != nil || len(got) != 1 || got[0].Instrument.Exchange != 31 {
				t.Error(got, err)
			}
		})
	}
	wg.Wait()
	// Two misses, one pair of probes, then seven independent quotes.
	if n := requests.Load(); n != 11 {
		t.Fatalf("concurrent requests sent %d quotes, want 11", n)
	}
	if i, err := protocol.ResolveInstrument(code, nil); err != nil || i.Exchange != 31 {
		t.Fatal("offline resolution missed probed route", i, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || files[0].Name() != "hk.json" {
		t.Fatal("expected one shared assignment file", files, err)
	}
	if err := protocol.MarketHK.Use(protocol.FileStore(dir)); err != nil {
		t.Fatal(err)
	}
	if i, err := protocol.ResolveInstrument(code, nil); err != nil || i.Exchange != 31 {
		t.Fatal("reloaded route unavailable offline", i, err)
	}

	c.waitMu.Lock()
	next := *c.writer
	c.writer = &next
	c.waitMu.Unlock()
	got, err := c.GetQuote(code)
	if err != nil || len(got) != 1 || got[0].Instrument.Exchange != 31 || requests.Load() != 12 {
		t.Fatal("reconnect lost shared route", got, err, requests.Load())
	}
	if err := protocol.MarketHK.Use(protocol.WithInstruments([]protocol.ExInstrument{{Market: 49, Code: "98991"}})); err != nil {
		t.Fatal(err)
	}
	market.Store(49)
	if err := protocol.MarketHK.Use(protocol.FileStore(dir)); err != nil {
		t.Fatal(err)
	}
	for _, client := range []*ExConn{c, second} {
		got, err = client.GetQuote(code)
		if err != nil || len(got) != 1 || got[0].Instrument.Exchange != 49 {
			t.Fatal("import must override the cached market", got, err)
		}
	}
	if requests.Load() != 14 {
		t.Fatal("imported routes should not probe", requests.Load())
	}
}

func TestHongKongImportDuringProbe(t *testing.T) {
	dir := useTestHKStore(t)
	var requests atomic.Int32
	c := respondingExConn(t, func(h, b []byte) []byte {
		data := make([]byte, 150)
		copy(data, b)
		switch requests.Add(1) {
		case 1:
			binary.LittleEndian.PutUint32(data[14:], 0x42200000) // 31 有报价
		case 2:
			if err := protocol.MarketHK.Use(protocol.WithInstruments([]protocol.ExInstrument{{Market: 49, Code: "98991"}})); err != nil {
				t.Error(err)
			}
		default:
			binary.LittleEndian.PutUint32(data[14:], 0x41a00000) // 49 最新报价
		}
		return data
	})
	for n := range 2 {
		if n == 1 {
			if err := protocol.MarketHK.Use(protocol.FileStore(dir)); err != nil {
				t.Fatal(err)
			}
		}
		got, err := c.GetQuote("hk.98991")
		if err != nil || len(got) != 1 || got[0].Instrument.Exchange != 49 ||
			got[0].Extended.Market != 49 || got[0].PreClose != 20 {
			t.Fatal("stale probe reused after import", got, err)
		}
	}
	if requests.Load() != 4 {
		t.Fatalf("want two probes and two quotes on the imported route, got %d", requests.Load())
	}
}

func TestHongKongImportedMarketRouting(t *testing.T) {
	dir, emptyDir := useTestHKStore(t), t.TempDir()
	for _, items := range [][]protocol.ExInstrument{
		{{Market: 31, Code: "98991"}, {Market: 31, Code: "98992"}},
		{{Market: 49, Code: "98991"}, {Market: 31, Code: "98993"}, {Market: 49, Code: "98993"}, {Market: 74, Code: "98994"}},
	} {
		if err := protocol.MarketHK.Use(protocol.WithInstruments(items)); err != nil {
			t.Fatal(err)
		}
	}
	checkRoutes := func() {
		t.Helper()
		for code, exchange := range map[string]protocol.Exchange{"98991": 49, "98992": 31, "98993": 49} {
			i, err := protocol.ResolveInstrument("hk."+code, nil)
			if err != nil || i.Exchange != exchange || i.Code != code {
				t.Fatalf("%s: %+v, %v", code, i, err)
			}
		}
		if i, err := protocol.ResolveInstrument("hk.98994", nil); err == nil {
			t.Fatalf("imported an unrelated market: %+v", i)
		}
	}
	checkRoutes()

	if err := protocol.MarketHK.Use(protocol.FileStore(emptyDir)); err != nil {
		t.Fatal(err)
	}
	if i, err := protocol.ResolveInstrument("hk.98991", nil); err == nil {
		t.Fatalf("expected the empty directory to clear learned routes: %+v", i)
	}
	if err := protocol.MarketHK.Use(protocol.FileStore(dir)); err != nil {
		t.Fatal(err)
	}
	checkRoutes()

	c := respondingExConn(t, func(header, body []byte) []byte {
		if typ := binary.LittleEndian.Uint16(header[10:12]); typ != protocol.TypeExQuote || body[0] != 49 || string(body[1:6]) != "98991" {
			t.Errorf("expected a direct market 49 quote, got type %x body %x", typ, body)
		}
		data := make([]byte, 150)
		copy(data, body)
		return data
	})
	if quotes, err := c.GetQuote("hk.98991"); err != nil || len(quotes) != 1 || quotes[0].Instrument.Exchange != 49 {
		t.Fatal(quotes, err)
	}

	file := filepath.Join(dir, "hk.json")
	if err := os.Rename(file, file+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := protocol.MarketHK.Use(protocol.WithInstruments([]protocol.ExInstrument{{Market: 31, Code: "98991"}})); err == nil {
		t.Fatal("expected the file replacement to fail")
	}
	checkRoutes()
}

func TestQuoteBatchValidatesBeforeRequests(t *testing.T) {
	useTestHKStore(t)
	var standard, extended atomic.Int32
	serve := func(_, b []byte) []byte {
		extended.Add(1)
		q := make([]byte, 150)
		copy(q, b)
		return q
	}
	c := marketTestClient(t, func(_, b []byte) []byte {
		standard.Add(1)
		return testQuoteResponse(b)
	}, serve)
	ex := respondingExConn(t, serve)
	for _, client := range []ExClient{c, ex} {
		if rows, err := client.GetQuote("hk.02800", "hk.HSI"); err == nil || rows != nil || extended.Load() != 0 {
			t.Errorf("invalid batch triggered a probe: %v, %v, requests=%d", rows, err, extended.Load())
		}
	}
	extended.Store(0)
	if rows, err := c.GetQuote("sz.000001", "hk.99999"); err == nil || rows != nil || standard.Load() != 0 || extended.Load() != 2 {
		t.Fatalf("expected only two probes on ambiguous batch: %v, %v, requests=%d/%d", rows, err, standard.Load(), extended.Load())
	}
}
