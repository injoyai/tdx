package sqlite

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/extend/storage"
	"github.com/injoyai/tdx/v2/protocol"
)

func testAmount(v float64) *float64 { return &v }

func TestStoreDay(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSH, Code: "sh600000"}

	// 首次插入 3 根
	base := time.Date(2026, 1, 5, 15, 0, 0, 0, time.Local)
	ks := []*model.KlineDay{
		{Time: base.Format("2006-01-02"), Open: 1, High: 2, Low: 0.5, Close: 1.5, Volume: 100, Amount: testAmount(150)},
		{Time: base.AddDate(0, 0, 1).Format("2006-01-02"), Open: 1.5, High: 2.5, Low: 1, Close: 2, Volume: 200, Amount: testAmount(400)},
		{Time: base.AddDate(0, 0, 2).Format("2006-01-02"), Open: 2, High: 3, Low: 1.5, Close: 2.5, Volume: 300, Amount: testAmount(750)},
	}
	if err := s.SaveDay(code, "", ks); err != nil {
		t.Fatalf("SaveDay: %v", err)
	}

	last, err := s.LastDayTime(code)
	if err != nil {
		t.Fatalf("LastDayTime: %v", err)
	}
	if last != ks[2].Time {
		t.Errorf("LastDayTime = %s, want %s", last, ks[2].Time)
	}

	// 增量：从 last 之后追加一根，模拟当天更新的最新 K 线
	next := &model.KlineDay{Time: base.AddDate(0, 0, 3).Format("2006-01-02"), Open: 2.5, High: 3.5, Low: 2, Close: 3, Volume: 400, Amount: testAmount(1200)}
	if err := s.SaveDay(code, last, []*model.KlineDay{next}); err != nil {
		t.Fatalf("SaveDay 增量: %v", err)
	}
	last2, err := s.LastDayTime(code)
	if err != nil {
		t.Fatalf("LastDayTime2: %v", err)
	}
	if last2 != next.Time {
		t.Errorf("LastDayTime 增量后 = %s, want %s", last2, next.Time)
	}

	// 查询区间（第 3 根被增量替换为 base+3，库里共 3 根）
	dayFile := dayFile(code, s.dir)
	db, err := openDB(dayFile, new(model.KlineDay))
	if err != nil {
		t.Fatalf("openDB: %v", err)
	}
	defer db.Close()
	ls, err := queryDay(db, base.Format("2006-01-02"), base.AddDate(0, 0, 3).Format("2006-01-02"))
	if err != nil {
		t.Fatalf("queryDay: %v", err)
	}
	if len(ls) != 3 {
		t.Fatalf("queryDay = %d 根, want 3", len(ls))
	}
	if ls[0].Time != ks[0].Time {
		t.Errorf("queryDay 升序: first = %s, want %s", ls[0].Time, ks[0].Time)
	}
}

func TestStoreDayUpsert(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSH, Code: "sh000001"}

	base := time.Date(2026, 1, 5, 15, 0, 0, 0, time.Local)
	ks := []*model.KlineDay{
		{Time: base.Format("2006-01-02"), Open: 1, Close: 2, Volume: 100},
		{Time: base.AddDate(0, 0, 1).Format("2006-01-02"), Open: 2, Close: 3, Volume: 200},
	}
	if err := s.SaveDay(code, "", ks); err != nil {
		t.Fatalf("SaveDay: %v", err)
	}

	// 用 from=第一根 重新写入（幂等覆盖），数据量多一根且改动第一根
	ks2 := []*model.KlineDay{
		{Time: base.Format("2006-01-02"), Open: 9, Close: 99, Volume: 999},
		{Time: base.AddDate(0, 0, 1).Format("2006-01-02"), Open: 2, Close: 3, Volume: 200},
		{Time: base.AddDate(0, 0, 2).Format("2006-01-02"), Open: 3, Close: 4, Volume: 300},
	}
	if err := s.SaveDay(code, ks[0].Time, ks2); err != nil {
		t.Fatalf("SaveDay upsert: %v", err)
	}

	last, _ := s.LastDayTime(code)
	if last != ks2[2].Time {
		t.Errorf("upsert 后 LastDayTime = %s, want %s", last, ks2[2].Time)
	}
	dayFile := dayFile(code, s.dir)
	db, err := openDB(dayFile, new(model.KlineDay))
	if err != nil {
		t.Fatalf("openDB: %v", err)
	}
	defer db.Close()
	ls, _ := queryDay(db, "", time.Now().AddDate(0, 0, 10).Format(time.DateOnly))
	if len(ls) != 3 {
		t.Fatalf("upsert 后 = %d 根, want 3", len(ls))
	}
	if ls[0].Open != 9 || ls[0].Close != 99 {
		t.Errorf("第一根未被覆盖: %+v", ls[0])
	}
}

