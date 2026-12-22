package protocol

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"

	"github.com/injoyai/tdx/v2/protocol/market"
)

// 扩展行情协议(TdxExHq)——期货/期权/港股/外汇/全球指数。
// 移植自 pytdx exhq 解析器。与标准行情共用传输层(0xB1CB7400 响应帧+zlib),
// 区别仅在请求帧头前缀为 0x01(标准为 0x0C),故复用 Frame{Prefix:0x01,...}。
const (
	TypeExSetup      uint16 = 0x2454 // 扩展行情握手(setup)
	TypeExMarkets    uint16 = 0x23F4 // 市场代码表
	TypeExCount      uint16 = 0x23F0 // 品种数量
	TypeExInstrument uint16 = 0x23F5 // 品种(代码)列表
	TypeExQuote      uint16 = 0x23FA // 单品种五档行情
	TypeExQuoteList  uint16 = 0x2400 // 批量行情列表
	TypeExBars       uint16 = 0x23FF // K线
	TypeExMinute     uint16 = 0x240B // 当日分时
	TypeExHistMinute uint16 = 0x240C // 历史分时
	TypeExTrade      uint16 = 0x23FC // 分笔成交
	TypeExHistTrade  uint16 = 0x2406 // 历史分笔成交
	TypeExBarsRange  uint16 = 0x240D // 历史K线区间
)

const exPrefix byte = 0x01

// ---- 结果结构 ----

// ExMarket 扩展市场。
type ExMarket struct {
	Market    uint16
	Category  uint8
	Name      string
	ShortName string
}

// ExInstrument 扩展品种(代码表项)。
type ExInstrument struct {
	Category uint8
	Market   uint8
	Code     string
	Name     string
	Desc     string
}

// ExQuote 扩展单品种五档行情。未匹配市场规则时数量保留报文值。
type ExQuote struct {
	Market    uint8
	Code      string
	PreClose  float64    // 昨收/昨结，原始浮点值，原币种/报价单位
	Open      float64    // 开盘价，原始浮点值，原币种/报价单位
	High      float64    // 最高价，原始浮点值，原币种/报价单位
	Low       float64    // 最低价，原始浮点值，原币种/报价单位
	Price     float64    // 最新价，原币种/报价单位
	KaiCang   uint32     // 开仓
	ZongLiang int64      // 总量
	XianLiang int64      // 现量
	NeiPan    int64      // 内盘
	WaiPan    int64      // 外盘
	ChiCang   uint32     // 持仓
	Bid       [5]float64 // 买一至买五价格，原币种/报价单位
	BidVol    [5]int64
	Ask       [5]float64 // 卖一至卖五价格，原币种/报价单位
	AskVol    [5]int64
}

// ExKline 扩展K线一根。
type ExKline struct {
	Datetime string
	Open     float64 // 开盘价，原始浮点值，原币种/报价单位
	High     float64 // 最高价，原始浮点值，原币种/报价单位
	Low      float64 // 最低价，原始浮点值，原币种/报价单位
	Close    float64 // 收盘价/该周期最新价，原始浮点值，原币种/报价单位
	Position uint32  // 原始整数值，期货为持仓
	Trade    int64   // 按品种换算为股、份或张，未匹配市场规则时保留报文值
	Price    float64 // 结算价，原币种/报价单位
	Amount   float64 // 原币种成交额，规则未声明金额时为 0
}

// ExMinuteTick 扩展分时一笔。未匹配市场规则时 Volume 为报文值。
// Hour*60+Minute 保留源分钟编号，跨午夜后 Hour 可大于 23。
type ExMinuteTick struct {
	Hour         int
	Minute       int
	Price        float64 // 分时价格，原币种/报价单位
	AvgPrice     float64 // 分时均价，原币种/报价单位
	Volume       int64
	Amount       *float64
	OpenInterest uint32
}

