package protocol

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"
)

func TestExDecodeBounds(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header int
		size   int
		count  int
		decode func([]byte) error
	}{
		{"markets", 2, 64, 0, func(b []byte) error { _, e := MEx.DecodeMarkets(b); return e }},
		{"instruments", 6, 64, 4, func(b []byte) error { _, e := MEx.DecodeInstrument(b); return e }},
		{"bars", 20, 32, 18, func(b []byte) error { _, e := MEx.DecodeBars(b, ExBarsCache{}); return e }},
		{"minute", 12, 18, 10, func(b []byte) error { _, e := MEx.DecodeMinute(b); return e }},
		{"history minute", 20, 18, 18, func(b []byte) error { _, e := MEx.DecodeHistMinute(b); return e }},
		{"trade", 16, 16, 14, func(b []byte) error { _, e := MEx.DecodeTrade(b, ExTradeCache{}); return e }},
		{"history trade", 16, 16, 14, func(b []byte) error { _, e := MEx.DecodeHistTrade(b, ExTradeCache{}); return e }},
		{"bars range", 14, 32, 12, func(b []byte) error { _, e := MEx.DecodeBarsRange(b); return e }},
		{"quote list", 2, 300, 0, func(b []byte) error { _, e := MEx.DecodeQuoteList(b, ExQuoteListCache{Category: 2}); return e }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := make([]byte, tc.header+2*tc.size)
			if err := tc.decode(b[:tc.header]); err != nil {
				t.Fatal("valid zero count rejected", err)
			}
			binary.LittleEndian.PutUint16(b[tc.count:], 2)
			if tc.name == "bars" || tc.name == "bars range" {
				for i := range 2 {
					at := b[tc.header+i*tc.size:]
					binary.LittleEndian.PutUint16(at[:2], (2026-2004)*2048+1009)
					binary.LittleEndian.PutUint16(at[2:4], uint16(9*60+31+i))
				}
			}
			if err := tc.decode(b); err != nil {
				t.Fatal("complete records rejected", err)
			}
			for _, n := range []int{0, tc.header - 1, tc.header, tc.header + tc.size, len(b) - 1} {
				if err := tc.decode(b[:n]); !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("length %d: expected unexpected EOF, got %v", n, err)
				}
			}
		})
	}
	for _, tc := range []struct {
		name   string
		size   int
		decode func([]byte) error
	}{
		{"count", 23, func(b []byte) error { _, e := MEx.DecodeCount(b); return e }},
		{"quote", 150, func(b []byte) error { _, e := MEx.DecodeQuote(b); return e }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := make([]byte, tc.size)
			if err := tc.decode(b); err != nil {
				t.Fatal(err)
			}
			if err := tc.decode(b[:tc.size-1]); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatal("truncated payload accepted", err)
			}
		})
	}
}

func TestExMinuteClock(t *testing.T) {
	for _, tc := range []struct {
		header int
		decode func([]byte, ...TickRule) ([]ExMinuteTick, error)
	}{{12, MEx.DecodeMinute}, {20, MEx.DecodeHistMinute}} {
		b := make([]byte, tc.header+18)
		b[tc.header-2] = 1
		binary.LittleEndian.PutUint16(b[tc.header:], 23*60+59)
		if rows, err := tc.decode(b); err != nil || len(rows) != 1 || rows[0].Hour != 23 || rows[0].Minute != 59 {
			t.Fatal(tc.header, rows, err)
		}
		for _, minute := range []uint16{24 * 60, math.MaxUint16} {
			binary.LittleEndian.PutUint16(b[tc.header:], minute)
			if rows, err := tc.decode(b); err == nil || rows != nil {
				t.Errorf("header %d accepted first minute %d", tc.header, minute)
			}
		}
		// 分时从夜盘连续编号，休市期间也会推进分钟数。
		b = make([]byte, tc.header+4*18)
		b[tc.header-2] = 4
		for i, minute := range []uint16{1260, 1439, 1440, 2339} {
			binary.LittleEndian.PutUint16(b[tc.header+18*i:], minute)
		}
		rows, err := tc.decode(b)
		if err != nil || len(rows) != 4 || rows[2].Hour != 24 || rows[2].Minute != 0 ||
			rows[3].Hour != 38 || rows[3].Minute != 59 {
			t.Fatal(tc.header, rows, err)
		}
		for _, minute := range []uint16{1260 + 24*60, math.MaxUint16} {
			binary.LittleEndian.PutUint16(b[tc.header+3*18:], minute)
			if rows, err := tc.decode(b); err == nil || rows != nil {
				t.Fatal("accepted invalid trailing minute", tc.header, minute, rows, err)
			}
		}
	}
}

