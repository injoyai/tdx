package pull

import (
	"context"
	"encoding/binary"
	"encoding/csv"
	"errors"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/injoyai/ios"
	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/metadata"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/protocol"
)

type tradeYears struct{ years []int }

func (c *tradeYears) RangeYear(year int, _ func(time.Time) bool) { c.years = append(c.years, year) }

func TestTradeExplicitYearRange(t *testing.T) {
	c := &tradeYears{}
	p := NewTrade(t.TempDir())
	p.Pool, p.Workday = fixedPool[tdx.StClient]{}, c
	if err := p.Pull(context.Background(), 2024, 2025, "sz.000001"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.years, []int{2024, 2025}) {
		t.Fatal("implicit years were downloaded", c.years)
	}
	for _, years := range [][2]int{{0, 2025}, {2025, 2024}, {2025, 10000}} {
		if err := p.Pull(context.Background(), years[0], years[1], "sz.000001"); err == nil {
			t.Fatal("invalid year range accepted", years)
		}
	}
	if err := p.Pull(nil, 2024, 2025, "sz.000001"); err == nil {
		t.Fatal("nil context accepted")
	}
}

type cancelTradePool struct{ entered chan struct{} }

func (p *cancelTradePool) DoContext(ctx context.Context, _ func(tdx.StClient) error) error {
	close(p.entered)
	<-ctx.Done()
	return ctx.Err()
}

type tradeDay struct{}

func (tradeDay) RangeYear(year int, fn func(time.Time) bool) {
	fn(time.Date(year, 1, 2, 15, 0, 0, 0, protocol.Location()))
}

type yearTradeClient struct {
	tdx.StClient
	clock  string
	byDate map[string][]string
	calls  int
}

func (c *yearTradeClient) GetHistoryTradeDay(date, code string) (*tdx.TradeResp, error) {
	c.calls++
	i, err := protocol.ParseInstrument(code)
	if err != nil {
		return nil, err
	}
	resp := &tdx.TradeResp{Instrument: i, Date: date}
	clocks := c.byDate[date]
	if c.clock != "" {
		clocks = []string{c.clock}
	}
	for _, clock := range clocks {
		tr := &protocol.Trade{Time: clock, Price: 10, Volume: 1}
		resp.List = append(resp.List, tdx.Trade{Date: date, Time: clock + ":00", Price: &tr.Price, Volume: 100, Standard: tr})
	}
	resp.Count = len(resp.List)
	return resp, nil
}

const priorTradeCSV = "日期,时间,价格(元),成交量(股),成交额(元),方向\n2025-01-02,09:30,10,100,1000,0\n"

