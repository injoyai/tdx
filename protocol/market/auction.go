package market

import (
	"fmt"
	"iter"
	"math"
	"math/big"
	"strings"
)

// AuctionRule 描述从连续交易首分钟拆出集合竞价的规则。
type AuctionRule struct {
	open, first string
}

// SupportsAuction 只判断品种和交易时段是否支持竞价拆分。
func (m InstrumentRules) SupportsAuction(session TradingSession) bool {
	return m.AuctionMinute && m.Protocol == ProtocolStandard && session.AuctionMinute() &&
		m.Kline(TypeKlineMinute, KlinePage).Supported
}

// NewAuctionRule 根据品种能力和交易时段构造规则，供显式拆分使用。
func NewAuctionRule(exchange Exchange, rules InstrumentRules) (*AuctionRule, error) {
	route, _ := exchange.Route()
	if !rules.SupportsAuction(route.Session) {
		return nil, fmt.Errorf("市场 %d 的分钟线或交易时段不支持竞价拆分", exchange)
	}
	first, err := route.Session.HourMinute(0)
	if err != nil {
		return nil, err
	}
	open := route.Session.Open
	return &AuctionRule{open: fmt.Sprintf("%02d:%02d", open/60, open%60), first: first}, nil
}

// Start 返回一根原生分钟拆分后的最早时间。
func (a *AuctionRule) Start(at string) string {
	if a != nil {
		if day, ok := strings.CutSuffix(at, " "+a.first); ok {
			return day + " " + a.open
		}
	}
	return at
}

// AuctionBar 与 AuctionTrade 只使用统一业务量，金额为 nil 表示来源未提供。
type AuctionBar struct {
	Open, High, Low, Close float64
	Volume                 int64
	Amount                 *float64
	Order                  int // 成交单数，来源未提供时为 0
}

// AuctionTrade 为拆分首分钟所需的统一分笔字段。
type AuctionTrade struct {
	Time   string // HH:MM:SS
	Price  *float64
	Volume int64
	Amount *float64
	Order  int // 成交单数，来源未提供时为 0
}

var auctionStartTime = fmt.Sprintf("%02d:%02d:00", domesticAuctionStart/60, domesticAuctionStart%60)

// Split 从 09:25 起按时间顺序核对首分钟，返回竞价和连续成交。无法核对时保留原生记录。
func (a *AuctionRule) Split(v AuctionBar, trades iter.Seq[AuctionTrade]) (AuctionBar, AuctionBar) {
	zero := 0.0
	empty := AuctionBar{Amount: &zero}
	equal := func(x, y float64) bool { return math.Abs(x-y) <= 1e-9 }
	var auction, continuous AuctionBar
	var auctionTotal *big.Rat
	var continuousTotal big.Rat
	var flat bool
	open, first := a.open+":00", a.first+":00"
	for trade := range trades {
		if trade.Time < auctionStartTime {
			continue
		}
		if trade.Time >= first {
			break
		}
		if trade.Price == nil || !(*trade.Price > 0) || math.IsInf(*trade.Price, 0) ||
			trade.Volume <= 0 || trade.Volume > v.Volume-auction.Volume-continuous.Volume {
			return empty, v
		}
		price := *trade.Price
		turnover := minuteTradeAmount(trade)
		if turnover == nil {
			return empty, v
		}
		if auctionTotal == nil {
			if trade.Time >= open || !equal(v.Open, price) {
				return empty, v
			}
			auction = AuctionBar{Open: price, High: price, Low: price, Close: price, Volume: trade.Volume, Order: trade.Order}
			auctionTotal = turnover
			flat = equal(v.High, price) && equal(v.Low, price) && equal(v.Close, price)
			continue
		}
		if trade.Time < open || (flat && !equal(price, auction.Open)) {
			return empty, v
		}
		if continuous.Volume == 0 {
			continuous.Open, continuous.High, continuous.Low = price, price, price
		}
		continuous.High = max(continuous.High, price)
		continuous.Low = min(continuous.Low, price)
		continuous.Close = price
		continuous.Volume += trade.Volume
		continuousTotal.Add(&continuousTotal, turnover)
	}
	if auctionTotal == nil {
		return empty, v
	}
	remaining := v.Volume - auction.Volume
	if flat {
		// 四价均为竞价时，缺少分笔的余量也只能以该价格成交。
		if gap := remaining - continuous.Volume; gap > 0 {
			turnover := minuteTradeAmount(AuctionTrade{Price: &auction.Open, Volume: gap})
			if turnover == nil {
				return empty, v
			}
			continuousTotal.Add(&continuousTotal, turnover)
		}
		continuous = v
		continuous.Volume = remaining
	} else if continuous.Volume != remaining || !equal(continuous.Close, v.Close) ||
		!equal(max(continuous.High, auction.Open), v.High) || !equal(min(continuous.Low, auction.Open), v.Low) {
		return empty, v
	}
	amount, _ := auctionTotal.Float64()
	rest, _ := continuousTotal.Float64()
	if math.IsInf(amount, 0) || math.IsInf(rest, 0) {
		return empty, v
	}
	if v.Amount != nil {
		// float32 只编码整根分钟的总额。把这一次舍入留在金额较大的部分。
		encoded, _ := new(big.Rat).Add(auctionTotal, &continuousTotal).Float32()
		if math.IsInf(*v.Amount, 0) || float64(encoded) != *v.Amount {
			return empty, v
		}
		if amount >= rest {
			amount = *v.Amount - rest
		} else {
			rest = *v.Amount - amount
		}
		continuous.Amount = &rest
	}
	auction.Amount = &amount
	continuous.Order = max(0, v.Order-auction.Order)
	return auction, continuous
}

func minuteTradeAmount(trade AuctionTrade) *big.Rat {
	if trade.Amount != nil {
		if *trade.Amount < 0 {
			return nil
		}
		return new(big.Rat).SetFloat64(*trade.Amount)
	}
	const millsPerYuan = 1000
	units := math.Round(*trade.Price * millsPerYuan)
	if !(units >= 1 && units < 1<<63) {
		return nil
	}
	price := big.NewRat(int64(units), millsPerYuan)
	return price.Mul(price, new(big.Rat).SetInt64(trade.Volume))
}
