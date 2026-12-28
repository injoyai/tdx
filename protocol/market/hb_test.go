package market

import "testing"

func TestHBInstruments(t *testing.T) {
	route, ok := ExchangeHB.Route()
	if !ok || route.ID != MarketHB || route.Exchange != 43 || route.Name != "B股转H股" || route.Protocol != ProtocolExtended ||
		route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 2 {
		t.Fatalf("B股转H股路由错误: %+v", route)
	}
	for _, name := range []string{"hb", "B股转H股", "43"} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeHB {
			t.Errorf("ParseExchange(%q) = %d, %v", name, ex, err)
		}
	}
	for _, symbol := range []string{"299883", "901033"} {
		for _, prefix := range []string{"hb.", "HB/Stock."} {
			i, err := ParseInstrument(prefix + symbol)
			if err != nil || i.Exchange != ExchangeHB || i.Kind() != SecurityStock || i.QueryCode() != "hb."+symbol ||
				i.CodeKey() != "hb/stock."+symbol || i.StorageCode() != symbol {
				t.Fatalf("解析 %s%s: %+v, %v", prefix, symbol, i, err)
			}
		}
	}
	for _, code := range []string{"299883", "hb299883", "43.299883", "hk.299883", "hb.02670", "hb.2998830", "hb.29988A", "hb/bshare.299883"} {
		if i, err := ParseInstrument(code); err == nil {
			t.Errorf("错误接受 %q 为 %v", code, i)
		}
	}
}

func TestHBUnits(t *testing.T) {
	i, err := ParseInstrument("hb.299883")
	if err != nil {
		t.Fatal(err)
	}
	rules, ok := i.Rules()
	if !ok || !rules.Quote.Supported || !rules.TimeShare.Supported || !rules.Trade.Supported ||
		rules.Quote.VolumeScale != 100 || rules.TimeShare.VolumeScale != 100 || rules.Trade.VolumeScale != 100 ||
		rules.Trade.Nature != TradeNeutral || rules.Trade.PriceDivisor != 1000 || rules.TimeShare.PriceDivisor != 1 {
		t.Fatalf("报价、分时或分笔规则错误: %+v", rules)
	}
	for _, tc := range []struct {
		period, wire uint8
		mode         KlineMode
		scale        int64
	}{
		{TypeKlineMinute, TypeKlineMinute2, KlinePage, 1},
		{TypeKlineMinute, TypeKlineMinute, KlineRange, 1},
		{TypeKline5Minute, TypeKline5Minute, KlinePage, 1},
		{TypeKline15Minute, TypeKline15Minute, KlinePage, 1},
		{TypeKline30Minute, TypeKline30Minute, KlinePage, 1},
		{TypeKline60Minute, TypeKline60Minute, KlinePage, 1},
		{TypeKlineDay, TypeKlineDay2, KlinePage, 1},
		{TypeKlineWeek, TypeKlineWeek, KlinePage, 100},
		{TypeKlineMonth, TypeKlineMonth, KlinePage, 100},
		{TypeKlineQuarter, TypeKlineQuarter, KlinePage, 100},
		{TypeKlineYear, TypeKlineYear, KlinePage, 100},
	} {
		k := rules.Kline(tc.period, tc.mode)
		if !k.Supported || k.Category != tc.wire || k.VolumeScale != tc.scale || k.AmountScale != 1 ||
			k.Fields != (Fields{Price: true, Volume: true, Amount: true}) || k.AmountField != AmountInAmount {
			t.Errorf("周期 %d 模式 %d 规则错误: %+v", tc.period, tc.mode, k)
		}
	}
}