// ExTradeTick 扩展分笔成交一笔。未匹配市场规则时 Volume 为报文值。
type ExTradeTick struct {
	Hour       int
	Minute     int
	Second     int    // 由市场的分笔编码决定，无秒数时为 0
	Price      uint32 // 原始整数价格，尺度未确认；不可直接当作元值或自行除以100/1000
	Volume     int64
	Amount     *float64
	ZengCang   int32  // 增仓
	Nature     uint16 // 原始成交标记
	NatureName string
	Direction  int // 1买 -1卖 0中性
}

// ExRangeKline 扩展历史K线区间一根。
type ExRangeKline struct {
	Datetime        string
	Open            float64 // 开盘价，原始浮点值，原币种/报价单位
	High            float64 // 最高价，原始浮点值，原币种/报价单位
	Low             float64 // 最低价，原始浮点值，原币种/报价单位
	Close           float64 // 收盘价/该周期最新价，原始浮点值，原币种/报价单位
	Position        uint32  // 原始整数值，期货为持仓
	Trade           int64   // 按品种换算为股、份或张，未匹配市场规则时保留报文值
	SettlementPrice float64 // 结算价，原币种/报价单位
	Amount          float64 // 原币种成交额，规则未声明金额时为 0
}

// QuoteListItem 批量行情列表项(期货 category=3 / 港股 category=2)。未匹配市场规则时数量保留报文值。
type QuoteListItem struct {
	Market    uint8
	Code      string
	PreClose  float64    // 昨收/昨结，原始浮点值，原币种/报价单位
	Open      float64    // 开盘价，原始浮点值，原币种/报价单位
	High      float64    // 最高价，原始浮点值，原币种/报价单位
	Low       float64    // 最低价，原始浮点值，原币种/报价单位
	Price     float64    // 现价/卖出价，原币种/报价单位
	ZongLiang int64      // 总量
	Amount    float64    // 原始总金额字段，单位/统计口径待确认
	Inner     int64      // 内盘
	Outer     int64      // 外盘
	ChiCang   uint32     // 持仓(期货)
	Bid       [5]float64 // 买一至买五价格，原币种/报价单位
	BidVol    [5]int64
	Ask       [5]float64 // 卖一至卖五价格，原币种/报价单位
	AskVol    [5]int64
}

// ---- 协议单例 ----

type exHq struct{}

// MEx 扩展行情协议单例。
var MEx exHq

// exFrame 构造扩展行情请求帧(前缀 0x01)。
func exFrame(typ uint16, control Control, data []byte) *Frame {
	return &Frame{Prefix: exPrefix, Control: control, Type: typ, Data: data}
}

func putCode(dst []byte, code string) {
	copy(dst, code) // 9 字节,不足补 0
}

// ---- Setup ----

// FrameSetup 握手帧。响应忽略。
func (exHq) FrameSetup() *Frame {
	data := []byte{
		0x1f, 0x32, 0xc6, 0xe5, 0xd5, 0x3d, 0xfb, 0x41,
		0x1f, 0x32, 0xc6, 0xe5, 0xd5, 0x3d, 0xfb, 0x41,
		0x1f, 0x32, 0xc6, 0xe5, 0xd5, 0x3d, 0xfb, 0x41,
		0x1f, 0x32, 0xc6, 0xe5, 0xd5, 0x3d, 0xfb, 0x41,
		0x1f, 0x32, 0xc6, 0xe5, 0xd5, 0x3d, 0xfb, 0x41,
		0x1f, 0x32, 0xc6, 0xe5, 0xd5, 0x3d, 0xfb, 0x41,
		0x1f, 0x32, 0xc6, 0xe5, 0xd5, 0x3d, 0xfb, 0x41,
		0x1f, 0x32, 0xc6, 0xe5, 0xd5, 0x3d, 0xfb, 0x41,
		0xcc, 0xe1, 0x6d, 0xff, 0xd5, 0xba, 0x3f, 0xb8,
		0xcb, 0xc5, 0x7a, 0x05, 0x4f, 0x77, 0x48, 0xea,
	}
	return exFrame(TypeExSetup, Control01, data)
}

