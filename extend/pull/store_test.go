package pull

import (
	"sync"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/protocol"
)

// 临时服务：构造最小 Service 用于存储测试。
var registerMockOnce sync.Once

func testService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	// 测试环境未注册内置市场，注册一个仅供测试的市场（多个测试共用，只注册一次）；
	// 用完整键 "test.xxx" 通过 ParseCode 路由到该市场
	registerMockOnce.Do(func() { Register(&mockUnit{name: "test"}) })
	s, err := New(&Config{
		Store:      testStore(dir),
		Codes:      []string{"test.sh.600000"},
		RetryDelay: time.Millisecond,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// mockUnit 仅用于满足 New 的 Unit 非空校验。
type mockUnit struct{ name string }

func (*mockUnit) Schedule() Schedule {
	return Schedule{TimeZone: "Asia/Shanghai", CloseTime: "15:30", Delay: 5 * time.Minute}
}

func (u *mockUnit) Name() string { return u.name }
func (*mockUnit) Codes(s *Service) ([]model.Code, error) {
	return nil, nil
}
func (*mockUnit) FetchDay(s *Service, code model.Code) error {
	return nil
}
func (*mockUnit) FetchMinute(s *Service, code model.Code) error {
	return nil
}

func TestParseCode(t *testing.T) {
	cases := []struct {
		in     string
		market protocol.MarketID
		code   string
	}{
		{"sh.600000", protocol.MarketSH, "sh600000"},
		{"sz.000001", protocol.MarketSZ, "sz000001"},
		{"sz/stock.300750", protocol.MarketSZ, "sz300750"},
		{"bj/stock.920001", protocol.MarketBJ, "bj920001"},
		{"sh/fund.510300", protocol.MarketSH, "sh510300"},
		{"sz/fund.159915", protocol.MarketSZ, "sz159915"},
		{"sh/index.000001", protocol.MarketSH, "sh000001"},
		{"sz/index.399001", protocol.MarketSZ, "sz399001"},
		{"sh/block.880001", protocol.MarketSH, "sh880001"},
		{"bj/index.899050", protocol.MarketBJ, "bj899050"},
		{"hk.00700", protocol.MarketHK, "00700"},
		{"hk.HSI", protocol.MarketHKIndex, "HSI"},
		{"hk.VHSI", protocol.MarketHKIndex, "VHSI"},
		// 美股
		{"us.AAPL", protocol.MarketUS, "AAPL"},
		// 期货
		{"cff.IF2609", protocol.MarketCFF, "IF2609"},
		{"shf.cu2609", protocol.MarketSHF, "cu2609"},
		// 完整键
		{"hk/stock.00700", protocol.MarketHK, "00700"},
		{"us/stock.AAPL", protocol.MarketUS, "AAPL"},
		{"hk/index.HSI", protocol.MarketHKIndex, "HSI"},
		{"hk/index.CES120", protocol.MarketHKIndex, "CES120"},
	}
	for _, c := range cases {
		got, err := ParseCodeWithSnapshot(c.in, hkTestSnapshot)
		if err != nil {
			t.Errorf("ParseCode(%q) err: %v", c.in, err)
			continue
		}
		if got.Market != c.market || got.Code != c.code {
			t.Errorf("ParseCode(%q) = {%s, %s}, want {%s, %s}", c.in, got.Market, got.Code, c.market, c.code)
		}
	}
	// 无法识别
	for _, s := range []string{"", "1A0001", "abcdefg1", "XX600000", "12345678901"} {
		if _, err := ParseCode(s); err == nil {
			t.Errorf("ParseCode(%q) 应返回错误", s)
		}
	}
}
