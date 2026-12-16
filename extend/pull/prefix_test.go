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
		{[]string{"600000", "sh600000", "SH600000", "sh.600000", "SH.600000", "sh/stock.600000"}, protocol.MarketSH, "sh600000"},
		{[]string{"000001", "sz000001", "sz.000001", "sz/stock.000001"}, protocol.MarketSZ, "sz000001"},
		{[]string{"sh900901", "sh.900901", "SH/BShare.900901"}, protocol.MarketSH, "sh900901"},
		{[]string{"sz200012", "sz.200012", "sz/bshare.200012"}, protocol.MarketSZ, "sz200012"},
		{[]string{"920000", "bj920000", "bj.920000", "bj/stock.920000"}, protocol.MarketBJ, "bj920000"},
		{[]string{"bj920001", "bj.920001", "bj/stock.920001"}, protocol.MarketBJ, "bj920001"},
		{[]string{"sh000001", "sh.000001", "sh/index.000001"}, protocol.MarketSH, "sh000001"},
		{[]string{"sz.399001", "sz/index.399001"}, protocol.MarketSZ, "sz399001"},
		{[]string{"bj899050", "bj.899050", "bj/index.899050"}, protocol.MarketBJ, "bj899050"},
		{[]string{"sh.510300", "sh/fund.510300"}, protocol.MarketSH, "sh510300"},
		{[]string{"sh.110075", "sh/bond.110075"}, protocol.MarketSH, "sh110075"},
		{[]string{"sz.123126", "sz/bond.123126"}, protocol.MarketSZ, "sz123126"},
		{[]string{"sh.019001"}, protocol.MarketSH, "sh019001"},
		{[]string{"sh.880001", "sh/block.880001"}, protocol.MarketSH, "sh880001"},
		{[]string{"hk.00700", "HK.00700", "hk/stock.00700", "HK/Stock.00700"}, protocol.MarketHK, "00700"},
		{[]string{"hk.02800", "hk/fund.02800"}, protocol.MarketHKFund, "02800"},
		{[]string{"hk.00823", "hk/fund.00823"}, protocol.MarketHKFund, "00823"},
		{[]string{"hk.HSI", "hk/index.HSI", "HK/INDEX.HSI", "hk.hsi", " hk.HSI "}, protocol.MarketHKIndex, "HSI"},
		{[]string{"hk.CES120"}, protocol.MarketHKIndex, "CES120"},
		{[]string{"hk.HZ5021"}, protocol.MarketHKIndex, "HZ5021"},
		{[]string{"us.AAPL", "us/stock.AAPL", "us.aapl"}, protocol.MarketUS, "AAPL"},
		{[]string{"us.WIX"}, protocol.MarketUS, "WIX"},
		{[]string{"us.USB"}, protocol.MarketUS, "USB"},
		{[]string{"us.BRK.B", "us.brk.b"}, protocol.MarketUS, "BRK.B"},
		{[]string{"us/stock.AAC+", "us.aac+"}, protocol.MarketUS, "AAC+"},
		{[]string{"us/stock.DCOM-", "us.dcom-"}, protocol.MarketUS, "DCOM-"},
		{[]string{"us.ABC1"}, protocol.MarketUS, "ABC1"},
		{[]string{"cff.IF2609"}, protocol.MarketCFF, "IF2609"},
		{[]string{"czc.SR2609"}, protocol.MarketCZC, "SR2609"},
		{[]string{"dce.A2609"}, protocol.MarketDCE, "A2609"},
		{[]string{"shf.cu2609"}, protocol.MarketSHF, "cu2609"},
		{[]string{"gfe.LC2609"}, protocol.MarketGFE, "LC2609"},
		{[]string{"qhz.T001"}, protocol.MarketQHZ, "T001"},
		{[]string{"qhz.IMCI"}, protocol.MarketQHZ, "IMCI"},
		{[]string{"csi.000300"}, protocol.MarketCSI, "000300"},
		{[]string{"csi.H30533"}, protocol.MarketCSI, "H30533"},
		{[]string{"csi.932000CN"}, protocol.MarketCSI, "932000CN"},
		{[]string{"wi.A_IXIC", "global/index.a_ixic"}, protocol.MarketInternationalIndex, "A_IXIC"},
		{[]string{"test.one", "TEST.one"}, "test", "one"},
		{[]string{"test.Brk.B", "TEST.Brk.B"}, "test", "Brk.B"},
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
	for _, s := range []string{"sz/stock.000001", "us/stock.BRK.B", "hk/index.HSI", "sh/stock.600000", "sh.600000", "us.BRK.B", "cff.IF2609", "bj.899050", "hk.CES120"} {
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

func TestParseCodeRejectsInvalidMarketForms(t *testing.T) {
	registerMockOnce.Do(func() { Register(&mockUnit{name: "test"}) })
	for _, input := range []string{
		"HK00700", "hk00700", "00001", "399001", "899050", "510300", "110075", "880001",
		"600000.sh", "600000.1", "上海600000", "hkHSI", "HSI", "00700.31", "Aa12.TESTEX",
		"sh/index.600000", "sh/stock.000001", "sz/block.880001", "bj/fund.920001", "sh/other.019001",
		"ANT", "SHOP", "BRK.B", "usANT", "usBRK.B", "us/stockAAPL",
		"cffIF2609", "cff/IF2609", "CSI000300", "WIA_IXIC", "hk/indexHSI", "TESTone", "test/one", "test.", "hi.HSI",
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
	for _, input := range []string{"casemarket.Aa12", "CASEMARKET.Aa12", "CaseMarket.Aa12"} {
		got, err := ParseCode(input)
		if err != nil || got.Market != protocol.MarketID(name) || got.Code != "Aa12" || got.Key() != "casemarket.Aa12" {
			t.Fatal("自定义市场未保留注册名称或代码大小写", got, err)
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
	for _, name := range []string{"hk", "US", "ShF", "hi", "HI", "unknown", "us.BRK", "custom/hi", "custom//stock", "9market", "bad name"} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("允许注册无效或保留的市场名 %q", name)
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
	got, err := ParseCode("sh.600000")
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
	if code, err := ParseCode("hk.HKL"); err != nil || code.Market != protocol.MarketHKIndex || code.Code != "HKL" {
		t.Fatal("误拆港股指数", code, err)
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
	got, err := ParseCode("sh.600000")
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
		if c, err := ParseCode(input); err == nil || !strings.Contains(err.Error(), "候选市场 31、49") {
			t.Fatalf("ParseCode(%q) without market evidence = %v, %v", input, c, err)
		}
		got, err := ParseCodeWithSnapshot(input, hkTestSnapshot)
		if err != nil || got.Market != tt.market || got.Code != tt.code || got.Key() != input {
			t.Fatalf("ParseCodeWithSnapshot(%q) = %v, %v", input, got, err)
		}
	}
	if c, err := ParseCode("hk.99999"); err == nil || !strings.Contains(err.Error(), "候选市场 31、49") {
		t.Fatal(c, err)
	}
	duplicated := protocol.NewInstrumentSnapshot([]protocol.ExInstrument{
		{Market: 31, Code: "00823"}, {Market: 49, Code: "00823"},
	})
	if c, err := ParseCodeWithSnapshot("hk.00823", duplicated); err == nil || !strings.Contains(err.Error(), "31 和 49") {
		t.Fatal(c, err)
	}
	explicit, err := ParseCode("hk/stock.02800")
	if err != nil || explicit.Market != protocol.MarketHK {
		t.Fatal(explicit, err)
	}
	if _, err := explicit.Instrument(); err != nil {
		t.Fatal(err)
	}
}

func TestKindKeysShareWireAndStorage(t *testing.T) {
	for _, tc := range []struct {
		full, short string
		ex          protocol.Exchange
	}{
		{"sh/stock.600000", "sh.600000", protocol.ExchangeSH},
		{"sh/index.000001", "sh.000001", protocol.ExchangeSH},
		{"sh/fund.510300", "sh.510300", protocol.ExchangeSH},
		{"sh/bond.113052", "sh.113052", protocol.ExchangeSH},
		{"sh/block.880741", "sh.880741", protocol.ExchangeSH},
		{"sz/stock.000001", "sz.000001", protocol.ExchangeSZ},
		{"bj/index.899050", "bj.899050", protocol.ExchangeBJ},
		{"csi/index.000300", "csi.000300", protocol.ExchangeCSI},
		{"wi/index.A_IXIC", "wi.A_IXIC", protocol.ExchangeWI},
		{"qhz/index.IMCI", "qhz.IMCI", protocol.ExchangeQHZ},
		{"cff/future.IF2609", "cff.IF2609", protocol.ExchangeCFF},
		{"czc/future.SR2609", "czc.SR2609", protocol.ExchangeCZC},
		{"shf/future.cu2609", "shf.cu2609", protocol.ExchangeSHF},
		{"dce/future.A2609", "dce.A2609", protocol.ExchangeDCE},
		{"gfe/future.LC2609", "gfe.LC2609", protocol.ExchangeGFE},
	} {
		key, body, _ := strings.Cut(tc.full, ".")
		id := protocol.MarketID(key)
		if ex, ok := id.Exchange(); !ok || ex != tc.ex {
			t.Fatal(key, ex)
		}
		if _, ok := Get(key); ok {
			t.Fatalf("%s created a second pull unit", key)
		}
		i, err := id.ParseInstrument(body)
		if err != nil || i.QueryCode() != tc.short || i.CodeKey() != tc.full {
			t.Fatal(key, i, err)
		}
		full, err := ParseCode(tc.full)
		if err != nil {
			t.Fatal(err)
		}
		short, err := ParseCode(tc.short)
		if err != nil || full != short || full.Code != i.StorageCode() {
			t.Fatal(full, short, err)
		}
	}
}

func TestHongKongProbedRouteAvailableOffline(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() {
		if err := protocol.MarketHK.Use(protocol.WithStore(nil)); err != nil {
			t.Error(err)
		}
	})
	if err := protocol.MarketHK.Use(protocol.FileStore(dir)); err != nil {
		t.Fatal(err)
	}
	const code = "hk.98991"
	l, ok := protocol.LookupInstrument(code)
	if !ok {
		t.Fatal("missing candidates")
	}
	if _, err := l.Probe(t.Context(), func(i protocol.Instrument) (bool, error) { return i.Exchange == protocol.ExchangeHKFund, nil }); err != nil {
		t.Fatal(err)
	}
	if err := protocol.MarketHK.Use(protocol.FileStore(dir)); err != nil {
		t.Fatal(err)
	}
	if c, err := ParseCode(code); err != nil || c.Market != protocol.MarketHKFund {
		t.Fatal(c, err)
	}
	s := protocol.NewInstrumentSnapshot([]protocol.ExInstrument{{Market: 31, Code: "98991"}})
	if c, err := ParseCodeWithSnapshot(code, s); err != nil || c.Market != protocol.MarketHK {
		t.Fatal(c, err)
	}
	if c, err := ParseCode(code); err != nil || c.Market != protocol.MarketHKFund {
		t.Fatal("snapshot overwrote shared table", c, err)
	}
}