// ---- 市场 ----

// FrameMarkets 市场代码表请求。
func (exHq) FrameMarkets() *Frame { return exFrame(TypeExMarkets, Control01, nil) }

// DecodeMarkets 解析市场代码表。
func (exHq) DecodeMarkets(bs []byte) ([]ExMarket, error) {
	if len(bs) < 2 {
		return nil, io.ErrUnexpectedEOF
	}
	r := &exReader{b: bs, p: 2}
	cnt := int(Uint16(bs[0:2]))
	if cnt > r.remain()/64 {
		return nil, io.ErrUnexpectedEOF
	}
	out := make([]ExMarket, 0, cnt)
	for i := 0; i < cnt; i++ {
		category := r.u8()
		name := decodeGBKName(r.bytes(32))
		market := r.u8()
		short := decodeGBKName(r.bytes(2))
		r.skip(28) // 26s + 2s
		if category == 0 && market == 0 {
			continue
		}
		out = append(out, ExMarket{Market: uint16(market), Category: category, Name: name, ShortName: short})
	}
	return out, nil
}

// ---- 品种数量 ----

// FrameCount 品种数量请求。
func (exHq) FrameCount() *Frame { return exFrame(TypeExCount, Control01, nil) }

// DecodeCount 解析品种数量。
func (exHq) DecodeCount(bs []byte) (int, error) {
	if len(bs) < 23 {
		return 0, io.ErrUnexpectedEOF
	}
	return int(Uint32(bs[19:23])), nil
}

// ---- 品种列表 ----

// FrameInstrument 品种列表请求(分页)。
func (exHq) FrameInstrument(start uint32, count uint16) *Frame {
	data := make([]byte, 6)
	binary.LittleEndian.PutUint32(data[0:4], start)
	binary.LittleEndian.PutUint16(data[4:6], count)
	return exFrame(TypeExInstrument, Control01, data)
}

// DecodeInstrument 解析品种列表。每项占 64 字节(仅前 40 字节有效)。
func (exHq) DecodeInstrument(bs []byte) ([]ExInstrument, error) {
	if len(bs) < 6 {
		return nil, io.ErrUnexpectedEOF
	}
	count := int(Uint16(bs[4:6]))
	r := &exReader{b: bs, p: 6}
	if count > r.remain()/64 {
		return nil, io.ErrUnexpectedEOF
	}
	out := make([]ExInstrument, 0, count)
	for i := 0; i < count; i++ {
		base := r.p
		category := r.u8()
		market := r.u8()
		r.skip(3) // unused
		code := decodeGBKName(r.bytes(9))
		name := decodeGBKName(r.bytes(17))
		desc := decodeGBKName(r.bytes(9))
		r.p = base + 64
		out = append(out, ExInstrument{Category: category, Market: market, Code: code, Name: name, Desc: desc})
	}
	return out, nil
}

// ---- 单品种五档 ----

// FrameQuote 单品种五档请求。
func (exHq) FrameQuote(market uint8, code string) *Frame {
	data := make([]byte, 10)
	data[0] = market
	putCode(data[1:10], code)
	return exFrame(TypeExQuote, Control01, data)
}

// DecodeQuote 解析单品种五档。
func (exHq) DecodeQuote(bs []byte) (*ExQuote, error) {
	if len(bs) < 150 {
		return nil, io.ErrUnexpectedEOF
	}
	rule := exQuoteRule(bs)
	q := &ExQuote{Market: bs[0], Code: cutAtNull(bs[1:10])}
	r := &exReader{b: bs, p: 14} // 跳过 10(market+code) + 4
	q.PreClose = r.f32()
	q.Open = r.f32()
	q.High = r.f32()
	q.Low = r.f32()
	q.Price = r.f32()
	q.KaiCang = r.u32()
	r.skip(4)
	q.ZongLiang = r.volume(rule)
	q.XianLiang = r.volume(rule)
	r.skip(4)
	q.NeiPan = r.volume(rule)
	q.WaiPan = r.volume(rule)
	r.skip(4)
	q.ChiCang = r.u32()
	if rule != nil && rule.NoDepth {
		rule.Fields.Volume = false
	}
	for i := 0; i < 5; i++ {
		q.Bid[i] = r.f32()
	}
	for i := 0; i < 5; i++ {
		q.BidVol[i] = r.volume(rule)
	}
	for i := 0; i < 5; i++ {
		q.Ask[i] = r.f32()
	}
	for i := 0; i < 5; i++ {
		q.AskVol[i] = r.volume(rule)
	}
	if r.err != nil {
		return nil, r.err
	}
	return q, nil
}

