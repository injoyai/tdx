package tdx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/injoyai/ios/v2"
	"github.com/injoyai/ios/v2/client"
	"github.com/injoyai/tdx/v2/internal/route"
	"github.com/injoyai/tdx/v2/protocol"
)

// ExConn 是绑定扩展行情协议的业务连接，实现 ExClient。
// DialEx* 直接返回该类型，不会建立标准连接。
type ExConn struct {
	*conn
	*queries
	requestCtx context.Context
}

func (c *ExConn) klinePage(req *klineRequest, start uint32, count uint16) (*KlineResp, int, error) {
	i, rule := req.i, req.rule
	out := &KlineResp{Instrument: i}
	page, err := c.getExtendedKline(rule.Category, i.Exchange.Uint8(), i.Code, start, count)
	if err != nil {
		return nil, 0, err
	}
	if page.count > int(count) {
		return nil, 0, errors.New("K线响应数量超过请求数量")
	}
	for j := range page.bars {
		row, err := extendedKline(req.code, &page.bars[j], req.info, rule, req.scale)
		if err != nil {
			return nil, 0, err
		}
		out.List = append(out.List, row)
	}
	return out, page.count, nil
}

func extendedKline(code string, raw *protocol.ExKline, info *protocol.InstrumentRules, rule protocol.KlineRule, scale int64) (Kline, error) {
	at, err := info.KlineTime(rule.Category, raw.Datetime)
	if err != nil {
		return Kline{}, err
	}
	row := Kline{Time: at, Open: raw.Open, High: raw.High, Low: raw.Low, Close: raw.Close, Extended: raw}
	if scale > 0 {
		row.Volume, err = scaleVolume(int64(raw.Trade), scale)
		if err != nil {
			return Kline{}, err
		}
	}
	if rule.Fields.Amount {
		if rule.AmountField == protocol.AmountInPosition {
			raw.Amount = float64(math.Float32frombits(raw.Position))
		}
		amount := raw.Amount * rule.AmountScale
		if math.IsNaN(amount) || math.IsInf(amount, 0) {
			return Kline{}, fmt.Errorf("%s 扩展K线 %s 成交额无效", code, raw.Datetime)
		}
		row.Amount = &amount
	} else {
		// 普通报文解码时也把持仓位模式读成了浮点数，未声明金额时只保留 Position。
		raw.Amount = 0
	}
	row.applyFields(rule.Fields)
	return row, nil
}

// GetQuote 逐品种获取扩展五档报价，任一请求失败不返回部分结果。
func (c *ExConn) GetQuote(codes ...string) ([]Quote, error) {
	routes := make([]route.Result, len(codes))
	for j, code := range codes {
		r, err := quoteRoute(code)
		if err != nil {
			return nil, err
		}
		if r.Protocol != protocol.ProtocolExtended {
			return nil, protocolMismatch()
		}
		routes[j] = r
	}
	return c.quotes(routes)
}

func (c *ExConn) quotes(routes []route.Result) ([]Quote, error) {
	quotes := make([]*protocol.ExQuote, len(routes))
	for j, r := range routes {
		if r.Pending == nil {
			continue
		}
		i, quote, err := c.probeInstrument(*r.Pending)
		if err != nil {
			return nil, err
		}
		if _, err := volumeScale(i); err != nil {
			return nil, err
		}
		routes[j].Instrument, quotes[j] = i, quote
	}
	out := make([]Quote, len(routes))
	for j, r := range routes {
		i := r.Instrument
		q := quotes[j]
		if q == nil {
			var err error
			q, err = c.instrumentQuote(i)
			if err != nil {
				return nil, err
			}
		}
		u := Quote{Instrument: i, PreClose: q.PreClose, Open: q.Open, High: q.High, Low: q.Low, Price: q.Price, Volume: int64(q.ZongLiang), Bid: q.Bid, Ask: q.Ask, Extended: q}
		for n := 0; n < 5; n++ {
			u.BidVolume[n], u.AskVolume[n] = int64(q.BidVol[n]), int64(q.AskVol[n])
		}
		info, _ := i.Rules()
		if err := u.applyRule(info.Quote); err != nil {
			return nil, err
		}
		out[j] = u
	}
	return out, nil
}

