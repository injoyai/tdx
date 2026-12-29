package market

import (
	"strings"
	"testing"
)

func TestDEInstruments(t *testing.T) {
	info, ok := MarketDE.Info()
	if !ok || info.Prefix != "de" || info.Name != "德国股票" || info.TimeZone != "Europe/Berlin" ||
		info.SourceTimeZone != "Asia/Shanghai" || info.CloseTime != "17:30" {
		t.Fatal(info, ok)
	}
	route, ok := ExchangeDE.Route()
	if !ok || route.ID != MarketDE || route.Exchange != 73 || route.Name != info.Name ||
		route.Protocol != ProtocolExtended || route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 0 {
		t.Fatal(route, ok)
	}
	for _, name := range []string{"de", "德国股票", "73"} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeDE {
			t.Fatal(name, ex, err)
		}
	}
	for _, symbol := range []string{"ADS", "air", "Db1", "G1A", "vow3"} {
		for _, prefix := range []string{"de.", "DE/Stock."} {
			i, err := ParseInstrument(prefix + symbol)
			want := strings.ToUpper(symbol)
			if err != nil || i != (Instrument{Exchange: ExchangeDE, Code: want}) || i.Kind() != SecurityStock ||
				i.QueryCode() != "de."+want || i.CodeKey() != "de/stock."+want || i.StorageCode() != want {
				t.Fatal(prefix, symbol, i, err)
			}
		}
	}
	for _, code := range []string{"ADS", "deADS", "73.ADS", "德国股票.ADS", "de/index.ADS", "de.123456",
		"de.ADS.DE", "de.A-D", "de.ADſ", "de.A123456789"} {
		if i, err := ParseInstrument(code); err == nil {
			t.Errorf("错误接受 %q 为 %v", code, i)
		}
	}
}

func TestDEKlines(t *testing.T) {
	i := Instrument{Exchange: ExchangeDE, Code: "ADS"}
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
	}{
		{TypeKlineMinute, TypeKlineMinute2, 1},
		{TypeKlineMinute2, TypeKlineMinute2, 1},
		{TypeKline5Minute, TypeKline5Minute, 1},
		{TypeKline15Minute, TypeKline15Minute, 1},
		{TypeKline30Minute, TypeKline30Minute, 1},
		{TypeKline60Minute, TypeKline60Minute, 1},
		{TypeKlineDay, TypeKlineDay2, 1},
		{TypeKlineDay2, TypeKlineDay2, 1},
		{TypeKlineWeek, TypeKlineWeek, 100},
		{TypeKlineMonth, TypeKlineMonth, 100},
		{TypeKlineQuarter, TypeKlineQuarter, 100},
		{TypeKlineYear, TypeKlineYear, 100},
	} {
		page := rules.Kline(tc.period, KlinePage)
		if !page.Supported || page.Category != tc.wire || page.VolumeScale != tc.scale ||
			page.Fields != (Fields{Price: true, Volume: true}) || page.AmountField != NoKlineAmount || page.AmountScale != 0 {
			t.Errorf("周期 %d 的分页规则错误: %+v", tc.period, page)
		}
		r := rules.Kline(tc.period, KlineRange)
		if r.Supported != (tc.wire == TypeKlineMinute2) ||
			r.Supported && (r.Category != TypeKlineMinute || r.VolumeScale != 1 || r.Fields != page.Fields) {
			t.Errorf("周期 %d 的区间规则错误: %+v", tc.period, r)
		}
	}
	for raw, want := range map[string]string{
		"2026-10-23 23:30": "2026-10-23 17:30",
		"2026-10-26 00:30": "2026-10-26 17:30",
		"2026-12-28 23:59": "2026-12-28 16:59",
		"2026-12-28 00:00": "2026-12-28 17:00",
	} {
		if got, err := rules.KlineTime(TypeKlineMinute2, raw); err != nil || got != want {
			t.Error(raw, got, want, err)
		}
	}
}
