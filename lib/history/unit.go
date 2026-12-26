package history

import (
	"math"
	"math/big"
	"sort"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
)

// 仅描述 hsjday.zip 的文件格式。证券分类沿用 SDK，不能套用 TCP 日线的量价编码。
type unit struct {
	priceDivisor int64
	volumeScale  int64
	legacyScale  int64
}

const legacyBShareScale = 20

func dayUnit(i protocol.Instrument) unit {
	bond := unit{priceDivisor: 10000, volumeScale: protocol.BondsPerLot}
	index := unit{priceDivisor: 100, volumeScale: protocol.SharesPerLot}
	switch i.Kind() {
	case protocol.SecurityStock:
		return unit{priceDivisor: 100, volumeScale: 1}
	case protocol.SecurityBShare:
		if i.Exchange == protocol.ExchangeSZ {
			return unit{priceDivisor: 100, volumeScale: 1, legacyScale: legacyBShareScale}
		}
		return unit{priceDivisor: 1000, volumeScale: 1}
	case protocol.SecurityFund:
		return unit{priceDivisor: 1000, volumeScale: 1}
	case protocol.SecurityBond:
		return bond
	case protocol.SecurityIndex, protocol.SecurityBlock:
		return index
	case protocol.SecurityOther:
		// 官网归档还包含历史号段和回购。这里只选择文件编码，不注册行情品种。
		switch i.Exchange.String() + i.Code[:3] {
		case "sh132", "sh204", "sz120", "sz124", "sz129", "bj821":
			return bond
		case "sz131":
			if i.Code[3] == '8' || i.Code[3] == '9' {
				return bond
			}
		case "sz184", "sz188":
			return unit{priceDivisor: 1000, volumeScale: 1, legacyScale: protocol.SharesPerLot}
		case "sh888", "sh999", "sz395":
			return index
		}
	}
	return unit{}
}

func (u unit) kline(r DayRecord, t time.Time) *protocol.Kline {
	if u.priceDivisor == 0 {
		return nil
	}
	scale := u.volumeScale
	if u.legacyScale != 0 && (r.Volume != 0 || r.Amount != 0) {
		// 深市早期 B 股、封闭基金在同一文件内混用了两种数量单位。
		// 只接受能由当日量额和价格区间唯一确定的解释。
		current := u.matches(r, scale)
		legacy := u.matches(r, u.legacyScale)
		if current == legacy {
			return nil
		}
		if legacy {
			scale = u.legacyScale
		}
	}
	if scale <= 0 || int64(r.Volume) > math.MaxInt64/scale {
		return nil
	}
	div := float64(u.priceDivisor)
	return &protocol.Kline{
		Time:   t,
		Open:   float64(r.Open) / div,
		High:   float64(r.High) / div,
		Low:    float64(r.Low) / div,
		Close:  float64(r.Close) / div,
		Volume: int64(r.Volume) * scale,
		Amount: float64(r.Amount),
	}
}

func (u unit) matches(r DayRecord, scale int64) bool {
	if r.Volume == 0 || r.Low == 0 || r.High < r.Low || scale <= 0 || int64(r.Volume)+1 > math.MaxInt64/scale {
		return false
	}
	// 旧文件按整组截断，实际数量可能在 [base, base+scale) 内。
	// 尾数只用于判断单位，不补进返回的成交量。
	base := int64(r.Volume) * scale
	// 早期深市 B 股的整千港元金额沿用文件的千元精度。
	thousands := scale == legacyBShareScale && math.Mod(float64(r.Amount), 1000) == 0
	if r.Amount < u.amountBound(r.Low, base, thousands, false) {
		return false
	}
	// 每个整数数量对应一个金额区间，相邻区间可能不相连。上下界都随
	// 数量单调不减，找到上界足够的最小数量后，只需核对同一数量的下界。
	tail := sort.Search(int(scale), func(i int) bool {
		return u.amountBound(r.High, base+int64(i), thousands, true) >= r.Amount
	})
	if tail == 0 {
		return true // base 的下界已经检查过。
	}
	return tail < int(scale) && u.amountBound(r.Low, base+int64(tail), thousands, false) <= r.Amount
}

// 仅在判别混合单位时使用。先算整数价量积，避免大数溢出，直接将
// 精确商舍入为文件的 float32。先把价格转为浮点会改变中点舍入方向。
func (u unit) amountBound(price uint32, volume int64, thousands, upper bool) float32 {
	var product big.Int
	product.Mul(big.NewInt(int64(price)), big.NewInt(volume))
	divisor := u.priceDivisor
	if thousands {
		divisor *= 1000
		if upper {
			product.Add(&product, big.NewInt(divisor-1))
		}
		product.Quo(&product, big.NewInt(divisor))
		product.Mul(&product, big.NewInt(1000))
		divisor = 1
	}
	var amount big.Rat
	v, _ := amount.SetFrac(&product, big.NewInt(divisor)).Float32()
	return v
}