func TestTradeYearRefresh(t *testing.T) {
	days, err := metadata.NewWorkday(model.WorkdaySnapshot{
		Market: protocol.MarketSH, Source: "fixture", From: "2025-01-01", Through: "2025-12-31",
		Dates: []string{"2025-01-02", "2025-01-03", "2025-01-06"},
	})
	if err != nil {
		t.Fatal(err)
	}
	read := func(t *testing.T, root string) map[string]string {
		t.Helper()
		files := make(map[string]string)
		for _, dir := range []string{"分时成交", "1分钟", "5分钟", "15分钟", "30分钟", "60分钟"} {
			b, err := os.ReadFile(filepath.Join(root, dir, "sz000001-2025.csv"))
			if err != nil {
				t.Fatal(err)
			}
			files[dir] = string(b)
		}
		return files
	}
	for _, tc := range []struct {
		name   string
		clocks []string
		reject bool
	}{
		{"missing day", nil, true},
		{"fewer trades", []string{"09:31"}, true},
		{"only after close", []string{"15:05", "15:06"}, true},
		{"correction and growth", []string{"09:31", "09:32"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &yearTradeClient{byDate: map[string][]string{"20250102": {"09:31", "09:31"}, "20250103": {"09:32"}}}
			p := NewTrade(t.TempDir())
			p.Pool, p.Workday = fixedPool[tdx.StClient]{c}, days
			p.CodeName = func(string) string { return "测试,名称" }
			if err := p.PullYear(t.Context(), 2025, "sz.000001"); err != nil {
				t.Fatal(err)
			}
			before := read(t, p.Dir)
			// 另一日新增分笔，全年总数不减少。1 月 6 日始终没有成交。
			c.byDate["20250102"] = tc.clocks
			c.byDate["20250103"] = []string{"09:32", "09:33", "09:34"}
			err := p.Pull(t.Context(), 2025, 2025, "sz.000001")
			if (err != nil) != tc.reject || (err != nil && !strings.Contains(err.Error(), "2025-01-02")) {
				t.Errorf("reject=%v err=%v", tc.reject, err)
			}
			for dir, data := range read(t, p.Dir) {
				if (data == before[dir]) != tc.reject {
					t.Errorf("%s 文件保留状态不符", dir)
				}
			}
		})
	}
	// 只剩一个周期的旧文件时，校验失败也不能新建其他周期。
	for _, tc := range []struct{ name, old string }{
		{"minute only", "日期,时间\n2025-01-02,09:30\n"},
		{"bad header", "时间,日期\n"},
		{"truncated row", "日期,时间\n2025-01-03,09:30\n2025-01-03\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := NewTrade(t.TempDir())
			c := &yearTradeClient{byDate: map[string][]string{"20250103": {"09:32"}}}
			p.Pool, p.Workday = fixedPool[tdx.StClient]{c}, days
			path := filepath.Join(p.Dir, "60分钟", "sz000001-2025.csv")
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.old), 0600); err != nil {
				t.Fatal(err)
			}
			if err := p.PullYear(t.Context(), 2025, "sz.000001"); err == nil || !strings.Contains(err.Error(), "60分钟") {
				t.Errorf("expected old minute CSV error, got %v", err)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != tc.old {
				t.Fatal("原文件被替换", err)
			}
			if entries, err := os.ReadDir(p.Dir); err != nil || len(entries) != 1 {
				t.Fatal("意外创建了文件或目录", entries, err)
			}
		})
	}
}

