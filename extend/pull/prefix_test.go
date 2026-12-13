package pull

import (
	"os"
	"strings"
	"testing"

	"github.com/injoyai/tdx/v2/protocol"
)

var hkTestSnapshot = protocol.NewInstrumentSnapshot([]protocol.ExInstrument{
	{Market: 31, Code: "00700"}, {Market: 49, Code: "02800"}, {Market: 49, Code: "00823"},
})

func TestMarketPrefixForms(t *testing.T) {
	registerMockOnce.Do(func() { Register(&mockUnit{name: "test"}) })
	for _, tt := range []struct {
		inputs []string
		market protocol.MarketID
		code   string
	}{
		{[]string{"sh600000", "sh.600000", "SH.600000"}, protocol.MarketSH, "sh600000"},
		{[]string{"sz000001", "Sz.000001"}, protocol.MarketSZ, "sz000001"},
		{[]string{"000001.SZ", "000001.sz"}, protocol.MarketSZ, "sz000001"},
		{[]string{"上海600000", "600000.SH"}, protocol.MarketSH, "sh600000"},
		{[]string{"bj920001", "BJ.920001"}, protocol.MarketBJ, "bj920001"},
		{[]string{"sh000001", "SH.000001"}, protocol.MarketSH, "sh000001"},
		{[]string{"sz399001", "sz.399001"}, protocol.MarketSZ, "sz399001"},
		{[]string{"bj899050", "bj.899050"}, protocol.MarketBJ, "bj899050"},
		{[]string{"sh510300", "sh.510300"}, protocol.MarketSH, "sh510300"},
		{[]string{"sh110075", "sh.110075"}, protocol.MarketSH, "sh110075"},
		{[]string{"sz123126", "sz.123126"}, protocol.MarketSZ, "sz123126"},
		{[]string{"sh019001"}, protocol.MarketSH, "sh019001"},
		{[]string{"sh880001", "sh.880001"}, protocol.MarketSH, "sh880001"},
		{[]string{"hk00700", "HK00700", "hk.00700", "HK.00700"}, protocol.MarketHK, "00700"},
		{[]string{"hk02800", "02800", "02800.HK", "hk/fund.02800"}, protocol.MarketHKFund, "02800"},
		{[]string{"hk.00823", "hk/fund.00823"}, protocol.MarketHKFund, "00823"},
		{[]string{"hkHSI", "hk.HSI", "HK.HSI", "Hk.hsi", " hk.HSI "}, protocol.MarketHKIndex, "HSI"},
		{[]string{"hkCES120", "HK.CES120"}, protocol.MarketHKIndex, "CES120"},
		{[]string{"hk.HZ5021", "hkHZ5021"}, protocol.MarketHKIndex, "HZ5021"},
		{[]string{"us.AAPL", "US.AAPL", "Us.aapl"}, protocol.MarketUS, "AAPL"},
		{[]string{"WIX.US", "us.WIX"}, protocol.MarketUS, "WIX"},
		{[]string{"USB.Us", "us.USB"}, protocol.MarketUS, "USB"},
		{[]string{"us.BRK.B", "US.BRK.B", "brk.b.US"}, protocol.MarketUS, "BRK.B"},
		{[]string{"us/stock.AAC+", "aac+.US"}, protocol.MarketUS, "AAC+"},
		{[]string{"us/stock.DCOM-", "us.dcom-"}, protocol.MarketUS, "DCOM-"},
		{[]string{"us.ABC1", "US.abc1"}, protocol.MarketUS, "ABC1"},
		{[]string{"cff.IF2609", "CFF.IF2609", "IF2609.CFF"}, protocol.MarketCFF, "IF2609"},
		{[]string{"czc.SR2609", "CZC.SR2609"}, protocol.MarketCZC, "SR2609"},
		{[]string{"dce.A2609", "DCE.A2609"}, protocol.MarketDCE, "A2609"},
		{[]string{"shf.cu2609", "SHF.cu2609"}, protocol.MarketSHF, "cu2609"},
		{[]string{"gfe.LC2609", "GFE.LC2609"}, protocol.MarketGFE, "LC2609"},
		{[]string{"qhz.T001", "QHZ.T001"}, protocol.MarketQHZ, "T001"},
		{[]string{"qhz.IMCI", "IMCI.QHZ"}, protocol.MarketQHZ, "IMCI"},
		{[]string{"csi.000300", "000300.CsI", "000300.62"}, protocol.MarketCSI, "000300"},
		{[]string{"csi.H30533", "h30533.CSI"}, protocol.MarketCSI, "H30533"},
		{[]string{"csi.932000CN", "932000cn.62"}, protocol.MarketCSI, "932000CN"},
		{[]string{"wi.A_IXIC", "global/index.a_ixic"}, protocol.MarketInternationalIndex, "A_IXIC"},
		{[]string{"HK/STOCK.00700"}, protocol.MarketHK, "00700"},
		{[]string{"HK/INDEX.HSI"}, protocol.MarketHKIndex, "HSI"},
		{[]string{"US/STOCK.AAPL"}, protocol.MarketUS, "AAPL"},
		{[]string{"TeSt.one"}, "test", "one"},
	} {
		for _, input := range tt.inputs {
			t.Run(input, func(t *testing.T) {
				code := tt.code
				got, err := ParseCodeWithSnapshot(input, hkTestSnapshot)
				if err != nil || got.Market != tt.market || got.Code != code {
					t.Fatalf("ParseCode(%q)=%+v, %v; want %s %s", input, got, err, tt.market, code)
				}
			})
		}
	}
}

