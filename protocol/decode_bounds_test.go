package protocol

import (
	"encoding/binary"
	"encoding/hex"
	"strconv"
	"strings"
	"testing"
)

func TestCheckedDecodersRejectTruncatedRecords(t *testing.T) {
	code := make([]byte, 31)
	binary.LittleEndian.PutUint16(code, 1)
	copy(code[2:], "600000")
	code[22] = 2
	kline := make([]byte, 18)
	binary.LittleEndian.PutUint16(kline, 1)
	binary.LittleEndian.PutUint32(kline[2:], 20250102)
	copy(kline[6:], []byte{10, 2, 4, 0x41})
	index := append(append([]byte(nil), kline...), 3, 0, 5, 0)
	quote := make([]byte, 60)
	binary.LittleEndian.PutUint16(quote[2:], 1)
	quote[4] = ExchangeSH.Uint8()
	copy(quote[5:], "600000")
	quote[13] = 10
	for _, tc := range []struct {
		name   string
		data   []byte
		decode func([]byte) error
	}{
		{"codes", code, func(b []byte) error { _, err := MCode.Decode(b); return err }},
		{"klines", kline, func(b []byte) error { _, err := MKline.Decode(b, KlineCache{Type: TypeKlineDay}); return err }},
		{"index", index, func(b []byte) error {
			_, err := MKline.Decode(b, KlineCache{Type: TypeKlineDay, Kind: KindIndex})
			return err
		}},
		{"quotes", quote, func(b []byte) error { _, err := MQuote.Decode(b); return err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.decode(tc.data); err != nil {
				t.Fatal("valid record:", err)
			}
			for n := 0; n < len(tc.data); n++ {
				if err := tc.decode(tc.data[:n]); err == nil {
					t.Fatalf("accepted truncated record at byte %d", n)
				}
			}
		})
	}
	bars, _ := MKline.Decode(index, KlineCache{Type: TypeKlineDay, Kind: KindIndex})
	b := bars.List[0]
	if b.Open != 0.01 || b.Close != 0.012 || b.High != 0.014 || b.Low != 0.009 || b.UpCount != 3 || b.DownCount != 5 {
		t.Fatalf("index fields changed: %+v", b)
	}
	q, _ := MQuote.Decode(quote)
	if len(q) != 1 || q[0].Code != "600000" || q[0].Kline.Close != 0.1 || q[0].BuyLevel[0].Price != 0.1 {
		t.Fatalf("quote fields changed: %+v", q)
	}
	// A valid first record must not mask a truncated second record.
	binary.LittleEndian.PutUint16(quote[2:], 2)
	if got, err := MQuote.Decode(quote); err == nil || got != nil {
		t.Fatal("partial response accepted", got, err)
	}
}

func TestCheckedDecodersRejectInvalidIntegers(t *testing.T) {
	for _, bad := range [][]byte{{0x80}, {0x80, 0x80, 0x80, 0x80, 0x10}, {0x80, 0x80, 0x80, 0x80, 0x80, 0}} {
		kline := append([]byte{1, 0, 0, 0, 0, 0}, bad...)
		if _, err := MKline.Decode(kline, KlineCache{Type: TypeKlineDay}); err == nil {
			t.Fatalf("accepted malformed Kline integer %x", bad)
		}
		quote := append(make([]byte, 13), bad...)
		quote[2] = 1
		if _, err := MQuote.Decode(quote); err == nil {
			t.Fatalf("accepted malformed quote integer %x", bad)
		}
	}
}

