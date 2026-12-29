package market

import "testing"

func TestMZInstruments(t *testing.T) {
	info, ok := MarketMZ.Info()
	if !ok || info.Prefix != "mz" || info.Name != "更多其它指数" || len(info.Routes) != 1 ||
		info.TimeZone != "" || info.CloseTime != "" || info.SourceTimeZone != "" ||
		len(info.Products) != 1 || info.Products[0] != (ProductInfo{Exchange: ExchangeMZ, Kind: SecurityIndex}) {
		t.Fatal(info, ok)
	}
	route, ok := ExchangeMZ.Route()
	if !ok || route.ID != MarketMZ || route.Exchange != 105 || route.Name != info.Name || route.Protocol != ProtocolExtended ||
		route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 0 {
		t.Fatal(route, ok)
	}
	if MarketMZ.String() != "mz" || ExchangeMZ.Uint8() != 105 || ExchangeMZ.String() != "mz" || ExchangeMZ.Name() != info.Name {
		t.Fatal(MarketMZ, ExchangeMZ, ExchangeMZ.Name())
	}
	for _, name := range []string{"mz", "MZ", "105", "更多其它指数"} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeMZ {
			t.Fatal(name, ex, err)
		}
	}
	if ex, code, err := DecodeCode("mz.000102"); err != nil || ex != ExchangeMZ || code != "000102" {
		t.Fatal(ex, code, err)
	}
	for _, symbol := range []string{"000001", "000102", "100103", "201212", "605001", "606001", "630101", "900001"} {
		for _, prefix := range []string{"mz.", "MZ/index."} {
			i, err := ParseInstrument(prefix + symbol)
			if err != nil || i != (Instrument{Exchange: ExchangeMZ, Code: symbol}) || i.Kind() != SecurityIndex ||
				i.QueryCode() != "mz."+symbol || i.CodeKey() != "mz/index."+symbol || i.StorageCode() != symbol {
				t.Fatal(prefix, symbol, i, err)
			}
		}
	}
	if i, err := ParseInstrument("000001"); err != nil || i.QueryCode() != "sz.000001" {
		t.Fatal(i, err)
	}
	for _, code := range []string{"mz000001", "105.000001", "更多其它指数.000001", "mz/stock.000001", "mz.", "mz.00001",
		"mz.0000001", "mz.00010A", "mz.000001.CCI", "mz.SCH00512", "mz/index.ARES2PRO", "mz.CICQNF"} {
		if i, err := ParseInstrument(code); err == nil {
			t.Errorf("错误接受 %q 为 %v", code, i)
		}
	}
	// 扩展名录直接构造 Instrument，不经过 ParseInstrument。
	for _, code := range []string{"SCH00512", "ARES2PRO", "CICQNF"} {
		i := Instrument{Exchange: ExchangeMZ, Code: code}
		if _, ok := i.Rules(); ok || i.Kind() != SecurityOther {
			t.Fatal("字母代码被套用六位数字指数规则", i)
		}
	}
}

func TestMZKlines(t *testing.T) {
	i := Instrument{Exchange: ExchangeMZ, Code: "000102"}
	rules, ok := i.Rules()
	if !ok || rules.Protocol != ProtocolExtended || rules.Quote.Supported || rules.TimeShare.Supported ||
		rules.Trade.Supported || rules.MinuteClockWraps() {
		t.Fatal(rules, ok)
	}
	for _, period := range []uint8{TypeKlineDay, TypeKlineDay2, TypeKlineWeek, TypeKlineMonth, TypeKlineQuarter, TypeKlineYear} {
		want := period
		if period == TypeKlineDay {
			want = TypeKlineDay2
		}
		page := rules.Kline(period, KlinePage)
		if !page.Supported || page.Category != want || page.Fields != (Fields{Price: true}) ||
			page.VolumeScale != 0 || page.AmountField != NoKlineAmount || page.AmountScale != 0 {
			t.Errorf("周期 %d 的分页规则错误: %+v", period, page)
		}
	}
	for _, period := range []uint8{TypeKlineMinute, TypeKlineMinute2, TypeKline5Minute, TypeKline15Minute, TypeKline30Minute, TypeKline60Minute} {
		if rules.Kline(period, KlinePage).Supported || rules.Kline(period, KlineRange).Supported {
			t.Errorf("错误接受日内周期 %d", period)
		}
	}
}
