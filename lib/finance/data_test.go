package finance

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func reportData(period uint32, cols int, codes ...string) []byte {
	width := cols * 4
	start := 20 + 11*len(codes)
	b := make([]byte, start+len(codes)*width)
	le := binary.LittleEndian
	le.PutUint32(b[2:], period)
	le.PutUint16(b[6:], uint16(len(codes)))
	le.PutUint32(b[12:], uint32(width))
	for j, code := range codes {
		copy(b[20+j*11:], code)
		le.PutUint32(b[27+j*11:], uint32(start+j*width))
	}
	return b
}

func setFN(b []byte, j, n int, v float32) {
	le := binary.LittleEndian
	pos := int(le.Uint32(b[27+j*11:]))
	le.PutUint32(b[pos+(n-1)*4:], math.Float32bits(v))
}

func TestDecodeReports(t *testing.T) {
	b := reportData(19981231, 658, "600188", "600188", "000001", "920001")
	for j, v := range []float32{13.8, 29.56} {
		setFN(b, j, 337, v)
		setFN(b, j, 314, 990331)
	}
	setFN(b, 2, 314, 331)
	setFN(b, 0, 183, 1.82)
	setFN(b, 0, 184, -0.25)
	for n, v := range map[int]float32{1: 1.93, 40: 1000, 63: 500, 74: 75, 95: 11, 96: 9, 107: -5, 238: 100, 242: 20, 281: 1.2, 308: -2.25, 658: 42} {
		setFN(b, 0, n, v)
	}
	rs, err := DecodeReports(b)
	if err != nil || len(rs) != 4 {
		t.Fatalf("len %d err %v", len(rs), err)
	}
	r := rs[0]
	if r.Period != "1998-12-31" || r.Code != "sh.600188" || r.Announce != "1999-03-31" || rs[1].Code != r.Code ||
		rs[2].Code != "sz.000001" || rs[2].Announce != "2000-03-31" || rs[3].Code != "bj.920001" || rs[3].Announce != "" {
		t.Fatal("错误的报告身份或日期")
	}
	if r.EPS != float64(float32(1.93)) || r.TotalAssets != 1000 || r.TotalLiabilities != 500 || r.Revenue != 75 ||
		r.NetProfit != 11 || r.ParentNetProfit != 9 || r.OperatingCashFlow != -5 || r.TotalShares != 100 || r.Shareholders != 20 ||
		r.TotalRevenueGrowth != float64(float32(1.82)) || r.ParentNetProfitGrowth != -0.25 ||
		r.WeightedROE != float64(float32(1.2)) || r.ParentProfitTTM != -22500 {
		t.Fatal(r.Financials)
	}
	for n, want := range map[int]float64{2: 0, 308: -22500, 337: float64(float32(13.8)), 658: 42} {
		if v, ok := r.FN(n); !ok || v != want {
			t.Fatalf("FN%d = %v,%v", n, v, ok)
		}
	}
	if v, _ := rs[1].FN(337); v != float64(float32(29.56)) {
		t.Fatal("重复行被覆盖")
	}
	for _, n := range []int{-1, 0, 659} {
		if _, ok := r.FN(n); ok {
			t.Fatalf("unexpected FN%d", n)
		}
	}
}

func TestReportUnits(t *testing.T) {
	b := reportData(20231231, 658, "600519")
	for n := 1; n <= 658; n++ {
		if n != 314 {
			setFN(b, 0, n, 1.125)
		}
	}
	rows, err := DecodeReports(b)
	if err != nil || len(rows) != 1 {
		t.Fatal(err)
	}
	r := rows[0]
	for _, n := range []int{283, 284, 308, 310, 312, 316, 319, 323, 324, 328, 338, 341, 352, 353, 356, 359,
		401, 458, 502, 526, 561, 584} {
		if got, ok := r.FN(n); !ok || got != 11250 || r.Values[n-1] != got {
			t.Errorf("FN%d = %v, %v", n, got, ok)
		}
	}
	for _, n := range []int{1, 74, 238, 282, 285, 307, 311, 313, 320, 325, 329, 337, 342, 351, 354, 355, 360,
		400, 459, 501, 527, 560, 585, 658} {
		if got, ok := r.FN(n); !ok || got != 1.125 {
			t.Errorf("FN%d = %v, %v", n, got, ok)
		}
	}
	if r.ParentProfitTTM != r.Values[307] || r.Revenue != r.Values[73] || r.TotalShares != r.Values[237] {
		t.Fatal("具名字段与编号单位不同")
	}
}

