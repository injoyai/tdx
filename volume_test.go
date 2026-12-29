package tdx

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/injoyai/tdx/v2/protocol"
)

func TestUnifiedVolumeJSON(t *testing.T) {
	for _, value := range []any{Quote{}, KlineResp{}, MinuteResp{}, TradeResp{}} {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		if _, ok := fields["VolumeUnit"]; ok {
			t.Fatalf("%T still exports VolumeUnit", value)
		}
	}
}

func TestUnifiedQuoteVolume(t *testing.T) {
	c := marketTestClient(t, func(_, b []byte) []byte {
		data := testQuoteResponse(b)
		data[21] = 2
		for j := 0; j < 5; j++ {
			data[33+4*j], data[34+4*j] = 3, 4
		}
		return data
	}, func(_ []byte, b []byte) []byte {
		data := make([]byte, 150)
		copy(data, b)
		binary.LittleEndian.PutUint32(data[42:], 2)
		binary.LittleEndian.PutUint32(data[122:], math.Float32bits(148480992))
		for j := 0; j < 5; j++ {
			binary.LittleEndian.PutUint32(data[90+4*j:], 3)
			binary.LittleEndian.PutUint32(data[130+4*j:], 4)
		}
		return data
	})
	for _, code := range []string{"sz.000001", "sh.000001", "hk/stock.00700", "us.AAPL", "cff.IF2609"} {
		quotes, err := c.GetQuote(code)
		if err != nil {
			t.Fatal(code, err)
		}
		q := quotes[0]
		scale := int64(1)
		if code == "sz.000001" || code == "sh.000001" {
			scale = 100
		}
		if q.Volume != 2*scale {
			t.Fatal(code, q)
		}
		if code == "sh.000001" || code == "us.AAPL" {
			if q.Bid != ([5]float64{}) || q.Ask != ([5]float64{}) ||
				q.BidVolume != ([5]int64{}) || q.AskVolume != ([5]int64{}) {
				t.Fatal("无五档品种返回了盘口", code, q)
			}
		} else {
			for j := 0; j < 5; j++ {
				if q.BidVolume[j] != 3*scale || q.AskVolume[j] != 4*scale {
					t.Fatal(code, q)
				}
			}
		}
		if q.Standard != nil && (q.Standard.Kline.Volume != q.Volume || q.Standard.BuyLevel[0].Number != q.BidVolume[0]) {
			t.Fatal("standard quote units differ", q.Standard)
		}
		if q.Extended != nil && (q.Extended.ZongLiang != q.Volume || q.Extended.BidVol[0] != q.BidVolume[0]) {
			t.Fatal("extended quote units differ", q.Extended)
		}
		if code == "us.AAPL" && q.Extended.Ask[3] != 148480992 {
			t.Fatal("原始可疑字段应保留", q.Extended)
		}
	}
}

func TestForexQuotePrices(t *testing.T) {
	c := marketTestClient(t, nil, func(_, b []byte) []byte {
		data := make([]byte, 150)
		copy(data, b)
		binary.LittleEndian.PutUint32(data[30:], math.Float32bits(1.125))
		binary.LittleEndian.PutUint32(data[70:], math.Float32bits(1.124))
		binary.LittleEndian.PutUint32(data[110:], math.Float32bits(1.126))
		// 数量字段即使非零，也不能据此推断外汇成交量和挂单量。
		for _, offset := range []int{42, 90, 130} {
			binary.LittleEndian.PutUint32(data[offset:], 1)
		}
		return data
	})
	quotes, err := c.GetQuote("FE.eurusd", "fx.EURCHF")
	if err != nil || len(quotes) != 2 {
		t.Fatal(quotes, err)
	}
	for j, code := range []string{"fe.EURUSD", "fx.EURCHF"} {
		q := quotes[j]
		if q.Instrument.QueryCode() != code || q.Price != 1.125 || q.Bid[0] != float64(float32(1.124)) ||
			q.Ask[0] != float64(float32(1.126)) || q.Volume != 0 || q.BidVolume != [5]int64{} || q.AskVolume != [5]int64{} {
			t.Fatal(code, q)
		}
	}
}

func TestScaleVolumeBounds(t *testing.T) {
	for _, tc := range []struct {
		volume, scale, want int64
		valid               bool
	}{
		{0, 100, 0, true}, {123, 100, 12300, true},
		{math.MaxInt64, 1, math.MaxInt64, true},
		{math.MaxInt64 / 100, 100, math.MaxInt64 / 100 * 100, true},
		{math.MaxInt64/100 + 1, 100, 0, false}, {-1, 100, 0, false}, {1, 0, 0, false},
	} {
		got, err := (protocol.KlineInfo{VolumeScale: tc.scale}).ToStorageVolume(tc.volume)
		if (err == nil) != tc.valid || got != tc.want {
			t.Fatal(tc, got, err)
		}
	}
}

func TestForeignIndexTickVolumeRejected(t *testing.T) {
	for _, code := range []string{"hk.HSI", "hk.CES120"} {
		i, info, err := instrumentInfo(code)
		if err != nil {
			t.Fatal(err)
		}
		if err := checkQuoteRule(i, info.Quote); err == nil {
			t.Fatal("unconfirmed tick unit accepted", code)
		}
	}
}

func TestExtendedStockKlineUnits(t *testing.T) {
	// 2026-12-28 为周一，样本的周线与日线覆盖相同交易，数量单位不同。
	for _, tc := range []struct {
		exchange     protocol.Exchange
		symbol       string
		period, wire uint8
		raw          uint32
		shares       int64
		amount       float32
	}{
		{44, "830899", protocol.TypeKlineDay, 4, 2_995_400, 2_995_400, 2_268_760.5},
		{44, "830899", protocol.TypeKlineWeek, 5, 29_954, 2_995_400, 2_268_760.5},
		{44, "420008", protocol.TypeKlineMinute, 8, 31_200, 31_200, 530.4},
		{44, "420008", protocol.TypeKlineDay, 4, 31_200, 31_200, 530.4},
		{44, "420008", protocol.TypeKlineWeek, 5, 312, 31_200, 530.4},
		{44, "420008", protocol.TypeKlineMonth, 6, 1_341, 134_100, 2_436.3},
		{44, "420008", protocol.TypeKlineQuarter, 10, 7_072, 707_200, 12_843},
		{44, "420008", protocol.TypeKlineYear, 11, 34_683, 3_468_300, 81_706.9453125},
		{48, "08017", protocol.TypeKlineMinute, 8, 20_000, 20_000, 20_740},
		{48, "08017", protocol.TypeKlineDay, 4, 1_196_000, 1_196_000, 1_287_940},
		{48, "08017", protocol.TypeKlineWeek, 5, 11_960, 1_196_000, 1_287_940},
		{48, "08017", protocol.TypeKlineMonth, 6, 119_497, 11_949_700, 11_527_416},
		{48, "08017", protocol.TypeKlineQuarter, 10, 313_058, 31_305_800, 29_643_806},
		{48, "08017", protocol.TypeKlineYear, 11, 3_318_140, 331_814_000, 419_282_304},
		{78, "D05", protocol.TypeKlineDay, 4, 2_167_440, 2_167_440, 132_743_488},
		{78, "D05", protocol.TypeKlineWeek, 5, 21_674, 2_167_400, 132_743_488},
		{78, "D05", protocol.TypeKlineMonth, 6, 1_127_604, 112_760_400, 7_086_964_736},
		{78, "D05", protocol.TypeKlineQuarter, 10, 3_638_446, 363_844_600, 24_994_619_392},
		{78, "D05", protocol.TypeKlineYear, 11, 12_793_920, 1_279_392_000, 83_209_658_368},
		{43, "299883", protocol.TypeKlineMinute, 8, 212_700, 212_700, 546_104},
		{43, "299883", protocol.TypeKlineDay, 4, 30_685_100, 30_685_100, 84_201_824},
		{43, "299883", protocol.TypeKlineWeek, 5, 306_851, 30_685_100, 84_201_824},
		{98, "03917F", protocol.TypeKlineDay, 4, 2_261_500, 2_261_500, 21_447_148},
		{98, "03917F", protocol.TypeKlineWeek, 5, 22_615, 2_261_500, 21_447_148},
		{98, "03917H", protocol.TypeKlineDay, 4, 2_453_500, 2_453_500, 22_600_000},
		{98, "03917H", protocol.TypeKlineWeek, 5, 24_535, 2_453_500, 22_600_000},
	} {
		code := tc.exchange.String() + "." + tc.symbol
		c := marketTestClient(t, nil, func(h, b []byte) []byte {
			window := binary.LittleEndian.Uint16(h[10:]) == protocol.TypeExBarsRange
			var symbol [9]byte
			copy(symbol[:], tc.symbol)
			if b[0] != tc.exchange.Uint8() || [9]byte(b[1:10]) != symbol || (!window && b[10] != tc.wire) || (window && b[10] != 7) {
				t.Errorf("unexpected request for %s: %x %x", code, h, b)
			}
			bar := testExtendedBar(20261228)
			if protocol.IsIntraday(b[10]) {
				binary.LittleEndian.PutUint16(bar[20:], (2026-2004)*2048+1228)
				binary.LittleEndian.PutUint16(bar[22:], 16*60)
			}
			binary.LittleEndian.PutUint32(bar[40:], math.Float32bits(tc.amount))
			binary.LittleEndian.PutUint32(bar[44:], tc.raw)
			if window {
				return bar[6:]
			}
			return bar
		})
		check := func(r *KlineResp, err error) {
			t.Helper()
			if err != nil || r.Count != 1 || r.Instrument.Exchange != tc.exchange || r.Instrument.Code != tc.symbol {
				t.Fatal(tc.period, r, err)
			}
			bar := r.List[0]
			if bar.Volume != tc.shares || bar.Amount == nil || *bar.Amount != float64(tc.amount) ||
				bar.Extended == nil || bar.Extended.Trade != tc.shares || bar.Extended.Amount != *bar.Amount {
				t.Errorf("%s period %d: unexpected values %+v", code, tc.period, bar)
			}
		}
		check(c.GetKline(tc.period, code, 0, 1))
		if tc.period == protocol.TypeKlineMinute {
			check(c.GetKlineRange(code, "20261228", "20261228"))
		}
	}
}

