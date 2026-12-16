package protocol

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestStandardFiniteFields(t *testing.T) {
	code, quote, auction := make([]byte, 31), make([]byte, 60), make([]byte, 18)
	code[0], quote[2], auction[0] = 1, 1, 1
	copy(code[2:], "000001")
	copy(quote[5:], "000001")
	binary.LittleEndian.PutUint16(auction[2:], 9*60+15)
	for _, v := range []float64{12.5, math.NaN(), math.Inf(1), math.Inf(-1)} {
		bits := math.Float32bits(float32(v))
		binary.LittleEndian.PutUint32(code[23:], bits)
		binary.LittleEndian.PutUint32(quote[22:], bits)
		binary.LittleEndian.PutUint32(auction[4:], bits)
		c, ce := MCode.Decode(code)
		q, qe := MQuote.Decode(quote)
		a, ae := MCallAuction.Decode(auction)
		if v == 12.5 {
			if ce != nil || qe != nil || ae != nil || c.List[0].LastPrice != v || q[0].Kline.Amount != v || a.List[0].Price != v {
				t.Fatalf("valid fields: code=%v quote=%v auction=%v", ce, qe, ae)
			}
			continue
		}
		if ce == nil || c != nil || qe == nil || q != nil || ae == nil || a != nil {
			t.Errorf("%v: code=%v quote=%v auction=%v", v, ce, qe, ae)
		}
	}
}

func TestGbbqFiniteFields(t *testing.T) {
	data := make([]byte, 11+29)
	data[0], data[9] = 1, 1
	copy(data[3:], "000001")
	copy(data[11:], data[2:9])
	binary.LittleEndian.PutUint32(data[19:], 20261012)
	for _, category := range []byte{1, 5, 11, 12, 13, 14} {
		data[23] = category
		for i := range 4 {
			slot := data[24+i*4:]
			for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
				binary.LittleEndian.PutUint32(slot, math.Float32bits(float32(v)))
				g, err := MGbbq.Decode(data)
				used := category == 1 || category == 5 || i == 2 || (category >= 13 && i == 0)
				if used && (err == nil || g != nil) || !used && (err != nil || len(g.List) != 1) {
					t.Errorf("category=%d C%d=%v used=%t err=%v", category, i+1, v, used, err)
				}
			}
			binary.LittleEndian.PutUint32(slot, 0)
		}
	}
}
