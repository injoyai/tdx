package pull

import (
	"errors"
	"fmt"
	"sort"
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
	i, err := code.Instrument()
	if err != nil {
		return result, err
	}
	futures := false
	if info.Protocol == protocol.ProtocolExtended {
		futures = i.Kind() == protocol.SecurityFuture
		// 扩展源时区未知。等最晚进入新年的 UTC−12 也跨年后，才认证上一年。
		historyBefore = now.UTC().Add(-12 * time.Hour).Year()
	}
	resume := func(year int) (string, error) {
		last, err := s.LastMinuteTime(code, year)
		if err != nil || !futures || last == "" {
			return last, err
		}
		// 期货夜盘和日盘可共用源日期，23:59 之后的 00:00 和日盘都小于库内最大键。
		if err := model.ValidateSourceTime(last, protocol.TimeLayout); err != nil {
			return "", err
		}
		return last[:10] + " 00:00", nil
	}
	var targets []minuteTarget
	var earliest string
	rangeStore, _ := s.store.(storage.MinuteRangeStore)
	bounded := !s.end.IsZero()
	replaceRange := bounded || (futures && rangeStore != nil)
	lastYear := max(start.Year(), now.Year())
	var before string
	if bounded {
		lastYear = s.end.Year()
		before = s.end.AddDate(0, 0, 1).Format(protocol.TimeLayout)
		if supplement != nil {
			// 盘中仍按原来的核验边界处理，不能把当天当作完整历史日。
			before = min(before, now.Add(time.Minute).Format(protocol.TimeLayout))
			lastYear = min(lastYear, now.Year())
		}
	} else if replaceRange && now.Year() < 9999 {
		// 年末夜盘可能已使用下一年的源日期，须在发起请求前一并读取快照。
		lastYear = max(lastYear, now.Year()+1)
	}
	for year := start.Year(); year <= lastYear; year++ {
		from := max(fmt.Sprintf("%04d-01-01 00:00", year), startValue)
		historical := year < historyBefore
		through := fmt.Sprintf("%04d-01-01 00:00", year+1)
		if bounded {
			if year == lastYear {
				through = before
			}
			if through <= from {
				continue
			}
		} else if !historical && !replaceRange {
			through = now.Add(time.Minute).Format(protocol.TimeLayout)
		}
		coverage, err := s.QueryMinuteCoverage(code, year)
		if err != nil {
			return result, err
		}
		tradeChecked := coverage != nil && coverage.TradeFallback && coverage.IntradayVolumeChecked
		// 显式回补不从库内最后一根续跑，也不复用年度完成或空扫描标记。
		if !bounded && historical {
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
		} else if !bounded {
			last, err := resume(year)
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
	if supplement != nil || replaceRange {
		if rangeStore == nil {
			return result, fmt.Errorf("pull: 分钟范围写入需要存储实现 storage.MinuteRangeStore")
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
	// 普通拉取由 Client 自行读取中间件。若查询期间切换了规则，不能用另一份竞价起点提交。
	rules, ok := i.Rules()
	if !ok {
		return result, fmt.Errorf("pull: %s 缺少品种规则", code.Key())
	}
	ks, err := fetch(earliest)
	if err != nil {
		return result, err
	}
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
		if bounded && (k.Time < startValue || k.Time >= before) {
			continue
		}
		result.Fetched++
		year := at.Year()
		// 扩展源时区未知，原生查询按实际返回年份落库。分笔补线只写入已有快照的范围。
		if !bounded && supplement == nil && year > now.Year() && !planned[year] && k.Time >= startValue {
			from := max(fmt.Sprintf("%04d-01-01 00:00", year), startValue)
			last, err := resume(year)
			if err != nil {
				return result, err
			}
			from = max(from, last)
			target := minuteTarget{year: year, from: from, through: fmt.Sprintf("%04d-01-01 00:00", year+1)}
			if replaceRange {
				target.coverage, err = s.QueryMinuteCoverage(code, year)
				if err != nil {
					return result, err
				}
				target.previous, err = s.QueryMinute(code, from, fmt.Sprintf("%04d-12-31 23:59", year))
				if err != nil {
					return result, err
				}
			}
			targets = append(targets, target)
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
		fallback := *supplement
		fallback.days = func(time.Time) ([]tdx.Kline, error) { return loadDays() }
		var failures []error
		for _, target := range targets {
			var yearNative []*model.KlineMinute
			for _, k := range byYear[target.year] {
				if k.Time >= target.from && k.Time < target.through {
					yearNative = append(yearNative, k)
				}
			}
			fill, err := fallback.fill(code, target.from, target.through, target.previous, yearNative, target.coverage)
			result.Fetched += fill.extra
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
	if current, ok := i.Rules(); !ok || current.MinuteRevision != rules.MinuteRevision {
		return result, fmt.Errorf("pull: %s 查询期间分钟中间件发生变化，请重试", code.Key())
	}
	auction, err := rules.Auction(i.Exchange)
	if err != nil {
		return result, err
	}
	for _, target := range targets {
		// 分页检查原生时间，写入时须保留同一根分钟拆出的全部记录。
		from := auction.Start(target.from)
		var out []*model.KlineMinute
		for _, k := range byYear[target.year] {
			if k.Time >= from {
				out = append(out, k)
			}
		}
		if len(out) == 0 {
			if !bounded && target.historical && len(ks) > 0 {
				if err := s.SaveMinuteEmptyScan(code, target.year, target.from, now); err != nil {
					return result, err
				}
			}
			continue
		}
		complete := false
		if target.historical || futures || bounded {
			// 有界替换要保留整段快照中未返回的分钟，包括期货夜盘。
			if !replaceRange {
				target.previous, err = s.QueryMinute(code, target.from, fmt.Sprintf("%04d-12-31 23:59", target.year))
				if err != nil {
					return result, err
				}
			}
			out, complete = mergeNativeMinutes(target.previous, out, replaceRange)
			if len(out) == 0 {
				continue
			}
		}
		if replaceRange {
			batch := storage.MinuteRange{
				From: target.from, Before: target.through, Previous: target.previous,
				PreviousCoverage: target.coverage, Rows: out,
			}
			if !bounded && target.historical && complete {
				batch.Coverage = &model.MinuteCoverage{From: target.from}
			}
			if err := s.checkOpen(); err != nil {
				return result, err
			}
			if err := rangeStore.ReplaceMinuteRange(code, target.year, batch); err != nil {
				return result, fmt.Errorf("pull: %s %d 分钟写入: %w", code.Key(), target.year, err)
			}
		} else if target.historical && complete {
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

// mergeNativeMinutes 保留未返回的本地分钟。没有待复查的合成日时，历史年才可标记完成。
func mergeNativeMinutes(local, native []*model.KlineMinute, keepPrefix bool) ([]*model.KlineMinute, bool) {
	if len(local) == 0 {
		return native, true
	}
	incoming := make(map[string]bool, len(native))
	for _, row := range native {
		incoming[row.Time] = true
	}
	missing := make(map[string]bool)
	for _, row := range local {
		if !incoming[row.Time] {
			missing[row.Time[:10]] = true
		}
	}
	// 即使合成日早于服务器返回的第一根，也必须保留整日并等待下次复查。
	keepDay := make(map[string]bool)
	for _, row := range local {
		if row.Source == model.MinuteSourceTrade && missing[row.Time[:10]] {
			keepDay[row.Time[:10]] = true
		}
	}
	out := native[:0]
	writeFrom := ""
	for _, row := range native {
		if keepDay[row.Time[:10]] {
			continue
		}
		out = append(out, row)
		if writeFrom == "" || row.Time < writeFrom {
			writeFrom = row.Time
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	for _, row := range local {
		// 快照替换从读取起点开始，普通删尾写入只从首根原生分钟开始。
		if (!keepPrefix && row.Time < writeFrom) || (incoming[row.Time] && !keepDay[row.Time[:10]]) {
			continue
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time < out[j].Time })
	return out, len(keepDay) == 0
}
