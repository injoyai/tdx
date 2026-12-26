package history

import (
	"encoding/binary"
	"math"
	"testing"
	"time"
)

func TestDayUnits(t *testing.T) {
	for _, tc := range []struct {
		code   string
		price  float64
		volume int64
	}{
		{"sh.900957", 12.345, 103}, {"sh.132001", 1.2345, 1030},
		{"sz.131810", 1.2345, 1030}, {"sz.131900", 1.2345, 1030},
		{"600000", 123.45, 103}, {"sz000001", 123.45, 103}, {"bj.920001", 123.45, 103},
		{"sh/index.000001", 123.45, 10300}, {"bj.899050", 123.45, 10300}, {"sh.880001", 123.45, 10300},
		{"sh.510300", 12.345, 103}, {"sz.159915", 12.345, 103}, {"sh.113001", 1.2345, 1030}, {"sz.123001", 1.2345, 1030},
	} {
		rows, err := DecodeDay(tc.code, record(20240229))
		if err != nil || len(rows) != 1 {
			t.Fatal(tc.code, err)
		}
		d := rows[0]
		if d.Raw != nil || d.Kline == nil || d.Kline.Open != tc.price || d.Kline.Volume != tc.volume || d.Kline.Amount != 123.25 || d.Kline.Time.Format(time.DateOnly) != "2024-02-29" {
			t.Fatal(tc.code, d)
		}
	}
}

func TestDayAmountRounding(t *testing.T) {
	// 文件中的金额为 float32，三组整手交易的精确金额都落在相邻值的中点。
	for _, tc := range []struct {
		price, lots uint32
		exact       uint64
	}{
		{1010, 470610, 47_531_610},
		{1100, 419431, 46_137_410},
		{1350, 209719, 28_312_065},
	} {
		p := tc.price
		r := DayRecord{Date: 20020418, Open: p, High: p, Low: p, Close: p, Volume: tc.lots}
		for _, test := range []struct {
			amount float32
			want   int64
		}{
			{float32(tc.exact), int64(tc.lots) * 100},
			{math.Nextafter32(float32(tc.exact), 0), -1},
			{float32(float64(tc.exact) / 100), int64(tc.lots)},
		} {
			r.Amount = test.amount
			checkVolume(t, "sz.184720", r, test.want)
		}
	}
}

func TestDayVolume(t *testing.T) {
	for _, tc := range []struct {
		code              string
		low, high, volume uint32
		amount            float32
		want              int64 // -1 表示只保留原始记录
	}{
		{"sz.200002", 12000, 12500, 103, 12715.35, 103},
		{"sz.200012", 990, 990, 1300, 257000, 26000},
		{"sz.200012", 990, 990, 5, 999.9, 100},
		{"sz.200012", 990, 990, 5, 995, -1},
		{"sz.184720", 1000, 1000, 5, 550, 500},
		{"sz.184720", 1000, 1000, 5, 550.5, -1},
		{"sz.184720", 1000, 1001, 5, 550.55, 500},
		{"sz.184720", 1000, 1001, 5, 550.75, -1},
		{"sz.184720", 1350, 1350, 46135, 6228240, 4613500},
		{"sz.184720", 1350, 1350, 46135, 6228240.5, -1},
		{"sz.184720", 1000, 1000, 5, 599, 500},
		{"sz.184720", 1000, 1000, 5, 600, -1},
		{"sz.184720", 1000, 1000, 0, 0, 0},
		{"sz.184720", 1000, 1000, 0, 50, -1},
		{"sz.188700", 1010, 1010, 18460400, 18645092, -1},
		{"sz.184720", 10, 1200, 1000, 1100, -1},
		{"sz.184720", 1000, 1000, 1000, 1500, -1},
		{"sz.184720", 1000, 1000, math.MaxUint32, float32(uint64(math.MaxUint32) * 100), int64(math.MaxUint32) * 100},
		{"sz.184720", math.MaxUint32, math.MaxUint32, math.MaxUint32, float32(math.MaxUint32 * math.MaxUint32 / 10.0), int64(math.MaxUint32) * 100},
		{"sh.000001", 100, 100, math.MaxUint32, 1, int64(math.MaxUint32) * 100},
		{"sh.113001", 10000, 10000, math.MaxUint32, 1, int64(math.MaxUint32) * 10},
	} {
		r := DayRecord{Date: 20240229, Open: tc.low, High: tc.high, Low: tc.low, Close: tc.high, Amount: tc.amount, Volume: tc.volume, Reserved: 69}
		checkVolume(t, tc.code, r, tc.want)
	}
}

func checkVolume(t *testing.T, code string, r DayRecord, want int64) {
	t.Helper()
	b, err := binary.Append(nil, binary.LittleEndian, r)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := DecodeDay(code, b)
	if err != nil || len(rows) != 1 {
		t.Fatal(code, err)
	}
	d := rows[0]
	if want < 0 {
		if d.Kline != nil || d.Raw == nil || *d.Raw != r {
			t.Fatalf("%s 原始记录 %+v, 得到 %+v", code, r, d)
		}
		return
	}
	if d.Raw != nil || !d.Kline.HasPrice() || d.Kline.Volume != want || d.Kline.Amount != float64(r.Amount) {
		t.Fatalf("%s %+v 应返回 %d, 得到 %+v", code, r, want, d)
	}
}
