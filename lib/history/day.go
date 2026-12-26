package history

import (
	"fmt"
	"io"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
)

// Day 是官网日线。查询返回的 Kline 和 Raw 恰有一个非空。
// Kline 使用原币报价，指数为点，回购为每百元年收益，成交量为股、份或张。
// 单位无法唯一确定时保留 Raw，交易日见 Raw.Date。
type Day struct {
	Code  string
	Kline *protocol.Kline
	Raw   *DayRecord
}

// GetDays 读取匹配的全部日线。全市场查询宜使用 WalkDays。
func (a *Archive) GetDays(q Query) ([]Day, error) {
	var result []Day
	err := a.WalkDays(q, func(_ string, rows []Day) error { result = append(result, rows...); return nil })
	if err != nil {
		return nil, err
	}
	return result, nil
}

// WalkDays 按证券遍历，每次只解压当前证券，回调返回错误时停止。
func (a *Archive) WalkDays(q Query, visit func(code string, rows []Day) error) error {
	q, err := a.query(Days, q)
	if err != nil {
		return err
	}
	for _, m := range a.entries {
		if q.Code != "" && q.Code != m.code {
			continue
		}
		if err = a.ctx.Err(); err != nil {
			return err
		}
		b, err := m.read()
		if err != nil {
			return err
		}
		rows, err := decodeDay(m.code, b, q)
		if err != nil {
			return fmt.Errorf("%s: %w", m.file.Name, err)
		}
		if err = a.ctx.Err(); err != nil {
			return err
		}
		if err = visit(m.code, rows); err != nil {
			return err
		}
	}
	return nil
}

// DecodeDay 解析官网日线包中单个证券的 .day 文件。代码来自文件名。
func DecodeDay(code string, data []byte) ([]Day, error) {
	return decodeDay(code, data, Query{})
}

func decodeDay(code string, b []byte, q Query) ([]Day, error) {
	i, err := instrument(code)
	if err != nil {
		return nil, err
	}
	code = i.String()
	u := dayUnit(i)
	if len(b)%recordSize != 0 {
		return nil, fmt.Errorf("日线长度 %d: %w", len(b), io.ErrUnexpectedEOF)
	}
	var rows []Day
	filter := q.From != "" || q.To != ""
	if !filter {
		rows = make([]Day, 0, len(b)/recordSize)
	}
	for pos := 0; pos < len(b); pos += recordSize {
		r, t, err := readRecord(b[pos : pos+recordSize])
		if err != nil {
			return nil, fmt.Errorf("日线记录 %d: %w", pos/recordSize, err)
		}
		if filter && !q.contains(t.Format(time.DateOnly)) {
			continue
		}
		d := Day{Code: code, Kline: u.kline(r, t)}
		if d.Kline == nil {
			raw := r
			d.Raw = &raw
		}
		rows = append(rows, d)
	}
	return rows, nil
}