func TestReportShareCount(t *testing.T) {
	b := reportData(20231231, 284, "600519")
	setFN(b, 0, 283, 1.01)
	setFN(b, 0, 284, 1.01)
	rows, err := DecodeReports(b)
	if err != nil || len(rows) != 1 {
		t.Fatal(err)
	}
	amount, _ := rows[0].FN(283)
	shares, _ := rows[0].FN(284)
	if amount != float64(float32(1.01))*1e4 || shares != 10100 {
		t.Fatalf("FN283 = %v 元，FN284 = %v 股", amount, shares)
	}
}

func TestReportPreservesAnnouncementDate(t *testing.T) {
	b := reportData(20231231, 314, "600519", "000001", "600016")
	setFN(b, 0, 314, 230101)
	setFN(b, 1, 314, 240331)
	setFN(b, 2, 314, 1214)
	rows, err := DecodeReports(b)
	if err != nil || len(rows) != 3 || rows[0].Announce != "2023-01-01" ||
		rows[1].Announce != "2024-03-31" || rows[2].Announce != "2000-12-14" {
		t.Fatalf("公告日期应按来源保留，行数 %d，错误 %v", len(rows), err)
	}
}

func TestReportLayout(t *testing.T) {
	b := reportData(20261231, 0)
	binary.LittleEndian.PutUint32(b[12:], 0xfffffffc)
	if rows, err := DecodeReports(b); err != nil || len(rows) != 0 {
		t.Fatalf("empty: %d %v", len(rows), err)
	}
	short := reportData(20231231, 1, "600519")
	setFN(short, 0, 1, 2)
	rows, err := DecodeReports(short)
	if err != nil || len(rows) != 1 || rows[0].EPS != 2 {
		t.Fatal(err)
	}
	if _, ok := rows[0].FN(2); ok {
		t.Fatal("短表补出了不存在的列")
	}
	b = reportData(20231231, 314, "600519")
	for name, edit := range map[string]func([]byte) []byte{
		"header":    func(b []byte) []byte { return b[:19] },
		"truncated": func(b []byte) []byte { return b[:len(b)-1] },
		"extra":     func(b []byte) []byte { return append(b, 0) },
		"offset":    func(b []byte) []byte { b[27]++; return b },
		"code":      func(b []byte) []byte { b[21] = 'X'; return b },
		"date":      func(b []byte) []byte { binary.LittleEndian.PutUint32(b[2:], 20230229); return b },
		"month":     func(b []byte) []byte { binary.LittleEndian.PutUint32(b[2:], 202312); return b },
		"width":     func(b []byte) []byte { binary.LittleEndian.PutUint32(b[12:], ^uint32(0)); return b },
		"nan":       func(b []byte) []byte { setFN(b, 0, 234, float32(math.NaN())); return b },
		"day":       func(b []byte) []byte { setFN(b, 0, 314, 240230); return b },
		"fraction":  func(b []byte) []byte { setFN(b, 0, 314, 240101.5); return b },
	} {
		if _, err := DecodeReports(edit(bytes.Clone(b))); err == nil {
			t.Errorf("%s: 应拒绝无效财报", name)
		}
	}
}

