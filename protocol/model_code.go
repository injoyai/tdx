package protocol

import (
	"errors"
	"fmt"
	"io"
)

type CodeResp struct {
	Count uint16
	List  []*Code
}

type Code struct {
	Name      string  //股票名称
	Code      string  //股票代码
	Multiple  uint16  //倍数,基本是0x64=100
	Decimal   int8    //小数点,基本是2
	LastPrice float64 // 来源代码表的昨收参考值，指数为点；个股无效，其他品种语义待确认
}

func (c *Code) String() string {
	return fmt.Sprintf("%s(%s)", c.Code, c.Name)
}

type code struct{}

func (code) Frame(exchange Exchange, start uint16) *Frame {
	return &Frame{
		Control: Control01,
		Type:    TypeCode,
		Data:    []byte{exchange.Uint8(), 0x0, uint8(start), uint8(start >> 8)},
	}
}

func (code) Decode(bs []byte) (*CodeResp, error) {

	if len(bs) < 2 {
		return nil, errors.New("数据长度不足")
	}

	resp := &CodeResp{
		Count: Uint16(bs[:2]),
	}
	bs = bs[2:]
	if len(bs) < int(resp.Count)*29 {
		return nil, io.ErrUnexpectedEOF
	}
	if resp.Count > 0 {
		resp.List = make([]*Code, 0, resp.Count)
	}

	for i := uint16(0); i < resp.Count; i++ {
		sec := &Code{
			Code:      string(bs[:6]),
			Multiple:  Uint16(bs[6:8]),
			Name:      string(GBKToUTF8(bs[8:16])),
			Decimal:   int8(bs[20]),
			LastPrice: float32Value(Uint32(bs[21:25])),
		}
		if !isFinite(sec.LastPrice) {
			return nil, fmt.Errorf("证券列表记录 %d 的 LastPrice 无效: %v", i, sec.LastPrice)
		}
		bs = bs[29:]
		resp.List = append(resp.List, sec)
	}

	return resp, nil

}
