package protocol

import (
	"encoding/hex"
	"math"
	"testing"
)

func TestGBKToUTF8(t *testing.T) {
	s := "789c6378c1cec7a5cbcbc061c5b4898987b9050ed1f90c65b74c1825bd18c1b42890fecff09c81819191f13fc3c9f3bb169f5e7dfefeb5ef57f7199a305009308208e5b32bb6bcbf7014871200176e1df3"
	//s := "b1cb74001c00000000000d005100bd00789c6378c1cecb252ace6066c5b4898987b9050ed1f90cc5b74c18a5bc18c1b43490fecff09c81819191f13fc3c9f3bb169f5e7dfefeb5ef57f7199a305009308208e5b32bb6bcbf70148712002d7f1e13"
	bs, err := hex.DecodeString(s)
	if err != nil {
		t.Error(err)
		return
	}
	t.Log(string(bs[68:]))
	bs = GBKToUTF8(bs)
	t.Log(string(bs))
}

func TestFloat32Value(t *testing.T) {
	for _, want := range []float32{0, 0.5, 1, 10, 436, 587760.1875} {
		bits := math.Float32bits(want)
		if got := float32Value(bits); got != float64(want) {
			t.Errorf("float32Value(%08x) = %v, want %v", bits, got, want)
		}
	}
}

func TestIsConvertibleBond(t *testing.T) {
	for _, code := range []string{"sh.110075", "sh/bond.111000", "sh.113001", "sh.118001", "sz.123064", "sz.125001", "sz.126001", "sz.127001", "sz.128001"} {
		if !IsConvertibleBond(code) {
			t.Errorf("IsConvertibleBond(%q) = false, want true", code)
		}
	}
	for _, code := range []string{"sh.600000", "sz.000001", "sh.510300", "sz.159919", "sh.000001", "110075"} {
		if IsConvertibleBond(code) {
			t.Errorf("IsConvertibleBond(%q) = true, want false", code)
		}
	}
	// 可转债 AddPrefix: 沪市 110/111/113/118 -> sh, 深市 123/125/126/127/128 -> sz
	shBonds := map[string]string{"110075": "sh.110075", "111000": "sh.111000", "113001": "sh.113001", "118001": "sh.118001"}
	for code, want := range shBonds {
		if got := AddPrefix(code); got != want {
			t.Errorf("AddPrefix(%q) = %q, want %q", code, got, want)
		}
	}
	szBonds := map[string]string{"123064": "sz.123064", "125001": "sz.125001", "126001": "sz.126001", "127001": "sz.127001", "128001": "sz.128001"}
	for code, want := range szBonds {
		if got := AddPrefix(code); got != want {
			t.Errorf("AddPrefix(%q) = %q, want %q", code, got, want)
		}
	}
}

func TestBlockIndex(t *testing.T) {
	// 板块指数(880xxx/881xxx)自动补 sh 前缀, 且判定为指数而非股票。
	for _, code := range []string{"880741", "880301", "881101"} {
		if got := AddPrefix(code); got != "sh."+code {
			t.Errorf("AddPrefix(%q) = %q, want %q", code, got, "sh."+code)
		}
		full := "sh." + code
		if !IsIndex(full) {
			t.Errorf("IsIndex(%q) = false, want true", full)
		}
		if IsStock(full) {
			t.Errorf("IsStock(%q) = true, want false", full)
		}
		if IsIndex(code) {
			t.Errorf("IsIndex(%q) = true, want false(需要带前缀)", code)
		}
	}
	// 非板块指数不受影响
	if got := AddPrefix("000001"); got != "sz.000001" {
		t.Errorf("AddPrefix(000001) = %q, want sz.000001", got)
	}
	if got := AddPrefix("399001"); got != "sz.399001" {
		t.Errorf("AddPrefix(399001) = %q, want sz.399001", got)
	}
	if got := AddPrefix("600000"); got != "sh.600000" {
		t.Errorf("AddPrefix(600000) = %q, want sh.600000", got)
	}
}

func TestFloat32(t *testing.T) {
	t.Log(Float32([]byte{0x00, 0x00, 0x20, 0x41})) //10
}