func record(typ byte, date uint32, v1, v2 float32) []byte {
	b := make([]byte, 13)
	b[0] = typ
	binary.LittleEndian.PutUint32(b[1:], date)
	binary.LittleEndian.PutUint32(b[5:], math.Float32bits(v1))
	binary.LittleEndian.PutUint32(b[9:], math.Float32bits(v2))
	return b
}

func TestDecodeStock(t *testing.T) {
	b := bytes.Join([][]byte{
		record(30, 20060519, 0, 47190), record(30, 20060519, 14157, 0),
		record(49, 0, 19910430, 19910502), record(255, 20240229, -1, 2),
		record(16, 20240229, 123.125, 0), record(21, 20240229, 0, 0), record(1, 20240229, 123, 0),
		record(3, 20240229, 1.5, 75), record(11, 20240229, 1.5, 2.25),
		record(12, 20240229, 100, 200), record(13, 20240229, -1.25, -200),
	}, nil)
	rows, err := DecodeStock(b)
	if err != nil || len(rows) != 11 {
		t.Fatal(len(rows), err)
	}
	if rows[0].Date != "2006-05-19" || rows[0].Value2 != 471900000 || rows[1].Date != rows[0].Date || rows[1].Value1 != 141570000 ||
		rows[2].Date != "" || rows[2].Value1 != 19910430 || rows[3].Value1 != -1 || rows[3].GPName() != "" {
		t.Fatal(rows)
	}
	if n, ok := rows[4].MarketCap(); !ok || n != 1231250 || rows[4].GPName() != "总市值" {
		t.Fatal(rows[4])
	}
	if n, ok := rows[5].DividendYield(); !ok || n != 0 {
		t.Fatal(rows[5])
	}
	if n, ok := rows[6].Shareholders(); !ok || n != 123 {
		t.Fatal(rows[6])
	}
	if a, b, ok := rows[7].MarginBalance(); !ok || a != 15000 || b != 75 {
		t.Fatal(rows[7])
	}
	if a, b, ok := rows[8].MarginTrading(); !ok || a != 15000 || b != 22500 {
		t.Fatal(rows[8])
	}
	if a, b, ok := rows[9].ShortSelling(); !ok || a != 100 || b != 200 {
		t.Fatal(rows[9])
	}
	if a, b, ok := rows[10].MarginNet(); !ok || a != -12500 || b != -200 {
		t.Fatal(rows[10])
	}
	if _, ok := rows[6].DividendYield(); ok {
		t.Fatal("把缺少的股息率当成了零")
	}
	if rows, err := DecodeStock(nil); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	for _, bad := range [][]byte{b[:12], record(3, 20230229, 0, 0), record(11, 20240102, 1, float32(math.Inf(1)))} {
		if _, err := DecodeStock(bad); err == nil {
			t.Fatal("无效记录被接受")
		}
	}
}

func TestStockMonthRecords(t *testing.T) {
	data := bytes.Join([][]byte{
		record(5, 20150918, 1, 2),
		record(5, 201510, 3, 4),
		record(35, 201510, 5, 6),
		record(35, 20151012, 7, 8),
	}, nil)
	rows, err := DecodeStock(data)
	if err != nil || len(rows) != 4 ||
		rows[0].Type != 5 || rows[0].Date != "2015-09-18" || rows[0].Value1 != 1 ||
		rows[1].Type != 5 || rows[1].Date != "2015-10" || rows[1].Value1 != 3 ||
		rows[2].Type != 35 || rows[2].Date != "2015-10" || rows[2].Value2 != 6 ||
		rows[3].Type != 35 || rows[3].Date != "2015-10-12" || rows[3].Value2 != 8 {
		t.Fatal(rows, err)
	}
}

func TestStockDateAcrossSeries(t *testing.T) {
	for _, series := range []Series{GP, BK, SC} {
		rows, err := decodeStock(record(16, 201510, 1, 2), "", series, Query{})
		if err != nil || len(rows) != 1 || rows[0].Date != "2015-10" {
			t.Errorf("%s 解析年月失败: %v %v", series, rows, err)
		}
	}
}

