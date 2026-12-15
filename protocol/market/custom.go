package market

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
)

// Definition describes a 7727 market using the existing K-line layouts.
// Key is both the code prefix and storage key. Code case is preserved.
type Definition struct {
	Key               ID
	Exchange          Exchange
	CodePattern       string // Full-code RE2 pattern.
	Security          SecurityKind
	DayVolumeScale    int64 // 0 leaves volume unavailable.
	MinuteVolumeScale int64
	MinuteClockWrap   bool    `json:",omitempty"`
	AmountScale       float64 // Shared amount scale, used when both period scales are zero.
	DayAmountScale    float64 `json:",omitempty"`
	MinuteAmountScale float64 `json:",omitempty"`
	TimeZone          string  `json:",omitempty"`
	CloseTime         string  `json:",omitempty"`
}

type customMarket struct {
	def     Definition
	pattern *regexp.Regexp
}

// New constructs a 7727 market with the existing paged day and one-minute layouts.
func New(def Definition) (Market, error) {
	if !validMarketKey(def.Key.String()) {
		return nil, fmt.Errorf("无效市场键 %q", def.Key)
	}
	if def.CodePattern == "" {
		return nil, fmt.Errorf("市场 %s 缺少代码格式", def.Key)
	}
	pattern, err := regexp.Compile(def.CodePattern)
	if err != nil {
		return nil, err
	}
	pattern.Longest()
	if def.DayVolumeScale < 0 || def.MinuteVolumeScale < 0 ||
		!validAmountScale(def.AmountScale) || !validAmountScale(def.DayAmountScale) || !validAmountScale(def.MinuteAmountScale) ||
		(def.AmountScale != 0 && (def.DayAmountScale != 0 || def.MinuteAmountScale != 0)) {
		return nil, fmt.Errorf("市场 %s 的量额倍率无效", def.Key)
	}
	if def.Security == "" {
		def.Security = SecurityOther
	}
	switch def.Security {
	case SecurityOther, SecurityStock, SecurityIndex, SecurityFund, SecurityBond, SecurityBlock, SecurityFuture:
	default:
		return nil, fmt.Errorf("市场 %s 的品种分类无效", def.Key)
	}
	return customMarket{def: def, pattern: pattern}, nil
}

func validAmountScale(scale float64) bool {
	return scale >= 0 && scale <= math.MaxFloat64/math.MaxFloat32
}

func (m customMarket) Info() MarketSpec {
	name := m.def.Key.String()
	if slices.Contains(rawExchanges, m.def.Exchange) {
		name = m.def.Exchange.rawName()
	}
	return MarketSpec{
		Prefix: m.def.Key.String(), Name: name,
		TimeZone: m.def.TimeZone, CloseTime: m.def.CloseTime,
		Route: RouteInfo{
			ID: m.def.Key, Exchange: m.def.Exchange, Name: name,
			Protocol: ProtocolExtended, CodeSource: CodeListExtended,
		},
	}
}

func (m customMarket) Match(code string) bool {
	match := m.pattern.FindStringIndex(code)
	return match != nil && match[0] == 0 && match[1] == len(code)
}

func (m customMarket) Resolve(code Code, _ InstrumentSnapshot) (Instrument, error) {
	_, _, valid := symbolParts(code.Symbol, "._-")
	return validateInstrument(m.def.Exchange, code, valid)
}

func (m customMarket) Rules(i Instrument) (InstrumentRules, error) {
	if err := checkExchange(i.Exchange, m.def.Exchange); err != nil {
		return InstrumentRules{}, err
	}
	r := ExtendedRules(m.def.Security)
	r.KlinePeriods = 1<<TypeKlineDay2 | 1<<TypeKlineMinute2
	r.RangePeriods = 0
	r.MinuteClockWrap = m.def.MinuteClockWrap
	r.Day.VolumeScale, r.Minute.VolumeScale = m.def.DayVolumeScale, m.def.MinuteVolumeScale
	r.DayFields.Volume, r.IntradayFields.Volume = m.def.DayVolumeScale > 0, m.def.MinuteVolumeScale > 0
	r.DayAmountScale, r.MinuteAmountScale = m.def.DayAmountScale, m.def.MinuteAmountScale
	if m.def.AmountScale > 0 {
		r.DayAmountScale, r.MinuteAmountScale = m.def.AmountScale, m.def.AmountScale
	}
	r.DayFields.Amount, r.IntradayFields.Amount = r.DayAmountScale > 0, r.MinuteAmountScale > 0
	return r, nil
}

// 手写对象用 Version 标识业务规则。配置对象还需按匹配顺序纳入代码和量价规则，排除调度。
func applicationIdentity(info MarketInfo, objects []Market) string {
	var definitions []*Definition
	for j, object := range objects {
		if m, ok := object.(customMarket); ok {
			def := m.def
			def.TimeZone, def.CloseTime = "", ""
			if len(objects) == 1 {
				// 旧版单对象期货缺少此字段时曾隐含跨午夜，不能复用这个有歧义的标识。
				// 只在标识中补写 false，不改变配置的序列化或实际交易规则。
				if def.Security == SecurityFuture && !def.MinuteClockWrap {
					data, _ := json.Marshal(struct {
						Definition
						MinuteClockWrap bool
					}{def, def.MinuteClockWrap})
					return string(data)
				}
				data, _ := json.Marshal(def)
				return string(data)
			}
			if definitions == nil {
				definitions = make([]*Definition, len(objects))
			}
			definitions[j] = &def
		}
	}
	data, _ := json.Marshal(struct {
		Prefix, Version string
		Routes          []RouteInfo
		Definitions     []*Definition `json:",omitempty"`
	}{info.Prefix, info.Version, info.Routes, definitions})
	return string(data)
}
