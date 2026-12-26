package history

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"testing"
)

func ExampleDecodeDay() {
	// 用一条记录模拟解压后的 .day 文件。
	data, err := binary.Append(nil, binary.LittleEndian, DayRecord{
		Date: 20240229, Open: 1200, High: 1250, Low: 1200, Close: 1234, Volume: 100, Amount: 1234,
	})
	if err != nil {
		panic(err)
	}
	for _, code := range []string{"sh.600000", "sh.887001"} {
		rows, err := DecodeDay(code, data)
		if err != nil {
			panic(err)
		}
		for _, d := range rows {
			if k := d.Kline; k != nil {
				fmt.Println(d.Code, k.Time.Format("20060102"), k.Close, k.Volume, k.Amount)
			} else {
				fmt.Println(d.Code, d.Raw.Date, "原始记录", d.Raw.Close, d.Raw.Volume, d.Raw.Amount)
			}
		}
	}
	// Output:
	// sh.600000 20240229 12.34 100 1234
	// sh.887001 20240229 原始记录 1234 100 1234
}

func TestInvalidDay(t *testing.T) {
	bad := record(20240229)
	binary.LittleEndian.PutUint32(bad[20:], math.Float32bits(float32(math.NaN())))
	for _, b := range [][]byte{record(20230229), bad, {1}} {
		if rows, err := DecodeDay("sh600000", append(record(20240101), b...)); err == nil || rows != nil {
			t.Fatal(rows, err)
		}
	}
	if _, err := DecodeDay("hk.00700", nil); err == nil {
		t.Fatal("不支持港股")
	}
}

func TestDayRaw(t *testing.T) {
	data := record(19941013)
	a := localArchive(t, pack(t,
		entry{"sh/lday/sh887001.day", data},
		entry{"sz/lday/sz131233.day", append(record(19941012), data...)},
		entry{"sz/lday/sz131333.day", data},
		entry{"sz/lday/sz131423.day", data},
		entry{"bj/lday/bj000001.day", data},
		entry{"sh/lday/sh600000.day", data},
	))
	q := Query{From: "1994-10-13", To: "1994-10-13"}
	rows, err := a.GetDays(q)
	if err != nil || len(rows) != 6 || rows[5].Raw != nil || rows[5].Kline == nil || rows[5].Kline.Close != 121 {
		t.Fatal(rows, err)
	}
	for _, d := range rows[:5] {
		if d.Raw == nil || d.Raw.Date != 19941013 || d.Kline != nil || d.Kline.HasPrice() {
			t.Fatal(d)
		}
		b, err := binary.Append(nil, binary.LittleEndian, d.Raw)
		if err != nil || !bytes.Equal(b, data) {
			t.Fatal(d.Code, d.Raw, err)
		}
		q.Code = d.Code
		single, err := a.GetDays(q)
		if err != nil || len(single) != 1 || single[0].Kline != nil || single[0].Raw == nil || *single[0].Raw != *d.Raw {
			t.Fatal(d.Code, single, err)
		}
	}
}

func TestDaySources(t *testing.T) {
	// 同一文件中有原始记录和标准行情，查询区间不能影响单位判断。
	b := record(20240102)
	for j, v := range []uint32{1000, 1000, 1000, 1000, math.Float32bits(10000), 100} {
		binary.LittleEndian.PutUint32(b[4+j*4:], v)
	}
	data := append(record(20240101), b...)
	// 第三天的成交额落在相邻两个整数成交量之间。
	gap := DayRecord{Date: 20240103, Open: 1000, High: 1000, Low: 1000, Close: 1000, Volume: 5, Amount: 550.5, Reserved: 17}
	data, err := binary.Append(data, binary.LittleEndian, gap)
	if err != nil {
		t.Fatal(err)
	}
	want, err := DecodeDay("sz184720", data)
	if err != nil || len(want) != 3 || want[0].Raw == nil || want[1].Kline == nil || want[1].Kline.Volume != 10000 ||
		want[2].Kline != nil || want[2].Raw == nil || *want[2].Raw != gap {
		t.Fatal(want, err)
	}
	z := pack(t, entry{"sz/lday/sz184720.day", data})
	serve(t, Days, z, nil)
	remote, err := Open(t.Context(), Days)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	for _, a := range []*Archive{remote, localArchive(t, z)} {
		rows, err := a.GetDays(Query{})
		if err != nil || !reflect.DeepEqual(rows, want) {
			t.Fatal(rows, err)
		}
		for n, date := range []string{"2024-01-01", "2024-01-02", "2024-01-03"} {
			rows, err = a.GetDays(Query{Code: "sz.184720", From: date, To: date})
			if err != nil || !reflect.DeepEqual(rows, want[n:n+1]) {
				t.Fatal(rows, err)
			}
		}
	}
}
