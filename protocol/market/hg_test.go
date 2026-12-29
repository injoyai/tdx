package market

import (
	"strings"
	"testing"
)

func TestHGInstruments(t *testing.T) {
	info, ok := MarketHG.Info()
	if !ok || info.Prefix != "hg" || info.Name != "国内宏观指标" || len(info.Products) != 0 ||
		info.TimeZone != "" || info.CloseTime != "" || info.SourceTimeZone != "" {
		t.Fatal(info, ok)
	}
	route, ok := ExchangeHG.Route()
	if !ok || route.ID != MarketHG || route.Exchange != 38 || route.Name != info.Name ||
		route.Protocol != ProtocolExtended || route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 0 {
		t.Fatal(route, ok)
	}
	for _, name := range []string{"hg", "HG", "国内宏观指标", "38"} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeHG {
			t.Fatal(name, ex, err)
		}
	}
	for _, symbol := range []string{"1_GDP", "1_gdpi", "2_CPI", "5_M2-M1", "7_AMO_CR", "8_XAU", "8_pmin-e", "9_930994", "9_r001"} {
		for _, prefix := range []string{"hg.", "HG."} {
			i, err := ParseInstrument(prefix + symbol)
			want := strings.ToUpper(symbol)
			if err != nil || i != (Instrument{Exchange: ExchangeHG, Code: want}) || i.Kind() != SecurityOther ||
				i.QueryCode() != "hg."+want || i.CodeKey() != i.QueryCode() || i.StorageCode() != want {
				t.Fatal(prefix, symbol, i, err)
			}
		}
	}
	for _, code := range []string{"1_GDP", "hg1_GDP", "38.1_GDP", "国内宏观指标.1_GDP", "hg/other.1_GDP", "hg/index.9_930994",
		"hg.", "hg.GDP", "hg.1_", "hg.1", "hg.G_GDP", "hg.1-GDP", "hg.1__GDP", "hg.1_GDP-", "hg.1_GDP.HG",
		"hg.1_年", "hg.5_M2--M1", "hg.9_12345678"} {
		if i, err := ParseInstrument(code); err == nil {
			t.Errorf("错误接受 %q 为 %v", code, i)
		}
	}
}

func TestHGKlines(t *testing.T) {
	for _, code := range []string{"1_GDP", "2_CPI", "8_XAU", "9_931069", "9_R001"} {
		i := Instrument{Exchange: ExchangeHG, Code: code}
		rules, ok := i.Rules()
		if !ok || rules.Protocol != ProtocolExtended || rules.MinuteClockWraps() || rules.Quote.Supported ||
			rules.TimeShare.Supported || rules.Trade.Supported || rules.SupportsFinance() || rules.SupportsAuction(DomesticSession) {
			t.Fatal(i, rules, ok)
		}
		for category := uint8(0); category <= TypeKlineYear; category++ {
			page := rules.Kline(category, KlinePage)
			wire := category
			if category == TypeKlineDay {
				wire = TypeKlineDay2
			}
			want := wire == TypeKlineDay2 || wire == TypeKlineWeek || wire == TypeKlineYear
			if page.Supported != want || want && page.Category != wire || page.Fields != (Fields{Price: want}) ||
				page.VolumeScale != 0 || page.AmountField != NoKlineAmount || page.AmountScale != 0 {
				t.Errorf("%s 周期 %d 的分页规则错误: %+v", code, category, page)
			}
			if r := rules.Kline(category, KlineRange); r.Supported || r.Fields != (Fields{}) {
				t.Errorf("%s 周期 %d 错误开放区间查询: %+v", code, category, r)
			}
		}
	}
}
