package market

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

const (
	MarketHK       ID       = "hk/stock"
	MarketHKFund   ID       = "hk/fund"
	MarketHKIndex  ID       = "hk/index"
	ExchangeHK     Exchange = 31
	ExchangeHKFund Exchange = 49
	ExchangeHI     Exchange = 27
)

var hkProducts = productRules{
	{ExchangeHK, nil, hkEquityRules(SecurityStock)},
	{ExchangeHKFund, nil, hkEquityRules(SecurityFund)},
	{ExchangeHI, nil, hkIndexRules()},
}

type hk struct{ assignmentTable }

var _ Market = (*hk)(nil)

func (*hk) Info() MarketInfo {
	return MarketInfo{
		Prefix: "hk", Name: "香港交易所", TimeZone: "Asia/Hong_Kong", CloseTime: "16:10",
		Products: hkProducts.info(),
		Routes: []RouteInfo{
			{ID: MarketHK, Exchange: ExchangeHK, Name: "香港交易所", Protocol: ProtocolExtended, CodeSource: CodeListExtended, Snapshot: true, QuoteListCategory: 2},
			{ID: MarketHKFund, Exchange: ExchangeHKFund, Name: "香港基金", Protocol: ProtocolExtended, CodeSource: CodeListExtended, Snapshot: true, QuoteListCategory: 2},
			{ID: MarketHKIndex, Exchange: ExchangeHI, Name: "港股指数", Protocol: ProtocolExtended, CodeSource: CodeListExtended},
		},
	}
}

func (m *hk) Resolve(code Code, snapshot InstrumentSnapshot) (Instrument, error) {
	switch code.Exchange {
	case ExchangeHK, ExchangeHKFund:
		if isHKCode(code.Symbol) {
			if !code.explicit {
				return snapshot.Resolve(InstrumentLookup{
					Code: code.Symbol, Exchanges: []Exchange{ExchangeHK, ExchangeHKFund},
					Prefix: "hk", owner: m,
				})
			}
			return Instrument{Exchange: code.Exchange, Code: code.Symbol}, nil
		}
		if code.Exchange == ExchangeHKFund || code.explicit {
			return validateInstrument(code.Exchange, code, false)
		}
		code.Exchange = ExchangeHI
	case ExchangeHI:
	default:
		return Instrument{}, fmt.Errorf("行情市场 %d 不属于 hk", code.Exchange)
	}
	letter, _, valid := symbolParts(code.Symbol, "")
	code.Symbol = strings.ToUpper(code.Symbol)
	return validateInstrument(ExchangeHI, code, valid && letter)
}

func (*hk) Rules(i Instrument) (InstrumentRules, error) {
	if rules, ok := hkProducts.lookup(i); ok {
		return rules, nil
	}
	return InstrumentRules{}, fmt.Errorf("行情市场 %d 不属于 hk", i.Exchange)
}

func hkEquityRules(kind SecurityKind) InstrumentRules {
	rules := equityRules(SharesPerLot, 10_000)
	rules.Security = kind
	rules.Trade.Nature = TradeHK
	return rules
}

func hkIndexRules() InstrumentRules {
	rules := ExtendedRules(SecurityIndex)
	const million = 1_000_000
	rules.DayAmountScale, rules.MinuteAmountScale, rules.LongAmountScale, rules.RangeAmountScale = million, million, million, million
	rules.DayFields = Fields{Price: true, Amount: true}
	rules.IntradayFields, rules.LongFields = rules.DayFields, rules.DayFields
	return rules
}

func (m *hk) probe(ctx context.Context, lookup InstrumentLookup, query func() (Exchange, error)) (Exchange, error) {
	// 防止修改公开的候选列表后将单边报价写入共享表。
	if lookup.Prefix != "hk" || !isHKCode(lookup.Code) ||
		!slices.Equal(lookup.Exchanges, []Exchange{ExchangeHK, ExchangeHKFund}) {
		return 0, fmt.Errorf("无效的香港证券查询 %s", lookup)
	}
	return m.assignmentTable.resolve(ctx, lookup.Code, query)
}

func (m *hk) configureStore(store AssignmentStore) error {
	// 旧文件中，同代码的名录归属优先于探测结果。
	return m.useStore(store, "hk", isHKStockOrFund, "hk-probes", "hk-instruments")
}

func (m *hk) importAssignments(items []Instrument) error {
	changes := make(map[string]Exchange)
	for _, item := range items {
		if isHKStockOrFund(item.Code, item.Exchange) {
			changes[item.Code] = item.Exchange
		}
	}
	return m.merge(changes)
}

func isHKCode(code string) bool { return len(code) == 5 && isDigits(code) }

func isHKStockOrFund(code string, exchange Exchange) bool {
	return (exchange == ExchangeHK || exchange == ExchangeHKFund) && isHKCode(code)
}

func init() { registerMarket(&hk{}) }
