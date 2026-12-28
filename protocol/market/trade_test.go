package market

import "testing"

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
	preserveRegistry(t)
	if TradeNatureOf(ExchangeKG) != TradeHK || TradeNatureOf(ExchangeCFFO) != TradeFutures || TradeNatureOf(ExchangeCZCO) != TradeFutures {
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
		{MarketKG, ExchangeKG, []TradeNature{TradeHK}, TradeHK},
		{MarketDCEO, ExchangeDCEO, []TradeNature{TradeHK, TradeFutures}, TradeNeutral},
		{"czco", ExchangeCZCO, []TradeNature{TradeHK}, TradeHK},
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
