package tdx

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
)

// MinuteDay 在一个交易日内共享分笔。First 指向待拆分的原生首分钟，
// 缺失时留空。Bars 使用统一业务量，合成函数返回标准协议单位。
type MinuteDay struct {
	Instrument   protocol.Instrument
	Rules        *protocol.InstrumentRules // 多日共用同一份规则，留空时读取当前配置
	Date         string                    // YYYY-MM-DD
	Bars         []protocol.MinuteBar
	First        *Kline
	LoadTrades   func() (*TradeResp, error)
	auction      *Kline // 客户端保留拆分后的协议字段
	auctionIndex int
}

// Run 按声明顺序处理 Bars。补线时，fill 可将日线业务量传给合成函数，
// 再将处理结果放回 MinuteContext.Bars。传 nil 跳过补线。
func (d *MinuteDay) Run(fill func(*protocol.MinuteContext, func(int64) (protocol.Klines, error)) error) error {
	rules := d.Rules
	if rules == nil {
		current, ok := d.Instrument.Rules()
		if !ok {
			return fmt.Errorf("市场 %d 缺少品种规则", d.Instrument.Exchange)
		}
		rules = &current
	}
	day, err := time.Parse(time.DateOnly, d.Date)
	if err != nil {
		return err
	}
	for _, bar := range d.Bars {
		if !strings.HasPrefix(bar.Time, d.Date+" ") {
			return fmt.Errorf("分钟 %s 不属于 %s", bar.Time, d.Date)
		}
	}
	date := day.Format("20060102")
	load := sync.OnceValues(func() (*TradeResp, error) {
		if d.LoadTrades == nil {
			return nil, errors.New("分笔查询不能为空")
		}
		r, err := d.LoadTrades()
		if err != nil {
			return nil, err
		}
		if r == nil {
			return nil, errors.New("分笔响应为空")
		}
		// 实时分笔没有交易日，历史分笔必须与请求日一致。
		if r.Date == "" && date == time.Now().In(rules.MinuteLocation(protocol.Location())).Format("20060102") {
			return r, r.checkTradeDay("")
		}
		if err := r.checkTradeDay(date); err != nil {
			return nil, err
		}
		return r, nil
	})
	ctx := &protocol.MinuteContext{Instrument: d.Instrument, Date: d.Date, Bars: d.Bars}
	ctx.Trades = sync.OnceValues(func() ([]protocol.MinuteTrade, error) {
		resp, err := load()
		if err != nil {
			return nil, err
		}
		out := make([]protocol.MinuteTrade, len(resp.List))
		// 历史分笔已经按请求日换算。实时分笔只在中间件副本上借用分钟日期。
		convert := resp.Date == "" && rules.MinuteLocation(nil) != nil
		for j, tr := range resp.List {
			out[j] = protocol.MinuteTrade{Time: tr.Time, Volume: tr.Volume}
			if convert {
				at, err := time.Parse(time.TimeOnly, tr.Time)
				if err != nil {
					return nil, fmt.Errorf("第 %d 条实时分笔: %w", j+1, err)
				}
				out[j].Time, err = rules.TradeTime(day, at.Hour(), at.Minute(), at.Second())
				if err != nil {
					return nil, fmt.Errorf("第 %d 条实时分笔: %w", j+1, err)
				}
			}
			if tr.Price != nil {
				price := *tr.Price
				out[j].Price = &price
			}
			if tr.Amount != nil {
				amount := *tr.Amount
				out[j].Amount = &amount
			}
		}
		return out, nil
	})
	split := func() error {
		if d.First == nil {
			return nil
		}
		rule, err := rules.Auction(d.Instrument.Exchange)
		if err != nil {
			return err
		}
		for j, bar := range ctx.Bars {
			if bar.Time != d.First.Time {
				continue
			}
			at := rule.Start(bar.Time)
			if at == bar.Time {
				return nil
			}
			if j > 0 && ctx.Bars[j-1].Time == at {
				return fmt.Errorf("拆分竞价前已经存在分钟 %s", at)
			}
			if rules.Minute.VolumeScale <= 0 {
				return fmt.Errorf("%s 的分钟线成交量倍率无效", d.Instrument)
			}
			tr, err := load()
			if err != nil {
				return err
			}
			auction, first := splitAuction(rule, rules.Minute.VolumeScale, at, withMinute(*d.First, bar), tr.List)
			d.auction, d.First, d.auctionIndex = &auction, &first, j
			ctx.Bars[j] = minuteBar(first)
			ctx.Bars = slices.Insert(ctx.Bars, j, minuteBar(auction))
			break
		}
		return nil
	}
	synthesize := func(volume int64) (protocol.Klines, error) {
		route, _ := d.Instrument.Exchange.Route()
		if rules.Protocol != protocol.ProtocolStandard || !route.Session.AuctionMinute() {
			return nil, fmt.Errorf("市场 %d 不支持分笔补线", d.Instrument.Exchange)
		}
		if volume <= 0 {
			return nil, errors.New("补线日成交量必须为正")
		}
		resp, err := load()
		if err != nil {
			return nil, err
		}
		if resp.Date == "" {
			return nil, errors.New("无法使用无交易日的实时分笔补历史分钟")
		}
		raw, err := resp.StandardResponse()
		if err != nil {
			return nil, err
		}
		return raw.List.CheckedMinutes(date, volume, *rules)
	}
	var fallback func() error
	if fill != nil {
		fallback = func() error { return fill(ctx, synthesize) }
	}
	if err := rules.MinuteMiddlewares.Run(ctx, split, fallback); err != nil {
		return err
	}
	d.Bars = ctx.Bars
	return nil
}

func minuteBar(k Kline) protocol.MinuteBar {
	return protocol.MinuteBar{Time: k.Time, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, Volume: k.Volume, Amount: k.Amount}
}

func withMinute(k Kline, b protocol.MinuteBar) Kline {
	k.Time, k.Open, k.High, k.Low, k.Close, k.Volume, k.Amount = b.Time, b.Open, b.High, b.Low, b.Close, b.Volume, b.Amount
	return k
}

// StandardDayTrades 按请求日（YYYYMMDD）核对历史分笔，再提取只含时分的标准协议记录。
func (resp *TradeResp) StandardDayTrades(date string) (protocol.Trades, error) {
	if date == "" {
		return nil, errors.New("历史分笔请求日期不能为空")
	}
	if err := resp.checkTradeDay(date); err != nil {
		return nil, err
	}
	raw, err := resp.StandardResponse()
	if err != nil {
		return nil, err
	}
	return raw.List, nil
}

func (resp *TradeResp) checkTradeDay(date string) error {
	if resp == nil || resp.Date != date {
		return fmt.Errorf("分笔响应与请求交易日 %s 不符", date)
	}
	for i := range resp.List {
		if resp.List[i].Date != date {
			return fmt.Errorf("第 %d 条分笔交易日 %q 与请求日 %s 不符", i+1, resp.List[i].Date, date)
		}
	}
	return nil
}
