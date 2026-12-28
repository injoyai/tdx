package market

type prFuture struct{ future }

func (f prFuture) Info() MarketSpec {
	spec := f.future.Info()
	spec.TimeZone, spec.CloseTime = "Asia/Hong_Kong", "16:30"
	return spec
}

func (f prFuture) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, f.exchange); err != nil {
		return InstrumentRules{}, err
	}
	rules := ExtendedRules(SecurityFuture)
	rules.RangePeriods = 0
	// 夜盘、凌晨与日盘共用交易日期，按报文顺序保留跨午夜的分钟线。
	rules.MinuteClockWrap = true
	// 日线和分钟线以张计，周线及以上以百张计。持仓槽不作成交额。
	fields := Fields{Price: true, Volume: true}
	rules.DayFields, rules.IntradayFields, rules.LongFields = fields, fields, fields
	rules.Day.VolumeScale, rules.Minute.VolumeScale, rules.LongVolumeScale = 1, 1, 100
	// 统一接口未开放报价、分时和分笔，底层解码保留原始数量。
	rules.Quote.Fields.Volume, rules.Quote.VolumeScale = true, 1
	rules.TimeShare.Fields.Volume, rules.TimeShare.VolumeScale = true, 1
	rules.Trade.Fields.Volume, rules.Trade.VolumeScale = true, 1
	return rules, nil
}

func init() {
	registerMarket(prFuture{future{id: MarketPR, exchange: ExchangePR}})
}