func TestInvalidStockDates(t *testing.T) {
	for _, date := range []uint32{2015, 201500, 201513, 20150229} {
		if _, err := DecodeStock(record(5, date, 1, 2)); err == nil {
			t.Errorf("接受了无效日期 %d", date)
		}
	}
}

func TestDividendAndBuybackShares(t *testing.T) {
	data := bytes.Join([][]byte{
		record(30, 20020725, 15000, 2500),
		record(28, 20230531, 6.85, 1.01),
	}, nil)
	rows, err := DecodeStock(data)
	if err != nil || len(rows) != 2 {
		t.Fatal(err)
	}
	if rows[0].Value1 != 150000000 || rows[0].Value2 != 25000000 {
		t.Errorf("GP30 派息金额和送转股数 %+v", rows[0])
	}
	if rows[1].Value1 != float64(float32(6.85)) || rows[1].Value2 != 10100 {
		t.Errorf("GP28 回购价格和股数 %+v", rows[1])
	}
}

func TestScaledCounts(t *testing.T) {
	// 0.01 无法由 float32 精确表示。只有数量取整，金额、单价和比例保留精度。
	const raw float32 = 0.01
	const value = float64(raw)
	for _, tc := range []struct {
		series        Series
		typ           uint8
		first, second float64
	}{
		{GP, 19, 100, 100}, {GP, 23, 100, 100}, {GP, 25, 1, 1},
		{GP, 28, value, 100}, {GP, 30, value * 1e4, 100}, {GP, 43, value, 100},
		{GP, 46, 100, value}, {GP, 50, value * 1e4, value * 1e4}, {GP, 52, 100, value * 1e4},
		{BK, 17, value * 1e4, 100},
		{SC, 8, 1000000, 1000000}, {SC, 9, 100, value}, {SC, 25, value * 1e4, 100},
		{SC, 34, 10000, 10000}, {SC, 40, value * 1e8, 100},
	} {
		rows, err := decodeStock(record(tc.typ, 20250102, raw, raw), "", tc.series, Query{})
		if err != nil || len(rows) != 1 || rows[0].Value1 != tc.first || rows[0].Value2 != tc.second {
			t.Errorf("%s%02d = %+v, %v", tc.series, tc.typ, rows, err)
		}
	}
}

func TestStockUnits(t *testing.T) {
	for _, tc := range []struct {
		series        Series
		typ           uint8
		first, second float64
	}{
		{GP, 3, 12500, -2}, {GP, 4, 1.25, -20000}, {GP, 11, 12500, -20000},
		{GP, 12, 1.25, -2}, {GP, 13, 12500, -2}, {GP, 16, 12500, -2},
		{GP, 23, 12500, -20000}, {GP, 24, 1.25, -20000}, {GP, 25, 125, -200},
		{GP, 28, 1.25, -20000}, {GP, 32, 1.25, -2}, {GP, 46, 12500, -2},
		{GP, 50, 12500, -20000}, {GP, 51, 1.25, -2}, {GP, 52, 12500, -20000},
		{BK, 10, 125000000, -200000000}, {BK, 15, 12500, -20000},
		{BK, 17, 12500, -20000}, {BK, 18, 1.25, -2},
		{SC, 5, 1.25, -2}, {SC, 8, 125000000, -200000000}, {SC, 9, 12500, -2},
		{SC, 13, 125000000, -2}, {SC, 25, 12500, -20000}, {SC, 34, 1250000, -2000000},
		{SC, 40, 125000000, -20000}, {SC, 42, 1.25, -2},
	} {
		rows, err := decodeStock(record(tc.typ, 20250102, 1.25, -2), "", tc.series, Query{})
		if err != nil || len(rows) != 1 || rows[0].Value1 != tc.first || rows[0].Value2 != tc.second {
			t.Errorf("%s%02d = %+v, %v", tc.series, tc.typ, rows, err)
		}
	}
}
