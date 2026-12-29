package market

import "testing"

func TestTCInstruments(t *testing.T) {
	info, ok := MarketTC.Info()
	if !ok || info.Prefix != "tc" || info.Name != "券商货币理财" || len(info.Routes) != 1 ||
		info.TimeZone != "" || info.SourceTimeZone != "" || info.CloseTime != "" ||
		len(info.Products) != 1 || info.Products[0] != (ProductInfo{Exchange: ExchangeTC, Kind: SecurityFund}) {
		t.Fatal(info, ok)
	}
	route, ok := ExchangeTC.Route()
	if !ok || route.ID != MarketTC || route.Exchange != 58 || route.Name != info.Name || route.Protocol != ProtocolExtended ||
		route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 0 {
		t.Fatal(route, ok)
	}
	for _, name := range []string{"tc", "TC", "券商货币理财", "58"} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeTC {
			t.Fatal(name, ex, err)
		}
	}
	for _, symbol := range []string{"940018", "940037"} {
		for _, prefix := range []string{"tc.", "TC/Fund."} {
			i, err := ParseInstrument(prefix + symbol)
			if err != nil || i != (Instrument{Exchange: ExchangeTC, Code: symbol}) || i.Kind() != SecurityFund ||
				i.QueryCode() != "tc."+symbol || i.CodeKey() != "tc/fund."+symbol || i.StorageCode() != symbol {
				t.Fatal(prefix, symbol, i, err)
			}
		}
	}
	for _, code := range []string{"940018", "tc940018", "58.940018", "券商货币理财.940018", "tc/stock.940018",
		"tc.", "tc.94018", "tc.0940018", "tc.940018.A", "tc.９４００１８", "tc.GSTL01", "tc/fund.qmx001"} {
		if i, err := ParseInstrument(code); err == nil {
			t.Errorf("错误接受 %q 为 %v", code, i)
		}
	}
	// 扩展名录直接构造 Instrument，保留含字母的代码但不赋予基金规则。
	for _, code := range []string{"GSTL01", "QMX001"} {
		i := Instrument{Exchange: ExchangeTC, Code: code}
		if _, ok := i.Rules(); ok || i.Kind() != SecurityOther {
			t.Fatal(i)
		}
	}
}

func TestTCKlines(t *testing.T) {
	i := Instrument{Exchange: ExchangeTC, Code: "940018"}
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
