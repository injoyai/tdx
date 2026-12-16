// Package route 供协议入口和 Client 共用同一次证券解析结果。
package route

import (
	"fmt"

	"github.com/injoyai/tdx/v2/protocol/market"
)

// Result 中有确定的证券，或有需要连接确认的候选市场。
type Result struct {
	Protocol   market.MarketProtocol
	Instrument market.Instrument
	Pending    *market.InstrumentLookup
}

func Parse(code string) (Result, error) {
	var lookup *market.InstrumentLookup
	i, err := market.ResolveInstrument(code, func(l market.InstrumentLookup) (market.InstrumentSnapshot, error) {
		lookup = &l
		return market.InstrumentSnapshot{}, nil
	})
	if lookup == nil {
		if err != nil {
			return Result{}, err
		}
		r, ok := i.Exchange.Route()
		if !ok {
			return Result{}, fmt.Errorf("行情市场 %d 尚未接入统一 Client", i.Exchange)
		}
		return Result{Instrument: i, Protocol: r.Protocol}, nil
	}
	// 即使已有归属，也要核对所有候选的协议。
	result := Result{Instrument: i}
	for _, ex := range lookup.Exchanges {
		r, ok := ex.Route()
		if !ok {
			return Result{}, fmt.Errorf("候选行情市场 %d 尚未接入统一 Client", ex)
		}
		if result.Protocol != "" && result.Protocol != r.Protocol {
			return Result{}, fmt.Errorf("%s 的候选市场协议不一致（%s），请显式指定市场", lookup, lookup.Candidates())
		}
		result.Protocol = r.Protocol
	}
	if err != nil {
		// 标准连接没有报价探测入口，协议可确定，查询仍须返回缺少快照的原始错误。
		if result.Protocol == market.ProtocolStandard {
			return result, err
		}
		result.Pending = lookup
	}
	return result, nil
}