// GetCode 按扩展市场内偏移分页，不将市场编号当作全局品种偏移。
func (c *ExConn) GetCode(ex protocol.Exchange, start uint32, count uint16) (*CodeResp, error) {
	if err := codePageBounds(ex, start, count); err != nil {
		return nil, err
	}
	// shortcut: 扩展分页逐次扫描全局列表，频繁查询时改为显式快照分页。
	out, err := c.GetCodeAll(ex)
	if err != nil {
		return nil, err
	}
	return codePage(out, start, count), nil
}

// GetCodeAll 扫描扩展全局品种表，再按指定市场过滤；不增加跨查询缓存。
func (c *ExConn) GetCodeAll(ex protocol.Exchange) (*CodeResp, error) {
	if err := protocolExchange(ex, true); err != nil {
		return nil, err
	}
	items, err := c.GetInstruments()
	if err != nil {
		return nil, err
	}
	out := &CodeResp{List: []Code{}}
	for j := range items {
		k := &items[j]
		if k.Market == ex.Uint8() {
			out.List = append(out.List, Code{Instrument: protocol.Instrument{Exchange: ex, Code: k.Code}, Name: k.Name, Extended: k})
		}
	}
	out.Count = len(out.List)
	return out, nil
}

const instrumentPageSize = 800

var errInstrumentConnectionChanged = fmt.Errorf("扩展品种扫描期间连接已更换: %w", io.ErrUnexpectedEOF)

