package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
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
	Volume int64   // 股、份或张，标准指数为 0
	Amount float64 // 成交额（元），优先取报文金额，量价齐全时可估算，缺失时为 0
	Status int     // 0是买，1是卖，2中性/汇总 中途也可能出现2,例20241115(sz.000001)的14:56
	Number int     // 单数,历史数据该字段无效
}

func (t *Trade) String() string {
	return fmt.Sprintf("%s \t%-6g \t成交量:%d \t成交额:%g \t%-4d(单) \t%-4s",
		t.Time, t.Price, t.Volume, t.Amount, t.Number, t.StatusString())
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

// AvgVolume 返回每单平均股数、份数或张数。单数不可用（Number <= 0）时返回 0。
func (t *Trade) AvgVolume() float64 {
	if t.Number <= 0 {
		return 0
	}
	return float64(t.Volume) / float64(t.Number)
}

// AvgAmount 返回平均每单成交额（元）。单数不可用时返回 0。
func (t *Trade) AvgAmount() float64 {
	if t.Number <= 0 {
		return 0
	}
	return t.Amount / float64(t.Number)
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

func (m trade) Frame(code string, start, count uint16) (*Frame, error) {
	exchange, number, err := DecodeCode(code)
	if err != nil {
		return nil, err
	}
	return m.FrameInstrument(Instrument{Exchange: exchange, Code: number}, start, count), nil
}

// FrameInstrument 使用已解析的标准证券构造实时分笔请求。
func (trade) FrameInstrument(i Instrument, start, count uint16) *Frame {
	return &Frame{Control: Control01, Type: TypeTrade, Data: appendTradePage(nil, i, start, count)}
}

func appendTradePage(data []byte, i Instrument, start, count uint16) []byte {
	data = append(data, i.Exchange.Uint8(), 0)
	data = append(data, i.Code...)
	data = binary.LittleEndian.AppendUint16(data, start)
	return binary.LittleEndian.AppendUint16(data, count)
}

func (trade) Decode(bs []byte, c TradeCache) (*TradeResp, error) {
	return decodeTrades(bs, false, c.Code, nil)
}

// DecodeTradePage 按已解析的标准分笔规则解码一页响应，historical 区分历史和实时布局。
func DecodeTradePage(bs []byte, historical bool, rule TickRule) (*TradeResp, error) {
	return decodeTrades(bs, historical, "", &rule)
}

func decodeTrades(bs []byte, historical bool, code string, rule *TickRule) (*TradeResp, error) {
	header, fields := 2, 5
	if historical {
		header, fields = 6, 4
	}
	if len(bs) < header {
		return nil, errors.New("数据长度不足")
	}
	count := Uint16(bs[:2])
	bs = bs[header:]
	resp := &TradeResp{Count: count}
	if int(count) > len(bs)/(2+fields) {
		return nil, io.ErrUnexpectedEOF
	}
	if count == 0 {
		return resp, nil
	}
	if rule == nil {
		i, err := ParseInstrument(code)
		if err != nil {
			return nil, err
		}
		info, ok := i.Rules()
		if !ok || info.Protocol != ProtocolStandard {
			return nil, fmt.Errorf("%s 缺少标准分笔规则", code)
		}
		rule = &info.Trade
	}
	validDivisor := rule.PriceDivisor > 0 && isFinite(rule.PriceDivisor)
	if rule.Fields.Price && !validDivisor {
		return nil, errors.New("分笔价格除数无效")
	}
	resp.List = make(Trades, 0, count)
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
			Status: values[2],
		}
		if validDivisor {
			mt.Price = float64(lastPrice) / 100 / rule.PriceDivisor
			if !isFinite(mt.Price) {
				return nil, fmt.Errorf("成交记录 %d: 分笔价格溢出", i)
			}
		}
		volume, amount, err := rule.VolumeAmount(int64(values[1]))
		if err != nil {
			return nil, fmt.Errorf("成交记录 %d: %w", i, err)
		}
		mt.Volume = volume
		if amount != nil {
			mt.Amount = *amount
		} else if rule.Fields.Price && rule.Fields.Volume {
			mt.Amount = mt.Price * float64(mt.Volume)
			if !isFinite(mt.Amount) {
				return nil, fmt.Errorf("成交记录 %d: 成交额溢出", i)
			}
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

// SideVolumes 返回主动卖出和主动买入的股数、份数或张数，沿用原 Status 分类口径。
func (ts Trades) SideVolumes() (sell int64, buy int64) {
	for _, v := range ts {
		switch v.Status {
		case 0: //买
			buy += v.Volume
		case 1: //卖
			sell += v.Volume
		}
	}
	return
}

// Kline 合成一根 K 线，跳过非正价的有量分笔，保留指数的报文金额。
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
			// 指数分笔的金额独立于点位，零点位也要保留报文金额。
			if v.Volume == 0 {
				k.Amount += v.Amount
			}
			continue
		}
		k.Volume += v.Volume
		k.Amount += v.Amount
		switch first {
		case 0:
			k.Open = v.Price
			k.High = v.Price
			k.Low = v.Price
		default:
			k.High = conv.Select(k.High < v.Price, v.Price, k.High)
			k.Low = conv.Select(k.Low > v.Price, v.Price, k.Low)
		}
		k.Close = v.Price
		k.Order += v.Number
		first++
	}
	k.noPrice = first == 0 && last == 0
	return k
}