func TestReplaceDayTailAcrossHandles(t *testing.T) {
	s := testStore(t)
	other, err := NewPull(s.dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	empty, err := s.LastDay(code)
	if err != nil || empty != nil {
		t.Fatal(empty, err)
	}
	if err := s.ReplaceDayTail(code, "", empty, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.DayFile(code)); !os.IsNotExist(err) {
		t.Fatal("empty snapshot or batch created a file", err)
	}

	first := &model.KlineDay{Time: "2026-12-10", Close: 12}
	tail := &model.KlineDay{Time: "2026-12-11", Open: 12, High: 14, Low: 11, Close: 13, Volume: 100}
	if err := other.ReplaceDayTail(code, first.Time, nil, []*model.KlineDay{first, tail}); err != nil {
		t.Fatal(err)
	}
	stale := []*model.KlineDay{{Time: first.Time, Close: 10}}
	if err := s.ReplaceDayTail(code, first.Time, empty, stale); !errors.Is(err, storage.ErrDayTailChanged) {
		t.Fatal("stale empty snapshot", err)
	}
	// 另一句柄仅更正金额，时间和其余字段相同。未知金额、零和非零均须区分。
	for _, amount := range []float64{0, 1300} {
		previous, err := s.LastDay(code)
		if err != nil || !reflect.DeepEqual(previous, tail) {
			t.Fatal(previous, err)
		}
		tail.Amount = testAmount(amount)
		if err := other.SaveDay(code, tail.Time, []*model.KlineDay{tail}); err != nil {
			t.Fatal(err)
		}
		if err := s.ReplaceDayTail(code, tail.Time, previous, []*model.KlineDay{previous}); !errors.Is(err, storage.ErrDayTailChanged) {
			t.Fatal("stale amount", err)
		}
	}
	previous, err := s.LastDay(code)
	if err != nil || !reflect.DeepEqual(previous, tail) {
		t.Fatal(previous, err)
	}
	corrected := *tail
	corrected.Close = 12
	if err := s.ReplaceDayTail(code, tail.Time, previous, []*model.KlineDay{&corrected}); err != nil {
		t.Fatal("same-day correction", err)
	}
	if err := other.ReplaceDayTail(code, tail.Time, previous, []*model.KlineDay{tail}); !errors.Is(err, storage.ErrDayTailChanged) {
		t.Fatal("stale close", err)
	}
	// 上游窗口不再返回上一根，写入从新记录起点开始。
	next := &model.KlineDay{Time: "2026-12-14", Close: 11}
	if err := other.ReplaceDayTail(code, next.Time, &corrected, []*model.KlineDay{next}); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceDayTail(code, tail.Time, &corrected, []*model.KlineDay{tail}); !errors.Is(err, storage.ErrDayTailChanged) {
		t.Fatal("stale tail after append", err)
	}
	got, err := s.QueryDay(code, "", "")
	if err != nil || !reflect.DeepEqual(got, []*model.KlineDay{first, &corrected, next}) {
		t.Fatal(got, err)
	}
}

func TestReplaceDayTailRejectsInvalidBatch(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSH, Code: "sh600000"}
	first := &model.KlineDay{Time: "2026-01-05", Close: 10}
	last := &model.KlineDay{Time: "2026-01-06", Close: 11}
	want := []*model.KlineDay{first, last}
	if err := s.SaveDay(code, "", want); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		from string
		rows []*model.KlineDay
	}{
		{first.Time, []*model.KlineDay{last}},
		{last.Time, []*model.KlineDay{{Time: "2026-01-04"}}},
		{"2026-01-07", []*model.KlineDay{last}},
		{last.Time, []*model.KlineDay{last, last}},
	} {
		if err := s.ReplaceDayTail(code, tc.from, last, tc.rows); err == nil || errors.Is(err, storage.ErrDayTailChanged) {
			t.Fatal("invalid batch must fail without a snapshot conflict", tc, err)
		}
		got, err := s.QueryDay(code, "", "")
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal("failed write changed stored days", got, err)
		}
	}
}