func TestExTradeClock(t *testing.T) {
	for _, decode := range []func([]byte, ExTradeCache) ([]ExTradeTick, error){MEx.DecodeTrade, MEx.DecodeHistTrade} {
		b := make([]byte, 16+2*16)
		b[14] = 2
		binary.LittleEndian.PutUint16(b[16:], 1439)
		rows, err := decode(b, ExTradeCache{})
		if err != nil || len(rows) != 2 || rows[0].Hour != 23 || rows[0].Minute != 59 ||
			rows[1].Hour != 0 || rows[1].Minute != 0 {
			t.Fatal(rows, err)
		}
		for _, minute := range []uint16{1440, math.MaxUint16} {
			binary.LittleEndian.PutUint16(b[32:], minute)
			if rows, err := decode(b, ExTradeCache{}); err == nil || rows != nil {
				t.Errorf("accepted trade minute %d", minute)
			}
		}
	}
}

func TestExNonFiniteFields(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header int
		size   int
		floats []int // 报文内的浮点字段偏移
		raw    []int // 整数、复用或跳过的字段
		decode func([]byte) error
	}{
		{"quote", 0, 150, []int{14, 30, 70, 126}, []int{34, 38, 90}, func(b []byte) error { _, err := MEx.DecodeQuote(b); return err }},
		{"bars", 20, 32, []int{24, 48}, []int{40, 44}, func(b []byte) error { _, err := MEx.DecodeBars(b, ExBarsCache{Category: TypeKlineMinute}); return err }},
		{"range", 14, 32, []int{30, 42}, []int{34, 38}, func(b []byte) error { _, err := MEx.DecodeBarsRange(b); return err }},
		{"minute", 12, 18, []int{14, 18}, []int{22, 26}, func(b []byte) error { _, err := MEx.DecodeMinute(b); return err }},
		{"history minute", 20, 18, []int{22, 26}, []int{30, 34}, func(b []byte) error { _, err := MEx.DecodeHistMinute(b); return err }},
		{"HK list", 2, 300, []int{16, 52, 72, 128}, []int{44, 56, 92}, func(b []byte) error { _, err := MEx.DecodeQuoteList(b, ExQuoteListCache{Category: 2}); return err }},
		{"futures list", 2, 300, []int{32, 52, 72, 112}, []int{44, 64, 68, 92, 132}, func(b []byte) error { _, err := MEx.DecodeQuoteList(b, ExQuoteListCache{Category: 3}); return err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := make([]byte, tc.header+tc.size)
			if tc.header > 0 {
				b[tc.header-2] = 1
			}
			if tc.size == 32 {
				binary.LittleEndian.PutUint16(b[tc.header:], (2026-2004)*2048+1009)
				binary.LittleEndian.PutUint16(b[tc.header+2:], 9*60+31)
			}
			for _, offset := range tc.raw {
				binary.LittleEndian.PutUint32(b[offset:], math.MaxUint32)
			}
			if err := tc.decode(b); err != nil {
				t.Fatal("non-float fields rejected", err)
			}
			for _, offset := range tc.floats {
				for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
					binary.LittleEndian.PutUint32(b[offset:], math.Float32bits(float32(value)))
					if err := tc.decode(b); err == nil {
						t.Errorf("offset %d accepted %v", offset, value)
					}
				}
				binary.LittleEndian.PutUint32(b[offset:], 0)
			}
		})
	}
}

