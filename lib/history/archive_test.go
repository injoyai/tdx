package history

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

type entry struct {
	name string
	data []byte
}

func pack(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, e := range entries {
		w, err := z.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func localArchive(t *testing.T, b []byte) *Archive {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.zip")
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	a, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a
}

func record(date uint32) []byte {
	b := make([]byte, 32)
	for i, v := range []uint32{date, 12345, 12500, 12000, 12100, math.Float32bits(123.25), 103, 69} {
		binary.LittleEndian.PutUint32(b[i*4:], v)
	}
	return b
}

func TestArchiveDayUnits(t *testing.T) {
	// 官网样本。封闭基金的两条相邻日线分别按手和份记录。
	day := func(date, open, high, low, close, volume uint32, amount float32) []byte {
		b := make([]byte, 32)
		for j, v := range []uint32{date, open, high, low, close, math.Float32bits(amount), volume} {
			binary.LittleEndian.PutUint32(b[j*4:], v)
		}
		return b
	}
	a := localArchive(t, pack(t,
		entry{"sh/lday/sh204001.day", day(20060508, 15000, 15000, 15000, 15000, 100, 100000)},
		entry{"sz/lday/sz200012.day", day(19930119, 990, 990, 990, 990, 1300, 257000)},
		entry{"sz/lday/sz200986.day", day(20000706, 201, 220, 199, 202, 38932900, 80539056)},
		entry{"sz/lday/sz184720.day", append(day(20020422, 1400, 1400, 1300, 1300, 249632, 33417282),
			day(20020423, 1250, 1260, 1200, 1230, 26554000, 32575660)...)},
	))
	all, err := a.GetDays(Query{})
	if err != nil || len(all) != 5 {
		t.Fatal(all, err)
	}
	for j, want := range []struct {
		code   string
		close  float64
		volume int64
	}{
		{"sh.204001", 1.5, 1000}, {"sz.200012", 9.9, 26000}, {"sz.200986", 2.02, 38932900},
		{"sz.184720", 1.3, 24963200}, {"sz.184720", 1.23, 26554000},
	} {
		d := all[j]
		if d.Code != want.code || d.Raw != nil || d.Kline == nil || d.Kline.Close != want.close || d.Kline.Volume != want.volume {
			t.Fatal(want, d)
		}
		date := d.Kline.Time.Format(time.DateOnly)
		rows, err := a.GetDays(Query{Code: want.code, From: date, To: date})
		if err != nil || len(rows) != 1 || !reflect.DeepEqual(rows[0], d) {
			t.Fatal(rows, err)
		}
	}
}

func TestGetDays(t *testing.T) {
	a := localArchive(t, pack(t, entry{"sh\\lday\\sh600000.day", append(record(20240101), record(20240102)...)},
		entry{"sz/lday/sz000001.day", record(20240102)}, entry{"sz/lday/sz20x001.day", record(20240102)}))
	rows, err := a.GetDays(Query{From: "2024-01-02", To: "2024-01-02"})
	if err != nil || len(rows) != 2 || rows[0].Code != "sh.600000" || rows[1].Code != "sz.000001" {
		t.Fatal(rows, err)
	}
	rows, err = a.GetDays(Query{Code: "SH/stock.600000", To: "2024-01-01"})
	if err != nil || len(rows) != 1 || rows[0].Kline == nil || rows[0].Kline.Time.Day() != 1 {
		t.Fatal(rows, err)
	}
	for _, q := range []Query{{Code: "hk.00700"}, {From: "2024-02-30"}, {From: "2025-01-01", To: "2024-01-01"}} {
		if _, err = a.GetDays(q); err == nil {
			t.Fatal(q)
		}
	}
	for _, q := range []Query{{Code: "bj.920001"}, {From: "2024-02-01"}} {
		if rows, err = a.GetDays(q); err != nil || len(rows) != 0 {
			t.Fatal(rows, err)
		}
	}
	stop := errors.New("stop")
	n := 0
	err = a.WalkDays(Query{}, func(code string, rows []Day) error { n++; return stop })
	if n != 1 || !errors.Is(err, stop) {
		t.Fatal(n, err)
	}
	if _, err = a.GetStats(Query{}); err == nil {
		t.Fatal("错误的包类型")
	}
	if err = a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = a.GetDays(Query{}); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
}

const csvSample = "date,UP31_NUM,NEXT\r\n2024_01_03,0,\r\n2024_01_02,42,\"1,2\"\r\n"

func TestStats(t *testing.T) {
	a := localArchive(t, pack(t, entry{"ScJyData_zbca.csv", []byte(csvSample)}))
	rows, err := a.GetStats(Query{})
	if err != nil || len(rows) != 2 || rows[0].Date != "2024-01-03" || rows[0].Values["UP31_NUM"] != "0" || rows[1].Values["NEXT"] != "1,2" {
		t.Fatal(rows, err)
	}
	if v, ok := rows[0].Values["NEXT"]; !ok || v != "" {
		t.Fatal(rows[0])
	}
	rows, err = a.GetStats(Query{From: "2024-01-02", To: "2024-01-02"})
	if err != nil || len(rows) != 1 || rows[0].Date != "2024-01-02" {
		t.Fatal(rows, err)
	}
	if _, err = a.GetStats(Query{Code: "600000"}); err == nil {
		t.Fatal("市场统计不接受代码")
	}
	if _, err = a.GetDays(Query{}); err == nil {
		t.Fatal("包类型不符")
	}
	n := 0
	err = a.WalkStats(Query{}, func(row Stat) error { n++; return io.EOF })
	if n != 1 || !errors.Is(err, io.EOF) {
		t.Fatal(n, err)
	}
	if rows, err := DecodeStats([]byte("\ufeff" + csvSample)); err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	for _, s := range []string{"", "date,", "day,X", "date,X,X", csvSample + "2024_01_01,1", csvSample + "2024_02_30,0,1"} {
		if rows, err := DecodeStats([]byte(s)); err == nil || rows != nil {
			t.Fatal(s, rows, err)
		}
	}
}

func TestBadArchive(t *testing.T) {
	d := entry{"sh/lday/sh600000.day", record(20240101)}
	for _, items := range [][]entry{{d, d}, {d, {"sh\\lday\\sh600000.day", d.data}}, {d, {"ScJyData_zbca.csv", nil}}, {{"junk", nil}}, {{"sh/lday/sz000001.day", d.data}}, {{d.name, d.data[:31]}}} {
		b := pack(t, items...)
		if _, err := openArchive(t.Context(), bytes.NewReader(b), int64(len(b)), "", false); err == nil {
			t.Fatal(items)
		}
	}
	b := pack(t, d, entry{"sz/lday/sz000001.day", d.data})
	b[30+len(d.name)] ^= 1
	a := localArchive(t, b)
	if rows, err := a.GetDays(Query{Code: "000001"}); err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	if rows, err := a.GetDays(Query{}); !errors.Is(err, zip.ErrChecksum) || rows != nil {
		t.Fatal(rows, err)
	}
}
