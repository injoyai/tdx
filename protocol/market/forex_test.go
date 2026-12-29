package market

import (
	"strconv"
	"strings"
	"testing"
)

func TestForex(t *testing.T) {
	for _, tc := range []struct {
		id               ID
		ex               Exchange
		number           uint8
		prefix, name     string
		symbols, invalid []string
	}{
		{MarketFE, ExchangeFE, 10, "fe", "基本汇率",
			[]string{"EURUSD", "usdjpy", "UsdCnh", "USDCNY", "CNYUSD"},
			[]string{"EURUSD", "feEURUSD", "10.EURUSD", "fe/other.EURUSD", "fe.EURUS", "fe.EURUSDD",
				"fe.EUR/USD", "fe.EUR.USD", "fe.EURU5D", "fe.123456", "fe.EURUſD"}},
		{MarketFX, ExchangeFX, 11, "fx", "交叉汇率",
			[]string{"EURCHF", "audcad", "CadAud", "USDEUR", "JPYHKD", "HKDJPY"},
			[]string{"EURCHF", "fxEURCHF", "11.EURCHF", "fx/other.EURCHF", "fx.EURCH", "fx.EURCHFF",
				"fx.EUR/CHF", "fx.EUR.CHF", "fx.EURCH1", "fx.123456", "fx.UſDEUR"}},
	} {
		t.Run(tc.prefix, func(t *testing.T) {
			info, ok := tc.id.Info()
			if !ok || tc.id.String() != tc.prefix || info.Prefix != tc.prefix || info.TimeZone != "" || info.CloseTime != "" {
				t.Fatal(info, ok)
			}
			route, ok := tc.ex.Route()
			if !ok || route.ID != tc.id || route.Exchange != tc.ex || tc.ex.Uint8() != tc.number || route.Name != tc.name ||
				tc.ex.Name() != tc.name || tc.ex.String() != tc.prefix || route.Protocol != ProtocolExtended ||
				route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 0 {
				t.Fatal(route, ok)
			}
			for _, name := range []string{tc.prefix, tc.name, strconv.Itoa(int(tc.number))} {
				if ex, err := ParseExchange(name); err != nil || ex != tc.ex {
					t.Fatal(name, ex, err)
				}
			}
			for _, symbol := range tc.symbols {
				input := strings.ToUpper(tc.prefix) + "." + symbol
				i, err := ParseInstrument(input)
				want := strings.ToUpper(symbol)
				if err != nil || i != (Instrument{Exchange: tc.ex, Code: want}) || i.Kind() != SecurityOther ||
					i.QueryCode() != tc.prefix+"."+want || i.CodeKey() != i.QueryCode() || i.StorageCode() != want {
					t.Fatal(input, i, err)
				}
			}
			for _, code := range tc.invalid {
				if _, _, err := DecodeCode(code); err == nil {
					t.Errorf("错误接受 %q", code)
				}
			}
			checkForexRules(t, tc.prefix+"."+tc.symbols[0])
		})
	}
}

func checkForexRules(t *testing.T, code string) {
	t.Helper()
	i, err := ParseInstrument(code)
	if err != nil {
		t.Fatal(err)
	}
	rules, ok := i.Rules()
	price := Fields{Price: true}
	if !ok || !rules.MinuteClockWraps() || !rules.Quote.Supported || rules.Quote.Fields != price ||
		rules.Quote.NoDepth || rules.Trade.Supported || rules.TimeShare.Supported {
		t.Fatalf("汇率规则错误: %+v", rules)
	}
	for _, tc := range []struct{ period, wire uint8 }{
		{TypeKlineMinute, TypeKlineMinute2},
		{TypeKlineMinute2, TypeKlineMinute2},
		{TypeKline5Minute, TypeKline5Minute},
		{TypeKline15Minute, TypeKline15Minute},
		{TypeKline30Minute, TypeKline30Minute},
		{TypeKline60Minute, TypeKline60Minute},
		{TypeKlineDay, TypeKlineDay2},
		{TypeKlineDay2, TypeKlineDay2},
		{TypeKlineWeek, TypeKlineWeek},
		{TypeKlineMonth, TypeKlineMonth},
		{TypeKlineQuarter, TypeKlineQuarter},
		{TypeKlineYear, TypeKlineYear},
	} {
		k := rules.Kline(tc.period, KlinePage)
		if !k.Supported || k.Category != tc.wire || k.Fields != price {
			t.Errorf("分页周期 %d 规则错误: %+v", tc.period, k)
		}
		r := rules.Kline(tc.period, KlineRange)
		if r.Supported != (tc.wire == TypeKlineMinute2) || r.Supported && (r.Category != TypeKlineMinute || r.Fields != price) {
			t.Errorf("区间周期 %d 规则错误: %+v", tc.period, r)
		}
	}
}