func TestExTradeSecondsByNature(t *testing.T) {
	for _, tc := range []struct {
		market uint8
		raw    uint16
		second int
	}{
		{74, 1, 0}, {74, 2, 0}, {31, 512, 0}, {30, 10031, 31}, {30, 32, 32},
		{48, 256, 0}, {ExchangeCFFO.Uint8(), 10031, 31},
	} {
		b := make([]byte, 32)
		b[14] = 1
		binary.LittleEndian.PutUint32(b[22:], 17)
		binary.LittleEndian.PutUint16(b[30:], tc.raw)
		for _, decode := range []func([]byte, ExTradeCache) ([]ExTradeTick, error){MEx.DecodeTrade, MEx.DecodeHistTrade} {
			rows, err := decode(b, ExTradeCache{Market: tc.market})
			if err != nil || len(rows) != 1 || rows[0].Volume != 17 || rows[0].Second != tc.second || rows[0].Nature != tc.raw {
				t.Errorf("market %d, raw %d: got %v, %v", tc.market, tc.raw, rows, err)
			}
		}
	}
}

func TestExRawQuantities(t *testing.T) {
	// 未注册市场只有报文数量，不能当作已声明缺量的指数。
	const unregistered = 219
	frame := func(header, size int) []byte {
		b := make([]byte, header+size)
		b[0] = unregistered
		copy(b[1:], "00700")
		b[header-2] = 1
		return b
	}
	trade := frame(16, 16)
	trade[22] = 17
	binary.LittleEndian.PutUint16(trade[30:], 256)
	if rows, err := MEx.DecodeTrade(trade, ExTradeCache{}); err != nil || len(rows) != 1 || rows[0].Volume != 17 || rows[0].Direction != 0 {
		t.Error(rows, err)
	}
	rule := TickRule{Fields: Fields{Volume: true}, VolumeScale: 10}
	if rows, err := MEx.DecodeTrade(trade, ExTradeCache{Rule: &rule}); err != nil || len(rows) != 1 || rows[0].Volume != 170 {
		t.Error(rows, err)
	}
	minute := frame(12, 18)
	minute[22] = 17
	if rows, err := MEx.DecodeMinute(minute); err != nil || len(rows) != 1 || rows[0].Volume != 17 {
		t.Error(rows, err)
	}
	quote := make([]byte, 150)
	quote[0], quote[42], quote[90] = unregistered, 17, 5
	if q, err := MEx.DecodeQuote(quote); err != nil || q.ZongLiang != 17 || q.BidVol[0] != 5 {
		t.Error(q, err)
	}
	list := make([]byte, 302)
	list[0], list[2], list[44] = 1, unregistered, 17
	if rows, err := MEx.DecodeQuoteList(list, ExQuoteListCache{Category: 2}); err != nil || len(rows) != 1 || rows[0].ZongLiang != 17 {
		t.Error(rows, err)
	}
	bars := frame(20, 32)
	binary.LittleEndian.PutUint16(bars[20:], (2026-2004)*2048+1211)
	binary.LittleEndian.PutUint16(bars[22:], 571)
	bars[44] = 17
	if rows, err := MEx.DecodeBars(bars, ExBarsCache{Category: TypeKlineMinute2}); err != nil || len(rows) != 1 || rows[0].Trade != 17 {
		t.Error(rows, err)
	}
	window := frame(14, 32)
	copy(window[14:], bars[20:])
	if rows, err := MEx.DecodeBarsRange(window); err != nil || len(rows) != 1 || rows[0].Trade != 17 {
		t.Error(rows, err)
	}
}