func TestParseExchange(t *testing.T) {
	// 数字字符串
	for _, s := range []string{"0", "1", "2", "44", "8", "9", "31", "74", "62", "102", "38", "47", "28", "29", "30", "66", "27", "33", "34", "7", "4", "5", "6", "67", "42"} {
		ex, err := ParseExchange(s)
		if err != nil {
			t.Errorf("ParseExchange(%q) error: %v", s, err)
			continue
		}
		if ex.String() == "unknown" {
			t.Errorf("ParseExchange(%q) = unknown", s)
		}
	}
	// 小写缩写
	expects := map[string]Exchange{
		"sz": ExchangeSZ, "sh": ExchangeSH, "bj": ExchangeBJ, "nq": ExchangeNQ,
		"sho": ExchangeSHO, "szo": ExchangeSZO, "hk": ExchangeHK, "us": ExchangeUS,
		"csi": ExchangeCSI, "cni": ExchangeCNI, "hg": ExchangeHG, "cff": ExchangeCFF,
		"czc": ExchangeCZC, "dce": ExchangeDCE, "shf": ExchangeSHF,
		"gfe": ExchangeGFE, "of": ExchangeOF, "fb": ExchangeFB,
		"cffo": ExchangeCFFO, "czco": ExchangeCZCO, "dceo": ExchangeDCEO,
		"shfo": ExchangeSHFO, "gfeo": ExchangeGFEO, "qhz": ExchangeQHZ,
	}
	for s, want := range expects {
		got, err := ParseExchange(s)
		if err != nil {
			t.Errorf("ParseExchange(%q) error: %v", s, err)
			continue
		}
		if got != want {
			t.Errorf("ParseExchange(%q) = %v, want %v", s, got, want)
		}
	}
	// 中文名称
	zhExpects := map[string]Exchange{
		"深圳": ExchangeSZ, "上海": ExchangeSH, "北京": ExchangeBJ, "新三板": ExchangeNQ,
		"香港交易所": ExchangeHK, "美国股票": ExchangeUS, "货币型基金": ExchangeFB,
	}
	for s, want := range zhExpects {
		got, err := ParseExchange(s)
		if err != nil {
			t.Errorf("ParseExchange(%q) error: %v", s, err)
			continue
		}
		if got != want {
			t.Errorf("ParseExchange(%q) = %v, want %v", s, got, want)
		}
	}
	// 非法输入
	if _, err := ParseExchange("xx"); err == nil {
		t.Error("ParseExchange(\"xx\") 应当返回错误")
	}
}

