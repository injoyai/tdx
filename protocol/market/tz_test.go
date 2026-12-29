package market

import "testing"

func TestTZInstruments(t *testing.T) {
	info, ok := MarketTZ.Info()
	if !ok || info.Prefix != "tz" || info.Name != "风控指数" || len(info.Routes) != 1 ||
		info.TimeZone != "Asia/Shanghai" || info.CloseTime != "15:00" || info.SourceTimeZone != "" ||
		len(info.Products) != 1 || info.Products[0] != (ProductInfo{Exchange: ExchangeTZ, Kind: SecurityIndex}) {
		t.Fatal(info, ok)
	}
	route, ok := ExchangeTZ.Route()
	if !ok || route.ID != MarketTZ || route.Exchange != 68 || route.Name != info.Name || route.Protocol != ProtocolExtended ||
		route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 0 {
		t.Fatal(route, ok)
	}
	for _, name := range []string{"tz", "TZ", "68", "风控指数"} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeTZ {
			t.Fatal(name, ex, err)
		}
	}
	if ex, err := ParseExchange("SSI"); err == nil {
		t.Fatal("错误接受 SSI 为市场简称", ex)
	}
	for _, symbol := range []string{"UV050", "UV300", "UV500", "UV800", "UV808", "UV901", "UV915", "UV919", "UV922"} {
		for _, prefix := range []string{"tz.", "TZ/index."} {
			i, err := ParseInstrument(prefix + symbol)
			if err != nil || i != (Instrument{Exchange: ExchangeTZ, Code: symbol}) || i.Kind() != SecurityIndex ||
				i.QueryCode() != "tz."+symbol || i.CodeKey() != "tz/index."+symbol || i.StorageCode() != symbol {
				t.Fatal(prefix, symbol, i, err)
			}
		}
	}
	if i, err := ParseInstrument("tz.uv050"); err != nil || i.QueryCode() != "tz.UV050" {
		t.Fatal(i, err)
	}
	for _, code := range []string{"tzUV050", "68.UV050", "风控指数.UV050", "ssi.UV050", "bz.UV050", "tz/stock.UV050",
		"tz.", "tz.UV50", "tz.UV0050", "tz.UV05A", "tz.UV０５０", "tz.UV050.TZ", "tz.999001"} {
		if i, err := ParseInstrument(code); err == nil {
			t.Errorf("错误接受 %q 为 %v", code, i)
		}
	}
	// 名录直接构造的其他风控指标同样不能套用成交比规则。
	for _, code := range []string{"TX0001", "TZ001", "U0050", "UC050", "UA050", "V500Z", "V922P4"} {
		i := Instrument{Exchange: ExchangeTZ, Code: code}
		if _, ok := i.Rules(); ok || i.Kind() != SecurityOther {
			t.Fatal(i)
		}
		if _, err := ParseInstrument(i.QueryCode()); err == nil {
			t.Errorf("错误接受 %q", i.QueryCode())
		}
	}
}

func TestTZKlines(t *testing.T) {
	i := Instrument{Exchange: ExchangeTZ, Code: "UV915"}
	rules, ok := i.Rules()
	if !ok || rules.Protocol != ProtocolExtended || rules.Quote.Supported || rules.TimeShare.Supported ||
		rules.Trade.Supported || rules.MinuteClockWraps() || rules.SupportsFinance() {
		t.Fatal(rules, ok)
	}
	if !rules.Quote.Fields.Volume || rules.Quote.VolumeScale != 1 || !rules.TimeShare.Fields.Volume ||
		rules.TimeShare.VolumeScale != 1 || !rules.Trade.Fields.Volume || rules.Trade.VolumeScale != 1 {
		t.Fatal("未保留底层数量", rules)
	}
	check := func(rule KlineRule, category uint8, scale int64) {
		t.Helper()
		if !rule.Supported || rule.Category != category || rule.Fields != (Fields{Price: true, Volume: true, Amount: true}) ||
			rule.VolumeScale != scale || rule.AmountField != AmountInAmount || rule.AmountScale != 1_000_000 {
			t.Errorf("周期 %d 的规则错误: %+v", category, rule)
		}
	}
	for _, period := range []uint8{TypeKlineMinute, TypeKlineMinute2} {
		check(rules.Kline(period, KlinePage), TypeKlineMinute2, 10_000)
		check(rules.Kline(period, KlineRange), TypeKlineMinute, 10_000)
	}
	for _, period := range []uint8{TypeKlineDay, TypeKlineDay2, TypeKline5Minute, TypeKline15Minute,
		TypeKline30Minute, TypeKline60Minute, TypeKlineWeek, TypeKlineMonth, TypeKlineQuarter, TypeKlineYear} {
		if rules.Kline(period, KlineRange).Supported {
			t.Errorf("错误接受区间周期 %d", period)
		}
		want, scale := period, int64(10_000)
		switch period {
		case TypeKlineDay:
			want = TypeKlineDay2
		case TypeKlineWeek, TypeKlineMonth, TypeKlineQuarter, TypeKlineYear:
			scale = 1_000_000
		}
		check(rules.Kline(period, KlinePage), want, scale)
	}
	if rules.Kline(255, KlinePage).Supported || rules.Kline(255, KlineRange).Supported {
		t.Error("错误接受未知周期")
	}
}
