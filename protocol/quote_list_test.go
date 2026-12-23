package protocol

import (
	"encoding/binary"
	"math"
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

func TestQuoteListVolumeAndAmount(t *testing.T) {
	// 2026-12-23 批量报价样本。港股内外盘与同一时段单证券报价一致。
	for _, tc := range []struct {
		market, category     uint8
		code                 string
		volume, inner, outer uint32
		amount               float32
		slot66               uint32
	}{
		{31, 2, "00003", 430851, 215426, 215425, 3093454.75, 1073646508},
		{49, 2, "02800", 470000, 235000, 235000, 10588641, 1072079308},
		{47, 3, "IC2701", 1326, 632, 694, 1709980672, 62018},
	} {
		b := make([]byte, 2+300)
		b[0] = 1
		row := b[2:]
		row[0] = tc.market
		copy(row[1:10], tc.code)
		binary.LittleEndian.PutUint32(row[42:], tc.volume)
		binary.LittleEndian.PutUint32(row[50:], math.Float32bits(tc.amount))
		binary.LittleEndian.PutUint32(row[54:], tc.inner)
		binary.LittleEndian.PutUint32(row[58:], tc.outer)
		binary.LittleEndian.PutUint32(row[66:], tc.slot66)
		if tc.category == 2 {
			// 港股样本的盘口全为零，构造各档互异的价量以检出错位。
			for i := range 5 {
				binary.LittleEndian.PutUint32(row[70+4*i:], math.Float32bits(float32(10-i)))
				binary.LittleEndian.PutUint32(row[90+4*i:], uint32(100+i))
				binary.LittleEndian.PutUint32(row[110+4*i:], math.Float32bits(float32(11+i)))
				binary.LittleEndian.PutUint32(row[130+4*i:], uint32(200+i))
			}
		} else {
			binary.LittleEndian.PutUint32(row[70:], math.Float32bits(6430.8))
			binary.LittleEndian.PutUint32(row[90:], 1)
			binary.LittleEndian.PutUint32(row[110:], math.Float32bits(6432.4))
			binary.LittleEndian.PutUint32(row[130:], 2)
		}
		items, err := MEx.DecodeQuoteList(b, ExQuoteListCache{Category: tc.category})
		if err != nil || len(items) != 1 {
			t.Fatal(items, err)
		}
		got := items[0]
		if got.ZongLiang != int64(tc.volume) || got.Amount != float64(tc.amount) ||
			got.Inner != int64(tc.inner) || got.Outer != int64(tc.outer) {
			t.Errorf("%s 批量报价量额不符: %+v", tc.code, got)
		}
		if tc.category == 2 {
			if got.ChiCang != 0 || got.Bid != [5]float64{10, 9, 8, 7, 6} || got.Ask != [5]float64{11, 12, 13, 14, 15} ||
				got.BidVol != [5]int64{100, 101, 102, 103, 104} || got.AskVol != [5]int64{200, 201, 202, 203, 204} {
				t.Errorf("%s 港股五档或持仓不符: %+v", tc.code, got)
			}
		} else if got.ChiCang != tc.slot66 ||
			got.Bid != [5]float64{float64(float32(6430.8))} || got.BidVol != [5]int64{1} ||
			got.Ask != [5]float64{float64(float32(6432.4))} || got.AskVol != [5]int64{2} {
			t.Errorf("%s 期货持仓或买卖一档不符: %+v", tc.code, got)
		}
	}
}

func TestCFFIndexAndFutureQuotes(t *testing.T) {
	// 市场 47 同一页的指数与合约。指数的两处数量是涨跌家数。
	b := make([]byte, 2+2*300)
	b[0] = 2
	index, contract := b[2:302], b[302:]
	index[0], contract[0] = ExchangeCFF.Uint8(), ExchangeCFF.Uint8()
	copy(index[1:10], "IF300")
	binary.LittleEndian.PutUint32(index[42:], 78_116_326)
	binary.LittleEndian.PutUint32(index[50:], math.Float32bits(203_594_268_672))
	binary.LittleEndian.PutUint32(index[54:], 39_058_688)
	binary.LittleEndian.PutUint32(index[58:], 39_057_638)
	binary.LittleEndian.PutUint32(index[90:], 94)
	binary.LittleEndian.PutUint32(index[130:], 198)
	copy(contract[1:10], "IF2701")
	binary.LittleEndian.PutUint32(contract[42:], 13_758)
	binary.LittleEndian.PutUint32(contract[66:], 60_088)
	binary.LittleEndian.PutUint32(contract[70:], math.Float32bits(3923.4))
	binary.LittleEndian.PutUint32(contract[90:], 1)
	binary.LittleEndian.PutUint32(contract[110:], math.Float32bits(3923.8))
	binary.LittleEndian.PutUint32(contract[130:], 1)

	rows, err := MEx.DecodeQuoteList(b, ExQuoteListCache{Category: 3})
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	want := QuoteListItem{Market: 47, Code: "IF300", ZongLiang: 7_811_632_600,
		Inner: 3_905_868_800, Outer: 3_905_763_800, Amount: 203_594_268_672}
	if rows[0] != want {
		t.Errorf("指数报价错误: %+v", rows[0])
	}
	if q := rows[1]; q.Code != "IF2701" || q.ZongLiang != 13_758 || q.ChiCang != 60_088 ||
		q.Bid[0] != float64(float32(3923.4)) || q.Ask[0] != float64(float32(3923.8)) || q.BidVol[0] != 1 || q.AskVol[0] != 1 {
		t.Errorf("同页合约报价错误: %+v", q)
	}
	q, err := MEx.DecodeQuote(index)
	if err != nil || q.ZongLiang != want.ZongLiang || q.NeiPan != want.Inner || q.WaiPan != want.Outer ||
		q.BidVol != [5]int64{} || q.AskVol != [5]int64{} {
		t.Errorf("指数单证券报价错误: %+v, %v", q, err)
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
