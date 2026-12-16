package pull

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/injoyai/conv"
	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/export"
	"github.com/injoyai/tdx/v2/protocol"
)

// NewTrade 创建历史分笔下载器，分笔及合成分钟线 CSV 写入 dir。
func NewTrade(dir string) *Trade {
	return &Trade{
		Dir: dir,
	}
}

// Trade 按交易日下载历史分笔并导出 CSV；注入组件由调用方维护和关闭。
type Trade struct {
	Dir     string
	Pool    tdx.ClientPool[tdx.StClient]
	Workday interface {
		RangeYear(int, func(time.Time) bool)
	}
	CodeName func(string) string // 可选，仅用于导出证券名称
}

// Pull 下载明确年份范围（含两端）。
func (p *Trade) Pull(ctx context.Context, startYear, endYear int, code string) error {
	if ctx == nil {
		return fmt.Errorf("pull: nil context")
	}
	if startYear < 1 || endYear > 9999 || startYear > endYear {
		return fmt.Errorf("pull: 无效年份范围 %d..%d", startYear, endYear)
	}
	for i := startYear; i <= endYear; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if err := p.PullYear(ctx, i, code); err != nil {
			return err
		}
	}
	return nil
}

// PullYear 按已观察的交易日导出。替换旧 CSV 时，Workday 还需实现
// Status(time.Time) (bool, bool)，第二个返回值表示来源是否覆盖该日期。
func (p *Trade) PullYear(ctx context.Context, year int, code string) (err error) {
	if ctx == nil {
		return fmt.Errorf("pull: nil context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if year < 1 || year > 9999 {
		return fmt.Errorf("pull: 无效年份 %d", year)
	}
	if isNil(p.Pool) {
		return fmt.Errorf("pull: 历史分笔下载需要配置 Pool")
	}
	if isNil(p.Workday) {
		return fmt.Errorf("pull: 历史分笔下载需要配置 Workday")
	}
	instrument, err := protocol.ParseInstrument(code)
	if err != nil {
		return err
	}
	info, ok := instrument.Rules()
	if !ok || (info.Trade.Fields.Volume && info.Trade.VolumeScale <= 0) {
		return fmt.Errorf("pull: %s 的分笔成交量倍率未定义，无法导出合成分钟线", instrument)
	}

	filename := instrument.StorageCode() + "-" + conv.String(year) + ".csv"
	periods := []int{1, 5, 15, 30, 60}
	files := map[int]string{0: filepath.Join(p.Dir, "分时成交", filename)}
	for _, period := range periods {
		files[period] = filepath.Join(p.Dir, conv.String(period)+"分钟", filename)
	}
	existing := make(map[int]os.FileMode)
	for period, path := range files {
		stat, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		if !stat.Mode().IsRegular() {
			return fmt.Errorf("pull: CSV 目标不是普通文件 %s", path)
		}
		existing[period] = stat.Mode().Perm()
	}
	if len(existing) > 0 && !p.coversYear(year, time.Now()) {
		return fmt.Errorf("pull: %s %d 年交易日历覆盖不完整，保留原 CSV", code, year)
	}

	tss := []tdx.Trade{}
	kss1 := protocol.Klines(nil)
	tradeCounts := make(map[string]int)

	p.Workday.RangeYear(year, func(t time.Time) bool {

		select {
		case <-ctx.Done():
			err = ctx.Err()
			return false
		default:
		}

		date := t.Format("20060102")

		var resp *tdx.TradeResp
		err = p.Pool.DoContext(ctx, func(c tdx.StClient) error {
			r, err := c.GetHistoryTradeDay(date, code)
			if err != nil {
				return err
			}
			resp = r
			return nil
		})
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			slog.Error("拉取历史分笔失败", "code", code, "date", date, "err", err)
			return false
		}

		// 竞价／午休合成继续复用标准算法，CSV 使用统一业务字段。
		trades, tradeErr := resp.StandardDayTrades(date)
		if tradeErr != nil {
			err = tradeErr
			return false
		}
		ks, mergeErr := trades.Klines(date)
		if mergeErr != nil {
			err = mergeErr
			return false
		}

		tss = append(tss, resp.List...)
		kss1 = append(kss1, ks...)
		tradeCounts[t.Format(time.DateOnly)] += len(resp.List)

		return true
	})

	if err != nil {
		return
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for period := range existing {
		if len(tss) == 0 || (period != 0 && len(kss1) == 0) {
			return fmt.Errorf("pull: %s %d 年无可替换的分笔或分钟数据，保留原 CSV", code, year)
		}
	}
	if len(tss) == 0 {
		return nil
	}

	// 先完成各周期合并，避免日历重复等输入错误导致只更新部分 CSV。
	bars := map[int]protocol.Klines{1: kss1}
	for _, period := range periods[1:] {
		if err := ctx.Err(); err != nil {
			return err
		}
		bars[period], err = kss1.Merge241(period)
		if err != nil {
			return fmt.Errorf("pull: %s %d 年合并 %d 分钟线: %w", code, year, period, err)
		}
	}
	// 只有盘后分笔时不会合成分钟。各周期分别核对，也覆盖仅保留部分 CSV 的目录。
	for period := range existing {
		counts := tradeCounts
		if period != 0 {
			counts = make(map[string]int)
			for _, k := range bars[period] {
				counts[k.Time.Format(time.DateOnly)]++
			}
		}
		if err := checkTradeCSV(ctx, files[period], counts); err != nil {
			return fmt.Errorf("pull: %s: %w，保留原 CSV", files[period], err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// 六份 CSV 都写完并关闭后才逐文件替换，避免下载取消或写入失败截断旧文件。
	dir := filepath.Clean(p.Dir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(dir, ".trade-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	staged := func(period int) string { return filepath.Join(tmp, conv.String(period)+".csv") }
	if err := export.TradesToCSVForCode(staged(0), code, tss); err != nil {
		return err
	}
	name := ""
	if p.CodeName != nil {
		name = p.CodeName(code)
	}
	for _, period := range periods {
		if err := ctx.Err(); err != nil {
			return err
		}
		ks := bars[period]
		rows := make([]tdx.Kline, 0, len(ks))
		for _, k := range ks {
			volume, amount := tradeBarValues(k, info.Trade)
			rows = append(rows, tdx.Kline{Time: k.Time.Format(protocol.TimeLayout), Open: k.Open, High: k.High,
				Low: k.Low, Close: k.Close, Volume: volume, Amount: &amount})
		}
		if err := export.KlinesToCSV(staged(period), code, name, rows); err != nil {
			return err
		}
	}
	for period, path := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if mode, ok := existing[period]; ok {
			if err := os.Chmod(staged(period), mode); err != nil {
				return err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, period := range append(periods, 0) {
		if err := os.Rename(staged(period), files[period]); err != nil {
			return err
		}
	}
	return nil
}

// 按日期逐行核对，避免其他交易日新增的记录掩盖缺失，也不必将旧年度文件全部读入内存。
func checkTradeCSV(ctx context.Context, path string, counts map[string]int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.ReuseRecord = true
	header, err := r.Read()
	if err != nil {
		return err
	}
	if len(header) < 2 || strings.TrimPrefix(header[0], "\ufeff") != "日期" || header[1] != "时间" {
		return fmt.Errorf("无法识别日期和时间列")
	}
	old := make(map[string]int)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		row, err := r.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		date := row[0]
		old[date]++
		if old[date] > counts[date] {
			return fmt.Errorf("%s 记录减少，原有至少 %d 条，本次 %d 条", date, old[date], counts[date])
		}
	}
}

// RangeYear 仅枚举观察到的交易日。替换旧文件前需要确认整个历史区间都在来源覆盖内。
func (p *Trade) coversYear(year int, now time.Time) bool {
	calendar, ok := p.Workday.(interface{ Status(time.Time) (bool, bool) })
	today := now.In(protocol.Location())
	if !ok || year > today.Year() || year < protocol.ExchangeEstablish.Year() {
		return false
	}
	first := time.Date(year, 1, 1, 0, 0, 0, 0, today.Location())
	if first.Before(protocol.ExchangeEstablish) {
		first = protocol.ExchangeEstablish
	}
	for day := first; day.Year() == year && !day.After(today); day = day.AddDate(0, 0, 1) {
		if _, covered := calendar.Status(day); !covered {
			return false
		}
	}
	return true
}

// Trades.Klines 保留原始分笔量，金额按每手百股计算。补线和 CSV 按同一分笔规则转换。
func tradeBarValues(k *protocol.Kline, rule protocol.TickRule) (volume int64, amount float64) {
	if rule.Fields.Volume {
		volume = k.Volume * rule.VolumeScale
	}
	if rule.Fields.Amount {
		return volume, float64(k.Volume) * float64(rule.AmountScale)
	}
	return volume, k.Amount * (float64(rule.VolumeScale) / protocol.SharesPerLot)
}