func TestExchangeWithoutRoute(t *testing.T) {
	for _, tc := range []struct {
		ex           Exchange
		id           MarketID
		number       uint8
		prefix, name string
	}{
		{ExchangeFE, MarketFE, 10, "fe", "基本汇率"},
		{ExchangeFX, MarketFX, 11, "fx", "交叉汇率"},
		{ExchangeCO, MarketCO, 16, "co", "纽约COMEX"},
		{ExchangeNY, MarketNY, 17, "ny", "纽约NYMEX"},
		{ExchangeCB, MarketCB, 18, "cb", "芝加哥CBOT"},
		{ExchangePR, MarketPR, 23, "pr", "香港金融期货"},
		{ExchangePJ, MarketPJ, 24, "pj", "香港金融期权"},
		{ExchangePH, MarketPH, 25, "ph", "香港股票期货"},
		{ExchangePQ, MarketPQ, 26, "pq", "香港股票期权"},
		{ExchangeHB, MarketHB, 43, "hb", "B股转H股"},
		{ExchangeGY, MarketGY, 54, "gy", "国债预发行"},
		{ExchangeTA, MarketTA, 56, "ta", "阳光私募基金"},
		{ExchangeTB, MarketTB, 57, "tb", "券商集合理财"},
		{ExchangeTC, MarketTC, 58, "tc", "券商货币理财"},
		{ExchangeMA, MarketMA, 60, "ma", "主力期货合约"},
		{ExchangeEG, MarketEG, 65, "eg", "广州套利期货"},
		{ExchangeUZ, MarketUZ, 70, "uz", "扩展市场板块"},
		{ExchangeDE, MarketDE, 73, "de", "德国股票"},
		{ExchangeSE, MarketSE, 78, "se", "新加坡股票"},
		{ExchangeIB, MarketIB, 90, "ib", "债券类"},
		{ExchangeFD, MarketFD, 91, "fd", "资金市场"},
		{ExchangeAP, MarketAP, 98, "ap", "港股暗盘"},
		{ExchangeCM, MarketCM, 100, "cm", "代码镜像"},
		{ExchangeMZ, MarketMZ, 105, "mz", "更多其它指数"},
	} {
		if _, ok := tc.id.Info(); ok || tc.id.String() != tc.prefix {
			t.Fatalf("预留市场键 %q 不符或已注册，期望 %q", tc.id, tc.prefix)
		}
		if tc.ex.Uint8() != tc.number || tc.ex.String() != tc.prefix || tc.ex.Name() != tc.name {
			t.Fatalf("市场 %d 的简称或名称不符: %s %s", tc.number, tc.ex, tc.ex.Name())
		}
		for _, input := range []string{tc.prefix, tc.name} {
			if got, err := ParseExchange(input); err != nil || got != tc.ex {
				t.Fatalf("ParseExchange(%q) = %d, %v", input, got, err)
			}
		}
		if _, ok := tc.ex.Route(); ok {
			t.Fatalf("%s 仅有枚举，不应有行情路由", tc.prefix)
		}
		if _, _, err := DecodeCode(tc.prefix + ".123456"); err == nil {
			t.Fatalf("%s 未定义证券代码规则，不应默认接受六位数字", tc.prefix)
		}
	}
}

func TestHongKongGEM(t *testing.T) {
	route, ok := ExchangeKG.Route()
	if !ok || route.ID != MarketKG || route.Exchange != 48 || route.Name != "香港创业板" ||
		route.Protocol != ProtocolExtended || route.CodeSource != CodeListExtended || route.Snapshot || route.QuoteListCategory != 2 {
		t.Fatal(route, ok)
	}
	for _, name := range []string{"kg", "48", route.Name} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeKG {
			t.Fatal(name, ex, err)
		}
	}
	for _, code := range []string{"kg.08017", "KG/Stock.08017"} {
		i, err := ParseInstrument(code)
		if err != nil || i.Exchange != ExchangeKG || i.Kind() != SecurityStock || i.QueryCode() != "kg.08017" ||
			i.CodeKey() != "kg/stock.08017" || i.StorageCode() != "08017" {
			t.Fatal(code, i, err)
		}
	}
	for _, code := range []string{"kg.8017", "kg.008017", "kg.0801A", "kg.HSI", "kg/fund.08017", "kg08017", "08017", "48.08017"} {
		if _, _, err := DecodeCode(code); err == nil {
			t.Errorf("accepted invalid GEM code %q", code)
		}
	}
}

func TestShanghaiGoldExchange(t *testing.T) {
	route, ok := ExchangeSGE.Route()
	if !ok || route.ID != MarketSGE || route.Exchange != 46 || route.Name != "上海黄金日结行情" || route.CodeSource != CodeListExtended {
		t.Fatal(route, ok)
	}
	for _, name := range []string{"sge", route.Name} {
		if ex, err := ParseExchange(name); err != nil || ex != ExchangeSGE {
			t.Fatal(name, ex, err)
		}
	}
	for _, symbol := range []string{"Au99.99", "iAu99.5", "Pt99.95", "Au100g", "PGC30g", "NYAuTN06", "mAu(T+D)", "Ag(T+D)"} {
		i, err := ParseInstrument("SGE." + symbol)
		if err != nil || i.Exchange != ExchangeSGE || i.StorageCode() != symbol || i.QueryCode() != "sge."+symbol {
			t.Fatal(symbol, i, err)
		}
	}
	for _, code := range []string{"sge.123456", "sge.AU99.99", "sge.Au9999", "sge.Au(T+D", "sge.Au99.99.SH"} {
		if _, _, err := DecodeCode(code); err == nil {
			t.Errorf("accepted invalid SGE code %q", code)
		}
	}
}

