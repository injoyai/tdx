package tdx

import (
	"errors"
	"fmt"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
	"github.com/injoyai/tdx/v2/protocol/market"
)

// SplitAuction 从原生首分钟拆出开盘集合竞价和连续成交，不查询行情或修改输入。
// trades 须为同一证券、同一交易日按时间升序排列的分笔，实时分笔的日期由调用方确认。
// 无竞价或量价无法核对时，返回零量额的竞价占位和原首分钟。
func SplitAuction(i protocol.Instrument, first Kline, trades []Trade) (auction, continuous Kline, err error) {
	rules, ok := i.Rules()
	if !ok {
		return Kline{}, Kline{}, fmt.Errorf("市场 %d 缺少品种规则", i.Exchange)
	}
	rule, err := market.NewAuctionRule(i.Exchange, rules)
	if err != nil {
		return Kline{}, Kline{}, err
	}
	at := rule.Start(first.Time)
	if at == first.Time {
		return Kline{}, Kline{}, fmt.Errorf("%s 不是 %s 的连续交易首分钟", first.Time, i)
	}
	if rules.Minute.VolumeScale <= 0 {
		return Kline{}, Kline{}, fmt.Errorf("%s 的分钟线成交量倍率无效", i)
	}
	stamp, err := time.Parse(protocol.TimeLayout, first.Time)
	if err != nil {
		return Kline{}, Kline{}, err
	}
	date := stamp.Format("20060102")
	for j, tr := range trades {
		if tr.Date != "" && tr.Date != date {
			return Kline{}, Kline{}, fmt.Errorf("第 %d 条分笔交易日 %q 与首分钟日期 %s 不符", j+1, tr.Date, date)
		}
	}
	auction, continuous = splitAuction(rule, rules.Minute.VolumeScale, at, first, trades)
	return auction, continuous, nil
}

// 按需向市场规则传入首分钟分笔，避免复制整日记录。
func splitAuction(rule *market.AuctionRule, minuteScale int64, at string, v Kline, trades []Trade) (Kline, Kline) {
	first := market.AuctionBar{
		Open: v.Open, High: v.High, Low: v.Low, Close: v.Close, Volume: v.Volume, Amount: v.Amount,
	}
	if v.Standard != nil {
		first.Order = v.Standard.Order
	}
	auction, continuous := rule.Split(first, func(yield func(market.AuctionTrade) bool) {
		for _, tr := range trades {
			tick := market.AuctionTrade{Time: tr.Time, Price: tr.Price, Volume: tr.Volume, Amount: tr.Amount}
			if tr.Standard != nil {
				tick.Order = tr.Standard.Number
			}
			if !yield(tick) {
				break
			}
		}
	})
	// 业务量经过修正后，拆出的协议量仍不能超过原首分钟。
	volume := auction.Volume / minuteScale
	if auction.Volume == 0 || (v.Standard != nil && volume > v.Standard.Volume) {
		empty := Kline{Time: at, Amount: new(float64)}
		if v.Standard != nil {
			// 沿用空分笔的无价标记，前收不作为竞价价格。
			empty.Standard = protocol.Trades(nil).Kline(v.Standard.Time.Add(-time.Minute), 0)
			empty.Standard.Last = v.Standard.Last
		}
		return empty, v
	}
	bar := Kline{
		Time: at, Open: auction.Open, High: auction.High, Low: auction.Low, Close: auction.Close,
		Volume: auction.Volume, Amount: auction.Amount,
	}
	rest := v
	rest.Open, rest.High, rest.Low, rest.Close = continuous.Open, continuous.High, continuous.Low, continuous.Close
	rest.Volume, rest.Amount = continuous.Volume, continuous.Amount
	if v.Standard == nil {
		return bar, rest
	}
	bar.Standard = &protocol.Kline{
		Time: v.Standard.Time.Add(-time.Minute), Last: v.Standard.Last, Volume: volume, Amount: *auction.Amount, Order: auction.Order,
		Open: auction.Open, High: auction.High, Low: auction.Low, Close: auction.Close,
	}
	standard := *v.Standard
	standard.Last = auction.Close
	standard.Open, standard.High, standard.Low, standard.Close = rest.Open, rest.High, rest.Low, rest.Close
	standard.Volume -= volume
	standard.Order = continuous.Order
	if rest.Amount != nil {
		standard.Amount = *rest.Amount
	} else {
		standard.Amount = max(0, standard.Amount-*auction.Amount)
	}
	rest.Standard = &standard
	return bar, rest
}

// StandardDayTrades 按请求日（YYYYMMDD）核对历史分笔，再提取只含时分的标准协议记录。
func (resp *TradeResp) StandardDayTrades(date string) (protocol.Trades, error) {
	if date == "" {
		return nil, errors.New("历史分笔请求日期不能为空")
	}
	if resp == nil || resp.Date != date {
		return nil, fmt.Errorf("分笔响应与请求交易日 %s 不符", date)
	}
	for i := range resp.List {
		if resp.List[i].Date != date {
			return nil, fmt.Errorf("第 %d 条分笔交易日 %q 与请求日 %s 不符", i+1, resp.List[i].Date, date)
		}
	}
	raw, err := resp.StandardResponse()
	if err != nil {
		return nil, err
	}
	return raw.List, nil
}
