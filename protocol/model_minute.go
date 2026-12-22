package protocol

import (
	"errors"
	"fmt"
	"io"
	"time"
)

type MinuteResp struct {
	Count uint16
	List  []PriceNumber
}

type PriceNumber struct {
	Time   string
	Price  float64  // 协议解码价，未应用统一分时的品种价格除数
	Number int64    // 股、份或张，标准指数为 0
	Amount *float64 // 报文提供的成交额（元）
}

func (p PriceNumber) String() string {
	if p.Amount != nil {
		return fmt.Sprintf("%s \t%-6g \t成交额:%g", p.Time, p.Price, *p.Amount)
	}
	return fmt.Sprintf("%s \t%-6g \t成交量:%d", p.Time, p.Price, p.Number)
}

func (p *PriceNumber) setVolume(raw int, rule TickRule) error {
	volume, amount, err := rule.VolumeAmount(int64(raw))
	if err != nil {
		return err
	}
	p.Number, p.Amount = volume, amount
	return nil
}

type minute struct{}

func (*minute) Frame(code string) (*Frame, error) {
	exchange, number, err := DecodeCode(code)
	if err != nil {
		return nil, err
	}
	codeBs := []byte(number)
	codeBs = append(codeBs, 0x0, 0x0, 0x0, 0x0)
	return &Frame{
		Control: Control01,
		Type:    TypeMinute,
		Data:    append([]byte{exchange.Uint8(), 0x0}, codeBs...),
	}, nil
}

// Decode 使用请求品种的分时规则。单独解码且省略缓存时按股票处理。
func (*minute) Decode(bs []byte, cache ...MinuteCache) (*MinuteResp, error) {

	if len(bs) < 6 {
		return nil, errors.New("数据长度不足")
	}

	resp := &MinuteResp{
		Count: Uint16(bs[:2]),
	}
	//2-6字节是啥?
	d := wireDecoder{bs: bs[6:]}
	if int(resp.Count) > len(d.bs)/3 {
		return nil, io.ErrUnexpectedEOF
	}
	if resp.Count > 0 {
		resp.List = make([]PriceNumber, 0, resp.Count)
	}

	rule := minuteRule(cache)
	t := time.Date(0, 0, 0, 9, 0, 0, 0, Location())
	for i := uint16(0); i < resp.Count; i++ {
		price := float64(d.number()) / 1000
		d.number() // 未知字段
		number := d.number()
		if d.err != nil {
			return nil, d.err
		}
		if i == 120 {
			t = t.Add(time.Hour * 2)
		}
		k := PriceNumber{Time: t.Add(time.Minute * time.Duration(i)).Format("15:04"), Price: price}
		if err := k.setVolume(number, rule); err != nil {
			return nil, err
		}
		resp.List = append(resp.List, k)
	}

	return resp, nil
}
