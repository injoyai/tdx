package pull

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/storage"
	"github.com/injoyai/tdx/v2/protocol"
)

type minuteTarget struct {
	year       int
	from       string
	historical bool
	through    string
	coverage   *model.MinuteCoverage
	previous   []*model.KlineMinute
}

// pullMinutes 所有缺失年份共用一次从新到旧的扫描；扫描成功后再按年提交。
// 完成指已读完服务器可提供的区间，不保证服务器保留了上市以来的全部历史。
func pullMinutes(s *Service, code model.Code, now time.Time,
	fetch func(string) ([]*model.KlineMinute, error), supplement *minuteFallback) error {
	_, err := pullMinutesResult(s, code, now, fetch, supplement)
	return err
}

func pullMinutesResult(s *Service, code model.Code, now time.Time,
	fetch func(string) ([]*model.KlineMinute, error), supplement *minuteFallback) (result FetchResult, err error) {
	result = FetchResult{Known: true}
	start := s.Start()
	startValue := start.Format(protocol.TimeLayout)
	now = now.In(start.Location())
	ex, known := code.Market.Exchange()
	info, _ := ex.Route()
	if start.After(now) && known && info.Protocol == protocol.ProtocolStandard {
		result.SkipReason = SkipFuture
		return result, nil
	}
	historyBefore := now.Year()
	if known && info.Protocol == protocol.ProtocolExtended {
		// 扩展源时区未知。等最晚进入新年的 UTC−12 也跨年后，才认证上一年。
		historyBefore = now.UTC().Add(-12 * time.Hour).Year()
	}
	var targets []minuteTarget
	var earliest string
	for year := start.Year(); year <= max(start.Year(), now.Year()); year++ {
		from := max(fmt.Sprintf("%04d-01-01 00:00", year), startValue)
		historical := year < historyBefore
		through := fmt.Sprintf("%04d-01-01 00:00", year+1)
		if !historical {
			through = now.Add(time.Minute).Format(protocol.TimeLayout)
		}
		coverage, err := s.QueryMinuteCoverage(code, year)
		if err != nil {
			return result, err
		}
		tradeChecked := coverage != nil && coverage.TradeFallback && coverage.IntradayVolumeChecked
		if historical {
			// 旧分笔标记仍能证明已完成原生扫描。仅在补线时要求新版整日核验，
			// 避免关闭补线后用不完整的原生响应重写已扫描的历史年。
			if coverage != nil && coverage.From <= from &&
				(!coverage.TradeFallback || coverage.Through >= through) &&
				(supplement == nil || tradeChecked) {
				continue
			}
			if supplement == nil {
				empty, err := s.MinuteYearRecentlyEmpty(code, year, from, now)
				if err != nil {
					return result, err
				}
				if empty {
					continue
				}
			}
		} else {
			last, err := s.LastMinuteTime(code, year)
			if err != nil {
				return result, err
			}
			if supplement != nil {
				// 旧标记或未完成的当年仍需补早期历史，不能只从最新一根继续。
				if !tradeChecked || coverage.From > from {
					last = ""
				} else {
					last = min(last, coverage.Through)
				}
			}
			if last > from {
				from = last
				if supplement != nil {
					// 续跑日也可能需要分笔补线，原生扫描和补线必须使用同一个整日起点。
					at, err := time.ParseInLocation(protocol.TimeLayout, from, start.Location())
					if err != nil {
						return result, fmt.Errorf("pull: 无效分钟续跑起点 %q: %w", from, err)
					}
					from = minuteDay(at, start.Location()).Format(protocol.TimeLayout)
				}
			}
		}
		targets = append(targets, minuteTarget{year: year, from: from, historical: historical, through: through, coverage: coverage})
		if earliest == "" || from < earliest {
			earliest = from
		}
	}
	if len(targets) == 0 {
		result.SkipReason = SkipCovered
		return result, nil
	}
	var rangeStore storage.MinuteRangeStore
	if supplement != nil {
		var ok bool
		rangeStore, ok = s.store.(storage.MinuteRangeStore)
		if !ok {
			return result, fmt.Errorf("pull: 分笔兜底需要存储实现 storage.MinuteRangeStore")
		}
		for i := range targets {
			target := &targets[i]
			if target.through <= target.from {
				continue
			}
			end, err := time.Parse(protocol.TimeLayout, target.through)
			if err != nil {
				return result, err
			}
			target.previous, err = s.QueryMinute(code, target.from, end.Add(-time.Minute).Format(protocol.TimeLayout))
			if err != nil {
				return result, err
			}
		}
	}
	ks, err := fetch(earliest)
	if err != nil {
		return result, err
	}
	result.Fetched = len(ks)
	byYear := make(map[int][]*model.KlineMinute)
	planned := make(map[int]bool, len(targets))
	for _, target := range targets {
		planned[target.year] = true
	}
	for _, k := range ks {
		if k == nil {
			return result, fmt.Errorf("pull: nil 分钟线")
		}
		at, err := time.Parse(protocol.TimeLayout, k.Time)
		if err != nil || at.Format(protocol.TimeLayout) != k.Time {
			return result, fmt.Errorf("pull: 无效源时间 %q", k.Time)
		}
		year := at.Year()
		// 扩展源时区未知，原生查询按实际返回年份落库。分笔补线只写入已有快照的范围。
		if supplement == nil && year > now.Year() && !planned[year] && k.Time >= startValue {
			from := max(fmt.Sprintf("%04d-01-01 00:00", year), startValue)
			last, err := s.LastMinuteTime(code, year)
			if err != nil {
				return result, err
			}
			from = max(from, last)
			targets = append(targets, minuteTarget{year: year, from: from, through: fmt.Sprintf("%04d-01-01 00:00", year+1)})
			planned[year] = true
		}
		byYear[year] = append(byYear[year], k)
		result.LatestTime = max(result.LatestTime, k.Time)
	}
	if supplement != nil {
		// 各年份独立处理，但日线候选只请求一次。
		loadDays := sync.OnceValues(func() ([]tdx.Kline, error) {
			at, err := time.ParseInLocation(protocol.TimeLayout, earliest, protocol.Location())
			if err != nil {
				return nil, err
			}
			return supplement.days(at)
		})
		fallback := minuteFallback{trades: supplement.trades, days: func(time.Time) ([]tdx.Kline, error) {
			return loadDays()
		}}
		var failures []error
		for _, target := range targets {
			var yearNative []*model.KlineMinute
			for _, k := range byYear[target.year] {
				if k.Time >= target.from && k.Time < target.through {
					yearNative = append(yearNative, k)
				}
			}
			fill, err := fallback.fill(code, target.from, target.through, target.previous, yearNative, target.coverage)
			batch := storage.MinuteRange{
				From: target.from, Before: target.through, Previous: target.previous,
				Rows: fill.rows, PreviousCoverage: target.coverage,
			}
			if err != nil {
				failures = append(failures, err)
			} else if fill.through > target.from {
				batch.Coverage = &model.MinuteCoverage{
					From: target.from, Through: fill.through, TradeFallback: true, IntradayVolumeChecked: true,
				}
			}
			if len(batch.Rows) == 0 {
				continue
			}
			if err := s.checkOpen(); err != nil {
				return result, errors.Join(append(failures, err)...)
			}
			if err := rangeStore.ReplaceMinuteRange(code, target.year, batch); err != nil {
				failures = append(failures, fmt.Errorf("pull: %s %d 分钟写入: %w", code.Key(), target.year, err))
				continue
			}
			result.Saved += len(batch.Rows)
		}
		return result, errors.Join(failures...)
	}
	for _, target := range targets {
		// 分页按拆分前的 09:31 停止，写入时须保留同一根原始分钟拆出的两条记录。
		from := target.from
		if day, first := strings.CutSuffix(from, " 09:31"); first && info.Protocol == protocol.ProtocolStandard && info.Session.AuctionMinute() {
			i, err := code.Instrument()
			if err != nil {
				return result, err
			}
			if rules, ok := i.Rules(); ok && rules.SplitAuction {
				from = day + " 09:30"
			}
		}
		var out []*model.KlineMinute
		for _, k := range byYear[target.year] {
			if k.Time >= from {
				out = append(out, k)
			}
		}
		if len(out) == 0 {
			if target.historical && len(ks) > 0 {
				if err := s.SaveMinuteEmptyScan(code, target.year, target.from, now); err != nil {
					return result, err
				}
			}
			continue
		}
		complete := target.historical
		if target.historical {
			out, complete, err = s.mergeNativeHistory(code, target.year, out)
			if err != nil {
				return result, err
			}
			if len(out) == 0 {
				continue
			}
		}
		if complete {
			err = s.SaveMinuteComplete(code, target.year, target.from, out)
		} else {
			// 保留服务器滚动历史窗口之前的本地记录。
			writeFrom := out[0].Time
			for _, k := range out[1:] {
				writeFrom = min(writeFrom, k.Time)
			}
			err = s.SaveMinute(code, target.year, writeFrom, out)
		}
		if err != nil {
			return result, err
		}
		result.Saved += len(out)
	}
	return result, nil
}