// 直接解码未接入的扩展市场时保留报文数量。已接入市场按规则区分成交量和缺量。
func exRules(bs []byte, id uint8) (InstrumentRules, bool) {
	i := Instrument{Exchange: Exchange(id), Code: cutAtNull(bs[1:10])}
	info, ok := i.Rules()
	return info, ok && info.Protocol == ProtocolExtended
}

func exQuoteRule(bs []byte) *QuoteRule {
	if info, ok := exRules(bs, bs[0]); ok {
		return &info.Quote
	}
	return nil
}

// ---- K线 ----

// ExBarsCache K线解析所需上下文(category 决定时间编码)。
type ExBarsCache struct {
	Category uint8
	Rule     *KlineRule // 连接已解析的规则，省略时按响应头解析
}

func exBarRule(bs []byte, category uint8, mode KlineMode) *KlineRule {
	if info, ok := exRules(bs, bs[0]); ok {
		rule := info.Kline(category, mode)
		return &rule
	}
	return nil
}

func exBarVolume(rule *KlineRule, raw uint32) (int64, error) {
	if rule == nil {
		return int64(raw), nil
	}
	if !rule.Fields.Volume {
		return 0, nil
	}
	return rule.ToStorageVolume(int64(raw))
}

func exBarAmount(rule *KlineRule, position uint32) (float64, error) {
	// 分页和区间报文的金额与持仓共用四字节，持仓位模式可能对应非有限浮点数。
	if rule == nil || !rule.Fields.Amount {
		return 0, nil
	}
	amount := float64(math.Float32frombits(position)) * rule.AmountScale
	if rule.AmountScale <= 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, fmt.Errorf("扩展K线成交额无效: %v，倍率 %v", amount, rule.AmountScale)
	}
	return amount, nil
}

// FrameBars K线请求。
func (exHq) FrameBars(category uint8, market uint8, code string, start, count uint16) *Frame {
	return MEx.FrameBarsAt(category, market, code, uint32(start), count)
}

// FrameBarsAt 使用扩展 K 线报文的完整四字节偏移，单页数量仍为两字节。
func (exHq) FrameBarsAt(category uint8, market uint8, code string, start uint32, count uint16) *Frame {
	data := make([]byte, 20)
	data[0] = market
	putCode(data[1:10], code)
	binary.LittleEndian.PutUint16(data[10:12], uint16(category))
	binary.LittleEndian.PutUint16(data[12:14], 1) // 疑似复权标志
	binary.LittleEndian.PutUint32(data[14:18], start)
	binary.LittleEndian.PutUint16(data[18:20], count)
	return exFrame(TypeExBars, Control01, data)
}

// DecodeBars 解析 K 线，过滤全零日线占位。
func (m exHq) DecodeBars(bs []byte, c ExBarsCache) ([]ExKline, error) {
	bars, _, err := m.DecodeBarsPage(bs, c)
	return bars, err
}

