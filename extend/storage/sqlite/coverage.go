package sqlite

import (
	"slices"

	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/storage"
	"xorm.io/xorm"
)

// QueryMinuteCoverage 查询分钟覆盖记录；缺少记录时返回 nil。
func (s *PullStore) QueryMinuteCoverage(code model.Code, year int) (*model.MinuteCoverage, error) {
	if err := validateMinuteCode(code, year); err != nil {
		return nil, err
	}
	exists, err := minuteFileExists(code, s.dir, year)
	if err != nil || !exists {
		return nil, err
	}
	db, release, err := s.openMinute(code, year)
	if err != nil {
		return nil, err
	}
	defer release()
	if err := db.Sync2(new(coverageRecord)); err != nil {
		return nil, err
	}
	var c coverageRecord
	has, err := db.Table("minuteCoverage").ID(1).Get(&c)
	if err != nil || !has {
		return nil, err
	}
	return c.coverage(), nil
}

func (c coverageRecord) coverage() *model.MinuteCoverage {
	return &model.MinuteCoverage{From: c.From, Through: c.Through, TradeFallback: c.TradeFallback, IntradayVolumeChecked: c.MergedVolumeChecked}
}

func saveMinuteRows(db *xorm.Engine, batch storage.MinuteRange) error {
	writeFrom, before, ks, coverage := batch.From, batch.Before, batch.Rows, batch.Coverage
	if coverage != nil || before != "" {
		if err := db.Sync2(new(coverageRecord)); err != nil {
			return err
		}
	}
	return transaction(db, func(session *xorm.Session) error {
		var old coverageRecord
		exists, err := session.IsTableExist(&old)
		if err != nil {
			return err
		}
		if !exists {
			if before != "" {
				return storage.ErrMinuteRangeChanged
			}
			return writeMin(session, writeFrom, before, ks)
		}
		query := session.ID(1)
		if coverage == nil && before == "" {
			// 普通写入也适用于尚未增加核验字段的旧库。
			query = query.Cols("ID", "From", "Through", "TradeFallback")
		}
		has, err := query.Get(&old)
		if err != nil {
			return err
		}
		if before != "" {
			if err := checkMinuteSnapshot(session, batch, old, has); err != nil {
				return err
			}
		}
		keptThrough := old.Through
		if has && old.TradeFallback {
			affected := writeFrom
			for _, row := range ks {
				affected = min(affected, row.Time)
			}
			if coverage != nil {
				// 已重新核验整个交集时，原标记中此次未替换的后段仍有效。
				if before == "" || coverage.From > affected || coverage.Through < min(before, old.Through) {
					keptThrough = min(keptThrough, affected)
				}
			} else if affected < old.Through {
				keptThrough, err = unchangedMinuteThrough(session, old, affected, writeFrom, before, ks)
				if err != nil {
					return err
				}
			}
		}
		if err := writeMin(session, writeFrom, before, ks); err != nil {
			return err
		}
		if coverage == nil {
			switch {
			case keptThrough == old.Through:
				return nil
			case keptThrough <= old.From:
				_, err := session.ID(1).Delete(new(coverageRecord))
				return err
			default:
				_, err := session.ID(1).Cols("Through").Update(&coverageRecord{Through: keptThrough})
				return err
			}
		}
		next := *coverage
		if has && old.TradeFallback == next.TradeFallback && old.MergedVolumeChecked == next.IntradayVolumeChecked &&
			(!next.TradeFallback || (old.From < keptThrough && keptThrough >= next.From && next.Through >= old.From)) {
			next.From = min(old.From, next.From)
			next.Through = max(keptThrough, next.Through)
		}
		if _, err := session.Table("minuteCoverage").ID(1).Delete(new(coverageRecord)); err != nil {
			return err
		}
		_, err = session.Table("minuteCoverage").Insert(&coverageRecord{
			ID: 1, From: next.From, Through: next.Through,
			TradeFallback: next.TradeFallback, MergedVolumeChecked: next.IntradayVolumeChecked,
		})
		return err
	})
}

func checkMinuteSnapshot(session *xorm.Session, batch storage.MinuteRange, old coverageRecord, has bool) error {
	if (batch.PreviousCoverage != nil) != has || (has && *batch.PreviousCoverage != *old.coverage()) {
		return storage.ErrMinuteRangeChanged
	}
	var rows []*model.KlineMinute
	if err := session.Where("Time >= ? AND Time < ?", batch.From, batch.Before).Asc("Time").Find(&rows); err != nil {
		return err
	}
	if !slices.EqualFunc(rows, batch.Previous, sameMinute) {
		return storage.ErrMinuteRangeChanged
	}
	return nil
}

// unchangedMinuteThrough 比较旧标记内受影响的记录。原样重写时保留核验，
// 更改、删除和新增都会截断核验范围。
func unchangedMinuteThrough(session *xorm.Session, old coverageRecord, affected, writeFrom, before string, rows []*model.KlineMinute) (string, error) {
	start := max(old.From, affected)
	end := old.Through
	if before != "" {
		end = min(end, before)
	}
	var stored []*model.KlineMinute
	if err := session.Where("Time >= ? AND Time < ?", start, end).Find(&stored); err != nil {
		return "", err
	}
	incoming := make(map[string]*model.KlineMinute)
	for _, row := range rows {
		if row.Time >= start && row.Time < end {
			incoming[row.Time] = row
		}
	}
	through := old.Through
	for _, row := range stored {
		replacement := incoming[row.Time]
		if (replacement == nil && row.Time >= writeFrom) || (replacement != nil && !sameMinute(row, replacement)) {
			through = min(through, row.Time)
		}
		delete(incoming, row.Time)
	}
	for at := range incoming {
		through = min(through, at)
	}
	return through, nil
}

func sameMinute(a, b *model.KlineMinute) bool {
	left, right := *a, *b
	left.Amount, right.Amount = nil, nil
	return left == right && (a.Amount == b.Amount || (a.Amount != nil && b.Amount != nil && *a.Amount == *b.Amount))
}
