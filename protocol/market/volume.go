package market

// SharesPerLot 是协议百股单位的股数，不代表交易所每手的实际股数。
const SharesPerLot = 100

// BondsPerLot 是标准行情可转债分时、分笔、报价、类型 4 日线及分钟 K 线每手的张数。
const BondsPerLot = 10

// MatchesDayVolume 按标准日线数量槽的 float32 精度比较两个业务量。
func (r InstrumentRules) MatchesDayVolume(shares, daily int64) bool {
	scale := r.Day.VolumeScale
	return scale > 0 && float32(float64(shares)/float64(scale)) == float32(float64(daily)/float64(scale))
}
