package market

import "testing"

func TestTBInstruments(t *testing.T) {
	info, ok := MarketTB.Info()
	if !ok || info.Prefix != "tb" || info.Name != "券商集合理财" || len(info.Routes) != 1 ||
		info.TimeZone != "" || info.SourceTimeZone != "" || info.CloseTime != "" ||
		len(info.Products) != 1 || info.Products[0] != (ProductInfo{Exchange: ExchangeTB, Kind: SecurityFund}) {
		t.Fatalf("券商集合理财资料错误: %+v", info)
	}
	route, ok := ExchangeTB.Route()
	if !ok || route.ID != MarketTB || route.Exchange != 57 || route.Name != info.Name || route.Protocol != ProtocolExtended ||
		route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 0 {
		t.Fatalf("券商集合理财路由错误: %+v", route)
	}
	for _, name := range []string{"tb", "TB", "券商集合理财", "57"} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeTB {
			t.Errorf("ParseExchange(%q) = %d, %v", name, ex, err)
		}
	}
	for _, symbol := range []string{"880007", "880009", "881007", "881010", "881011", "952807"} {
		for _, prefix := range []string{"tb.", "TB/Fund."} {
			i, err := ParseInstrument(prefix + symbol)
			if err != nil || i != (Instrument{Exchange: ExchangeTB, Code: symbol}) || i.Kind() != SecurityFund ||
				i.QueryCode() != "tb."+symbol || i.CodeKey() != "tb/fund."+symbol || i.StorageCode() != symbol {
				t.Fatalf("解析 %s%s: %+v, %v", prefix, symbol, i, err)
			}
		}
	}
	// 沪市同名数字代码走板块路由。
	if i, err := ParseInstrument("sh.880007"); err != nil || i.Exchange != ExchangeSH || i.Kind() != SecurityBlock {
		t.Fatal(i, err)
	}
	for _, code := range []string{"880007", "tb880007", "57.880007", "券商集合理财.880007", "tb/stock.880007",
		"tb.", "tb.88007", "tb.8800007", "tb.880007.A", "tb.８８０００７", "tb.FHJZ04", "tb/fund.ad8833"} {
		if i, err := ParseInstrument(code); err == nil {
			t.Errorf("错误接受 %q 为 %v", code, i)
		}
	}
	// 名录直接构造 Instrument，不能只在解析查询代码时检查格式。
	for _, code := range []string{"FHJZ04", "AD8833", "SGE557", "AA0002"} {
		i := Instrument{Exchange: ExchangeTB, Code: code}
		if _, ok := i.Rules(); ok || i.Kind() != SecurityOther {
			t.Errorf("名录项 %s 被套用净值规则", i)
		}
	}
}

func TestTBKlines(t *testing.T) {
	i := Instrument{Exchange: ExchangeTB, Code: "880007"}
	rules, ok := i.Rules()
	if !ok || rules.Protocol != ProtocolExtended || rules.Security != SecurityFund || rules.MinuteClockWraps() ||
		rules.Quote.Supported || rules.TimeShare.Supported || rules.Trade.Supported || rules.SupportsFinance() {
		t.Fatalf("净值规则错误: %+v", rules)
	}
	for _, period := range []uint8{TypeKlineDay, TypeKlineDay2, TypeKlineWeek, TypeKlineMonth, TypeKlineQuarter, TypeKlineYear} {
		want := period
		if want == TypeKlineDay {
			want = TypeKlineDay2
		}
		page := rules.Kline(period, KlinePage)
		if !page.Supported || page.Category != want || page.Fields != (Fields{Price: true}) ||
			page.VolumeScale != 0 || page.AmountField != NoKlineAmount || page.AmountScale != 0 {
			t.Errorf("周期 %d 规则错误: %+v", period, page)
		}
	}
	for _, period := range []uint8{TypeKlineMinute, TypeKlineMinute2, TypeKline5Minute, TypeKline15Minute, TypeKline30Minute, TypeKline60Minute} {
		if rules.Kline(period, KlinePage).Supported || rules.Kline(period, KlineRange).Supported {
			t.Errorf("错误接受日内周期 %d", period)
		}
	}
}
