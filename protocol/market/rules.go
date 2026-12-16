package market

import (
	"fmt"
	"math"
	"time"
)

// MarketProtocol 行情协议，分别对应标准行情 7709 和扩展行情 7727。
type MarketProtocol string

const (
	ProtocolStandard MarketProtocol = "standard"
	ProtocolExtended MarketProtocol = "extended"
)

// KlineInfo 记录请求类型及原始解码量转为最小单位的倍率。
type KlineInfo struct {
	Category    uint8
	VolumeScale int64 // 转为股数或张数的倍率。Fields.Volume 为真时必须大于 0。
}

// ToStorageVolume 换算为最小单位；禁止零/负倍率、负数量和整数溢出。
func (k KlineInfo) ToStorageVolume(volume int64) (int64, error) {
	if k.VolumeScale <= 0 || volume < 0 || volume > math.MaxInt64/k.VolumeScale {
		return 0, fmt.Errorf("成交量 %d 无法按倍率 %d 转换为最小单位", volume, k.VolumeScale)
	}
	return volume * k.VolumeScale, nil
}

// KlineMode identifies the response layout used for a K-line query.
type KlineMode uint8

const (
	KlinePage KlineMode = iota
	KlineRange
)

// KlineAmount identifies the field carrying the amount in a decoded record.
type KlineAmount uint8

const (
	NoKlineAmount KlineAmount = iota
	AmountInAmount
	AmountInPosition
)

// Fields describes the unified numeric fields provided by an SDK query.
type Fields struct {
	Price  bool
	Volume bool
	Amount bool
}

// Periods is the set of protocol categories accepted by an SDK query.
type Periods uint16

const AllPeriods Periods = (1 << (TypeKlineYear + 1)) - 1

func (p Periods) Supports(category uint8) bool {
	return category <= TypeKlineYear && p&(1<<category) != 0
}

// KlineRule describes the requested category and its decoded data.
type KlineRule struct {
	KlineInfo
	Supported   bool
	Fields      Fields
	AmountField KlineAmount
	AmountScale float64
	Kind        string // standard protocol decoder selection
}

// Kline maps a requested period and response layout to their protocol rules.
func (m InstrumentRules) Kline(category uint8, mode KlineMode) KlineRule {
	requested := category
	switch category {
	case TypeKlineDay, TypeKlineDay2:
		category = m.Day.Category
		if category != TypeKlineDay && category != TypeKlineDay2 {
			return KlineRule{KlineInfo: KlineInfo{Category: requested}}
		}
	case TypeKlineMinute, TypeKlineMinute2:
		category = m.Minute.Category
		if mode == KlineRange && m.Protocol == ProtocolExtended {
			// 扩展区间报文的周期固定为 7，与分页分钟的编号无关。
			category = TypeKlineMinute
		}
		if category != TypeKlineMinute && category != TypeKlineMinute2 {
			return KlineRule{KlineInfo: KlineInfo{Category: requested}}
		}
	}
	rule := KlineRule{
		KlineInfo: KlineInfo{Category: category, VolumeScale: m.KlineVolumeScale(category)},
		Kind:      m.Kind,
	}
	switch {
	case category == TypeKlineDay || category == TypeKlineDay2:
		rule.Fields = m.DayFields
	case IsIntraday(category):
		rule.Fields = m.IntradayFields
	default:
		rule.Fields = m.LongFields
	}
	switch mode {
	case KlinePage:
		rule.Supported = m.KlinePeriods.Supports(category)
	case KlineRange:
		if requested == TypeKlineMinute || requested == TypeKlineMinute2 {
			// 已有扩展市场也可能使用分页的一分钟别名声明区间能力。
			rule.Supported = m.RangePeriods.Supports(category) ||
				(m.Protocol == ProtocolExtended && m.RangePeriods.Supports(TypeKlineMinute2))
		}
	}
	if !rule.Supported {
		rule.Fields = Fields{}
		return rule
	}
	if m.Protocol == ProtocolExtended && mode == KlineRange {
		rule.Fields.Amount = m.RangeAmountScale != 0
	}
	if !rule.Fields.Amount {
		return rule
	}
	if m.Protocol == ProtocolStandard {
		rule.AmountField, rule.AmountScale = AmountInAmount, 1
	} else if mode == KlineRange {
		rule.AmountField, rule.AmountScale = AmountInPosition, m.RangeAmountScale
	} else {
		rule.AmountField, rule.AmountScale = AmountInAmount, m.ExtendedKlineAmountScale(category)
	}
	return rule
}

