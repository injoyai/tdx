package protocol

import (
	"encoding/hex"
	"math"
	"strings"
	"testing"
	"time"
)

func TestKlineRiseWithoutPrice(t *testing.T) {
	empty := Trades(nil).Kline(time.Time{}, 0)
	empty.Last = 9
	if rate, ok := empty.RiseRate(); ok || rate != 0 || empty.RisePrice() != 0 {
		t.Fatalf("无价竞价涨跌 %g, %v, %g", rate, ok, empty.RisePrice())
	}
	zero := &Kline{Last: 9}
	if rate, ok := zero.RiseRate(); !ok || rate != -1 || zero.RisePrice() != -9 {
		t.Fatalf("原生零价涨跌 %g, %v, %g", rate, ok, zero.RisePrice())
	}
}

func TestKlineStringTime(t *testing.T) {
	k := &Kline{Last: 10}
	without := k.String()
	if !strings.HasPrefix(without, "昨收盘：10.000") {
		t.Errorf("missing time should be omitted: %s", without)
	}
	k.Time = time.Date(2026, 10, 9, 9, 31, 0, 0, Location())
	if got := k.String(); got != "2026-10-09 09:31:00 "+without {
		t.Errorf("dated K-line: %s", got)
	}
}

func TestStockKlineFrame(t *testing.T) {
	//预期0c02000000001c001c002d050000303030303031 0900 0100 0000 0a00 00000000000000000000
	//   0c00000000011c001c002d050000313030303030 0900 0000 0000 0a00 00000000000000000000
	f, _ := MKline.Frame(TypeKlineDay, "sz.000001", 0, 10)
	t.Log(f.Bytes().HEX())
}

func TestStockKlineDecode(t *testing.T) {
	s := "0a0078da340198b8018404bc055ee8b3e949ad2b094f79da34010af801a002cc0260dec949859ded4e7ada34016882028e04e603b8f91e4a111f394f7dda3401e401c20200f604f84d2b4ad4d0444f7eda3401721eaa0268d87bc549ee80e34e7fda34011e288601c601d08db849230ed54e80da3401727c32da013023584999a0784e81da3401147c0ad001d0fa86498d989a4e84da34015e6800d60278c28e491ca6a14e85da340154d001b801da01403e924989d6a54e"
	bs, err := hex.DecodeString(s)
	if err != nil {
		t.Error(err)
		return
	}
	resp, err := MKline.Decode(bs, KlineCache{
		Type: 9,
		Kind: "",
	})
	if err != nil {
		t.Error(err)
		return
	}
	t.Log(len(resp.List))
	for _, v := range resp.List {
		t.Log(v)
	}
}

