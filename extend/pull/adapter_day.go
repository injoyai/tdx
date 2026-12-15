package pull

import (
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/storage"
)

// 日线增量从最后一根开始。查询期间不持有数据库事务，提交时核对同一条尾记录。
func pullDaysResult(s *Service, code model.Code, fetch func(string) ([]tdx.Kline, error)) (FetchResult, error) {
	result := FetchResult{Known: true}
	if err := s.checkOpen(); err != nil {
		return result, err
	}
	store, _ := s.store.(storage.DayTailStore)
	var last string
	var previous *model.KlineDay
	var err error
	if store != nil {
		previous, err = store.LastDay(code)
		if previous != nil {
			last = previous.Time
		}
	} else {
		last, err = s.store.LastDayTime(code)
	}
	if err != nil {
		return result, err
	}
	from := max(last, s.Start().Format(time.DateOnly))
	bars, err := fetch(from)
	if err != nil {
		return result, err
	}
	// 排除 Until 返回的界外停止记录，仅覆盖实际返回的尾部。
	result.Fetched = len(bars)
	out := make([]*model.KlineDay, 0, len(bars))
	var writeFrom string
	for _, k := range bars {
		result.LatestTime = max(result.LatestTime, k.Time)
		if k.Time < from {
			continue
		}
		if len(out) == 0 || k.Time < writeFrom {
			writeFrom = k.Time
		}
		out = append(out, &model.KlineDay{
			Time: k.Time, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close,
			Volume: k.Volume, Amount: k.Amount,
		})
	}
	if err := s.checkOpen(); err != nil || len(out) == 0 {
		return result, err
	}
	if store != nil {
		if err := model.ValidateDays(writeFrom, out); err != nil {
			return result, err
		}
		err = store.ReplaceDayTail(code, writeFrom, previous, out)
	} else {
		err = s.SaveDay(code, writeFrom, out)
	}
	if err == nil {
		result.Saved = len(out)
	}
	return result, err
}