// QuoteRule describes five-level quote quantity and price precision.
type QuoteRule struct {
	Supported       bool
	Fields          Fields
	VolumeScale     int64
	UseCodeDecimals bool
	PriceDecimals   int8 // 固定标准报价小数位，零值保留解码器的默认精度。
	NoDepth         bool // 统一报价不输出协议中的五档槽位。
}

// TickRule describes the quantity slot and price encoding of a minute or trade tick.
// AmountScale is used when the quantity slot carries money.
type TickRule struct {
	Nature       TradeNature
	Supported    bool
	Fields       Fields
	VolumeScale  int64
	AmountScale  int64
	PriceDivisor float64 // Fields.Price 为真时必须为有限正数。
}

// InstrumentRules describes the wire fields and units for a resolved security.
// Supported declarations describe SDK normalization support. They do not promise
// that a server holds data for every security and requested date.
type InstrumentRules struct {
	KlinePeriods                          Periods
	RangePeriods                          Periods
	DayFields, IntradayFields, LongFields Fields
	Protocol                              MarketProtocol
	Security                              SecurityKind
	Kind                                  string // standard K-line decoder
	Day, Minute                           KlineInfo
	LongVolumeScale                       int64
	MinuteMiddlewares                     MinuteMiddlewares `json:"-"`
	MinuteRevision                        uint64            `json:"-"` // 路由内的运行时配置版本，仅用于检测并发修改
	fixLunch                              bool
	clock                                 *marketClock
	MinuteClockWrap                       bool  // 同一源日期内允许分钟钟面跨午夜。
	AuctionMinute                         bool  // 允许在支持的时段拆出竞价分钟。
	Finance                               bool  // 支持标准财务报文。
	Day9VolumeScale                       int64 // 类型 9 与当前日线的量纲不同才单独声明。
	Quote                                 QuoteRule
	TimeShare, Trade                      TickRule

	// Extended K-line amount scales convert source fields to the quote currency.
	// Paged bars use Amount. Range bars use the Position slot.
	DayAmountScale, MinuteAmountScale, LongAmountScale, RangeAmountScale float64

	// StandardMinuteVolumeDivisor divides the raw standard intraday quantity slot.
	StandardMinuteVolumeDivisor int64
	FinanceSharesScale          float64
	FinanceAmountScale          float64
}

type marketClock struct {
	source, local *time.Location
}

// MinuteLocation 返回日内 K 线换算后的时区。未声明来源时区时沿用调用方的日期边界。
func (m InstrumentRules) MinuteLocation(fallback *time.Location) *time.Location {
	if m.clock == nil {
		return fallback
	}
	return m.clock.local
}

// TimeShareTime 返回扩展分时的 HH:MM。历史分时以请求日为基准，原始小时已包含跨日偏移。
// 实时分时没有日期，或市场没有声明来源时区时，只还原源钟面。
func (m InstrumentRules) TimeShareTime(day time.Time, hour, minute int) string {
	if day.IsZero() || m.clock == nil {
		return fmt.Sprintf("%02d:%02d", hour%24, minute)
	}
	at := time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, m.clock.source)
	return at.In(m.clock.local).Format("15:04")
}

// KlineTime 按市场声明将日内报文的时分还原为当地时分，保留报文日期。
func (m InstrumentRules) KlineTime(category uint8, raw string) (string, error) {
	if m.clock == nil || !IsIntraday(category) {
		return raw, nil
	}
	const layout = "2006-01-02 15:04"
	label, err := time.Parse(layout, raw)
	if err != nil {
		return "", err
	}
	at, err := m.clock.onDate(label, label.Hour(), label.Minute(), 0)
	if err != nil {
		return "", err
	}
	return at.Format(layout), nil
}