func (t *Trade) minuteOfDay() (int, bool) {
	at, err := time.Parse("15:04", t.Time)
	return minutes(at), err == nil && len(t.Time) == len("15:04")
}

// Klines 将同一交易日的标准分笔合成沪深 241 根分钟线，date 为 YYYYMMDD。
// 同分钟按输入顺序计算开收盘。只计入 09:25～11:30 和 13:00～15:00，无盘中记录时返回空切片。
// 首笔有效成交前空分钟四价为零，之后沿用上根收盘。成交量为股、份或张。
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
		minute, ok := v.minuteOfDay()
		if !ok {
			return nil, fmt.Errorf("第 %d 条分笔时间无效 %q", i+1, v.Time)
		}
		if end, ok := DomesticSession.TradeMinute(minute); ok {
			groups[end] = append(groups[end], v)
		}
	}
	return minuteKlines(day, groups), nil
}

func minuteKlines(day time.Time, groups map[int]Trades) Klines {
	if len(groups) == 0 {
		return Klines{}
	}
	out := make(Klines, 0, len(minutes241))
	var last float64
	for _, m := range minutes241 {
		k := groups[m].Kline(day.Add(time.Duration(m)*time.Minute), last)
		last = k.Close
		out = append(out, k)
	}
	return out
}

type TradeCache struct {
	Code string // 用于确定价格和量额倍率
}

// CheckedMinutes 用标准历史分笔合成分钟，校验盘中量与日线业务量。返回的成交量与日线使用相同的最小单位。
func (trades Trades) CheckedMinutes(date string, dailyVolume int64, rules InstrumentRules) (Klines, error) {
	if !rules.Trade.Fields.Price || !rules.Trade.Fields.Volume ||
		!rules.IntradayFields.Volume || !rules.DayFields.Volume || rules.Day.VolumeScale <= 0 {
		return nil, errors.New("分笔补线缺少有效量价规则")
	}
	if len(trades) == 0 {
		return nil, errors.New("历史分笔为空，保留缺口")
	}
	groups := make(map[int]Trades)
	var totalVolume, sessionVolume int64
	for _, trade := range trades {
		if trade == nil {
			return nil, errors.New("历史分笔包含空记录")
		}
		minute, ok := trade.minuteOfDay()
		end, inSession := DomesticSession.TradeMinute(minute)
		if !ok || (!inSession && !DomesticSession.IsAfterHoursTrade(minute)) ||
			!(trade.Price > 0) || math.IsInf(trade.Price, 0) || trade.Volume < 0 || trade.Volume > math.MaxInt64-totalVolume || !isFinite(trade.Amount) {
			return nil, errors.New("历史分笔时间或量价无效")
		}
		totalVolume += trade.Volume
		if inSession {
			sessionVolume += trade.Volume
			groups[end] = append(groups[end], trade)
		}
	}
	if sessionVolume == 0 {
		return nil, errors.New("历史分笔没有有效成交量，保留缺口")
	}
	// 只有盘中分笔能进入 241 根。盘后量与缺少的盘中量可能恰好相抵，
	// 因此含盘后合计仅用于诊断。
	if !rules.MatchesDayVolume(sessionVolume, dailyVolume) {
		return nil, fmt.Errorf("盘中分笔成交量与日线不一致，盘中 %d，含盘后 %d，日线 %d", sessionVolume, totalVolume, dailyVolume)
	}
	day, err := parseTradeDay(date)
	if err != nil {
		return nil, err
	}
	// 分钟表已按时序排列，只需在同一根内按分笔时间稳定排序。
	for _, group := range groups {
		sort.SliceStable(group, func(i, j int) bool { return group[i].Time < group[j].Time })
	}
	ks := minuteKlines(day, groups)
	for _, k := range ks {
		if math.IsInf(k.Amount, 0) {
			return nil, fmt.Errorf("%s 成交额溢出", k.Time.Format("15:04"))
		}
	}
	return ks, nil
}
