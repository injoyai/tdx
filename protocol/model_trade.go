package protocol

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/injoyai/conv"
)

type TradeResp struct {
	Count uint16
	List  Trades
}

// Trade 标准分笔成交。实时与历史报文都只提供日内分钟数。
type Trade struct {
	Time   string  // HH:MM，不含交易日期和时区
	Price  float64 // 成交价，元（指数为点）
	Volume int     // 原始量槽位，股票每手百股、可转债每手十张，标准指数为百元
	Status int     //0是买，1是卖，2中性/汇总 中途也可能出现2,例20241115(sz.000001)的14:56
	Number int     //单数,历史数据该字段无效
}

func (t *Trade) String() string {
	return fmt.Sprintf("%s \t%-6g \t%-6g \t%-6d(手) \t%-4d(单) \t%-4s",
		t.Time, t.Price, t.Amount(), t.Volume, t.Number, t.StatusString())
}

// Amount 按股票每手百股计算成交额（元）。其他品种应使用统一 Client 的量额口径。
func (t *Trade) Amount() float64 {
	return t.Price * float64(ToShares(int64(t.Volume)))
}

func (t *Trade) StatusString() string {
	switch t.Status {
	case 0:
		return "买入"
	case 1:
		return "卖出"
	default:
		return ""
	}
}

// AvgVolume 平均每单成交量
func (t *Trade) AvgVolume() float64 {
	return float64(t.Volume) / float64(t.Number)
}

// AvgAmount 返回平均每单成交额，单位为元。
func (t *Trade) AvgAmount() float64 {
	return t.AvgVolume() * t.Price * SharesPerLot
}

// IsBuy 是否是买单
func (t *Trade) IsBuy() bool {
	return t.Status == 0
}

// IsSell 是否是卖单
func (t *Trade) IsSell() bool {
	return t.Status == 1
}

type trade struct{}

func (trade) Frame(code string, start, count uint16) (*Frame, error) {
	exchange, number, err := DecodeCode(code)
	if err != nil {
		return nil, err
	}

	codeBs := []byte(number)
	codeBs = append(codeBs, Bytes(start)...)
	codeBs = append(codeBs, Bytes(count)...)
	return &Frame{
		Control: Control01,
		Type:    TypeTrade,
		Data:    append([]byte{exchange.Uint8(), 0x0}, codeBs...),
	}, nil
}

func (trade) Decode(bs []byte, c TradeCache) (*TradeResp, error) {

	if len(bs) < 2 {
		return nil, errors.New("数据长度不足")
	}

	return decodeTrades(bs[2:], Uint16(bs[:2]), c, false)
}

func decodeTrades(bs []byte, count uint16, c TradeCache, historical bool) (*TradeResp, error) {
	resp := &TradeResp{Count: count}
	fields := 5
	if historical {
		fields = 4
	}
	if int(count) > len(bs)/(2+fields) {
		return nil, io.ErrUnexpectedEOF
	}
	if count == 0 {
		return resp, nil
	}
	resp.List = make(Trades, 0, count)
	divisor := standardMarketInfo(c.Code).Trade.PriceDivisor
	var lastPrice int64
	for i := uint16(0); i < resp.Count; i++ {
		if len(bs) < 2 {
			return nil, fmt.Errorf("成交记录 %d: 时间数据不足", i)
		}
		clock := int(Uint16(bs[:2]))
		if clock >= 24*60 {
			return nil, fmt.Errorf("成交记录 %d: 无效时间 %d", i, clock)
		}
		bs = bs[2:]
		var values [5]int
		var err error
		for field := 0; field < fields; field++ {
			bs, values[field], err = cutIntChecked(bs)
			if err != nil {
				return nil, fmt.Errorf("成交记录 %d 字段 %d: %w", i, field, err)
			}
		}
		lastPrice += int64(values[0]) // 先累计线上整数分，再换算为元。
		mt := &Trade{
			Time:   fmt.Sprintf("%02d:%02d", clock/60, clock%60),
			Price:  float64(lastPrice) / 100 / divisor,
			Volume: values[1],
			Status: values[2],
		}
		if !historical {
			mt.Number = values[2]
			mt.Status = values[3]
		}
		resp.List = append(resp.List, mt)
	}

	return resp, nil
}

type Trades []*Trade

// SideVolumes 返回主动卖出和主动买入的股数，沿用原 Status 分类口径。
func (ts Trades) SideVolumes() (sell int64, buy int64) {
	for _, v := range ts {
		switch v.Status {
		case 0: //买
			buy += ToShares(int64(v.Volume))
		case 1: //卖
			sell += ToShares(int64(v.Volume))
		}
	}
	return
}

// Kline 合并分时成交为一根 K 线；last 与分笔价格同单位（元/指数点），成交额为元。
func (ts Trades) Kline(t time.Time, last float64) *Kline {
	k := &Kline{
		Time:  t,
		Last:  last,
		Open:  last,
		High:  last,
		Low:   last,
		Close: last,
	}
	first := 0
	for _, v := range ts {
		if v.Price <= 0 {
			continue
		}
		switch first {
		case 0:
			k.Open = v.Price
			k.High = v.Price
			k.Low = v.Price
			k.Close = v.Price
		default:
			k.High = conv.Select(k.High < v.Price, v.Price, k.High)
			k.Low = conv.Select(k.Low > v.Price, v.Price, k.Low)
		}
		k.Close = v.Price
		k.Volume += int64(v.Volume)
		k.Order += v.Number
		k.Amount += v.Amount()
		first++
	}
	return k
}

// Klines 将同一交易日的分笔合成沪深 241 根分钟线，date 为 YYYYMMDD。
// 同分钟按输入顺序计算开收盘。盘后成交不参与合成，无盘中记录时返回空切片。
// 首笔有效成交前空分钟四价为零，之后沿用上根收盘。成交额按每手百股计算。
func (ts Trades) Klines(date string) (Klines, error) {
	day, err := parseTradeDay(date)
	if err != nil {
		return nil, err
	}
	groups := make(map[int]Trades)
	for i, v := range ts {
		if v == nil {
			return nil, fmt.Errorf("第 %d 条分笔为空", i+1)
		}
		at, err := time.Parse("15:04", v.Time)
		if err != nil || len(v.Time) != len("15:04") {
			return nil, fmt.Errorf("第 %d 条分笔时间无效 %q", i+1, v.Time)
		}
		m := minutes(at)
		if m > 15*60 {
			continue
		}
		// 竞价归入 09:30，连续交易归入下一分钟，午休和收盘边界不向后跨。
		end := min(max(m+1, 9*60+30), 15*60)
		if end > 11*60+30 && end <= 13*60 {
			end = 11*60 + 30
		}
		groups[end] = append(groups[end], v)
	}
	if len(groups) == 0 {
		return Klines{}, nil
	}
	out := make(Klines, 0, len(minutes241))
	var last float64
	for _, m := range minutes241 {
		k := groups[m].Kline(day.Add(time.Duration(m)*time.Minute), last)
		last = k.Close
		out = append(out, k)
	}
	return out, nil
}

type TradeCache struct {
	Code string // 用于确定价格倍率
}