func TestHKIndexKlineWithoutVolume(t *testing.T) {
	const rawAmount float32 = 198051.5625 // 恒指 2026-11-17 日线的报文金额，单位百万港元。
	c := marketTestClient(t, nil, func(h, b []byte) []byte {
		if b[0] != byte(protocol.ExchangeHI) {
			t.Errorf("request routed to wrong market: %d", b[0])
		}
		bar := testExtendedBar(20261117)
		binary.LittleEndian.PutUint32(bar[40:44], math.Float32bits(rawAmount))
		binary.LittleEndian.PutUint32(bar[44:48], 19805)
		if protocol.IsIntraday(b[10]) {
			binary.LittleEndian.PutUint16(bar[20:22], (2026-2004)*2048+1117)
			binary.LittleEndian.PutUint16(bar[22:24], 16*60)
		}
		if binary.LittleEndian.Uint16(h[10:12]) == protocol.TypeExBarsRange {
			return bar[6:]
		}
		return bar
	})
	for _, code := range []string{"hk.HSI", "hk.CES120", "hk.CES100"} {
		check := func(r *KlineResp, err error) {
			t.Helper()
			if err != nil || r.Count != 1 {
				t.Fatal(code, r, err)
			}
			row := r.List[0]
			if row.Open != 10.25 || row.Close != 10.5 || row.Volume != 0 {
				t.Fatal(code, row)
			}
			if row.Amount == nil || *row.Amount != 198051562500 {
				t.Fatalf("%s amount = %v, want %d", code, row.Amount, int64(198051562500))
			}
			if row.Extended == nil || row.Extended.Trade != 0 || row.Extended.Position != math.Float32bits(rawAmount) || row.Extended.Amount != *row.Amount {
				t.Fatal(row.Extended)
			}
		}
		check(c.GetKlineDay(code, 0, 1))
		check(c.GetKlineMinute(code, 0, 1))
		check(c.GetKlineWeek(code, 0, 1))
		check(c.GetKlineRange(code, "20261117", "20261117"))
	}
}

func TestOpenFundNetValue(t *testing.T) {
	const code = "of.000001"
	i, err := protocol.ParseInstrument(code)
	if err != nil || i.Exchange != protocol.ExchangeOF || i.CodeKey() != "of/fund.000001" {
		t.Fatal(i, err)
	}
	for _, input := range []string{"of.12345", "of.12345A", "of/stock.000001"} {
		if _, _, err := protocol.DecodeCode(input); err == nil {
			t.Errorf("accepted invalid fund code %q", input)
		}
	}
	const nav = float32(0.9620)
	c := marketTestClient(t, nil, func(h, b []byte) []byte {
		if binary.LittleEndian.Uint16(h[10:]) != protocol.TypeExBars || b[0] != 33 || string(b[1:7]) != "000001" {
			t.Errorf("unexpected fund request: %x %x", h, b)
		}
		reply := testExtendedBar(20261225)
		for offset := 24; offset < 40; offset += 4 {
			binary.LittleEndian.PutUint32(reply[offset:], math.Float32bits(nav))
		}
		return reply
	})
	for _, period := range []uint8{protocol.TypeKlineDay, protocol.TypeKlineWeek, protocol.TypeKlineMonth, protocol.TypeKlineQuarter, protocol.TypeKlineYear} {
		r, err := c.GetKline(period, i.CodeKey(), 0, 1)
		if err != nil || r.Count != 1 {
			t.Fatal(period, r, err)
		}
		bar := r.List[0]
		if bar.Close != float64(nav) || bar.Volume != 0 || bar.Amount != nil {
			t.Errorf("period %d: unexpected fund values %+v", period, bar)
		}
	}
	if _, err := c.GetKlineMinute(code, 0, 1); err == nil {
		t.Error("accepted intraday fund net values")
	}
}

func TestMoneyFundYield(t *testing.T) {
	const code = "fb.005097"
	i, err := protocol.ParseInstrument("FB/Fund.005097")
	if err != nil || i.Exchange != protocol.ExchangeFB || i.QueryCode() != code || i.CodeKey() != "fb/fund.005097" {
		t.Fatal(i, err)
	}
	for _, input := range []string{"fb.05097", "fb.0050970", "fb.00509A", "fb/stock.005097", "fb005097"} {
		if _, _, err := protocol.DecodeCode(input); err == nil {
			t.Errorf("accepted invalid money fund code %q", input)
		}
	}
	// 005097 截至 2026-12-27（周日）的七日年化收益率，单位为 %。
	for _, tc := range []struct {
		period, wire uint8
		ohlc         [4]float32
	}{
		{protocol.TypeKlineDay, 4, [4]float32{1.275, 1.275, 1.275, 1.275}},
		{protocol.TypeKlineWeek, 5, [4]float32{1.223, 1.280, 1.223, 1.275}},
		{protocol.TypeKlineMonth, 6, [4]float32{1.235, 1.280, 1.202, 1.275}},
		{protocol.TypeKlineQuarter, 10, [4]float32{1.277, 1.280, 1.202, 1.275}},
		{protocol.TypeKlineYear, 11, [4]float32{1.464, 1.581, 1.202, 1.275}},
	} {
		c := marketTestClient(t, nil, func(h, b []byte) []byte {
			if binary.LittleEndian.Uint16(h[10:]) != protocol.TypeExBars || b[0] != 34 || string(b[1:7]) != "005097" || b[10] != tc.wire {
				t.Errorf("unexpected money fund request: %x %x", h, b)
			}
			reply := testExtendedBar(20261227)
			for j, value := range tc.ohlc {
				binary.LittleEndian.PutUint32(reply[24+4*j:], math.Float32bits(value))
			}
			return reply
		})
		r, err := c.GetKline(tc.period, code, 0, 1)
		if err != nil || r.Count != 1 {
			t.Fatal(tc.period, r, err)
		}
		bar := r.List[0]
		if bar.Time != "2026-12-27" || bar.Volume != 0 || bar.Amount != nil ||
			bar.Open != float64(tc.ohlc[0]) || bar.High != float64(tc.ohlc[1]) ||
			bar.Low != float64(tc.ohlc[2]) || bar.Close != float64(tc.ohlc[3]) {
			t.Errorf("period %d: unexpected money fund yield %+v", tc.period, bar)
		}
	}
	c := marketTestClient(t, nil, func(h, b []byte) []byte {
		t.Errorf("unexpected intraday money fund request: %x %x", h, b)
		return nil
	})
	if _, err := c.GetKlineMinute(code, 0, 1); err == nil {
		t.Error("accepted intraday money fund yield")
	}
	if _, err := c.GetKlineRange(code, "20261225", "20261225"); err == nil {
		t.Error("accepted minute range for money fund")
	}
}

