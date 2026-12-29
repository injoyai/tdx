package market

import "testing"

func TestNQInstruments(t *testing.T) {
	info, ok := MarketNQ.Info()
	if !ok || info.Prefix != "nq" || info.Name != "新三板" || info.TimeZone != "Asia/Shanghai" || info.CloseTime != "15:00" ||
		info.SourceTimeZone != "" || len(info.Routes) != 1 || len(info.Products) != 2 {
		t.Fatal(info, ok)
	}
	route, ok := ExchangeNQ.Route()
	if !ok || route.ID != MarketNQ || route.Exchange != 44 || route.Name != info.Name || route.Protocol != ProtocolExtended ||
		route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 0 {
		t.Fatal(route, ok)
	}
	for _, name := range []string{"NQ", "新三板", "44"} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeNQ {
			t.Fatal(name, ex, err)
		}
	}
	for _, tc := range []struct {
		kind    SecurityKind
		symbols []string
	}{
		{SecurityStock, []string{"400002", "430005", "830899", "872775", "920258"}},
		{SecurityBShare, []string{"420008", "420016"}},
	} {
		for _, symbol := range tc.symbols {
			for _, prefix := range []string{"nq.", "NQ/" + string(tc.kind) + "."} {
				i, err := ParseInstrument(prefix + symbol)
				if err != nil || i.Exchange != ExchangeNQ || i.Kind() != tc.kind || i.QueryCode() != "nq."+symbol ||
					i.CodeKey() != "nq/"+string(tc.kind)+"."+symbol || i.StorageCode() != symbol {
					t.Fatal(prefix, symbol, i, err)
				}
			}
		}
	}
	if i, err := ParseInstrument("920258"); err != nil || i.QueryCode() != "bj.920258" {
		t.Fatalf("裸码归属错误: %v, %v", i, err)
	}
	for _, code := range []string{"830899", "nq830899", "44.830899", "nq.83089", "nq.8308990", "nq.83089A", "nq.899001",
		"nq.NQ0061", "nq.600000", "nq/stock.420008", "nq/bshare.400008", "nq/index.830899"} {
		if i, err := ParseInstrument(code); err == nil {
			t.Errorf("错误接受 %q 为 %v", code, i)
		}
	}
}

func TestNQUnits(t *testing.T) {
	for _, code := range []string{"nq.830899", "nq.420008"} {
		i, err := ParseInstrument(code)
		rules, ok := i.Rules()
		if err != nil || !ok || rules.Quote.Supported || rules.TimeShare.Supported || rules.Trade.Supported ||
			!rules.Quote.Fields.Volume || rules.Quote.VolumeScale != 1 || !rules.TimeShare.Fields.Volume ||
			rules.TimeShare.VolumeScale != 1 || !rules.Trade.Fields.Volume || rules.Trade.VolumeScale != 1 {
			t.Fatal(code, rules, err)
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
			if !page.Supported || page.Category != tc.wire || page.VolumeScale != tc.scale || page.AmountScale != 1 ||
				page.Fields != (Fields{Price: true, Volume: true, Amount: true}) || page.AmountField != AmountInAmount {
				t.Errorf("%s 周期 %d 规则错误: %+v", code, tc.period, page)
			}
			r := rules.Kline(tc.period, KlineRange)
			if tc.wire == TypeKlineMinute2 {
				if !r.Supported || r.Category != TypeKlineMinute || r.VolumeScale != 1 || r.AmountScale != 1 ||
					r.Fields != page.Fields || r.AmountField != AmountInAmount {
					t.Errorf("%s 区间分钟规则错误: %+v", code, r)
				}
			} else if r.Supported {
				t.Errorf("%s 区间查询错误接受周期 %d", code, tc.period)
			}
		}
	}
}
