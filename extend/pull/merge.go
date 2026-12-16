package pull

import (
	"slices"

	"github.com/injoyai/tdx/v2/extend/model"
)

// 任一组成记录金额未知时，合计仍未知；不改写输入指针。
func sumAmount(a, b *float64) *float64 {
	if a == nil || b == nil {
		return nil
	}
	v := *a + *b
	return &v
}

// 周期合并只计算原始浮点字段，避免经过整数厘损失港美股等市场的价格精度。

// DayToPeriod 将日线按固定 N 根分块合并（非日历对齐）；n<=1 原样返回。
func DayToPeriod(ks []*model.KlineDay, n int) []*model.KlineDay {
	if n <= 1 {
		return ks
	}
	var out []*model.KlineDay
	for start := 0; start < len(ks); {
		end := start + min(n, len(ks)-start)
		k := *ks[start]
		for _, v := range ks[start+1 : end] {
			if k.Open == 0 {
				k.Open = v.Open
			}
			k.High, k.Low = max(k.High, v.High), min(k.Low, v.Low)
			k.Time, k.Close = v.Time, v.Close
			k.Volume += v.Volume
			k.Amount = sumAmount(k.Amount, v.Amount)
		}
		out = append(out, &k)
		start = end
	}
	return out
}

// MinuteToPeriod 按输入顺序每 N 根合并，不排序，不对齐交易日或时段。n<=1 原样返回。
// 从存储读取同一源日期内跨午夜的分钟线后，请用 MinuteToSessions 按交易顺序聚合。
func MinuteToPeriod(ks []*model.KlineMinute, n int) []*model.KlineMinute {
	if n <= 1 {
		return ks
	}
	var out []*model.KlineMinute
	for group := range slices.Chunk(ks, n) {
		out = append(out, mergeMinutes(group))
	}
	return out
}

// mergeMinutes 合并已按时间顺序分好的一组分钟，保持来源的量额单位。
func mergeMinutes(group []*model.KlineMinute) *model.KlineMinute {
	var amount float64
	k := &model.KlineMinute{Time: group[len(group)-1].Time, Amount: &amount}
	hasPrice := false
	for _, v := range group {
		k.Volume += v.Volume
		if v.Amount == nil {
			k.Amount = nil
		} else {
			amount += *v.Amount
		}
		if v.Source != "" {
			k.Source = v.Source
		}
		// 分笔合成的首笔成交前空分钟没有价格。原生零价仍参与合并。
		if v.Source == model.MinuteSourceTrade && v.Volume == 0 && v.Open == 0 && v.High == 0 && v.Low == 0 && v.Close == 0 {
			continue
		}
		if !hasPrice {
			k.Open, k.High, k.Low = v.Open, v.High, v.Low
			hasPrice = true
		} else {
			k.High, k.Low = max(k.High, v.High), min(k.Low, v.Low)
		}
		k.Close = v.Close
	}
	return k
}