// DecodeBarsPage 解析 K 线并返回报文记录数，后者包含被过滤的全零日线占位。
func (exHq) DecodeBarsPage(bs []byte, c ExBarsCache) ([]ExKline, int, error) {
	if len(bs) < 20 {
		return nil, 0, io.ErrUnexpectedEOF
	}
	const recordSize = 32
	r := &exReader{b: bs, p: 18}
	cnt := int(r.u16())
	if cnt > r.remain()/recordSize {
		return nil, 0, io.ErrUnexpectedEOF
	}
	rule := c.Rule
	if rule == nil {
		rule = exBarRule(bs, c.Category, KlinePage)
	}
	out := make([]ExKline, 0, cnt)
	day := c.Category == TypeKlineDay || c.Category == TypeKlineDay2
	for i := 0; i < cnt; i++ {
		if day && [recordSize]byte(bs[r.p:r.p+recordSize]) == ([recordSize]byte{}) {
			r.p += recordSize
			continue
		}
		var dt [4]byte
		copy(dt[:], r.bytes(4))
		t, err := decodeTime(dt, c.Category)
		if err != nil {
			return nil, 0, fmt.Errorf("扩展K线记录 %d: %w", i, err)
		}
		open := r.f32()
		high := r.f32()
		low := r.f32()
		cls := r.f32()
		position := r.u32()
		trade, err := exBarVolume(rule, r.u32())
		if err != nil {
			return nil, 0, err
		}
		price := r.f32()
		if r.err != nil {
			return nil, 0, r.err
		}
		datetime := KlineTime(t, c.Category)
		amount, err := exBarAmount(rule, position)
		if err != nil {
			return nil, 0, fmt.Errorf("扩展K线记录 %d (%s): %w", i, datetime, err)
		}
		out = append(out, ExKline{
			Datetime: datetime,
			Open:     open, High: high, Low: low, Close: cls,
			Position: position, Trade: trade, Price: price, Amount: amount,
		})
	}
	return out, cnt, nil
}

// ---- 分时 ----

// FrameMinute 当日分时请求。
func (exHq) FrameMinute(market uint8, code string) *Frame {
	data := make([]byte, 10)
	data[0] = market
	putCode(data[1:10], code)
	return exFrame(TypeExMinute, Control01, data)
}

// DecodeMinute 解析当日分时(头部 12 字节)。
func (exHq) DecodeMinute(bs []byte, rules ...TickRule) ([]ExMinuteTick, error) {
	return decodeExMinute(bs, 12, rules)
}

// FrameHistMinute 历史分时请求。
func (exHq) FrameHistMinute(market uint8, code string, date uint32) *Frame {
	data := make([]byte, 14)
	binary.LittleEndian.PutUint32(data[0:4], date)
	data[4] = market
	putCode(data[5:14], code)
	return exFrame(TypeExHistMinute, Control01, data)
}

// DecodeHistMinute 解析历史分时(头部 20 字节)。
func (exHq) DecodeHistMinute(bs []byte, rules ...TickRule) ([]ExMinuteTick, error) {
	return decodeExMinute(bs, 20, rules)
}

func exTickVolume(rule *TickRule, raw uint32) (int64, *float64, error) {
	if rule == nil {
		return int64(raw), nil, nil
	}
	return rule.VolumeAmount(int64(raw))
}

func decodeExMinute(bs []byte, headerLen int, rules []TickRule) ([]ExMinuteTick, error) {
	if len(bs) < headerLen {
		return nil, io.ErrUnexpectedEOF
	}
	num := int(Uint16(bs[headerLen-2 : headerLen]))
	r := &exReader{b: bs, p: headerLen}
	if num > r.remain()/18 {
		return nil, io.ErrUnexpectedEOF
	}
	var rule *TickRule
	if len(rules) > 0 {
		rule = &rules[0]
	} else if info, ok := exRules(bs, bs[0]); ok {
		rule = &info.TimeShare
	}
	out := make([]ExMinuteTick, 0, num)
	// 首根使用日内分钟数，后续编号可跨午夜，单日分时覆盖首根起的 24 小时内。
	limit := 24 * 60
	for i := 0; i < num; i++ {
		raw := int(r.u16())
		if raw >= limit {
			return nil, fmt.Errorf("扩展分时记录 %d: 无效时间 %d", i, raw)
		}
		if i == 0 {
			limit += raw
		}
		price := r.f32()
		avg := r.f32()
		if r.err != nil {
			return nil, r.err
		}
		vol, amount, err := exTickVolume(rule, r.u32())
		if err != nil {
			return nil, err
		}
		amt := r.u32()
		out = append(out, ExMinuteTick{
			Hour: raw / 60, Minute: raw % 60,
			Price: price, AvgPrice: avg, Volume: vol, Amount: amount, OpenInterest: amt,
		})
	}
	return out, nil
}