// TradeTime 按市场声明换算历史分笔时分秒。实时分笔无日期，保留源钟面。
func (m InstrumentRules) TradeTime(day time.Time, hour, minute, second int) (string, error) {
	if day.IsZero() || m.clock == nil {
		return fmt.Sprintf("%02d:%02d:%02d", hour, minute, second), nil
	}
	at, err := m.clock.onDate(day, hour, minute, second)
	if err != nil {
		return "", err
	}
	return at.Format(time.TimeOnly), nil
}

// 分笔和 K 线的源钟面在午夜回零。只接受唯一匹配市场日期的候选。
func (c *marketClock) onDate(label time.Time, hour, minute, second int) (time.Time, error) {
	var result time.Time
	for day := -1; day <= 1; day++ {
		source := time.Date(label.Year(), label.Month(), label.Day()+day, hour, minute, second, 0, c.source)
		local := source.In(c.local)
		if local.YearDay() != label.YearDay() || local.Year() != label.Year() ||
			source.Hour() != hour || source.Minute() != minute {
			continue
		}
		if !result.IsZero() {
			return time.Time{}, fmt.Errorf("行情时间 %s %02d:%02d:%02d 从 %s 到 %s 对应多个时刻", label.Format(time.DateOnly), hour, minute, second, c.source, c.local)
		}
		result = local
	}
	if result.IsZero() {
		return time.Time{}, fmt.Errorf("行情时间 %s %02d:%02d:%02d 从 %s 到 %s 无对应时刻", label.Format(time.DateOnly), hour, minute, second, c.source, c.local)
	}
	return result, nil
}

// MinuteClockWraps 表示统一分钟线在同一日期内仍可能按报文顺序从 23:59 回到 00:00。
func (m InstrumentRules) MinuteClockWraps() bool {
	return m.Protocol == ProtocolExtended && m.MinuteClockWrap
}

func (m *InstrumentRules) setTickVolume(scale int64) {
	m.Quote.VolumeScale = scale
	m.TimeShare.VolumeScale = scale
	m.Trade.VolumeScale = scale
}

// KlineVolumeScale 返回实际报文周期的成交量倍率。请求别名应先通过 Kline 解析。
func (m InstrumentRules) KlineVolumeScale(category uint8) int64 {
	switch {
	case category == TypeKlineDay && m.Protocol == ProtocolStandard && m.Day9VolumeScale != 0:
		return m.Day9VolumeScale
	case category == TypeKlineDay || category == TypeKlineDay2:
		return m.Day.VolumeScale
	case IsIntraday(category):
		return m.Minute.VolumeScale
	default:
		return m.LongVolumeScale
	}
}

// HasKlineVolume 报告该市场及周期是否提供可用的成交数量。
func (m InstrumentRules) HasKlineVolume(category uint8) bool {
	rule := m.Kline(category, KlinePage)
	return rule.Supported && rule.Fields.Volume && rule.VolumeScale > 0
}

// PriceScale 将标准报价解码值校准到品种固定精度或代码表提供的精度。
func (m QuoteRule) PriceScale(decimal int8) float64 {
	if !m.UseCodeDecimals {
		if m.PriceDecimals <= 0 {
			return 1
		}
		decimal = m.PriceDecimals
	}
	return math.Pow10(2 - int(decimal))
}

// ExtendedTradePrice 将扩展分笔价格转为报价单位，仅在价格尺度已确认时返回 true。
func (m InstrumentRules) ExtendedTradePrice(raw uint32) (float64, bool) {
	d := m.Trade.PriceDivisor
	if !m.Trade.Supported || !m.Trade.Fields.Price || m.Protocol != ProtocolExtended || !(d > 0 && d <= math.MaxFloat64) {
		return 0, false
	}
	price := float64(raw) / d
	if math.IsInf(price, 0) {
		return 0, false
	}
	return price, true
}

