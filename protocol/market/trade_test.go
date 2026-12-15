package market

import (
	"maps"
	"slices"
	"testing"
)

type tradeMarket struct {
	Market
	nature TradeNature
}

func (m tradeMarket) Match(code string) bool {
	if code == "" {
		panic("empty code passed to Match")
	}
	return m.Market.Match(code)
}

func (m tradeMarket) Rules(i Instrument) (InstrumentRules, error) {
	rules, err := m.Market.Rules(i)
	rules.Trade.Nature = m.nature
	return rules, err
}

func TestTradeNatureWithoutCode(t *testing.T) {
	// 临时注册有原始协议默认值的编号，结束后恢复注册表。
	marketMu.RLock()
	prefixes, routes := maps.Clone(prefixMarkets), maps.Clone(marketRoutes)
	products, exchanges := maps.Clone(productMarkets), maps.Clone(exchangeRoutes)
	ids, instruments := slices.Clone(markets), slices.Clone(instrumentExchanges)
	marketMu.RUnlock()
	t.Cleanup(func() {
		marketMu.Lock()
		defer marketMu.Unlock()
		prefixMarkets, marketRoutes = prefixes, routes
		productMarkets, exchangeRoutes = products, exchanges
		markets, instrumentExchanges = ids, instruments
	})
	if TradeNatureOf(48) != TradeHK || TradeNatureOf(ExchangeCFFO) != TradeFutures {
		t.Fatal("unexpected trade nature before registration")
	}
	for _, tc := range []struct {
		id      ID
		ex      Exchange
		natures []TradeNature
		want    TradeNature
	}{
		{"tradesingle", 216, []TradeNature{TradeHK}, TradeHK},
		{"tradeshared", 217, []TradeNature{TradeHK, TradeHK}, TradeHK},
		{"trademixed", 218, []TradeNature{TradeHK, TradeFutures, TradeHK}, TradeNeutral},
		{"tradehk", 48, []TradeNature{TradeHK, TradeFutures}, TradeNeutral},
		{"cffo", ExchangeCFFO, []TradeNature{TradeHK}, TradeHK},
	} {
		if _, ok := tc.id.Exchange(); !ok {
			var objects []Market
			for j, nature := range tc.natures {
				kind := [...]SecurityKind{SecurityStock, SecurityFund, SecurityIndex}[j]
				m, err := New(Definition{Key: tc.id, Exchange: tc.ex, Security: kind, CodePattern: string(kind)})
				if err != nil {
					t.Fatal(err)
				}
				objects = append(objects, tradeMarket{m, nature})
			}
			if err := Register(objects...); err != nil {
				t.Fatal(err)
			}
		}
		if got := TradeNatureOf(tc.ex); got != tc.want {
			t.Errorf("%s: default trade nature = %d, want %d", tc.id, got, tc.want)
		}
		rules, ok := (Instrument{Exchange: tc.ex}).Rules()
		if ok != (len(tc.natures) == 1) || (ok && rules.Trade.Nature != tc.want) {
			t.Errorf("%s: rules without code: ok=%v nature=%d", tc.id, ok, rules.Trade.Nature)
		}
	}
}
