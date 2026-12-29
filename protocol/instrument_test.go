package protocol

import (
	"errors"
	"strings"
	"testing"
)

func TestParseInstrument(t *testing.T) {
	for _, tc := range []struct {
		input string
		ex    Exchange
		code  string
	}{
		{"sz.000001", ExchangeSZ, "000001"}, {" sh.000001 ", ExchangeSH, "000001"},
		{"sh/stock.600000", ExchangeSH, "600000"}, {"bj/index.899050", ExchangeBJ, "899050"},
		{"nq.400001", ExchangeNQ, "400001"},
		{"hg.1_GDP", ExchangeHG, "1_GDP"},
		{"hk/stock.00700", ExchangeHK, "00700"}, {"hk.HSI", ExchangeHI, "HSI"},
		{"hk/fund.02800", ExchangeHKFund, "02800"}, {"hk/index.HSI", ExchangeHI, "HSI"},
		{"hk.CES120", ExchangeHI, "CES120"}, {"hk.HKL", ExchangeHI, "HKL"},
		{"hk.HZ5021", ExchangeHI, "HZ5021"}, {"us.SHOP", ExchangeUS, "SHOP"},
		{"us.bRk.B", ExchangeUS, "BRK.B"},
		{"us.aac+", ExchangeUS, "AAC+"}, {"us.AAC=", ExchangeUS, "AAC="},
		{"us/stock.AIIA^", ExchangeUS, "AIIA^"}, {"us.ASGI^-", ExchangeUS, "ASGI^-"},
		{"us.ne+a", ExchangeUS, "NE+A"}, {"us.SKYD+-", ExchangeUS, "SKYD+-"},
		{"us.DCOM-", ExchangeUS, "DCOM-"}, {"us.WING", ExchangeUS, "WING"},
		{"wi.A_IXIC", ExchangeWI, "A_IXIC"}, {"wi.a_ndx", ExchangeWI, "A_NDX"},
		{"wi.A_SOX", ExchangeWI, "A_SOX"}, {"wi.B_SDAX.K", ExchangeWI, "B_SDAX.K"},
		{"cni.980015", ExchangeCNI, "980015"}, {"cni/index.98000600", ExchangeCNI, "98000600"},
		{"CNI.cn6050", ExchangeCNI, "CN6050"}, {"cni.cnt", ExchangeCNI, "CNT"},
		{"cff.IF2609", ExchangeCFF, "IF2609"}, {"us.ANT", ExchangeUS, "ANT"},
		{"shf.cu2609", ExchangeSHF, "cu2609"}, {"qhz.IMCI", ExchangeQHZ, "IMCI"}, {"qhz.T001", ExchangeQHZ, "T001"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			i, err := ParseInstrument(tc.input)
			if err != nil || i.Exchange != tc.ex || i.Code != tc.code {
				t.Fatalf("ParseInstrument(%q)=%+v, %v", tc.input, i, err)
			}
			back, err := ParseInstrument(i.QueryCode())
			if err != nil || back != i {
				t.Fatal("canonical code did not round-trip", back, err)
			}
		})
	}
	for _, s := range []string{"", "hk.", "us.", "sh.12345", "sh.AAPL", "cff.IF", "IF2609", "us.A..B", "us.A--", "us.1234", "hk.123456", "hk.ABCDEFGHIJ", "us.ABCDEFGHIJ", "cff.IF$2609", "fd.10YGB", "cffo.123456", "gfeo.123456", "us.股票"} {
		if i, err := ParseInstrument(s); err == nil {
			t.Errorf("accepted invalid/unsupported code %q as %s", s, i)
		}
	}
	for _, s := range []string{"wi.", "wi.1234", "wi.A__IXIC", "wi.A_IXIC.", "wi.ABCDEFGHIJ", "qhz.1234", "qhz.IM_CI", "us.A_IXIC",
		"cni.98001", "cni.CN_6050", "cni/stock.980015", "cni980015", "980015",
		"us.+", "us.+A", "us.A++", "us.A=B", "us.A^B", "us.A=-", "us.123+", "us.ABCDEFGHI+", "hk.AAC+", "AAPL.330"} {
		if i, err := ParseInstrument(s); err == nil {
			t.Errorf("accepted invalid code %q as %s", s, i)
		}
	}
}

