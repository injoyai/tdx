package market

import "testing"

func TestTAInstruments(t *testing.T) {
	info, ok := MarketTA.Info()
	if !ok || MarketTA.String() != "ta" || info.Prefix != "ta" || info.Name != "阳光私募基金" || len(info.Routes) != 1 ||
		info.TimeZone != "" || info.SourceTimeZone != "" || info.CloseTime != "" ||
		len(info.Products) != 1 || info.Products[0] != (ProductInfo{Exchange: ExchangeTA, Kind: SecurityFund}) {
		t.Fatal(info, ok)
	}
	route, ok := ExchangeTA.Route()
	if !ok || route.ID != MarketTA || route.Exchange != 56 || route.Name != info.Name || route.Protocol != ProtocolExtended ||
		route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 0 ||
		ExchangeTA.Uint8() != 56 || ExchangeTA.String() != "ta" || ExchangeTA.Name() != info.Name {
		t.Fatal(route, ok)
	}
	for _, name := range []string{"ta", "TA", "阳光私募基金", "56"} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeTA {
			t.Fatal(name, ex, err)
		}
	}
	for _, symbol := range []string{"S20717", "SY4298", "SXF541", "SADR35"} {
		for _, prefix := range []string{"ta.", "TA/Fund."} {
			i, err := ParseInstrument(prefix + symbol)
			if err != nil || i != (Instrument{Exchange: ExchangeTA, Code: symbol}) || i.Kind() != SecurityFund ||
				i.QueryCode() != "ta."+symbol || i.CodeKey() != "ta/fund."+symbol || i.StorageCode() != symbol {
				t.Fatal(prefix, symbol, i, err)
			}
		}
	}
	for _, code := range []string{"S20717", "taS20717", "56.S20717", "阳光私募基金.S20717", "ta/stock.S20717",
		"ta.", "ta.S2071", "ta.S207177", "ta.S20717.A", "ta.S２０７１７", "ta.SABCD1", "ta.S1AD35", "ta.sadr35"} {
		if i, err := ParseInstrument(code); err == nil {
			t.Errorf("错误接受 %q 为 %v", code, i)
		}
	}
	// 名录原样保留这些代码。直接构造 Instrument 也不能套用单位净值规则。
	for _, code := range []string{"246039", "AAC23A", "VT495B", "S3649A"} {
		if i, err := ParseInstrument("ta." + code); err == nil {
			t.Errorf("错误接受 %q 为 %v", code, i)
		}
		i := Instrument{Exchange: ExchangeTA, Code: code}
		if _, ok := i.Rules(); ok || i.Kind() != SecurityOther {
			t.Fatal(i)
		}
	}
}

func TestTAKlines(t *testing.T) {
	i := Instrument{Exchange: ExchangeTA, Code: "S20717"}
	rules, ok := i.Rules()
	if !ok || rules.Protocol != ProtocolExtended || rules.Security != SecurityFund || rules.MinuteClockWraps() ||
		rules.Quote.Supported || rules.TimeShare.Supported || rules.Trade.Supported || rules.SupportsFinance() {
		t.Fatal(rules, ok)
	}
	for period := uint8(0); period <= TypeKlineYear; period++ {
		wire := period
		if period == TypeKlineDay {
			wire = TypeKlineDay2
		}
		want := wire == TypeKlineDay2 || wire == TypeKlineWeek || wire == TypeKlineMonth || wire == TypeKlineQuarter || wire == TypeKlineYear
		page := rules.Kline(period, KlinePage)
		if page.Supported != want || want && page.Category != wire || page.Fields != (Fields{Price: want}) ||
			page.VolumeScale != 0 || page.AmountField != NoKlineAmount || page.AmountScale != 0 {
			t.Errorf("周期 %d 规则错误: %+v", period, page)
		}
		if r := rules.Kline(period, KlineRange); r.Supported || r.Fields != (Fields{}) {
			t.Errorf("周期 %d 错误开放区间查询: %+v", period, r)
		}
	}
}