// ---- 分笔成交 ----

// ExTradeCache 分笔解析上下文。Rule 由请求传入，省略时读取响应头。Nature 可指定成交性质编码。
type ExTradeCache struct {
	Market uint8
	Nature *TradeNature
	Rule   *TickRule // 请求已解析的分笔规则
}

// FrameTrade 当日分笔请求。
func (exHq) FrameTrade(market uint8, code string, start, count uint16) *Frame {
	data := make([]byte, 16)
	data[0] = market
	putCode(data[1:10], code)
	binary.LittleEndian.PutUint32(data[10:14], uint32(int32(start)))
	binary.LittleEndian.PutUint16(data[14:16], count)
	return exFrame(TypeExTrade, Control01, data)
}

// FrameHistTrade 历史分笔请求。
func (exHq) FrameHistTrade(market uint8, code string, date uint32, start, count uint16) *Frame {
	data := make([]byte, 20)
	binary.LittleEndian.PutUint32(data[0:4], date)
	data[4] = market
	putCode(data[5:14], code)
	binary.LittleEndian.PutUint32(data[14:18], uint32(int32(start)))
	binary.LittleEndian.PutUint16(data[18:20], count)
	return exFrame(TypeExHistTrade, Control01, data)
}

// DecodeTrade 解析当日和历史分笔，两种响应共用 16 字节头部和相同的记录格式。
func (exHq) DecodeTrade(bs []byte, c ExTradeCache) ([]ExTradeTick, error) {
	if len(bs) < 16 {
		return nil, io.ErrUnexpectedEOF
	}
	num := int(Uint16(bs[14:16]))
	r := &exReader{b: bs, p: 16}
	if num > r.remain()/16 {
		return nil, io.ErrUnexpectedEOF
	}
	out := make([]ExTradeTick, 0, num)
	if c.Market == 0 {
		c.Market = bs[0]
	}
	rule := c.Rule
	if rule == nil {
		if info, ok := exRules(bs, c.Market); ok {
			rule = &info.Trade
		}
	}
	var tradeNature TradeNature
	if c.Nature != nil {
		tradeNature = *c.Nature
	} else if rule != nil && (c.Rule != nil || rule.Supported) {
		tradeNature = rule.Nature
	} else {
		tradeNature = market.TradeNatureOf(Exchange(c.Market))
	}
	for i := 0; i < num; i++ {
		raw := int(r.u16())
		// 分笔在午夜回到零，字段表示日内时分。
		if raw >= 24*60 {
			return nil, fmt.Errorf("扩展分笔记录 %d: 无效时间 %d", i, raw)
		}
		price := r.u32()
		volume := r.u32()
		zengcang := r.i32()
		direction := r.u16()
		dir, name := tradeNature.Decode(direction, volume, zengcang)
		qty, amount, err := exTickVolume(rule, volume)
		if err != nil {
			return nil, err
		}
		out = append(out, ExTradeTick{
			Hour: raw / 60, Minute: raw % 60, Second: tradeNature.Second(direction),
			Price: price, Volume: qty, Amount: amount, ZengCang: zengcang,
			Nature: direction, NatureName: name, Direction: dir,
		})
	}
	return out, nil
}

// DecodeHistTrade 按当日分笔的报文格式解析历史分笔。
func (m exHq) DecodeHistTrade(bs []byte, c ExTradeCache) ([]ExTradeTick, error) {
	return m.DecodeTrade(bs, c)
}