func TestParseInstrumentMarketPriority(t *testing.T) {
	for _, tc := range []struct {
		input string
		ex    Exchange
		code  string
	}{
		{"SH.600000", ExchangeSH, "600000"}, {"Sh.600000", ExchangeSH, "600000"},
		{"SH600000", ExchangeSH, "600000"}, {"Sz000001", ExchangeSZ, "000001"}, {"BJ899050", ExchangeBJ, "899050"},
		{"600000", ExchangeSH, "600000"}, {"000001", ExchangeSZ, "000001"}, {"920000", ExchangeBJ, "920000"},
		{" 301001 ", ExchangeSZ, "301001"}, {"688001", ExchangeSH, "688001"}, {"sh000001", ExchangeSH, "000001"},
		{"SH/INDEX.000001", ExchangeSH, "000001"}, {"HK/Stock.00700", ExchangeHK, "00700"},
		{"us/Stock.AAPL", ExchangeUS, "AAPL"}, {"US.BRK.B", ExchangeUS, "BRK.B"},
		{"CfF.IF2609", ExchangeCFF, "IF2609"}, {"CFF.if2609", ExchangeCFF, "if2609"},
		{"sh600000", ExchangeSH, "600000"}, {"sz000001", ExchangeSZ, "000001"}, {"bj899050", ExchangeBJ, "899050"},
		{"us.WIX", ExchangeUS, "WIX"}, {"us.USB", ExchangeUS, "USB"}, {"us.BRK.B", ExchangeUS, "BRK.B"},
		{"us.SHOP", ExchangeUS, "SHOP"}, {"hk.HKL", ExchangeHI, "HKL"},
		{"hk/fund.02800", ExchangeHKFund, "02800"}, {"cff.IF2609", ExchangeCFF, "IF2609"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			i, err := ParseInstrument(tc.input)
			if err != nil || i.Exchange != tc.ex || i.Code != tc.code {
				t.Fatalf("ParseInstrument(%q)=%+v, %v", tc.input, i, err)
			}
			back, err := ParseInstrument(i.QueryCode())
			if err != nil || back != i {
				t.Fatal("canonical code did not round-trip", back, err)
			}
			ex, code, err := DecodeCode(tc.input)
			if err != nil || ex != tc.ex || code != tc.code {
				t.Fatalf("DecodeCode(%q)=%d %q, %v", tc.input, ex, code, err)
			}
		})
	}
}

func TestInstrumentRejectsInvalidMarketForms(t *testing.T) {
	for _, input := range []string{
		"00001", "6000000", "60000A", "６０００００", "92000-", "0.00001", "上海600000", "上海.600000",
		"399001", "899050", "510300", "159915", "110075", "123126", "880001", "999999", "400001",
		"sh60000", "sz0000010", "bj89905A", "sh/stock600000", "hk000001", "us123456", "wi123456",
		"1.600000", "600000.sh", "600000.SH", "600000.1", "000001.sh/index", "SH/INDEX.600000",
		"HK00700", "00700", "00700.31", "hk00700", "HKL", "HSI", "HSI.hk/index", "香港基金02800", "02800.香港基金",
		"BRK.B.US", "US/StockAAPL", "AAC=.US", "IF2609.CFF", "A_IXIC.12",
		"ANT", "SHOP", "BRK.B", "WIX", "WING", "usANT", "usBRK.B", "us/ANT", "us/stockAAPL",
		"cffIF2609", "cff/IF2609", "shfcu2609", "QHZIMCI", "CSI000300", "WIA_IXIC",
		"hk/00823", "hk/stock00700", "hk/fund02800", "hk/indexHSI",
		"nq400001", "cffo123456", "gfeo123456",
	} {
		if i, err := ParseInstrument(input); err == nil {
			t.Errorf("ParseInstrument(%q) accepted %s", input, i)
		}
		if ex, code, err := DecodeCode(input); err == nil {
			t.Errorf("DecodeCode(%q) accepted %v %q", input, ex, code)
		}
	}
}

func TestParseInstrumentMarketNumberBounds(t *testing.T) {
	for _, input := range []string{"600000.257", "000001.999", "00700.256", "00700.44", "600000.-1", "600000.257.SH"} {
		if i, err := ParseInstrument(input); err == nil {
			t.Errorf("accepted numeric market suffix %q as %v", input, i)
		}
	}
	if _, err := ParseExchange("257"); err == nil || !strings.Contains(err.Error(), "0-255") {
		t.Fatalf("ParseExchange(257) 未按越界报错: %v", err)
	}
	if _, err := ParseExchange("-1"); err == nil {
		t.Fatal("ParseExchange(-1) accepted")
	}
}

func TestInstrumentBlockMarket(t *testing.T) {
	for _, code := range []string{"sh.880001", "sh.881001", "sh/block.880001"} {
		i, err := ParseInstrument(code)
		if err != nil {
			t.Fatal(err)
		}
		market, err := i.Market()
		if err != nil || market != MarketSH || i.Kind() != SecurityBlock {
			t.Fatal(code, market, err)
		}
	}
	for _, code := range []string{"sz.880001", "bj.881001", "sh.000001"} {
		i, err := ParseInstrument(code)
		if err != nil {
			t.Fatal(err)
		}
		market, err := i.Market()
		if err != nil || i.Kind() == SecurityBlock {
			t.Fatal(code, market, err)
		}
	}
}

