package market

import "time"

// SecurityKind describes a security within its market.
type SecurityKind string

const (
	SecurityStock  SecurityKind = "stock"
	SecurityBShare SecurityKind = "bshare"
	SecurityIndex  SecurityKind = "index"
	SecurityFund   SecurityKind = "fund"
	SecurityBond   SecurityKind = "bond"
	SecurityBlock  SecurityKind = "block"
	SecurityFuture SecurityKind = "future"
	SecurityOther  SecurityKind = "other"
)

// StandardRules returns the common standard protocol rules used by raw decoders.
func StandardRules() InstrumentRules {
	r := standardBaseRules(SecurityOther)
	r.Quote.UseCodeDecimals = true
	return r
}

// domestic 提供沪深北共用的代码语法和默认规则。每个品类自己声明号段和行情规则。
type domestic struct{}

const domesticCodeLen = 6

func (domestic) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(code.Exchange, code, len(code.Symbol) == domesticCodeLen && isDigits(code.Symbol))
}

func (domestic) defaults() routeDefaults {
	return routeDefaults{shortCodes: true, unclassified: unclassifiedRules}
}

func unclassifiedRules() InstrumentRules {
	rules := StandardRules()
	// 未知品种仍可进入名录，不能推测成交量单位。
	rules.Day.VolumeScale, rules.Minute.VolumeScale, rules.LongVolumeScale = 0, 0, 0
	rules.setTickVolume(0)
	return rules.withLunchFix()
}

// 午休修正只适用于确认有错标的分钟数据，不能对所有标准协议市场默认启用。
func (m InstrumentRules) withLunchFix() InstrumentRules {
	m.fixLunch = true
	return m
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
		Finance: true, FinanceSharesScale: 10_000, FinanceAmountScale: 1_000,
	}
	info.setTickVolume(SharesPerLot)
	return info
}

// StockRules 返回标准股票的基础规则。
func StockRules() InstrumentRules {
	rules := standardBaseRules(SecurityStock)
	rules.AuctionMinute = true
	return rules
}

// IndexRules 返回标准指数的基础规则。
func IndexRules() InstrumentRules {
	rules := standardBaseRules(SecurityIndex)
	rules.Quote.NoDepth = true
	rules.Kind = KindIndex
	rules.Minute.VolumeScale = 0
	rules.IntradayFields.Volume = false
	rules.TimeShare = TickRule{Supported: true, Fields: Fields{Price: true, Amount: true}, AmountScale: 10_000, PriceDivisor: 1}
	rules.Trade = TickRule{Supported: true, Fields: Fields{Price: true, Amount: true}, AmountScale: 100, PriceDivisor: 1}
	return rules
}

// BondRules 返回标准可转债的基础规则。
func BondRules() InstrumentRules {
	rules := standardBaseRules(SecurityBond)
	rules.Finance = false
	rules.setTickVolume(BondsPerLot)
	// 类型 4 精确到十张一手，旧类型 9 和周月季年线只提供千张粒度。
	rules.Day = KlineInfo{TypeKlineDay2, BondsPerLot}
	rules.Minute.VolumeScale = BondsPerLot
	rules.LongVolumeScale = 100 * BondsPerLot
	rules.Day9VolumeScale = 100 * BondsPerLot
	rules.StandardMinuteVolumeDivisor = 1
	rules.TimeShare.PriceDivisor, rules.Trade.PriceDivisor = 100, 10
	rules.Quote.UseCodeDecimals = true
	return rules
}

// FundRules 返回标准基金的基础规则。
func FundRules() InstrumentRules {
	rules := standardBaseRules(SecurityFund)
	rules.AuctionMinute = true
	rules.Trade.PriceDivisor = 10
	rules.Quote.UseCodeDecimals = true
	return rules
}

func domesticFundRules() InstrumentRules {
	rules := FundRules()
	// 沪深基金固定三位小数，分时以厘编码，标准分时解码器按分换算。
	rules.Quote.UseCodeDecimals = false
	rules.Quote.PriceDecimals = 3
	rules.TimeShare.PriceDivisor = 10
	return rules
}
