package market

import "time"

// SecurityKind describes a security within its market.
type SecurityKind string

const (
	SecurityStock  SecurityKind = "stock"
	SecurityIndex  SecurityKind = "index"
	SecurityFund   SecurityKind = "fund"
	SecurityBond   SecurityKind = "bond"
	SecurityBlock  SecurityKind = "block"
	SecurityFuture SecurityKind = "future"
	SecurityOther  SecurityKind = "other"
)

// StandardRules returns the common standard protocol rules used by raw decoders.
func StandardRules() InstrumentRules { return standardSecurityInfo(SecurityOther) }

// StandardRulesFor returns the standard defaults for the specified security kind.
func StandardRulesFor(kind SecurityKind) InstrumentRules { return standardSecurityInfo(kind) }

func (products productRules) domesticRules(i Instrument, exchange Exchange) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, exchange); err != nil {
		return InstrumentRules{}, err
	}
	rules, ok := products.lookup(i)
	if !ok {
		// 保留标准报文布局和数量字段。没有匹配的品种规则时，不能假定数量单位为百股。
		rules = StandardRules()
		rules.Day.VolumeScale, rules.Minute.VolumeScale, rules.LongVolumeScale = 0, 0, 0
		rules.setTickVolume(0)
	}
	rules.fixLunch = true
	return rules, nil
}

// KlineTimeFix 返回合页后用于相邻三根 K 线的时间修正函数，nil 表示保留报文时间。
// 输入须按报文时间升序去重。仅在前后两根恰好跨过午休时，才能确认上午末根错标。
func (m InstrumentRules) KlineTimeFix(category uint8) func(prev, current, next time.Time) time.Time {
	step := time.Duration(intradayMinutes(category)) * time.Minute
	if !m.fixLunch || m.Protocol != ProtocolStandard || step == 0 {
		return nil
	}
	session := DomesticSession
	return func(prev, current, next time.Time) time.Time {
		if current.Hour()*60+current.Minute() != session.LunchEnd || current.Second() != 0 || current.Nanosecond() != 0 {
			return current
		}
		closeAM := current.Add(-time.Duration(session.LunchEnd-session.LunchStart) * time.Minute)
		if prev.Equal(closeAM.Add(-step)) && next.Equal(current.Add(step)) {
			return closeAM
		}
		return current
	}
}

func standardBaseRules(kind SecurityKind) InstrumentRules {
	info := InstrumentRules{
		Protocol:       ProtocolStandard,
		Security:       kind,
		KlinePeriods:   AllPeriods,
		RangePeriods:   1 << TypeKlineMinute,
		DayFields:      Fields{Price: true, Volume: true, Amount: true},
		IntradayFields: Fields{Price: true, Volume: true, Amount: true},
		LongFields:     Fields{Price: true, Volume: true, Amount: true},
		Quote:          QuoteRule{Supported: true, Fields: Fields{Price: true, Volume: true}},
		Kind:           KindStock,
		Day:            KlineInfo{TypeKlineDay, SharesPerLot}, Minute: KlineInfo{TypeKlineMinute, SharesPerLot},
		LongVolumeScale:             SharesPerLot,
		TimeShare:                   TickRule{Supported: true, Fields: Fields{Price: true, Volume: true}, PriceDivisor: 1},
		Trade:                       TickRule{Supported: true, Fields: Fields{Price: true, Volume: true}, PriceDivisor: 1},
		StandardMinuteVolumeDivisor: SharesPerLot,
		// 股本为万股，资产、收入和现金流等金额以千元编码。
		FinanceSharesScale: 10_000, FinanceAmountScale: 1_000,
	}
	info.setTickVolume(SharesPerLot)
	return info
}

// 各品种的协议默认值。按实际 Security 读取，直接构造规则或重新分类也能得到相同结果。
var kindDefaults = map[SecurityKind]struct {
	standard          func() InstrumentRules
	auctionMinute     bool
	day9UsesLongScale bool
	noFinance         bool
	minuteClockWrap   bool
}{
	SecurityStock:  {standard: stockRules, auctionMinute: true},
	SecurityFund:   {standard: standardFundRules, auctionMinute: true},
	SecurityIndex:  {standard: indexRules},
	SecurityBond:   {standard: bondRules, day9UsesLongScale: true, noFinance: true},
	SecurityBlock:  {standard: blockRules},
	SecurityFuture: {minuteClockWrap: true},
}

func standardSecurityInfo(kind SecurityKind) InstrumentRules {
	if build := kindDefaults[kind].standard; build != nil {
		return build()
	}
	rules := standardBaseRules(kind)
	rules.Quote.UseCodeDecimals = kind == SecurityOther
	return rules
}

func stockRules() InstrumentRules {
	return standardBaseRules(SecurityStock)
}

func indexRules() InstrumentRules {
	rules := standardBaseRules(SecurityIndex)
	rules.Quote.NoDepth = true
	rules.Kind = KindIndex
	rules.Minute.VolumeScale = 0
	rules.IntradayFields.Volume = false
	rules.TimeShare = TickRule{Supported: true, Fields: Fields{Price: true, Amount: true}, AmountScale: 10_000, PriceDivisor: 1}
	rules.Trade = TickRule{Supported: true, Fields: Fields{Price: true, Amount: true}, AmountScale: 100, PriceDivisor: 1}
	return rules
}

func bondRules() InstrumentRules {
	rules := standardBaseRules(SecurityBond)
	rules.setTickVolume(BondsPerLot)
	// 类型 4 精确到十张一手，旧类型 9 和周月季年线只提供千张粒度。
	rules.Day = KlineInfo{TypeKlineDay2, BondsPerLot}
	rules.Minute.VolumeScale = BondsPerLot
	rules.LongVolumeScale = 100 * BondsPerLot
	rules.StandardMinuteVolumeDivisor = 1
	rules.TimeShare.PriceDivisor, rules.Trade.PriceDivisor = 100, 10
	rules.Quote.UseCodeDecimals = true
	return rules
}

func standardFundRules() InstrumentRules {
	rules := standardBaseRules(SecurityFund)
	rules.Trade.PriceDivisor = 10
	rules.Quote.UseCodeDecimals = true
	return rules
}

func fundRules() InstrumentRules {
	rules := standardFundRules()
	// 沪深 ETF/LOF 固定三位小数，分时以厘编码，标准分时解码器按分换算。
	rules.Quote.UseCodeDecimals = false
	rules.Quote.PriceDecimals = 3
	rules.TimeShare.PriceDivisor = 10
	return rules
}