// mergeNativeHistory 保护原生重扫删尾区间内的旧记录。关闭补线后无法复核
// 混合日的成交量，原生响应未覆盖该日全部旧分钟时保留整日，下一轮继续扫描。
func (s *Service) mergeNativeHistory(code model.Code, year int, native []*model.KlineMinute) ([]*model.KlineMinute, bool, error) {
	first := native[0].Time
	for _, row := range native {
		first = min(first, row.Time)
	}
	// 第一根可能落在合成日中间，必须同时检查当天更早的记录。
	local, err := s.QueryMinute(code, first[:10]+" 00:00", fmt.Sprintf("%04d-12-31 23:59", year))
	if err != nil || len(local) == 0 {
		return native, true, err
	}
	incoming := make(map[string]bool, len(native))
	for _, row := range native {
		incoming[row.Time] = true
	}
	synthetic := make(map[string]bool)
	missing := make(map[string]bool)
	for _, row := range local {
		date := row.Time[:10]
		if row.Source == model.MinuteSourceTrade {
			synthetic[date] = true
		}
		if !incoming[row.Time] {
			missing[date] = true
		}
	}
	complete := true
	out := native[:0]
	writeFrom := ""
	for _, row := range native {
		date := row.Time[:10]
		if synthetic[date] && missing[date] {
			complete = false
			continue
		}
		out = append(out, row)
		if writeFrom == "" || row.Time < writeFrom {
			writeFrom = row.Time
		}
	}
	if len(out) == 0 {
		return nil, false, nil
	}
	for _, row := range local {
		if row.Time < writeFrom {
			continue
		}
		date := row.Time[:10]
		if synthetic[date] && missing[date] {
			complete = false
		} else if incoming[row.Time] {
			continue
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time < out[j].Time })
	return out, complete, nil
}
