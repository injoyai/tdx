package protocol

import (
	"fmt"
	"io"
	"strings"
)

type QuotesResp []*Quote

func (qs QuotesResp) String() string {
	ls := []string(nil)
	for _, v := range qs {
		ls = append(ls, v.String())
	}
	return strings.Join(ls, "\n")
}

type Quote struct {
	Exchange   Exchange // 市场
	Code       string   // 股票代码 6个ascii字符串
	Active1    uint16   // 活跃度
	Kline      *Kline   // 报价快照的量价摘要，Time 保持零值
	ServerTime string   // Reserved0 的十进制字符串，不作为报价时间戳
	Reserved0  int      // 报文原值
	Reserved1  int      // 保留 这个等于 负的收盘价格?
	Intuition  int64    // 现量（东财的盘口-现量）现在成交量
	InsideDish int64    // 内盘（东财的盘口-内盘）（和东财对不上）
	OuterDisc  int64    // 外盘（东财的盘口-外盘）（和东财对不上）

	Reserved2 int         // 保留，未知
	Reserved3 int         // 保留，未知,基金的昨收净值?
	BuyLevel  PriceLevels // 5档买盘(买1-5)
	SellLevel PriceLevels // 5档卖盘(卖1-5)

	Reserved4 uint16  // 保留，未知
	Reserved5 int     // 保留，未知
	Reserved6 int     // 保留，未知
	Reserved7 int     // 保留，未知
	Reserved8 int     // 保留，未知
	Reserved9 uint16  // 保留，未知
	Rate      float64 // 涨速，好像都是0
	Active2   uint16  // 活跃度
}

func (q *Quote) String() string {
	return fmt.Sprintf(`%s.%s
%s
现量：%s,  内盘：%s, 外盘：%s
%s%s
`,
		q.Exchange.String(), q.Code, q.Kline,
		Int64UnitString(q.Intuition),
		Int64UnitString(q.InsideDish), Int64UnitString(q.OuterDisc),
		q.SellLevel.String(), q.BuyLevel.String(),
	)
}

type quote struct{}

func (q quote) Frame(codes ...string) (*Frame, error) {
	instruments := make([]Instrument, 0, len(codes))
	for _, input := range codes {
		exchange, code, err := DecodeCode(input)
		if err != nil {
			return nil, err
		}
		instruments = append(instruments, Instrument{Exchange: exchange, Code: code})
	}
	return q.FrameInstruments(instruments)
}

// FrameInstruments encodes an already resolved 7709 quote batch.
func (quote) FrameInstruments(instruments []Instrument) (*Frame, error) {
	if len(instruments) > (65535-12)/7 {
		return nil, fmt.Errorf("标准报价请求超过协议 uint16 帧长上限")
	}
	f := &Frame{
		Control: Control01,
		Type:    TypeQuote,
		Data:    []byte{0x05, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
	}
	f.Data = append(f.Data, Bytes(uint16(len(instruments)))...)
	for _, i := range instruments {
		if len(i.Code) != 6 {
			return nil, fmt.Errorf("标准报价代码 %q 须为 6 字节", i.Code)
		}
		f.Data = append(f.Data, i.Exchange.Uint8())
		f.Data = append(f.Data, i.Code...)
	}
	return f, nil
}

/*
Decode
0136
0200  数量
00  交易所
303030303031 股票代码
320b 活跃度？
b212 昨天收盘价1186
4c
56
10
59
87e6d10cf212b78fa801ae01293dc54e8bd740acb8670086ca1e0001af36ba0c4102b467b6054203a68a0184094304891992114405862685108d0100000000e8ff320b

01 深圳交易所
363030303038 股票代码
5909
8005
46
45
02
46
8defd10c 服务时间
c005bed2668e05be15804d8ba12cb3b13a0083c3034100badc029d014201bc990384f70443029da503b7af074403a6e501b9db044504a6e2028dd5048d050000000000005909
*/
// Decode 解码报价，畸形数据返回错误。
func (quote) Decode(bs []byte) (QuotesResp, error) {
	d := wireDecoder{bs: bs}
	d.take(2) // 响应前缀
	number := d.uint16()
	if d.err != nil {
		return nil, d.err
	}
	resp := QuotesResp{}
	if int(number) > len(d.bs)/56 {
		return nil, io.ErrUnexpectedEOF
	}
	if number > 0 {
		resp = make(QuotesResp, 0, number)
	}
	for i := uint16(0); i < number; i++ {
		prefix := d.take(9)
		if d.err != nil {
			return nil, fmt.Errorf("报价记录 %d: %w", i, d.err)
		}
		sec := &Quote{
			Exchange: Exchange(prefix[0]),
			Code:     string(GBKToUTF8(prefix[1:7])),
			Active1:  Uint16(prefix[7:9]),
		}
		closePrice := int64(d.number())
		sec.Kline = &Kline{
			Close: float64(closePrice) / 100,
			Last:  float64(closePrice+int64(d.number())) / 100,
			Open:  float64(closePrice+int64(d.number())) / 100,
			High:  float64(closePrice+int64(d.number())) / 100,
			Low:   float64(closePrice+int64(d.number())) / 100,
		}
		sec.Reserved0 = d.number()
		sec.ServerTime = fmt.Sprintf("%d", sec.Reserved0)
		sec.Reserved1 = d.number()
		info, ok := (Instrument{Exchange: sec.Exchange, Code: sec.Code}).Rules()
		if !ok || info.Protocol != ProtocolStandard {
			return nil, fmt.Errorf("报价记录 %d 缺少市场规则", i)
		}
		scale := KlineInfo{VolumeScale: info.Quote.VolumeScale}
		quantity := func() int64 {
			raw := d.number()
			if d.err != nil || !info.Quote.Fields.Volume {
				return 0
			}
			var n int64
			n, d.err = scale.ToStorageVolume(int64(raw))
			return n
		}
		sec.Kline.Volume = quantity()
		sec.Intuition = quantity()
		sec.Kline.Amount = float32Value(d.uint32())
		sec.InsideDish = quantity()
		sec.OuterDisc = quantity()
		sec.Reserved2 = d.number()
		sec.Reserved3 = d.number()
		if info.Quote.NoDepth {
			info.Quote.Fields.Volume = false
		}
		for level := 0; level < 5; level++ {
			buyPrice := float64(closePrice+int64(d.number())) / 100
			sellPrice := float64(closePrice+int64(d.number())) / 100
			sec.BuyLevel[level] = PriceLevel{Buy: true, Price: buyPrice, Number: quantity()}
			sec.SellLevel[level] = PriceLevel{Price: sellPrice, Number: quantity()}
		}
		sec.Reserved4 = d.uint16()
		sec.Reserved5 = d.number()
		sec.Reserved6 = d.number()
		sec.Reserved7 = d.number()
		sec.Reserved8 = d.number()
		sec.Reserved9 = d.uint16()
		sec.Rate = float64(sec.Reserved9) / 100
		sec.Active2 = d.uint16()
		if d.err != nil {
			return nil, fmt.Errorf("报价记录 %d: %w", i, d.err)
		}
		if !isFinite(sec.Kline.Amount) {
			return nil, fmt.Errorf("报价记录 %d 的成交额无效: %v", i, sec.Kline.Amount)
		}
		resp = append(resp, sec)
	}
	return resp, nil
}
