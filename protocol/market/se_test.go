package market

import (
	"strings"
	"testing"
)

func TestSEInstruments(t *testing.T) {
	info, ok := MarketSE.Info()
	if !ok || info.Prefix != "se" || info.Name != "新加坡股票" || info.TimeZone != "Asia/Singapore" ||
		info.CloseTime != "17:00" || info.SourceTimeZone != "" || len(info.Products) != 0 {
		t.Fatal(info, ok)
	}
	route, ok := ExchangeSE.Route()
	if !ok || route.ID != MarketSE || route.Exchange != 78 || route.Name != info.Name ||
		route.Protocol != ProtocolExtended || route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 0 {
		t.Fatal(route, ok)
	}
	for _, name := range []string{"se", "新加坡股票", "78"} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeSE {
			t.Fatal(name, ex, err)
		}
	}
	for _, symbol := range []string{"1D0", "D05", "es3", "A17u", "O87", "ZHY", "A95W"} {
		for _, prefix := range []string{"se.", "SE."} {
			i, err := ParseInstrument(prefix + symbol)
			want := strings.ToUpper(symbol)
			if err != nil || i != (Instrument{Exchange: ExchangeSE, Code: want}) || i.Kind() != SecurityOther ||
				i.QueryCode() != "se."+want || i.CodeKey() != i.QueryCode() || i.StorageCode() != want {
				t.Fatal(prefix, symbol, i, err)
			}
		}
	}
	for _, code := range []string{"1D0", "seD05", "78.D05", "新加坡股票.D05", "se/stock.D05", "se/fund.ES3",
		"se/other.1D0", "se.123456", "se.123", "se.D05.SI", "se.1-D0", "se.Eſ3", "se.A123456789"} {
		if i, err := ParseInstrument(code); err == nil {
			t.Errorf("错误接受 %q 为 %v", code, i)
		}
	}
}

func TestSEKlines(t *testing.T) {
	i := Instrument{Exchange: ExchangeSE, Code: "D05"}
	rules, ok := i.Rules()
	if !ok || rules.MinuteClockWraps() || rules.Quote.Supported || rules.TimeShare.Supported || rules.Trade.Supported {
		t.Fatal(rules, ok)
	}
	if !rules.Quote.Fields.Volume || rules.Quote.VolumeScale != 1 || !rules.TimeShare.Fields.Volume ||
		rules.TimeShare.VolumeScale != 1 || !rules.Trade.Fields.Volume || rules.Trade.VolumeScale != 1 {
		t.Fatal("底层报价、分时和分笔须保留报文数量")
	}
	for _, tc := range []struct {
		period, wire uint8
		scale        int64
		amount       bool
	}{
		{TypeKlineMinute, TypeKlineMinute2, 1, false},
		{TypeKlineMinute2, TypeKlineMinute2, 1, false},
		{TypeKline5Minute, TypeKline5Minute, 1, false},
		{TypeKline15Minute, TypeKline15Minute, 1, false},
		{TypeKline30Minute, TypeKline30Minute, 1, false},
		{TypeKline60Minute, TypeKline60Minute, 1, false},
		{TypeKlineDay, TypeKlineDay2, 1, true},
		{TypeKlineDay2, TypeKlineDay2, 1, true},
		{TypeKlineWeek, TypeKlineWeek, 100, true},
		{TypeKlineMonth, TypeKlineMonth, 100, true},
		{TypeKlineQuarter, TypeKlineQuarter, 100, true},
		{TypeKlineYear, TypeKlineYear, 100, true},
	} {
		field, scale := NoKlineAmount, 0.0
		if tc.amount {
			field, scale = AmountInAmount, 1
		}
		page := rules.Kline(tc.period, KlinePage)
		if !page.Supported || page.Category != tc.wire || page.VolumeScale != tc.scale ||
			page.Fields != (Fields{Price: true, Volume: true, Amount: tc.amount}) || page.AmountField != field || page.AmountScale != scale {
			t.Errorf("周期 %d 的分页规则错误: %+v", tc.period, page)
		}
		r := rules.Kline(tc.period, KlineRange)
		if r.Supported != (tc.wire == TypeKlineMinute2) || r.Supported && (r.Category != TypeKlineMinute ||
			r.VolumeScale != 1 || r.Fields != page.Fields || r.AmountField != NoKlineAmount || r.AmountScale != 0) {
			t.Errorf("周期 %d 的区间规则错误: %+v", tc.period, r)
		}
	}
}