// ---- 历史K线区间 ----

// FrameBarsRange 历史K线区间请求。
func (exHq) FrameBarsRange(market uint8, code string, date, date2 uint32) *Frame {
	data := make([]byte, 20)
	data[0] = market
	putCode(data[1:10], code)
	data[10] = TypeKlineMinute
	data[11] = 0x00
	binary.LittleEndian.PutUint32(data[12:16], date)
	binary.LittleEndian.PutUint32(data[16:20], date2)
	return exFrame(TypeExBarsRange, Control01, data)
}

// DecodeBarsRange 解析历史K线区间。
func (exHq) DecodeBarsRange(bs []byte, rules ...KlineRule) ([]ExRangeKline, error) {
	if len(bs) < 14 {
		return nil, io.ErrUnexpectedEOF
	}
	r := &exReader{b: bs, p: 12}
	cnt := int(r.u16())
	if cnt > r.remain()/32 {
		return nil, io.ErrUnexpectedEOF
	}
	var rule *KlineRule
	if len(rules) > 0 {
		rule = &rules[0]
	} else {
		rule = exBarRule(bs, TypeKlineMinute, KlineRange)
	}
	out := make([]ExRangeKline, 0, cnt)
	for i := 0; i < cnt; i++ {
		date, minute := int(r.u16()), int(r.u16())
		at, err := minuteTime(date, minute)
		if err != nil {
			return nil, fmt.Errorf("扩展区间K线记录 %d: %w", i, err)
		}
		open := r.f32()
		high := r.f32()
		low := r.f32()
		cls := r.f32()
		position := r.u32()
		trade, err := exBarVolume(rule, r.u32())
		if err != nil {
			return nil, err
		}
		settle := r.f32()
		if r.err != nil {
			return nil, r.err
		}
		datetime := at.Format(TimeLayout)
		amount, err := exBarAmount(rule, position)
		if err != nil {
			return nil, fmt.Errorf("扩展区间K线记录 %d (%s): %w", i, datetime, err)
		}
		out = append(out, ExRangeKline{
			Datetime: datetime,
			Open:     open, High: high, Low: low, Close: cls,
			Position: position, Trade: trade, SettlementPrice: settle, Amount: amount,
		})
	}
	return out, nil
}

// ---- 批量行情列表 ----

// ExQuoteListCache 批量行情解析上下文(category 2=港股 3=期货)。
type ExQuoteListCache struct{ Category uint8 }

// FrameQuoteList 批量行情列表请求。
func (exHq) FrameQuoteList(market uint8, start, count uint16) *Frame {
	data := make([]byte, 9)
	data[0] = market
	binary.LittleEndian.PutUint16(data[1:3], 0)
	binary.LittleEndian.PutUint16(data[3:5], start)
	binary.LittleEndian.PutUint16(data[5:7], count)
	binary.LittleEndian.PutUint16(data[7:9], 1)
	return exFrame(TypeExQuoteList, 0x02, data)
}

// DecodeQuoteList 解析批量行情列表(仅支持期货 cat3 / 港股 cat2)。每项 300 字节。
func (exHq) DecodeQuoteList(bs []byte, c ExQuoteListCache) ([]QuoteListItem, error) {
	if len(bs) < 2 {
		return nil, io.ErrUnexpectedEOF
	}
	if c.Category != 2 && c.Category != 3 {
		return nil, fmt.Errorf("不支持的批量报价类别 %d", c.Category)
	}
	num := int(Uint16(bs[0:2]))
	r := &exReader{b: bs, p: 2}
	if num > r.remain()/300 {
		return nil, io.ErrUnexpectedEOF
	}
	out := make([]QuoteListItem, 0, num)
	for i := 0; i < num; i++ {
		rule := exQuoteRule(bs[r.p:])
		market := r.u8()
		code := decodeGBKName(r.bytes(9))
		base := r.p // 数据块 140 字节有效,整体步进 290
		it := QuoteListItem{Market: market, Code: code}
		if c.Category == 2 {
			parseExHK(r, &it, rule)
		} else {
			parseExFutures(r, &it, rule)
		}
		if r.err != nil {
			return nil, r.err
		}
		r.p = base + 290
		out = append(out, it)
	}
	return out, nil
}