func TestHongKongExchangePrefix(t *testing.T) {
	for _, ex := range []Exchange{ExchangeHK, ExchangeHKFund, ExchangeHI} {
		if got := ex.String(); got != "hk" {
			t.Errorf("market %d prefix = %q, want hk", ex, got)
		}
	}
	for input, want := range map[string]Exchange{"hk": ExchangeHK, "27": ExchangeHI, "49": ExchangeHKFund, "香港基金": ExchangeHKFund, "港股指数": ExchangeHI} {
		if ex, err := ParseExchange(input); err != nil || ex != want {
			t.Errorf("ParseExchange(%q) = %d, %v, want %d", input, ex, err, want)
		}
	}
	if _, err := ParseExchange("hi"); err == nil {
		t.Error("accepted removed exchange alias hi")
	}
	for _, input := range []string{"hi.HSI", "HSI.hi", "hiHZ5021"} {
		if i, err := ParseInstrument(input); err == nil {
			t.Errorf("accepted removed instrument prefix or suffix %q as %s", input, i)
		}
	}
}

func TestDecodeCode(t *testing.T) {
	// 正常路径
	good := []struct {
		in  string
		ex  Exchange
		num string
	}{
		{"sz.000001", ExchangeSZ, "000001"},
		{"sh.600000", ExchangeSH, "600000"},
		{"bj.920000", ExchangeBJ, "920000"},
		{"sh/index.000001", ExchangeSH, "000001"},
		{"sz/index.399001", ExchangeSZ, "399001"},
		{"nq.400001", ExchangeNQ, "400001"},
		{"NQ.400001", ExchangeNQ, "400001"},
		{"cffo.IO910669", ExchangeCFFO, "IO910669"},
		{"gfeo.LC924ABL", ExchangeGFEO, "LC924ABL"},
		{"sh.000001", ExchangeSH, "000001"}, //上证指数
		{"sh/block.880741", ExchangeSH, "880741"},
		{"sh.881101", ExchangeSH, "881101"},
		{"hk/stock.00700", ExchangeHK, "00700"},
		{"hk/fund.02800", ExchangeHKFund, "02800"},
		{"hk/stock.09988", ExchangeHK, "09988"},

		// 美股
		{"us.AAPL", ExchangeUS, "AAPL"},
		{"us.BRK.B", ExchangeUS, "BRK.B"},
		{"us.brk.b", ExchangeUS, "BRK.B"}, //小写自动转大写
		{"us.SHOP", ExchangeUS, "SHOP"},   //美股代码 SHOP,不得误解析为 sh+OP

		// 期货合约(需显式前缀)
		{"cff.IF2609", ExchangeCFF, "IF2609"},
		{"dce.A2609", ExchangeDCE, "A2609"},
		{"shf.CU2608", ExchangeSHF, "CU2608"},
		{"czc.SR2609", ExchangeCZC, "SR2609"},
		{"gfe.SI2609", ExchangeGFE, "SI2609"},
	}
	for _, c := range good {
		ex, num, err := DecodeCode(c.in)
		if err != nil {
			t.Errorf("DecodeCode(%q) error: %v", c.in, err)
			continue
		}
		if ex != c.ex || num != c.num {
			t.Errorf("DecodeCode(%q) = (%v,%q), want (%v,%q)", c.in, ex, num, c.ex, c.num)
		}
	}
	// 非法路径:必须明确报错,不得静默解析
	bad := []string{
		"123456789",   //纯数字9位
		"xx000001",    //非法前缀
		"sh0000010",   //9位数字无合法前缀
		"",            //空串
		"sz",          //只有前缀
		"sh",          //只有前缀
		"IF2609",      //期货裸合约,无法确定交易所,需显式前缀
		"cffo.123456", //中金所期权使用名录中的八位编码
		"gfeo.123456", //广期所期权使用名录中的八位编码
		"shf.6000000", //代码超长
		"us.1",        //美股不能是纯数字
		"000001.XX",   //点后缀非交易所
	}
	for _, in := range bad {
		if _, _, err := DecodeCode(in); err == nil {
			t.Errorf("DecodeCode(%q) 应当返回错误", in)
		}
	}
}