func TestDateOnlyKlines(t *testing.T) {
	for _, tc := range []struct {
		ex     protocol.Exchange
		symbol string
		day    uint32
		date   string
		ohlc   [4]float32
	}{
		// 全国 CPI 以上年同月为 100。
		{protocol.ExchangeHG, "2_CPI", 20261130, "2026-11-30", [4]float32{100.6, 100.6, 100.6, 100.6}},
		// 券商集合理财的单位净值，当日累计净值为 1.6725。
		{protocol.ExchangeTB, "880007", 20261228, "2026-12-28", [4]float32{0.4334, 0.4334, 0.4334, 0.4334}},
		// 券商货币理财的七日年化收益率为 0.705%，同日每万份收益为 0.15 元。
		{protocol.ExchangeTC, "940018", 20261228, "2026-12-28", [4]float32{0.705, 0.705, 0.705, 0.705}},
		// 中证商品价格指数取收盘值，当日结算值为 1430.69。
		{protocol.ExchangeMZ, "000001", 20261225, "2026-12-25", [4]float32{1433.18, 1434.83, 1425.38, 1428.49}},
	} {
		code := tc.ex.String() + "." + tc.symbol
		c := marketTestClient(t, nil, func(h, b []byte) []byte {
			if binary.LittleEndian.Uint16(h[10:]) != protocol.TypeExBars || b[0] != tc.ex.Uint8() ||
				strings.TrimRight(string(b[1:10]), "\x00") != tc.symbol || b[10] != protocol.TypeKlineDay2 {
				t.Errorf("%s: unexpected request %x %x", code, h, b)
			}
			reply := testExtendedBar(tc.day)
			for j, value := range tc.ohlc {
				binary.LittleEndian.PutUint32(reply[24+4*j:], math.Float32bits(value))
			}
			clear(reply[40:])
			return reply
		})
		r, err := c.GetKlineDay(code, 0, 1)
		if err != nil || r.Count != 1 || r.Instrument.Exchange != tc.ex || r.Instrument.Code != tc.symbol {
			t.Fatal(code, r, err)
		}
		bar := r.List[0]
		if bar.Time != tc.date || bar.Volume != 0 || bar.Amount != nil ||
			bar.Open != float64(tc.ohlc[0]) || bar.High != float64(tc.ohlc[1]) ||
			bar.Low != float64(tc.ohlc[2]) || bar.Close != float64(tc.ohlc[3]) {
			t.Fatal(code, bar)
		}
		if _, err := c.GetKlineMinute(code, 0, 1); err == nil {
			t.Errorf("%s: accepted minute bars", code)
		}
		date := strings.ReplaceAll(tc.date, "-", "")
		if _, err := c.GetKlineRange(code, date, date); err == nil {
			t.Errorf("%s: accepted minute range", code)
		}
	}
}

func TestSHOContract(t *testing.T) {
	i, err := protocol.ParseInstrument("SHO.10013027")
	if err != nil || i.Exchange != protocol.ExchangeSHO || i.QueryCode() != "sho.10013027" || i.StorageCode() != "10013027" {
		t.Fatal(i, err)
	}
	rules, ok := i.Rules()
	if !ok || rules.Trade.Nature != protocol.TradeFutures || rules.Trade.Supported || rules.Quote.Supported || rules.TimeShare.Supported {
		t.Fatal(rules, ok)
	}
	for _, code := range []string{"10013027", "sho.510050", "sho.510050C3M02800", "sho.90007897", "sho.1001302A"} {
		if _, _, err := protocol.DecodeCode(code); err == nil {
			t.Errorf("accepted invalid SHO code %q", code)
		}
	}
}

func TestSZOContract(t *testing.T) {
	i, err := protocol.ParseInstrument("SZO.90008243")
	if err != nil || i.Exchange != protocol.ExchangeSZO || i.QueryCode() != "szo.90008243" || i.StorageCode() != "90008243" {
		t.Fatal(i, err)
	}
	rules, ok := i.Rules()
	if !ok || rules.Trade.Nature != protocol.TradeFutures || rules.Trade.Supported || rules.Quote.Supported || rules.TimeShare.Supported {
		t.Fatal(rules, ok)
	}
	for _, symbol := range []string{"90000001", "91999999", "92000001", "99999999"} {
		if ex, got, err := protocol.DecodeCode("szo." + symbol); err != nil || ex != protocol.ExchangeSZO || got != symbol {
			t.Errorf("SZO %s: %v, %q, %v", symbol, ex, got, err)
		}
	}
	for _, code := range []string{"90008243", "szo.159915", "szo.159915C3M002600", "szo.10013027", "szo.9000824A", "szo.90000000", "szo.92000000"} {
		if _, _, err := protocol.DecodeCode(code); err == nil {
			t.Errorf("accepted invalid SZO code %q", code)
		}
	}
}

func TestSHORawQuantities(t *testing.T) {
	checkExtendedRawQuantities(t, protocol.ExchangeSHO, "10013027")
}

func TestSZORawQuantities(t *testing.T) {
	checkExtendedRawQuantities(t, protocol.ExchangeSZO, "90008243")
}

func TestCFFORawQuantities(t *testing.T) {
	checkExtendedRawQuantities(t, protocol.ExchangeCFFO, "IO910669")
}

func TestSHFORawQuantities(t *testing.T) {
	checkExtendedRawQuantities(t, protocol.ExchangeSHFO, "BR920TBL")
}

func TestGFEORawQuantities(t *testing.T) {
	checkExtendedRawQuantities(t, protocol.ExchangeGFEO, "LC924ABL")
}

func TestTZRawQuantities(t *testing.T) {
	checkExtendedRawQuantities(t, protocol.ExchangeTZ, "UV050")
}

func TestBZRawQuantities(t *testing.T) {
	checkExtendedRawQuantities(t, protocol.ExchangeBZ, "999001")
}

func checkExtendedRawQuantities(t *testing.T, ex protocol.Exchange, code string) {
	t.Helper()
	// 各市场用同一组构造数量，检查注册后原始解码仍保留数量槽。
	frame := func(size int) []byte {
		b := make([]byte, size)
		b[0] = ex.Uint8()
		copy(b[1:], code)
		return b
	}
	quote := frame(150)
	binary.LittleEndian.PutUint32(quote[42:], 2306)
	quote[90], quote[130] = 5, 10
	if q, err := protocol.MEx.DecodeQuote(quote); err != nil || q.ZongLiang != 2306 || q.BidVol[0] != 5 || q.AskVol[0] != 10 {
		t.Error(q, err)
	}
	minute := frame(12 + 18)
	minute[10], minute[22] = 1, 56
	if rows, err := protocol.MEx.DecodeMinute(minute); err != nil || len(rows) != 1 || rows[0].Volume != 56 {
		t.Error(rows, err)
	}
	trade := frame(16 + 16)
	trade[14], trade[22] = 1, 10
	if rows, err := protocol.MEx.DecodeTrade(trade, protocol.ExTradeCache{}); err != nil || len(rows) != 1 || rows[0].Volume != 10 {
		t.Error(rows, err)
	}
}

func TestCFFOContract(t *testing.T) {
	for _, symbol := range []string{"IO910669", "HO9104BK", "MO9109KH", "IO9C06BT"} {
		i, err := protocol.ParseInstrument("CFFO." + symbol)
		if err != nil || i.Exchange != protocol.ExchangeCFFO || i.QueryCode() != "cffo."+symbol || i.StorageCode() != symbol {
			t.Fatal(i, err)
		}
		r, ok := i.Rules()
		if !ok || r.Trade.Nature != protocol.TradeFutures || r.Quote.Supported || r.TimeShare.Supported || r.Trade.Supported {
			t.Fatal(r, ok)
		}
	}
	for _, code := range []string{"IO910669", "cffo.IO2701-C-4000", "cffo.IF2701", "cffo.90008243", "cffo.IO91066", "cffo.IO91066!", "cffo.IO9106690", "cffo.io910669"} {
		if _, _, err := protocol.DecodeCode(code); err == nil {
			t.Errorf("accepted invalid CFFO code %q", code)
		}
	}
}

func TestSHFOContract(t *testing.T) {
	for _, symbol := range []string{"BR920TBL", "AL920RS0", "SC9200XD", "SN92C03K"} {
		i, err := protocol.ParseInstrument("ShFo." + symbol)
		if err != nil || i.Exchange != protocol.ExchangeSHFO || i.QueryCode() != "shfo."+symbol || i.StorageCode() != symbol {
			t.Fatal(i, err)
		}
		r, ok := i.Rules()
		if !ok || !r.MinuteClockWraps() || r.Trade.Nature != protocol.TradeFutures || r.Quote.Supported || r.TimeShare.Supported || r.Trade.Supported {
			t.Fatal(r, ok)
		}
	}
	for _, code := range []string{"BR920TBL", "shfo.BR2702-C-19000", "shfo.BR2702", "shfo.123456", "shfo.90008243", "shfo.BR920TB", "shfo.BR920TB!", "shfo.BR920TBL0", "shfo.br920tbl"} {
		if _, _, err := protocol.DecodeCode(code); err == nil {
			t.Errorf("accepted invalid SHFO code %q", code)
		}
	}
}

func TestGFEOContract(t *testing.T) {
	for _, symbol := range []string{"LC924ABL", "SI920D48", "PS921I0G", "PD9200AK", "PT9200SX", "LI96300X"} {
		i, err := protocol.ParseInstrument("GfEo." + symbol)
		if err != nil || i.Exchange != protocol.ExchangeGFEO || i.QueryCode() != "gfeo."+symbol || i.StorageCode() != symbol {
			t.Fatal(i, err)
		}
		r, ok := i.Rules()
		if !ok || r.MinuteClockWraps() || r.Trade.Nature != protocol.TradeFutures || r.Quote.Supported || r.TimeShare.Supported || r.Trade.Supported {
			t.Fatal(r, ok)
		}
	}
	for _, code := range []string{"LC924ABL", "gfeo.LC2702-C-100000", "gfeo.LC2702", "gfeo.90008243", "gfeo.LC924AB", "gfeo.LC924AB!", "gfeo.LC924ABL0", "gfeo.lc924abl"} {
		if _, _, err := protocol.DecodeCode(code); err == nil {
			t.Errorf("accepted invalid GFEO code %q", code)
		}
	}
}