func TestStoreMinute(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}

	year := 2026
	base := time.Date(year, 1, 5, 9, 31, 0, 0, time.Local)
	ks := make([]*model.KlineMinute, 0, 3)
	for i := 0; i < 3; i++ {
		ks = append(ks, &model.KlineMinute{
			Time:   base.Add(time.Duration(i) * time.Minute).Format("2006-01-02 15:04"),
			Open:   float64(i + 1),
			Close:  float64(i + 1),
			Volume: int64(i+1) * 100,
		})
	}
	if err := s.SaveMinute(code, year, "", ks, nil); err != nil {
		t.Fatalf("SaveMinute: %v", err)
	}

	last, err := s.LastMinuteTime(code, year)
	if err != nil {
		t.Fatalf("LastMinuteTime: %v", err)
	}
	if last != ks[2].Time {
		t.Errorf("LastMinuteTime = %s, want %s", last, ks[2].Time)
	}

	if !s.MinuteExists(code, year) {
		t.Errorf("MinExists(%d) = false, want true", year)
	}
	if s.MinuteExists(code, year+1) {
		t.Errorf("MinExists(%d) = true, want false", year+1)
	}

	// 查询
	minFile := minuteFile(code, s.dir, year)
	db, err := openDB(minFile, new(model.KlineMinute))
	if err != nil {
		t.Fatalf("openDB: %v", err)
	}
	defer db.Close()
	ls, err := queryMin(db, base.Format("2006-01-02 15:04"), base.Add(2*time.Minute).Format("2006-01-02 15:04"))
	if err != nil {
		t.Fatalf("queryMin: %v", err)
	}
	if len(ls) != 3 {
		t.Fatalf("queryMin = %d 根, want 3", len(ls))
	}
}

func TestDirCreation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")

	s, err := NewPull(dir, 2)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()
	code := model.Code{Market: protocol.MarketSH, Code: "sh600000"}
	if err := s.SaveDay(code, "", []*model.KlineDay{{Time: "2026-01-05", Open: 1, Close: 1, Volume: 100}}); err != nil {
		t.Fatalf("SaveDay: %v", err)
	}
	// 地区/资产两级目录应自动创建
	if _, err := os.Stat(filepath.Join(dir, "sh", "day", "sh600000.db")); err != nil {
		t.Errorf("市场/day 目录/文件未创建: %v", err)
	}
}