// GetInstruments 读取扩展服务器可分页提供的全局品种表。
// 整次扫描使用同一连接。报告总数与实读数的尾部差异经复查后允许返回。
func (c *ExConn) GetInstruments() ([]protocol.ExInstrument, error) {
	writer := c.currentWriter()
	items, err := c.scanInstruments()
	if err != nil {
		return nil, err
	}
	if c.currentWriter() != writer {
		return nil, errInstrumentConnectionChanged
	}
	if err := c.requestContext().Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (c *ExConn) instrument(code string) (protocol.Instrument, protocol.InstrumentRules, error) {
	r, err := route.Parse(code)
	if err != nil {
		return protocol.Instrument{}, protocol.InstrumentRules{}, err
	}
	return c.resolve(r)
}

func (c *ExConn) resolve(r route.Result) (protocol.Instrument, protocol.InstrumentRules, error) {
	i := r.Instrument
	if r.Pending != nil {
		var err error
		i, _, err = c.probeInstrument(*r.Pending)
		if err != nil {
			return i, protocol.InstrumentRules{}, err
		}
	}
	info, ok := i.Rules()
	if !ok || info.Protocol != protocol.ProtocolExtended {
		return i, info, protocolMismatch()
	}
	return i, info, nil
}

func (c *ExConn) probeInstrument(lookup protocol.InstrumentLookup) (protocol.Instrument, *protocol.ExQuote, error) {
	writer := c.currentWriter()
	var quote *protocol.ExQuote
	i, err := lookup.Probe(c.requestContext(), func(candidate protocol.Instrument) (bool, error) {
		q, err := c.instrumentQuote(candidate)
		if err != nil {
			return false, err
		}
		if c.currentWriter() != writer {
			return false, errors.New("扩展行情连接在市场确认期间变更")
		}
		// 缺少行情的候选市场可能回显请求身份，其余字段全部为零。
		if *q == (protocol.ExQuote{Market: candidate.Exchange.Uint8(), Code: candidate.Code}) {
			return false, nil
		}
		quote = q
		return true, nil
	})
	// 探测期间导入名录可能改变归属，不能复用其他市场的报价。
	if err != nil || (quote != nil && quote.Market != i.Exchange.Uint8()) {
		quote = nil
	}
	return i, quote, err
}

func (c *ExConn) scanInstruments() ([]protocol.ExInstrument, error) {
	writer := c.currentWriter()
	total, err := c.getExtendedCount()
	if err != nil {
		return nil, err
	}
	if c.currentWriter() != writer {
		return nil, errInstrumentConnectionChanged
	}
	out := []protocol.ExInstrument{}
	shortTail := false
	for start := 0; start < total; {
		count := min(instrumentPageSize, total-start)
		items, err := c.getExtendedInstruments(uint32(start), uint16(count))
		if err != nil {
			return nil, err
		}
		if c.currentWriter() != writer {
			return nil, errInstrumentConnectionChanged
		}
		if len(items) == 0 && shortTail {
			confirmed, err := c.confirmInstrumentEnd(start, total, out[start-1])
			if err != nil {
				return nil, err
			}
			if c.currentWriter() != writer {
				return nil, errInstrumentConnectionChanged
			}
			if confirmed {
				c.logger().Warn("扩展品种报告总数高于可读条数", "server", writer.server, "reported_total", total, "read_total", start)
				return out, nil
			}
		}
		if len(items) == 0 || len(items) > count {
			return nil, fmt.Errorf("扩展品种分页 %d 不完整: %w", start, io.ErrUnexpectedEOF)
		}
		shortTail = count == total-start && len(items) < count
		out = append(out, items...)
		start += len(items)
	}
	return out, nil
}

func (c *ExConn) confirmInstrumentEnd(start, total int, last protocol.ExInstrument) (bool, error) {
	anchor, err := c.getExtendedInstruments(uint32(start-1), 1)
	if err != nil || len(anchor) != 1 || anchor[0].Market != last.Market || anchor[0].Code != last.Code {
		return false, err
	}
	// 用常规页长复查，避免把与请求条数有关的空响应识别为表尾。
	rows, err := c.getExtendedInstruments(uint32(start), instrumentPageSize)
	if err != nil || len(rows) != 0 {
		return false, err
	}
	rows, err = c.getExtendedInstruments(uint32(total-1), 1)
	if err != nil || len(rows) != 0 {
		return false, err
	}
	count, err := c.getExtendedCount()
	return err == nil && count == total, err
}

// GetCount 返回扩展单市场数量，而非服务器全市场总数。
func (c *ExConn) GetCount(ex protocol.Exchange) (int, error) {
	r, err := c.GetCodeAll(ex)
	if err != nil {
		return 0, err
	}
	return r.Count, nil
}

func (c *ExConn) minutePage(date string, i protocol.Instrument, info *protocol.InstrumentRules) (*MinuteResp, error) {
	var err error
	rule := info.TimeShare
	out := &MinuteResp{Instrument: i, Date: date}
	var ticks []protocol.ExMinuteTick
	var day time.Time
	if date == "" {
		ticks, err = c.getExtendedMinute(i.Exchange.Uint8(), i.Code)
	} else {
		day, err = parseMarketDay(date)
		if err != nil {
			return nil, err
		}
		ticks, err = c.getExtendedHistoryMinute(i.Exchange.Uint8(), i.Code, marketDate(day))
	}
	if err != nil {
		return nil, err
	}
	for j := range ticks {
		k := &ticks[j]
		volume, amount, err := tickVolumeAmount(int64(k.Volume), rule)
		if err != nil {
			return nil, err
		}
		var price float64
		if rule.Fields.Price {
			price = k.Price / rule.PriceDivisor
			if math.IsInf(price, 0) {
				return nil, fmt.Errorf("%s 的分时价格溢出", i)
			}
		}
		out.List = append(out.List, Minute{Time: info.TimeShareTime(day, k.Hour, k.Minute), Price: price, Volume: volume, Amount: amount, Extended: k})
	}
	out.Count = len(out.List)
	return out, nil
}

func (c *ExConn) tradePage(date string, i protocol.Instrument, info *protocol.InstrumentRules, start, count uint16) (*TradeResp, error) {
	rule := info.Trade
	var err error
	out := &TradeResp{Instrument: i, Date: date}
	var frame *protocol.Frame
	var day time.Time
	if date == "" {
		frame = protocol.MEx.FrameTrade(i.Exchange.Uint8(), i.Code, start, count)
	} else {
		day, err = parseMarketDay(date)
		if err != nil {
			return nil, err
		}
		frame = protocol.MEx.FrameHistTrade(i.Exchange.Uint8(), i.Code, marketDate(day), start, count)
	}
	result, err := c.SendFrame(frame, protocol.ExTradeCache{Market: i.Exchange.Uint8(), Nature: &rule.Nature})
	if err != nil {
		return nil, err
	}
	ticks := result.([]protocol.ExTradeTick)
	for j := range ticks {
		k := &ticks[j]
		volume, amount, err := tickVolumeAmount(int64(k.Volume), rule)
		if err != nil {
			return nil, err
		}
		var price *float64
		if rule.Fields.Price {
			value, ok := info.ExtendedTradePrice(k.Price)
			if !ok {
				return nil, fmt.Errorf("%s 的分笔价格无效", i)
			}
			price = &value
		}
		at, err := info.TradeTime(day, k.Hour, k.Minute, k.Second)
		if err != nil {
			return nil, err
		}
		out.List = append(out.List, Trade{Date: date, Time: at, Price: price, Volume: volume, Amount: amount, Direction: k.Direction, Extended: k})
	}
	out.Count = len(out.List)
	return out, nil
}

// GetQuoteList 获取扩展市场分页报价，保留原始字段和单位。
func (c *ExConn) GetQuoteList(market, category uint8, start, count uint16) ([]protocol.QuoteListItem, error) {
	if err := checkQuoteList(market, category); err != nil {
		return nil, err
	}
	return c.getQuoteList(market, category, start, count)
}

// GetKlineRange 使用扩展区间协议，续查响应首尾覆盖的日期边界。
func (c *ExConn) GetKlineRange(code, startDate, endDate string) (*KlineResp, error) {
	from, to, err := klineRangeDates(startDate, endDate)
	if err != nil {
		return nil, err
	}
	r, err := route.Parse(code)
	if err != nil {
		return nil, err
	}
	return c.extendedRange(code, r, from, to)
}

func (c *ExConn) extendedRange(code string, r route.Result, from, to time.Time) (*KlineResp, error) {
	ctx := c.requestContext()
	if _, ok := ctx.Deadline(); !ok {
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		c = c.WithContext(ctx)
	}
	i, info, err := c.resolve(r)
	if err != nil {
		return nil, err
	}
	rule := info.Kline(protocol.TypeKlineMinute, protocol.KlineRange)
	scale, err := klineVolumeScale(i, rule)
	if err != nil {
		return nil, err
	}
	bars, err := c.readKlineRange(i, from, to)
	if err != nil {
		return nil, err
	}
	out := &KlineResp{Instrument: i, Category: protocol.TypeKlineMinute, List: make([]Kline, 0, len(bars))}
	for _, k := range bars {
		raw := &protocol.ExKline{
			Datetime: k.Datetime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close,
			Position: k.Position, Trade: k.Trade, Price: k.SettlementPrice,
		}
		row, err := extendedKline(code, raw, &info, rule, scale)
		if err != nil {
			return nil, err
		}
		out.List = append(out.List, row)
	}
	if !info.MinuteClockWraps() {
		slices.SortFunc(out.List, compareKlineTime)
	}
	if err := c.requestContext().Err(); err != nil {
		return nil, err
	}
	out.Count = len(out.List)
	return out, nil
}

func (c *ExConn) readKlineRange(i protocol.Instrument, from, to time.Time) ([]*protocol.ExRangeKline, error) {
	type window struct{ from, to time.Time }
	pending := []window{{from, to}}
	bars := make(map[string]*protocol.ExRangeKline)
	days := make(map[string][]string)
	for len(pending) > 0 {
		n := len(pending) - 1
		w := pending[n]
		pending = pending[:n]
		rows, err := c.getExtendedKlineRange(i.Exchange.Uint8(), i.Code, marketDate(w.from), marketDate(w.to))
		if err != nil {
			return nil, fmt.Errorf("%s 分钟区间 %s 至 %s: %w", i.QueryCode(), w.from.Format(time.DateOnly), w.to.Format(time.DateOnly), err)
		}
		fromDay, toDay := w.from.Format(time.DateOnly), w.to.Format(time.DateOnly)
		singleDay := w.from.Equal(w.to)
		var known []string
		if singleDay {
			// 复核只比较已读的分钟时间，字段值采用更窄区间的响应。
			known = days[fromDay]
			// 多日响应可能仅含尾段，重新按单日完整报文建立顺序。
			delete(days, fromDay)
			for _, minute := range known {
				delete(bars, minute)
			}
		}
		firstDay, lastDay := toDay, ""
		for j := range rows {
			bar := &rows[j]
			day, _, _ := strings.Cut(bar.Datetime, " ")
			if day >= fromDay && day <= toDay {
				if bars[bar.Datetime] == nil {
					days[day] = append(days[day], bar.Datetime)
				}
				bars[bar.Datetime] = bar
				firstDay = min(firstDay, day)
				lastDay = max(lastDay, day)
			}
		}
		if singleDay {
			if len(known) > 0 && len(days[fromDay]) == 0 {
				return nil, fmt.Errorf("%s 分钟区间 %s 单日复核返回空响应，已知边界无法确认", i.QueryCode(), fromDay)
			}
			for _, minute := range known {
				if bars[minute] == nil {
					return nil, fmt.Errorf("%s 单日复核缺少已读取的分钟 %s", i.QueryCode(), minute)
				}
			}
			continue
		}
		if lastDay == "" {
			// 已知有数据的边界包含在空响应里时，单查该日及其余日期。
			switch {
			case len(days[fromDay]) > 0:
				firstDay, lastDay = fromDay, fromDay
			case len(days[toDay]) > 0:
				firstDay, lastDay = toDay, toDay
			default:
				continue
			}
		}
		first, _ := time.Parse(time.DateOnly, firstDay)
		last, _ := time.Parse(time.DateOnly, lastDay)
		if first.Before(last) {
			// 两端都含边界日，补回可能在首日或末日中间被裁掉的分钟。
			pending = append(pending, window{last, w.to}, window{w.from, first})
			continue
		}
		// 响应只有一个日期时，将该日和两侧日期拆开，确保每个请求区间缩小。
		if last.Before(w.to) {
			pending = append(pending, window{last.AddDate(0, 0, 1), w.to})
		}
		pending = append(pending, window{first, first})
		if w.from.Before(first) {
			pending = append(pending, window{w.from, first.AddDate(0, 0, -1)})
		}
	}
	ordered := make([]*protocol.ExRangeKline, 0, len(bars))
	for _, day := range slices.Sorted(maps.Keys(days)) {
		for _, minute := range days[day] {
			ordered = append(ordered, bars[minute])
		}
	}
	return ordered, nil
}

// GetMarkets 返回扩展服务器发现的市场；发现不代表查询路由已经接入。
func (c *ExConn) GetMarkets() ([]Exchange, error) {
	select {
	case <-c.Done():
		return nil, net.ErrClosed
	default:
	}
	r, err := c.getExtendedMarkets()
	if err != nil {
		return nil, err
	}
	out := make([]Exchange, 0, len(r))
	for j := range r {
		m := &r[j]
		shortName := m.ShortName
		ex := protocol.Exchange(m.Market)
		if _, err := (protocol.Instrument{Exchange: ex}).Market(); err == nil {
			shortName = ex.String()
		}
		out = append(out, Exchange{Market: m.Market, Name: m.Name, ShortName: shortName, Protocol: protocol.ProtocolExtended, Extended: m})
	}
	return out, nil
}

// getExtendedMarkets 市场代码表。
func (c *ExConn) getExtendedMarkets() ([]protocol.ExMarket, error) {
	r, err := c.SendFrame(protocol.MEx.FrameMarkets())
	if err != nil {
		return nil, err
	}
	return r.([]protocol.ExMarket), nil
}

// getExtendedCount 全部品种数量。
func (c *ExConn) getExtendedCount() (int, error) {
	r, err := c.SendFrame(protocol.MEx.FrameCount())
	if err != nil {
		return 0, err
	}
	return r.(int), nil
}

// getExtendedInstruments 按全局序号分页的品种列表。
func (c *ExConn) getExtendedInstruments(start uint32, count uint16) ([]protocol.ExInstrument, error) {
	r, err := c.SendFrame(protocol.MEx.FrameInstrument(start, count))
	if err != nil {
		return nil, err
	}
	return r.([]protocol.ExInstrument), nil
}

func (c *ExConn) instrumentQuote(i protocol.Instrument) (*protocol.ExQuote, error) {
	q, err := c.getExtendedQuote(i.Exchange.Uint8(), i.Code)
	if err != nil {
		return nil, err
	}
	if q.Market != i.Exchange.Uint8() || q.Code != i.Code {
		return nil, fmt.Errorf("扩展行情响应品种与请求不一致: %s", i)
	}
	return q, nil
}

// getExtendedQuote 单品种五档行情。
func (c *ExConn) getExtendedQuote(market uint8, code string) (*protocol.ExQuote, error) {
	r, err := c.SendFrame(protocol.MEx.FrameQuote(market, code))
	if err != nil {
		return nil, err
	}
	return r.(*protocol.ExQuote), nil
}

// getQuoteList 使用公开入口已校验的市场和报价类别。
func (c *ExConn) getQuoteList(market, category uint8, start, count uint16) ([]protocol.QuoteListItem, error) {
	r, err := c.SendFrame(protocol.MEx.FrameQuoteList(market, start, count), protocol.ExQuoteListCache{Category: category})
	if err != nil {
		return nil, err
	}
	return r.([]protocol.QuoteListItem), nil
}

type exBarsPageCache protocol.ExBarsCache

type exBarsPage struct {
	bars  []protocol.ExKline
	count int
}

// getExtendedKline K线(category 同标准 KLINE 类型)。
func (c *ExConn) getExtendedKline(category, market uint8, code string, start uint32, count uint16) (exBarsPage, error) {
	r, err := c.SendFrame(protocol.MEx.FrameBarsAt(category, market, code, start, count), exBarsPageCache{Category: category})
	if err != nil {
		return exBarsPage{}, err
	}
	return r.(exBarsPage), nil
}

// getExtendedMinute 当日分时。
func (c *ExConn) getExtendedMinute(market uint8, code string) ([]protocol.ExMinuteTick, error) {
	r, err := c.SendFrame(protocol.MEx.FrameMinute(market, code))
	if err != nil {
		return nil, err
	}
	return r.([]protocol.ExMinuteTick), nil
}

// getExtendedHistoryMinute 历史分时(date=YYYYMMDD)。
func (c *ExConn) getExtendedHistoryMinute(market uint8, code string, date uint32) ([]protocol.ExMinuteTick, error) {
	r, err := c.SendFrame(protocol.MEx.FrameHistMinute(market, code, date))
	if err != nil {
		return nil, err
	}
	return r.([]protocol.ExMinuteTick), nil
}

// getExtendedKlineRange 历史K线区间(date/date2=YYYYMMDD)。
func (c *ExConn) getExtendedKlineRange(market uint8, code string, date, date2 uint32) ([]protocol.ExRangeKline, error) {
	r, err := c.SendFrame(protocol.MEx.FrameBarsRange(market, code, date, date2))
	if err != nil {
		return nil, err
	}
	return r.([]protocol.ExRangeKline), nil
}
func (*ExConn) decode(f *protocol.Response, val any) (resp any, err error) {
	switch f.Type {
	case protocol.TypeExSetup:
		// 握手响应忽略

	case protocol.TypeExMarkets:
		resp, err = protocol.MEx.DecodeMarkets(f.Data)

	case protocol.TypeExCount:
		resp, err = protocol.MEx.DecodeCount(f.Data)

	case protocol.TypeExInstrument:
		resp, err = protocol.MEx.DecodeInstrument(f.Data)

	case protocol.TypeExQuote:
		resp, err = protocol.MEx.DecodeQuote(f.Data)

	case protocol.TypeExQuoteList:
		resp, err = protocol.MEx.DecodeQuoteList(f.Data, val.(protocol.ExQuoteListCache))

	case protocol.TypeExBars:
		if cache, ok := val.(exBarsPageCache); ok {
			bars, count, err := protocol.MEx.DecodeBarsPage(f.Data, protocol.ExBarsCache(cache))
			return exBarsPage{bars: bars, count: count}, err
		}
		resp, err = protocol.MEx.DecodeBars(f.Data, val.(protocol.ExBarsCache))

	case protocol.TypeExMinute:
		resp, err = protocol.MEx.DecodeMinute(f.Data)

	case protocol.TypeExHistMinute:
		resp, err = protocol.MEx.DecodeHistMinute(f.Data)

	case protocol.TypeExTrade:
		resp, err = protocol.MEx.DecodeTrade(f.Data, val.(protocol.ExTradeCache))

	case protocol.TypeExHistTrade:
		resp, err = protocol.MEx.DecodeHistTrade(f.Data, val.(protocol.ExTradeCache))

	case protocol.TypeExBarsRange:
		resp, err = protocol.MEx.DecodeBarsRange(f.Data)

	default:
		err = fmt.Errorf("通讯类型未解析:0x%X", f.Type)
	}
	return resp, err
}
func newExConn(core *conn) *ExConn {
	c := &ExConn{conn: core}
	c.queries = &queries{source: c}
	return c
}

// DialExDefault 连接默认扩展行情服务器(轮询 ExHosts)。
func DialExDefault(op ...client.Option) (*ExConn, error) {
	op = append([]client.Option{WithRedial()}, op...)
	return DialExHosts(ExHosts, op...)
}

// DialEx 连接指定扩展行情服务器。
func DialEx(addr string, op ...client.Option) (*ExConn, error) {
	return DialExWith(NewTCPDial(withPort(addr, ExPort)), op...)
}

// DialExWith 通过自定义拨号函数建立扩展行情连接，供离线模拟报文使用。
func DialExWith(dial ios.DialFunc, op ...client.Option) (*ExConn, error) {
	return dialEx(context.Background(), dial, op...)
}

// DialExHosts 遍历扩展行情服务器，裸 IP 默认使用端口 7727。
func DialExHosts(hosts []string, op ...client.Option) (*ExConn, error) {
	return DialExWith(NewRangeDial(hostAddrs(hosts, ExHosts, ExPort)), op...)
}

func dialEx(ctx context.Context, dial ios.DialFunc, op ...client.Option) (*ExConn, error) {
	return dialExContexts(ctx, ctx, dial, op...)
}

func dialExContexts(lifecycle, initial context.Context, dial ios.DialFunc, op ...client.Option) (*ExConn, error) {
	c := newExConn(nil)
	core, err := dialWithContexts(lifecycle, initial, dial, 10*time.Second, protocol.MEx.FrameSetup, protocol.MEx.FrameCount, c.decode, op...)
	if err != nil {
		return nil, err
	}
	c.conn = core
	return c, nil
}
