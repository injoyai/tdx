package protocol

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

func TestTradeDecodeBounds(t *testing.T) {
	cache := TradeCache{Code: "sz.000001"}
	for _, historical := range []bool{false, true} {
		name := "current"
		if historical {
			name = "historical"
		}
		t.Run(name, func(t *testing.T) {
			decode := MTrade.Decode
			header := []byte{1, 0}
			// 09:30、价格差 1000 分、1 手；实时数据另有单数。
			record := []byte{0x3a, 2, 0xa8, 0x0f, 1, 3, 1, 0}
			if historical {
				decode = MHistoryTrade.Decode
				header = append(header, 0, 0, 0, 0)
				record = []byte{0x3a, 2, 0xa8, 0x0f, 1, 1, 0}
			}
			valid := append(append([]byte(nil), header...), record...)
			r, err := decode(valid, cache)
			if err != nil || len(r.List) != 1 || r.List[0].Price != 10 ||
				r.List[0].Volume != 100 || r.List[0].Amount != 1000 || r.List[0].Status != 1 {
				t.Fatal("valid record changed", r, err)
			}
			if r.List[0].Time != "09:30" {
				t.Fatal("wrong trade time", r.List[0])
			}
			if !historical && r.List[0].Number != 3 {
				t.Fatal("real-time order count lost", r.List[0].Number)
			}
			if historical && (r.List[0].AvgVolume() != 0 || r.List[0].AvgAmount() != 0) {
				t.Fatal("historical trade has no order count", r.List[0])
			}
			for n := 0; n < len(valid); n++ {
				if _, err := decode(valid[:n], cache); err == nil {
					t.Fatalf("accepted truncated record of length %d", n)
				}
			}
			extraRecord := append([]byte(nil), valid...)
			binary.LittleEndian.PutUint16(extraRecord, 2)
			if _, err := decode(extraRecord, cache); err == nil {
				t.Fatal("accepted missing second record")
			}
			for _, price := range [][]byte{{0x80}, {0x80, 0x80, 0x80, 0x80, 0x10}, {0x80, 0x80, 0x80, 0x80, 0x80, 0}} {
				bad := append(append([]byte(nil), header...), 0x3a, 2)
				bad = append(bad, price...)
				if _, err := decode(bad, cache); err == nil {
					t.Fatal("accepted invalid variable-length integer", price)
				}
			}
		})
	}
}

func TestTradeAverages(t *testing.T) {
	valid := Trade{Price: 2, Volume: 300, Amount: 600, Number: 2}
	if strings.Contains(valid.String(), "手") {
		t.Fatal("分笔已换算为最小单位", valid)
	}
	if valid.AvgVolume() != 150 || valid.AvgAmount() != 300 {
		t.Fatal(valid.AvgVolume(), valid.AvgAmount())
	}
	for _, trade := range []Trade{{Price: 2, Volume: 3, Number: -1}, {Price: math.NaN(), Volume: 3}} {
		if trade.AvgVolume() != 0 || trade.AvgAmount() != 0 {
			t.Fatal(trade.Number, trade.AvgVolume(), trade.AvgAmount())
		}
	}
}

func TestTradeIntegerLimits(t *testing.T) {
	for _, tc := range []struct {
		bs   []byte
		want int
	}{
		{[]byte{0}, 0},
		{[]byte{0x41}, -1},
		{[]byte{0xbf, 0xff, 0xff, 0xff, 0x0f}, 2147483647},
		{[]byte{0xff, 0xff, 0xff, 0xff, 0x0f}, -2147483647},
	} {
		rest, got, err := cutIntChecked(tc.bs)
		if err != nil || got != tc.want || len(rest) != 0 {
			t.Fatal(tc.bs, got, err)
		}
	}
}

func TestTradeDecodedUnits(t *testing.T) {
	// 价格整数 200，买 3、卖 1、中性 4，首笔由两单组成。
	data := []byte{3, 0, 0x3a, 2, 0x88, 3, 3, 2, 0, 0, 0x3a, 2, 0, 1, 1, 1, 0, 0x3a, 2, 0, 4, 1, 2, 0}
	for _, tc := range []struct {
		code   string
		volume int64
		amount float64
	}{
		{"sh.600000", 300, 600},
		{"sh.510300", 300, 60},
		{"sh.113052", 30, 6},
		{"sh.000001", 0, 300},
	} {
		t.Run(tc.code, func(t *testing.T) {
			r, err := MTrade.Decode(data, TradeCache{Code: tc.code})
			if err != nil {
				t.Fatal(err)
			}
			v := r.List[0]
			if v.Volume != tc.volume || v.Amount != tc.amount || v.AvgVolume() != float64(tc.volume)/2 || v.AvgAmount() != tc.amount/2 {
				t.Fatal(v)
			}
			if sell, buy := r.List.SideVolumes(); sell != tc.volume/3 || buy != tc.volume {
				t.Fatal(sell, buy)
			}
		})
	}
	if _, err := MTrade.Decode(data, TradeCache{}); err == nil {
		t.Fatal("缺少分笔代码时无法判断数量单位")
	}
}