func TestQueryDay(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSH, Code: "sh600000"}

	// 未建库：返回空且不创建文件
	ls, err := s.QueryDay(code, "", "")
	if err != nil {
		t.Fatalf("QueryDay 空库: %v", err)
	}
	if len(ls) != 0 {
		t.Fatalf("QueryDay 空库 = %d 根, want 0", len(ls))
	}
	if _, err := os.Stat(dayFile(code, s.dir)); !os.IsNotExist(err) {
		t.Fatalf("QueryDay 空库不应创建文件")
	}

	// 写入后按范围查询
	base := time.Date(2026, 1, 5, 15, 0, 0, 0, time.Local)
	ks := []*model.KlineDay{
		{Time: base.Format("2006-01-02"), Open: 1, Close: 1, Volume: 100},
		{Time: base.AddDate(0, 0, 1).Format("2006-01-02"), Open: 2, Close: 2, Volume: 200},
		{Time: base.AddDate(0, 0, 2).Format("2006-01-02"), Open: 3, Close: 3, Volume: 300},
	}
	if err := s.SaveDay(code, "", ks); err != nil {
		t.Fatalf("SaveDay: %v", err)
	}

	// 全范围（零值端点不限制）
	ls, err = s.QueryDay(code, "", "")
	if err != nil {
		t.Fatalf("QueryDay: %v", err)
	}
	if len(ls) != 3 {
		t.Fatalf("QueryDay 全范围 = %d 根, want 3", len(ls))
	}
	// 半开区间
	ls, err = s.QueryDay(code, base.AddDate(0, 0, 1).Format("2006-01-02"), "")
	if err != nil {
		t.Fatalf("QueryDay 半开: %v", err)
	}
	if len(ls) != 2 {
		t.Fatalf("QueryDay 半开 = %d 根, want 2", len(ls))
	}
}

func TestQueryMinute(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}

	year := 2025
	base := time.Date(year, 1, 5, 9, 31, 0, 0, time.Local)
	ks := []*model.KlineMinute{}
	for i := 0; i < 3; i++ {
		ks = append(ks, &model.KlineMinute{
			Time:   base.Add(time.Duration(i) * time.Minute).Format("2006-01-02 15:04"),
			Open:   float64(i + 1),
			Close:  float64(i + 1),
			Volume: int64(i+1) * 100,
		})
	}
	if err := s.SaveMinute(code, year, "", ks, nil); err != nil {
		t.Fatalf("SaveMinute: %v", err)
	}

	// 跨零值端点查询（自动定位年份文件）
	ls, err := s.QueryMinute(code, "", "")
	if err != nil {
		t.Fatalf("QueryMinute: %v", err)
	}
	if len(ls) != 3 {
		t.Fatalf("QueryMinute 全范围 = %d 根, want 3", len(ls))
	}
	// 范围过滤
	ls, err = s.QueryMinute(code, base.Format("2006-01-02 15:04"), base.Add(time.Minute).Format("2006-01-02 15:04"))
	if err != nil {
		t.Fatalf("QueryMinute 范围: %v", err)
	}
	if len(ls) != 2 {
		t.Fatalf("QueryMinute 范围 = %d 根, want 2", len(ls))
	}
}