func TestMetadataDecodersRejectTruncatedRecords(t *testing.T) {
	minute := []byte{1, 0, 0, 0, 0, 0, 10, 0, 5}
	gbbq := make([]byte, 11+29)
	gbbq[0] = 1
	copy(gbbq[3:9], "000001")
	gbbq[9] = 1
	copy(gbbq[11:18], gbbq[2:9])
	binary.LittleEndian.PutUint32(gbbq[19:23], 20261012)
	gbbq[23] = 1
	cat := make([]byte, 2+152)
	cat[0] = 1
	content := f10Response([]byte("abc"))
	for _, tc := range []struct {
		name   string
		data   []byte
		decode func([]byte) error
	}{
		{"minute", minute, func(b []byte) error { _, err := MMinute.Decode(b); return err }},
		{"history minute", minute, func(b []byte) error { _, err := MHistoryMinute.Decode(b); return err }},
		{"gbbq", gbbq, func(b []byte) error { _, err := MGbbq.Decode(b); return err }},
		{"F10 category", cat, func(b []byte) error { _, err := MF10Category.Decode(b); return err }},
		{"F10 content", content, func(b []byte) error {
			_, err := MF10.Decode(b, &F10Cache{
				Instrument: Instrument{Exchange: ExchangeSZ, Code: "000001"},
				Category:   F10Entry{Name: "公司报道", Length: 3},
			})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.decode(tc.data); err != nil {
				t.Fatal("valid response:", err)
			}
			for n := 0; n < len(tc.data); n++ {
				if err := tc.decode(tc.data[:n]); err == nil {
					t.Fatalf("accepted truncation at byte %d", n)
				}
			}
		})
	}
	history, err := MHistoryMinute.Decode(minute)
	if err != nil || history.Count != 1 || history.List[0].Price != 0.1 || history.List[0].Number != 500 || history.List[0].Time != "09:31" {
		t.Fatal("valid minute fields changed", history, err)
	}
	for _, bad := range [][]byte{{0x80}, {0x80, 0x80, 0x80, 0x80, 0x10}} {
		b := append([]byte{1, 0, 0, 0, 0, 0}, bad...)
		if _, err := MMinute.Decode(b); err == nil {
			t.Fatal("accepted invalid minute integer", bad)
		}
		if _, err := MHistoryMinute.Decode(b); err == nil {
			t.Fatal("accepted invalid history integer", bad)
		}
	}
	if cats, err := MF10Category.Decode([]byte{0, 0}); err != nil || len(cats) != 0 {
		t.Fatal("valid empty directory", cats, err)
	}
	if f, err := MF10.Decode(content, nil); err == nil || f != nil {
		t.Fatal("accepted F10 content without a cache", f, err)
	}
}

func TestCheckedQuoteCapturedSample(t *testing.T) {
	data, err := hex.DecodeString("0136020000303030303031320bb2124c56105987e6d10cf212b78fa801ae01293dc54e8bd740acb8670086ca1e0001af36ba0c4102b467b6054203a68a0184094304891992114405862685108d0100000000e8ff320b0136303030333859098005464502468defd10cc005bed2668e05be15804d8ba12cb3b13a0083c3034100badc029d014201bc990384f70443029da503b7af074403a6e501b9db044504a6e2028dd5048d050000000000005909")
	if err != nil {
		t.Fatal(err)
	}
	quotes, err := MQuote.Decode(data)
	if err != nil || len(quotes) != 2 {
		t.Fatal("captured quote decoding", len(quotes), err)
	}
	if quotes[0].Code != "000001" || quotes[1].Code != "600038" || quotes[0].Kline.Close != 12.02 || quotes[1].Kline.Close != 3.2 {
		t.Fatal("quote record boundaries or prices changed", quotes)
	}
	for i, raw := range []int{13252999, 13253581} {
		q := quotes[i]
		if q.Reserved0 != raw || q.ServerTime != strconv.Itoa(raw) {
			t.Errorf("quote %d: raw field %d, ServerTime %q", i, q.Reserved0, q.ServerTime)
		}
		if !q.Kline.Time.IsZero() || !strings.Contains(q.String(), "\n昨收盘：") {
			t.Errorf("quote %d: unexpected timestamp %v in %s", i, q.Kline.Time, q)
		}
	}
	for n := 0; n < len(data); n++ {
		if _, err := MQuote.Decode(data[:n]); err == nil {
			t.Fatalf("accepted captured quote truncated at byte %d", n)
		}
	}
}
