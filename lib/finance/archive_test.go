package finance

import (
	"archive/zip"
	"bytes"
	"crypto/md5"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type entry struct {
	name string
	data []byte
}

func pack(t *testing.T, items ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, it := range items {
		f, err := w.CreateHeader(&zip.FileHeader{Name: it.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(it.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func (e entry) line() string {
	return fmt.Sprintf("%s,%x,%d\r\n", e.name, md5.Sum(e.data), len(e.data))
}

func local(t *testing.T, data []byte) (*Archive, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "local.zip")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	a, err := OpenFile(path)
	if err == nil {
		t.Cleanup(func() { a.Close() })
	}
	return a, err
}

func TestLocalReports(t *testing.T) {
	first := entry{"gpcw20231231.dat", reportData(20231231, 314, "000001", "600519")}
	setFN(first.data, 1, 314, 240410)
	setFN(first.data, 1, 308, -2.25)
	second := entry{"gpcw20240331.dat", reportData(20240331, 314, "600519")}
	a, err := local(t, pack(t, first, second))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := a.GetReports(Query{Code: "sh/stock.600519", From: "2023-12-31", To: "2024-03-31"})
	if err != nil || len(rows) != 2 || rows[0].Announce != "2024-04-10" || rows[1].Period != "2024-03-31" {
		t.Fatal(len(rows), err)
	}
	if v, ok := rows[0].FN(308); !ok || v != -22500 || v != rows[0].ParentProfitTTM {
		t.Fatal("FN308 单位错误", v)
	}
	rows, err = a.GetReports(Query{Period: "2023-12-31"})
	if err != nil || len(rows) != 2 || rows[0].Code != "sz.000001" {
		t.Fatal(len(rows), err)
	}
	rows, err = a.GetReports(Query{Code: "000001", From: "2024-01-01"})
	if err != nil || len(rows) != 0 {
		t.Fatal(len(rows), err)
	}
	for _, q := range []Query{{Code: "sh.000001"}, {Code: "hk.00700"}, {Period: "2023-02-29"}, {From: "2024-01-01", To: "2023-01-01"}, {Period: "2023-12-31", From: "2023-01-01"}} {
		if _, err = a.GetReports(q); err == nil {
			t.Errorf("无效查询 %+v", q)
		}
	}
	if _, err = a.GetStocks(Query{}); err == nil {
		t.Error("包类型不符")
	}
	bad, err := local(t, pack(t, first, entry{"gpcw20240930.dat", second.data}))
	if err != nil {
		t.Fatal(err)
	}
	if rows, err = bad.GetReports(Query{}); err == nil || rows != nil {
		t.Fatal("未拒绝报告期冲突或返回了部分结果")
	}
	if rows, err = bad.GetReports(Query{Period: "2023-12-31"}); err != nil || len(rows) != 2 {
		t.Fatal("不应读取范围外的报告期", err)
	}
}

func TestLocalStocks(t *testing.T) {
	sh := entry{"gpsh600519.dat", bytes.Join([][]byte{
		record(21, 20250102, 3.5, 0),
		record(5, 201501, 1, 2), record(35, 201512, 3, 4),
		record(16, 20250103, 100, 0), record(49, 0, 0, 0),
	}, nil)}
	bj := entry{"gpbj430017.dat", record(16, 20250103, 20, 0)}
	bk := entry{"gpsh880081.dat", record(16, 20250103, 30, 0)}
	a, err := local(t, pack(t, sh, bj, bk, entry{"gpszsh.txt", []byte(sh.line() + bk.line())}))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := a.GetStocks(Query{Code: "SH600519", To: "2025-01-02"})
	if err != nil || len(rows) != 3 || rows[0].Code != "sh.600519" || rows[0].Series != GP ||
		rows[0].Value1 != 3.5 || rows[1].Date != "2015-01" || rows[2].Date != "2015-12" {
		t.Fatal(rows, err)
	}
	rows, err = a.GetStocks(Query{Code: "sh.600519", From: "2015-01-01"})
	if err != nil || len(rows) != 4 || rows[0].Date != "2025-01-02" || rows[1].Date != "2015-01" ||
		rows[2].Date != "2015-12" || rows[3].Date != "2025-01-03" {
		t.Fatal(rows, err)
	}
	rows, err = a.GetStocks(Query{From: "2025-01-03", To: "2025-01-03"})
	if err != nil || len(rows) != 3 || rows[1].Code != "bj.430017" || rows[2].Series != BK || rows[2].GPName() != "" {
		t.Fatal(rows, err)
	}
	if rows[0].Value1 != 1000000 || rows[1].Value1 != 200000 || rows[2].Value1 != 3000000000 {
		t.Fatal("GP16、BK16 金额单位错误", rows)
	}
	if _, ok := rows[2].MarketCap(); ok {
		t.Fatal("BK16 被当作 GP16")
	}
	if _, err = a.GetStocks(Query{Period: "2025-01-03"}); err == nil {
		t.Fatal("股票包不应接受报告期")
	}
	stop := errors.New("stop")
	n := 0
	err = a.WalkStocks(Query{}, func(code string, rows []StockRecord) error {
		n++
		if code != "sh.600519" || len(rows) != 5 || rows[1].Date != "2015-01" ||
			rows[2].Date != "2015-12" || rows[4].Date != "" {
			t.Fatal(code, rows)
		}
		return stop
	})
	if !errors.Is(err, stop) || n != 1 {
		t.Fatal(n, err)
	}
	if err = a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = a.GetStocks(Query{}); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
}

func TestStockMonthRange(t *testing.T) {
	a, err := local(t, pack(t, entry{"gpsh600228.dat", record(5, 201602, 1, 2)}))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		from, to string
		want     int
	}{
		{"2016-02-01", "2016-02-29", 1},
		{"2016-01-15", "2016-03-15", 1},
		{"2016-02-01", "2016-02-28", 0},
		{"2016-02-02", "2016-02-29", 0},
		{"2016-02-01", "2016-02-15", 0},
		{"2016-02-16", "2016-02-29", 0},
		{"2016-02-15", "2016-02-15", 0},
		{"2016-02-01", "", 1},
		{"2016-02-02", "", 0},
		{"", "2016-02-29", 1},
		{"", "2016-02-28", 0},
	} {
		q := Query{From: tc.from, To: tc.to}
		rows, err := a.GetStocks(q)
		if err != nil || len(rows) != tc.want || (tc.want == 1 && rows[0].Date != "2016-02") {
			t.Errorf("查询 %+v 期望 %d 行，得到 %v，错误 %v", q, tc.want, rows, err)
		}
	}
}

func TestStockRangeRejectsInvalidDate(t *testing.T) {
	data := append(record(5, 201602, 1, 2), record(5, 201513, 3, 4)...)
	a, err := local(t, pack(t, entry{"gpsh600228.dat", data}))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := a.GetStocks(Query{From: "2016-02-01"})
	if err == nil || rows != nil {
		t.Fatal("范围筛选掩盖了无效月份或返回了部分结果", rows, err)
	}
}

func TestMarketRecordsDoNotUseGP(t *testing.T) {
	const date = 20250102
	data := bytes.Join([][]byte{
		record(1, date, 184712288, 999820.0625),
		record(3, date, 67, 49),
		record(11, date, 6693.64, 41224.88),
		record(12, date, 37.05, 37.05),
		record(13, date, 1, 2),
		record(16, date, 84.2, 80.34),
		record(21, date, 1, 2),
	}, nil)
	a, err := local(t, pack(t, entry{"gpsh999999.dat", data}))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := a.GetStocks(Query{Code: "sh.999999"})
	if err != nil || len(rows) != 7 {
		t.Fatal(rows, err)
	}
	if rows[0].Value1 != 1847122880000 || rows[0].Value2 != 9998200625 || rows[1].Value1 != 67 || rows[1].Value2 != 49 {
		t.Fatal(rows)
	}
	for _, r := range rows {
		_, holders := r.Shareholders()
		_, _, balance := r.MarginBalance()
		_, _, trading := r.MarginTrading()
		_, _, short := r.ShortSelling()
		_, _, net := r.MarginNet()
		_, cap := r.MarketCap()
		_, yield := r.DividendYield()
		if r.Series != SC || r.GPName() != "" || holders || balance || trading || short || net || cap || yield {
			t.Errorf("市场统计被解释成 GP%02d %s", r.Type, r.GPName())
		}
	}
}

func TestBadArchive(t *testing.T) {
	gp := entry{"gpsz000001.dat", record(16, 20250102, 1, 0)}
	cw := entry{"gpcw20241231.dat", reportData(20241231, 1, "000001")}
	for _, items := range [][]entry{
		{gp, gp}, {gp, cw}, {{"misc", nil}}, {{"gpcw20241331.dat", nil}}, {{"gpsz00X001.dat", nil}},
		{gp, {"gpszsh.txt", []byte("invalid")}},
		{gp, {"gpszsh.txt", []byte(gp.line() + gp.line())}},
		{gp, {"gpszsh.txt", []byte((entry{gp.name, nil}).line())}},
		{cw, {"gpcw.txt", []byte((entry{"gpcw20241231.zip", nil}).line())}},
	} {
		if _, err := local(t, pack(t, items...)); err == nil {
			t.Errorf("接受了错误归档 %s", items[0].name)
		}
	}
	bad := pack(t, gp)
	bad[30+len(gp.name)] ^= 1
	a, err := local(t, bad)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.GetStocks(Query{}); !errors.Is(err, zip.ErrChecksum) {
		t.Fatal(err)
	}
}
