package history

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
)

const recordSize = 32

// DayRecord 按文件顺序保留一条 .day 记录。Date 为 YYYYMMDD，其余字段不换算。
type DayRecord struct {
	Date                   uint32
	Open, High, Low, Close uint32
	Amount                 float32
	Volume, Reserved       uint32
}

// readRecord 只解码和校验一条完整记录，单位由文件规则决定。
func readRecord(b []byte) (DayRecord, time.Time, error) {
	le := binary.LittleEndian
	r := DayRecord{
		Date:     le.Uint32(b),
		Open:     le.Uint32(b[4:]),
		High:     le.Uint32(b[8:]),
		Low:      le.Uint32(b[12:]),
		Close:    le.Uint32(b[16:]),
		Amount:   math.Float32frombits(le.Uint32(b[20:])),
		Volume:   le.Uint32(b[24:]),
		Reserved: le.Uint32(b[28:]),
	}
	d := r.Date
	t := time.Date(int(d/10000), time.Month(d/100%100), int(d%100), 0, 0, 0, 0, protocol.Location())
	if t.Year() < 1 || t.Year() > 9999 || uint32(t.Year()*10000+int(t.Month())*100+t.Day()) != d {
		return DayRecord{}, time.Time{}, fmt.Errorf("无效日期 %d", d)
	}
	if math.IsNaN(float64(r.Amount)) || math.IsInf(float64(r.Amount), 0) {
		return DayRecord{}, time.Time{}, fmt.Errorf("成交额不是有限值: %g", r.Amount)
	}
	return r, t, nil
}