func TestExtendedKlineUnitsWithoutAmount(t *testing.T) {
	for _, tc := range []struct {
		exchange      protocol.Exchange
		symbol        string
		period, wire  uint8
		position, raw uint32
		volume        int64
	}{
		{6, "BR920TBL", protocol.TypeKlineMinute, protocol.TypeKlineMinute2, 4090, 79, 79},
		{6, "BR920TBL", protocol.TypeKlineDay, protocol.TypeKlineDay2, 4090, 31597, 31597},
		{6, "BR920TBL", protocol.TypeKlineWeek, protocol.TypeKlineWeek, 4090, 315, 31500},
		{6, "BR920TBL", protocol.TypeKlineMonth, protocol.TypeKlineMonth, 4090, 400, 40000},
		{6, "BR920TBL", protocol.TypeKlineQuarter, protocol.TypeKlineQuarter, 4090, 402, 40200},
		{6, "BR920TBL", protocol.TypeKlineYear, protocol.TypeKlineYear, 4090, 402, 40200},
		{7, "IO910669", protocol.TypeKlineMinute, protocol.TypeKlineMinute2, 13191, 80, 80},
		{7, "IO910669", protocol.TypeKlineDay, protocol.TypeKlineDay2, 13135, 6917, 6917},
		{7, "IO910669", protocol.TypeKlineWeek, protocol.TypeKlineWeek, 13135, 69, 6900},
		{7, "IO910669", protocol.TypeKlineMonth, protocol.TypeKlineMonth, 13135, 851, 85100},
		{7, "IO910669", protocol.TypeKlineQuarter, protocol.TypeKlineQuarter, 13135, 933, 93300},
		{7, "IO910669", protocol.TypeKlineYear, protocol.TypeKlineYear, 13135, 933, 93300},
		{8, "10013027", protocol.TypeKlineMinute, protocol.TypeKlineMinute2, 5158, 2, 2},
		{8, "10013027", protocol.TypeKlineDay, protocol.TypeKlineDay2, 4841, 1111, 1111},
		{8, "10013027", protocol.TypeKlineWeek, protocol.TypeKlineWeek, 4841, 11, 1100},
		{8, "10013027", protocol.TypeKlineMonth, protocol.TypeKlineMonth, 4841, 163, 16300},
		{8, "10013027", protocol.TypeKlineQuarter, protocol.TypeKlineQuarter, 4841, 163, 16300},
		{8, "10013027", protocol.TypeKlineYear, protocol.TypeKlineYear, 4841, 163, 16300},
		{9, "90008848", protocol.TypeKlineMinute, protocol.TypeKlineMinute2, 2014, 1, 1},
		{9, "90008243", protocol.TypeKlineDay, protocol.TypeKlineDay2, 11542, 2306, 2306},
		{9, "90008243", protocol.TypeKlineWeek, protocol.TypeKlineWeek, 11542, 23, 2300},
		{9, "90008243", protocol.TypeKlineMonth, protocol.TypeKlineMonth, 11542, 379, 37900},
		{9, "90008243", protocol.TypeKlineQuarter, protocol.TypeKlineQuarter, 11542, 836, 83600},
		{9, "90008243", protocol.TypeKlineYear, protocol.TypeKlineYear, 11542, 836, 83600},
		{16, "GC27G", protocol.TypeKlineMinute, protocol.TypeKlineMinute2, 264745, 44, 44},
		{16, "GC27G", protocol.TypeKlineDay, protocol.TypeKlineDay2, 264789, 86982, 86982},
		{16, "GC27G", protocol.TypeKlineWeek, protocol.TypeKlineWeek, 264209, 500, 50000},
		{16, "GC27G", protocol.TypeKlineMonth, protocol.TypeKlineMonth, 264209, 22899, 2289900},
		{16, "GC27G", protocol.TypeKlineQuarter, protocol.TypeKlineQuarter, 264209, 39269, 3926900},
		{16, "GC27G", protocol.TypeKlineYear, protocol.TypeKlineYear, 264209, 41880, 4188000},
		{17, "CL27G", protocol.TypeKlineMinute, protocol.TypeKlineMinute2, 243264, 632, 632},
		{17, "CL27G", protocol.TypeKlineDay, protocol.TypeKlineDay2, 243264, 169829, 169829},
		{17, "CL27G", protocol.TypeKlineWeek, protocol.TypeKlineWeek, 235282, 545, 54500},
		{17, "CL27G", protocol.TypeKlineMonth, protocol.TypeKlineMonth, 235282, 24324, 2432400},
		{17, "CL27G", protocol.TypeKlineQuarter, protocol.TypeKlineQuarter, 235282, 55744, 5574400},
		{17, "CL27G", protocol.TypeKlineYear, protocol.TypeKlineYear, 235282, 71085, 7108500},
		{18, "ZS27H", protocol.TypeKlineMinute, protocol.TypeKlineMinute2, 364129, 8, 8},
		{18, "ZS27H", protocol.TypeKlineDay, protocol.TypeKlineDay2, 364129, 108706, 108706},
		{18, "ZS27H", protocol.TypeKlineWeek, protocol.TypeKlineWeek, 373611, 540, 54000},
		{18, "ZS27H", protocol.TypeKlineMonth, protocol.TypeKlineMonth, 373611, 18517, 1851700},
		{18, "ZS27H", protocol.TypeKlineQuarter, protocol.TypeKlineQuarter, 373611, 41000, 4100000},
		{18, "ZS27H", protocol.TypeKlineYear, protocol.TypeKlineYear, 373611, 62070, 6207000},
		{23, "HSI2612", protocol.TypeKlineMinute, protocol.TypeKlineMinute2, 79174, 19172, 19172},
		{23, "HSI2612", protocol.TypeKlineDay, protocol.TypeKlineDay2, 79174, 109883, 109883},
		{23, "HSI2612", protocol.TypeKlineWeek, protocol.TypeKlineWeek, 109533, 3744, 374400},
		{23, "HSI2612", protocol.TypeKlineMonth, protocol.TypeKlineMonth, 142576, 5008, 500800},
		{23, "HSI2612", protocol.TypeKlineQuarter, protocol.TypeKlineQuarter, 10057, 163, 16300},
		{23, "HSI2612", protocol.TypeKlineYear, protocol.TypeKlineYear, 764, 5, 500},
		{25, "TCH2612", protocol.TypeKlineMinute, protocol.TypeKlineMinute2, 799, 11, 11},
		{25, "TCH2612", protocol.TypeKlineDay, protocol.TypeKlineDay2, 799, 333, 333},
		{25, "TCH2612", protocol.TypeKlineWeek, protocol.TypeKlineWeek, 799, 3, 300},
		{25, "TCH2612", protocol.TypeKlineMonth, protocol.TypeKlineMonth, 799, 47, 4700},
		{25, "TCH2612", protocol.TypeKlineQuarter, protocol.TypeKlineQuarter, 799, 114, 11400},
		{25, "TCH2612", protocol.TypeKlineYear, protocol.TypeKlineYear, 799, 115, 11500},
		{67, "LC924ABL", protocol.TypeKlineMinute, protocol.TypeKlineMinute2, 27650, 490, 490},
		{67, "LC924ABL", protocol.TypeKlineDay, protocol.TypeKlineDay2, 27650, 21171, 21171},
		{67, "LC924ABL", protocol.TypeKlineWeek, protocol.TypeKlineWeek, 27650, 211, 21100},
		{67, "LC924ABL", protocol.TypeKlineMonth, protocol.TypeKlineMonth, 27650, 5299, 529900},
		{67, "LC924ABL", protocol.TypeKlineQuarter, protocol.TypeKlineQuarter, 27650, 5313, 531300},
		{67, "LC924ABL", protocol.TypeKlineYear, protocol.TypeKlineYear, 27650, 5313, 531300},
		{73, "ADS", protocol.TypeKlineMinute, protocol.TypeKlineMinute2, 1269223902, 132518, 132518},
		{73, "ADS", protocol.TypeKlineDay, protocol.TypeKlineDay2, 1276650749, 242137, 242137},
		{73, "ADS", protocol.TypeKlineWeek, protocol.TypeKlineWeek, 1276650749, 2421, 242100},
		{73, "ADS", protocol.TypeKlineMonth, protocol.TypeKlineMonth, 1320645693, 93452, 9345200},
		{73, "ADS", protocol.TypeKlineQuarter, protocol.TypeKlineQuarter, 1336211004, 336304, 33630400},
		{73, "ADS", protocol.TypeKlineYear, protocol.TypeKlineYear, 1355124125, 1693402, 169340200},
		{78, "D05", protocol.TypeKlineMinute, protocol.TypeKlineMinute2, 1268072824, 319090, 319090},
	} {
		code := tc.exchange.String() + "." + tc.symbol
		c := marketTestClient(t, nil, func(h, b []byte) []byte {
			var symbol [9]byte
			copy(symbol[:], tc.symbol)
			if b[0] != tc.exchange.Uint8() || [9]byte(b[1:10]) != symbol {
				t.Errorf("unexpected instrument for %s: %x", code, b)
			}
			bar := testExtendedBar(20261228)
			binary.LittleEndian.PutUint32(bar[40:], tc.position)
			binary.LittleEndian.PutUint32(bar[44:], tc.raw)
			if tc.period == protocol.TypeKlineMinute {
				binary.LittleEndian.PutUint16(bar[20:], (2026-2004)*2048+1228)
				binary.LittleEndian.PutUint16(bar[22:], 15*60)
				if binary.LittleEndian.Uint16(h[10:]) == protocol.TypeExBarsRange {
					if b[10] != protocol.TypeKlineMinute {
						t.Errorf("%s range period = %d", code, b[10])
					}
					return bar[6:]
				}
			}
			if b[10] != tc.wire {
				t.Errorf("%s period = %d, want %d", code, b[10], tc.wire)
			}
			return bar
		})
		check := func(r *KlineResp, err error) {
			t.Helper()
			if err != nil || r.Count != 1 {
				t.Fatal(tc.period, r, err)
			}
			b := r.List[0]
			if b.Volume != tc.volume || b.Amount != nil || b.Extended == nil || b.Extended.Trade != tc.volume ||
				b.Extended.Position != tc.position || b.Extended.Amount != 0 {
				t.Fatalf("%s period %d: %+v", code, tc.period, b)
			}
		}
		check(c.GetKline(tc.period, code, 0, 1))
		if tc.period == protocol.TypeKlineMinute {
			r, err := c.GetKlineRange(code, "20261228", "20261228")
			if tc.exchange == protocol.ExchangePR {
				if err == nil {
					t.Fatalf("%s 不应接受区间查询", code)
				}
			} else {
				check(r, err)
			}
		}
	}
}