func TestBuiltinParsersAgree(t *testing.T) {
	for _, s := range []string{"000001.SZ", "BRK.B.US", "hkHSI", "上海600000", "sh.600000", "us.BRK.B", "cff.IF2609", "899050", "hk.CES120"} {
		i, err := protocol.ParseInstrument(s)
		if err != nil {
			t.Fatal(s, err)
		}
		ex, body, err := protocol.DecodeCode(s)
		if err != nil || ex != i.Exchange || body != i.Code {
			t.Fatalf("DecodeCode(%q)=%s/%s, %v; Instrument=%s", s, ex, body, err, i)
		}
		c, err := ParseCode(s)
		if err != nil {
			t.Fatal(s, err)
		}
		market, _ := i.Market()
		if c.Market != market {
			t.Fatalf("ParseCode(%q) market=%s, want %s", s, c.Market, market)
		}
	}
	if _, err := ParseCode("unknown.opaque-code"); err == nil {
		t.Fatal("unregistered market silently accepted")
	}
}

func TestParseCodeRequiresMarketDot(t *testing.T) {
	registerMockOnce.Do(func() { Register(&mockUnit{name: "test"}) })
	for _, input := range []string{
		"ANT", "SHOP", "BRK.B", "usANT", "usBRK.B", "us/stockAAPL",
		"cffIF2609", "cff/IF2609", "CSI000300", "WIA_IXIC", "hk/indexHSI", "TESTone", "test/one",
	} {
		if code, err := ParseCode(input); err == nil {
			t.Errorf("ParseCode(%q) accepted %+v", input, code)
		}
	}
}

func TestHongKongSecurityKeys(t *testing.T) {
	for _, tc := range []struct {
		input, key string
		exchange   protocol.Exchange
	}{
		{"hk/stock.00700", "hk.00700", protocol.ExchangeHK},
		{"hk/index.HSI", "hk.HSI", protocol.ExchangeHI},
		{"hk/fund.02800", "hk.02800", protocol.ExchangeHKFund},
		{"hk/index.HZ5021", "hk.HZ5021", protocol.ExchangeHI},
	} {
		t.Run(tc.input, func(t *testing.T) {
			code, err := ParseCode(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			if key := code.Key(); key != tc.key {
				t.Fatalf("Code.Key() = %q, want %q", key, tc.key)
			}
			if roundTrip, err := ParseCodeWithSnapshot(code.Key(), hkTestSnapshot); err != nil || roundTrip != code {
				t.Fatalf("key changed the security: %+v, %v", roundTrip, err)
			}
			i, err := code.Instrument()
			if err != nil || i.Exchange != tc.exchange || i.Code != code.Code || i.String() != tc.key {
				t.Fatalf("key changed the wire market or symbol: %+v, %v", i, err)
			}
		})
	}
}

func TestMarketRegistryIsCaseInsensitive(t *testing.T) {
	name := "CaseMarket"
	u := &mockUnit{name: name}
	Register(u)
	t.Cleanup(func() {
		registry.Lock()
		delete(registry.units, name)
		registry.Unlock()
	})
	if got, ok := Get(strings.ToLower(name)); !ok || got != u {
		t.Fatal("市场查找区分了大小写")
	}
	for _, input := range []string{"casemarket.one", "CASEMARKET.one"} {
		got, err := ParseCode(input)
		if err != nil || got.Market != protocol.MarketID(name) || got.Code != "one" {
			t.Fatal("自定义市场未保留注册名称", got, err)
		}
	}
	defer func() {
		if recover() == nil {
			t.Fatal("允许仅大小写不同的重复市场注册")
		}
	}()
	Register(&mockUnit{name: strings.ToUpper(name)})
}

func TestRegisterRejectsReservedMarketAlias(t *testing.T) {
	for _, name := range []string{"hk", "US", "ShF"} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("自定义市场占用了内置简称")
				}
			}()
			Register(&mockUnit{name: name})
		})
	}
}