func TestExTradeNatureOverride(t *testing.T) {
	b := make([]byte, 32)
	b[14] = 1
	binary.LittleEndian.PutUint16(b[30:], 256)
	cache := ExTradeCache{Market: 31}
	rows, err := MEx.DecodeTrade(b, cache)
	if err != nil || len(rows) != 1 || rows[0].Direction != -1 || rows[0].NatureName != "S" {
		t.Fatal("market default", rows, err)
	}
	neutral := TradeNeutral
	cache.Nature = &neutral
	rows, err = MEx.DecodeTrade(b, cache)
	if err != nil || len(rows) != 1 || rows[0].Direction != 0 || rows[0].NatureName != "" || rows[0].Nature != 256 {
		t.Fatal("explicit neutral", rows, err)
	}
	b[0] = ExchangeKG.Uint8()
	copy(b[1:], "08017")
	rows, err = MEx.DecodeHistTrade(b, ExTradeCache{})
	if err != nil || len(rows) != 1 || rows[0].Direction != -1 || rows[0].NatureName != "S" {
		t.Fatal("raw HK market", rows, err)
	}
	rows, err = MEx.DecodeTrade(b, ExTradeCache{Market: ExchangeCFFO.Uint8()})
	if err != nil || len(rows) != 1 || rows[0].Direction != 1 || rows[0].NatureName != "多换" {
		t.Fatal("raw futures market", rows, err)
	}
	binary.LittleEndian.PutUint16(b[30:], 10031)
	for nature, second := range map[TradeNature]int{TradeNeutral: 0, TradeFutures: 31} {
		rows, err = MEx.DecodeHistTrade(b, ExTradeCache{Market: 30, Nature: &nature})
		if err != nil || len(rows) != 1 || rows[0].Second != second || rows[0].Nature != 10031 {
			t.Fatal("explicit trade encoding", nature, rows, err)
		}
	}
}

func TestExBarUnits(t *testing.T) {
	for _, tc := range []struct {
		market    byte
		code      string
		day, week int64
	}{
		{31, "00700", 12300, 1230000},
		{74, "AAPL", 123, 12300},
		{27, "HSI", 0, 0},
	} {
		data := make([]byte, 52)
		data[0] = tc.market
		copy(data[1:10], tc.code)
		data[18] = 1
		binary.LittleEndian.PutUint32(data[20:], 20261211)
		binary.LittleEndian.PutUint32(data[44:], 123)
		for category, want := range map[uint8]int64{TypeKlineDay2: tc.day, TypeKlineWeek: tc.week} {
			data[10] = category
			rows, err := MEx.DecodeBars(data, ExBarsCache{Category: category})
			if err != nil || len(rows) != 1 || rows[0].Trade != want {
				t.Fatal(tc.code, category, rows, err)
			}
		}
	}
}

func TestExBarAmount(t *testing.T) {
	for _, tc := range []struct {
		market byte
		code   string
		bits   uint32
		want   float64
	}{
		{31, "00700", math.Float32bits(1.25), 1.25},
		{27, "HSI", math.Float32bits(1.25), 1_250_000},
		{62, "000300", math.Float32bits(1.25), 1_250_000},
		{47, "IF2612", math.MaxUint32, 0},
	} {
		page := make([]byte, 20+32)
		page[0], page[18] = tc.market, 1
		copy(page[1:10], tc.code)
		binary.LittleEndian.PutUint16(page[20:], (2026-2004)*2048+1211)
		binary.LittleEndian.PutUint16(page[22:], 571)
		binary.LittleEndian.PutUint32(page[40:], tc.bits)
		rows, err := MEx.DecodeBars(page, ExBarsCache{Category: TypeKlineMinute2})
		if err != nil || len(rows) != 1 || rows[0].Amount != tc.want || rows[0].Position != tc.bits {
			t.Fatal(tc.code, rows, err)
		}
		window := make([]byte, 14+32)
		copy(window[:10], page[:10])
		copy(window[12:], page[18:])
		ranged, err := MEx.DecodeBarsRange(window)
		if err != nil || len(ranged) != 1 || ranged[0].Amount != tc.want || ranged[0].Position != tc.bits {
			t.Fatal(tc.code, ranged, err)
		}
	}
}
