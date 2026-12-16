package protocol

import (
	"encoding/binary"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDecodeQuoteListCategory(t *testing.T) {
	empty := make([]byte, 602)
	binary.LittleEndian.PutUint16(empty[0:2], 0)
	items, err := MEx.DecodeQuoteList(empty, ExQuoteListCache{Category: 2})
	if err != nil || len(items) != 0 {
		t.Fatalf("零记录应返回空列表: %v, %d", err, len(items))
	}
	if _, err := MEx.DecodeQuoteList(empty, ExQuoteListCache{Category: 9}); err == nil ||
		!strings.Contains(err.Error(), "不支持") {
		t.Fatalf("不支持的类别未报错: %v", err)
	}
}

func TestQuoteProtocolUsesRoute(t *testing.T) {
	for _, tc := range []struct {
		code string
		want MarketProtocol
	}{
		{"sz/stock.000001", ProtocolStandard},
		{"us.AAPL", ProtocolExtended},
		{"hk/stock.00700", ProtocolExtended},
		// 港股共享代码的候选路由协议一致，选择扩展市场后由快照消歧。
		{"hk.02800", ProtocolExtended},
	} {
		got, err := QuoteProtocol(tc.code)
		if err != nil || got != tc.want {
			t.Fatalf("QuoteProtocol(%q)=%q, %v", tc.code, got, err)
		}
	}
	if _, err := QuoteProtocol("00700.257"); err == nil {
		t.Fatal("越界编号未被拒绝")
	}
}

type quoteTestMarket struct {
	Market
	calls atomic.Int32
}

func (m *quoteTestMarket) Resolve(code MarketCode, snapshot InstrumentSnapshot) (Instrument, error) {
	m.calls.Add(1)
	if code.Symbol == "MIXED" {
		return snapshot.Resolve(InstrumentLookup{
			Code: code.Symbol, Prefix: "quotetest", Exchanges: []Exchange{code.Exchange, ExchangeSH},
		})
	}
	return m.Market.Resolve(code, snapshot)
}

// 市场注册表在同一测试进程内共享，重复运行时复用已注册的对象。
var quoteFixture quoteTestMarket

func TestQuoteProtocolResolvesOnce(t *testing.T) {
	m := &quoteFixture
	if m.Market == nil {
		base, err := NewMarket(MarketDef{Key: "quotetest", Exchange: 221, CodePattern: "[A-Z]+"})
		if err != nil {
			t.Fatal(err)
		}
		m.Market = base
		if err := Register(m); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ code, message string }{
		{"quotetest.ABC", ""},
		{"quotetest.123", "没有匹配"},
		{"quotetest.MIXED", "协议不一致"},
	} {
		m.calls.Store(0)
		got, err := QuoteProtocol(tc.code)
		if tc.message == "" {
			if err != nil || got != ProtocolExtended {
				t.Fatal(got, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.message) {
			t.Fatalf("%s 返回了意外的错误 %v", tc.code, err)
		}
		if n := m.calls.Load(); n != 1 {
			t.Errorf("%s 调用了 %d 次 Resolve", tc.code, n)
		}
	}
}