// HasExtendedKlineAmount 报告该市场和周期的扩展协议金额是否可用。
func (m InstrumentRules) HasExtendedKlineAmount(category uint8) bool {
	rule := m.Kline(category, KlinePage)
	return rule.Supported && rule.Fields.Amount
}

// ExtendedKlineAmountScale 返回扩展 K 线金额转为原币种的倍率，0 表示协议不提供金额。
func (m InstrumentRules) ExtendedKlineAmountScale(category uint8) float64 {
	switch {
	case category == TypeKlineDay || category == TypeKlineDay2:
		return m.DayAmountScale
	case IsIntraday(category):
		return m.MinuteAmountScale
	case AllPeriods.Supports(category):
		return m.LongAmountScale
	default:
		return 0
	}
}

// StandardKlineVolume 换算标准协议的非负原始数量，指数乘法溢出时返回 -1。
func (m InstrumentRules) StandardKlineVolume(volume int64, category uint8, kind string) int64 {
	if (IsIntraday(category) || category == TypeKlineDay2) && m.StandardMinuteVolumeDivisor > 0 {
		// 日线的除数与指数布局的倍率相抵时，直接保留整手，避免先整除丢失余数。
		if category == TypeKlineDay2 && category == m.Day.Category &&
			kind == KindIndex && m.StandardMinuteVolumeDivisor == SharesPerLot {
			return volume
		}
		volume /= m.StandardMinuteVolumeDivisor
	}
	if kind == KindIndex {
		if volume > math.MaxInt64/SharesPerLot {
			return -1
		}
		volume *= SharesPerLot
	}
	return volume
}

// StandardKlineBusinessVolume 按实际报文周期将标准协议原始数量槽位换算为最小单位。
// category 使用实际报文周期，例如沪深可转债日线用 TypeKlineDay2。统一结果的业务周期不能用于解码。
//
// 与 StandardKlineVolume 不同，分钟除数和倍率在一次换算中合并计算，不会先整除而丢失余数。
// 余数部分不足一个最小单位时按整数截断，其余情况保留全部数量；负量与溢出返回错误。
func (m InstrumentRules) StandardKlineBusinessVolume(volume int64, category uint8, kind string) (int64, error) {
	if volume < 0 {
		return 0, fmt.Errorf("成交量 %d 不能为负", volume)
	}
	scale := m.KlineVolumeScale(category)
	if scale <= 0 {
		if m.Kline(category, KlinePage).Fields.Volume {
			return 0, fmt.Errorf("周期 %d 的成交量倍率无效", category)
		}
		return 0, nil
	}
	if kind == KindIndex {
		if scale > math.MaxInt64/SharesPerLot {
			return 0, fmt.Errorf("成交量 %d 的换算倍率溢出", volume)
		}
		scale *= SharesPerLot
	}
	divisor := int64(1)
	if IsIntraday(category) || category == TypeKlineDay2 {
		divisor = m.StandardMinuteVolumeDivisor
		if divisor <= 0 {
			return 0, fmt.Errorf("分钟成交量除数无效: %d", divisor)
		}
	}
	if divisor == 1 {
		if volume > math.MaxInt64/scale {
			return 0, fmt.Errorf("成交量 %d 无法按倍率 %d 转换为最小单位", volume, scale)
		}
		return volume * scale, nil
	}
	whole, rest := volume/divisor, volume%divisor
	if whole > math.MaxInt64/scale || rest > math.MaxInt64/scale {
		return 0, fmt.Errorf("成交量 %d 无法按倍率 %d 转换为最小单位", volume, scale)
	}
	out := whole * scale
	add := rest * scale / divisor
	if out > math.MaxInt64-add {
		return 0, fmt.Errorf("成交量 %d 无法按倍率 %d 转换为最小单位", volume, scale)
	}
	return out + add, nil
}

// SupportsFinance 表示该品种能否按标准财务报文解释。
func (m InstrumentRules) SupportsFinance() bool {
	return m.Protocol == ProtocolStandard && m.Finance
}

// FinanceScales returns the standard protocol's share and currency scales.
func (m InstrumentRules) FinanceScales() (shares, amount float64) {
	return m.FinanceSharesScale, m.FinanceAmountScale
}
