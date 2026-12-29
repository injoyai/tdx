package market

type nq struct{}

func (nq) Info() MarketSpec {
	def := exchangeDefs[ExchangeNQ]
	return MarketSpec{
		// 以常规分钟线的末根时刻作为收盘边界。
		Prefix: def.prefix, Name: def.name, TimeZone: "Asia/Shanghai", CloseTime: "15:00",
		Route: RouteInfo{ID: MarketNQ, Exchange: ExchangeNQ, Name: def.name, Protocol: ProtocolExtended, CodeSource: CodeListExtended},
	}
}

func (nq) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	return validateInstrument(ExchangeNQ, code, len(code.Symbol) == 6 && isDigits(code.Symbol))
}

type nqStock struct{ nq }

func (nqStock) Match(code string) bool {
	// 股转名录也含市值指标等非股票代码。
	if len(code) != 6 {
		return false
	}
	return code[:3] == "400" || code[:3] == "430" || code[:2] == "83" || code[:2] == "87" || code[:2] == "92"
}

func (nqStock) Rules(i Instrument) (InstrumentRules, error) {
	return nqRules(i, SecurityStock)
}

type nqBShare struct{ nq }

func (nqBShare) Match(code string) bool {
	return len(code) == 6 && code[:3] == "420"
}

func (nqBShare) Rules(i Instrument) (InstrumentRules, error) {
	return nqRules(i, SecurityBShare)
}

func nqRules(i Instrument, kind SecurityKind) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, ExchangeNQ); err != nil {
		return InstrumentRules{}, err
	}
	// 日内和日线以股计，周线及以上以百股计。成交额保留原币种。
	rules := equityRules(kind, 1, SharesPerLot)
	// 只开放 K 线，底层报价、分时和分笔保留报文数量。
	rules.Quote = QuoteRule{Fields: Fields{Volume: true}, VolumeScale: 1}
	rules.TimeShare = TickRule{Fields: Fields{Volume: true}, VolumeScale: 1}
	rules.Trade = rules.TimeShare
	return rules, nil
}

func init() { registerMarket(nqStock{}, nqBShare{}) }