func TestQueryPropagatesFileErrors(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSH, Code: "sh600000"}

	// 文件确实不存在时仍返回原有空结果契约。
	if ls, err := s.QueryDay(code, "", ""); err != nil || len(ls) != 0 {
		t.Fatalf("缺库 QueryDay = %v, %v; want 空且无错误", ls, err)
	}
	if last, err := s.LastDayTime(code); err != nil || last != "" {
		t.Fatalf("缺库 LastDayTime = %q, %v; want 空且无错误", last, err)
	}
	if ls, err := s.QueryMinute(code, "", ""); err != nil || len(ls) != 0 {
		t.Fatalf("缺库 QueryMinute = %v, %v; want 空且无错误", ls, err)
	}

	// 自引用符号链接使 os.Stat/os.ReadDir 返回 ELOOP，查询必须传播该错误而不是伪装成无数据。
	dayPath := s.DayFile(code)
	if err := os.MkdirAll(filepath.Dir(dayPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dayPath, dayPath); err != nil {
		t.Skipf("无法创建自引用符号链接: %v", err)
	}
	if _, err := s.QueryDay(code, "", ""); err == nil {
		t.Fatal("QueryDay 吞掉了文件系统错误")
	}
	if _, err := s.LastDayTime(code); err == nil {
		t.Fatal("LastDayTime 吞掉了文件系统错误")
	}

	// 分钟目录读取失败同样必须传播；使用独立代码避免日线链接干扰。
	minCode := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	minDir := filepath.Dir(minuteFile(minCode, s.dir, 2025))
	if err := os.MkdirAll(filepath.Dir(minDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(minDir, minDir); err != nil {
		t.Skipf("无法创建自引用符号链接: %v", err)
	}
	if _, err := s.QueryMinute(minCode, "", ""); err == nil {
		t.Fatal("QueryMinute 吞掉了分钟目录读取错误")
	}
	if _, err := s.QueryMinuteCoverage(minCode, 2025); err == nil {
		t.Fatal("QueryMinuteCoverage 吞掉了分钟目录读取错误")
	}
}

// TestQueryMinuteMultiYear 确认按年枚举仍保留跨年升序，且未受读取方式调整影响。
func TestQueryMinuteMultiYear(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
	for _, year := range []int{2025, 2024} {
		ks := []*model.KlineMinute{{Time: time.Date(year, 1, 5, 9, 31, 0, 0, time.Local).Format("2006-01-02 15:04"), Open: 1, Close: 1, Volume: 100}}
		if err := s.SaveMinute(code, year, "", ks, nil); err != nil {
			t.Fatalf("SaveMinute %d: %v", year, err)
		}
	}
	ls, err := s.QueryMinute(code, "", "")
	if err != nil {
		t.Fatalf("QueryMinute: %v", err)
	}
	if len(ls) != 2 || ls[0].Time != "2024-01-05 09:31" || ls[1].Time != "2025-01-05 09:31" {
		t.Fatalf("跨年排序 = %+v", ls)
	}
}

func TestEngineCache(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSH, Code: "sh600000"}

	db1, release1, err := s.openDay(code)
	if err != nil {
		t.Fatalf("openDay: %v", err)
	}
	defer release1()
	db2, release2, err := s.openDay(code)
	if err != nil {
		t.Fatalf("openDay 2: %v", err)
	}
	if db1 != db2 {
		t.Fatalf("引擎缓存未生效：两次打开返回不同实例")
	}
	defer release2()
	// 写入后查询走缓存引擎
	if err := s.SaveDay(code, "", []*model.KlineDay{{Time: "2026-01-05", Open: 1, Close: 1, Volume: 100}}); err != nil {
		t.Fatalf("SaveDay: %v", err)
	}
	last, err := s.LastDayTime(code)
	if err != nil {
		t.Fatalf("LastDayTime: %v", err)
	}
	if last != "2026-01-05" {
		t.Fatalf("LastDayTime = %s, want 1", last)
	}
}

func TestSaveEmptySkipsWrite(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSH, Code: "sh600000"}

	// 空数据写入应跳过，不创建库文件
	if err := s.SaveDay(code, "", nil); err != nil {
		t.Fatalf("SaveDay 空数据: %v", err)
	}
	if _, err := os.Stat(dayFile(code, s.dir)); !os.IsNotExist(err) {
		t.Fatalf("空数据不应创建文件")
	}
}

func TestInsertBatchOverLimit(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSH, Code: "sh600000"}

	// 200 根日线 × 10 字段 = 2000 变量 > 999，必然触发分批
	base := time.Date(2026, 1, 5, 15, 0, 0, 0, time.Local)
	ks := make([]*model.KlineDay, 0, 200)
	for i := 0; i < 200; i++ {
		ks = append(ks, &model.KlineDay{
			Time:   base.AddDate(0, 0, i).Format("2006-01-02"),
			Open:   float64(i),
			Close:  float64(i),
			Volume: int64(i),
		})
	}
	if err := s.SaveDay(code, "", ks); err != nil {
		t.Fatalf("SaveDay 超限批量: %v", err)
	}

	// 数据完整：200 根全部落库
	got, err := s.QueryDay(code, "", "")
	if err != nil {
		t.Fatalf("QueryDay: %v", err)
	}
	if len(got) != 200 {
		t.Fatalf("落库数量 = %d, want 200", len(got))
	}
	if got[0].Time != ks[0].Time || got[199].Time != ks[199].Time {
		t.Errorf("首尾源时间不符: got %s..%s, want %s..%s",
			got[0].Time, got[199].Time, ks[0].Time, ks[199].Time)
	}
}