func TestNormalizeKlineVolume(t *testing.T) {
	tests := []struct {
		name   string
		volume int64
		cache  KlineCache
		want   int64
	}{
		{name: "stock minute", volume: 43600, cache: KlineCache{Type: TypeKlineMinute, Code: "sh.600000"}, want: 43600},
		{name: "sh convertible bond minute", volume: 436, cache: KlineCache{Type: TypeKlineMinute, Code: "sh.110075"}, want: 4360},
		{name: "sz convertible bond minute", volume: 534, cache: KlineCache{Type: TypeKlineMinute, Code: "sz.123064"}, want: 5340},
		{name: "stock day", volume: 43600, cache: KlineCache{Type: TypeKlineDay, Code: "sh.600000"}, want: 4360000},
		{name: "block day shares", volume: 3_234_047, cache: KlineCache{Type: TypeKlineDay2, Kind: KindIndex, Code: "sh.880741"}, want: 323_404_700},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			info := standardMarketInfo(test.cache.Code)
			if got := info.StandardKlineVolume(test.volume, test.cache.Type, test.cache.Kind); got != test.want {
				t.Fatalf("standardKlineVolume() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestFiveMinuteWithoutDayRules(t *testing.T) {
	rules := IndexRules()
	rules.Day = KlineInfo{}
	rules.KlinePeriods = 1 << TypeKline5Minute
	if r := rules.Kline(TypeKline5Minute, KlinePage); !r.Supported || r.Fields != rules.IntradayFields {
		t.Errorf("5-minute rule without a daily category: %+v", r)
	}
	if got := rules.StandardKlineVolume(150, TypeKline5Minute, rules.Kind); got != 0 {
		t.Errorf("5-minute index volume = %d, want 0", got)
	}
}

func TestStandardKlineBusinessVolume(t *testing.T) {
	tests := []struct {
		name     string
		volume   int64
		code     string
		category uint8
		want     int64
	}{
		{name: "stock minute keeps remainder", volume: 150, code: "sh.600000", category: TypeKlineMinute, want: 150},
		{name: "stock day", volume: 150, code: "sh.600000", category: TypeKlineDay, want: 15000},
		{name: "convertible bond minute", volume: 150, code: "sh.110075", category: TypeKlineMinute, want: 1500},
		{name: "convertible bond day wire 4", volume: 151, code: "sz.127045", category: TypeKlineDay2, want: 1510},
		{name: "convertible bond day wire 9", volume: 151, code: "sz.127045", category: TypeKlineDay, want: 151000},
		{name: "index intraday volume unavailable", volume: 150, code: "sh.000001", category: TypeKlineMinute, want: 0},
		{name: "block day wire 4", volume: 3_234_047, code: "sh.880741", category: TypeKlineDay2, want: 323_404_700},
		{name: "block day wire 9", volume: 32_340, code: "sh.880741", category: TypeKlineDay, want: 323_400_000},
		{name: "block intraday volume unavailable", volume: 150, code: "sh.880001", category: TypeKlineMinute, want: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			info := standardMarketInfo(test.code)
			got, err := info.StandardKlineBusinessVolume(test.volume, test.category, info.Kind)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("StandardKlineBusinessVolume() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestKlineWireVolumePreserved(t *testing.T) {
	b := Bytes(uint16(1))
	b = append(b, Bytes(uint16((2026-2004)*2048+10*100+9))...)
	b = append(b, Bytes(uint16(572))...) // 09:32
	b = append(b, 0x90, 0x9c, 1)
	b = append(b, 0, 0, 0)
	b = append(b, Bytes(math.Float32bits(150))...)
	b = append(b, Bytes(math.Float32bits(1500))...)
	resp, err := MKline.Decode(b, KlineCache{Type: TypeKlineMinute, Kind: KindStock, Code: "sh.600000"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.List) != 1 {
		t.Fatalf("got %d records", len(resp.List))
	}
	k := resp.List[0]
	if k.Volume != 150 || k.WireVolume() != 150 || k.Amount != 1500 {
		t.Fatalf("Volume=%d WireVolume=%d Amount=%v", k.Volume, k.WireVolume(), k.Amount)
	}
	if k.Time.Format(time.TimeOnly) != "09:32:00" {
		t.Fatalf("unexpected time %s", k.Time)
	}
}

func TestKlineDecodeVolumeAndAmountBounds(t *testing.T) {
	// 首根为合法零量零额，第二根异常时不能返回部分结果。
	decode := func(kind string, volume, amount float32) (*KlineResp, error) {
		b := Bytes(uint16(2))
		add := func(date uint32, vol, amt float32) {
			b = append(b, Bytes(date)...)
			b = append(b, 0, 0, 0, 0)
			b = append(b, Bytes(math.Float32bits(vol))...)
			b = append(b, Bytes(math.Float32bits(amt))...)
			if kind == KindIndex {
				b = append(b, 0, 0, 0, 0)
			}
		}
		add(20250102, 0, 0)
		add(20250103, volume, amount)
		return MKline.Decode(b, KlineCache{Type: TypeKlineDay, Kind: kind})
	}
	reject := func(kind string, volume, amount float32, field string) {
		t.Helper()
		got, err := decode(kind, volume, amount)
		if err == nil || got != nil || !strings.Contains(err.Error(), "K线记录 1: "+field) {
			t.Errorf("%s volume=%v amount=%v: got %v, %v", kind, volume, amount, got, err)
		}
	}
	for _, bad := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)), -0.5} {
		reject(KindStock, 1, bad, "成交额")
		reject(KindStock, bad, 1, "成交量")
	}
	for _, bad := range []float32{1.5, 1 << 63, math.MaxFloat32} {
		reject(KindStock, bad, 1, "成交量")
	}
	// 2^62 可以转成 int64，但指数乘以 100 会回绕成零。
	reject(KindIndex, 1<<62, 1, "成交量")
	reject(KindStock, 1<<62, 1, "成交量")
	max := math.Nextafter32(float32(math.MaxInt64/SharesPerLot), 0)
	got, err := decode(KindStock, max, 12.5)
	if err != nil || got == nil || len(got.List) != 2 || got.List[1].WireVolume() != int64(max) || got.List[1].Amount != 12.5 {
		t.Fatalf("valid boundary: got %v, %v", got, err)
	}
	limit := math.Nextafter32(float32(math.MaxInt64/(SharesPerLot*SharesPerLot)), 0)
	got, err = decode(KindIndex, limit, math.MaxFloat32)
	if err != nil || got == nil || len(got.List) != 2 || got.List[1].Volume != int64(limit)*SharesPerLot*SharesPerLot || got.List[1].Amount != math.MaxFloat32 {
		t.Fatalf("valid index boundary: got %v, %v", got, err)
	}
}

func TestKlineDecodePreservesLunchTime(t *testing.T) {
	now := time.Now().In(Location())
	ymd := uint16((now.Year()-2004)*2048 + int(now.Month())*100 + now.Day())
	b := Bytes(uint16(1))
	b = append(b, Bytes(ymd)...)
	b = append(b, Bytes(uint16(13*60))...) // 13:00
	b = append(b, 0x90, 0x9c, 1)
	b = append(b, 0, 0, 0)
	b = append(b, Bytes(math.Float32bits(150))...)
	b = append(b, Bytes(math.Float32bits(1500))...)
	for _, c := range []KlineCache{
		{Type: TypeKlineMinute},
		{Type: TypeKlineMinute, Kind: KindStock, Code: "sh.600000"},
	} {
		resp, err := MKline.Decode(b, c)
		if err != nil {
			t.Fatal(err)
		}
		if got := resp.List[0].Time.Format(time.TimeOnly); got != "13:00:00" {
			t.Fatalf("code=%q 解码时间 %s, want 13:00:00", c.Code, got)
		}
	}
}

// TestKlineDecodeUsesProvidedRules 固定已解析的品种规则优先于按代码重新解析。
func TestKlineDecodeUsesProvidedRules(t *testing.T) {
	now := time.Now().In(Location())
	ymd := uint16((now.Year()-2004)*2048 + int(now.Month())*100 + now.Day())
	b := Bytes(uint16(1))
	b = append(b, Bytes(ymd)...)
	b = append(b, Bytes(uint16(571))...)
	b = append(b, 0x90, 0x9c, 1)
	b = append(b, 0, 0, 0)
	b = append(b, Bytes(math.Float32bits(150))...)
	b = append(b, Bytes(math.Float32bits(1500))...)
	i, err := ParseInstrument("sh.110000") // 可转债的分钟量除数为 1
	if err != nil {
		t.Fatal(err)
	}
	rules, ok := i.Rules()
	if !ok {
		t.Fatal("可转债规则缺失")
	}
	resp, err := MKline.Decode(b, KlineCache{Type: TypeKlineMinute, Code: "sh.600000", Rules: &rules})
	if err != nil {
		t.Fatal(err)
	}
	// 按股票规则为 150 股，显式转债规则为 1500 张。
	if got := resp.List[0].Volume; got != 1500 {
		t.Fatalf("成交量 %d, want 1500", got)
	}
}

// TestKlineFrameCodeMatchesFrame 固定复用已解析交易所和代码主体时帧内容不变。
func TestKlineFrameCodeMatchesFrame(t *testing.T) {
	f, err := MKline.Frame(TypeKlineMinute, "sh.600000", 3, 10)
	if err != nil {
		t.Fatal(err)
	}
	got, err := MKline.FrameCode(TypeKlineMinute, ExchangeSH, "600000", 3, 10)
	if err != nil {
		t.Fatal(err)
	}
	if f.Type != got.Type || f.Control != got.Control || string(f.Data) != string(got.Data) {
		t.Fatalf("帧不一致: %+v, %+v", f, got)
	}
	if _, err := MKline.FrameCode(TypeKlineMinute, ExchangeSH, "600000", 0, 801); err == nil {
		t.Fatal("超过单次数量上限时应报错")
	}
}

func TestMerge241Periods(t *testing.T) {
	day := time.Date(2026, 1, 5, 9, 30, 0, 0, time.Local)
	ks := Klines{{Time: day, Open: 1, High: 1, Low: 1, Close: 1, Volume: 10}}
	for i := 1; i <= 5; i++ {
		ks = append(ks, &Kline{Time: day.Add(time.Duration(i) * time.Minute), Open: 1, High: 1.1, Low: 0.9, Close: 1.05, Volume: 1})
	}
	for _, n := range []int{-1, 0} {
		if got, err := ks.Merge241(n); err != nil || len(got) != len(ks) || got[0] != ks[0] {
			t.Fatal("invalid period changed input", n, err)
		}
	}
	got, err := ks.Merge241(5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 49 || got[0].Volume != 10 || got[1].Volume != 5 || got[1].Time != day.Add(5*time.Minute) || got[1].High != 1.1 || got[1].Low != 0.9 {
		t.Fatal("normal aggregation changed", got)
	}
	if len(ks) != 6 || ks[1].Volume != 1 {
		t.Fatal("mutated input")
	}
}

func TestMerge241DistinguishesMissingAndZeroPrice(t *testing.T) {
	at := time.Date(2026, 1, 5, 9, 31, 0, 0, Location())
	ks := Klines{
		{Time: at}, // 原始零价，不能用后一根的开盘价覆盖。
		{Time: at.Add(time.Minute), Open: -3, High: -1, Low: -5, Close: -2, wireVolume: 7},
	}
	got, err := ks[1:].Merge241(5)
	if err != nil || len(got) != 49 {
		t.Fatalf("Merge241 got %d bars, %v", len(got), err)
	}
	if k := got[1]; k.Open != -3 || k.High != -1 || k.Low != -5 || k.Close != -2 {
		t.Fatalf("补齐的空分钟影响价格: %+v", k)
	}
	if k := ks.Merge(2)[0]; k.Open != 0 || k.High != 0 || k.Low != -5 || k.Close != -2 {
		t.Fatalf("原始零价被忽略: %+v", k)
	}
	one, err := ks.Merge241(1)
	if err != nil || len(one) != 241 || one[2] == ks[1] || one[2].WireVolume() != 0 || ks[1].WireVolume() != 7 {
		t.Fatalf("合并结果复用了原始记录或数量槽位: %v", err)
	}
}

func TestMerge241RejectsUnrepresentableMinutes(t *testing.T) {
	day := time.Date(2026, 12, 14, 0, 0, 0, 0, Location())
	bar := func(hour, minute int) *Kline {
		return &Kline{Time: day.Add(time.Duration(hour*60+minute) * time.Minute), Volume: 1, Amount: 1000}
	}
	for _, tc := range []struct {
		rows Klines
		want string
	}{
		{Klines{bar(11, 29), bar(13, 0), bar(13, 1)}, "2026-12-14 13:00"},
		{Klines{bar(11, 30), bar(13, 0), bar(13, 1)}, "2026-12-14 13:00"},
		{Klines{bar(11, 30), bar(13, 1), bar(11, 30)}, "2026-12-14 11:30"},
		{Klines{bar(15, 0), bar(15, 1)}, "2026-12-14 15:01"},
		{Klines{bar(9, 30), nil}, "第 2 根"},
	} {
		got, err := tc.rows.Merge241(5)
		if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("want error at %s, got %d bars, %v", tc.want, len(got), err)
		}
	}
}

func TestMerge241LunchTotals(t *testing.T) {
	var rows Klines
	for _, day := range []int{14, 15} {
		for i, m := range []int{570, 690, 781, 900} {
			at := time.Date(2026, 12, day, m/60, m%60, 0, 0, Location())
			rows = append(rows, &Kline{Time: at, Volume: int64(i + 1), Amount: float64(i+1) * 1000})
		}
	}
	for _, n := range []int{1, 5, 15, 30, 60} {
		got, err := rows.Merge241(n)
		perDay := 1 + 240/n
		if err != nil || len(got) != 2*perDay {
			t.Fatalf("Merge241(%d): count=%d err=%v", n, len(got), err)
		}
		for _, start := range []int{0, perDay} {
			var volume int64
			var amount float64
			for _, k := range got[start : start+perDay] {
				volume += k.Volume
				amount += k.Amount
			}
			noon := start + 120/n
			if volume != 10 || amount != 10000 || got[noon].Volume != 2 || got[noon+1].Volume != 3 {
				t.Fatalf("Merge241(%d): volume=%d amount=%v lunch=%d/%d", n, volume, amount, got[noon].Volume, got[noon+1].Volume)
			}
		}
	}
}