// parseExHK 港股批量行情块(140 字节)。
func parseExHK(rd *exReader, it *QuoteListItem, rule *QuoteRule) {
	rd.skip(4) // HuoYueDu
	it.PreClose = rd.f32()
	it.Open = rd.f32()
	it.High = rd.f32()
	it.Low = rd.f32()
	it.Price = rd.f32()
	rd.skip(4) // 0
	rd.skip(4) // MaiRuJia(参考)
	it.ZongLiang = rd.volume(rule)
	rd.skip(4) // XianLiang
	it.Amount = rd.f32()
	rd.skip(8) // 2 未知
	it.Inner = rd.volume(rule)
	it.Outer = rd.volume(rule)
	for i := 0; i < 5; i++ {
		it.Bid[i] = rd.f32()
	}
	for i := 0; i < 5; i++ {
		it.BidVol[i] = rd.volume(rule)
	}
	for i := 0; i < 5; i++ {
		it.Ask[i] = rd.f32()
	}
	for i := 0; i < 5; i++ {
		it.AskVol[i] = rd.volume(rule)
	}
}

// parseExFutures 期货批量行情块(140 字节)。
func parseExFutures(rd *exReader, it *QuoteListItem, rule *QuoteRule) {
	rd.skip(4) // BiShu
	it.PreClose = rd.f32()
	it.Open = rd.f32()
	it.High = rd.f32()
	it.Low = rd.f32()
	it.Price = rd.f32() // MaiChu(卖出)
	rd.skip(4)          // KaiCang
	rd.skip(4)          // 未知
	it.ZongLiang = rd.volume(rule)
	rd.skip(4) // XianLiang
	it.Amount = rd.f32()
	it.Inner = rd.volume(rule) // NeiPan
	it.Outer = rd.volume(rule) // WaiPan
	rd.skip(4)                 // 未知 float
	it.ChiCang = rd.u32()      // ChiCangLiang
	it.Ask[0] = rd.f32()       // MaiRuJia
	rd.skip(16)                // 4 未知
	it.AskVol[0] = rd.volume(rule)
}

// exReader 小端游标读取器。
type exReader struct {
	b   []byte
	p   int
	err error
}

func (r *exReader) volume(rule *QuoteRule) int64 {
	raw := r.u32()
	if rule == nil {
		return int64(raw)
	}
	if r.err != nil || !rule.Fields.Volume {
		return 0
	}
	var volume int64
	volume, r.err = (KlineInfo{VolumeScale: rule.VolumeScale}).ToStorageVolume(int64(raw))
	return volume
}

func (r *exReader) u8() uint8 {
	v := r.b[r.p]
	r.p++
	return v
}
func (r *exReader) u16() uint16 {
	v := Uint16(r.b[r.p : r.p+2])
	r.p += 2
	return v
}
func (r *exReader) u32() uint32 {
	v := Uint32(r.b[r.p : r.p+4])
	r.p += 4
	return v
}
func (r *exReader) i32() int32 { return int32(r.u32()) }
func (r *exReader) f32() float64 {
	v := float64(Float32(r.b[r.p : r.p+4]))
	if r.err == nil && (math.IsNaN(v) || math.IsInf(v, 0)) {
		r.err = fmt.Errorf("扩展行情响应偏移 %d 处的浮点值无效", r.p)
	}
	r.p += 4
	return v
}
func (r *exReader) bytes(n int) []byte {
	v := r.b[r.p : r.p+n]
	r.p += n
	return v
}
func (r *exReader) skip(n int)  { r.p += n }
func (r *exReader) remain() int { return len(r.b) - r.p }