func TestLongerBuiltinMarketPrefixWins(t *testing.T) {
	u := &mockUnit{name: "s"}
	Register(u)
	t.Cleanup(func() {
		registry.Lock()
		delete(registry.units, u.name)
		registry.Unlock()
	})
	got, err := ParseCode("SH.600000")
	if err != nil || got.Market != protocol.MarketSH || got.Code != "sh600000" {
		t.Fatal("built-in market lost to a shorter custom prefix", got, err)
	}
}

func TestMarketPrefixWithUSAndHongKongSymbols(t *testing.T) {
	for _, input := range []string{"SHOP", "SHY", "BJK", "SZL"} {
		code, err := ParseCode("us." + input)
		if err != nil || code.Market != protocol.MarketUS || code.Code != input {
			t.Fatal("误拆美股代码", input, code, err)
		}
	}
	if code, err := ParseCode("HKL"); err != nil || code.Market != protocol.MarketHKIndex || code.Code != "HKL" {
		t.Fatal("误拆裸港股指数", code, err)
	}
	for _, input := range []string{"hk.", "us.", "sh.", "sh.HSI", "hk..HSI", "hk.0070", "us..AAPL", "cff.", "hk/index."} {
		if _, err := ParseCode(input); err == nil {
			t.Fatal("非法显式市场代码被接受", input)
		}
	}
}

func TestBuiltinCodesUseProtocolValidation(t *testing.T) {
	for _, input := range []string{
		"us.12345", "us.ABCDEFGHIJ", "ABCDEFGHIJ", "us.AAPL--", "hk.ABCDEFGHIJ", "cff.12345", "cff.ABCDEFGHI1",
		"cn/stock.sh600000", "cn/index.sh000001", "cn/stock.sh110001", "cn/bond.sh110075", "hk/stock.HSI", "hk/index.00700",
		"hi.HSI",
		"us/stock.12345", "us/stock.ABCDEFGHIJ", "cn/future.us.AAPL", "cn/future.cff/IF2609", "unknown/IF2609",
	} {
		t.Run(input, func(t *testing.T) {
			if got, err := ParseCode(input); err == nil {
				t.Fatal("invalid builtin accepted", got)
			}
		})
	}
	got, err := ParseCode("SH.600000")
	if err != nil || got.Market != protocol.MarketSH {
		t.Fatal("market code was not normalized", got, err)
	}
	registerMockOnce.Do(func() { Register(&mockUnit{name: "test"}) })
	got, err = ParseCode("test.arbitrary-opaque-code")
	if err != nil || got.Code != "arbitrary-opaque-code" {
		t.Fatal("custom market validation changed", got, err)
	}
}

func TestInvalidBuiltinFailsBeforeCreatingDatabase(t *testing.T) {
	dir := t.TempDir()
	for _, input := range []string{"us.12345", "us.ABCDEFGHIJ", "cn/stock.hk00700", "ANT", "usANT", "BRK.B", "cffIF2609"} {
		s, err := New(&Config{Store: testStore(dir), Codes: []string{input}})
		if err == nil {
			s.Close()
			t.Fatal("invalid input initialized service", input)
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatal("invalid codes created files", files, err)
	}
}

func TestSharedHongKongCodeRequiresMarketEvidence(t *testing.T) {
	for _, tt := range []struct {
		code   string
		market protocol.MarketID
	}{
		{"00700", protocol.MarketHK},
		{"02800", protocol.MarketHKFund},
		{"00823", protocol.MarketHKFund},
	} {
		input := "hk." + tt.code
		got, err := ParseCode(input)
		if err != nil || got.Market != tt.market || got.Code != tt.code || got.Key() != input {
			t.Fatalf("ParseCode(%q) = %v, %v", input, got, err)
		}
	}
	if c, err := ParseCode("hk.99999"); err == nil || !strings.Contains(err.Error(), "候选市场 31、49") {
		t.Fatal(c, err)
	}
	got, err := ParseCodeWithSnapshot("hk.00823", hkTestSnapshot)
	if err != nil || got.Market != protocol.MarketHKFund || got.Code != "00823" {
		t.Fatal(got, err)
	}
	duplicated := protocol.NewInstrumentSnapshot([]protocol.ExInstrument{
		{Market: 31, Code: "00823"}, {Market: 49, Code: "00823"},
	})
	if c, err := ParseCodeWithSnapshot("hk.00823", duplicated); err == nil || !strings.Contains(err.Error(), "31 和 49") {
		t.Fatal(c, err)
	}
	explicit, err := ParseCode("02800.31")
	if err != nil || explicit.Market != protocol.MarketHK {
		t.Fatal(explicit, err)
	}
	if _, err := explicit.Instrument(); err != nil {
		t.Fatal(err)
	}
}
