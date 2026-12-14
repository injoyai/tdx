package protocol

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestFinanceDecode(t *testing.T) {
	body := make([]byte, 145)
	body[0] = 1
	body[2] = ExchangeSH.Uint8()
	copy(body[3:9], "113052")
	if got, err := MFinance.Decode(body); err == nil || got != nil {
		t.Fatal("decoded bond as company finance", got, err)
	}
	copy(body[3:9], "600519")
	if got, err := MFinance.Decode(body); err != nil || got == nil {
		t.Fatal(got, err)
	}
	for offset, value := range map[int]float64{9: math.Inf(1), 33: math.NaN(), 141: math.Inf(-1)} {
		binary.LittleEndian.PutUint32(body[offset:], math.Float32bits(float32(value)))
		if got, err := MFinance.Decode(body); err == nil || got != nil {
			t.Errorf("accepted %v at offset %d: %v, %v", value, offset, got, err)
		}
		clear(body[offset : offset+4])
	}
}
