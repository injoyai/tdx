package market

import (
	"strconv"
	"strings"
	"testing"
)

func TestOverseasFutures(t *testing.T) {
	for _, tc := range []struct {
		id                            ID
		ex                            Exchange
		number                        uint8
		prefix, name, zone, closeTime string
		night, minuteRange            bool
		symbols, invalid              []string
	}{
		{MarketCO, ExchangeCO, 16, "co", "纽约COMEX", "", "", true, true,
			[]string{"GC27G", "SI27H", "HG27H", "MGC27G", "GC00W", "GC00Y", "gc27g"},
			[]string{"GC27G", "coGC27G", "16.GC27G", "co/index.GC27G", "co.GC", "co.2702", "co.123456", "co.GC-27G", "co.GC27G.CO", "co.GC12345678"}},
		{MarketNY, ExchangeNY, 17, "ny", "纽约NYMEX", "", "", true, true,
			[]string{"CL27G", "NG27G", "HO27G", "RB27G", "PL27J", "PA27H", "QM27G", "QG27G", "BZ27G", "CL00W", "CL00Y", "cl27g"},
			[]string{"CL27G", "nyCL27G", "17.CL27G", "ny/index.CL27G", "ny.CL", "ny.2702", "ny.123456", "ny.CL-27G", "ny.CL27G.NY", "ny.CL12345678"}},
		{MarketCB, ExchangeCB, 18, "cb", "芝加哥CBOT", "", "", true, true,
			[]string{"ZS27H", "TY27H", "YM27H", "ZC27H", "ZW27H", "XC27H", "FV00W", "FV00Y", "zs27h"},
			[]string{"ZS27H", "cbZS27H", "18.ZS27H", "cb/index.ZS27H", "cb.ZS", "cb.2703", "cb.123456", "cb.ZS-27H", "cb.ZS27H.CB", "cb.ZS12345678"}},
		{MarketPR, ExchangePR, 23, "pr", "香港金融期货", "Asia/Hong_Kong", "16:30", true, false,
			[]string{"HSI2612", "HHI2701", "HTI2612", "HSIL8", "GDU2708", "hsi2612"},
			[]string{"HSI2612", "23.HSI2612", "pr/index.HSI2612", "pr.HSI", "pr.2612", "pr.HSI-2612", "pr.HSI2612.HK", "pr.HSI1234567"}},
		{MarketPH, ExchangePH, 25, "ph", "香港股票期货", "Asia/Hong_Kong", "16:00", false, true,
			[]string{"SMC2612", "BLI2701", "TCH2612", "SMCL8", "A502612", "A50L8", "smc2612"},
			[]string{"SMC2612", "25.SMC2612", "ph/stock.SMC2612", "ph.SMC", "ph.2612", "ph.SMC-2612", "ph.SMC2612.HK", "ph.SMC1234567"}},
	} {
		t.Run(tc.prefix, func(t *testing.T) {
			info, ok := tc.id.Info()
			if !ok || tc.id.String() != tc.prefix || info.Prefix != tc.prefix || info.TimeZone != tc.zone ||
				info.CloseTime != tc.closeTime || info.SourceTimeZone != "" {
				t.Fatal(info, ok)
			}
			route, ok := tc.ex.Route()
			if !ok || route.ID != tc.id || route.Exchange != tc.ex || tc.ex.Uint8() != tc.number || route.Name != tc.name ||
				tc.ex.Name() != tc.name || tc.ex.String() != tc.prefix ||
				route.Protocol != ProtocolExtended || route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 0 {
				t.Fatal(route, ok)
			}
			for _, name := range []string{tc.prefix, tc.name, strconv.Itoa(int(tc.number))} {
				if ex, err := ParseExchange(name); err != nil || ex != tc.ex {
					t.Fatal(name, ex, err)
				}
			}
			for _, symbol := range tc.symbols {
				for _, prefix := range []string{tc.prefix + ".", strings.ToUpper(tc.prefix) + "/future."} {
					i, err := ParseInstrument(prefix + symbol)
					if err != nil || i != (Instrument{Exchange: tc.ex, Code: symbol}) || i.Kind() != SecurityFuture ||
						i.CodeKey() != tc.prefix+"/future."+symbol || i.QueryCode() != tc.prefix+"."+symbol || i.StorageCode() != symbol {
						t.Fatal(prefix, symbol, i, err)
					}
				}
			}
			for _, code := range tc.invalid {
				if i, err := ParseInstrument(code); err == nil {
					t.Errorf("错误接受 %q 为 %v", code, i)
				}
			}
			i := Instrument{Exchange: tc.ex, Code: tc.symbols[0]}
			rules, ok := i.Rules()
			if !ok || rules.MinuteClockWraps() != tc.night || rules.Quote.Supported || rules.TimeShare.Supported || rules.Trade.Supported {
				t.Fatal(rules, ok)
			}
			if !rules.Quote.Fields.Volume || rules.Quote.VolumeScale != 1 ||
				!rules.TimeShare.Fields.Volume || rules.TimeShare.VolumeScale != 1 ||
				!rules.Trade.Fields.Volume || rules.Trade.VolumeScale != 1 || TradeNatureOf(tc.ex) != TradeNeutral {
				t.Fatal("报价、分时和分笔须保留注册前的原始数量和方向编码")
			}
			checkOverseasFuturePeriods(t, rules, tc.minuteRange)
		})
	}
}

func checkOverseasFuturePeriods(t *testing.T, rules InstrumentRules, minuteRange bool) {
	t.Helper()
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
			t.Errorf("周期 %d 的规则错误: %+v", tc.period, page)
		}
		r := rules.Kline(tc.period, KlineRange)
		if minuteRange && tc.wire == TypeKlineMinute2 {
			if !r.Supported || r.Category != TypeKlineMinute || r.VolumeScale != 1 || r.Fields != page.Fields || r.AmountField != NoKlineAmount {
				t.Errorf("区间分钟规则错误: %+v", r)
			}
		} else if r.Supported {
			t.Errorf("区间查询错误接受周期 %d", tc.period)
		}
	}
}