func TestDomesticInstrumentMarkets(t *testing.T) {
	for _, tc := range []struct {
		code   string
		market MarketID
		kind   SecurityKind
	}{
		{"sh.110075", MarketSH, SecurityBond}, {"sz.123126", MarketSZ, SecurityBond},
		{"sh.118001", MarketSH, SecurityBond}, {"sh.019001", MarketSH, SecurityOther},
		{"sz.131810", MarketSZ, SecurityOther}, {"sz.000001", MarketSZ, SecurityStock},
		{"sh.000001", MarketSH, SecurityIndex}, {"sh.510300", MarketSH, SecurityFund},
		{"bj.920001", MarketBJ, SecurityStock}, {"bj.899050", MarketBJ, SecurityIndex},
		{"nq.830899", MarketNQ, SecurityStock}, {"nq.420008", MarketNQ, SecurityBShare},
	} {
		i, err := ParseInstrument(tc.code)
		if err != nil {
			t.Fatal(err)
		}
		if market, err := i.Market(); err != nil || market != tc.market || i.Kind() != tc.kind {
			t.Fatal(tc.code, market, i.Kind(), err)
		}
	}
	for _, market := range Markets() {
		ex, _ := market.Exchange()
		codes := []string{""}
		if ex == ExchangeNQ {
			// 同一路由有两个品类，空代码无法选择成交量规则。
			if _, ok := (Instrument{Exchange: ex}).Rules(); ok {
				t.Fatal("新三板空代码不应匹配品类")
			}
			codes = []string{"830899", "420008"}
		}
		for _, code := range codes {
			info, ok := (Instrument{Exchange: ex, Code: code}).Rules()
			if !ok || info.Day.VolumeScale < 0 || info.Minute.VolumeScale < 0 || info.Quote.VolumeScale < 0 || info.LongVolumeScale < 0 {
				t.Fatalf("%s %s has invalid volume scale: %+v", market, code, info)
			}
		}
	}
}

func TestExtendedTradePriceScale(t *testing.T) {
	for _, ex := range []Exchange{ExchangeHK, ExchangeHKFund, ExchangeUS, ExchangeCFF, ExchangeCZC, ExchangeDCE, ExchangeSHF, ExchangeGFE, ExchangeHI, ExchangeQHZ} {
		info, known := (Instrument{Exchange: ex}).Rules()
		if !known {
			t.Fatal(ex)
		}
		got, ok := info.ExtendedTradePrice(23660)
		if ex == ExchangeHI || ex == ExchangeQHZ {
			if ok {
				t.Fatal("unconfirmed price scale", ex, got)
			}
		} else if !ok || got != 23.66 {
			t.Fatal(ex, got, ok)
		}
	}
}

func TestHongKongFundWithKnownExchange(t *testing.T) {
	i, err := ParseInstrument("hk/fund.00823")
	if err != nil || i.Exchange != ExchangeHKFund || i.String() != "hk.00823" {
		t.Fatalf("known market 49: %+v, %v", i, err)
	}
}

func TestNumericHongKongRequiresSnapshot(t *testing.T) {
	for _, input := range []string{
		"hk.00700", "HK.00700", "hk.09988", "hk.02849", "hk.02850", "hk.03199", "hk.03200", "hk.03499", "hk.03500",
		"hk.09801", "hk.09850", "hk.82800", "hk.83200", "hk.02800",
	} {
		t.Run(input, func(t *testing.T) {
			if _, err := ParseInstrument(input); err == nil || !strings.Contains(err.Error(), "品种快照") {
				t.Fatalf("ambiguous wire market accepted: %v", err)
			}
			if _, _, err := DecodeCode(input); err == nil {
				t.Fatal("DecodeCode bypassed snapshot routing")
			}
			lookup, needed := LookupInstrument(input)
			if !needed || lookup.Candidates() != "31、49" {
				t.Fatalf("missing snapshot candidates: %+v", lookup)
			}
		})
	}
	snapshot := NewInstrumentSnapshot([]ExInstrument{
		{Market: 31, Code: "02800"}, {Market: 49, Code: "00823"},
	})
	for input, want := range map[string]Exchange{"hk.02800": ExchangeHK, "hk.00823": ExchangeHKFund} {
		calls := 0
		got, err := ResolveInstrument(input, func(lookup InstrumentLookup) (InstrumentSnapshot, error) {
			calls++
			if lookup.Candidates() != "31、49" {
				t.Fatal(lookup)
			}
			return snapshot, nil
		})
		if err != nil || got.Exchange != want || calls != 1 {
			t.Fatalf("%s: %+v, calls=%d, %v", input, got, calls, err)
		}
	}
	sentinel := errors.New("snapshot unavailable")
	if _, err := ResolveInstrument("hk.00823", func(InstrumentLookup) (InstrumentSnapshot, error) {
		return InstrumentSnapshot{}, sentinel
	}); !errors.Is(err, sentinel) {
		t.Fatalf("snapshot loader error lost: %v", err)
	}
	if _, needed := LookupInstrument("hk/fund.00823"); needed {
		t.Fatal("explicit wire market requested a snapshot")
	}
}
