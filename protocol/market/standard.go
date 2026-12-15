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

func fundRules() InstrumentRules {
	rules := standardSecurityInfo(SecurityFund)
	rules.Quote.UseCodeDecimals = false
	rules.Quote.PriceDecimals = 3
	// 沪深 ETF/LOF 分时以厘编码，标准分时解码器统一按分换算。
	rules.TimeShare.PriceDivisor = 10
	return rules
}

func standardSecurityInfo(kind SecurityKind) InstrumentRules {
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
	switch kind {
	case SecurityIndex:
		info.Quote.NoDepth = true
		info.Kind = KindIndex
		info.Minute.VolumeScale = 0
		info.IntradayFields.Volume = false
		info.TimeShare = TickRule{Supported: true, Fields: Fields{Price: true, Amount: true}, AmountScale: 10_000, PriceDivisor: 1}
		info.Trade = TickRule{Supported: true, Fields: Fields{Price: true, Amount: true}, AmountScale: 100, PriceDivisor: 1}
	case SecurityBlock:
		info.Quote.NoDepth = true
		info.Kind = KindIndex
		info.Day.VolumeScale, info.Minute.VolumeScale, info.LongVolumeScale = 1, 1, 1
	case SecurityBond:
		info.setTickVolume(BondsPerLot)
		// 类型 4 保留十张一手，类型 9 和周月季年线只提供千张粒度。
		info.Day = KlineInfo{TypeKlineDay2, BondsPerLot}
		info.Minute.VolumeScale = BondsPerLot
		info.LongVolumeScale = 100 * BondsPerLot
		info.StandardMinuteVolumeDivisor = 1
		info.TimeShare.PriceDivisor, info.Trade.PriceDivisor = 100, 10
		info.Quote.UseCodeDecimals = true
	case SecurityFund:
		info.Trade.PriceDivisor = 10
		info.Quote.UseCodeDecimals = true
	case SecurityOther:
		info.Quote.UseCodeDecimals = true
	}
	return info
}
