package protocol

import (
	"errors"
	"io"

	"github.com/injoyai/conv"
)

type historyMinute struct{}

// MinuteCache 提供分时钟面和数量规则。未指定规则时按标准股票处理。
type MinuteCache struct {
	Session TradingSession
	Rule    *TickRule
}

func minuteRule(cache []MinuteCache) TickRule {
	if len(cache) > 0 && cache[0].Rule != nil {
		return *cache[0].Rule
	}
	return StockRules().TimeShare
}

func (m historyMinute) Frame(date, code string) (*Frame, error) {
	exchange, number, err := DecodeCode(code)
	if err != nil {
		return nil, err
	}
	return m.FrameInstrument(date, Instrument{Exchange: exchange, Code: number}), nil
}

// FrameInstrument 使用已解析的标准证券和 YYYYMMDD 日期构造历史分时请求。
func (historyMinute) FrameInstrument(date string, i Instrument) *Frame {
	data := Bytes(conv.Uint32(date))
	data = append(data, i.Exchange.Uint8())
	data = append(data, i.Code...)
	return &Frame{
		Control: Control01,
		Type:    TypeHistoryMinute,
		Data:    data,
	}
}

func (historyMinute) Decode(bs []byte, cache ...MinuteCache) (*MinuteResp, error) {

	if len(bs) < 6 {
		return nil, errors.New("数据长度不足")
	}

	session := DomesticSession
	if len(cache) > 0 {
		session = cache[0].Session
	}

	resp := &MinuteResp{
		Count: Uint16(bs[:2]),
	}

	//2-4字节是啥?
	d := wireDecoder{bs: bs[6:]}
	if int(resp.Count) > len(d.bs)/3 {
		return nil, io.ErrUnexpectedEOF
	}
	if resp.Count > 0 {
		resp.List = make([]PriceNumber, 0, resp.Count)
	}

	rule := minuteRule(cache)
	var lastPrice int64
	for i := uint16(0); i < resp.Count; i++ {
		price := int64(d.number())
		d.number() // 未知字段
		lastPrice += price
		number := d.number()
		if d.err != nil {
			return nil, d.err
		}

		clock, err := session.HourMinute(int(i))
		if err != nil {
			return nil, err
		}
		k := PriceNumber{Time: clock, Price: float64(lastPrice) / 100}
		if err := k.setVolume(number, rule); err != nil {
			return nil, err
		}
		resp.List = append(resp.List, k)
	}
	return resp, nil
}
