package market

import "testing"

func TestBZInstruments(t *testing.T) {
	info, ok := MarketBZ.Info()
	if !ok || info.Prefix != "bz" || info.Name != "华证指数" || len(info.Routes) != 1 ||
		info.TimeZone != "Asia/Shanghai" || info.CloseTime != "15:00" || info.SourceTimeZone != "" ||
		len(info.Products) != 1 || info.Products[0] != (ProductInfo{Exchange: ExchangeBZ, Kind: SecurityIndex}) {
		t.Fatal(info, ok)
	}
	route, ok := ExchangeBZ.Route()
	if !ok || route.ID != MarketBZ || route.Exchange != 69 || route.Name != info.Name || route.Protocol != ProtocolExtended ||
		route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 0 {
		t.Fatal(route, ok)
	}
	if MarketBZ.String() != "bz" || ExchangeBZ.Uint8() != 69 || ExchangeBZ.String() != "bz" || ExchangeBZ.Name() != info.Name {
		t.Fatal(MarketBZ, ExchangeBZ, ExchangeBZ.Name())
	}
	for _, name := range []string{"bz", "BZ", "69", "华证指数"} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeBZ {
			t.Fatal(name, ex, err)
		}
	}
	for _, name := range []string{"SSI", "68", "TZ"} {
		if ex, err := ParseExchange(name); err == nil && ex == ExchangeBZ {
			t.Fatalf("%s 错误路由到华证指数", name)
		}
	}
	for _, tc := range []struct{ input, code string }{
		{"bz.992006", "992006"}, {"bz.999001", "999001"}, {"BZ/index.999013", "999013"},
		{"bz.T99005", "T99005"}, {"BZ/index.t99005", "T99005"},
	} {
		i, err := ParseInstrument(tc.input)
		if err != nil || i != (Instrument{Exchange: ExchangeBZ, Code: tc.code}) || i.Kind() != SecurityIndex ||
			i.QueryCode() != "bz."+tc.code || i.CodeKey() != "bz/index."+tc.code || i.StorageCode() != tc.code {
			t.Fatal(tc.input, i, err)
		}
	}
	for _, code := range []string{"bz999001", "68.999001", "69.999001", "ssi.999001", "华证指数.999001", "bz/stock.999001",
		"bz.", "bz.99900", "bz.9990011", "bz.９９９００１", "bz.999001.BZ", "bz.X99005", "bz.T9900", "bz.T99A05", "bz.V922P1"} {
		if i, err := ParseInstrument(code); err == nil {
			t.Errorf("错误接受 %q 为 %v", code, i)
		}
	}
}

func TestBZKlines(t *testing.T) {
	i := Instrument{Exchange: ExchangeBZ, Code: "999001"}
	rules, ok := i.Rules()
	if !ok || rules.Protocol != ProtocolExtended || rules.Quote.Supported || rules.TimeShare.Supported ||
		rules.Trade.Supported || rules.MinuteClockWraps() {
		t.Fatal(rules, ok)
	}
	if !rules.Quote.Fields.Volume || rules.Quote.VolumeScale != 1 || !rules.TimeShare.Fields.Volume ||
		rules.TimeShare.VolumeScale != 1 || !rules.Trade.Fields.Volume || rules.Trade.VolumeScale != 1 {
		t.Fatal("未保留底层数量", rules)
	}
	const million = 1_000_000
	check := func(rule KlineRule, category uint8, scale int64) {
		t.Helper()
		if !rule.Supported || rule.Category != category || rule.Fields != (Fields{Price: true, Volume: true, Amount: true}) ||
			rule.VolumeScale != scale || rule.AmountField != AmountInAmount || rule.AmountScale != million {
			t.Errorf("周期 %d 的规则错误: %+v", category, rule)
		}
	}
	for _, period := range []uint8{TypeKlineMinute, TypeKlineMinute2} {
		check(rules.Kline(period, KlinePage), TypeKlineMinute2, million)
		check(rules.Kline(period, KlineRange), TypeKlineMinute, million)
	}
	for _, period := range []uint8{TypeKlineDay, TypeKlineDay2, TypeKline5Minute, TypeKline15Minute,
		TypeKline30Minute, TypeKline60Minute, TypeKlineWeek, TypeKlineMonth, TypeKlineQuarter, TypeKlineYear} {
		if rules.Kline(period, KlineRange).Supported {
			t.Errorf("错误接受区间周期 %d", period)
		}
		want, scale := period, int64(million)
		switch period {
		case TypeKlineDay:
			want = TypeKlineDay2
		case TypeKlineWeek, TypeKlineMonth, TypeKlineQuarter, TypeKlineYear:
			scale = 100_000_000
		}
		check(rules.Kline(period, KlinePage), want, scale)
	}
	if rules.Kline(255, KlinePage).Supported || rules.Kline(255, KlineRange).Supported {
		t.Error("错误接受未知周期")
	}
}