func TestSGEKlineUnits(t *testing.T) {
	const code = "sge.Au99.99"
	for _, tc := range []struct {
		period, wire uint8
		raw          uint32
		kg           int64
		yuan         float32
	}{
		{protocol.TypeKlineDay, protocol.TypeKlineDay2, 16169, 16169, 7723899481.40},
		{protocol.TypeKlineWeek, protocol.TypeKlineWeek, 1078, 107800, 50283220992},
		{protocol.TypeKlineMonth, protocol.TypeKlineMonth, 3725, 372500, 173128613888},
		{protocol.TypeKlineQuarter, protocol.TypeKlineQuarter, 8387, 838700, 388670128128},
		{protocol.TypeKlineYear, protocol.TypeKlineYear, 31498, 3149800, 1401517375488},
	} {
		c := marketTestClient(t, nil, func(h, b []byte) []byte {
			if b[0] != 46 || strings.TrimRight(string(b[1:10]), "\x00") != "Au99.99" || b[10] != tc.wire {
				t.Errorf("unexpected SGE request: %x", b)
			}
			bar := testExtendedBar(20231229)
			binary.LittleEndian.PutUint32(bar[40:], math.Float32bits(tc.yuan))
			binary.LittleEndian.PutUint32(bar[44:], tc.raw)
			return bar
		})
		r, err := c.GetKline(tc.period, code, 0, 1)
		if err != nil || r.Count != 1 {
			t.Fatal(tc.period, r, err)
		}
		bar := r.List[0]
		if bar.Volume != tc.kg || bar.Amount == nil || *bar.Amount != float64(tc.yuan) ||
			bar.Extended == nil || bar.Extended.Trade != tc.kg || bar.Extended.Amount != *bar.Amount {
			t.Fatalf("SGE period %d: %+v", tc.period, bar)
		}
	}
	c := marketTestClient(t, nil, func(_, _ []byte) []byte {
		t.Error("sent unsupported SGE request")
		return nil
	})
	if _, err := c.GetKlineMinute(code, 0, 1); err == nil {
		t.Error("accepted intraday SGE bars")
	}
	if _, err := c.GetKlineRange(code, "20231229", "20231229"); err == nil {
		t.Error("accepted SGE minute range")
	}
}

func TestExtendedIndexKlineQuantity(t *testing.T) {
	for _, tc := range []struct {
		code      string
		exchange  protocol.Exchange
		period    uint8
		minute    uint16
		rawVolume uint32
		rawAmount float32
		volume    int64
		amount    float64
	}{
		{"csi.000300", protocol.ExchangeCSI, protocol.TypeKlineDay2, 0, 15995, 371397.59375, 15_995_000_000, 371_397_593_750},
		{"csi.000300", protocol.ExchangeCSI, protocol.TypeKlineMinute2, 15 * 60, 339, 6430.875, 339_000_000, 6_430_875_000},
		{"csi.000300", protocol.ExchangeCSI, protocol.TypeKlineMinute2, 14*60 + 59, 0, 0, 0, 0},
		{"tz.UV915", protocol.ExchangeTZ, protocol.TypeKlineDay2, 0, 124, 833.91015625, 1_240_000, 833_910_156.25},
		{"tz.UV915", protocol.ExchangeTZ, protocol.TypeKlineMinute2, 14*60 + 17, 1, 9.52508544921875, 10_000, 9_525_085.44921875},
		{"tz/index.UV915", protocol.ExchangeTZ, protocol.TypeKlineWeek, 0, 9, 4962.04296875, 9_000_000, 4_962_042_968.75},
		{"bz.999001", protocol.ExchangeBZ, protocol.TypeKlineDay2, 0, 20809, 420744.78125, 20_809_000_000, 420_744_781_250},
		{"bz.999001", protocol.ExchangeBZ, protocol.TypeKlineMinute2, 9*60 + 31, 764, 12317.931640625, 764_000_000, 12_317_931_640.625},
		{"bz/index.999001", protocol.ExchangeBZ, protocol.TypeKlineWeek, 0, 1101, 2948419, 110_100_000_000, 2_948_419_000_000},
		{"cni.980015", protocol.ExchangeCNI, protocol.TypeKlineDay2, 0, 507, 17054.236328125, 507_000_000, 17_054_236_328.125},
		{"cni.980015", protocol.ExchangeCNI, protocol.TypeKlineMinute2, 9*60 + 31, 12, 516.6134033203125, 12_000_000, 516_613_403.3203125},
		{"cni.980015", protocol.ExchangeCNI, protocol.TypeKlineWeek, 0, 28, 109450.5, 2_800_000_000, 109_450_500_000},
	} {
		t.Run(tc.code, func(t *testing.T) {
			c := marketTestClient(t, nil, func(h, request []byte) []byte {
				if request[0] != byte(tc.exchange) || strings.TrimRight(string(request[1:10]), "\x00") != strings.SplitN(tc.code, ".", 2)[1] {
					t.Errorf("index request routed incorrectly: %x", request)
				}
				reply := testExtendedBar(20261126)
				binary.LittleEndian.PutUint32(reply[40:44], math.Float32bits(tc.rawAmount))
				binary.LittleEndian.PutUint32(reply[44:48], tc.rawVolume)
				if tc.minute != 0 {
					binary.LittleEndian.PutUint16(reply[20:22], (2026-2004)*2048+1126)
					binary.LittleEndian.PutUint16(reply[22:24], tc.minute)
				}
				if binary.LittleEndian.Uint16(h[10:12]) == protocol.TypeExBarsRange {
					return reply[6:]
				}
				if request[10] != tc.period {
					t.Errorf("index request category = %d, want %d", request[10], tc.period)
				}
				return reply
			})
			check := func(r *KlineResp, err error) {
				t.Helper()
				if err != nil || r.Count != 1 {
					t.Fatal(r, err)
				}
				row := r.List[0]
				if row.Volume != tc.volume || row.Extended == nil || row.Extended.Trade != tc.volume ||
					row.Amount == nil || *row.Amount != tc.amount || row.Extended.Amount != tc.amount {
					t.Fatalf("index quantity = %+v, want volume %d and amount %f", row, tc.volume, tc.amount)
				}
			}
			check(c.GetKline(tc.period, tc.code, 0, 1))
			if tc.minute != 0 {
				check(c.GetKlineRange(tc.code, "20261126", "20261126"))
			}
		})
	}
}

func TestDeclaredVolumeScales(t *testing.T) {
	for code, want := range map[string]int64{"sh.000001": 100, "us.AAPL": 1} {
		i, info, err := instrumentInfo(code)
		if err != nil {
			t.Fatal(err)
		}
		if err := checkQuoteRule(i, info.Quote); err != nil || !info.Quote.Fields.Volume || info.Quote.VolumeScale != want {
			t.Fatal(code, info.Quote, err)
		}
		rule := info.Kline(info.Day.Category, protocol.KlinePage)
		if err := checkKlineRule(i, rule); err != nil || !rule.Fields.Volume || rule.VolumeScale != want {
			t.Fatal(code, rule, err)
		}
	}
}

