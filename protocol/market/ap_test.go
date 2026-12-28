package market

import "testing"

func TestAPInstruments(t *testing.T) {
	route, ok := ExchangeAP.Route()
	if !ok || route.ID != MarketAP || route.Exchange != 98 || route.Name != "港股暗盘" ||
		route.Protocol != ProtocolExtended || route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 2 {
		t.Fatalf("暗盘路由错误: %+v", route)
	}
	info, ok := MarketAP.Info()
	if !ok || info.Prefix != "ap" || info.TimeZone != "Asia/Hong_Kong" || info.CloseTime != "18:30" {
		t.Fatalf("暗盘市场信息错误: %+v", info)
	}
	for _, name := range []string{"ap", "港股暗盘", "98"} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeAP {
			t.Errorf("ParseExchange(%q) = %d, %v", name, ex, err)
		}
	}
	for input, symbol := range map[string]string{
		"ap.03917F": "03917F", "AP/Stock.03917h": "03917H",
		"ap.09875f": "09875F", "ap/stock.09875H": "09875H",
	} {
		i, err := ParseInstrument(input)
		if err != nil || i.Exchange != ExchangeAP || i.Kind() != SecurityStock || i.QueryCode() != "ap."+symbol ||
			i.CodeKey() != "ap/stock."+symbol || i.StorageCode() != symbol {
			t.Fatalf("解析 %s: %+v, %v", input, i, err)
		}
	}
	for _, code := range []string{"ap.03917", "ap.3917F", "ap.123456", "ap.03917X", "ap.03917FH", "ap.0A917H",
		"ap/fund.03917F", "ap03917F", "03917F", "98.03917F", "hk/stock.03917F"} {
		if _, _, err := DecodeCode(code); err == nil {
			t.Errorf("错误接受 %q", code)
		}
	}
}

func TestAPUnits(t *testing.T) {
	i, err := ParseInstrument("ap.03917H")
	if err != nil {
		t.Fatal(err)
	}
	rules, ok := i.Rules()
	if !ok || !rules.Quote.Supported || !rules.TimeShare.Supported || !rules.Trade.Supported ||
		rules.Quote.VolumeScale != 1 || rules.TimeShare.VolumeScale != 1 || rules.Trade.VolumeScale != 1 ||
		rules.Trade.Nature != TradeNeutral || rules.Trade.PriceDivisor != 1000 || rules.TimeShare.PriceDivisor != 1 {
		t.Fatalf("报价、分时或分笔规则错误: %+v", rules)
	}
	for _, tc := range []struct {
		period, wire uint8
		scale        int64
	}{
		{TypeKlineMinute, TypeKlineMinute2, 1},
		{TypeKline5Minute, TypeKline5Minute, 1},
		{TypeKline15Minute, TypeKline15Minute, 1},
		{TypeKline30Minute, TypeKline30Minute, 1},
		{TypeKline60Minute, TypeKline60Minute, 1},
		{TypeKlineDay, TypeKlineDay2, 1},
		{TypeKlineWeek, TypeKlineWeek, 100},
		{TypeKlineMonth, TypeKlineMonth, 100},
		{TypeKlineQuarter, TypeKlineQuarter, 100},
		{TypeKlineYear, TypeKlineYear, 100},
	} {
		k := rules.Kline(tc.period, KlinePage)
		if !k.Supported || k.Category != tc.wire || k.VolumeScale != tc.scale || k.AmountScale != 1 ||
			k.Fields != (Fields{Price: true, Volume: true, Amount: true}) || k.AmountField != AmountInAmount {
			t.Errorf("周期 %d 规则错误: %+v", tc.period, k)
		}
	}
	if rules.Kline(TypeKlineMinute, KlineRange).Supported {
		t.Fatal("暗盘仅开放分页分钟线")
	}
}
