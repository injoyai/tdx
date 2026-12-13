package protocol

import "testing"

// TestClassificationAcceptsMarketQualifiedForms 保证同一标准证券的带市场标识写法分类一致。
func TestClassificationAcceptsMarketQualifiedForms(t *testing.T) {
	for _, tc := range []struct {
		a, b              string
		stock, etf, index bool
	}{
		{"sh.000001", "sh/index.000001", false, false, true},
		{"sz.399001", "sz/index.399001", false, false, true},
		{"sz.000001", "sz/stock.000001", true, false, false},
		{"sh.600000", "sh/stock.600000", true, false, false},
		{"sz.159558", "sz/fund.159558", false, true, false},
	} {
		if IsStock(tc.a) != tc.stock || IsStock(tc.b) != tc.stock {
			t.Fatalf("IsStock(%s/%s)", tc.a, tc.b)
		}
		if IsETF(tc.a) != tc.etf || IsETF(tc.b) != tc.etf {
			t.Fatalf("IsETF(%s/%s)", tc.a, tc.b)
		}
		if IsIndex(tc.a) != tc.index || IsIndex(tc.b) != tc.index {
			t.Fatalf("IsIndex(%s/%s)", tc.a, tc.b)
		}
	}
	// 裸 6 位代码仍不在公开支持范围内（与既有契约一致）。
	for _, code := range []string{"880741", "881101", "000001"} {
		if IsIndex(code) {
			t.Fatalf("IsIndex(%q) 应要求市场标识", code)
		}
	}
	// 扩展市场基金不能被当作 ETF。
	if IsETF("hk/fund.00823") {
		t.Fatal("港股基金不应视为 ETF")
	}
}