func TestBShareUnits(t *testing.T) {
	c := marketTestClient(t, func(h, b []byte) []byte {
		switch binary.LittleEndian.Uint16(h[10:12]) {
		case protocol.TypeQuote:
			return testQuoteResponse(b)
		case protocol.TypeHistoryMinute:
			return []byte{1, 0, 0, 0, 0, 0, 0xa8, 0x0f, 0, 2}
		case protocol.TypeTrade:
			return []byte{1, 0, 0x3a, 2, 0xa8, 0x0f, 2, 1, 0, 0}
		case protocol.TypeHistoryTrade:
			return []byte{1, 0, 0, 0, 0, 0, 0x3a, 2, 0xa8, 0x0f, 2, 0, 0}
		case protocol.TypeKline:
			if protocol.IsIntraday(b[8]) {
				return completionStandardBars([]uint32{20261009}, []uint16{571}, false)
			}
		}
		return testStandardBar(false)
	}, nil)
	q, err := c.GetQuote("sh.600000", "sh/bshare.900901", "sz200012")
	if err != nil || len(q) != 3 || q[0].Price != 10 || q[1].Price != 1 || q[2].Price != 10 {
		t.Fatal(q, err)
	}
	for code, price := range map[string]float64{"sh.900901": 1, "sz/bshare.200012": 10, "sz/bshare.201872": 10} {
		for category, volume := range map[uint8]int64{protocol.TypeKlineDay: 10000, protocol.TypeKlineWeek: 10000, protocol.TypeKlineMinute: 100} {
			r, err := c.GetKline(category, code, 0, 1)
			if err != nil || r.Count != 1 || r.List[0].Volume != volume || r.List[0].Close != 10 {
				t.Fatal(code, category, r, err)
			}
		}
		for _, fetch := range []func() (*MinuteResp, error){
			func() (*MinuteResp, error) { return c.GetMinute(code) },
			func() (*MinuteResp, error) { return c.GetHistoryMinute("20261009", code) },
		} {
			r, err := fetch()
			if err != nil || r.Count != 1 || r.List[0].Price != price || r.List[0].Volume != 200 {
				t.Fatal(code, r, err)
			}
		}
		for _, fetch := range []func() (*TradeResp, error){
			func() (*TradeResp, error) { return c.GetTrade(code, 0, 1) },
			func() (*TradeResp, error) { return c.GetHistoryTrade("20261009", code, 0, 1) },
		} {
			r, err := fetch()
			if err != nil || r.Count != 1 || r.List[0].Price == nil || *r.List[0].Price != price || r.List[0].Volume != 200 || r.List[0].Standard.Volume != 200 {
				t.Fatal(code, r, err)
			}
		}
	}
}

func TestConvertibleBondUnits(t *testing.T) {
	c := marketTestClient(t, func(h, b []byte) []byte {
		switch binary.LittleEndian.Uint16(h[10:12]) {
		case protocol.TypeCode:
			if protocol.Uint16(b[2:]) != 0 {
				return []byte{0, 0}
			}
			data := make([]byte, 31)
			binary.LittleEndian.PutUint16(data, 1)
			code := "113052"
			if b[0] == byte(protocol.ExchangeSZ) {
				code = "123243"
			}
			copy(data[2:8], code)
			data[22] = 4
			return data
		case protocol.TypeQuote:
			data := testQuoteResponse(b)
			data[21] = 2
			data[33], data[34] = 3, 4
			return data
		case protocol.TypeHistoryMinute:
			return []byte{1, 0, 0, 0, 0, 0, 0xa8, 0x0f, 0, 2} // 10 解码元，2 手。
		case protocol.TypeTrade:
			return []byte{1, 0, 0x3a, 2, 0xa8, 0x0f, 2, 1, 0, 0}
		case protocol.TypeHistoryTrade:
			return []byte{1, 0, 0, 0, 0, 0, 0x3a, 2, 0xa8, 0x0f, 2, 0, 0}
		case protocol.TypeKline:
			if protocol.IsIntraday(b[8]) {
				return completionStandardBars([]uint32{20261009}, []uint16{571}, false)
			}
		}
		return testStandardBar(false)
	}, nil)
	for _, code := range []string{"sh.113052", "sz.123243"} {
		q, err := c.GetQuote(code)
		if err != nil || len(q) != 1 || q[0].Price != 0.1 || q[0].Volume != 20 || q[0].BidVolume[0] != 30 || q[0].AskVolume[0] != 40 {
			t.Fatal(code, q, err)
		}
		for category := uint8(0); category <= protocol.TypeKlineYear; category++ {
			r, err := c.GetKline(category, code, 0, 1)
			if err != nil || r.Count != 1 {
				t.Fatal(code, category, r, err)
			}
			want := int64(100000)
			if category == protocol.TypeKlineDay || category == protocol.TypeKlineDay2 || protocol.IsIntraday(category) {
				want = 1000
			}
			row := r.List[0]
			if row.Volume != want || row.Standard.Volume != want || row.Close != 10 || row.Amount == nil || *row.Amount != 1000 {
				t.Fatalf("%s category %d: %+v, want volume %d", code, category, row, want)
			}
		}
		r, err := c.GetHistoryMinute("20261009", code)
		if err != nil || r.Count != 1 || r.List[0].Price != 0.1 || r.List[0].Volume != 20 {
			t.Fatal(code, r, err)
		}
		for _, fetch := range []func() (*TradeResp, error){
			func() (*TradeResp, error) { return c.GetTrade(code, 0, 1) },
			func() (*TradeResp, error) { return c.GetHistoryTrade("20261009", code, 0, 1) },
		} {
			r, err := fetch()
			if err != nil || r.Count != 1 || r.List[0].Price == nil || *r.List[0].Price != 1 || r.List[0].Volume != 20 {
				t.Fatal(code, r, err)
			}
			std, err := r.StandardResponse()
			if err != nil || std.List[0].Volume != 20 || std.List[0] != r.List[0].Standard || std.List[0].Amount != 20 || r.List[0].Amount == nil || *r.List[0].Amount != 20 {
				t.Fatal(code, std, err)
			}
		}
	}
}

func TestConvertibleBondDayKeepsTenBondLots(t *testing.T) {
	// 兴业转债 2022-09-20 的类型 4 响应。89,031 手有 10 张余量，不能按百张截断。
	data, err := hex.DecodeString("0100f88b3401a4990d788401fc0380e3ad47ef62b74c")
	if err != nil {
		t.Fatal(err)
	}
	c := marketTestClient(t, func(_, b []byte) []byte {
		if b[8] != protocol.TypeKlineDay2 {
			t.Errorf("bond day category = %d, want 4", b[8])
		}
		return data
	}, nil)
	for _, category := range []uint8{protocol.TypeKlineDay, protocol.TypeKlineDay2} {
		r, err := c.GetKline(category, "sh/bond.113052", 0, 1)
		if err != nil || r.Category != protocol.TypeKlineDay || r.Count != 1 {
			t.Fatal(r, err)
		}
		k := r.List[0]
		if k.Time != "2022-09-20" || k.Volume != 890310 || k.Close != 108.076 || k.Amount == nil || *k.Amount != 96147320 {
			t.Fatal(k)
		}
		raw, err := r.StandardResponse()
		if err != nil || raw.List[0].Volume != 890310 || raw.List[0].WireVolume() != 89031 {
			t.Fatal(raw, err)
		}
		if ks, err := r.Klines(); err != nil || len(ks) != 1 || ks[0].Volume != 890310 || r.List[0].Volume != 890310 {
			t.Fatal("lossy conversion", ks, err)
		}
	}
}

func TestCapturedBlockDayVolume(t *testing.T) {
	// 7709 板块日线类型 4，末日 3,234,047 手。类型 9 同日只有 32,340 百手。
	data, err := hex.DecodeString("03005b293501b28d72a8bb028ae802ce0950cea84ac6f5574f130007005e2935019822a277a6ee01000ae4844a8080364f170003005f293501e03ed4559a1afea701fc63454a3da7114f04001400")
	if err != nil {
		t.Fatal(err)
	}
	c := marketTestClient(t, func(_, b []byte) []byte {
		if b[8] != protocol.TypeKlineDay2 {
			t.Errorf("block day category = %d, want 4", b[8])
		}
		return data
	}, nil)
	for _, category := range []uint8{protocol.TypeKlineDay, protocol.TypeKlineDay2} {
		r, err := c.GetKline(category, "sh/block.880741", 0, 3)
		if err != nil || r.Category != protocol.TypeKlineDay || r.Count != 3 {
			t.Fatal(r, err)
		}
		k := r.List[2]
		if k.Time != "2026-12-15" || k.Close != 955.36 || k.Volume != 323_404_700 ||
			k.Amount == nil || *k.Amount != 2_443_656_448 || k.Standard.UpCount != 4 || k.Standard.DownCount != 20 {
			t.Fatalf("unexpected block day: %+v", k)
		}
		raw, err := r.StandardResponse()
		if err != nil || raw.List[2].Volume != 323_404_700 || raw.List[2].WireVolume() != 3_234_047 {
			t.Fatal(raw, err)
		}
		ks, err := r.Klines()
		if err != nil || ks[2].Volume != 323_404_700 {
			t.Fatal(ks, err)
		}
	}
}

