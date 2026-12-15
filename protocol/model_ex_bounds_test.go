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
		decode func([]byte) ([]ExMinuteTick, error)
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
				t.Errorf("header %d accepted minute %d", tc.header, minute)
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
		{"futures list", 2, 300, []int{32, 52, 72}, []int{44, 64, 68}, func(b []byte) error { _, err := MEx.DecodeQuoteList(b, ExQuoteListCache{Category: 3}); return err }},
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
	rows, err = MEx.DecodeHistTrade(b, ExTradeCache{Market: 48})
	if err != nil || len(rows) != 1 || rows[0].Direction != -1 || rows[0].NatureName != "S" {
		t.Fatal("raw HK market", rows, err)
	}
	rows, err = MEx.DecodeTrade(b, ExTradeCache{Market: ExchangeCFFO.Uint8()})
	if err != nil || len(rows) != 1 || rows[0].Direction != 1 || rows[0].NatureName != "多换" {
		t.Fatal("raw futures market", rows, err)
	}
}