func TestTradeYearCoverage(t *testing.T) {
	calendar := func(from, through string, dates ...string) *metadata.Workday {
		t.Helper()
		w, err := metadata.NewWorkday(model.WorkdaySnapshot{
			Market: protocol.MarketSH, Source: "fixture", From: from, Through: through, Dates: dates,
		})
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	const start, end, day = "2025-01-01", "2025-12-31", "2025-01-02"
	full := calendar(start, end, day)
	partial := calendar(day, end, day)
	t.Run("missing volume scale", func(t *testing.T) {
		p := NewTrade(t.TempDir())
		c := &yearTradeClient{clock: "09:31"}
		p.Pool, p.Workday = fixedPool[tdx.StClient]{c}, full
		err := p.PullYear(context.Background(), 2025, "sh.019001")
		if err == nil || !strings.Contains(err.Error(), "成交量倍率") || c.calls != 0 {
			t.Fatal(err, c.calls)
		}
		if entries, err := os.ReadDir(p.Dir); err != nil || len(entries) != 0 {
			t.Fatal(entries, err)
		}
	})
	t.Run("current year", func(t *testing.T) {
		p := Trade{Workday: calendar(start, day, day)}
		at := time.Date(2025, 1, 2, 15, 59, 0, 0, time.UTC)
		if !p.coversYear(2025, at) || p.coversYear(2025, at.Add(time.Minute)) {
			t.Fatal("当年日历应覆盖到北京时间当天")
		}
	})
	for _, tc := range []struct {
		name string
		days interface {
			RangeYear(int, func(time.Time) bool)
		}
		oldDir string
		clock  string
		calls  int
		want   string
	}{
		{"uncovered", calendar("2026-12-11", "2026-12-11", "2026-12-11"), "分时成交", "", 0, "keep"},
		{"missing start", partial, "分时成交", "09:31", 0, "keep"},
		{"missing end", calendar(start, day, day), "60分钟", "09:31", 0, "keep"},
		{"unknown coverage", tradeDay{}, "分时成交", "09:31", 0, "keep"},
		{"no trading dates", calendar(start, end), "分时成交", "", 0, "keep"},
		{"empty response", full, "分时成交", "", 1, "keep"},
		{"no intraday rows", full, "60分钟", "15:05", 1, "keep"},
		{"empty first scan", calendar("", ""), "", "", 0, "skip"},
		{"first observed dates", partial, "", "09:31", 1, "write"},
		{"first custom calendar", tradeDay{}, "", "09:31", 1, "write"},
		{"complete refresh", full, "分时成交", "09:31", 1, "write"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := NewTrade(t.TempDir())
			c := &yearTradeClient{clock: tc.clock}
			p.Pool, p.Workday = fixedPool[tdx.StClient]{c}, tc.days
			const file = "sz000001-2025.csv"
			old := filepath.Join(p.Dir, tc.oldDir, file)
			if tc.oldDir != "" {
				if err := os.MkdirAll(filepath.Dir(old), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(old, []byte(priorTradeCSV), 0644); err != nil {
					t.Fatal(err)
				}
			}
			err := p.PullYear(context.Background(), 2025, "sz.000001")
			if (err != nil) != (tc.want == "keep") || c.calls != tc.calls {
				t.Fatalf("err=%v requests=%d want=%s requests=%d", err, c.calls, tc.want, tc.calls)
			}
			for _, dir := range []string{"分时成交", "1分钟", "5分钟", "15分钟", "30分钟", "60分钟"} {
				data, err := os.ReadFile(filepath.Join(p.Dir, dir, file))
				switch {
				case tc.want == "write":
					if err != nil || string(data) == priorTradeCSV || !strings.Contains(string(data), day) {
						t.Fatalf("%s 未写入交易日 %s: %v", dir, day, err)
					}
				case dir == tc.oldDir:
					if err != nil || string(data) != priorTradeCSV {
						t.Fatalf("%s 原文件被替换: %v", dir, err)
					}
				case !os.IsNotExist(err):
					t.Fatalf("%s 意外创建了文件: %v", dir, err)
				}
			}
		})
	}
}

type repeatedTradeDay struct{}

func (repeatedTradeDay) RangeYear(year int, fn func(time.Time) bool) {
	day := time.Date(year, 1, 2, 15, 0, 0, 0, protocol.Location())
	if fn(day) {
		fn(day)
	}
}

func TestTradeCancellationBeforeBorrowDoesNotExport(t *testing.T) {
	p := NewTrade(filepath.Join(t.TempDir(), "export"))
	waiting := &cancelTradePool{entered: make(chan struct{})}
	p.Pool, p.Workday = waiting, tradeDay{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- p.PullYear(ctx, 2025, "sz.000001") }()
	select {
	case <-waiting.entered:
	case <-time.After(time.Second):
		t.Fatal("trade did not wait for connection")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("trade ignored cancellation")
	}
	if _, err := os.Stat(p.Dir); !os.IsNotExist(err) {
		t.Fatal("canceled trade created export files", err)
	}
}

type tradeTestCodes struct{}

func (tradeTestCodes) GetName(string) string { return "测试股票" }

func TestTradeMissingDependencies(t *testing.T) {
	downloader := NewTrade(t.TempDir())
	if err := downloader.PullYear(context.Background(), 2025, "sz.000001"); err == nil || !strings.Contains(err.Error(), "Pool") {
		t.Fatal("missing pool", err)
	}
	downloader.Pool = fixedPool[tdx.StClient]{}
	if err := downloader.PullYear(context.Background(), 2025, "sz.000001"); err == nil || !strings.Contains(err.Error(), "Workday") {
		t.Fatal("missing calendar", err)
	}
}

func TestTradePeriods(t *testing.T) {
	t.Run("stock", func(t *testing.T) { testTradePeriods(t, "sz.000001", "成交量(股)", 100, 10, 1000) })
	t.Run("convertible bond", func(t *testing.T) { testTradePeriods(t, "sh/bond.113052", "成交量(张)", 10, 1, 10) })
	t.Run("index", func(t *testing.T) { testTradePeriods(t, "sh.000001", "成交量(股)", 0, 10, 100) })
}

func testTradePeriods(t *testing.T, code, volumeTitle string, units, price, tradeAmount int) {
	reader, server := net.Pipe()
	t.Cleanup(func() { server.Close() })
	go func() {
		for {
			header := make([]byte, 12)
			if _, err := io.ReadFull(server, header); err != nil {
				return
			}
			body := make([]byte, int(binary.LittleEndian.Uint16(header[6:8]))-2)
			if _, err := io.ReadFull(server, body); err != nil {
				return
			}
			typ := binary.LittleEndian.Uint16(header[10:12])
			if typ != protocol.TypeHistoryTrade && typ != protocol.TypeKline {
				continue
			}
			// 每日一笔：09:29，10 元，1 手；响应包含记录数及四字节保留位。
			data := []byte{1, 0, 0, 0, 0, 0, 0x39, 0x02, 0xa8, 0x0f, 1, 0, 0}
			if typ == protocol.TypeKline {
				data = protocol.Bytes(uint16(2))
				for _, day := range []uint32{20250102, 20250103} {
					data = append(data, protocol.Bytes(day)...)
					price := []byte{0}
					if day == 20250102 {
						price = []byte{0x90, 0x9c, 1}
					}
					data = append(data, price...)
					data = append(data, 0, 0, 0)
					data = append(data, protocol.Bytes(math.Float32bits(1))...)
					data = append(data, protocol.Bytes(math.Float32bits(1000))...)
					if protocol.IsIndex(code) {
						data = append(data, 0, 0, 0, 0) // 涨跌家数。
					}
				}
			}
			resp := make([]byte, 16+len(data))
			copy(resp, []byte{0xb1, 0xcb, 0x74, 0, 0x1c})
			copy(resp[5:9], header[1:5])
			copy(resp[10:12], header[10:12])
			binary.LittleEndian.PutUint16(resp[12:14], uint16(len(data)))
			binary.LittleEndian.PutUint16(resp[14:16], uint16(len(data)))
			copy(resp[16:], data)
			if _, err := server.Write(resp); err != nil {
				return
			}
		}
	}()
	c, err := tdx.DialWith(func(context.Context) (ios.ReadWriteCloser, string, error) {
		return reader, "test", nil
	}, tdx.WithRedial(false))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetTimeout(time.Second)

	now := time.Now().In(protocol.Location())
	snapshot := model.WorkdaySnapshot{Market: protocol.MarketSH, Source: "fixture", From: "2025-01-02", Through: now.Format(time.DateOnly)}
	for _, date := range []time.Time{
		time.Date(2025, 1, 2, 15, 0, 0, 0, protocol.Location()),
		time.Date(2025, 1, 3, 15, 0, 0, 0, protocol.Location()),
		time.Date(now.Year(), now.Month(), now.Day(), 15, 0, 0, 0, now.Location()),
	} {
		snapshot.Dates = append(snapshot.Dates, date.Format(time.DateOnly))
	}
	w, err := metadata.NewWorkday(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	downloader := NewTrade(dir)
	downloader.Pool = fixedPool[tdx.StClient]{c}
	downloader.Workday = w
	downloader.CodeName = (tradeTestCodes{}).GetName
	if err := downloader.PullYear(context.Background(), 2025, code); err != nil {
		t.Fatal(err)
	}
	i, err := protocol.ParseInstrument(code)
	if err != nil {
		t.Fatal(err)
	}
	filename := i.StorageCode() + "-2025.csv"
	file, err := os.Open(filepath.Join(dir, "分时成交", filename))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	trades, err := csv.NewReader(file).ReadAll()
	if err != nil || len(trades) != 3 || trades[0][3] != volumeTitle ||
		trades[1][2] != strconv.Itoa(price) || trades[1][3] != strconv.Itoa(units) || trades[1][4] != strconv.Itoa(tradeAmount) {
		t.Fatalf("incorrect trade export: %v, err=%v", trades, err)
	}
	for _, period := range []int{1, 5, 15, 30, 60} {
		t.Run(strconv.Itoa(period), func(t *testing.T) {
			f, err := os.Open(filepath.Join(dir, strconv.Itoa(period)+"分钟", filename))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			rows, err := csv.NewReader(f).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			if got, want := len(rows)-1, 2*((241+period-1)/period); got != want {
				t.Fatalf("data rows=%d, want %d", got, want)
			}
			if rows[0][8] != volumeTitle || rows[1][1] != "09:30" || rows[1][8] != strconv.Itoa(units) || rows[2][1] != time.Date(2025, 1, 2, 9, 30+period, 0, 0, protocol.Location()).Format("15:04") {
				t.Fatalf("auction/session boundary changed: first=%v second=%v", rows[1], rows[2])
			}
			for i := 2; i < len(rows); i++ {
				if rows[i][0]+rows[i][1] < rows[i-1][0]+rows[i-1][1] {
					t.Fatal("CSV rows out of source-time order")
				}
			}
			volume := 0
			amount := 0.0
			for _, row := range rows[1:] {
				v, err := strconv.Atoi(row[8])
				if err != nil {
					t.Fatal(err)
				}
				volume += v
				if row[7] != strconv.Itoa(price) {
					t.Fatalf("close=%s, want %d yuan", row[7], price)
				}
				a, err := strconv.ParseFloat(row[9], 64)
				if err != nil {
					t.Fatal(err)
				}
				amount += a
			}
			if volume != 2*units {
				t.Fatalf("volume=%d, want %d", volume, 2*units)
			}
			if amount != float64(2*tradeAmount) {
				t.Fatalf("amount=%v, want %d yuan", amount, 2*tradeAmount)
			}
		})
	}
	t.Run("duplicate day", func(t *testing.T) {
		p := NewTrade(filepath.Join(t.TempDir(), "export"))
		p.Pool, p.Workday = downloader.Pool, repeatedTradeDay{}
		if err := p.PullYear(context.Background(), 2025, code); err == nil || !strings.Contains(err.Error(), "2025-01-02 09:30") {
			t.Fatalf("expected duplicate minute error, got %v", err)
		}
		if _, err := os.Stat(p.Dir); !os.IsNotExist(err) {
			t.Fatal("export started before checking the minutes", err)
		}
	})
}

func TestTradeYearInterruptedExport(t *testing.T) {
	for _, cancelExport := range []bool{true, false} {
		p := NewTrade(t.TempDir())
		days, err := metadata.NewWorkday(model.WorkdaySnapshot{
			Market: protocol.MarketSH, Source: "fixture", From: "2025-01-01", Through: "2025-12-31", Dates: []string{"2025-01-02"},
		})
		if err != nil {
			t.Fatal(err)
		}
		p.Pool, p.Workday = fixedPool[tdx.StClient]{&yearTradeClient{clock: "09:31"}}, days
		old := filepath.Join(p.Dir, "分时成交", "sz000001-2025.csv")
		if err := os.MkdirAll(filepath.Dir(old), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(old, []byte(priorTradeCSV), 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		p.CodeName = func(string) string {
			if cancelExport {
				cancel()
			} else if err := os.WriteFile(filepath.Join(p.Dir, "60分钟"), []byte("blocked"), 0600); err != nil {
				t.Fatal(err)
			}
			return "name"
		}
		err = p.PullYear(ctx, 2025, "sz.000001")
		cancel()
		if err == nil || errors.Is(err, context.Canceled) != cancelExport {
			t.Fatalf("cancel=%v: %v", cancelExport, err)
		}
		if data, err := os.ReadFile(old); err != nil || string(data) != priorTradeCSV {
			t.Fatal("old file replaced", err)
		}
		if paths, err := filepath.Glob(filepath.Join(p.Dir, ".trade-*")); err != nil || len(paths) != 0 {
			t.Fatal("staging directory leaked", paths, err)
		}
	}
}