func TestIndexKlineVolumeScaleByPeriod(t *testing.T) {
	for _, tc := range []struct {
		code     string
		day      int64
		intraday int64
		long     int64
	}{
		{"sh.000001", 100, 0, 100},
		{"sh.000012", 100, 0, 100},
		{"sz.399001", 100, 0, 100},
		{"bj.899050", 100, 0, 100},
		{"sh.880001", 100, 0, 1},
		{"sh.881001", 100, 0, 1},
		{"hk.HSI", 0, 0, 0},
		{"hk.CES120", 0, 0, 0},
	} {
		i, info, err := instrumentInfo(tc.code)
		if err != nil {
			t.Fatal(tc.code, err)
		}
		if info.Day.VolumeScale != tc.day {
			t.Fatalf("%s day configuration = %d, want %d", tc.code, info.Day.VolumeScale, tc.day)
		}
		for category := uint8(0); category <= protocol.TypeKlineYear; category++ {
			if category == protocol.TypeKlineDay2 || category == protocol.TypeKlineMinute2 {
				continue // 公开入口先将周期别名映射到市场的实际周期。
			}
			want := tc.long
			if category == protocol.TypeKlineDay {
				want = tc.day
			} else if protocol.IsIntraday(category) {
				want = tc.intraday
			}
			rule := info.Kline(category, protocol.KlinePage)
			if err := checkKlineRule(i, rule); err != nil || rule.Fields.Volume != (want > 0) || (rule.Fields.Volume && rule.VolumeScale != want) {
				t.Fatalf("%s category %d: rule=%+v err=%v, want %d", tc.code, category, rule, err, want)
			}
		}
	}
}

func TestStandardFundMinutePrice(t *testing.T) {
	c := marketTestClient(t, func(_, _ []byte) []byte {
		// 分时价格首值 1906，下一笔差值 -7。标准解码保留 19.06 和 18.99。
		return []byte{2, 0, 0, 0, 0, 0, 0xb2, 0x1d, 0, 2, 0x47, 0, 3}
	}, nil)
	for _, code := range []string{"sh.510300", "sz.159915", "sh/fund.501018", "sz/fund.161725", "sh/fund.551000", "sz/fund.180101", "sz/fund.181001"} {
		for _, date := range []string{"", "20261211"} {
			var r *MinuteResp
			var err error
			if date == "" {
				r, err = c.GetMinute(code)
			} else {
				r, err = c.GetHistoryMinute(date, code)
			}
			if err != nil || r.Date != date || r.Count != 2 || len(r.List) != 2 {
				t.Fatal(code, date, r, err)
			}
			a, b := r.List[0], r.List[1]
			if a.Price != 1.906 || b.Price != 1.899 || a.Volume != 200 || b.Volume != 300 {
				t.Errorf("%s date=%q: %+v %+v", code, date, a, b)
			}
			raw, err := r.StandardResponse()
			if err != nil || raw.List[0].Price != 19.06 || raw.List[1].Price != 18.99 {
				t.Fatal(code, date, raw, err)
			}
		}
	}
}

func TestStandardTradeMissingAmount(t *testing.T) {
	c := respondingStConn(t, func(_, _ []byte) []byte {
		return []byte{1, 0, 0x3a, 2, 0xa8, 0x0f, 1, 1, 0, 0}
	})
	i := protocol.Instrument{Exchange: protocol.ExchangeSH, Code: "600000"}
	for _, fields := range []protocol.Fields{{Price: true}, {Volume: true}} {
		rules := protocol.StockRules()
		rules.Trade.Fields = fields
		r, err := c.tradePage("", i, &rules, 0, 1)
		if err != nil || len(r.List) != 1 {
			t.Fatal(r, err)
		}
		if row := r.List[0]; row.Amount != nil || row.Standard.Amount != 0 {
			t.Errorf("缺少量或价时不应估算金额，字段 %+v，标准分笔 %v", fields, row.Standard)
		}
	}
}

func TestStandardTradeZeroPriceAmount(t *testing.T) {
	c := marketTestClient(t, func(h, _ []byte) []byte {
		return []byte{2, 0, 0x3a, 2, 0, 3, 1, 2, 0, 0x3a, 2, 0, 0, 1, 2, 0}
	}, nil)
	index, err := c.GetTrade("sh.000001", 0, 2)
	if err != nil || len(index.List) != 2 {
		t.Fatal(index, err)
	}
	for i, want := range []int{3, 0} {
		row := index.List[i]
		if row.Standard.Volume != 0 || row.Standard.Amount != float64(want*100) || row.Volume != 0 || row.Amount == nil || *row.Amount != float64(want*100) {
			t.Fatal("指数零价分笔应保留报文金额", row)
		}
	}
	stock, err := c.GetTrade("sh.600000", 0, 2)
	if err != nil || len(stock.List) != 2 {
		t.Fatal(stock, err)
	}
	if row := stock.List[0]; row.Standard.Volume != 300 || row.Volume != 300 || row.Amount == nil || *row.Amount != 0 {
		t.Fatal("股票零价分笔量额错误", row)
	}
}

func TestStandardIndexTickAmount(t *testing.T) {
	c := marketTestClient(t, func(h, _ []byte) []byte {
		switch binary.LittleEndian.Uint16(h[10:12]) {
		case protocol.TypeHistoryMinute:
			return []byte{2, 0, 0, 0, 0, 0, 0xa8, 0x0f, 0, 2, 0, 0, 0}
		case protocol.TypeTrade:
			return []byte{1, 0, 0x3a, 2, 0xa8, 0x0f, 2, 1, 2, 0}
		case protocol.TypeHistoryTrade:
			return []byte{1, 0, 0, 0, 0, 0, 0x3a, 2, 0xa8, 0x0f, 2, 2, 0}
		}
		return testStandardBar(true)
	}, nil)
	for _, code := range []string{
		"sh.000001", "sh/index.999997", "sh/index.999998", "sz.399001", "bj.899050",
		"sh/block.880741", "sh.881101",
	} {
		for _, historical := range []bool{false, true} {
			var minute *MinuteResp
			var trade *TradeResp
			var err error
			if historical {
				minute, err = c.GetHistoryMinute("20261009", code)
			} else {
				minute, err = c.GetMinute(code)
			}
			if err != nil || minute.Count != 2 {
				t.Fatal(code, minute, err)
			}
			row := minute.List[0]
			if row.Volume != 0 || row.Amount == nil || *row.Amount != 20000 || row.Standard.Number != 0 || row.Standard.Amount == nil || *row.Standard.Amount != 20000 || row.Price != 10 {
				t.Fatal(code, row)
			}
			if zero := minute.List[1]; zero.Amount == nil || *zero.Amount != 0 || zero.Volume != 0 {
				t.Fatal("known zero amount lost", code, zero)
			}
			if historical {
				trade, err = c.GetHistoryTrade("20261009", code, 0, 1)
			} else {
				trade, err = c.GetTrade(code, 0, 1)
			}
			if err != nil || trade.Count != 1 {
				t.Fatal(code, trade, err)
			}
			tick := trade.List[0]
			if tick.Volume != 0 || tick.Amount == nil || *tick.Amount != 200 || tick.Standard.Volume != 0 || tick.Standard.Amount != 200 ||
				tick.Price == nil || *tick.Price != 10 || tick.Direction != 0 {
				t.Fatal(code, tick)
			}
		}
	}
}

func TestCapturedStandardIndexDayVolume(t *testing.T) {
	// 7709 的深证成指日线响应，2026-11-13 至 2026-11-17。
	data, err := hex.DecodeString("0300f928350180cddb0aead120bd8b02ca8224d0abaa4a55114e537801e309fc283501e0cd0adaaa1700f49e1d5ebe9e4adf34355319023209fd283501eab90a8689048af113f0fb055026a44a7d9f32537e02bd08")
	if err != nil {
		t.Fatal(err)
	}
	c := marketTestClient(t, func(_, b []byte) []byte {
		if b[0] != byte(protocol.ExchangeSZ) || string(b[2:8]) != "399001" || b[8] != protocol.TypeKlineDay {
			t.Error("captured index request mismatch", b)
		}
		return data
	}, nil)
	r, err := c.GetKlineDay("sz.399001", 0, 3)
	if err != nil || r.Count != 3 {
		t.Fatal(r, err)
	}
	last := r.List[2]
	if last.Time != "2026-11-17" || last.Close != 10638.52 || last.Amount == nil || *last.Amount != 767_179_948_032 ||
		last.Standard.Volume != 53_788_560_000 || last.Volume != 53_788_560_000 {
		t.Fatalf("unexpected index day: %+v, raw=%+v", last, last.Standard)
	}
	ks, err := r.Klines()
	if err != nil || ks[2].Volume != 53_788_560_000 {
		t.Fatal("incorrect share volume for indicators", ks, err)
	}
}