func TestReplaceMinuteRangeChecksSnapshotAndCoverage(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSH, Code: "sh600000"}
	const year = 2026
	from, before := "2026-01-05 09:30", "2026-01-05 09:31"
	first := &model.KlineMinute{Time: from, Volume: 100, Amount: testAmount(1000)}
	tail := &model.KlineMinute{Time: before, Volume: 200}
	oldMark := &model.MinuteCoverage{From: from, Through: "2026-01-05 09:32", TradeFallback: true, IntradayVolumeChecked: true}
	if err := s.SaveMinute(code, year, from, []*model.KlineMinute{first, tail}, oldMark); err != nil {
		t.Fatal(err)
	}
	revised := &model.KlineMinute{Time: from, Volume: 300}
	newMark := *oldMark
	newMark.Through = before
	batch := storage.MinuteRange{From: from, Before: before, Previous: []*model.KlineMinute{first}, Rows: []*model.KlineMinute{revised}, Coverage: &newMark}
	check := func(want *model.KlineMinute) {
		t.Helper()
		rows, err := s.QueryMinute(code, from, before)
		if err != nil || len(rows) != 2 || !sameMinute(rows[0], want) || !sameMinute(rows[1], tail) {
			t.Fatalf("分钟记录=%+v, err=%v", rows, err)
		}
		mark, err := s.QueryMinuteCoverage(code, year)
		if err != nil || mark == nil || *mark != *oldMark {
			t.Fatalf("覆盖=%+v, err=%v", mark, err)
		}
	}
	if err := s.ReplaceMinuteRange(code, year, batch); !errors.Is(err, storage.ErrMinuteRangeChanged) {
		t.Fatalf("覆盖快照已变化，得到 %v", err)
	}
	batch.PreviousCoverage = oldMark

	stale := *first
	stale.Amount = nil
	batch.Previous = []*model.KlineMinute{&stale}
	if err := s.ReplaceMinuteRange(code, year, batch); !errors.Is(err, storage.ErrMinuteRangeChanged) {
		t.Fatalf("同一分钟的成交额已变化，得到 %v", err)
	}
	batch.Previous = []*model.KlineMinute{first}

	batch.Rows = []*model.KlineMinute{revised, revised}
	if err := s.ReplaceMinuteRange(code, year, batch); err == nil {
		t.Fatal("重复时间应当回滚")
	}
	check(first)
	batch.Rows = []*model.KlineMinute{revised}
	if err := s.ReplaceMinuteRange(code, year, batch); err != nil {
		t.Fatal(err)
	}
	check(revised)
}

func TestReplaceMinuteRangeNativeCoverage(t *testing.T) {
	s := testStore(t)
	code := model.Code{Market: protocol.MarketSHF, Code: "SC2701"}
	const from, end = "2026-12-01 00:00", "2027-01-01 00:00"
	batch := storage.MinuteRange{From: from, Rows: []*model.KlineMinute{{Time: "2026-12-01 23:59"}}}
	for _, tc := range []struct {
		before string
		mark   model.MinuteCoverage
	}{
		{"2026-12-02 00:00", model.MinuteCoverage{From: from}},
		{end, model.MinuteCoverage{From: "2026-11-30 00:00"}},
		{end, model.MinuteCoverage{From: from, Through: end}},
		{end, model.MinuteCoverage{From: from, IntradayVolumeChecked: true}},
	} {
		batch.Before, batch.Coverage = tc.before, &tc.mark
		if err := s.ReplaceMinuteRange(code, 2026, batch); err == nil {
			t.Fatal("不应接受无效原生扫描标记", tc)
		}
	}
	batch.Before, batch.Coverage = end, &model.MinuteCoverage{From: from}
	if err := s.ReplaceMinuteRange(code, 2026, batch); err != nil {
		t.Fatal(err)
	}
	if got, err := s.QueryMinuteCoverage(code, 2026); err != nil || got == nil || *got != *batch.Coverage {
		t.Fatal("原生扫描标记错误", got, err)
	}
}
