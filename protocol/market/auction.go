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

// Split 按时段汇总竞价分笔，从原生首分钟扣除竞价量额和单数。
// 分笔与分钟线的采样精度不同，不要求整分钟分笔能还原原生行情。
func (a *AuctionRule) Split(v AuctionBar, trades iter.Seq[AuctionTrade]) (AuctionBar, AuctionBar) {
	var auction, continuous AuctionBar
	var total big.Rat
	open, first := a.open+":00", a.first+":00"
	for trade := range trades {
		if trade.Time >= first {
			break
		}
		if trade.Time < auctionStartTime || trade.Volume <= 0 || trade.Price == nil ||
			!(*trade.Price > 0) || math.IsInf(*trade.Price, 0) {
			continue
		}
		if trade.Time < open {
			auction.addTrade(trade)
			total.Add(&total, minuteTradeAmount(trade))
		} else {
			continuous.addTrade(trade)
		}
	}
	if auction.Volume == 0 {
		return AuctionBar{Amount: new(float64)}, v
	}

	amount, _ := total.Float64()
	auction.Amount = &amount
	if continuous.Volume == 0 {
		continuous = v
	} else {
		// 原生收盘价和竞价区间外的极值属于连续成交，采样分笔可能漏掉这些价格。
		continuous.Close = v.Close
		continuous.High = max(continuous.High, v.Close)
		continuous.Low = min(continuous.Low, v.Close)
		if v.High > auction.High {
			continuous.High = max(continuous.High, v.High)
		}
		if v.Low < auction.Low {
			continuous.Low = min(continuous.Low, v.Low)
		}
	}
	continuous.Volume = max(0, v.Volume-auction.Volume)
	continuous.Order = max(0, v.Order-auction.Order)
	if v.Amount != nil {
		rest := max(0, *v.Amount-amount)
		// 单一成交价时，小额余量可以精确计算。原生总额的舍入差仍由较大的一侧承担。
		if v.High == v.Low && v.High == auction.Open && auction.Volume >= continuous.Volume {
			remainder := minuteTradeAmount(AuctionTrade{Price: &auction.Open, Volume: continuous.Volume})
			encoded, _ := new(big.Rat).Add(&total, remainder).Float32()
			if float64(encoded) == *v.Amount {
				rest, _ = remainder.Float64()
				amount = *v.Amount - rest
			}
		}
		continuous.Amount = &rest
	}
	return auction, continuous
}

func (bar *AuctionBar) addTrade(trade AuctionTrade) {
	price := *trade.Price
	if bar.Volume == 0 {
		bar.Open, bar.High, bar.Low = price, price, price
	}
	bar.High = max(bar.High, price)
	bar.Low = min(bar.Low, price)
	bar.Close = price
	bar.Volume += trade.Volume
	bar.Order += trade.Order
}

func minuteTradeAmount(trade AuctionTrade) *big.Rat {
	if trade.Amount != nil && *trade.Amount >= 0 && !math.IsInf(*trade.Amount, 0) {
		return new(big.Rat).SetFloat64(*trade.Amount)
	}
	const millsPerYuan = 1000
	units := math.Round(*trade.Price * millsPerYuan)
	price := big.NewRat(int64(units), millsPerYuan)
	return price.Mul(price, new(big.Rat).SetInt64(trade.Volume))
}