func TestStandardIndexIntradayVolumeUnavailable(t *testing.T) {
	c := marketTestClient(t, func(_, b []byte) []byte {
		if !protocol.IsIntraday(b[8]) {
			t.Error("expected an intraday request", b)
		}
		if binary.LittleEndian.Uint16(b[12:]) != 0 {
			return []byte{0, 0}
		}
		return completionStandardBars([]uint32{20261009}, []uint16{571}, true)
	}, nil)
	for _, code := range []string{"sh.000001", "sz.399001", "bj.899050", "sh.880001", "sh.881001"} {
		r, err := c.GetKlineRange(code, "20261009", "20261009")
		if err != nil || r.Count != 1 || r.List[0].Volume != 0 || r.List[0].Standard.WireVolume() != 100 {
			t.Fatal(code, r, err)
		}
		for _, category := range []uint8{protocol.TypeKlineMinute, protocol.TypeKlineMinute2,
			protocol.TypeKline5Minute, protocol.TypeKline15Minute, protocol.TypeKline30Minute, protocol.TypeKline60Minute} {
			r, err := c.GetKline(category, code, 0, 1)
			if err != nil || r.Count != 1 {
				t.Fatal(code, category, r, err)
			}
			k := r.List[0]
			if k.Volume != 0 || k.Standard.Volume != 0 || k.Close != 10 ||
				k.Amount == nil || *k.Amount != 1000 || k.Standard.UpCount != 3 || k.Standard.DownCount != 2 {
				t.Fatal(code, category, k, k.Standard)
			}
			ks, err := r.Klines()
			if err != nil || ks[0].Volume != 0 || r.List[0].Standard.Volume != 0 {
				t.Fatal("metric adapter must use the normalized volume", ks, err)
			}
		}
	}
}

func TestUnclassifiedDomesticVolume(t *testing.T) {
	// 市场和代码仍可解析。数量槽的单位不明时，统一行情不能套用股票倍率。
	for _, code := range []string{"sh.019001", "sz.131810", "bj.123456"} {
		i, info, err := instrumentInfo(code)
		if err != nil || i.Kind() != protocol.SecurityOther || i.QueryCode() != code {
			t.Fatal(code, i, err)
		}
		for _, category := range []uint8{protocol.TypeKlineDay, protocol.TypeKlineMinute, protocol.TypeKlineWeek} {
			if info.HasKlineVolume(category) || info.KlineVolumeScale(category) != 0 {
				t.Errorf("%s period %d unexpectedly declares a volume scale", code, category)
			}
			if n, err := info.StandardKlineBusinessVolume(100, category, info.Kind); err == nil || n != 0 {
				t.Errorf("%s period %d converted to %d, err=%v", code, category, n, err)
			}
		}
	}
}

func TestUnclassifiedDomesticQueries(t *testing.T) {
	var requests atomic.Int32
	serve := func(_, _ []byte) []byte {
		requests.Add(1)
		return nil
	}
	for _, c := range []CommonClient{marketTestClient(t, nil, nil), respondingTestClient(t, false, serve).protocolClient} {
		check := func(err error) {
			t.Helper()
			if err == nil || !strings.Contains(err.Error(), "成交量倍率") {
				t.Fatalf("expected volume scale error, got %v", err)
			}
		}
		const code = "sh.019001"
		quotes, err := c.GetQuote("sh.600000", code)
		check(err)
		if quotes != nil {
			t.Fatal("partial quote batch", quotes)
		}
		_, err = c.GetKlineDay(code, 0, 1)
		check(err)
		_, err = c.GetKlineMinute("sz.131810", 0, 1)
		check(err)
		_, err = c.GetKlineRange(code, "20261009", "20261009")
		check(err)
		_, err = c.GetMinute(code)
		check(err)
		_, err = c.GetHistoryMinute("20261009", code)
		check(err)
		_, err = c.GetTrade(code, 0, 1)
		check(err)
		_, err = c.GetHistoryTradeDay("20261009", code)
		check(err)
	}
	if requests.Load() != 0 {
		t.Fatalf("sent %d instrument requests", requests.Load())
	}
}

func TestTickPriceDivisor(t *testing.T) {
	i := protocol.Instrument{Exchange: protocol.ExchangeUS, Code: "AAPL"}
	rules, ok := i.Rules()
	if !ok {
		t.Fatal("missing trade rules")
	}
	for _, d := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		rules.Trade.PriceDivisor = d
		if err := checkTickRule(i, "分笔", rules.Trade); err == nil {
			t.Errorf("accepted price divisor %v", d)
		}
		if p, ok := rules.ExtendedTradePrice(12345); ok || p != 0 {
			t.Errorf("divisor %v produced %v, %v", d, p, ok)
		}
	}
	rules.Trade.PriceDivisor = math.SmallestNonzeroFloat64
	if p, ok := rules.ExtendedTradePrice(12345); ok || p != 0 {
		t.Errorf("overflow produced %v, %v", p, ok)
	}
	rules.Trade.PriceDivisor = 0
	rules.Trade.Fields.Price = false
	if err := checkTickRule(i, "分笔", rules.Trade); err != nil {
		t.Fatal("price unavailable", err)
	}
}

func TestTickConversionRejectsInvalidScales(t *testing.T) {
	index, stock := protocol.IndexRules().Trade, protocol.StockRules().Trade
	index.AmountScale = 0
	stock.VolumeScale = math.MaxInt64
	for _, rule := range []protocol.TickRule{index, stock} {
		if _, _, err := rule.VolumeAmount(2); err == nil {
			t.Fatal("应拒绝无效金额倍率或成交量溢出")
		}
	}
}

func TestTickSupportAndFieldsAreIndependentOfScales(t *testing.T) {
	i := protocol.Instrument{Exchange: protocol.ExchangeSH, Code: "000001"}
	rule := protocol.TickRule{
		Supported: true, Fields: protocol.Fields{Price: true},
		PriceDivisor: 1, VolumeScale: 100, AmountScale: 10_000,
	}
	if err := checkTickRule(i, "分时", rule); err != nil {
		t.Fatal(err)
	}
	volume, amount, err := rule.VolumeAmount(123)
	if err != nil || volume != 0 || amount != nil {
		t.Fatalf("undeclared quantity fields leaked: %d %v %v", volume, amount, err)
	}
	rule.Fields.Amount = true
	volume, amount, err = rule.VolumeAmount(0)
	if err != nil || volume != 0 || amount == nil || *amount != 0 {
		t.Fatalf("known zero amount lost: %d %v %v", volume, amount, err)
	}
	rule.Supported = false
	if err := checkTickRule(i, "分时", rule); err == nil {
		t.Fatal("positive scales enabled an unsupported query")
	}
	rule.Supported, rule.Fields.Amount, rule.Fields.Volume, rule.VolumeScale = true, false, true, 0
	if err := checkTickRule(i, "分时", rule); err == nil {
		t.Fatal("declared volume accepted an invalid scale")
	}
}

func TestUnsupportedTickQueriesSendNoFrames(t *testing.T) {
	var requests atomic.Int32
	serve := func(_, _ []byte) []byte {
		requests.Add(1)
		return nil
	}
	c := marketTestClient(t, serve, serve)
	if _, err := c.GetQuote("sz.000001", "hk.HSI"); err == nil {
		t.Fatal("mixed quote batch accepted an unsupported query")
	}
	for _, code := range []string{
		"hk.HSI", "hk.CES120", "wi.A_IXIC", "fb.005097", "co.GC27G", "ny.CL27G", "cb.ZS27H",
		"nq.830899", "nq.420008", "de.ADS", "se.D05", "hg.2_CPI", "tb.880007", "tc.940018", "tz.UV050", "bz.999001", "mz.000001",
	} {
		for _, query := range []func() error{
			func() error { _, err := c.GetQuote(code); return err },
			func() error { _, err := c.GetMinute(code); return err },
			func() error { _, err := c.GetHistoryMinute("20261117", code); return err },
			func() error { _, err := c.GetTrade(code, 0, 1); return err },
			func() error { _, err := c.GetHistoryTrade("20261117", code, 0, 1); return err },
			func() error { _, err := c.GetHistoryTradeDay("20261117", code); return err },
		} {
			if err := query(); err == nil {
				t.Fatalf("unsupported query accepted: %s", code)
			}
		}
	}
	if requests.Load() != 0 {
		t.Fatalf("unsupported queries sent %d instrument frames", requests.Load())
	}
}
