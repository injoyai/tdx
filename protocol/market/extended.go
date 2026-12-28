package market

// ExtendedRules returns the common price-only extended K-line rules.
func ExtendedRules(kind SecurityKind) InstrumentRules {
	return InstrumentRules{
		Protocol: ProtocolExtended, Security: kind,
		KlinePeriods: AllPeriods, RangePeriods: 1 << TypeKlineMinute,
		DayFields: Fields{Price: true}, IntradayFields: Fields{Price: true}, LongFields: Fields{Price: true},
		TimeShare: TickRule{PriceDivisor: 1},
		Day:       KlineInfo{Category: TypeKlineDay2}, Minute: KlineInfo{Category: TypeKlineMinute2},
	}
}

func quantityRules(kind SecurityKind, dayVolume, longVolume int64) InstrumentRules {
	rules := ExtendedRules(kind)
	fields := Fields{Price: true, Volume: true}
	rules.DayFields, rules.IntradayFields, rules.LongFields = fields, fields, fields
	rules.Day.VolumeScale, rules.Minute.VolumeScale, rules.LongVolumeScale = dayVolume, dayVolume, longVolume
	rules.Quote = QuoteRule{Supported: true, Fields: fields, VolumeScale: 1}
	rules.TimeShare = TickRule{Supported: true, Fields: fields, PriceDivisor: 1, VolumeScale: 1}
	rules.Trade = TickRule{Supported: true, Fields: fields, PriceDivisor: 1_000, VolumeScale: 1}
	return rules
}

func equityRules(kind SecurityKind, dayVolume, longVolume int64) InstrumentRules {
	rules := quantityRules(kind, dayVolume, longVolume)
	rules.DayFields.Amount, rules.IntradayFields.Amount, rules.LongFields.Amount = true, true, true
	rules.DayAmountScale, rules.MinuteAmountScale, rules.LongAmountScale, rules.RangeAmountScale = 1, 1, 1, 1
	return rules
}

// 每家期货交易所分别注册自己的合约对象，共用代码语法和量价规则。
type future struct {
	allCodes
	id                ID
	exchange          Exchange
	quoteListCategory uint8
}

func (f future) Info() MarketSpec {
	def := exchangeDefs[f.exchange]
	return MarketSpec{
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:30",
		Route: RouteInfo{
			ID: f.id, Exchange: f.exchange, Name: def.name, Protocol: ProtocolExtended,
			CodeSource: CodeListExtended, QuoteListCategory: f.quoteListCategory,
		},
	}
}

func (f future) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	letter, digit, valid := symbolParts(code.Symbol, "")
	return validateInstrument(f.exchange, code, valid && letter && digit)
}

func (f future) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, f.exchange); err != nil {
		return InstrumentRules{}, err
	}
	return futuresRules(SecurityFuture), nil
}

func futuresRules(kind SecurityKind) InstrumentRules {
	rules := quantityRules(kind, 1, 1)
	rules.Trade.Nature = TradeFutures
	rules.MinuteClockWrap = true
	return rules
}
